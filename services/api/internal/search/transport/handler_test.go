package transport_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/search/app"
	"br.edu.utfpr.bussola/api/internal/search/domain"
	"br.edu.utfpr.bussola/api/internal/search/transport"
)

var (
	testAreaA        = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-111111111111")
	testAreaB        = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-222222222222")
	testInstitution  = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000001")
	testOrganization = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb")
	testProfessor    = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60")
	testProfessor2   = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-0a1b2c3d4e5f")
)

// fakeGraph captura os filtros repassados pelo caso de uso.
type fakeGraph struct {
	calls   int
	filters domain.Filters
	page    domain.Page
	result  domain.Result
	err     error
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

func defaultAppConfig() app.Config {
	return app.Config{PageSizeDefault: 20, PageSizeMax: 100}
}

func newMux(graph *fakeGraph, cfg app.Config, handlerDefaultPageSize int) *http.ServeMux {
	service := app.NewService(graph, cfg)
	handler := transport.NewHandler(service, handlerDefaultPageSize)
	mux := http.NewServeMux()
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
	query.Set("name", "  JOÃO   da Silva ")
	query.Add("knowledge_area", testAreaA.String())
	query.Add("knowledge_area", testAreaB.String())
	query.Set("available", "true")
	query.Set("institution", testInstitution.String())
	query.Set("organization", testOrganization.String())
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
	if graph.filters.Name != "joao da silva" {
		t.Errorf("filters.Name = %q, esperado %q", graph.filters.Name, "joao da silva")
	}
	if len(graph.filters.KnowledgeAreas) != 2 ||
		graph.filters.KnowledgeAreas[0] != testAreaA ||
		graph.filters.KnowledgeAreas[1] != testAreaB {
		t.Errorf("filters.KnowledgeAreas = %v, esperado [%s %s]", graph.filters.KnowledgeAreas, testAreaA, testAreaB)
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

	body := decodeSearchBody(t, recorder)
	if body.Metadata.Total != 0 || body.Metadata.Page != 2 || body.Metadata.PageSize != 50 {
		t.Errorf("metadata = %+v, esperado {0 2 50}", body.Metadata)
	}
	if body.Data == nil || len(body.Data) != 0 {
		t.Errorf("data = %v, esperado []", body.Data)
	}
}

func TestSearchRejectsRepeatedNonRepeatableParams(t *testing.T) {
	tests := []struct {
		name  string
		query url.Values
		field string
	}{
		{
			name:  "name",
			query: url.Values{"name": {"maria", "joao"}},
			field: "name",
		},
		{
			name:  "available",
			query: url.Values{"available": {"true", "false"}},
			field: "available",
		},
		{
			name:  "institution",
			query: url.Values{"institution": {testInstitution.String(), testOrganization.String()}},
			field: "institution",
		},
		{
			name:  "organization",
			query: url.Values{"organization": {testOrganization.String(), testInstitution.String()}},
			field: "organization",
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
			name:  "institution inválida",
			query: url.Values{"institution": {"utfpr"}},
			field: "institution",
		},
		{
			name:  "organization inválida",
			query: url.Values{"organization": {"urn:bussola:organizational-unit:" + testOrganization.String()}},
			field: "organization",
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
	maxStudents := 3

	graph := &fakeGraph{result: domain.Result{
		Total: 2,
		Items: []domain.Professor{
			{
				ID:   testProfessor,
				Name: "Maria Silva",
				Organizations: []domain.Organization{{
					ID:              testOrganization,
					Name:            "Departamento de Informática",
					InstitutionID:   testInstitution,
					InstitutionName: "Universidade Tecnológica Federal do Paraná",
				}},
				KnowledgeAreas: []domain.KnowledgeArea{{
					ID:   testAreaA,
					Name: "Engenharia de Software",
					Path: "ciencias-exatas-e-da-terra/ciencia-da-computacao/engenharia-de-software",
				}},
				Available:   &available,
				MaxStudents: &maxStudents,
				LattesURL:   "http://lattes.cnpq.br/1234567890123456",
			},
			{
				ID:             testProfessor2,
				Name:           "João Souza",
				Organizations:  []domain.Organization{},
				KnowledgeAreas: []domain.KnowledgeArea{},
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
	if got := string(first["max_students"]); got != "3" {
		t.Errorf("data[0].max_students = %s, esperado 3", got)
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
	if organizations[0].ID != testOrganization.String() ||
		organizations[0].Name != "Departamento de Informática" ||
		organizations[0].InstitutionID != testInstitution.String() ||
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

	var second map[string]json.RawMessage
	if err := json.Unmarshal(body.Data[1], &second); err != nil {
		t.Fatalf("item 1 inválido: %v", err)
	}
	if got := string(second["available"]); got != "null" {
		t.Errorf("data[1].available = %s, esperado null", got)
	}
	if got := string(second["max_students"]); got != "null" {
		t.Errorf("data[1].max_students = %s, esperado null", got)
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
}

func TestSearchTruncatesNameTo200Runes(t *testing.T) {
	graph := &fakeGraph{result: domain.Result{Total: 0}}
	mux := newMux(graph, defaultAppConfig(), 20)

	query := url.Values{"name": {strings.Repeat("á", 250)}}
	recorder := doGet(t, mux, "/search/v1?"+query.Encode())
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200", recorder.Code)
	}
	if got := utf8.RuneCountInString(graph.filters.Name); got != 200 {
		t.Fatalf("len(filters.Name) = %d runas, esperado 200", got)
	}
}

// failingService permite exercitar o mapeamento de erros independentemente da
// validação de entrada.
type failingService struct {
	err error
}

func (s failingService) Search(context.Context, app.SearchInput) (domain.Result, error) {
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
			mux := http.NewServeMux()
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
}
