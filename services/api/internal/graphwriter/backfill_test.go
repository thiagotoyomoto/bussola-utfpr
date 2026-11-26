package graphwriter

import (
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

const (
	backfillStepOrganization = "organization"
	backfillStepUnit         = "organizational_unit"
	backfillStepAcademicTerm = "academic_term"
	backfillStepProfessor    = "professor"
	backfillStepAvailability = "professor_availability"
	backfillStepTheme        = "tcc_theme"
	backfillStepCourse       = "course"
	backfillStepCurriculum   = "professor_lattes_curriculum"
	backfillStepPublication  = "professor_publication"
	backfillAllStepsExpected = 9
)

var backfillCourseID = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-cccccccccccc")

type fakeBackfillSource struct {
	groups map[string][]graph_events.Event
	errs   map[string]error
	calls  []string
}

func newFakeBackfillSource() *fakeBackfillSource {
	return &fakeBackfillSource{
		groups: map[string][]graph_events.Event{
			backfillStepOrganization: {backfillOrganizationEvent()},
			backfillStepUnit:         {backfillUnitEvent()},
			backfillStepAcademicTerm: {backfillAcademicTermEvent()},
			backfillStepProfessor:    {backfillProfessorEvent()},
			backfillStepAvailability: {backfillAvailabilityEvent()},
			backfillStepTheme:        {backfillThemeEvent()},
			backfillStepCourse:       {backfillCourseEvent()},
			backfillStepCurriculum:   {backfillCurriculumEvent()},
			backfillStepPublication:  {backfillPublicationEvent()},
		},
		errs: make(map[string]error),
	}
}

func (f *fakeBackfillSource) load(name string, ctx context.Context) ([]graph_events.Event, error) {
	f.calls = append(f.calls, name)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := f.errs[name]; err != nil {
		return nil, err
	}
	return f.groups[name], nil
}

func (f *fakeBackfillSource) OrganizationEvents(ctx context.Context) ([]graph_events.Event, error) {
	return f.load(backfillStepOrganization, ctx)
}

func (f *fakeBackfillSource) OrganizationalUnitEvents(ctx context.Context) ([]graph_events.Event, error) {
	return f.load(backfillStepUnit, ctx)
}

func (f *fakeBackfillSource) AcademicTermEvents(ctx context.Context) ([]graph_events.Event, error) {
	return f.load(backfillStepAcademicTerm, ctx)
}

func (f *fakeBackfillSource) ProfessorEvents(ctx context.Context) ([]graph_events.Event, error) {
	return f.load(backfillStepProfessor, ctx)
}

func (f *fakeBackfillSource) AvailabilityEvents(ctx context.Context) ([]graph_events.Event, error) {
	return f.load(backfillStepAvailability, ctx)
}

func (f *fakeBackfillSource) ThemeEvents(ctx context.Context) ([]graph_events.Event, error) {
	return f.load(backfillStepTheme, ctx)
}

func (f *fakeBackfillSource) CourseEvents(ctx context.Context) ([]graph_events.Event, error) {
	return f.load(backfillStepCourse, ctx)
}

func (f *fakeBackfillSource) LattesCurriculumEvents(ctx context.Context) ([]graph_events.Event, error) {
	return f.load(backfillStepCurriculum, ctx)
}

func (f *fakeBackfillSource) PublicationEvents(ctx context.Context) ([]graph_events.Event, error) {
	return f.load(backfillStepPublication, ctx)
}

type fakeBackfillTranslator struct {
	emptyFor graph_events.EventType
	errFor   graph_events.EventType
}

func (f fakeBackfillTranslator) Translate(event graph_events.Event, _ string) (string, error) {
	if f.errFor != "" && event.EventType == f.errFor {
		return "", errors.New("falha de tradução simulada")
	}
	if f.emptyFor != "" && event.EventType == f.emptyFor {
		return "", nil
	}
	return string(event.EventType), nil
}

func backfillOrganizationEvent() graph_events.Event {
	return mustEvent(graph_events.NewOrganizationEvent(
		graph_events.OrganizationCreated,
		graph_events.OrganizationData{
			ID:        translatorOrgID,
			Kind:      "university",
			Name:      "Universidade Tecnológica Federal do Paraná",
			UpdatedAt: translatorTestTime,
		},
		translatorTestTime,
	))
}

func backfillUnitEvent() graph_events.Event {
	return mustEvent(graph_events.NewOrganizationalUnitEvent(
		graph_events.OrganizationalUnitCreated,
		graph_events.OrganizationalUnitData{
			ID:             translatorUnitID,
			OrganizationID: translatorOrgID,
			TypeID:         uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-999999999999"),
			TypeName:       "Departamento",
			TypeLevel:      1,
			Name:           "Departamento de Informática",
			UpdatedAt:      translatorTestTime,
		},
		translatorTestTime,
	))
}

func backfillAcademicTermEvent() graph_events.Event {
	return mustEvent(graph_events.NewAcademicTermEvent(
		graph_events.AcademicTermCreated,
		graph_events.AcademicTermData{
			ID:             translatorTermID,
			OrganizationID: translatorOrgID,
			Name:           "2026.2",
			StartsOn:       time.Date(2026, time.August, 3, 0, 0, 0, 0, time.UTC),
			EndsOn:         time.Date(2026, time.December, 12, 0, 0, 0, 0, time.UTC),
			UpdatedAt:      translatorTestTime,
		},
		translatorTestTime,
	))
}

func backfillProfessorEvent() graph_events.Event {
	return mustEvent(graph_events.NewProfessorEvent(
		graph_events.ProfessorCreated,
		graph_events.ProfessorData{
			ID:                   translatorProfessorID,
			OrganizationalUnitID: translatorUnitID,
			FullName:             "Ana Beatriz Conceição",
			UpdatedAt:            translatorTestTime,
		},
		translatorTestTime,
	))
}

func backfillAvailabilityEvent() graph_events.Event {
	return mustEvent(graph_events.NewProfessorAvailabilityEvent(
		graph_events.ProfessorAvailabilityUpdated,
		graph_events.ProfessorAvailabilityData{
			ID:             translatorAvailabilityID,
			ProfessorID:    translatorProfessorID,
			AcademicTermID: translatorTermID,
			Status:         "available",
			ThemeIDs:       []uuid.UUID{},
			UpdatedAt:      translatorTestTime,
		},
		translatorTestTime,
	))
}

func backfillThemeEvent() graph_events.Event {
	return mustEvent(graph_events.NewTccThemeEvent(
		graph_events.TccThemeCreated,
		graph_events.TccThemeData{
			ID:          translatorThemeID,
			ProfessorID: translatorProfessorID,
			Title:       "Busca semântica",
			Active:      true,
			UpdatedAt:   translatorTestTime,
		},
		translatorTestTime,
	))
}

func backfillCourseEvent() graph_events.Event {
	return mustEvent(graph_events.NewCourseEvent(
		graph_events.CourseCreated,
		graph_events.CourseData{
			ID:                   backfillCourseID,
			OrganizationalUnitID: translatorUnitID,
			Name:                 "Engenharia de Computação",
			DegreeLevel:          "UNDERGRADUATE",
			Active:               true,
			UpdatedAt:            translatorTestTime,
		},
		translatorTestTime,
	))
}

func backfillCurriculumEvent() graph_events.Event {
	parent := translatorParentAreaID
	return mustEvent(graph_events.NewProfessorLattesCurriculumEvent(
		graph_events.ProfessorLattesCurriculumUpserted,
		graph_events.ProfessorLattesCurriculumData{
			ProfessorID:  translatorProfessorID,
			CurriculumID: translatorCurriculumID,
			Areas: []graph_events.KnowledgeAreaData{
				{
					ID:         translatorParentAreaID,
					Name:       "Ciência da Computação",
					Normalized: "ciencia-da-computacao",
					Path:       "ciencia-da-computacao",
					Level:      1,
				},
				{
					ID:         translatorAreaID,
					Name:       "Engenharia de Software",
					Normalized: "engenharia-de-software",
					Path:       "ciencia-da-computacao/engenharia-de-software",
					Level:      2,
					ParentID:   &parent,
				},
			},
			UpdatedAt: translatorTestTime,
		},
		translatorTestTime,
	))
}

func backfillPublicationEvent() graph_events.Event {
	year := 2024
	doi := "http://dx.doi.org/10.1016/j.entcs.2019.08.044"
	return mustEvent(graph_events.NewProfessorPublicationsEvent(
		graph_events.ProfessorPublicationsUpserted,
		graph_events.ProfessorPublicationsData{
			ProfessorID: translatorProfessorID,
			Publications: []graph_events.ProfessorPublicationData{
				{
					ID:       translatorArticleID,
					Position: 0,
					Category: "Artigos completos publicados em periódicos",
					Title:    "Subclasses of Circular-Arc Bigraphs",
					Details:  "GROSHAUS, MARINA ; KOLBERG, FABRICIO SCHIAVON. ENTCS, 2019.",
					Year:     &year,
					DOI:      &doi,
				},
			},
			UpdatedAt: translatorTestTime,
		},
		translatorTestTime,
	))
}

func newTestBackfill(t *testing.T, source BackfillSource, translator Translator, graph graphUpdater) *Backfill {
	t.Helper()
	backfill, err := NewBackfill(
		source, translator, graph, log.New(io.Discard, "", 0), BackfillTestGraph,
	)
	if err != nil {
		t.Fatalf("NewBackfill: %v", err)
	}
	return backfill
}

func TestBackfillRunAppliesGroupsInDependencyOrder(t *testing.T) {
	source := newFakeBackfillSource()
	graph := &fakeGraphUpdater{}

	stats, err := newTestBackfill(t, source, fakeBackfillTranslator{}, graph).Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	wantOrder := []string{
		string(graph_events.OrganizationCreated),
		string(graph_events.OrganizationalUnitCreated),
		string(graph_events.AcademicTermCreated),
		string(graph_events.ProfessorCreated),
		string(graph_events.ProfessorAvailabilityUpdated),
		string(graph_events.TccThemeCreated),
		string(graph_events.CourseCreated),
		string(graph_events.ProfessorLattesCurriculumUpserted),
		string(graph_events.ProfessorPublicationsUpserted),
	}
	if len(graph.updates) != len(wantOrder) {
		t.Fatalf("updates = %d; esperava %d (%v)", len(graph.updates), len(wantOrder), graph.updates)
	}
	for index, want := range wantOrder {
		if graph.updates[index] != want {
			t.Fatalf("update %d = %q; esperava %q", index, graph.updates[index], want)
		}
	}
	if len(source.calls) != backfillAllStepsExpected {
		t.Fatalf("ordem de carga = %v", source.calls)
	}
	if stats.Events != backfillAllStepsExpected || stats.Updates != backfillAllStepsExpected {
		t.Fatalf("stats = %+v", stats)
	}
	for _, aggregate := range []graph_events.AggregateType{
		graph_events.AggregateOrganization,
		graph_events.AggregateOrganizationalUnit,
		graph_events.AggregateAcademicTerm,
		graph_events.AggregateProfessor,
		graph_events.AggregateProfessorAvailability,
		graph_events.AggregateTccTheme,
		graph_events.AggregateCourse,
		graph_events.AggregateProfessorLattesCurriculum,
		graph_events.AggregateProfessorPublication,
	} {
		if stats.ByAggregate[aggregate] != 1 {
			t.Fatalf("ByAggregate[%s] = %d", aggregate, stats.ByAggregate[aggregate])
		}
	}
}

func TestBackfillRunSkipsEmptyTranslations(t *testing.T) {
	graph := &fakeGraphUpdater{}
	translator := fakeBackfillTranslator{emptyFor: graph_events.TccThemeCreated}

	stats, err := newTestBackfill(t, newFakeBackfillSource(), translator, graph).
		Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stats.Events != backfillAllStepsExpected {
		t.Fatalf("events = %d", stats.Events)
	}
	if stats.Updates != backfillAllStepsExpected-1 {
		t.Fatalf("updates = %d; esperava %d", stats.Updates, backfillAllStepsExpected-1)
	}
}

func TestBackfillRunStopsOnSourceError(t *testing.T) {
	source := newFakeBackfillSource()
	source.errs[backfillStepUnit] = errors.New("postgres indisponível")
	graph := &fakeGraphUpdater{}

	stats, err := newTestBackfill(t, source, fakeBackfillTranslator{}, graph).
		Run(context.Background())
	if err == nil {
		t.Fatal("esperava erro")
	}
	if !strings.Contains(err.Error(), "organizational_unit") ||
		!strings.Contains(err.Error(), "postgres indisponível") {
		t.Fatalf("erro = %v", err)
	}
	if stats.Events != 1 || len(graph.updates) != 1 {
		t.Fatalf("stats/updates = %+v/%d; esperava só a organização", stats, len(graph.updates))
	}
	wantCalls := []string{backfillStepOrganization, backfillStepUnit}
	if len(source.calls) != len(wantCalls) {
		t.Fatalf("calls = %v", source.calls)
	}
}

func TestBackfillRunStopsOnTranslationError(t *testing.T) {
	graph := &fakeGraphUpdater{}
	translator := fakeBackfillTranslator{errFor: graph_events.ProfessorCreated}

	stats, err := newTestBackfill(t, newFakeBackfillSource(), translator, graph).
		Run(context.Background())
	if err == nil {
		t.Fatal("esperava erro")
	}
	if !strings.Contains(err.Error(), "ProfessorCreated") {
		t.Fatalf("erro = %v", err)
	}
	if stats.Events != 3 {
		t.Fatalf("events = %d; esperava 3 antes do professor", stats.Events)
	}
}

func TestBackfillRunStopsOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	stats, err := newTestBackfill(t, newFakeBackfillSource(), fakeBackfillTranslator{}, &fakeGraphUpdater{}).
		Run(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("erro = %v; esperava context.Canceled", err)
	}
	if stats.Events != 0 {
		t.Fatalf("events = %d", stats.Events)
	}
}

func TestNewBackfillValidation(t *testing.T) {
	source := newFakeBackfillSource()
	graph := &fakeGraphUpdater{}
	translator := NewSPARQLTranslator()

	tests := []struct {
		name       string
		source     BackfillSource
		translator Translator
		graph      graphUpdater
		graphIRI   string
	}{
		{name: "fonte", translator: translator, graph: graph, graphIRI: BackfillTestGraph},
		{name: "tradutor", source: source, graph: graph, graphIRI: BackfillTestGraph},
		{name: "grafo", source: source, translator: translator, graphIRI: BackfillTestGraph},
		{name: "iri", source: source, translator: translator, graph: graph, graphIRI: "http://example.com/search"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewBackfill(
				test.source, test.translator, test.graph, nil, test.graphIRI,
			); err == nil {
				t.Fatal("esperava erro")
			}
		})
	}
}
