package graphwriter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

type ReconcileAggregateReport struct {
	Aggregate graph_events.AggregateType
	Postgres  int
	Graph     int

	MissingInGraph []uuid.UUID
	OrphanInGraph  []uuid.UUID
	StaleInGraph   []uuid.UUID

	MaxLag   time.Duration
	Repaired int
}

func (r ReconcileAggregateReport) Divergent() bool {
	return len(r.MissingInGraph) > 0 || len(r.OrphanInGraph) > 0 || len(r.StaleInGraph) > 0
}

type ReconcileReport struct {
	Graph      string
	CheckedAt  time.Time
	Aggregates []ReconcileAggregateReport
	Repaired   int
}

func (r ReconcileReport) OK() bool {
	for _, aggregate := range r.Aggregates {
		if aggregate.Divergent() {
			return false
		}
	}
	return true
}

func (r ReconcileReport) Aggregate(aggregateType graph_events.AggregateType) (ReconcileAggregateReport, bool) {
	for _, aggregate := range r.Aggregates {
		if aggregate.Aggregate == aggregateType {
			return aggregate, true
		}
	}
	return ReconcileAggregateReport{}, false
}

func (r ReconcileReport) Differences() []string {
	differences := make([]string, 0)
	for _, aggregate := range r.Aggregates {
		if !aggregate.Divergent() {
			continue
		}
		differences = append(differences, fmt.Sprintf(
			"%s: faltantes=%d orfaos=%d desatualizados=%d lag=%s",
			aggregate.Aggregate,
			len(aggregate.MissingInGraph),
			len(aggregate.OrphanInGraph),
			len(aggregate.StaleInGraph),
			aggregate.MaxLag,
		))
	}
	return differences
}

func (r ReconcileReport) Log(logger *log.Logger) {
	if logger == nil {
		logger = log.Default()
	}
	for _, aggregate := range r.Aggregates {
		logger.Printf(
			"graph-writer: reconcile %s: postgres=%d grafo=%d faltantes=%d orfaos=%d desatualizados=%d lag=%s reparados=%d",
			aggregate.Aggregate,
			aggregate.Postgres,
			aggregate.Graph,
			len(aggregate.MissingInGraph),
			len(aggregate.OrphanInGraph),
			len(aggregate.StaleInGraph),
			aggregate.MaxLag,
			aggregate.Repaired,
		)
		logReconcileIDs(logger, "faltantes", aggregate.MissingInGraph)
		logReconcileIDs(logger, "orfaos", aggregate.OrphanInGraph)
		logReconcileIDs(logger, "desatualizados", aggregate.StaleInGraph)
	}
	logger.Printf(
		"graph-writer: reconcile grafo=%s concluido em %s: agregados_divergentes=%d reparados=%d",
		r.Graph, r.CheckedAt.UTC().Format(time.RFC3339), len(r.Differences()), r.Repaired,
	)
}

func logReconcileIDs(logger *log.Logger, name string, ids []uuid.UUID) {
	const limit = 10
	if len(ids) == 0 {
		return
	}
	shown := ids
	suffix := ""
	if len(shown) > limit {
		shown = shown[:limit]
		suffix = fmt.Sprintf(" (mostrando %d de %d)", limit, len(ids))
	}
	values := make([]string, 0, len(shown))
	for _, id := range shown {
		values = append(values, id.String())
	}
	logger.Printf("graph-writer: reconcile %s%s: %s", name, suffix, strings.Join(values, ", "))
}

func (r ReconcileReport) WriteMetrics(w io.Writer) error {
	if w == nil {
		return errors.New("graph-writer: destino de métricas nulo")
	}

	lines := []string{
		"# HELP graph_writer_reconcile_postgres_entities Entidades ativas no Postgres por agregado.",
		"# TYPE graph_writer_reconcile_postgres_entities gauge",
	}
	for _, aggregate := range r.Aggregates {
		lines = append(lines, fmt.Sprintf(
			`graph_writer_reconcile_postgres_entities{aggregate=%q} %d`,
			aggregate.Aggregate, aggregate.Postgres,
		))
	}

	lines = append(lines,
		"# HELP graph_writer_reconcile_graph_entities Sujeitos encontrados no grafo por agregado.",
		"# TYPE graph_writer_reconcile_graph_entities gauge",
	)
	for _, aggregate := range r.Aggregates {
		lines = append(lines, fmt.Sprintf(
			`graph_writer_reconcile_graph_entities{aggregate=%q} %d`,
			aggregate.Aggregate, aggregate.Graph,
		))
	}

	lines = append(lines,
		"# HELP graph_writer_reconcile_missing_in_graph Entidades do Postgres ausentes no grafo.",
		"# TYPE graph_writer_reconcile_missing_in_graph gauge",
	)
	for _, aggregate := range r.Aggregates {
		lines = append(lines, fmt.Sprintf(
			`graph_writer_reconcile_missing_in_graph{aggregate=%q} %d`,
			aggregate.Aggregate, len(aggregate.MissingInGraph),
		))
	}

	lines = append(lines,
		"# HELP graph_writer_reconcile_orphan_in_graph Sujeitos do grafo sem entidade ativa no Postgres (não são apagados automaticamente).",
		"# TYPE graph_writer_reconcile_orphan_in_graph gauge",
	)
	for _, aggregate := range r.Aggregates {
		lines = append(lines, fmt.Sprintf(
			`graph_writer_reconcile_orphan_in_graph{aggregate=%q} %d`,
			aggregate.Aggregate, len(aggregate.OrphanInGraph),
		))
	}

	lines = append(lines,
		"# HELP graph_writer_reconcile_stale_in_graph Entidades em comum com dcterms:modified anterior ao updated_at do Postgres.",
		"# TYPE graph_writer_reconcile_stale_in_graph gauge",
	)
	for _, aggregate := range r.Aggregates {
		lines = append(lines, fmt.Sprintf(
			`graph_writer_reconcile_stale_in_graph{aggregate=%q} %d`,
			aggregate.Aggregate, len(aggregate.StaleInGraph),
		))
	}

	lines = append(lines,
		"# HELP graph_writer_reconcile_max_lag_seconds Idade da divergência mais antiga do agregado.",
		"# TYPE graph_writer_reconcile_max_lag_seconds gauge",
	)
	for _, aggregate := range r.Aggregates {
		lines = append(lines, fmt.Sprintf(
			`graph_writer_reconcile_max_lag_seconds{aggregate=%q} %.3f`,
			aggregate.Aggregate, aggregate.MaxLag.Seconds(),
		))
	}

	lines = append(lines,
		"# HELP graph_writer_reconcile_repaired_events Eventos reemitidos no outbox nesta execução.",
		"# TYPE graph_writer_reconcile_repaired_events gauge",
		fmt.Sprintf("graph_writer_reconcile_repaired_events %d", r.Repaired),
	)

	if _, err := io.WriteString(w, strings.Join(lines, "\n")+"\n"); err != nil {
		return fmt.Errorf("graph-writer: escrever métricas da reconciliação: %w", err)
	}
	return nil
}

type ReconcileGraphSource interface {
	Subjects(ctx context.Context, graph, entity, pattern string) (map[uuid.UUID]time.Time, error)
}

type ReconcileEventQueue interface {
	Enqueue(ctx context.Context, events []graph_events.Event) (int, error)
}

type ReconcileOptions struct {
	Graph  string
	Repair bool
}

type Reconciler struct {
	source BackfillSource
	graph  ReconcileGraphSource
	queue  ReconcileEventQueue
	logger *log.Logger
}

func NewReconciler(
	source BackfillSource,
	graph ReconcileGraphSource,
	queue ReconcileEventQueue,
	logger *log.Logger,
) (*Reconciler, error) {
	if source == nil {
		return nil, errors.New("graph-writer: reconciler sem fonte de snapshots do Postgres")
	}
	if graph == nil {
		return nil, errors.New("graph-writer: reconciler sem leitor do grafo")
	}
	if queue == nil {
		return nil, errors.New("graph-writer: reconciler sem fila de outbox")
	}
	if logger == nil {
		logger = log.Default()
	}
	return &Reconciler{source: source, graph: graph, queue: queue, logger: logger}, nil
}

type reconcileStep struct {
	aggregate  graph_events.AggregateType
	entity     string
	pattern    string
	load       func(context.Context, BackfillSource) ([]graph_events.Event, error)
	created    graph_events.EventType
	updated    graph_events.EventType
	observable func(reconcileSnapshot) bool
}

func reconcileSteps() []reconcileStep {
	return []reconcileStep{
		{
			aggregate: graph_events.AggregateOrganization,
			entity:    entityOrganization,
			pattern: "?s a " + foafOrganization + " .\n" +
				"        FILTER NOT EXISTS { ?s a " + bussolaOrganizationalUnit + " }",
			load: func(ctx context.Context, source BackfillSource) ([]graph_events.Event, error) {
				return source.OrganizationEvents(ctx)
			},
			created: graph_events.OrganizationCreated,
			updated: graph_events.OrganizationUpdated,
		},
		{
			aggregate: graph_events.AggregateOrganizationalUnit,
			entity:    entityOrganizationalUnit,
			pattern:   "?s a " + bussolaOrganizationalUnit + " .",
			load: func(ctx context.Context, source BackfillSource) ([]graph_events.Event, error) {
				return source.OrganizationalUnitEvents(ctx)
			},
			created: graph_events.OrganizationalUnitCreated,
			updated: graph_events.OrganizationalUnitUpdated,
		},
		{
			aggregate: graph_events.AggregateAcademicTerm,
			entity:    entityAcademicTerm,
			pattern:   "?s a " + vivoAcademicTerm + " .",
			load: func(ctx context.Context, source BackfillSource) ([]graph_events.Event, error) {
				return source.AcademicTermEvents(ctx)
			},
			created: graph_events.AcademicTermCreated,
			updated: graph_events.AcademicTermUpdated,
		},
		{
			aggregate: graph_events.AggregateProfessor,
			entity:    entityProfessor,
			pattern:   "?s a " + vivoFacultyMember + " .",
			load: func(ctx context.Context, source BackfillSource) ([]graph_events.Event, error) {
				return source.ProfessorEvents(ctx)
			},
			created: graph_events.ProfessorCreated,
			updated: graph_events.ProfessorUpdated,
		},
		{
			aggregate: graph_events.AggregateProfessorAvailability,
			entity:    entityAvailability,
			pattern:   "?s a " + bussolaAdvisingAvailability + " .",
			load: func(ctx context.Context, source BackfillSource) ([]graph_events.Event, error) {
				return source.AvailabilityEvents(ctx)
			},
			created: graph_events.ProfessorAvailabilityUpdated,
			updated: graph_events.ProfessorAvailabilityUpdated,
		},
		{
			aggregate: graph_events.AggregateTccTheme,
			entity:    entityTccTheme,
			pattern:   "?s a " + bussolaTccTheme + " .",
			load: func(ctx context.Context, source BackfillSource) ([]graph_events.Event, error) {
				return source.ThemeEvents(ctx)
			},
			created: graph_events.TccThemeCreated,
			updated: graph_events.TccThemeUpdated,
		},
		{
			aggregate: graph_events.AggregateProfessorLattesIdentity,
			entity:    entityProfessor,
			pattern:   "?s " + brcrisLattesIdentifier + " ?identifier .",
			load: func(ctx context.Context, source BackfillSource) ([]graph_events.Event, error) {
				return source.LattesIdentityEvents(ctx)
			},
			created: graph_events.ProfessorLattesIdentityUpserted,
			updated: graph_events.ProfessorLattesIdentityUpserted,
		},
		{
			aggregate: graph_events.AggregateProfessorLattesCurriculum,
			entity:    entityProfessor,
			pattern:   "?s " + bussolaHasKnowledgeArea + " ?area .",
			load: func(ctx context.Context, source BackfillSource) ([]graph_events.Event, error) {
				return source.LattesCurriculumEvents(ctx)
			},
			created: graph_events.ProfessorLattesCurriculumUpserted,
			updated: graph_events.ProfessorLattesCurriculumUpserted,

			observable: func(snapshot reconcileSnapshot) bool {
				data, err := decodeData[graph_events.ProfessorLattesCurriculumData](snapshot.data)
				return err == nil && len(data.Areas) > 0
			},
		},
	}
}

type reconcileSnapshot struct {
	key        uuid.UUID
	updatedAt  time.Time
	data       json.RawMessage
	event      graph_events.Event
	observable bool
}

func (r *Reconciler) Run(ctx context.Context, opts ReconcileOptions) (ReconcileReport, error) {
	if err := validateGraphIRI(opts.Graph); err != nil {
		return ReconcileReport{}, fmt.Errorf("graph-writer: grafo da reconciliação inválido: %w", err)
	}

	report := ReconcileReport{
		Graph:     opts.Graph,
		CheckedAt: time.Now().UTC(),
	}
	now := report.CheckedAt
	repairAt := now

	for _, step := range reconcileSteps() {
		if err := ctx.Err(); err != nil {
			return report, err
		}

		events, err := step.load(ctx, r.source)
		if err != nil {
			return report, fmt.Errorf("graph-writer: reconcile %s: carregar Postgres: %w", step.aggregate, err)
		}
		snapshots, err := snapshotsByKey(step, events)
		if err != nil {
			return report, fmt.Errorf("graph-writer: reconcile %s: %w", step.aggregate, err)
		}

		subjects, err := r.graph.Subjects(ctx, opts.Graph, step.entity, step.pattern)
		if err != nil {
			return report, fmt.Errorf("graph-writer: reconcile %s: consultar grafo: %w", step.aggregate, err)
		}

		aggregateReport := compareSnapshots(step, snapshots, subjects, now)
		aggregateReport.Aggregate = step.aggregate
		aggregateReport.Postgres = len(snapshots)
		aggregateReport.Graph = len(subjects)

		if opts.Repair && (len(aggregateReport.MissingInGraph) > 0 || len(aggregateReport.StaleInGraph) > 0) {
			repairs := make([]graph_events.Event, 0, len(aggregateReport.MissingInGraph)+len(aggregateReport.StaleInGraph))
			for _, key := range aggregateReport.MissingInGraph {
				event, err := rebuildReconcileEvent(
					snapshots[key].event, step.created, repairAt,
				)
				if err != nil {
					return report, fmt.Errorf("graph-writer: reconcile %s: reparar ausente %s: %w", step.aggregate, key, err)
				}
				repairs = append(repairs, event)
				repairAt = repairAt.Add(time.Microsecond)
			}
			for _, key := range aggregateReport.StaleInGraph {
				event, err := rebuildReconcileEvent(
					snapshots[key].event, step.updated, repairAt,
				)
				if err != nil {
					return report, fmt.Errorf("graph-writer: reconcile %s: reparar desatualizado %s: %w", step.aggregate, key, err)
				}
				repairs = append(repairs, event)
				repairAt = repairAt.Add(time.Microsecond)
			}

			queued, err := r.queue.Enqueue(ctx, repairs)
			if err != nil {
				return report, fmt.Errorf("graph-writer: reconcile %s: reemitir eventos: %w", step.aggregate, err)
			}
			aggregateReport.Repaired = queued
			report.Repaired += queued
		}

		r.logger.Printf(
			"graph-writer: reconcile %s: postgres=%d grafo=%d faltantes=%d orfaos=%d desatualizados=%d lag=%s reparados=%d",
			aggregateReport.Aggregate,
			aggregateReport.Postgres,
			aggregateReport.Graph,
			len(aggregateReport.MissingInGraph),
			len(aggregateReport.OrphanInGraph),
			len(aggregateReport.StaleInGraph),
			aggregateReport.MaxLag,
			aggregateReport.Repaired,
		)
		logReconcileIDs(r.logger, "faltantes", aggregateReport.MissingInGraph)
		logReconcileIDs(r.logger, "orfaos", aggregateReport.OrphanInGraph)
		logReconcileIDs(r.logger, "desatualizados", aggregateReport.StaleInGraph)
		report.Aggregates = append(report.Aggregates, aggregateReport)
	}

	r.logger.Printf(
		"graph-writer: reconcile grafo=%s concluido em %s: agregados_divergentes=%d reparados=%d",
		report.Graph, report.CheckedAt.Format(time.RFC3339), len(report.Differences()), report.Repaired,
	)
	return report, nil
}

func snapshotsByKey(step reconcileStep, events []graph_events.Event) (map[uuid.UUID]reconcileSnapshot, error) {
	snapshots := make(map[uuid.UUID]reconcileSnapshot, len(events))
	for _, event := range events {
		envelope, err := event.Envelope()
		if err != nil {
			return nil, err
		}

		var data struct {
			UpdatedAt time.Time `json:"updated_at"`
		}
		if err := json.Unmarshal(envelope.Data, &data); err != nil {
			return nil, fmt.Errorf("decodificar updated_at: %w", err)
		}

		key := event.AggregateID
		switch step.aggregate {
		case graph_events.AggregateProfessorLattesIdentity:
			var identity graph_events.ProfessorLattesIdentityData
			if err := json.Unmarshal(envelope.Data, &identity); err != nil {
				return nil, fmt.Errorf("decodificar identidade Lattes: %w", err)
			}
			key = identity.ProfessorID
		case graph_events.AggregateProfessorLattesCurriculum:
			var curriculum graph_events.ProfessorLattesCurriculumData
			if err := json.Unmarshal(envelope.Data, &curriculum); err != nil {
				return nil, fmt.Errorf("decodificar currículo Lattes: %w", err)
			}
			key = curriculum.ProfessorID
		}
		if key == uuid.Nil {
			return nil, fmt.Errorf("snapshot %s sem chave", event.EventType)
		}
		if data.UpdatedAt.IsZero() {
			return nil, fmt.Errorf("snapshot %s sem updated_at", event.EventType)
		}

		snapshot := reconcileSnapshot{
			key:        key,
			updatedAt:  data.UpdatedAt.UTC(),
			data:       envelope.Data,
			event:      event,
			observable: reconcileSnapshotObservable(step, envelope.Data),
		}

		if current, exists := snapshots[key]; !exists || snapshot.updatedAt.After(current.updatedAt) {
			snapshots[key] = snapshot
		}
	}
	return snapshots, nil
}

func reconcileSnapshotObservable(step reconcileStep, data json.RawMessage) bool {
	if step.observable == nil {
		return true
	}
	return step.observable(reconcileSnapshot{data: data})
}

func compareSnapshots(
	step reconcileStep,
	snapshots map[uuid.UUID]reconcileSnapshot,
	subjects map[uuid.UUID]time.Time,
	now time.Time,
) ReconcileAggregateReport {
	report := ReconcileAggregateReport{Aggregate: step.aggregate}

	for key, snapshot := range snapshots {
		modified, exists := subjects[key]
		switch {
		case !snapshot.observable:

			if exists {
				report.StaleInGraph = append(report.StaleInGraph, key)
				report.MaxLag = maxDuration(report.MaxLag, now.Sub(snapshot.updatedAt))
			}
		case !exists:
			report.MissingInGraph = append(report.MissingInGraph, key)
			report.MaxLag = maxDuration(report.MaxLag, now.Sub(snapshot.updatedAt))
		case modified.IsZero() || modified.Before(snapshot.updatedAt):
			report.StaleInGraph = append(report.StaleInGraph, key)
			report.MaxLag = maxDuration(report.MaxLag, now.Sub(snapshot.updatedAt))
		}
	}

	for key := range subjects {
		if _, exists := snapshots[key]; !exists {
			report.OrphanInGraph = append(report.OrphanInGraph, key)
		}
	}

	sortUUIDs(report.MissingInGraph)
	sortUUIDs(report.OrphanInGraph)
	sortUUIDs(report.StaleInGraph)
	return report
}

func rebuildReconcileEvent(
	snapshot graph_events.Event,
	eventType graph_events.EventType,
	occurredAt time.Time,
) (graph_events.Event, error) {
	envelope, err := snapshot.Envelope()
	if err != nil {
		return graph_events.Event{}, err
	}

	switch snapshot.AggregateType {
	case graph_events.AggregateOrganization:
		data, err := decodeData[graph_events.OrganizationData](envelope.Data)
		if err != nil {
			return graph_events.Event{}, err
		}
		return graph_events.NewOrganizationEvent(eventType, data, occurredAt)
	case graph_events.AggregateOrganizationalUnit:
		data, err := decodeData[graph_events.OrganizationalUnitData](envelope.Data)
		if err != nil {
			return graph_events.Event{}, err
		}
		return graph_events.NewOrganizationalUnitEvent(eventType, data, occurredAt)
	case graph_events.AggregateAcademicTerm:
		data, err := decodeData[graph_events.AcademicTermData](envelope.Data)
		if err != nil {
			return graph_events.Event{}, err
		}
		return graph_events.NewAcademicTermEvent(eventType, data, occurredAt)
	case graph_events.AggregateProfessor:
		data, err := decodeData[graph_events.ProfessorData](envelope.Data)
		if err != nil {
			return graph_events.Event{}, err
		}
		return graph_events.NewProfessorEvent(eventType, data, occurredAt)
	case graph_events.AggregateProfessorAvailability:
		data, err := decodeData[graph_events.ProfessorAvailabilityData](envelope.Data)
		if err != nil {
			return graph_events.Event{}, err
		}
		return graph_events.NewProfessorAvailabilityEvent(eventType, data, occurredAt)
	case graph_events.AggregateTccTheme:
		data, err := decodeData[graph_events.TccThemeData](envelope.Data)
		if err != nil {
			return graph_events.Event{}, err
		}
		return graph_events.NewTccThemeEvent(eventType, data, occurredAt)
	case graph_events.AggregateProfessorLattesIdentity:
		data, err := decodeData[graph_events.ProfessorLattesIdentityData](envelope.Data)
		if err != nil {
			return graph_events.Event{}, err
		}
		return graph_events.NewProfessorLattesIdentityEvent(eventType, data, occurredAt)
	case graph_events.AggregateProfessorLattesCurriculum:
		data, err := decodeData[graph_events.ProfessorLattesCurriculumData](envelope.Data)
		if err != nil {
			return graph_events.Event{}, err
		}
		return graph_events.NewProfessorLattesCurriculumEvent(eventType, data, occurredAt)
	default:
		return graph_events.Event{}, fmt.Errorf("agregado %q sem reparo", snapshot.AggregateType)
	}
}

func sortUUIDs(values []uuid.UUID) {
	sort.Slice(values, func(i, j int) bool {
		return values[i].String() < values[j].String()
	})
}

func maxDuration(current, candidate time.Duration) time.Duration {
	if candidate > current {
		return candidate
	}
	return current
}
