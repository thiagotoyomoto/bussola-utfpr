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

// insertOutboxEvent grava o envelope em lattes.outbox na mesma transação da
// escrita. O módulo `lattes` publica somente na sua outbox própria, nunca em
// public.outbox.
// As colunas aggregate_type/aggregate_id/type espelham o envelope e servem ao
// roteamento do CDC (routing key bussola.lattes.<aggregate_type>); o contrato
// completo fica em payload.
func insertOutboxEvent(ctx context.Context, tx pgx.Tx, event graph_events.Event) error {
	if err := event.Validate(); err != nil {
		return fmt.Errorf("lattes: validar outbox event: %w", err)
	}

	aggregateType, aggregateID, eventType := event.Outbox()
	if _, err := tx.Exec(ctx, `
		INSERT INTO lattes.outbox (id, aggregate_type, aggregate_id, type, payload)
		VALUES ($1, $2, $3, $4, $5)`,
		event.ID, aggregateType, aggregateID, eventType, event.Payload,
	); err != nil {
		return fmt.Errorf("lattes: publicar outbox event %s: %w", event.EventType, err)
	}
	return nil
}

// publishEvent aciona o publicador configurado. A falha retorna erro ao
// chamador antes do Commit, abortando a transação da escrita.
func (s *Postgres) publishEvent(ctx context.Context, tx pgx.Tx, event graph_events.Event) error {
	if s.publish == nil {
		return insertOutboxEvent(ctx, tx, event)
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
