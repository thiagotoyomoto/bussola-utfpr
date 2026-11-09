package graphwriter

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

// WorkerConfig isola os parâmetros do loop de polling.
type WorkerConfig struct {
	PollInterval time.Duration
	BatchSize    int
	Lease        time.Duration
	MaxAttempts  int
	Graph        string
}

// eventStore é o subconjunto de Store usado pelo worker. A interface permite
// testar o loop sem Postgres.
type eventStore interface {
	Claim(ctx context.Context, batchSize int, lease time.Duration, maxAttempts int) ([]graph_events.Event, error)
	MarkDone(ctx context.Context, id uuid.UUID) error
	MarkFailed(ctx context.Context, id uuid.UUID, cause error, maxAttempts int) (int, error)
}

// graphUpdater é o subconjunto do cliente Fuseki usado pelo worker.
type graphUpdater interface {
	Update(ctx context.Context, update string) error
}

// Worker consome graph_events por polling e aplica os eventos no grafo.
type Worker struct {
	store      eventStore
	translator Translator
	graph      graphUpdater
	metrics    *Metrics
	logger     *log.Logger
	config     WorkerConfig
}

// NewWorker monta o worker. Parâmetros zero recebem os defaults.
func NewWorker(
	store eventStore,
	translator Translator,
	graph graphUpdater,
	metrics *Metrics,
	logger *log.Logger,
	cfg WorkerConfig,
) *Worker {
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = DefaultPollInterval
	}
	if cfg.BatchSize < 1 {
		cfg.BatchSize = DefaultBatchSize
	}
	if cfg.Lease <= 0 {
		cfg.Lease = DefaultLease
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
	return &Worker{
		store:      store,
		translator: translator,
		graph:      graph,
		metrics:    metrics,
		logger:     logger,
		config:     cfg,
	}
}

// Run executa uma rodada imediatamente e depois a cada PollInterval até o
// contexto ser cancelado. Erros de infraestrutura (ex.: Postgres fora) são
// logados e contabilizados; o processo continua tentando na próxima rodada.
func (w *Worker) Run(ctx context.Context) error {
	ticker := time.NewTicker(w.config.PollInterval)
	defer ticker.Stop()

	for {
		w.metrics.recordPoll()
		if err := w.RunOnce(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			w.metrics.recordPollError()
			w.logger.Printf("graph-writer: rodada de polling falhou: %v", err)
		}

		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// RunOnce faz um claim e processa o lote em ordem de occurred_at/id. Retorna
// erro apenas quando o claim falha; falhas de eventos individuais viram
// status failed e graph_event_errors.
func (w *Worker) RunOnce(ctx context.Context) error {
	events, err := w.store.Claim(ctx, w.config.BatchSize, w.config.Lease, w.config.MaxAttempts)
	if err != nil {
		return err
	}
	w.metrics.recordClaim(len(events))

	for _, event := range events {
		if err := ctx.Err(); err != nil {
			return nil
		}
		w.process(ctx, event)
	}
	return nil
}

// process aplica um evento e marca done. Qualquer falha na validação, na
// tradução ou no Fuseki leva a MarkFailed, que incrementa retry_count e grava
// o erro em graph_event_errors.
func (w *Worker) process(ctx context.Context, event graph_events.Event) {
	envelope, err := prepareEvent(&event)
	if err != nil {
		w.fail(ctx, event, fmt.Errorf("validar envelope: %w", err))
		return
	}

	update, err := w.translator.Translate(event, w.config.Graph)
	if err != nil {
		w.fail(ctx, event, fmt.Errorf("traduzir evento: %w", err))
		return
	}

	if strings.TrimSpace(update) != "" {
		if err := w.graph.Update(ctx, update); err != nil {
			w.fail(ctx, event, err)
			return
		}
	}

	if err := w.store.MarkDone(ctx, event.ID); err != nil {
		w.metrics.recordPollError()
		w.logger.Printf(
			"graph-writer: evento %s (%s, agregado=%s/%s) aplicado, mas não foi marcado done: %v",
			event.ID, event.EventType, envelope.Aggregate.Type, envelope.Aggregate.ID, err,
		)
		return
	}

	w.metrics.recordApplied()
	w.logger.Printf(
		"graph-writer: evento %s (%s, agregado=%s/%s) aplicado",
		event.ID, event.EventType, envelope.Aggregate.Type, envelope.Aggregate.ID,
	)
}

func (w *Worker) fail(ctx context.Context, event graph_events.Event, cause error) {
	w.metrics.recordFailure()

	retryCount, err := w.store.MarkFailed(ctx, event.ID, cause, w.config.MaxAttempts)
	if err != nil {
		w.metrics.recordPollError()
		w.logger.Printf(
			"graph-writer: evento %s (%s) falhou (%v) e não foi marcado failed: %v",
			event.ID, event.EventType, cause, err,
		)
		return
	}

	if retryCount >= w.config.MaxAttempts {
		w.logger.Printf(
			"graph-writer: evento %s (%s, agregado=%s/%s) falhou %d/%d vezes: %v; retido para DLQ manual",
			event.ID, event.EventType, event.AggregateType, event.AggregateID,
			retryCount, w.config.MaxAttempts, cause,
		)
		return
	}

	w.logger.Printf(
		"graph-writer: evento %s (%s, agregado=%s/%s) falhou %d/%d vezes: %v; nova tentativa após %s",
		event.ID, event.EventType, event.AggregateType, event.AggregateID,
		retryCount, w.config.MaxAttempts, cause, retryBackoff(retryCount),
	)
}

// prepareEvent decodifica o envelope, preenche os atalhos de agregado e valida
// o contrato (event_version, event_id, producer, occurred_at, data/updated_at
// e deleted_at) antes de chamar o tradutor.
func prepareEvent(event *graph_events.Event) (graph_events.Envelope, error) {
	envelope, err := event.Envelope()
	if err != nil {
		return graph_events.Envelope{}, err
	}
	event.AggregateType = envelope.Aggregate.Type
	event.AggregateID = envelope.Aggregate.ID
	if err := event.Validate(); err != nil {
		return envelope, err
	}
	return envelope, nil
}
