package transport_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/search/app"
	"br.edu.utfpr.bussola/api/internal/search/domain"
	"br.edu.utfpr.bussola/api/internal/search/transport"
)

var (
	testAreaA               = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-111111111111")
	testAreaB               = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-222222222222")
	testOrganization        = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000001")
	testOrganizationB       = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000002")
	testOrganizationalUnit  = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb")
	testOrganizationalUnitB = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-aaaaaaaaaaaa")
	testProfessor           = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60")
	testProfessor2          = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-0a1b2c3d4e5f")
	testTheme               = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-777777777777")
)

type fakeGraph struct {
	calls   int
	filters domain.Filters
	page    domain.Page
	result  domain.Result
	err     error

	filterResult domain.FilterGraph
	filterErr    error
}

func (f *fakeGraph) SearchProfessors(_ context.Context, filters domain.Filters, page domain.Page) (domain.Result, error) {
	f.calls++
	f.filters = filters
	f.page = page
	if f.err != nil {
		return domain.Result{}, f.err
	}
	return f.result, nil
}

func (f *fakeGraph) ResolveFilterGraph(_ context.Context, filters domain.Filters, _ []domain.Professor) (domain.FilterGraph, error) {
	f.filters = filters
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

func defaultAppConfig() app.Config {
	return app.Config{PageSizeDefault: 20, PageSizeMax: 100}
}

func newMux(graph *fakeGraph, cfg app.Config, handlerDefaultPageSize int) http.Handler {
	service := app.NewService(graph, cfg)
	handler := transport.NewHandler(service, handlerDefaultPageSize)
	mux := chi.NewRouter()
	handler.Register(mux)
	return mux
}

func doGet(t *testing.T, mux http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
	return recorder
}

func decodeSearchBody(t *testing.T, recorder *httptest.ResponseRecorder) searchBody {
	t.Helper()
	var body searchBody
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("JSON inválido (%q): %v", recorder.Body.String(), err)
	}
	return body
}

func decodeErrorMessage(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("JSON de erro inválido (%q): %v", recorder.Body.String(), err)
	}
	return body.Error
}

type searchBody struct {
	Metadata struct {
		Total    int `json:"total"`
		Page     int `json:"page"`
		PageSize int `json:"page_size"`
	} `json:"metadata"`
	Data []json.RawMessage `json:"data"`
}

func TestSearchParsesAllFilters(t *testing.T) {
	graph := &fakeGraph{result: domain.Result{Items: []domain.Professor{}, Total: 0}}
	mux := newMux(graph, defaultAppConfig(), 20)

	query := url.Values{}
	query.Add("knowledge_area", testAreaA.String())
	query.Add("knowledge_area", testAreaB.String())
	query.Set("available", "true")
	query.Add("organization", testOrganization.String())
	query.Add("organization", testOrganizationB.String())
	query.Add("organizational_unit", testOrganizationalUnit.String())
	query.Add("organizational_unit", testOrganizationalUnitB.String())
	query.Set("page", "2")
	query.Set("page_size", "50")
	query.Set("parametro_desconhecido", "ignorado")

	recorder := doGet(t, mux, "/search/v1?"+query.Encode())
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200 (corpo: %s)", recorder.Code, recorder.Body.String())
	}

	if graph.calls != 1 {
		t.Fatalf("Graph chamado %d vez(es), esperado 1", graph.calls)
	}
	if len(graph.filters.KnowledgeAreas) != 2 ||
		graph.filters.KnowledgeAreas[0] != testAreaA ||
		graph.filters.KnowledgeAreas[1] != testAreaB {
		t.Errorf("filters.KnowledgeAreas = %v, esperado [%s %s]", graph.filters.KnowledgeAreas, testAreaA, testAreaB)
	}
	if graph.filters.Available == nil || !*graph.filters.Available {
		t.Errorf("filters.Available = %v, esperado true", graph.filters.Available)
	}
	if len(graph.filters.Organization) != 2 ||
		graph.filters.Organization[0] != testOrganization ||
		graph.filters.Organization[1] != testOrganizationB {
		t.Errorf("filters.Organization = %v", graph.filters.Organization)
	}
	if len(graph.filters.OrganizationalUnits) != 2 ||
		graph.filters.OrganizationalUnits[0] != testOrganizationalUnit ||
		graph.filters.OrganizationalUnits[1] != testOrganizationalUnitB {
		t.Errorf("filters.OrganizationalUnits = %v", graph.filters.OrganizationalUnits)
	}
	if graph.page != (domain.Page{Page: 2, PageSize: 50}) {
		t.Errorf("page = %+v, esperado {2 50}", graph.page)
	}

	body := decodeSearchBody(t, recorder)
	if body.Metadata.Total != 0 || body.Metadata.Page != 2 || body.Metadata.PageSize != 50 {
		t.Errorf("metadata = %+v, esperado {0 2 50}", body.Metadata)
	}
	if body.Data == nil || len(body.Data) != 0 {
		t.Errorf("data = %v, esperado []", body.Data)
	}
}

func TestSearchParsesRichFiltersSortingAndPagination(t *testing.T) {
	graph := &fakeGraph{result: domain.Result{Items: []domain.Professor{}, Total: 0}}
	mux := newMux(graph, defaultAppConfig(), 20)

	query := url.Values{}
	query.Set("professor.name", "Maria Silva")
	query.Set("theme.count.min", "1")
	query.Set("theme.count.max", "3")
	query.Set("available", "true")
	query.Set("sort", "theme_count")
	query.Set("order", "desc")
	query.Set("page", "2")
	query.Set("page_size", "15")

	recorder := doGet(t, mux, "/search/v1/list?"+query.Encode())
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200 (corpo: %s)", recorder.Code, recorder.Body.String())
	}
	if graph.calls != 1 {
		t.Fatalf("Graph chamado %d vez(es), esperado 1", graph.calls)
	}
	if graph.filters.ProfessorName != "Maria Silva" {
		t.Errorf("filters.ProfessorName = %q", graph.filters.ProfessorName)
	}
	if graph.filters.ThemeCountMin == nil || *graph.filters.ThemeCountMin != 1 {
		t.Errorf("filters.ThemeCountMin = %v, esperado 1", graph.filters.ThemeCountMin)
	}
	if graph.filters.ThemeCountMax == nil || *graph.filters.ThemeCountMax != 3 {
		t.Errorf("filters.ThemeCountMax = %v, esperado 3", graph.filters.ThemeCountMax)
	}
	if graph.filters.Available == nil || !*graph.filters.Available {
		t.Errorf("filters.Available = %v, esperado true", graph.filters.Available)
	}
	if graph.filters.SortField != domain.SortFieldThemeCount {
		t.Errorf("filters.SortField = %q, esperado theme_count", graph.filters.SortField)
	}
	if graph.filters.SortOrder != domain.SortOrderDesc {
		t.Errorf("filters.SortOrder = %q, esperado desc", graph.filters.SortOrder)
	}
	if graph.page != (domain.Page{Page: 2, PageSize: 15}) {
		t.Errorf("page = %+v, esperado {2 15}", graph.page)
	}
}

func TestSearchIgnoresMalformedUnknownQueryKeys(t *testing.T) {
	graph := &fakeGraph{result: domain.Result{Items: []domain.Professor{}, Total: 0}}
	mux := newMux(graph, defaultAppConfig(), 20)

	recorder := doGet(t, mux, "/search/v1/list?desconhecido[=valor&professor.name=Maria")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200 (corpo: %s)", recorder.Code, recorder.Body.String())
	}
	if graph.filters.ProfessorName != "Maria" {
		t.Errorf("filters.ProfessorName = %q, esperado Maria", graph.filters.ProfessorName)
	}
}

func TestSearchParsesPublicationTitle(t *testing.T) {
	graph := &fakeGraph{result: domain.Result{Items: []domain.Professor{}, Total: 0}}
	publications := &fakePublicationTitles{matches: []domain.PublicationTitleMatch{
		{ProfessorID: testProfessor, Score: -9.02, Rank: 1},
	}}
	service := app.NewService(graph, app.Config{
		PageSizeDefault:   20,
		PageSizeMax:       100,
		PublicationTitles: publications,
	})
	handler := transport.NewHandler(service, 20)
	mux := chi.NewRouter()
	handler.Register(mux)

	recorder := doGet(t, mux, "/search/v1?publication.title="+url.QueryEscape("  dados abertos  "))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200 (corpo: %s)", recorder.Code, recorder.Body.String())
	}

	if publications.calls != 1 {
		t.Fatalf("MatchProfessors chamado %d vez(es), esperado 1", publications.calls)
	}
	if publications.title != "dados abertos" {
		t.Errorf("título consultado = %q, esperado %q", publications.title, "dados abertos")
	}
	if graph.filters.PublicationTitle != "dados abertos" {
		t.Errorf("filters.PublicationTitle = %q", graph.filters.PublicationTitle)
	}
	if len(graph.filters.PublicationProfessors) != 1 ||
		graph.filters.PublicationProfessors[0].ProfessorID != testProfessor {
		t.Errorf("filters.PublicationProfessors = %+v", graph.filters.PublicationProfessors)
	}
}

func TestSearchRejectsRepeatedNonRepeatableParams(t *testing.T) {
	tests := []struct {
		name  string
		query url.Values
		field string
	}{
		{
			name:  "available",
			query: url.Values{"available": {"true", "false"}},
			field: "available",
		},
		{
			name:  "page",
			query: url.Values{"page": {"1", "2"}},
			field: "page",
		},
		{
			name:  "page_size",
			query: url.Values{"page_size": {"10", "20"}},
			field: "page_size",
		},
		{
			name:  "publication.title",
			query: url.Values{"publication.title": {"dados", "abertos"}},
			field: "publication.title",
		},
		{
			name:  "theme.count.min",
			query: url.Values{"theme.count.min": {"1", "2"}},
			field: "theme.count.min",
		},
		{
			name:  "theme.count.max",
			query: url.Values{"theme.count.max": {"1", "2"}},
			field: "theme.count.max",
		},
		{
			name:  "sort",
			query: url.Values{"sort": {"name", "availability"}},
			field: "sort",
		},
		{
			name:  "order",
			query: url.Values{"order": {"asc", "desc"}},
			field: "order",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			graph := &fakeGraph{}
			mux := newMux(graph, defaultAppConfig(), 20)

			recorder := doGet(t, mux, "/search/v1?"+test.query.Encode())
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, esperado 400 (corpo: %s)", recorder.Code, recorder.Body.String())
			}
			if message := decodeErrorMessage(t, recorder); !strings.Contains(message, test.field) {
				t.Errorf("mensagem = %q, esperado mencionar %q", message, test.field)
			}
			if graph.calls != 0 {
				t.Fatalf("Graph chamado %d vez(es), esperado 0", graph.calls)
			}
		})
	}
}

func TestSearchRejectsInvalidInput(t *testing.T) {
	tooManyAreas := make(url.Values)
	for index := 0; index < 21; index++ {
		tooManyAreas.Add("knowledge_area", testAreaA.String())
	}
	tooManyUnits := make(url.Values)
	for index := 0; index < 21; index++ {
		tooManyUnits.Add("organizational_unit", testOrganizationalUnit.String())
	}
	tooManyOrgs := make(url.Values)
	for index := 0; index < 21; index++ {
		tooManyOrgs.Add("organization", testOrganization.String())
	}

	tests := []struct {
		name  string
		query url.Values
		field string
	}{
		{
			name:  "knowledge_area com IRI",
			query: url.Values{"knowledge_area": {"urn:bussola:knowledge-area:" + testAreaA.String()}},
			field: "knowledge_area",
		},
		{
			name:  "knowledge_area com texto livre",
			query: url.Values{"knowledge_area": {"Engenharia de Software"}},
			field: "knowledge_area",
		},
		{
			name:  "knowledge_area vazio",
			query: url.Values{"knowledge_area": {""}},
			field: "knowledge_area",
		},
		{
			name:  "excesso de knowledge_area",
			query: tooManyAreas,
			field: "knowledge_area",
		},
		{
			name:  "organization inválida",
			query: url.Values{"organization": {"utfpr"}},
			field: "organization",
		},
		{
			name:  "organization com IRI",
			query: url.Values{"organization": {"urn:bussola:organization:" + testOrganization.String()}},
			field: "organization",
		},
		{
			name:  "organization vazia",
			query: url.Values{"organization": {""}},
			field: "organization",
		},
		{
			name:  "uma das organizations inválida",
			query: url.Values{"organization": {testOrganization.String(), "invalido"}},
			field: "organization",
		},
		{
			name:  "excesso de organization",
			query: tooManyOrgs,
			field: "organization",
		},
		{
			name:  "organizational_unit inválida",
			query: url.Values{"organizational_unit": {"departamento"}},
			field: "organizational_unit",
		},
		{
			name:  "organizational_unit com IRI",
			query: url.Values{"organizational_unit": {"urn:bussola:organizational-unit:" + testOrganizationalUnit.String()}},
			field: "organizational_unit",
		},
		{
			name:  "excesso de organizational_unit",
			query: tooManyUnits,
			field: "organizational_unit",
		},
		{
			name:  "available não booleano",
			query: url.Values{"available": {"sim"}},
			field: "available",
		},
		{
			name:  "available numérico",
			query: url.Values{"available": {"2"}},
			field: "available",
		},
		{
			name:  "page zero",
			query: url.Values{"page": {"0"}},
			field: "page",
		},
		{
			name:  "page negativa",
			query: url.Values{"page": {"-1"}},
			field: "page",
		},
		{
			name:  "page não numérica",
			query: url.Values{"page": {"abc"}},
			field: "page",
		},
		{
			name:  "page_size zero",
			query: url.Values{"page_size": {"0"}},
			field: "page_size",
		},
		{
			name:  "page_size acima do máximo",
			query: url.Values{"page_size": {"101"}},
			field: "page_size",
		},
		{
			name:  "page_size não numérico",
			query: url.Values{"page_size": {"muitos"}},
			field: "page_size",
		},
		{
			name:  "publication.title acima do limite",
			query: url.Values{"publication.title": {strings.Repeat("a", 201)}},
			field: "publication.title",
		},
		{
			name:  "theme.count.min negativo",
			query: url.Values{"theme.count.min": {"-1"}},
			field: "theme.count.min",
		},
		{
			name:  "theme.count.max não numérico",
			query: url.Values{"theme.count.max": {"muitos"}},
			field: "theme.count.max",
		},
		{
			name:  "theme.count.min maior que max",
			query: url.Values{"theme.count.min": {"3"}, "theme.count.max": {"1"}},
			field: "theme.count.min",
		},
		{
			name:  "sort inválido",
			query: url.Values{"sort": {"publications"}},
			field: "sort",
		},
		{
			name:  "order inválido",
			query: url.Values{"order": {"up"}},
			field: "order",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			graph := &fakeGraph{}
			mux := newMux(graph, defaultAppConfig(), 20)

			recorder := doGet(t, mux, "/search/v1?"+test.query.Encode())
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, esperado 400 (corpo: %s)", recorder.Code, recorder.Body.String())
			}
			if message := decodeErrorMessage(t, recorder); !strings.Contains(message, test.field) {
				t.Errorf("mensagem = %q, esperado mencionar %q", message, test.field)
			}
			if graph.calls != 0 {
				t.Fatalf("Graph chamado %d vez(es), esperado 0", graph.calls)
			}
		})
	}
}

func TestSearchReturnsEmptyDataAsArray(t *testing.T) {
	graph := &fakeGraph{result: domain.Result{Total: 0}}
	mux := newMux(graph, defaultAppConfig(), 20)

	recorder := doGet(t, mux, "/search/v1")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}

	body := decodeSearchBody(t, recorder)
	if body.Metadata.Total != 0 || body.Metadata.Page != 1 || body.Metadata.PageSize != 20 {
		t.Errorf("metadata = %+v, esperado {0 1 20}", body.Metadata)
	}
	if body.Data == nil {
		t.Fatal("data = null, esperado []")
	}
	if len(body.Data) != 0 {
		t.Fatalf("len(data) = %d, esperado 0", len(body.Data))
	}
	if !strings.Contains(recorder.Body.String(), `"data":[]`) {
		t.Errorf("corpo = %s, esperado data:[]", recorder.Body.String())
	}
}

func TestSearchAppliesConfiguredPageSizeDefault(t *testing.T) {
	graph := &fakeGraph{result: domain.Result{Total: 0}}
	cfg := app.Config{PageSizeDefault: 10, PageSizeMax: 50}
	mux := newMux(graph, cfg, cfg.PageSizeDefault)

	recorder := doGet(t, mux, "/search/v1")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200", recorder.Code)
	}

	body := decodeSearchBody(t, recorder)
	if body.Metadata.Page != 1 || body.Metadata.PageSize != 10 {
		t.Errorf("metadata = %+v, esperado page=1 page_size=10", body.Metadata)
	}
	if graph.page != (domain.Page{Page: 1, PageSize: 10}) {
		t.Errorf("page = %+v, esperado {1 10}", graph.page)
	}

	recorder = doGet(t, mux, "/search/v1?page_size=51")
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("page_size=51 status = %d, esperado 400", recorder.Code)
	}
}

func TestSearchSerializesProfessors(t *testing.T) {
	available := true
	availabilityID := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-555555555555")
	availabilityTerm := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-333333333333")
	publicationID := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-a00000000001")
	publicationNoMetadata := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-a00000000002")
	publicationYear := 2024
	publicationDOI := "10.1000/bussola.1"

	graph := &fakeGraph{result: domain.Result{
		Total: 2,
		Items: []domain.Professor{
			{
				ID:   testProfessor,
				Name: "Maria Silva",
				Organizations: []domain.Organization{{
					ID:              testOrganizationalUnit,
					Name:            "Departamento de Informática",
					InstitutionID:   testOrganization,
					InstitutionName: "Universidade Tecnológica Federal do Paraná",
				}},
				KnowledgeAreas: []domain.KnowledgeArea{{
					ID:   testAreaA,
					Name: "Engenharia de Software",
					Path: "ciencias-exatas-e-da-terra/ciencia-da-computacao/engenharia-de-software",
				}},
				Themes: []domain.Theme{{
					ID:          testTheme,
					Title:       "Busca semântica",
					Description: "Pesquisa",
				}},
				Publications: []domain.Publication{
					{
						ID:       publicationID,
						Title:    "Dados abertos no setor público",
						Details:  "Capítulo sobre transparência.",
						Category: "Capítulos de livros publicados",
						Year:     &publicationYear,
						DOI:      &publicationDOI,
					},
					{
						ID:       publicationNoMetadata,
						Title:    "Aprendizagem de máquina",
						Details:  "Estudo aplicado.",
						Category: "Artigos completos publicados em periódicos",
					},
				},
				Available: &available,
				Availability: &domain.Availability{
					ID:             availabilityID,
					AcademicTermID: availabilityTerm,
					Status:         domain.AvailabilityStatusAvailable,
					Available:      true,
					ThemeIDs:       []uuid.UUID{testTheme},
				},
				LattesURL: "http://lattes.cnpq.br/1234567890123456",
			},
			{
				ID:             testProfessor2,
				Name:           "João Souza",
				Organizations:  []domain.Organization{},
				KnowledgeAreas: []domain.KnowledgeArea{},
				Themes:         []domain.Theme{},
			},
		},
	}}
	mux := newMux(graph, defaultAppConfig(), 20)

	recorder := doGet(t, mux, "/search/v1")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200", recorder.Code)
	}

	body := decodeSearchBody(t, recorder)
	if body.Metadata.Total != 2 || body.Metadata.Page != 1 || body.Metadata.PageSize != 20 {
		t.Errorf("metadata = %+v, esperado {2 1 20}", body.Metadata)
	}
	if len(body.Data) != 2 {
		t.Fatalf("len(data) = %d, esperado 2", len(body.Data))
	}

	var first map[string]json.RawMessage
	if err := json.Unmarshal(body.Data[0], &first); err != nil {
		t.Fatalf("item 0 inválido: %v", err)
	}
	if got := string(first["id"]); got != strconv.Quote(testProfessor.String()) {
		t.Errorf("data[0].id = %s, esperado %s", got, testProfessor)
	}
	if got := string(first["name"]); got != `"Maria Silva"` {
		t.Errorf("data[0].name = %s", got)
	}
	if got := string(first["available"]); got != "true" {
		t.Errorf("data[0].available = %s, esperado true", got)
	}
	var availability struct {
		ID             string   `json:"id"`
		AcademicTermID string   `json:"academic_term_id"`
		Status         string   `json:"status"`
		Available      bool     `json:"available"`
		ThemeIDs       []string `json:"theme_ids"`
	}
	if err := json.Unmarshal(first["availability"], &availability); err != nil {
		t.Fatalf("availability inválida: %v", err)
	}
	if availability.ID != availabilityID.String() ||
		availability.AcademicTermID != availabilityTerm.String() ||
		availability.Status != "available" ||
		!availability.Available ||
		len(availability.ThemeIDs) != 1 ||
		availability.ThemeIDs[0] != testTheme.String() {
		t.Errorf("data[0].availability = %+v", availability)
	}
	if got := string(first["lattes_url"]); got != `"http://lattes.cnpq.br/1234567890123456"` {
		t.Errorf("data[0].lattes_url = %s", got)
	}

	var organizations []struct {
		ID              string `json:"id"`
		Name            string `json:"name"`
		InstitutionID   string `json:"institution_id"`
		InstitutionName string `json:"institution_name"`
	}
	if err := json.Unmarshal(first["organizations"], &organizations); err != nil {
		t.Fatalf("organizations inválidas: %v", err)
	}
	if len(organizations) != 1 {
		t.Fatalf("len(organizations) = %d, esperado 1", len(organizations))
	}
	if organizations[0].ID != testOrganizationalUnit.String() ||
		organizations[0].Name != "Departamento de Informática" ||
		organizations[0].InstitutionID != testOrganization.String() ||
		organizations[0].InstitutionName != "Universidade Tecnológica Federal do Paraná" {
		t.Errorf("organization = %+v", organizations[0])
	}

	var knowledgeAreas []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Path string `json:"path"`
	}
	if err := json.Unmarshal(first["knowledge_areas"], &knowledgeAreas); err != nil {
		t.Fatalf("knowledge_areas inválidas: %v", err)
	}
	if len(knowledgeAreas) != 1 ||
		knowledgeAreas[0].ID != testAreaA.String() ||
		knowledgeAreas[0].Name != "Engenharia de Software" ||
		knowledgeAreas[0].Path != "ciencias-exatas-e-da-terra/ciencia-da-computacao/engenharia-de-software" {
		t.Errorf("knowledge_area = %+v", knowledgeAreas)
	}

	var themes []struct {
		ID          string `json:"id"`
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(first["themes"], &themes); err != nil {
		t.Fatalf("themes inválidos: %v", err)
	}
	if len(themes) != 1 ||
		themes[0].ID != testTheme.String() ||
		themes[0].Title != "Busca semântica" ||
		themes[0].Description != "Pesquisa" {
		t.Errorf("theme = %+v", themes)
	}

	var publications []struct {
		ID       string  `json:"id"`
		Title    string  `json:"title"`
		Details  string  `json:"details"`
		Category string  `json:"category"`
		Year     *int    `json:"year"`
		DOI      *string `json:"doi"`
	}
	if err := json.Unmarshal(first["publications"], &publications); err != nil {
		t.Fatalf("publications inválidas: %v", err)
	}
	if len(publications) != 2 {
		t.Fatalf("len(publications) = %d, esperado 2", len(publications))
	}
	if publications[0].ID != publicationID.String() ||
		publications[0].Title != "Dados abertos no setor público" ||
		publications[0].Details != "Capítulo sobre transparência." ||
		publications[0].Category != "Capítulos de livros publicados" ||
		publications[0].Year == nil || *publications[0].Year != 2024 ||
		publications[0].DOI == nil || *publications[0].DOI != "10.1000/bussola.1" {
		t.Errorf("publication completa = %+v", publications[0])
	}
	if publications[1].ID != publicationNoMetadata.String() ||
		publications[1].Year != nil ||
		publications[1].DOI != nil {
		t.Errorf("publication sem ano/DOI = %+v", publications[1])
	}

	var second map[string]json.RawMessage
	if err := json.Unmarshal(body.Data[1], &second); err != nil {
		t.Fatalf("item 1 inválido: %v", err)
	}
	if got := string(second["available"]); got != "null" {
		t.Errorf("data[1].available = %s, esperado null", got)
	}
	if got := string(second["availability"]); got != "null" {
		t.Errorf("data[1].availability = %s, esperado null", got)
	}
	if _, ok := second["lattes_url"]; ok {
		t.Errorf("data[1].lattes_url presente, esperado omitido")
	}
	if got := string(second["organizations"]); got != "[]" {
		t.Errorf("data[1].organizations = %s, esperado []", got)
	}
	if got := string(second["knowledge_areas"]); got != "[]" {
		t.Errorf("data[1].knowledge_areas = %s, esperado []", got)
	}
	if got := string(second["themes"]); got != "[]" {
		t.Errorf("data[1].themes = %s, esperado []", got)
	}
	if got := string(second["publications"]); got != "[]" {
		t.Errorf("data[1].publications = %s, esperado []", got)
	}
}

type failingService struct {
	err error
}

func (s failingService) Search(context.Context, app.SearchInput) (domain.Result, error) {
	return domain.Result{}, s.err
}

func (s failingService) SearchGraph(context.Context, app.SearchInput) (domain.Result, error) {
	return domain.Result{}, s.err
}

func TestSearchMapsErrors(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		status      int
		wantMessage string
		leak        string
	}{
		{
			name:        "entrada inválida expõe a mensagem",
			err:         fmt.Errorf("%w: name inválido", domain.ErrInvalidInput),
			status:      http.StatusBadRequest,
			wantMessage: "name inválido",
		},
		{
			name:   "grafo indisponível",
			err:    fmt.Errorf("%w: detalhe interno do fuseki", domain.ErrUnavailable),
			status: http.StatusServiceUnavailable,
			leak:   "detalhe interno",
		},
		{
			name:   "timeout",
			err:    fmt.Errorf("%w: context deadline exceeded", domain.ErrTimeout),
			status: http.StatusGatewayTimeout,
			leak:   "context deadline",
		},
		{
			name:   "erro inesperado",
			err:    errors.New("boom: detalhe interno"),
			status: http.StatusInternalServerError,
			leak:   "detalhe interno",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := transport.NewHandler(failingService{err: test.err}, 20)
			mux := chi.NewRouter()
			handler.Register(mux)

			recorder := doGet(t, mux, "/search/v1")
			if recorder.Code != test.status {
				t.Fatalf("status = %d, esperado %d", recorder.Code, test.status)
			}

			message := decodeErrorMessage(t, recorder)
			if message == "" {
				t.Fatal("corpo de erro sem campo error")
			}
			if test.wantMessage != "" && !strings.Contains(message, test.wantMessage) {
				t.Errorf("mensagem = %q, esperado conter %q", message, test.wantMessage)
			}
			if test.leak != "" && strings.Contains(message, test.leak) {
				t.Errorf("mensagem = %q vazou detalhe interno %q", message, test.leak)
			}
		})
	}
}

func TestSearchRejectsNonGetMethod(t *testing.T) {
	handler := transport.NewHandler(failingService{}, 20)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/search/v1", nil)
	handler.Search(recorder, request)

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, esperado 405", recorder.Code)
	}
	if got := recorder.Header().Get("Allow"); got != http.MethodGet {
		t.Errorf("Allow = %q, esperado GET", got)
	}
	if message := decodeErrorMessage(t, recorder); message == "" {
		t.Fatal("corpo de erro sem campo error")
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/search/v1/graph", nil)
	handler.SearchGraph(recorder, request)

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("graph status = %d, esperado 405", recorder.Code)
	}
	if message := decodeErrorMessage(t, recorder); message == "" {
		t.Fatal("corpo de erro do graph sem campo error")
	}
}

type graphBody struct {
	Metadata struct {
		Total    int `json:"total"`
		Page     int `json:"page"`
		PageSize int `json:"page_size"`
	} `json:"metadata"`
	Data struct {
		Nodes []map[string]json.RawMessage `json:"nodes"`
		Edges []map[string]json.RawMessage `json:"edges"`
	} `json:"data"`
}

func decodeGraphBody(t *testing.T, recorder *httptest.ResponseRecorder) graphBody {
	t.Helper()
	var body graphBody
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("JSON de grafo inválido (%q): %v", recorder.Body.String(), err)
	}
	return body
}

func rawString(t *testing.T, item map[string]json.RawMessage, key string) string {
	t.Helper()
	raw, ok := item[key]
	if !ok {
		t.Fatalf("chave %q ausente em %v", key, item)
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("chave %q não é string (%s): %v", key, string(raw), err)
	}
	return value
}

func TestListRouteMatchesRoot(t *testing.T) {
	graph := &fakeGraph{result: domain.Result{Total: 0}}
	mux := newMux(graph, defaultAppConfig(), 20)

	for _, target := range []string{"/search/v1", "/search/v1/", "/search/v1/list"} {
		recorder := doGet(t, mux, target)
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s status = %d, esperado 200 (corpo: %s)", target, recorder.Code, recorder.Body.String())
		}
		body := decodeSearchBody(t, recorder)
		if body.Data == nil {
			t.Fatalf("%s data = null, esperado []", target)
		}
	}
}

func TestGraphReturnsNodesAndEdges(t *testing.T) {
	available := true
	availabilityID := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-555555555555")
	availabilityTerm := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-333333333333")
	testPublication := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-a00000000001")
	testPublication2 := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-a00000000002")
	graph := &fakeGraph{result: domain.Result{
		Total: 2,
		Items: []domain.Professor{
			{
				ID:   testProfessor,
				Name: "Maria Silva",
				Organizations: []domain.Organization{
					{
						ID:              testOrganizationalUnit,
						Name:            "Departamento de Informática",
						Abbreviation:    "DAINF",
						InstitutionID:   testOrganization,
						InstitutionName: "UTFPR",
					},
					{
						ID:              testOrganizationalUnitB,
						Name:            "Campus Curitiba",
						InstitutionID:   testOrganization,
						InstitutionName: "UTFPR",
					},
				},
				KnowledgeAreas: []domain.KnowledgeArea{{
					ID:   testAreaA,
					Name: "Engenharia de Software",
					Path: "exatas/comp/eng",
				}},
				Themes: []domain.Theme{{
					ID:    testTheme,
					Title: "Busca semântica",
				}},
				Publications: []domain.Publication{{
					ID:    testPublication,
					Title: "Dados abertos no setor público",
				}},
				Available: &available,
				Availability: &domain.Availability{
					ID:             availabilityID,
					AcademicTermID: availabilityTerm,
					Status:         domain.AvailabilityStatusAvailable,
					Available:      true,
					ThemeIDs:       []uuid.UUID{testTheme},
				},
				LattesURL: "http://lattes.cnpq.br/1234567890123456",
			},
			{
				ID:   testProfessor2,
				Name: "João Souza",
				Organizations: []domain.Organization{{
					ID:              testOrganizationalUnit,
					Name:            "Departamento de Informática",
					Abbreviation:    "DAINF",
					InstitutionID:   testOrganization,
					InstitutionName: "UTFPR",
				}},
				KnowledgeAreas: []domain.KnowledgeArea{{
					ID:   testAreaA,
					Name: "Engenharia de Software",
					Path: "exatas/comp/eng",
				}},
				Publications: []domain.Publication{{
					ID:    testPublication2,
					Title: "Aprendizagem de máquina",
				}},
			},
		},
	}}
	mux := newMux(graph, defaultAppConfig(), 20)

	recorder := doGet(t, mux, "/search/v1/graph")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200 (corpo: %s)", recorder.Code, recorder.Body.String())
	}

	body := decodeGraphBody(t, recorder)
	if body.Metadata.Total != 2 {
		t.Fatalf("metadata.total = %d, esperado 2", body.Metadata.Total)
	}
	if body.Data.Nodes == nil || body.Data.Edges == nil {
		t.Fatal("nodes ou edges nulos, esperado []")
	}

	nodesByID := make(map[string]map[string]json.RawMessage, len(body.Data.Nodes))
	for _, node := range body.Data.Nodes {
		nodesByID[rawString(t, node, "id")] = node
	}
	if len(nodesByID) != len(body.Data.Nodes) {
		t.Fatal("ids de nós duplicados")
	}
	// Esperado: 2 professores + 2 unidades + 1 organização + 1 área + 1 tema
	// + 1 disponibilidade + 2 publicações = 10.
	if len(body.Data.Nodes) != 10 {
		t.Fatalf("len(nodes) = %d, esperado 10 (%s)", len(body.Data.Nodes), recorder.Body.String())
	}

	professor := nodesByID[testProfessor.String()]
	if got := rawString(t, professor, "type"); got != "professor" {
		t.Errorf("nó professor type = %q", got)
	}
	if got := rawString(t, professor, "label"); got != "Maria Silva" {
		t.Errorf("nó professor label = %q, esperado nome completo", got)
	}
	for _, forbidden := range []string{"organizations", "knowledge_areas", "institution_id", "organization_id", "area_id", "name", "lattes_url", "available"} {
		if _, ok := professor[forbidden]; ok {
			t.Errorf("nó professor contém %q, esperado ausente", forbidden)
		}
	}

	unit := nodesByID[testOrganizationalUnit.String()]
	if got := rawString(t, unit, "type"); got != "organizational_unit" {
		t.Errorf("nó unidade type = %q", got)
	}
	if got := rawString(t, unit, "label"); got != "DAINF" {
		t.Errorf("nó unidade label = %q, esperado acrônimo", got)
	}
	for _, forbidden := range []string{"institution_id", "organization_id", "name"} {
		if _, ok := unit[forbidden]; ok {
			t.Errorf("nó unidade contém %q, esperado ausente", forbidden)
		}
	}

	institution := nodesByID[testOrganization.String()]
	if got := rawString(t, institution, "type"); got != "organization" {
		t.Errorf("nó organização type = %q", got)
	}
	if got := rawString(t, institution, "label"); got != "UTFPR" {
		t.Errorf("nó organização label = %q", got)
	}
	for _, forbidden := range []string{"name"} {
		if _, ok := institution[forbidden]; ok {
			t.Errorf("nó organização contém %q, esperado ausente", forbidden)
		}
	}

	area := nodesByID[testAreaA.String()]
	if got := rawString(t, area, "type"); got != "knowledge_area" {
		t.Errorf("nó área type = %q", got)
	}
	if got := rawString(t, area, "label"); got != "Engenharia de Software" {
		t.Errorf("nó área label = %q", got)
	}
	for _, forbidden := range []string{"name", "path"} {
		if _, ok := area[forbidden]; ok {
			t.Errorf("nó área contém %q, esperado ausente", forbidden)
		}
	}

	theme := nodesByID[testTheme.String()]
	if got := rawString(t, theme, "type"); got != "tcc_theme" {
		t.Errorf("nó tema type = %q", got)
	}
	if got := rawString(t, theme, "label"); got != "Busca semântica" {
		t.Errorf("nó tema label = %q", got)
	}

	availability := nodesByID[availabilityID.String()]
	if got := rawString(t, availability, "type"); got != "availability" {
		t.Errorf("nó availability type = %q", got)
	}
	if got := rawString(t, availability, "label"); got != "available" {
		t.Errorf("nó availability label = %q, esperado status", got)
	}

	publication := nodesByID[testPublication.String()]
	if got := rawString(t, publication, "type"); got != "publication" {
		t.Errorf("nó publicação type = %q", got)
	}
	if got := rawString(t, publication, "label"); got != "Dados abertos no setor público" {
		t.Errorf("nó publicação label = %q, esperado título", got)
	}

	wantEdges := map[string]string{
		testProfessor.String() + "-" + testOrganizationalUnit.String():     "facultyMemberIn",
		testProfessor.String() + "-" + testOrganizationalUnitB.String():    "facultyMemberIn",
		testProfessor.String() + "-" + availabilityID.String():             "hasAvailability",
		testOrganizationalUnit.String() + "-" + testOrganization.String():  "organizationalUnitOf",
		testOrganizationalUnitB.String() + "-" + testOrganization.String(): "organizationalUnitOf",
		testProfessor.String() + "-" + testAreaA.String():                  "hasKnowledgeArea",
		testProfessor.String() + "-" + testTheme.String():                  "hasTccTheme",
		testProfessor.String() + "-" + testPublication.String():            "hasPublication",
		testProfessor2.String() + "-" + testOrganizationalUnit.String():    "facultyMemberIn",
		testProfessor2.String() + "-" + testAreaA.String():                 "hasKnowledgeArea",
		testProfessor2.String() + "-" + testPublication2.String():          "hasPublication",
	}

	if len(body.Data.Edges) != len(wantEdges) {
		t.Fatalf("len(edges) = %d, esperado %d (%s)", len(body.Data.Edges), len(wantEdges), recorder.Body.String())
	}
	for _, edge := range body.Data.Edges {
		id := rawString(t, edge, "id")
		source := rawString(t, edge, "source")
		target := rawString(t, edge, "target")
		label := rawString(t, edge, "label")
		if want, ok := wantEdges[id]; !ok {
			t.Errorf("aresta inesperada %q (%s->%s %s)", id, source, target, label)
			continue
		} else if label != want {
			t.Errorf("aresta %q label = %q, esperado %q", id, label, want)
		}
		if id != source+"-"+target {
			t.Errorf("aresta id = %q, esperado %q", id, source+"-"+target)
		}
	}
}

func TestGraphReturnsEmptyArrays(t *testing.T) {
	graph := &fakeGraph{result: domain.Result{Total: 0}}
	mux := newMux(graph, defaultAppConfig(), 20)

	recorder := doGet(t, mux, "/search/v1/graph")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"nodes":[]`) || !strings.Contains(recorder.Body.String(), `"edges":[]`) {
		t.Errorf("corpo = %s, esperado nodes:[] e edges:[]", recorder.Body.String())
	}
}

func TestGraphSharesFiltersAndErrorsWithList(t *testing.T) {
	graph := &fakeGraph{result: domain.Result{Total: 0}}
	mux := newMux(graph, defaultAppConfig(), 20)

	recorder := doGet(t, mux, "/search/v1/graph?organization=nao-uuid")
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, esperado 400 (corpo: %s)", recorder.Code, recorder.Body.String())
	}
	if message := decodeErrorMessage(t, recorder); !strings.Contains(message, "organization") {
		t.Errorf("mensagem = %q, esperado mencionar organization", message)
	}
	if graph.calls != 0 {
		t.Fatalf("Graph chamado %d vez(es), esperado 0", graph.calls)
	}
}

func TestGraphIncludesFilterNodesAndLinks(t *testing.T) {
	unknownUnit := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-ffffffffffff")
	graph := &fakeGraph{
		result: domain.Result{
			Total: 1,
			Items: []domain.Professor{{
				ID:   testProfessor,
				Name: "Maria Silva",
				Organizations: []domain.Organization{{
					ID:              testOrganizationalUnit,
					Name:            "Departamento de Informática",
					InstitutionID:   testOrganization,
					InstitutionName: "UTFPR",
				}},
				KnowledgeAreas: []domain.KnowledgeArea{{
					ID:   testAreaA,
					Name: "Engenharia de Software",
					Path: "exatas/comp/eng",
				}},
			}},
		},
		filterResult: domain.FilterGraph{
			Nodes: []domain.FilterNode{
				{ID: testAreaA, Kind: domain.FilterNodeKnowledgeArea, Name: "Engenharia de Software", Path: "exatas/comp/eng"},
				{ID: testAreaB, Kind: domain.FilterNodeKnowledgeArea, Name: "Ciência da Computação", Path: "exatas/comp"},
				{ID: testOrganization, Kind: domain.FilterNodeOrganization, Name: "UTFPR"},
				{ID: testOrganizationalUnitB, Kind: domain.FilterNodeOrganizationalUnit, Name: "Campus Curitiba", Abbreviation: "CC"},
				{ID: unknownUnit, Kind: domain.FilterNodeOrganizationalUnit},
			},
			Links: []domain.FilterLink{
				{From: testAreaA, To: testAreaB, Label: "broader"},
				{From: testOrganizationalUnit, To: testOrganization, Label: "organizationalUnitOf"},
			},
		},
	}
	mux := newMux(graph, defaultAppConfig(), 20)

	query := url.Values{}
	query.Add("knowledge_area", testAreaB.String())
	query.Add("organization", testOrganization.String())
	query.Add("organizational_unit", unknownUnit.String())
	recorder := doGet(t, mux, "/search/v1/graph?"+query.Encode())
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200 (corpo: %s)", recorder.Code, recorder.Body.String())
	}

	body := decodeGraphBody(t, recorder)
	nodesByID := make(map[string]map[string]json.RawMessage, len(body.Data.Nodes))
	for _, node := range body.Data.Nodes {
		nodesByID[rawString(t, node, "id")] = node
	}
	if len(nodesByID) != len(body.Data.Nodes) {
		t.Fatal("ids de nós duplicados")
	}
	// professor + unidade + organização + 2 áreas + unidade do filtro + unidade desconhecida = 7
	// (área do filtro com mesmo ID da área da página não duplica).
	if len(body.Data.Nodes) != 7 {
		t.Fatalf("len(nodes) = %d, esperado 7", len(body.Data.Nodes))
	}

	area := nodesByID[testAreaB.String()]
	if got := rawString(t, area, "type"); got != "knowledge_area" {
		t.Errorf("nó área do filtro type = %q", got)
	}
	if got := rawString(t, area, "label"); got != "Ciência da Computação" {
		t.Errorf("nó área do filtro label = %q", got)
	}
	for _, forbidden := range []string{"name", "path"} {
		if _, ok := area[forbidden]; ok {
			t.Errorf("nó área do filtro contém %q, esperado ausente", forbidden)
		}
	}

	unknown := nodesByID[unknownUnit.String()]
	if got := rawString(t, unknown, "type"); got != "organizational_unit" {
		t.Errorf("nó desconhecido type = %q", got)
	}
	if got := rawString(t, unknown, "label"); got != unknownUnit.String() {
		t.Errorf("nó desconhecido label = %q, esperado fallback para o ID", got)
	}

	unitB := nodesByID[testOrganizationalUnitB.String()]
	if got := rawString(t, unitB, "type"); got != "organizational_unit" {
		t.Errorf("nó unidade do filtro type = %q", got)
	}
	if got := rawString(t, unitB, "label"); got != "CC" {
		t.Errorf("nó unidade do filtro label = %q, esperado acrônimo", got)
	}
	if _, ok := unitB["name"]; ok {
		t.Errorf("nó unidade do filtro contém name, esperado ausente")
	}

	edgesByID := make(map[string]map[string]json.RawMessage, len(body.Data.Edges))
	for _, edge := range body.Data.Edges {
		edgesByID[rawString(t, edge, "id")] = edge
	}
	for id, wantLabel := range map[string]string{
		testAreaA.String() + "-" + testAreaB.String():                     "broader",
		testOrganizationalUnit.String() + "-" + testOrganization.String(): "organizationalUnitOf",
	} {
		edge, ok := edgesByID[id]
		if !ok {
			t.Errorf("aresta do filtro %q ausente", id)
			continue
		}
		if got := rawString(t, edge, "label"); got != wantLabel {
			t.Errorf("aresta %q label = %q, esperado %q", id, got, wantLabel)
		}
		if got := rawString(t, edge, "source") + "-" + rawString(t, edge, "target"); got != id {
			t.Errorf("aresta id = %q inconsistente com source-target", id)
		}
	}
}

func TestSearchFiltersByProfessorID(t *testing.T) {
	graph := &fakeGraph{result: domain.Result{Items: []domain.Professor{}, Total: 0}}
	mux := newMux(graph, defaultAppConfig(), 20)

	rec := doGet(t, mux, "/search/v1/list?professor.id="+testProfessor.String())
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200 (corpo: %s)", rec.Code, rec.Body.String())
	}
	if graph.filters.ProfessorID == nil || *graph.filters.ProfessorID != testProfessor {
		t.Fatalf("filters.ProfessorID = %v, esperado %s", graph.filters.ProfessorID, testProfessor)
	}

	rec = doGet(t, mux, "/search/v1/list?professor.id=nao-e-uuid")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("professor.id inválido status = %d, esperado 400", rec.Code)
	}
	rec = doGet(t, mux, "/search/v1/list?professor.id="+testProfessor.String()+"&professor.id="+testProfessor2.String())
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("professor.id repetido status = %d, esperado 400", rec.Code)
	}
}
