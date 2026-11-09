package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

// eventPublisher persiste um evento de domínio na mesma transação da escrita.
// É injetável para que os testes de integração simulem falhas de publicação e
// comprovem o rollback atômico.
type eventPublisher func(ctx context.Context, tx pgx.Tx, event graph_events.Event) error

// insertGraphEvent grava o envelope completo em graph_events. O agregado e o
// contrato ficam dentro do payload JSONB; event_type é apenas um atalho para
// consulta/monitoramento do consumidor.
func insertGraphEvent(ctx context.Context, tx pgx.Tx, event graph_events.Event) error {
	if err := event.Validate(); err != nil {
		return fmt.Errorf("lattes: validar graph event: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO graph_events (id, event_type, payload, occurred_at)
		VALUES ($1, $2, $3, $4)`,
		event.ID, string(event.EventType), event.Payload, event.OccurredAt,
	); err != nil {
		return fmt.Errorf("lattes: publicar graph event %s: %w", event.EventType, err)
	}
	return nil
}

// publishEvent aciona o publicador configurado. A falha retorna erro ao
// chamador antes do Commit, abortando a transação da escrita.
func (s *Postgres) publishEvent(ctx context.Context, tx pgx.Tx, event graph_events.Event) error {
	if s.publish == nil {
		return insertGraphEvent(ctx, tx, event)
	}
	return s.publish(ctx, tx, event)
}

// eventTime escolhe o timestamp que vira occurred_at/dcterms:modified: a
// coluna updated_at do Postgres, com fallback para created_at quando a linha
// ainda não foi atualizada.
func eventTime(createdAt time.Time, updatedAt *time.Time) time.Time {
	if updatedAt != nil && !updatedAt.IsZero() {
		return updatedAt.UTC()
	}
	return createdAt.UTC()
}
