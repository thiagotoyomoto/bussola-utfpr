// Package consumer consome os eventos de área do conhecimento publicados pelo
// módulo `lattes` e grava a réplica local em `knowledge_area`.
//
// O `lattes` publica cada nó como evento `KnowledgeAreaUpserted`
// (aggregate_type `knowledge_area`) em `lattes.outbox`; o Conduit replica via
// routing key `bussola.lattes.knowledge_area` para a fila
// `bussola.registry.lattes.knowledge_area`. O consumo é sequencial com
// reconexão automática; a gravação é upsert por id (redelivery é seguro).
//
// Falhas determinísticas (envelope inválido, agregado inesperado) rejeitam
// sem requeue e caem na DLQ (x-dead-letter-exchange). Falhas transitórias
// (Postgres fora) devolvem com requeue + backoff; após MaxAttempts seguidas o
// evento é descartado para a DLQ para não travar a fila.
package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/rabbitmq/amqp091-go"

	"br.edu.utfpr.bussola/api/internal/graph_events"
	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

// Defaults do consumer.
const (
	DefaultQueue       = "bussola.registry.lattes.knowledge_area"
	DefaultPrefetch    = 1
	DefaultMaxAttempts = 10
)

// Store é a porta de persistência usada pelo consumer (subconjunto de
// domain.Store para não acoplar o consumo ao restante do módulo).
type Store interface {
	UpsertKnowledgeArea(ctx context.Context, area domain.KnowledgeArea) (*domain.KnowledgeArea, error)
}

// Config reúne os parâmetros do consumer.
type Config struct {
	URL         string
	Queue       string
	Prefetch    int
	MaxAttempts int
}

// Consumer consome a fila de áreas do conhecimento.
type Consumer struct {
	store  Store
	logger *log.Logger
	config Config

	dial      func(url string) (*amqp091.Connection, error)
	retryBase time.Duration

	consecFails uint64
}

// NewConsumer monta o consumer. Parâmetros zero recebem os defaults.
func NewConsumer(store Store, logger *log.Logger, cfg Config) *Consumer {
	if cfg.Queue == "" {
		cfg.Queue = DefaultQueue
	}
	if cfg.Prefetch < 1 {
		cfg.Prefetch = DefaultPrefetch
	}
	if cfg.MaxAttempts < 1 {
		cfg.MaxAttempts = DefaultMaxAttempts
	}
	if logger == nil {
		logger = log.Default()
	}
	return &Consumer{
		store:     store,
		logger:    logger,
		config:    cfg,
		dial:      amqp091.Dial,
		retryBase: 5 * time.Second,
	}
}

// Run consome até o contexto ser cancelado, reconectando com backoff quando a
// conexão cai. Retorna nil apenas no cancelamento.
func (c *Consumer) Run(ctx context.Context) error {
	backoff := c.retryBase
	for {
		if err := ctx.Err(); err != nil {
			return nil
		}
		if err := c.runOnce(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			c.logger.Printf("registry: consumo knowledge_area interrompido (%v); reconectando em %s", err, backoff)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(backoff):
			}
			backoff *= 2
			if backoff > time.Minute {
				backoff = time.Minute
			}
			continue
		}
		backoff = c.retryBase
	}
}

func (c *Consumer) runOnce(ctx context.Context) error {
	conn, err := c.dial(c.config.URL)
	if err != nil {
		return fmt.Errorf("conectar no RabbitMQ: %w", err)
	}
	defer func() { _ = conn.Close() }()

	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("abrir canal AMQP: %w", err)
	}
	defer func() { _ = ch.Close() }()

	if err := ch.Qos(c.config.Prefetch, 0, false); err != nil {
		return fmt.Errorf("configurar prefetch: %w", err)
	}
	deliveries, err := ch.Consume(c.config.Queue, "registry-knowledge-area", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consumir fila %q: %w", c.config.Queue, err)
	}
	c.logger.Printf("registry: consumindo fila %s (prefetch=%d)", c.config.Queue, c.config.Prefetch)

	closed := ch.NotifyClose(make(chan *amqp091.Error, 1))
	for {
		select {
		case <-ctx.Done():
			return nil
		case err, ok := <-closed:
			if ok && err != nil {
				return err
			}
			return fmt.Errorf("canal AMQP encerrado")
		case d, ok := <-deliveries:
			if !ok {
				return fmt.Errorf("canal de entregas encerrado")
			}
			c.process(ctx, ch, d)
		}
	}
}

// process decodifica, valida e grava um evento, confirmando conforme o
// resultado.
func (c *Consumer) process(ctx context.Context, ch *amqp091.Channel, d amqp091.Delivery) {
	area, err := decodeKnowledgeArea(d.Body, d.RoutingKey)
	if err != nil {
		c.reject(ch, d, err)
		return
	}

	if _, err := c.store.UpsertKnowledgeArea(ctx, area); err != nil {
		c.requeue(ctx, ch, d, err)
		return
	}

	if err := d.Ack(false); err != nil {
		c.logger.Printf("registry: knowledge_area %s gravada mas ack falhou: %v", area.ID, err)
		return
	}
	c.consecFails = 0
	c.logger.Printf("registry: knowledge_area %s (%s) replicada", area.ID, area.Path)
}

// reject descarta para a DLQ (sem requeue).
func (c *Consumer) reject(ch *amqp091.Channel, d amqp091.Delivery, cause error) {
	preview := string(d.Body)
	if len(preview) > 200 {
		preview = preview[:200] + "…"
	}
	c.logger.Printf("registry: evento knowledge_area descartado para DLQ: %v (routing_key=%q body=%q)", cause, d.RoutingKey, preview)
	if err := d.Nack(false, false); err != nil {
		c.logger.Printf("registry: reject falhou: %v", err)
	}
}

// requeue devolve com requeue + backoff; após MaxAttempts descarta para a DLQ.
func (c *Consumer) requeue(ctx context.Context, ch *amqp091.Channel, d amqp091.Delivery, cause error) {
	c.consecFails++
	if c.consecFails >= uint64(c.config.MaxAttempts) {
		c.logger.Printf("registry: knowledge_area falhou %d vezes (%v); descartando para DLQ", c.consecFails, cause)
		c.consecFails = 0
		if err := d.Nack(false, false); err != nil {
			c.logger.Printf("registry: reject falhou: %v", err)
		}
		return
	}
	backoff := c.retryBase * (1 << (c.consecFails - 1))
	if backoff > time.Minute {
		backoff = time.Minute
	}
	c.logger.Printf("registry: falha transitória (%v); nova tentativa em %s (%d/%d)", cause, backoff, c.consecFails, c.config.MaxAttempts)
	select {
	case <-ctx.Done():
	case <-time.After(backoff):
	}
	if err := d.Nack(false, true); err != nil {
		c.logger.Printf("registry: nack falhou: %v", err)
	}
}

// decodeKnowledgeArea reconstrói a área a partir da mensagem AMQP. O corpo é
// o envelope JSON (payload do outbox); o routing key confirma a origem.
func decodeKnowledgeArea(body []byte, routingKey string) (domain.KnowledgeArea, error) {
	var envelope graph_events.Envelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return domain.KnowledgeArea{}, fmt.Errorf("decodificar envelope: %w", err)
	}
	if envelope.Aggregate.Type != graph_events.AggregateKnowledgeArea {
		return domain.KnowledgeArea{}, fmt.Errorf("aggregate type %q inesperado; esperava %q", envelope.Aggregate.Type, graph_events.AggregateKnowledgeArea)
	}

	event := graph_events.Event{
		ID:            envelope.EventID,
		AggregateType: envelope.Aggregate.Type,
		AggregateID:   envelope.Aggregate.ID,
		EventType:     envelope.EventType,
		Payload:       json.RawMessage(body),
		OccurredAt:    envelope.OccurredAt,
	}
	if err := event.Validate(); err != nil {
		return domain.KnowledgeArea{}, err
	}

	var data graph_events.KnowledgeAreaData
	envelopeData, err := event.Envelope()
	if err != nil {
		return domain.KnowledgeArea{}, err
	}
	if err := json.Unmarshal(envelopeData.Data, &data); err != nil {
		return domain.KnowledgeArea{}, fmt.Errorf("decodificar data: %w", err)
	}
	if data.ID != envelope.Aggregate.ID {
		return domain.KnowledgeArea{}, fmt.Errorf("id do data (%s) diverge do aggregate (%s)", data.ID, envelope.Aggregate.ID)
	}

	return domain.KnowledgeArea{
		ID:         data.ID,
		Name:       data.Name,
		Normalized: data.Normalized,
		ParentID:   data.ParentID,
		Level:      data.Level,
		Path:       data.Path,
	}, nil
}
