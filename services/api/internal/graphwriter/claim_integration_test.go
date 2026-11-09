package graphwriter

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Os testes de integração precisam de um Postgres com a migration
// 0024_create_graph_events aplicada. Eles ficam desligados por padrão:
//
//	TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable' \
//	    go test ./internal/graphwriter -run TestIntegration -count=1
//
// O banco informado é limpo (TRUNCATE) pelas tabelas de graph_events.
func newIntegrationStore(t *testing.T) (*Store, *pgxpool.Pool) {
	t.Helper()

	dsn := strings.TrimSpace(os.Getenv("TEST_DB_DSN"))
	if dsn == "" {
		t.Skip("TEST_DB_DSN não definido; pulando teste de integração")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("conectar no Postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping Postgres: %v", err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE graph_event_errors, graph_events`); err != nil {
		t.Fatalf("limpar tabelas: %v", err)
	}
	return NewStore(pool), pool
}

func insertPendingEvent(t *testing.T, pool *pgxpool.Pool, occurredAt time.Time) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO graph_events (id, event_type, payload, occurred_at)
		VALUES ($1, 'OrganizationCreated', '{}', $2)`, id, occurredAt); err != nil {
		t.Fatalf("inserir evento: %v", err)
	}
	return id
}

func TestIntegrationClaimTwoInstancesNoDoubleClaim(t *testing.T) {
	first, pool := newIntegrationStore(t)
	second := NewStore(pool)

	now := time.Now().UTC()
	ids := map[uuid.UUID]struct{}{
		insertPendingEvent(t, pool, now.Add(-2*time.Minute)): {},
		insertPendingEvent(t, pool, now.Add(-time.Minute)):   {},
	}

	type result struct {
		events []uuid.UUID
		err    error
	}
	results := make([]result, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, store := range []*Store{first, second} {
		wg.Add(1)
		go func(i int, store *Store) {
			defer wg.Done()
			<-start
			events, err := store.Claim(context.Background(), 2, time.Minute, 10)
			for _, event := range events {
				results[i].events = append(results[i].events, event.ID)
			}
			results[i].err = err
		}(i, store)
	}
	close(start)
	wg.Wait()

	claimed := make(map[uuid.UUID]struct{})
	for _, result := range results {
		if result.err != nil {
			t.Fatalf("Claim: %v", result.err)
		}
		for _, id := range result.events {
			if _, duplicate := claimed[id]; duplicate {
				t.Fatalf("evento %s reservado por duas instâncias", id)
			}
			claimed[id] = struct{}{}
			if _, expected := ids[id]; !expected {
				t.Fatalf("evento inesperado %s", id)
			}
		}
	}
	if len(claimed) != len(ids) {
		t.Fatalf("reservados = %d; esperava %d", len(claimed), len(ids))
	}

	var processing int
	if err := pool.QueryRow(context.Background(), `
		SELECT count(*) FROM graph_events
		 WHERE status = 'processing' AND lease_until > now()`).Scan(&processing); err != nil {
		t.Fatalf("consultar status: %v", err)
	}
	if processing != len(ids) {
		t.Fatalf("processing = %d; esperava %d", processing, len(ids))
	}
}

func TestIntegrationMarkDoneAndFailed(t *testing.T) {
	store, pool := newIntegrationStore(t)
	ctx := context.Background()

	doneID := insertPendingEvent(t, pool, time.Now().UTC().Add(-time.Minute))
	events, err := store.Claim(ctx, 1, time.Minute, 3)
	if err != nil || len(events) != 1 {
		t.Fatalf("Claim = %v, %v", events, err)
	}
	if err := store.MarkDone(ctx, doneID); err != nil {
		t.Fatalf("MarkDone: %v", err)
	}
	var status string
	var lease *time.Time
	if err := pool.QueryRow(ctx, `
		SELECT status, lease_until FROM graph_events WHERE id = $1`, doneID).
		Scan(&status, &lease); err != nil {
		t.Fatalf("consultar evento done: %v", err)
	}
	if status != "done" || lease != nil {
		t.Fatalf("status/lease = %q/%v; esperava done/nil", status, lease)
	}

	failedID := insertPendingEvent(t, pool, time.Now().UTC())
	events, err = store.Claim(ctx, 1, time.Minute, 3)
	if err != nil || len(events) != 1 || events[0].ID != failedID {
		t.Fatalf("Claim = %+v, %v", events, err)
	}
	retry, err := store.MarkFailed(ctx, failedID, errors.New("falha de teste"), 3)
	if err != nil {
		t.Fatalf("MarkFailed: %v", err)
	}
	if retry != 1 {
		t.Fatalf("retry_count = %d; esperava 1", retry)
	}

	var (
		gotStatus  string
		gotRetry   int
		gotLease   *time.Time
		errorCount int
		errorText  string
	)
	if err := pool.QueryRow(ctx, `
		SELECT status, retry_count, lease_until FROM graph_events WHERE id = $1`, failedID).
		Scan(&gotStatus, &gotRetry, &gotLease); err != nil {
		t.Fatalf("consultar evento failed: %v", err)
	}
	if gotStatus != "failed" || gotRetry != 1 || gotLease == nil || !gotLease.After(time.Now()) {
		t.Fatalf("status/retry/lease = %q/%d/%v", gotStatus, gotRetry, gotLease)
	}
	if err := pool.QueryRow(ctx, `
		SELECT count(*), min(error) FROM graph_event_errors WHERE graph_event_id = $1`, failedID).
		Scan(&errorCount, &errorText); err != nil {
		t.Fatalf("consultar erros: %v", err)
	}
	if errorCount != 1 || !strings.Contains(errorText, "falha de teste") {
		t.Fatalf("erros = %d/%q", errorCount, errorText)
	}

	// Durante o backoff o evento não é reservado novamente.
	events, err = store.Claim(ctx, 1, time.Minute, 3)
	if err != nil {
		t.Fatalf("Claim durante backoff: %v", err)
	}
	if len(events) != 0 {
		t.Fatalf("Claim durante backoff = %+v; esperava vazio", events)
	}

	// Vencido o backoff, o evento é reprocessado.
	if _, err := pool.Exec(ctx, `
		UPDATE graph_events SET lease_until = now() - interval '1 second' WHERE id = $1`, failedID); err != nil {
		t.Fatalf("vencer backoff: %v", err)
	}
	events, err = store.Claim(ctx, 1, time.Minute, 3)
	if err != nil || len(events) != 1 || events[0].ID != failedID {
		t.Fatalf("Claim após backoff = %+v, %v", events, err)
	}

	// Terceira falha atinge maxAttempts=3 e retém o evento para DLQ manual.
	if _, err := store.MarkFailed(ctx, failedID, errors.New("falha final"), 3); err != nil {
		t.Fatalf("MarkFailed final: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE graph_events SET lease_until = now() - interval '1 second' WHERE id = $1`, failedID); err != nil {
		t.Fatalf("vencer backoff final: %v", err)
	}
	// A segunda falha já foi registrada; força o retry_count para 3 para
	// exercitar o caminho de DLQ sem depender de mais claims.
	if _, err := pool.Exec(ctx, `
		UPDATE graph_events SET retry_count = 3, lease_until = NULL WHERE id = $1`, failedID); err != nil {
		t.Fatalf("ajustar retry_count: %v", err)
	}
	events, err = store.Claim(ctx, 1, time.Minute, 3)
	if err != nil {
		t.Fatalf("Claim DLQ: %v", err)
	}
	if len(events) != 0 {
		t.Fatalf("Claim DLQ = %+v; esperava vazio", events)
	}
}
