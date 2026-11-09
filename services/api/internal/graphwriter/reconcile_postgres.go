package graphwriter

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

// ReconcileStore grava os eventos de reparo em graph_events. O reconciliador
// nunca escreve no Fuseki: os eventos entram como pending e são consumidos
// pelo Worker normal, com o mesmo tradutor e a mesma idempotência.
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
		_, err := tx.Exec(ctx, `
			INSERT INTO graph_events (id, event_type, payload, occurred_at)
			VALUES ($1, $2, $3, $4)`,
			event.ID, string(event.EventType), event.Payload, event.OccurredAt,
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
