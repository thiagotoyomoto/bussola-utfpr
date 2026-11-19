package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

type eventPublisher func(ctx context.Context, tx pgx.Tx, event graph_events.Event) error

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

func (s *Postgres) publishEvent(ctx context.Context, tx pgx.Tx, event graph_events.Event) error {
	if s.publish == nil {
		return insertOutboxEvent(ctx, tx, event)
	}
	return s.publish(ctx, tx, event)
}

func eventTime(createdAt time.Time, updatedAt *time.Time) time.Time {
	if updatedAt != nil && !updatedAt.IsZero() {
		return updatedAt.UTC()
	}
	return createdAt.UTC()
}
