package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

var (
	testAreaA        = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-111111111111")
	testAreaB        = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-222222222222")
	testInstitution  = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000001")
	testOrganization = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb")
	testProfessor    = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60")
)

type fakeGraph struct {
	called  int
	ctx     context.Context
	filters domain.Filters
	page    domain.Page
	result  domain.Result
	err     error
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

func TestServiceRejectsInvalidInputBeforeCallingGraph(t *testing.T) {
	tooManyAreas := make([]string, maxKnowledgeAreas+1)
	for index := range tooManyAreas {
		tooManyAreas[index] = testAreaA.String()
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
			name:  "institution com IRI",
			input: SearchInput{Institution: "urn:bussola:organization:" + testInstitution.String()},
			field: "institution",
		},
		{
			name:  "institution com slug",
			input: SearchInput{Institution: "utfpr"},
			field: "institution",
		},
		{
			name:  "institution nula",
			input: SearchInput{Institution: uuid.Nil.String()},
			field: "institution",
		},
		{
			name:  "organization com IRI",
			input: SearchInput{Organization: "urn:bussola:organizational-unit:" + testOrganization.String()},
			field: "organization",
		},
		{
			name:  "organization com texto livre",
			input: SearchInput{Organization: "departamento"},
			field: "organization",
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
		Name:           "  JOÃO   da Silva ",
		KnowledgeAreas: []string{testAreaA.String(), testAreaB.String()},
		Available:      "true",
		Institution:    testInstitution.String(),
		Organization:   testOrganization.String(),
		Page:           "2",
		PageSize:       "50",
	})
	if err != nil {
		t.Fatalf("Search() erro = %v", err)
	}

	if graph.called != 1 {
		t.Fatalf("Graph chamado %d vez(es), esperado 1", graph.called)
	}
	if graph.filters.Name != "joao da silva" {
		t.Errorf("filters.Name = %q, esperado %q", graph.filters.Name, "joao da silva")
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
	if graph.filters.Institution == nil || *graph.filters.Institution != testInstitution {
		t.Errorf("filters.Institution = %v, esperado %s", graph.filters.Institution, testInstitution)
	}
	if graph.filters.Organization == nil || *graph.filters.Organization != testOrganization {
		t.Errorf("filters.Organization = %v, esperado %s", graph.filters.Organization, testOrganization)
	}
	if graph.page != (domain.Page{Page: 2, PageSize: 50}) {
		t.Errorf("page = %+v, esperado {2 50}", graph.page)
	}
	if result.Total != 1 || len(result.Items) != 1 || result.Items[0].ID != testProfessor {
		t.Errorf("result = %+v, esperado professor %s", result, testProfessor)
	}
}

func TestServiceIgnoresEmptyName(t *testing.T) {
	for _, name := range []string{"", "   ", "\t\n"} {
		t.Run(fmt.Sprintf("nome=%q", name), func(t *testing.T) {
			graph := &fakeGraph{}
			service := NewService(graph, Config{PageSizeDefault: 20, PageSizeMax: 100})

			if _, err := service.Search(context.Background(), SearchInput{Name: name}); err != nil {
				t.Fatalf("Search() erro = %v", err)
			}
			if graph.filters.Name != "" {
				t.Fatalf("filters.Name = %q, esperado vazio", graph.filters.Name)
			}
		})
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
