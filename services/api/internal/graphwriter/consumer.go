package graphwriter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rabbitmq/amqp091-go"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

type Consumer struct {
	translator Translator
	graph      graphUpdater
	metrics    *Metrics
	logger     *log.Logger
	config     ConsumerConfig

	dial dialFunc

	newSource sourceFactory

	retryBase time.Duration

	connected   atomic.Bool
	consecFails atomic.Uint64
}

type ConsumerConfig struct {
	URL string

	Queues []string

	Prefetch int

	MaxAttempts int

	Graph string
}

type graphUpdater interface {
	Update(ctx context.Context, update string) error
}

type delivery struct {
	body        []byte
	routingKey  string
	headers     map[string]any
	redelivered bool
	ack         func() error
	nack        func(requeue bool) error
}
type deliverySource interface {
	deliveries(ctx context.Context) (<-chan delivery, error)
	close() error
}

type sourceFactory func(conn amqpConnection, queues []string) deliverySource

type dialFunc func(url string) (amqpConnection, error)

type amqpConnection interface {
	openChannel() (amqpChannel, error)
	close() error
}

type amqpChannel interface {
	setQoS(prefetch int) error
	consume(queue string) (<-chan amqp091.Delivery, error)
	notifyClose() <-chan *amqp091.Error
	close() error
}

func amqp091Dial(url string) (amqpConnection, error) {
	conn, err := amqp091.Dial(url)
	if err != nil {
		return nil, err
	}
	return amqp091Connection{conn}, nil
}

type amqp091Connection struct {
	conn *amqp091.Connection
}

func (c amqp091Connection) openChannel() (amqpChannel, error) {
	ch, err := c.conn.Channel()
	if err != nil {
		return nil, err
	}
	return amqp091Channel{channel: ch}, nil
}

func (c amqp091Connection) close() error {
	return c.conn.Close()
}

type amqp091Channel struct {
	channel *amqp091.Channel
}

func (c amqp091Channel) setQoS(prefetch int) error {
	return c.channel.Qos(prefetch, 0, false)
}

func (c amqp091Channel) consume(queue string) (<-chan amqp091.Delivery, error) {

	return c.channel.Consume(queue, "graph-writer-"+queue, false, false, false, false, nil)
}

func (c amqp091Channel) notifyClose() <-chan *amqp091.Error {
	closed := make(chan *amqp091.Error, 1)
	return c.channel.NotifyClose(closed)
}

func (c amqp091Channel) close() error {
	return c.channel.Close()
}

type amqpSource struct {
	conn   amqpConnection
	queues []string
}

func (s *amqpSource) deliveries(ctx context.Context) (<-chan delivery, error) {
	channel, err := s.conn.openChannel()
	if err != nil {
		return nil, fmt.Errorf("graph-writer: abrir canal AMQP: %w", err)
	}

	subs := make([]<-chan amqp091.Delivery, 0, len(s.queues))
	for _, queue := range s.queues {
		deliveries, err := channel.consume(queue)
		if err != nil {
			_ = channel.close()
			return nil, fmt.Errorf("graph-writer: consumir fila %q: %w", queue, err)
		}
		subs = append(subs, deliveries)
	}

	out := make(chan delivery)
	closed := channel.notifyClose()

	go func() {
		defer channel.close()
		defer close(out)

		merged := make(chan delivery)
		for _, deliveries := range subs {
			go func(in <-chan amqp091.Delivery) {
				for {
					select {
					case <-ctx.Done():
						return
					case d, ok := <-in:
						if !ok {
							return
						}
						headers := make(map[string]any, len(d.Headers))
						for key, value := range d.Headers {
							headers[key] = value
						}
						ack := d.Ack
						nack := d.Nack
						select {
						case <-ctx.Done():
							return
						case merged <- delivery{
							body:        d.Body,
							routingKey:  d.RoutingKey,
							headers:     headers,
							redelivered: d.Redelivered,
							ack:         func() error { return ack(false) },
							nack:        func(requeue bool) error { return nack(false, requeue) },
						}:
						}
					}
				}
			}(deliveries)
		}

		for {
			select {
			case <-ctx.Done():
				return
			case err, ok := <-closed:
				if ok && err != nil {
					return
				}
			case d, ok := <-merged:
				if !ok {
					return
				}
				select {
				case <-ctx.Done():
					return
				case out <- d:
				}
			}
		}
	}()

	return out, nil
}

func (s *amqpSource) close() error {
	return s.conn.close()
}

func NewConsumer(
	translator Translator,
	graph graphUpdater,
	metrics *Metrics,
	logger *log.Logger,
	cfg ConsumerConfig,
) *Consumer {
	if cfg.Prefetch < 1 {
		cfg.Prefetch = DefaultPrefetch
	}
	if cfg.MaxAttempts < 1 {
		cfg.MaxAttempts = DefaultMaxAttempts
	}
	if cfg.Graph == "" {
		cfg.Graph = DefaultGraph
	}
	if metrics == nil {
		metrics = NewMetrics()
	}
	if logger == nil {
		logger = log.Default()
	}
	return &Consumer{
		translator: translator,
		graph:      graph,
		metrics:    metrics,
		logger:     logger,
		config:     cfg,
		dial:       amqp091Dial,
		retryBase:  retryBaseBackoff,
		newSource: func(conn amqpConnection, queues []string) deliverySource {
			return &amqpSource{conn: conn, queues: queues}
		},
	}
}

func (c *Consumer) Connected() bool {
	return c.connected.Load()
}

func (c *Consumer) Run(ctx context.Context) error {
	backoff := retryBaseBackoff
	for {
		if err := ctx.Err(); err != nil {
			return nil
		}
		if err := c.runOnce(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			c.metrics.recordBrokerError()
			c.logger.Printf("graph-writer: consumo AMQP interrompido (%v); reconectando em %s", err, backoff)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(backoff):
			}
			backoff = retryBackoffDuration(backoff)
			continue
		}
		backoff = retryBaseBackoff
	}
}

func (c *Consumer) runOnce(ctx context.Context) error {
	conn, err := c.dial(c.config.URL)
	if err != nil {
		return fmt.Errorf("conectar no RabbitMQ: %w", err)
	}
	defer func() { _ = conn.close() }()

	source := c.newSource(conn, c.config.Queues)
	defer func() { _ = source.close() }()

	deliveries, err := source.deliveries(ctx)
	if err != nil {
		return err
	}
	c.connected.Store(true)
	defer c.connected.Store(false)
	c.logger.Printf(
		"graph-writer: consumindo filas %v (prefetch=%d)",
		c.config.Queues, c.config.Prefetch,
	)

	for {
		select {
		case <-ctx.Done():
			return nil
		case d, ok := <-deliveries:
			if !ok {
				return errors.New("canal de entregas encerrado")
			}
			c.process(ctx, d)
		}
	}
}

func (c *Consumer) process(ctx context.Context, d delivery) {
	c.metrics.recordDelivery(d.redelivered)

	event, err := decodeDelivery(d.body, d.headers)
	if err != nil {
		c.reject(ctx, d, fmt.Errorf(
			"decodificar evento (routing_key=%q body=%q): %w",
			d.routingKey, bodyPreview(d.body), err,
		))
		return
	}

	update, err := c.translator.Translate(event, c.config.Graph)
	if err != nil {
		c.reject(ctx, d, fmt.Errorf("traduzir evento: %w", err))
		return
	}

	if strings.TrimSpace(update) != "" {
		if err := c.graph.Update(ctx, update); err != nil {
			c.requeue(ctx, d, event, err)
			return
		}
	}

	if err := d.ack(); err != nil {
		c.metrics.recordBrokerError()
		c.logger.Printf("graph-writer: evento %s aplicado mas ack falhou: %v", event.ID, err)
		return
	}
	c.consecFails.Store(0)
	c.metrics.recordApplied()
	c.logger.Printf(
		"graph-writer: evento %s (%s, agregado=%s/%s) aplicado",
		event.ID, event.EventType, event.AggregateType, event.AggregateID,
	)
}

func (c *Consumer) reject(ctx context.Context, d delivery, cause error) {
	c.metrics.recordFailure()
	c.metrics.recordRejected()
	c.logger.Printf("graph-writer: evento descartado para DLQ: %v", cause)
	if err := d.nack(false); err != nil && ctx.Err() == nil {
		c.metrics.recordBrokerError()
		c.logger.Printf("graph-writer: reject falhou: %v", err)
	}
}

func (c *Consumer) requeue(ctx context.Context, d delivery, event graph_events.Event, cause error) {
	consecutive := c.consecFails.Add(1)
	c.metrics.recordRequeue()
	if consecutive >= uint64(c.config.MaxAttempts) {
		c.metrics.recordRejected()
		c.logger.Printf(
			"graph-writer: evento %s (%s) falhou %d vezes consecutivas (%v); descartando para DLQ",
			event.ID, event.EventType, consecutive, cause,
		)
		if err := d.nack(false); err != nil && ctx.Err() == nil {
			c.metrics.recordBrokerError()
			c.logger.Printf("graph-writer: reject falhou: %v", err)
		}
		c.consecFails.Store(0)
		return
	}

	backoff := retryBackoffWithBase(c.retryBase, consecutive)
	c.logger.Printf(
		"graph-writer: evento %s (%s) falhou (%v); nova tentativa em %s (%d/%d)",
		event.ID, event.EventType, cause, backoff, consecutive, c.config.MaxAttempts,
	)
	select {
	case <-ctx.Done():
	case <-time.After(backoff):
	}
	if err := d.nack(true); err != nil && ctx.Err() == nil {
		c.metrics.recordBrokerError()
		c.logger.Printf("graph-writer: nack falhou: %v", err)
	}
}

func (c *Consumer) consecFailsCount() uint64 {
	return c.consecFails.Load()
}

func decodeDelivery(body []byte, headers map[string]any) (graph_events.Event, error) {
	var envelope graph_events.Envelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return graph_events.Event{}, fmt.Errorf("decodificar envelope: %w", err)
	}

	eventType := envelope.EventType
	if eventType == "" {
		if header, ok := headers["type"]; ok {
			if text, ok := header.(string); ok && text != "" {
				eventType = graph_events.EventType(text)
			}
		}
	}

	event := graph_events.Event{
		ID:            envelope.EventID,
		AggregateType: envelope.Aggregate.Type,
		AggregateID:   envelope.Aggregate.ID,
		EventType:     eventType,
		Payload:       json.RawMessage(body),
		OccurredAt:    envelope.OccurredAt,
	}
	if err := event.Validate(); err != nil {
		return graph_events.Event{}, err
	}
	return event, nil
}

func bodyPreview(body []byte) string {
	const max = 200
	if len(body) > max {
		return string(body[:max]) + "…"
	}
	return string(body)
}

const (
	retryBaseBackoff = 30 * time.Second
	retryMaxBackoff  = time.Hour
)

func retryBackoff(attempt uint64) time.Duration {
	return retryBackoffWithBase(retryBaseBackoff, attempt)
}

func retryBackoffWithBase(base time.Duration, attempt uint64) time.Duration {
	shift := attempt - 1
	if shift > 20 {
		shift = 20
	}
	backoff := base * time.Duration(1<<shift)
	if backoff <= 0 || backoff > retryMaxBackoff {
		return retryMaxBackoff
	}
	return backoff
}

func retryBackoffDuration(current time.Duration) time.Duration {
	next := current * 2
	if next <= 0 || next > retryMaxBackoff {
		return retryMaxBackoff
	}
	return next
}
