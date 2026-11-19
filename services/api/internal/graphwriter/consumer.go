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

// Consumer consome eventos do outbox via RabbitMQ e aplica no grafo.
//
// Substitui o polling em graph_events: a routing key
// bussola.<module>.<aggregate_type> no exchange `cdc` (topic) distribui para
// as filas por módulo/agregado; o consumidor lê com prefetch baixo em canal
// único e confirma (ack) só após aplicar no Fuseki (at-least-once; o tradutor
// SPARQL é idempotente, então redelivery é seguro). O processamento é
// estritamente sequencial, preservando a ordem por agregado.
//
// Falhas determinísticas (envelope inválido, tradução) rejeitam sem requeue e
// caem na DLQ (x-dead-letter-exchange). Falhas transitórias (Fuseki fora)
// devolvem com requeue + backoff; após MaxAttempts consecutivas o evento é
// descartado para a DLQ para não travar a fila atrás de um poison que falhe
// pelo caminho transitório.
type Consumer struct {
	translator Translator
	graph      graphUpdater
	metrics    *Metrics
	logger     *log.Logger
	config     ConsumerConfig

	dial dialFunc
	// newSource monta a fonte de entregas; default é o adapter AMQP real.
	newSource sourceFactory
	// retryBase é a base do backoff entre tentativas (constante em produção,
	// reduzida nos testes).
	retryBase time.Duration

	connected   atomic.Bool
	consecFails atomic.Uint64
}

// ConsumerConfig reúne os parâmetros do consumidor AMQP.
type ConsumerConfig struct {
	// URL de conexão AMQP (ex.: amqp://graph-writer:...@rabbitmq:5672/).
	URL string
	// Filas lidas (bindings por aggregate_type no exchange `cdc`).
	Queues []string
	// PrefetchCount limita mensagens não confirmadas no canal. 1 preserva a
	// ordem global estrita; valores maiores paralelizam mas quebram a ordem.
	Prefetch int
	// MaxAttempts é o número de falhas transitórias consecutivas toleradas
	// antes de descartar o evento para a DLQ.
	MaxAttempts int
	// Graph é o grafo alvo do SPARQL Update.
	Graph string
}

// graphUpdater é o subconjunto do cliente Fuseki usado pelo consumidor.
type graphUpdater interface {
	Update(ctx context.Context, update string) error
}

// delivery é uma mensagem recebida do broker com as confirmações anexadas.
// A abstração permite testar o consumidor sem RabbitMQ.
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

// sourceFactory constrói a fonte de entregas sobre uma conexão aberta.
// Injetável para testes (fakes) e para o adapter AMQP real.
type sourceFactory func(conn amqpConnection, queues []string) deliverySource

// dialFunc conecta no broker. Injetável para testes (fake) e para o dial real.
type dialFunc func(url string) (amqpConnection, error)

// amqpConnection é o subconjunto da conexão AMQP usado pelo consumidor.
type amqpConnection interface {
	openChannel() (amqpChannel, error)
	close() error
}

// amqpChannel é o subconjunto do canal AMQP usado pelo consumidor.
type amqpChannel interface {
	setQoS(prefetch int) error
	consume(queue string) (<-chan amqp091.Delivery, error)
	notifyClose() <-chan *amqp091.Error
	close() error
}

// amqp091Dial é o dial real (amqp091-go). Os adapters convertem os tipos
// concretos nas interfaces acima.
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
	// A tag precisa ser única por canal; reutilizar a mesma tag em filas
	// diferentes no mesmo canal derruba o canal com 530 NOT_ALLOWED.
	return c.channel.Consume(queue, "graph-writer-"+queue, false, false, false, false, nil)
}

func (c amqp091Channel) notifyClose() <-chan *amqp091.Error {
	closed := make(chan *amqp091.Error, 1)
	return c.channel.NotifyClose(closed)
}

func (c amqp091Channel) close() error {
	return c.channel.Close()
}

// amqpSource implementa deliverySource sobre uma conexão AMQP real.
type amqpSource struct {
	conn   amqpConnection
	queues []string
}

func (s *amqpSource) deliveries(ctx context.Context) (<-chan delivery, error) {
	channel, err := s.conn.openChannel()
	if err != nil {
		return nil, fmt.Errorf("graph-writer: abrir canal AMQP: %w", err)
	}

	// Um consumidor por fila, declarado de forma síncrona: falha aqui (fila
	// inexistente, sem permissão) retorna o erro com o nome da fila em vez
	// de apenas encerrar o canal de entregas.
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

		// O fan-in abaixo preserva a ordem de cada fila (canais Go são FIFO)
		// enquanto o loop único processa tudo em sequência. Com prefetch 1,
		// há no máximo uma mensagem não confirmada por vez no canal AMQP.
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

// NewConsumer monta o consumidor. Parâmetros zero recebem os defaults.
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

// Connected informa se há uma conexão AMQP aberta no momento.
func (c *Consumer) Connected() bool {
	return c.connected.Load()
}

// Run consome até o contexto ser cancelado, reconectando com backoff quando a
// conexão cai. Retorna nil apenas no cancelamento.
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

// runOnce conecta, consome sequencialmente e só retorna em erro de conexão
// ou cancelamento. Mensagens processadas são confirmadas uma a uma.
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

// process decodifica, traduz e aplica um evento, confirmando conforme o
// resultado. Falhas de decodificação/validação/tradução são determinísticas
// (repetir não adianta) e vão direto para a DLQ; falhas do Fuseki devolvem
// com requeue + backoff, com disjuntor após MaxAttempts consecutivas.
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

// reject descarta para a DLQ (sem requeue). O broker roteia pela
// x-dead-letter-exchange da fila de origem.
func (c *Consumer) reject(ctx context.Context, d delivery, cause error) {
	c.metrics.recordFailure()
	c.metrics.recordRejected()
	c.logger.Printf("graph-writer: evento descartado para DLQ: %v", cause)
	if err := d.nack(false); err != nil && ctx.Err() == nil {
		c.metrics.recordBrokerError()
		c.logger.Printf("graph-writer: reject falhou: %v", err)
	}
}

// requeue devolve a mensagem com requeue + backoff. Após MaxAttempts falhas
// transitórias consecutivas, assume poison pelo caminho transitório e
// descarta para a DLQ em vez de travar a fila.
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

// decodeDelivery reconstrói o Event a partir da mensagem AMQP. O corpo é o
// envelope JSON (payload do outbox); o event_type vem do próprio envelope,
// com fallback para o header `type` (legado: o sink antigo propagava a
// coluna como header).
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

// bodyPreview devolve até 200 bytes do corpo para diagnóstico no log de
// rejeição. Evita despejar payloads inteiros no log.
func bodyPreview(body []byte) string {
	const max = 200
	if len(body) > max {
		return string(body[:max]) + "…"
	}
	return string(body)
}

// retryBaseBackoff é o intervalo antes da segunda tentativa. A cada falha
// o intervalo dobra até retryMaxBackoff.
const (
	retryBaseBackoff = 30 * time.Second
	retryMaxBackoff  = time.Hour
)

// retryBackoff calcula o intervalo antes da próxima tentativa. attempt é o
// número de falhas consecutivas (1 na primeira falha).
func retryBackoff(attempt uint64) time.Duration {
	return retryBackoffWithBase(retryBaseBackoff, attempt)
}

// retryBackoffWithBase é a forma parametrizável (testes usam base mínima).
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

// retryBackoffDuration dobra o intervalo atual até retryMaxBackoff (usado no
// loop de reconexão com o broker).
func retryBackoffDuration(current time.Duration) time.Duration {
	next := current * 2
	if next <= 0 || next > retryMaxBackoff {
		return retryMaxBackoff
	}
	return next
}
