package app

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

var (
	testAreaA               = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-111111111111")
	testAreaB               = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-222222222222")
	testOrganization        = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000001")
	testOrganizationB       = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000002")
	testOrganizationalUnit  = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb")
	testOrganizationalUnitB = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-aaaaaaaaaaaa")
	testProfessor           = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60")
)

type fakeGraph struct {
	called  int
	ctx     context.Context
	filters domain.Filters
	page    domain.Page
	result  domain.Result
	err     error

	filterCalls      int
	filterProfessors []domain.Professor
	filterResult     domain.FilterGraph
	filterErr        error
}

func (f *fakeGraph) SearchProfessors(ctx context.Context, filters domain.Filters, page domain.Page) (domain.Result, error) {
	f.called++
	f.ctx = ctx
	f.filters = filters
	f.page = page
	if f.err != nil {
		return domain.Result{}, f.err
	}
	return f.result, nil
}

func (f *fakeGraph) ResolveFilterGraph(_ context.Context, filters domain.Filters, professors []domain.Professor) (domain.FilterGraph, error) {
	f.filterCalls++
	f.filters = filters
	f.filterProfessors = professors
	if f.filterErr != nil {
		return domain.FilterGraph{}, f.filterErr
	}
	return f.filterResult, nil
}

type fakePublicationTitles struct {
	calls   int
	title   string
	matches []domain.PublicationTitleMatch
	err     error
}

func (f *fakePublicationTitles) MatchProfessors(_ context.Context, title string) ([]domain.PublicationTitleMatch, error) {
	f.calls++
	f.title = title
	if f.err != nil {
		return nil, f.err
	}
	return f.matches, nil
}

func TestServiceRejectsInvalidInputBeforeCallingGraph(t *testing.T) {
	tooManyAreas := make([]string, maxKnowledgeAreas+1)
	for index := range tooManyAreas {
		tooManyAreas[index] = testAreaA.String()
	}
	tooManyUnits := make([]string, maxOrganizationalUnits+1)
	for index := range tooManyUnits {
		tooManyUnits[index] = testOrganizationalUnit.String()
	}
	tooManyOrgs := make([]string, maxOrganizations+1)
	for index := range tooManyOrgs {
		tooManyOrgs[index] = testOrganization.String()
	}

	tests := []struct {
		name  string
		input SearchInput
		field string
	}{
		{
			name:  "knowledge_area com IRI",
			input: SearchInput{KnowledgeAreas: []string{"urn:bussola:knowledge-area:" + testAreaA.String()}},
			field: "knowledge_area",
		},
		{
			name:  "knowledge_area com slug",
			input: SearchInput{KnowledgeAreas: []string{"ciencia-da-computacao"}},
			field: "knowledge_area",
		},
		{
			name:  "knowledge_area com texto livre",
			input: SearchInput{KnowledgeAreas: []string{"Engenharia de Software"}},
			field: "knowledge_area",
		},
		{
			name:  "knowledge_area vazio",
			input: SearchInput{KnowledgeAreas: []string{""}},
			field: "knowledge_area",
		},
		{
			name:  "knowledge_area nulo",
			input: SearchInput{KnowledgeAreas: []string{uuid.Nil.String()}},
			field: "knowledge_area",
		},
		{
			name:  "uma das knowledge_areas inválida",
			input: SearchInput{KnowledgeAreas: []string{testAreaA.String(), "invalido"}},
			field: "knowledge_area",
		},
		{
			name:  "excesso de knowledge_areas",
			input: SearchInput{KnowledgeAreas: tooManyAreas},
			field: "knowledge_area",
		},
		{
			name:  "organization com IRI",
			input: SearchInput{Organizations: []string{"urn:bussola:organization:" + testOrganization.String()}},
			field: "organization",
		},
		{
			name:  "organization com slug",
			input: SearchInput{Organizations: []string{"utfpr"}},
			field: "organization",
		},
		{
			name:  "organization nula",
			input: SearchInput{Organizations: []string{uuid.Nil.String()}},
			field: "organization",
		},
		{
			name:  "uma das organizations inválida",
			input: SearchInput{Organizations: []string{testOrganization.String(), "invalido"}},
			field: "organization",
		},
		{
			name:  "excesso de organizations",
			input: SearchInput{Organizations: tooManyOrgs},
			field: "organization",
		},
		{
			name:  "organizational_unit com IRI",
			input: SearchInput{OrganizationalUnits: []string{"urn:bussola:organizational-unit:" + testOrganizationalUnit.String()}},
			field: "organizational_unit",
		},
		{
			name:  "organizational_unit com texto livre",
			input: SearchInput{OrganizationalUnits: []string{"departamento"}},
			field: "organizational_unit",
		},
		{
			name:  "organizational_unit vazio",
			input: SearchInput{OrganizationalUnits: []string{""}},
			field: "organizational_unit",
		},
		{
			name:  "organizational_unit nulo",
			input: SearchInput{OrganizationalUnits: []string{uuid.Nil.String()}},
			field: "organizational_unit",
		},
		{
			name:  "uma das organizational_units inválida",
			input: SearchInput{OrganizationalUnits: []string{testOrganizationalUnit.String(), "invalido"}},
			field: "organizational_unit",
		},
		{
			name:  "excesso de organizational_units",
			input: SearchInput{OrganizationalUnits: tooManyUnits},
			field: "organizational_unit",
		},
		{
			name:  "publication.title acima do limite",
			input: SearchInput{PublicationTitle: strings.Repeat("a", maxPublicationTitleLength+1)},
			field: "publication.title",
		},
		{
			name:  "available não booleano",
			input: SearchInput{Available: "sim"},
			field: "available",
		},
		{
			name:  "available numérico fora de 0/1",
			input: SearchInput{Available: "2"},
			field: "available",
		},
		{
			name:  "page zero",
			input: SearchInput{Page: "0"},
			field: "page",
		},
		{
			name:  "page negativa",
			input: SearchInput{Page: "-1"},
			field: "page",
		},
		{
			name:  "page não numérica",
			input: SearchInput{Page: "abc"},
			field: "page",
		},
		{
			name:  "page fracionária",
			input: SearchInput{Page: "1.5"},
			field: "page",
		},
		{
			name:  "page_size zero",
			input: SearchInput{PageSize: "0"},
			field: "page_size",
		},
		{
			name:  "page_size acima do máximo",
			input: SearchInput{PageSize: "101"},
			field: "page_size",
		},
		{
			name:  "page_size não numérico",
			input: SearchInput{PageSize: "muitos"},
			field: "page_size",
		},
		{
			name:  "theme.count.min negativo",
			input: SearchInput{ThemeCountMin: "-1"},
			field: "theme.count.min",
		},
		{
			name:  "theme.count.max não numérico",
			input: SearchInput{ThemeCountMax: "abc"},
			field: "theme.count.max",
		},
		{
			name:  "theme.count.min maior que max",
			input: SearchInput{ThemeCountMin: "4", ThemeCountMax: "2"},
			field: "theme.count.min",
		},
		{
			name:  "sort inválido",
			input: SearchInput{Sort: "publications"},
			field: "sort",
		},
		{
			name:  "order inválido",
			input: SearchInput{Order: "up"},
			field: "order",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			graph := &fakeGraph{}
			service := NewService(graph, Config{PageSizeDefault: 20, PageSizeMax: 100})

			_, err := service.Search(context.Background(), test.input)
			if err == nil {
				t.Fatal("Search() erro = nil, esperado ErrInvalidInput")
			}
			if !errors.Is(err, domain.ErrInvalidInput) {
				t.Fatalf("Search() erro = %v, esperado ErrInvalidInput", err)
			}
			if !strings.Contains(err.Error(), test.field) {
				t.Fatalf("mensagem de erro = %q, esperado mencionar %q", err.Error(), test.field)
			}
			if graph.called != 0 {
				t.Fatalf("Graph chamado %d vez(es), esperado 0", graph.called)
			}
		})
	}
}

func TestServicePassesValidatedFiltersToGraph(t *testing.T) {
	graph := &fakeGraph{
		result: domain.Result{
			Items: []domain.Professor{{ID: testProfessor, Name: "Maria Silva"}},
			Total: 1,
		},
	}
	service := NewService(graph, Config{PageSizeDefault: 20, PageSizeMax: 100})

	result, err := service.Search(context.Background(), SearchInput{
		KnowledgeAreas:      []string{testAreaA.String(), testAreaB.String()},
		Available:           "true",
		Organizations:       []string{testOrganization.String(), testOrganizationB.String()},
		OrganizationalUnits: []string{testOrganizationalUnit.String(), testOrganizationalUnitB.String()},
		Page:                "2",
		PageSize:            "50",
	})
	if err != nil {
		t.Fatalf("Search() erro = %v", err)
	}

	if graph.called != 1 {
		t.Fatalf("Graph chamado %d vez(es), esperado 1", graph.called)
	}
	if len(graph.filters.KnowledgeAreas) != 2 {
		t.Fatalf("len(filters.KnowledgeAreas) = %d, esperado 2", len(graph.filters.KnowledgeAreas))
	}
	if graph.filters.KnowledgeAreas[0] != testAreaA || graph.filters.KnowledgeAreas[1] != testAreaB {
		t.Errorf("KnowledgeAreas = %v, esperado %v", graph.filters.KnowledgeAreas, []uuid.UUID{testAreaA, testAreaB})
	}
	if graph.filters.Available == nil || !*graph.filters.Available {
		t.Errorf("filters.Available = %v, esperado true", graph.filters.Available)
	}
	if len(graph.filters.Organization) != 2 {
		t.Fatalf("len(filters.Organization) = %d, esperado 2", len(graph.filters.Organization))
	}
	if graph.filters.Organization[0] != testOrganization || graph.filters.Organization[1] != testOrganizationB {
		t.Errorf("Organization = %v", graph.filters.Organization)
	}
	if len(graph.filters.OrganizationalUnits) != 2 {
		t.Fatalf("len(filters.OrganizationalUnits) = %d, esperado 2", len(graph.filters.OrganizationalUnits))
	}
	if graph.filters.OrganizationalUnits[0] != testOrganizationalUnit || graph.filters.OrganizationalUnits[1] != testOrganizationalUnitB {
		t.Errorf("OrganizationalUnits = %v", graph.filters.OrganizationalUnits)
	}
	if graph.page != (domain.Page{Page: 2, PageSize: 50}) {
		t.Errorf("page = %+v, esperado {2 50}", graph.page)
	}
	if result.Total != 1 || len(result.Items) != 1 || result.Items[0].ID != testProfessor {
		t.Errorf("result = %+v, esperado professor %s", result, testProfessor)
	}
}

func TestServiceResolvesPublicationTitleToRankedProfessors(t *testing.T) {
	matches := []domain.PublicationTitleMatch{
		{ProfessorID: testProfessor, Score: -9.02, Rank: 1},
		{ProfessorID: testAreaA, Score: -4.5, Rank: 2},
	}
	graph := &fakeGraph{result: domain.Result{Items: []domain.Professor{}, Total: 0}}
	publications := &fakePublicationTitles{matches: matches}
	service := NewService(graph, Config{
		PageSizeDefault:   20,
		PageSizeMax:       100,
		PublicationTitles: publications,
	})

	if _, err := service.Search(context.Background(), SearchInput{
		PublicationTitle: "  dados abertos  ",
	}); err != nil {
		t.Fatalf("Search() erro = %v", err)
	}

	if publications.calls != 1 {
		t.Fatalf("MatchProfessors chamado %d vez(es), esperado 1", publications.calls)
	}
	if publications.title != "dados abertos" {
		t.Fatalf("título consultado = %q, esperado %q", publications.title, "dados abertos")
	}
	if graph.called != 1 {
		t.Fatalf("SearchProfessors chamado %d vez(es), esperado 1", graph.called)
	}
	if graph.filters.PublicationTitle != "dados abertos" {
		t.Errorf("filters.PublicationTitle = %q", graph.filters.PublicationTitle)
	}
	if len(graph.filters.PublicationProfessors) != 2 {
		t.Fatalf("len(filters.PublicationProfessors) = %d, esperado 2", len(graph.filters.PublicationProfessors))
	}
	if !reflect.DeepEqual(graph.filters.PublicationProfessors, matches) {
		t.Errorf("filters.PublicationProfessors = %+v, esperado %+v", graph.filters.PublicationProfessors, matches)
	}
}

func TestServiceSkipsPublicationFilterWhenTextIsEmpty(t *testing.T) {
	graph := &fakeGraph{}
	publications := &fakePublicationTitles{}
	service := NewService(graph, Config{
		PageSizeDefault:   20,
		PageSizeMax:       100,
		PublicationTitles: publications,
	})

	if _, err := service.Search(context.Background(), SearchInput{PublicationTitle: "   "}); err != nil {
		t.Fatalf("Search() erro = %v", err)
	}

	if publications.calls != 0 {
		t.Fatalf("MatchProfessors chamado %d vez(es), esperado 0", publications.calls)
	}
	if graph.filters.PublicationTitle != "" || len(graph.filters.PublicationProfessors) != 0 {
		t.Errorf("filtro de publicação aplicado sem texto: %+v", graph.filters)
	}
}

func TestServiceReturnsEmptyWithoutMatches(t *testing.T) {
	graph := &fakeGraph{}
	publications := &fakePublicationTitles{}
	service := NewService(graph, Config{
		PageSizeDefault:   20,
		PageSizeMax:       100,
		PublicationTitles: publications,
	})

	result, err := service.SearchGraph(context.Background(), SearchInput{PublicationTitle: "sem match"})
	if err != nil {
		t.Fatalf("SearchGraph() erro = %v", err)
	}

	if graph.called != 0 {
		t.Fatalf("SearchProfessors chamado %d vez(es), esperado 0", graph.called)
	}
	if graph.filterCalls != 0 {
		t.Fatalf("ResolveFilterGraph chamado %d vez(es), esperado 0", graph.filterCalls)
	}
	if result.Total != 0 || result.Items == nil || len(result.Items) != 0 {
		t.Fatalf("result = %+v, esperado vazio com Items não nulo", result)
	}
}

func TestServiceSearchGraphKeepsEntityFiltersWithoutPublicationMatches(t *testing.T) {
	graph := &fakeGraph{
		filterResult: domain.FilterGraph{
			Nodes: []domain.FilterNode{{
				ID:   testAreaA,
				Kind: domain.FilterNodeKnowledgeArea,
				Name: "Engenharia de Software",
			}},
		},
	}
	publications := &fakePublicationTitles{}
	service := NewService(graph, Config{
		PageSizeDefault:   20,
		PageSizeMax:       100,
		PublicationTitles: publications,
	})

	result, err := service.SearchGraph(context.Background(), SearchInput{
		KnowledgeAreas:   []string{testAreaA.String()},
		PublicationTitle: "sem match",
	})
	if err != nil {
		t.Fatalf("SearchGraph() erro = %v", err)
	}

	if graph.called != 0 {
		t.Fatalf("SearchProfessors chamado %d vez(es), esperado 0", graph.called)
	}
	if graph.filterCalls != 1 {
		t.Fatalf("ResolveFilterGraph chamado %d vez(es), esperado 1", graph.filterCalls)
	}
	if result.Total != 0 || len(result.Items) != 0 {
		t.Fatalf("result = %+v, esperado vazio", result)
	}
	if len(result.FilterGraph.Nodes) != 1 || result.FilterGraph.Nodes[0].ID != testAreaA {
		t.Fatalf("FilterGraph.Nodes = %+v, esperado nó da área", result.FilterGraph.Nodes)
	}
}

func TestServicePropagatesPublicationStoreError(t *testing.T) {
	graph := &fakeGraph{}
	publications := &fakePublicationTitles{err: fmt.Errorf("%w: postgres fora do ar", domain.ErrUnavailable)}
	service := NewService(graph, Config{
		PageSizeDefault:   20,
		PageSizeMax:       100,
		PublicationTitles: publications,
	})

	_, err := service.Search(context.Background(), SearchInput{PublicationTitle: "dados"})
	if !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("Search() erro = %v, esperado ErrUnavailable", err)
	}
	if graph.called != 0 {
		t.Fatalf("SearchProfessors chamado %d vez(es), esperado 0", graph.called)
	}
}

func TestServiceRejectsPublicationFilterWithoutStore(t *testing.T) {
	graph := &fakeGraph{}
	service := NewService(graph, Config{PageSizeDefault: 20, PageSizeMax: 100})

	_, err := service.Search(context.Background(), SearchInput{PublicationTitle: "dados"})
	if !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("Search() erro = %v, esperado ErrUnavailable", err)
	}
	if graph.called != 0 {
		t.Fatalf("SearchProfessors chamado %d vez(es), esperado 0", graph.called)
	}
}

func TestServiceParsesThemeCountAndSorting(t *testing.T) {
	graph := &fakeGraph{}
	service := NewService(graph, Config{PageSizeDefault: 20, PageSizeMax: 100})

	_, err := service.Search(context.Background(), SearchInput{
		ThemeCountMin: " 2 ",
		ThemeCountMax: "5",
		Sort:          " AVAILABILITY ",
		Order:         " DESC ",
	})
	if err != nil {
		t.Fatalf("Search() erro = %v", err)
	}
	if graph.filters.ThemeCountMin == nil || *graph.filters.ThemeCountMin != 2 {
		t.Fatalf("ThemeCountMin = %v, esperado 2", graph.filters.ThemeCountMin)
	}
	if graph.filters.ThemeCountMax == nil || *graph.filters.ThemeCountMax != 5 {
		t.Fatalf("ThemeCountMax = %v, esperado 5", graph.filters.ThemeCountMax)
	}
	if graph.filters.SortField != domain.SortFieldAvailability || graph.filters.SortOrder != domain.SortOrderDesc {
		t.Fatalf("sort = (%q, %q), esperado (availability, desc)", graph.filters.SortField, graph.filters.SortOrder)
	}

	graph = &fakeGraph{}
	service = NewService(graph, Config{PageSizeDefault: 20, PageSizeMax: 100})
	if _, err := service.Search(context.Background(), SearchInput{Order: "desc"}); err != nil {
		t.Fatalf("Search() erro = %v", err)
	}
	if graph.filters.SortField != domain.SortFieldName || graph.filters.SortOrder != domain.SortOrderDesc {
		t.Fatalf("order sem sort = (%q, %q), esperado (name, desc)", graph.filters.SortField, graph.filters.SortOrder)
	}
}

func TestServiceParsesAvailable(t *testing.T) {
	tests := []struct {
		name  string
		raw   string
		want  *bool
		empty bool
	}{
		{name: "ausente", raw: "", empty: true},
		{name: "true", raw: "true", want: boolPointer(true)},
		{name: "false", raw: "false", want: boolPointer(false)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			graph := &fakeGraph{}
			service := NewService(graph, Config{PageSizeDefault: 20, PageSizeMax: 100})

			if _, err := service.Search(context.Background(), SearchInput{Available: test.raw}); err != nil {
				t.Fatalf("Search() erro = %v", err)
			}

			got := graph.filters.Available
			if test.empty {
				if got != nil {
					t.Fatalf("filters.Available = %v, esperado nil", *got)
				}
				return
			}
			if got == nil {
				t.Fatal("filters.Available = nil, esperado não nulo")
			}
			if *got != *test.want {
				t.Fatalf("filters.Available = %v, esperado %v", *got, *test.want)
			}
		})
	}
}

func TestServiceAppliesPaginationDefaults(t *testing.T) {
	tests := []struct {
		name     string
		cfg      Config
		input    SearchInput
		page     int
		pageSize int
	}{
		{
			name:     "defaults do serviço",
			cfg:      Config{PageSizeDefault: 10, PageSizeMax: 50},
			page:     1,
			pageSize: 10,
		},
		{
			name:     "sem configuração usa defaults do pacote",
			cfg:      Config{},
			page:     1,
			pageSize: defaultPageSize,
		},
		{
			name:     "default maior que o máximo é limitado",
			cfg:      Config{PageSizeDefault: 500, PageSizeMax: 50},
			page:     1,
			pageSize: 50,
		},
		{
			name:     "valores explícitos",
			cfg:      Config{PageSizeDefault: 10, PageSizeMax: 50},
			input:    SearchInput{Page: "3", PageSize: "50"},
			page:     3,
			pageSize: 50,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			graph := &fakeGraph{}
			service := NewService(graph, test.cfg)

			if _, err := service.Search(context.Background(), test.input); err != nil {
				t.Fatalf("Search() erro = %v", err)
			}
			if graph.page.Page != test.page || graph.page.PageSize != test.pageSize {
				t.Fatalf("page = %+v, esperado {%d %d}", graph.page, test.page, test.pageSize)
			}
		})
	}
}

func TestServiceRespectsCustomPageSizeMax(t *testing.T) {
	graph := &fakeGraph{}
	service := NewService(graph, Config{PageSizeDefault: 10, PageSizeMax: 50})

	if _, err := service.Search(context.Background(), SearchInput{PageSize: "51"}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("page_size 51 erro = %v, esperado ErrInvalidInput", err)
	}
	if graph.called != 0 {
		t.Fatalf("Graph chamado %d vez(es), esperado 0", graph.called)
	}

	if _, err := service.Search(context.Background(), SearchInput{PageSize: "50"}); err != nil {
		t.Fatalf("page_size 50 erro = %v, esperado nil", err)
	}
	if graph.page.PageSize != 50 {
		t.Fatalf("page.PageSize = %d, esperado 50", graph.page.PageSize)
	}
}

func TestServicePropagatesGraphError(t *testing.T) {
	graph := &fakeGraph{err: fmt.Errorf("%w: fuseki fora do ar", domain.ErrUnavailable)}
	service := NewService(graph, Config{PageSizeDefault: 20, PageSizeMax: 100})

	_, err := service.Search(context.Background(), SearchInput{})
	if !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("Search() erro = %v, esperado ErrUnavailable", err)
	}
	if graph.called != 1 {
		t.Fatalf("Graph chamado %d vez(es), esperado 1", graph.called)
	}
}

func TestServiceReturnsEmptyItemsSlice(t *testing.T) {
	graph := &fakeGraph{result: domain.Result{Total: 0}}
	service := NewService(graph, Config{PageSizeDefault: 20, PageSizeMax: 100})

	result, err := service.Search(context.Background(), SearchInput{})
	if err != nil {
		t.Fatalf("Search() erro = %v", err)
	}
	if result.Items == nil {
		t.Fatal("result.Items = nil, esperado slice vazio")
	}
	if len(result.Items) != 0 {
		t.Fatalf("len(result.Items) = %d, esperado 0", len(result.Items))
	}
}

func TestServicePassesContextToGraph(t *testing.T) {
	type contextKey struct{}
	graph := &fakeGraph{}
	service := NewService(graph, Config{PageSizeDefault: 20, PageSizeMax: 100})

	ctx := context.WithValue(context.Background(), contextKey{}, "requisicao")
	if _, err := service.Search(ctx, SearchInput{}); err != nil {
		t.Fatalf("Search() erro = %v", err)
	}
	if got := graph.ctx.Value(contextKey{}); got != "requisicao" {
		t.Fatalf("contexto recebido pelo Graph = %v, esperado %q", got, "requisicao")
	}
}

func boolPointer(value bool) *bool {
	return &value
}

func TestServiceSearchGraphResolvesFilterEntities(t *testing.T) {
	graph := &fakeGraph{
		result: domain.Result{
			Items: []domain.Professor{{ID: testProfessor, Name: "Maria Silva"}},
			Total: 1,
		},
		filterResult: domain.FilterGraph{
			Nodes: []domain.FilterNode{{ID: testAreaA, Kind: domain.FilterNodeKnowledgeArea, Name: "Engenharia de Software"}},
			Links: []domain.FilterLink{{From: testAreaA, To: testAreaB, Label: domain.FilterLinkBroader}},
		},
	}
	service := NewService(graph, Config{PageSizeDefault: 20, PageSizeMax: 100})

	result, err := service.SearchGraph(context.Background(), SearchInput{
		KnowledgeAreas: []string{testAreaB.String()},
	})
	if err != nil {
		t.Fatalf("SearchGraph() erro = %v", err)
	}
	if graph.called != 1 {
		t.Fatalf("SearchProfessors chamado %d vez(es), esperado 1", graph.called)
	}
	if graph.filterCalls != 1 {
		t.Fatalf("ResolveFilterGraph chamado %d vez(es), esperado 1", graph.filterCalls)
	}
	if len(graph.filterProfessors) != 1 || graph.filterProfessors[0].ID != testProfessor {
		t.Fatalf("professores do filtro = %+v, esperado professor da página", graph.filterProfessors)
	}
	if len(result.FilterGraph.Nodes) != 1 || result.FilterGraph.Nodes[0].ID != testAreaA {
		t.Fatalf("FilterGraph.Nodes = %+v", result.FilterGraph.Nodes)
	}
	if len(result.FilterGraph.Links) != 1 || result.FilterGraph.Links[0].Label != domain.FilterLinkBroader {
		t.Fatalf("FilterGraph.Links = %+v", result.FilterGraph.Links)
	}
}

func TestServiceSearchGraphSkipsResolveWithoutEntityFilters(t *testing.T) {
	graph := &fakeGraph{}
	service := NewService(graph, Config{PageSizeDefault: 20, PageSizeMax: 100})

	if _, err := service.SearchGraph(context.Background(), SearchInput{Available: "true"}); err != nil {
		t.Fatalf("SearchGraph() erro = %v", err)
	}
	if graph.filterCalls != 0 {
		t.Fatalf("ResolveFilterGraph chamado %d vez(es), esperado 0", graph.filterCalls)
	}
}

func TestServiceSearchGraphPropagatesResolveError(t *testing.T) {
	graph := &fakeGraph{filterErr: fmt.Errorf("%w: fuseki fora do ar", domain.ErrUnavailable)}
	service := NewService(graph, Config{PageSizeDefault: 20, PageSizeMax: 100})

	_, err := service.SearchGraph(context.Background(), SearchInput{
		Organizations: []string{testOrganization.String()},
	})
	if !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("SearchGraph() erro = %v, esperado ErrUnavailable", err)
	}
}

func TestServiceFiltersPublicationsWithoutMatch(t *testing.T) {
	matchingPub := uuid.Must(uuid.NewV7())
	otherPub := uuid.Must(uuid.NewV7())
	graph := &fakeGraph{
		result: domain.Result{
			Items: []domain.Professor{{
				ID:   testProfessor,
				Name: "Maria Silva",
				Publications: []domain.Publication{
					{ID: matchingPub, Title: "Dados abertos"},
					{ID: otherPub, Title: "Outra coisa"},
				},
			}},
			Total: 1,
		},
	}
	service := NewService(graph, Config{
		PageSizeDefault: 20,
		PageSizeMax:     100,
		PublicationTitles: &fakePublicationTitles{matches: []domain.PublicationTitleMatch{
			{ProfessorID: testProfessor, Score: -9.0, Rank: 1, PublicationIDs: []uuid.UUID{matchingPub}},
		}},
	})

	result, err := service.Search(context.Background(), SearchInput{PublicationTitle: "dados abertos"})
	if err != nil {
		t.Fatalf("Search() erro = %v", err)
	}
	if result.Total != 1 {
		t.Fatalf("Total = %d, esperado 1", result.Total)
	}
	if len(result.Items) != 1 {
		t.Fatalf("len(Items) = %d, esperado 1", len(result.Items))
	}
	if len(result.Items[0].Publications) != 1 || result.Items[0].Publications[0].ID != matchingPub {
		t.Fatalf("Publications = %+v, esperado so a com match", result.Items[0].Publications)
	}
}

func TestServiceDropsProfessorWithoutMatchedPublications(t *testing.T) {
	matchingPub := uuid.Must(uuid.NewV7())
	graph := &fakeGraph{
		result: domain.Result{
			Items: []domain.Professor{
				{
					ID:   testProfessor,
					Name: "Com match",
					Publications: []domain.Publication{
						{ID: matchingPub, Title: "Dados abertos"},
					},
				},
				{
					ID:   testAreaA,
					Name: "Sem match no grafo",
					Publications: []domain.Publication{
						{ID: uuid.Must(uuid.NewV7()), Title: "Nao relacionada"},
					},
				},
			},
			Total: 2,
		},
	}
	otherPub := graph.result.Items[1].Publications[0].ID
	service := NewService(graph, Config{
		PageSizeDefault: 20,
		PageSizeMax:     100,
		PublicationTitles: &fakePublicationTitles{matches: []domain.PublicationTitleMatch{
			{ProfessorID: testProfessor, Score: -9.0, Rank: 1, PublicationIDs: []uuid.UUID{matchingPub}},
			{ProfessorID: testAreaA, Score: -4.5, Rank: 2, PublicationIDs: []uuid.UUID{uuid.Must(uuid.NewV7())}},
		}},
	})
	_ = otherPub

	result, err := service.Search(context.Background(), SearchInput{PublicationTitle: "dados"})
	if err != nil {
		t.Fatalf("Search() erro = %v", err)
	}
	if len(result.Items) != 1 || result.Items[0].ID != testProfessor {
		t.Fatalf("Items = %+v, esperado so o professor com match", result.Items)
	}
	if result.Total != 1 {
		t.Fatalf("Total = %d, esperado 1 (decrementado)", result.Total)
	}
}

func TestServiceKeepsAllWhenStoreOmitsPublicationIDs(t *testing.T) {
	pub := uuid.Must(uuid.NewV7())
	graph := &fakeGraph{
		result: domain.Result{
			Items: []domain.Professor{{
				ID:           testProfessor,
				Name:         "Maria Silva",
				Publications: []domain.Publication{{ID: pub, Title: "Qualquer"}},
			}},
			Total: 1,
		},
	}
	service := NewService(graph, Config{
		PageSizeDefault: 20,
		PageSizeMax:     100,
		PublicationTitles: &fakePublicationTitles{matches: []domain.PublicationTitleMatch{
			{ProfessorID: testProfessor, Score: -9.0, Rank: 1},
		}},
	})

	result, err := service.Search(context.Background(), SearchInput{PublicationTitle: "dados"})
	if err != nil {
		t.Fatalf("Search() erro = %v", err)
	}
	if len(result.Items) != 1 || len(result.Items[0].Publications) != 1 {
		t.Fatalf("resultado deveria manter comportamento antigo sem IDs: %+v", result)
	}
}
