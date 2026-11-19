package reconcile

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

func newIntegrationStore(t *testing.T) *Store {
	t.Helper()

	dsn := strings.TrimSpace(os.Getenv("TEST_DB_DSN"))
	if dsn == "" {
		t.Skip("TEST_DB_DSN não definido; pulando teste de integração")
	}

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("conectar: %v", err)
	}
	t.Cleanup(pool.Close)
	return NewStore(pool)
}

var missingProfessorID = uuid.MustParse("0190a1b2-c3d4-4e5f-a6b7-ffffffffffff")

func TestIntegrationSnapshotAggregates(t *testing.T) {
	store := newIntegrationStore(t)

	for _, aggregate := range Aggregates() {
		events, err := store.Snapshot(context.Background(), aggregate)
		if err != nil {
			t.Fatalf("snapshot %s: %v", aggregate, err)
		}
		t.Logf("snapshot %s: %d eventos", aggregate, len(events))
		for _, event := range events {
			if err := event.Validate(); err != nil {
				t.Fatalf("snapshot %s: evento inválido: %v", aggregate, err)
			}
		}
	}
}

func TestIntegrationRepairNotFound(t *testing.T) {
	store := newIntegrationStore(t)

	_, err := store.Repair(
		context.Background(),
		graph_events.AggregateProfessor,
		missingProfessorID,
		graph_events.ProfessorUpdated,
	)
	if err == nil {
		t.Fatal("reparo de chave inexistente passou")
	}
}

func TestIntegrationRepairInvalidEventType(t *testing.T) {
	store := newIntegrationStore(t)

	_, err := store.Repair(
		context.Background(),
		graph_events.AggregateProfessor,
		missingProfessorID,
		graph_events.OrganizationUpdated,
	)
	if err == nil {
		t.Fatal("reparo com event_type de outro agregado passou")
	}
}
