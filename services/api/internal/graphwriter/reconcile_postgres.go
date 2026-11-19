package graphwriter

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

// ReconcileStore grava os eventos de reparo nas outboxes. O reconciliador
// gera Created/Updated e nunca escreve no Fuseki: os eventos entram na fila
// do CDC e o consumidor AMQP os aplica com o mesmo tradutor e a mesma
// idempotência.
//
// Roteamento por módulo: eventos de agregados do `lattes` vão para
// lattes.outbox, os demais (registry) para registry.outbox — o mesmo critério
// dos stores de domínio, para a routing key do Conduit
// (bussola.<module>.<aggregate_type>) continuar válida no reparo.
type ReconcileStore struct {
	pool *pgxpool.Pool
}

// NewReconcileStore cria o adapter.
func NewReconcileStore(pool *pgxpool.Pool) *ReconcileStore {
	return &ReconcileStore{pool: pool}
}

var _ ReconcileEventQueue = (*ReconcileStore)(nil)

// Enqueue insere os eventos em uma única transação. Se qualquer evento for
// inválido ou a inserção falhar, nada é gravado.
func (s *ReconcileStore) Enqueue(
	ctx context.Context,
	events []graph_events.Event,
) (int, error) {
	if len(events) == 0 {
		return 0, nil
	}
	for index, event := range events {
		if event.ID == uuid.Nil {
			return 0, fmt.Errorf("graph-writer: evento de reparo %d sem id", index)
		}
		if err := event.Validate(); err != nil {
			return 0, fmt.Errorf("graph-writer: evento de reparo %d inválido: %w", index, err)
		}
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, fmt.Errorf("graph-writer: iniciar reparo: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	inserted := 0
	for _, event := range events {
		aggregateType, aggregateID, eventType := event.Outbox()
		table := reconcileOutboxTable(aggregateType)
		_, err := tx.Exec(ctx, `
			INSERT INTO `+table+` (id, aggregate_type, aggregate_id, type, payload)
			VALUES ($1, $2, $3, $4, $5)`,
			event.ID, aggregateType, aggregateID, eventType, event.Payload,
		)
		if err != nil {
			return 0, fmt.Errorf(
				"graph-writer: reemitir evento %s (%s): %w",
				event.ID, event.EventType, err,
			)
		}
		inserted++
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("graph-writer: commit do reparo: %w", err)
	}
	return inserted, nil
}

// reconcileOutboxTable escolhe a outbox do módulo dono do agregado, com o
// mesmo critério dos stores de domínio: `lattes` publica em lattes.outbox,
// `registry` em registry.outbox.
func reconcileOutboxTable(aggregateType string) string {
	switch graph_events.AggregateType(aggregateType) {
	case graph_events.AggregateProfessorLattesIdentity,
		graph_events.AggregateProfessorLattesCurriculum:
		return "lattes.outbox"
	default:
		return "registry.outbox"
	}
}
