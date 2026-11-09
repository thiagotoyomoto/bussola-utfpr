package graphwriter

import (
	"context"
	"io"
	"log"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

// Testes de integração do reconciliador. Precisam de um Postgres com as
// migrations aplicadas (até a 0024):
//
//	TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable' \
//	    go test ./internal/graphwriter -run TestIntegrationReconcile -count=1
//
// O grafo é um fake vazio: todos os registros ativos do Postgres devem ser
// reemitidos em graph_events para o Worker hidratar o grafo.
func TestIntegrationReconcileEnqueuesRepairs(t *testing.T) {
	pool := backfillIntegrationPool(t)
	insertBackfillFixture(t, pool)

	graph := &fakeReconcileGraph{
		byAggregate: map[graph_events.AggregateType]map[uuid.UUID]time.Time{},
	}
	queue := NewReconcileStore(pool)
	reconciler, err := NewReconciler(
		NewBackfillStore(pool), graph, queue, log.New(io.Discard, "", 0),
	)
	if err != nil {
		t.Fatalf("NewReconciler: %v", err)
	}

	report, err := reconciler.Run(context.Background(), ReconcileOptions{
		Graph:  BackfillTestGraph,
		Repair: true,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Repaired == 0 {
		t.Fatal("esperava eventos de reparo para um grafo vazio")
	}

	var pending int64
	if err := pool.QueryRow(context.Background(), `
		SELECT count(*) FROM graph_events WHERE status = 'pending'`).Scan(&pending); err != nil {
		t.Fatalf("contar graph_events: %v", err)
	}
	if pending != int64(report.Repaired) {
		t.Fatalf("pending = %d; esperava %d", pending, report.Repaired)
	}

	rows, err := pool.Query(context.Background(), `
		SELECT DISTINCT event_type FROM graph_events ORDER BY event_type`)
	if err != nil {
		t.Fatalf("consultar event_types: %v", err)
	}
	defer rows.Close()
	types := make(map[string]struct{})
	for rows.Next() {
		var eventType string
		if err := rows.Scan(&eventType); err != nil {
			t.Fatalf("ler event_type: %v", err)
		}
		types[eventType] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterar event_types: %v", err)
	}
	for _, want := range []string{
		string(graph_events.OrganizationCreated),
		string(graph_events.OrganizationalUnitCreated),
		string(graph_events.AcademicTermCreated),
		string(graph_events.ProfessorCreated),
		string(graph_events.ProfessorAvailabilityUpdated),
		string(graph_events.TccThemeCreated),
		string(graph_events.ProfessorLattesIdentityUpserted),
		string(graph_events.ProfessorLattesCurriculumUpserted),
	} {
		if _, ok := types[want]; !ok {
			t.Fatalf("event_type %q ausente; encontrados %v", want, types)
		}
	}
}
