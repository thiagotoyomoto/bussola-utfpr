package graphwriter

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

type fakeReconcileGraph struct {
	byAggregate map[graph_events.AggregateType]map[uuid.UUID]time.Time
	err         error
	calls       []graph_events.AggregateType
}

func (f *fakeReconcileGraph) Subjects(
	_ context.Context,
	_ string,
	_ string,
	pattern string,
) (map[uuid.UUID]time.Time, error) {
	aggregate, ok := reconcileAggregateForPattern(pattern)
	if !ok {
		return nil, errors.New("padrão SPARQL inesperado: " + pattern)
	}
	f.calls = append(f.calls, aggregate)
	if f.err != nil {
		return nil, f.err
	}
	return f.byAggregate[aggregate], nil
}

func reconcileAggregateForPattern(pattern string) (graph_events.AggregateType, bool) {
	for _, step := range reconcileSteps() {
		if step.pattern == pattern {
			return step.aggregate, true
		}
	}
	return "", false
}

type fakeReconcileQueue struct {
	events []graph_events.Event
	err    error
}

func (f *fakeReconcileQueue) Enqueue(_ context.Context, events []graph_events.Event) (int, error) {
	if f.err != nil {
		return 0, f.err
	}
	f.events = append(f.events, events...)
	return len(events), nil
}

// upToDateSubjects reproduz no grafo o estado do fakeBackfillSource: todos os
// sujeitos presentes com o mesmo updated_at do Postgres.
func upToDateSubjects(t *testing.T, source *fakeBackfillSource) map[graph_events.AggregateType]map[uuid.UUID]time.Time {
	t.Helper()
	result := make(map[graph_events.AggregateType]map[uuid.UUID]time.Time)
	for _, step := range reconcileSteps() {
		events, err := step.load(context.Background(), source)
		if err != nil {
			t.Fatalf("carregar %s: %v", step.aggregate, err)
		}
		snapshots, err := snapshotsByKey(step, events)
		if err != nil {
			t.Fatalf("normalizar %s: %v", step.aggregate, err)
		}
		subjects := make(map[uuid.UUID]time.Time, len(snapshots))
		for key, snapshot := range snapshots {
			subjects[key] = snapshot.updatedAt
		}
		result[step.aggregate] = subjects
	}
	return result
}

func cloneSubjects(
	subjects map[graph_events.AggregateType]map[uuid.UUID]time.Time,
) map[graph_events.AggregateType]map[uuid.UUID]time.Time {
	cloned := make(map[graph_events.AggregateType]map[uuid.UUID]time.Time, len(subjects))
	for aggregate, values := range subjects {
		copyValues := make(map[uuid.UUID]time.Time, len(values))
		for key, value := range values {
			copyValues[key] = value
		}
		cloned[aggregate] = copyValues
	}
	return cloned
}

func newTestReconciler(
	t *testing.T,
	source BackfillSource,
	graph ReconcileGraphSource,
	queue ReconcileEventQueue,
) *Reconciler {
	t.Helper()
	reconciler, err := NewReconciler(
		source, graph, queue, log.New(io.Discard, "", 0),
	)
	if err != nil {
		t.Fatalf("NewReconciler: %v", err)
	}
	return reconciler
}

func TestReconcileUpToDateGraphHasNoDivergence(t *testing.T) {
	source := newFakeBackfillSource()
	graph := &fakeReconcileGraph{byAggregate: upToDateSubjects(t, source)}
	queue := &fakeReconcileQueue{}

	report, err := newTestReconciler(t, source, graph, queue).
		Run(context.Background(), ReconcileOptions{Graph: BackfillTestGraph, Repair: true})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !report.OK() {
		t.Fatalf("divergências inesperadas: %v", report.Differences())
	}
	if report.Repaired != 0 || len(queue.events) != 0 {
		t.Fatalf("reparados = %d/%d; esperava zero", report.Repaired, len(queue.events))
	}
	if len(graph.calls) != len(reconcileSteps()) {
		t.Fatalf("consultas ao grafo = %d; esperava %d", len(graph.calls), len(reconcileSteps()))
	}
}

func TestReconcileDetectsMissingAndStaleAndRepairs(t *testing.T) {
	source := newFakeBackfillSource()
	subjects := upToDateSubjects(t, source)

	// Organização presente, mas com dcterms:modified anterior ao updated_at.
	subjects[graph_events.AggregateOrganization][translatorOrgID] = translatorTestTime.Add(-time.Hour)
	// Professor ausente no grafo.
	delete(subjects[graph_events.AggregateProfessor], translatorProfessorID)
	// Órfão no grafo: IRI de organização que não existe no Postgres.
	orphan := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-deadbeef0001")
	subjects[graph_events.AggregateOrganization][orphan] = translatorTestTime

	graph := &fakeReconcileGraph{byAggregate: subjects}
	queue := &fakeReconcileQueue{}

	report, err := newTestReconciler(t, source, graph, queue).
		Run(context.Background(), ReconcileOptions{Graph: BackfillTestGraph, Repair: true})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.OK() {
		t.Fatal("esperava divergências")
	}

	organization, ok := report.Aggregate(graph_events.AggregateOrganization)
	if !ok {
		t.Fatal("relatório da organização ausente")
	}
	if len(organization.StaleInGraph) != 1 || organization.StaleInGraph[0] != translatorOrgID {
		t.Fatalf("desatualizados da organização = %v", organization.StaleInGraph)
	}
	if len(organization.OrphanInGraph) != 1 || organization.OrphanInGraph[0] != orphan {
		t.Fatalf("órfãos da organização = %v", organization.OrphanInGraph)
	}

	professor, ok := report.Aggregate(graph_events.AggregateProfessor)
	if !ok {
		t.Fatal("relatório do professor ausente")
	}
	if len(professor.MissingInGraph) != 1 || professor.MissingInGraph[0] != translatorProfessorID {
		t.Fatalf("faltantes do professor = %v", professor.MissingInGraph)
	}

	if report.Repaired != 2 || len(queue.events) != 2 {
		t.Fatalf("reparados = %d/%d; esperava 2", report.Repaired, len(queue.events))
	}
	if organization.Repaired != 1 || professor.Repaired != 1 {
		t.Fatalf("reparados por agregado = org %d, prof %d", organization.Repaired, professor.Repaired)
	}

	repaired := make(map[graph_events.AggregateType]graph_events.Event)
	for _, event := range queue.events {
		repaired[event.AggregateType] = event
	}
	if repaired[graph_events.AggregateOrganization].EventType != graph_events.OrganizationUpdated {
		t.Fatalf("organização reparada com %q; esperava OrganizationUpdated", repaired[graph_events.AggregateOrganization].EventType)
	}
	if repaired[graph_events.AggregateProfessor].EventType != graph_events.ProfessorCreated {
		t.Fatalf("professor reparado com %q; esperava ProfessorCreated", repaired[graph_events.AggregateProfessor].EventType)
	}
	for _, event := range queue.events {
		if event.OccurredAt.Before(report.CheckedAt) {
			t.Fatalf("occurred_at do reparo %s anterior à execução", event.ID)
		}
	}
}

func TestReconcileDryRunOnlyReports(t *testing.T) {
	source := newFakeBackfillSource()
	subjects := upToDateSubjects(t, source)
	delete(subjects[graph_events.AggregateProfessor], translatorProfessorID)

	graph := &fakeReconcileGraph{byAggregate: subjects}
	queue := &fakeReconcileQueue{}

	report, err := newTestReconciler(t, source, graph, queue).
		Run(context.Background(), ReconcileOptions{Graph: BackfillTestGraph, Repair: false})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	professor, _ := report.Aggregate(graph_events.AggregateProfessor)
	if len(professor.MissingInGraph) != 1 {
		t.Fatalf("faltantes = %v", professor.MissingInGraph)
	}
	if report.Repaired != 0 || len(queue.events) != 0 {
		t.Fatalf("dry-run reparou %d evento(s)", len(queue.events))
	}
}

func TestReconcileGraphNewerThanPostgresIsNotStale(t *testing.T) {
	source := newFakeBackfillSource()
	subjects := upToDateSubjects(t, source)
	subjects[graph_events.AggregateOrganization][translatorOrgID] = translatorTestTime.Add(time.Hour)

	report, err := newTestReconciler(
		t, source, &fakeReconcileGraph{byAggregate: subjects}, &fakeReconcileQueue{},
	).Run(context.Background(), ReconcileOptions{Graph: BackfillTestGraph, Repair: true})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	organization, _ := report.Aggregate(graph_events.AggregateOrganization)
	if len(organization.StaleInGraph) != 0 {
		t.Fatalf("desatualizados = %v; grafo mais novo não deve ser marcado", organization.StaleInGraph)
	}
}

func TestReconcileCurriculumWithoutAreasCleansGraphLeftovers(t *testing.T) {
	source := newFakeBackfillSource()
	empty := mustEvent(graph_events.NewProfessorLattesCurriculumEvent(
		graph_events.ProfessorLattesCurriculumUpserted,
		graph_events.ProfessorLattesCurriculumData{
			ProfessorID:  translatorProfessorID,
			CurriculumID: translatorCurriculumID,
			UpdatedAt:    translatorTestTime,
		},
		translatorTestTime,
	))
	source.groups[backfillStepCurriculum] = []graph_events.Event{empty}

	subjects := upToDateSubjects(t, source)
	// O grafo ainda tem bussola:hasKnowledgeArea para o professor.
	subjects[graph_events.AggregateProfessorLattesCurriculum][translatorProfessorID] = translatorTestTime

	queue := &fakeReconcileQueue{}
	report, err := newTestReconciler(
		t, source, &fakeReconcileGraph{byAggregate: subjects}, queue,
	).Run(context.Background(), ReconcileOptions{Graph: BackfillTestGraph, Repair: true})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	curriculum, _ := report.Aggregate(graph_events.AggregateProfessorLattesCurriculum)
	if len(curriculum.StaleInGraph) != 1 || curriculum.StaleInGraph[0] != translatorProfessorID {
		t.Fatalf("desatualizados do currículo = %v", curriculum.StaleInGraph)
	}
	if len(curriculum.MissingInGraph) != 0 {
		t.Fatalf("faltantes do currículo = %v; currículo sem áreas não tem marcador", curriculum.MissingInGraph)
	}
	if len(queue.events) != 1 || queue.events[0].EventType != graph_events.ProfessorLattesCurriculumUpserted {
		t.Fatalf("reparos = %+v", queue.events)
	}
}

func TestReconcileStopsOnSourceError(t *testing.T) {
	source := newFakeBackfillSource()
	source.errs[backfillStepUnit] = errors.New("postgres indisponível")

	_, err := newTestReconciler(
		t,
		source,
		&fakeReconcileGraph{byAggregate: map[graph_events.AggregateType]map[uuid.UUID]time.Time{}},
		&fakeReconcileQueue{},
	).Run(context.Background(), ReconcileOptions{Graph: BackfillTestGraph})
	if err == nil || !strings.Contains(err.Error(), "postgres indisponível") {
		t.Fatalf("erro = %v", err)
	}
}

func TestReconcileStopsOnGraphError(t *testing.T) {
	source := newFakeBackfillSource()
	_, err := newTestReconciler(
		t, source, &fakeReconcileGraph{err: errors.New("fuseki indisponível")}, &fakeReconcileQueue{},
	).Run(context.Background(), ReconcileOptions{Graph: BackfillTestGraph})
	if err == nil || !strings.Contains(err.Error(), "fuseki indisponível") {
		t.Fatalf("erro = %v", err)
	}
}

func TestReconcileStopsOnEnqueueError(t *testing.T) {
	source := newFakeBackfillSource()
	subjects := upToDateSubjects(t, source)
	delete(subjects[graph_events.AggregateProfessor], translatorProfessorID)

	_, err := newTestReconciler(
		t, source, &fakeReconcileGraph{byAggregate: subjects},
		&fakeReconcileQueue{err: errors.New("insert falhou")},
	).Run(context.Background(), ReconcileOptions{Graph: BackfillTestGraph, Repair: true})
	if err == nil || !strings.Contains(err.Error(), "insert falhou") {
		t.Fatalf("erro = %v", err)
	}
}

func TestReconcileReportMetrics(t *testing.T) {
	report := ReconcileReport{
		Graph: BackfillTestGraph,
		Aggregates: []ReconcileAggregateReport{
			{
				Aggregate:      graph_events.AggregateProfessor,
				Postgres:       2,
				Graph:          1,
				MissingInGraph: []uuid.UUID{translatorProfessorID},
				MaxLag:         90 * time.Second,
				Repaired:       1,
			},
		},
		Repaired: 1,
	}

	var buffer bytes.Buffer
	if err := report.WriteMetrics(&buffer); err != nil {
		t.Fatalf("WriteMetrics: %v", err)
	}
	output := buffer.String()
	for _, want := range []string{
		`graph_writer_reconcile_postgres_entities{aggregate="professor"} 2`,
		`graph_writer_reconcile_missing_in_graph{aggregate="professor"} 1`,
		`graph_writer_reconcile_max_lag_seconds{aggregate="professor"} 90.000`,
		"graph_writer_reconcile_repaired_events 1",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("métrica %q ausente em:\n%s", want, output)
		}
	}
}

func TestReconcileReportLog(t *testing.T) {
	report := ReconcileReport{
		Graph:     BackfillTestGraph,
		CheckedAt: translatorTestTime,
		Aggregates: []ReconcileAggregateReport{
			{
				Aggregate:      graph_events.AggregateProfessor,
				MissingInGraph: []uuid.UUID{translatorProfessorID},
			},
		},
	}
	var buffer bytes.Buffer
	report.Log(log.New(&buffer, "", 0))
	output := buffer.String()
	if !strings.Contains(output, "faltantes=1") || !strings.Contains(output, translatorProfessorID.String()) {
		t.Fatalf("log = %q", output)
	}
}
