package graph

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

func TestFusekiSearchProfessorsWithAcademicTerm(t *testing.T) {
	availabilityID := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-555555555555")
	mariaTheme := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-777777777777")

	fake := &fakeFuseki{
		t:           t,
		requireAuth: true,
		username:    "service",
		password:    "secret",
		total: []sparqlRow{
			{"total": typedBinding("2", xsdInteger)},
		},
		page: []sparqlRow{
			{
				"professor": uriBinding(entityIRI(entityProfessor, professorB)),
				"name":      literalBinding("João da Silva"),
				"sortName":  literalBinding("joao da silva"),
			},
			{
				"professor": uriBinding(entityIRI(entityProfessor, professorA)),
				"name":      literalBinding("Maria Silva"),
				"sortName":  literalBinding("maria silva"),
			},
		},
	}
	maria1 := detailsRow(professorA, "Maria Silva", unit, "Departamento de Informática", organization, "UTFPR", areaA, "Engenharia de Software", "exatas/comp/eng")
	maria1["available"] = typedBinding("true", xsdBoolean)
	maria1["lattesURL"] = literalBinding("http://lattes.cnpq.br/1234567890123456")
	maria1["organizationAbbreviation"] = literalBinding("DAINF")
	maria1["availability"] = uriBinding(entityIRI(entityAvailability, availabilityID))
	maria1["term"] = uriBinding(entityIRI(entityAcademicTerm, term))
	maria1["availabilityTheme"] = uriBinding(entityIRI(entityTccTheme, mariaTheme))
	maria2 := detailsRow(professorA, "Maria Silva", unit, "Departamento de Informática", organization, "UTFPR", areaB, "Ciência da Computação", "exatas/comp")
	maria2["available"] = typedBinding("true", xsdBoolean)
	maria2["availability"] = uriBinding(entityIRI(entityAvailability, availabilityID))
	maria2["term"] = uriBinding(entityIRI(entityAcademicTerm, term))
	joaoRow := detailsRow(professorB, "João da Silva", uuid.Nil, "", uuid.Nil, "", uuid.Nil, "", "")
	fake.details = []sparqlRow{maria1, maria2, joaoRow}

	server := httptest.NewServer(fake)
	defer server.Close()

	override := term
	fuseki, err := NewFuseki(Config{
		QueryURL:     server.URL,
		Username:     "service",
		Password:     "secret",
		Graph:        "urn:bussola:search",
		Timeout:      time.Second,
		AcademicTerm: &override,
	})
	if err != nil {
		t.Fatalf("NewFuseki erro = %v", err)
	}

	result, err := fuseki.SearchProfessors(context.Background(), domain.Filters{Available: boolPtr(true)}, domain.Page{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("SearchProfessors erro = %v", err)
	}

	if result.Total != 2 {
		t.Fatalf("total = %d, esperado 2", result.Total)
	}
	if len(result.Items) != 2 {
		t.Fatalf("len(items) = %d, esperado 2", len(result.Items))
	}
	if result.Items[0].ID != professorB || result.Items[1].ID != professorA {
		t.Fatalf("ordem da página não preservada: %+v", result.Items)
	}

	maria := result.Items[1]
	if maria.Name != "Maria Silva" || len(maria.Organizations) != 1 || len(maria.KnowledgeAreas) != 1 {
		t.Fatalf("detalhes de Maria inesperados (só folha): %+v", maria)
	}
	if maria.KnowledgeAreas[0].ID != areaA {
		t.Fatalf("área folha de Maria = %+v, esperado areaA", maria.KnowledgeAreas)
	}
	if maria.Organizations[0].Abbreviation != "DAINF" {
		t.Fatalf("abreviação da unidade de Maria = %q, esperado DAINF", maria.Organizations[0].Abbreviation)
	}
	if maria.Available == nil || !*maria.Available {
		t.Fatalf("disponibilidade de Maria inesperada: %+v", maria)
	}
	if maria.Availability == nil {
		t.Fatalf("availability de Maria nula: %+v", maria)
	}
	if maria.Availability.ID != availabilityID || maria.Availability.AcademicTermID != term {
		t.Fatalf("availability de Maria inesperada: %+v", maria.Availability)
	}
	if maria.Availability.Status != domain.AvailabilityStatusAvailable || !maria.Availability.Available {
		t.Fatalf("status de Maria inesperado: %+v", maria.Availability)
	}
	if len(maria.Availability.ThemeIDs) != 1 || maria.Availability.ThemeIDs[0] != mariaTheme {
		t.Fatalf("theme_ids de Maria inesperados: %+v", maria.Availability)
	}
	if maria.LattesURL != "http://lattes.cnpq.br/1234567890123456" {
		t.Fatalf("lattesURL = %q", maria.LattesURL)
	}

	joao := result.Items[0]
	if joao.Available != nil || len(joao.Organizations) != 0 || len(joao.KnowledgeAreas) != 0 {
		t.Fatalf("detalhes de João inesperados: %+v", joao)
	}

	queries := fake.recordedQueries()
	if len(queries) != 7 {
		t.Fatalf("quantidade de consultas = %d, esperado 7 (total + página + 5 detalhes divididos): %v", len(queries), queries)
	}
	for _, query := range queries[:2] {
		if strings.Contains(query, "?start <=") || strings.Contains(query, "ORDER BY DESC(?end)") {
			t.Fatalf("override deveria evitar consultas de período:\n%s", query)
		}
		if !strings.Contains(query, entityIRI(entityAcademicTerm, term)) {
			t.Fatalf("total/página sem o período configurado:\n%s", query)
		}
	}
	for _, query := range queries[2:] {
		if !strings.Contains(query, "VALUES ?professor") {
			t.Fatalf("consulta de detalhes sem VALUES ?professor:\n%s", query)
		}
	}
	hasAvailability := false
	for _, query := range queries[2:] {
		if strings.Contains(query, "?availability") {
			hasAvailability = true
			if !strings.Contains(query, entityIRI(entityAcademicTerm, term)) {
				t.Fatalf("detalhes de disponibilidade sem o período configurado:\n%s", query)
			}
		}
	}
	if !hasAvailability {
		t.Fatalf("consulta de disponibilidade ausente: %v", queries)
	}
}

func TestFusekiResolvesCurrentTermsWithInjectedClock(t *testing.T) {
	displayTerm := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-333333333334")
	otherTerm := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-333333333335")

	fake := &fakeFuseki{
		t: t,
		current: []sparqlRow{
			{
				"term":  uriBinding(entityIRI(entityAcademicTerm, displayTerm)),
				"start": typedBinding("2026-08-03T00:00:00Z", xsdDate),
				"end":   typedBinding("2026-12-12T00:00:00Z", xsdDate),
			},
			{
				"term":  uriBinding(entityIRI(entityAcademicTerm, otherTerm)),
				"start": typedBinding("2026-03-02T00:00:00Z", xsdDate),
				"end":   typedBinding("2026-07-10T00:00:00Z", xsdDate),
			},
		},
		total: []sparqlRow{{"total": typedBinding("1", xsdInteger)}},
		page: []sparqlRow{{
			"professor": uriBinding(entityIRI(entityProfessor, professorA)),
			"name":      literalBinding("Maria Silva"),
		}},
		details: []sparqlRow{detailsRow(professorA, "Maria Silva", unit, "Dept", organization, "UTFPR", areaA, "Eng", "a/b")},
	}
	server := httptest.NewServer(fake)
	defer server.Close()

	fuseki, err := NewFuseki(Config{
		QueryURL: server.URL,
		Graph:    "urn:bussola:search",
		Timeout:  time.Second,
	})
	if err != nil {
		t.Fatalf("NewFuseki erro = %v", err)
	}
	fixed := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	fuseki.now = func() time.Time { return fixed }

	result, err := fuseki.SearchProfessors(context.Background(), domain.Filters{Available: boolPtr(true)}, domain.Page{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("SearchProfessors erro = %v", err)
	}
	if result.Total != 1 || len(result.Items) != 1 {
		t.Fatalf("resultado inesperado: %+v", result)
	}

	queries := fake.recordedQueries()
	if len(queries) != 8 {
		t.Fatalf("quantidade de consultas = %d, esperado 8 (período + total + página + 5 detalhes): %v", len(queries), queries)
	}
	if !strings.Contains(queries[0], `"2026-11-08T12:00:00Z"^^xsd:dateTime`) {
		t.Fatalf("consulta de período não usou o relógio injetado:\n%s", queries[0])
	}
	if strings.Contains(strings.Join(queries, "\n"), "ORDER BY DESC(?end)") {
		t.Fatalf("fallback para o período mais recente não deveria ser consultado")
	}
	// Total e página usam todos os períodos vigentes; detalhes divididos usam
	// só o período de exibição (o mais recente) na consulta de disponibilidade.
	for _, query := range queries[1:3] {
		for _, expected := range []uuid.UUID{displayTerm, otherTerm} {
			if !strings.Contains(query, entityIRI(entityAcademicTerm, expected)) {
				t.Fatalf("consulta sem período vigente %s:\n%s", expected, query)
			}
		}
	}
	for _, query := range queries[3:] {
		if !strings.Contains(query, "VALUES ?professor") {
			t.Fatalf("detalhes sem VALUES ?professor:\n%s", query)
		}
	}
	var availabilityQuery string
	for _, query := range queries[3:] {
		if strings.Contains(query, "?availability") {
			availabilityQuery = query
		}
	}
	if availabilityQuery == "" {
		t.Fatalf("consulta de disponibilidade ausente: %v", queries)
	}
	if !strings.Contains(availabilityQuery, entityIRI(entityAcademicTerm, displayTerm)) {
		t.Fatalf("detalhes deveriam usar o período de exibição mais recente:\n%s", availabilityQuery)
	}
	if strings.Contains(availabilityQuery, entityIRI(entityAcademicTerm, otherTerm)) {
		t.Fatalf("detalhes não deveriam usar o período de exibição antigo:\n%s", availabilityQuery)
	}
}

func TestFusekiFallsBackToLatestTerm(t *testing.T) {
	fake := &fakeFuseki{
		t: t,
		latest: []sparqlRow{{
			"term":  uriBinding(entityIRI(entityAcademicTerm, term)),
			"start": typedBinding("2026-08-03T00:00:00Z", xsdDate),
			"end":   typedBinding("2026-12-12T00:00:00Z", xsdDate),
		}},
		total: []sparqlRow{{"total": typedBinding("0", xsdInteger)}},
	}
	server := httptest.NewServer(fake)
	defer server.Close()

	fuseki, err := NewFuseki(Config{QueryURL: server.URL, Graph: "urn:bussola:search", Timeout: time.Second})
	if err != nil {
		t.Fatalf("NewFuseki erro = %v", err)
	}

	result, err := fuseki.SearchProfessors(context.Background(), domain.Filters{Available: boolPtr(true)}, domain.Page{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("SearchProfessors erro = %v", err)
	}
	if result.Total != 0 || len(result.Items) != 0 {
		t.Fatalf("resultado inesperado: %+v", result)
	}

	queries := fake.recordedQueries()
	if len(queries) != 3 {
		t.Fatalf("quantidade de consultas = %d, esperado 3: %v", len(queries), queries)
	}
	if !strings.Contains(queries[1], "ORDER BY DESC(?end)") {
		t.Fatalf("consulta de fallback não executada:\n%s", queries[1])
	}
	if !strings.Contains(queries[2], entityIRI(entityAcademicTerm, term)) {
		t.Fatalf("total deveria usar o período mais recente:\n%s", queries[2])
	}
}

func TestFusekiWithoutTermsInGraph(t *testing.T) {
	details := detailsRow(professorA, "Maria Silva", uuid.Nil, "", uuid.Nil, "", uuid.Nil, "", "")

	t.Run("available true devolve vazio", func(t *testing.T) {
		fake := &fakeFuseki{t: t, total: []sparqlRow{{"total": typedBinding("1", xsdInteger)}}}
		server := httptest.NewServer(fake)
		defer server.Close()

		fuseki := newTestFuseki(t, server.URL)
		result, err := fuseki.SearchProfessors(context.Background(), domain.Filters{Available: boolPtr(true)}, domain.Page{Page: 1, PageSize: 20})
		if err != nil {
			t.Fatalf("SearchProfessors erro = %v", err)
		}
		if result.Total != 0 || len(result.Items) != 0 {
			t.Fatalf("esperava resultado vazio: %+v", result)
		}
		if got := len(fake.recordedQueries()); got != 2 {
			t.Fatalf("quantidade de consultas = %d, esperado 2", got)
		}
	})

	for _, available := range []*bool{boolPtr(false), nil} {
		name := "available ausente"
		if available != nil {
			name = "available false"
		}
		t.Run(name, func(t *testing.T) {
			fake := &fakeFuseki{
				t:       t,
				total:   []sparqlRow{{"total": typedBinding("1", xsdInteger)}},
				page:    []sparqlRow{{"professor": uriBinding(entityIRI(entityProfessor, professorA)), "name": literalBinding("Maria Silva")}},
				details: []sparqlRow{details},
			}
			server := httptest.NewServer(fake)
			defer server.Close()

			fuseki := newTestFuseki(t, server.URL)
			result, err := fuseki.SearchProfessors(context.Background(), domain.Filters{Available: available}, domain.Page{Page: 1, PageSize: 20})
			if err != nil {
				t.Fatalf("SearchProfessors erro = %v", err)
			}
			if result.Total != 1 || len(result.Items) != 1 {
				t.Fatalf("resultado inesperado: %+v", result)
			}
			if result.Items[0].Available != nil || result.Items[0].Availability != nil {
				t.Fatalf("sem período, available/availability deveriam ser nulos: %+v", result.Items[0])
			}

			queries := fake.recordedQueries()
			// Sem período: atual + fallback + total + página + 4 detalhes
			// (core, áreas, temas, publicações; disponibilidade pulada).
			if len(queries) != 8 {
				t.Fatalf("quantidade de consultas = %d, esperado 8: %v", len(queries), queries)
			}
			for _, query := range queries[2:] {
				if strings.Contains(query, "VALUES ?term") || strings.Contains(query, "bussola:AdvisingAvailability") {
					t.Fatalf("consulta sem período não deveria filtrar disponibilidade:\n%s", query)
				}
			}
		})
	}
}

func TestFusekiErrorMapping(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		body        string
		contentType string
		unavailable bool
	}{
		{name: "não autorizado", status: http.StatusUnauthorized, unavailable: true},
		{name: "proibido", status: http.StatusForbidden, unavailable: true},
		{name: "erro interno", status: http.StatusInternalServerError, unavailable: true},
		{name: "bad gateway", status: http.StatusBadGateway, unavailable: true},
		{name: "consulta rejeitada", status: http.StatusBadRequest, unavailable: false},
		{
			name:        "resposta malformada",
			status:      http.StatusOK,
			body:        `{"results":`,
			contentType: sparqlResultsJSON,
			unavailable: true,
		},
		{
			name:        "content type inesperado",
			status:      http.StatusOK,
			body:        string(resultsJSON(t, sparqlRow{"total": typedBinding("0", xsdInteger)})),
			contentType: "text/html",
			unavailable: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.contentType != "" {
					w.Header().Set("Content-Type", tc.contentType)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			fuseki := newTestFusekiWithTerm(t, server.URL)
			_, err := fuseki.SearchProfessors(context.Background(), domain.Filters{}, domain.Page{Page: 1, PageSize: 20})
			if err == nil {
				t.Fatal("esperava erro")
			}
			if tc.unavailable {
				if !errors.Is(err, domain.ErrUnavailable) {
					t.Fatalf("erro = %v, esperado ErrUnavailable", err)
				}
				return
			}
			if errors.Is(err, domain.ErrUnavailable) || errors.Is(err, domain.ErrTimeout) {
				t.Fatalf("erro de consulta rejeitada não deveria ser de domínio: %v", err)
			}
		})
	}
}

func TestFusekiTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.Header().Set("Content-Type", sparqlResultsJSON)
		_, _ = w.Write(resultsJSON(t, sparqlRow{"total": typedBinding("0", xsdInteger)}))
	}))
	defer server.Close()

	override := term
	fuseki, err := NewFuseki(Config{
		QueryURL:     server.URL,
		Graph:        "urn:bussola:search",
		Timeout:      20 * time.Millisecond,
		AcademicTerm: &override,
	})
	if err != nil {
		t.Fatalf("NewFuseki erro = %v", err)
	}

	_, err = fuseki.SearchProfessors(context.Background(), domain.Filters{}, domain.Page{Page: 1, PageSize: 20})
	if !errors.Is(err, domain.ErrTimeout) {
		t.Fatalf("erro = %v, esperado ErrTimeout", err)
	}
}

func TestFusekiContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write(resultsJSON(t, sparqlRow{"total": typedBinding("0", xsdInteger)}))
	}))
	defer server.Close()

	fuseki := newTestFusekiWithTerm(t, server.URL)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := fuseki.SearchProfessors(ctx, domain.Filters{}, domain.Page{Page: 1, PageSize: 20})
	if !errors.Is(err, domain.ErrTimeout) {
		t.Fatalf("erro = %v, esperado ErrTimeout", err)
	}
}

func TestFusekiLimitsResponseBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sparqlResultsJSON)
		_, _ = w.Write([]byte(strings.Repeat("x", maxResponseBytes+1)))
	}))
	defer server.Close()

	fuseki := newTestFusekiWithTerm(t, server.URL)
	_, err := fuseki.SearchProfessors(context.Background(), domain.Filters{}, domain.Page{Page: 1, PageSize: 20})
	if !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("erro = %v, esperado ErrUnavailable", err)
	}
}

func TestFusekiOmitsBasicAuthWithoutUsername(t *testing.T) {
	fake := &fakeFuseki{
		t:     t,
		total: []sparqlRow{{"total": typedBinding("0", xsdInteger)}},
	}
	server := httptest.NewServer(fake)
	defer server.Close()

	fuseki := newTestFusekiWithTerm(t, server.URL)
	if _, err := fuseki.SearchProfessors(context.Background(), domain.Filters{}, domain.Page{Page: 1, PageSize: 20}); err != nil {
		t.Fatalf("SearchProfessors erro = %v", err)
	}
}

func TestNewFusekiValidationAndDefaults(t *testing.T) {
	valid := Config{
		QueryURL: "http://localhost:3030/bussola/query",
		Graph:    "urn:bussola:search",
		Timeout:  time.Second,
	}
	fuseki, err := NewFuseki(valid)
	if err != nil {
		t.Fatalf("NewFuseki válido erro = %v", err)
	}
	if fuseki.pageSizeDefault != defaultFusekiPageSize || fuseki.pageSizeMax != defaultFusekiPageSizeM {
		t.Fatalf("defaults de paginação = (%d, %d)", fuseki.pageSizeDefault, fuseki.pageSizeMax)
	}
	if fuseki.now == nil {
		t.Fatal("relógio não inicializado")
	}
	if page := fuseki.normalizePage(domain.Page{}); page.Page != 1 || page.PageSize != defaultFusekiPageSize {
		t.Fatalf("normalizePage = %+v", page)
	}
	if page := fuseki.normalizePage(domain.Page{Page: 2, PageSize: 500}); page.Page != 2 || page.PageSize != defaultFusekiPageSizeM {
		t.Fatalf("normalizePage não limitou page_size: %+v", page)
	}

	nilTerm := uuid.Nil
	cases := []struct {
		name string
		cfg  Config
	}{
		{name: "URL vazia", cfg: Config{Graph: "urn:bussola:search"}},
		{name: "URL com esquema inválido", cfg: Config{QueryURL: "ftp://example.com/query", Graph: "urn:bussola:search"}},
		{name: "URL sem host", cfg: Config{QueryURL: "http://", Graph: "urn:bussola:search"}},
		{name: "grafo inválido", cfg: Config{QueryURL: "http://example.com/query", Graph: "http://example.com/graph"}},
		{name: "timeout negativo", cfg: Config{QueryURL: "http://example.com/query", Graph: "urn:bussola:search", Timeout: -time.Second}},
		{name: "usuário sem senha", cfg: Config{QueryURL: "http://example.com/query", Graph: "urn:bussola:search", Username: "service"}},
		{name: "período nulo", cfg: Config{QueryURL: "http://example.com/query", Graph: "urn:bussola:search", AcademicTerm: &nilTerm}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewFuseki(tc.cfg); err == nil {
				t.Fatal("esperava erro de validação")
			}
		})
	}
}

func newTestFuseki(t *testing.T, url string) *Fuseki {
	t.Helper()
	fuseki, err := NewFuseki(Config{QueryURL: url, Graph: "urn:bussola:search", Timeout: time.Second})
	if err != nil {
		t.Fatalf("NewFuseki erro = %v", err)
	}
	return fuseki
}

func newTestFusekiWithTerm(t *testing.T, url string) *Fuseki {
	t.Helper()
	override := term
	fuseki, err := NewFuseki(Config{
		QueryURL:     url,
		Graph:        "urn:bussola:search",
		Timeout:      time.Second,
		AcademicTerm: &override,
	})
	if err != nil {
		t.Fatalf("NewFuseki erro = %v", err)
	}
	return fuseki
}

type fakeFuseki struct {
	t *testing.T

	requireAuth bool
	username    string
	password    string

	current []sparqlRow
	latest  []sparqlRow
	total   []sparqlRow
	page    []sparqlRow
	details []sparqlRow

	describe  []sparqlRow
	areaLinks []sparqlRow
	unitLinks []sparqlRow

	mu      sync.Mutex
	queries []string
}

func (f *fakeFuseki) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		f.t.Errorf("método = %s, esperado POST", r.Method)
		http.Error(w, "método inválido", http.StatusMethodNotAllowed)
		return
	}
	if got := r.Header.Get("Content-Type"); got != "application/x-www-form-urlencoded" {
		f.t.Errorf("Content-Type = %q", got)
	}
	if got := r.Header.Get("Accept"); got != sparqlResultsJSON {
		f.t.Errorf("Accept = %q", got)
	}
	if f.requireAuth {
		user, password, ok := r.BasicAuth()
		if !ok || user != f.username || password != f.password {
			f.t.Errorf("Basic Auth = (%q, %q, %v), esperado (%q, %q)", user, password, ok, f.username, f.password)
			http.Error(w, "não autorizado", http.StatusUnauthorized)
			return
		}
	} else if got := r.Header.Get("Authorization"); got != "" {
		f.t.Errorf("Authorization inesperado: %q", got)
	}

	if err := r.ParseForm(); err != nil {
		f.t.Errorf("ParseForm: %v", err)
		http.Error(w, "form inválido", http.StatusBadRequest)
		return
	}
	query := r.Form.Get("query")
	if query == "" {
		f.t.Error("parâmetro query ausente")
		http.Error(w, "query ausente", http.StatusBadRequest)
		return
	}

	f.mu.Lock()
	f.queries = append(f.queries, query)
	f.mu.Unlock()

	var rows []sparqlRow
	switch {
	case strings.Contains(query, "?start <="):
		rows = f.current
	case strings.Contains(query, "ORDER BY DESC(?end)"):
		rows = f.latest
	case strings.Contains(query, "COUNT(DISTINCT ?professor)"):
		rows = f.total
	case strings.Contains(query, "ORDER BY ?sortName ?professor"):
		rows = f.page
	case strings.Contains(query, "?organizationName"):
		rows = f.details
	case strings.Contains(query, "VALUES ?professor"):
		// Consultas de detalhes divididas (áreas, temas, disponibilidade,
		// publicações): o fake devolve as mesmas linhas combinadas; cada
		// apply extrai apenas suas variáveis.
		rows = f.details
	case strings.Contains(query, "SELECT DISTINCT ?entity ?label"):
		rows = f.describe
	case strings.Contains(query, "SELECT DISTINCT ?area ?selectedArea"):
		rows = f.areaLinks
	case strings.Contains(query, "SELECT DISTINCT ?unit ?selected"):
		rows = f.unitLinks
	default:
		f.t.Errorf("consulta inesperada:\n%s", query)
		http.Error(w, "consulta inesperada", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", sparqlResultsJSON)
	if _, err := w.Write(resultsJSON(f.t, rows...)); err != nil {
		f.t.Errorf("escrever resposta: %v", err)
	}
}

func (f *fakeFuseki) recordedQueries() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.queries...)
}

func TestFusekiResolveFilterGraph(t *testing.T) {
	fake := &fakeFuseki{
		t: t,
		describe: []sparqlRow{
			{
				"entity":   uriBinding(entityIRI(entityKnowledgeArea, areaB)),
				"label":    literalBinding("Ciência da Computação"),
				"notation": literalBinding("exatas/comp"),
			},
			{
				"entity": uriBinding(entityIRI(entityOrganization, organization)),
				"label":  literalBinding("UTFPR"),
			},
			{
				"entity":       uriBinding(entityIRI(entityOrganizationalUnit, unit)),
				"label":        literalBinding("Departamento de Informática"),
				"abbreviation": literalBinding("DAINF"),
			},
		},
		areaLinks: []sparqlRow{
			{
				"area":         uriBinding(entityIRI(entityKnowledgeArea, areaA)),
				"selectedArea": uriBinding(entityIRI(entityKnowledgeArea, areaB)),
			},
		},
		unitLinks: []sparqlRow{
			{
				"unit":     uriBinding(entityIRI(entityOrganizationalUnit, unit)),
				"selected": uriBinding(entityIRI(entityOrganization, organization)),
			},
		},
	}
	server := httptest.NewServer(fake)
	defer server.Close()

	fuseki := newTestFuseki(t, server.URL)

	professors := []domain.Professor{
		{
			ID:   professorA,
			Name: "Maria Silva",
			Organizations: []domain.Organization{{
				ID:              unit,
				Name:            "Departamento de Informática",
				InstitutionID:   organization,
				InstitutionName: "UTFPR",
			}},
			KnowledgeAreas: []domain.KnowledgeArea{{
				ID:   areaA,
				Name: "Engenharia de Software",
				Path: "exatas/comp/eng",
			}},
		},
	}

	filterGraph, err := fuseki.ResolveFilterGraph(context.Background(), domain.Filters{
		KnowledgeAreas:      []uuid.UUID{areaB},
		Organization:        []uuid.UUID{organization},
		OrganizationalUnits: []uuid.UUID{unit},
	}, professors)
	if err != nil {
		t.Fatalf("ResolveFilterGraph erro = %v", err)
	}

	if len(filterGraph.Nodes) != 3 {
		t.Fatalf("nodes = %+v, esperado 3", filterGraph.Nodes)
	}
	byID := make(map[uuid.UUID]domain.FilterNode, len(filterGraph.Nodes))
	for _, node := range filterGraph.Nodes {
		byID[node.ID] = node
	}
	if node := byID[areaB]; node.Kind != domain.FilterNodeKnowledgeArea || node.Name != "Ciência da Computação" || node.Path != "exatas/comp" {
		t.Errorf("nó área = %+v", node)
	}
	if node := byID[organization]; node.Kind != domain.FilterNodeOrganization || node.Name != "UTFPR" {
		t.Errorf("nó organização = %+v", node)
	}
	if node := byID[unit]; node.Kind != domain.FilterNodeOrganizationalUnit || node.Name != "Departamento de Informática" || node.Abbreviation != "DAINF" {
		t.Errorf("nó unidade = %+v", node)
	}

	if len(filterGraph.Links) != 2 {
		t.Fatalf("links = %+v, esperado 2", filterGraph.Links)
	}
	wantLinks := map[[2]uuid.UUID]string{
		{areaA, areaB}:       domain.FilterLinkBroader,
		{unit, organization}: domain.FilterLinkOrganizationalUnitOf,
	}
	for _, link := range filterGraph.Links {
		want, ok := wantLinks[[2]uuid.UUID{link.From, link.To}]
		if !ok {
			t.Errorf("link inesperado %+v", link)
			continue
		}
		if link.Label != want {
			t.Errorf("link %+v label = %q, esperado %q", link, link.Label, want)
		}
	}

	queries := fake.recordedQueries()
	if len(queries) != 3 {
		t.Fatalf("consultas = %d, esperado 3 (describe + area + unidade, sem ancestrais)", len(queries))
	}
	for _, query := range queries {
		if len(query) >= 0 && containsAncestorQuery(query) {
			t.Fatalf("consulta de ancestrais não deveria existir:\n%s", query)
		}
	}
}

func TestFusekiResolveFilterGraphOmitsAncestors(t *testing.T) {
	// Só relação direta: mesmo com área filha na página e filtro na filha,
	// nenhum ancestral (Computação = areaB) deve aparecer e nenhuma consulta
	// de ancestrais deve ser executada.
	fake := &fakeFuseki{
		t: t,
		describe: []sparqlRow{
			{
				"entity":   uriBinding(entityIRI(entityKnowledgeArea, areaA)),
				"label":    literalBinding("Sistemas de Informação"),
				"notation": literalBinding("exatas/comp/si"),
			},
		},
		areaLinks: []sparqlRow{},
	}
	server := httptest.NewServer(fake)
	defer server.Close()

	fuseki := newTestFuseki(t, server.URL)
	professors := []domain.Professor{{
		ID:             professorA,
		Name:           "Maria Silva",
		KnowledgeAreas: []domain.KnowledgeArea{{ID: areaA, Name: "Sistemas de Informação"}},
	}}

	filterGraph, err := fuseki.ResolveFilterGraph(context.Background(), domain.Filters{
		KnowledgeAreas: []uuid.UUID{areaA},
	}, professors)
	if err != nil {
		t.Fatalf("ResolveFilterGraph erro = %v", err)
	}
	if len(filterGraph.Nodes) != 1 || filterGraph.Nodes[0].ID != areaA {
		t.Fatalf("nodes = %+v, esperado só a área filtrada", filterGraph.Nodes)
	}
	if len(filterGraph.Links) != 0 {
		t.Fatalf("links = %+v, esperado vazio sem ancestrais", filterGraph.Links)
	}
	for _, query := range fake.recordedQueries() {
		if containsAncestorQuery(query) {
			t.Fatalf("consulta de ancestrais não deveria existir:\n%s", query)
		}
	}
}

func containsAncestorQuery(query string) bool {
	return strings.Contains(query, "SELECT DISTINCT ?ancestor") || strings.Contains(query, "?ancestor skos:broader")
}

func TestFusekiResolveFilterGraphWithoutFiltersSkipsQueries(t *testing.T) {
	fake := &fakeFuseki{t: t}
	server := httptest.NewServer(fake)
	defer server.Close()

	fuseki := newTestFuseki(t, server.URL)

	filterGraph, err := fuseki.ResolveFilterGraph(context.Background(), domain.Filters{}, []domain.Professor{{
		ID:             professorA,
		KnowledgeAreas: []domain.KnowledgeArea{{ID: areaA}},
	}})
	if err != nil {
		t.Fatalf("ResolveFilterGraph erro = %v", err)
	}
	if len(filterGraph.Nodes) != 0 || len(filterGraph.Links) != 0 {
		t.Fatalf("filterGraph = %+v, esperado vazio", filterGraph)
	}
	if queries := fake.recordedQueries(); len(queries) != 0 {
		t.Fatalf("consultas = %d, esperado 0", len(queries))
	}
}

func TestFusekiResolveFilterGraphOmitsUnitsWithoutProfessors(t *testing.T) {
	fake := &fakeFuseki{
		t: t,
		describe: []sparqlRow{
			{
				"entity": uriBinding(entityIRI(entityOrganization, organization)),
				"label":  literalBinding("UTFPR"),
			},
			{
				"entity":       uriBinding(entityIRI(entityOrganizationalUnit, unitB)),
				"label":        literalBinding("Campus Curitiba"),
				"abbreviation": literalBinding("CT"),
			},
		},
	}
	server := httptest.NewServer(fake)
	defer server.Close()

	fuseki := newTestFuseki(t, server.URL)

	filterGraph, err := fuseki.ResolveFilterGraph(context.Background(), domain.Filters{
		Organization:        []uuid.UUID{organization},
		OrganizationalUnits: []uuid.UUID{unitB},
	}, nil)
	if err != nil {
		t.Fatalf("ResolveFilterGraph erro = %v", err)
	}
	if len(filterGraph.Nodes) != 1 || filterGraph.Nodes[0].ID != organization {
		t.Fatalf("nodes = %+v, esperado apenas a organização", filterGraph.Nodes)
	}
	if len(filterGraph.Links) != 0 {
		t.Fatalf("links = %+v, esperado vazio", filterGraph.Links)
	}
}

func TestFusekiResolveFilterGraphWithoutPageEntitiesSkipsLinks(t *testing.T) {
	fake := &fakeFuseki{
		t: t,
		describe: []sparqlRow{
			{
				"entity": uriBinding(entityIRI(entityKnowledgeArea, areaB)),
				"label":  literalBinding("Ciência da Computação"),
			},
		},
	}
	server := httptest.NewServer(fake)
	defer server.Close()

	fuseki := newTestFuseki(t, server.URL)

	filterGraph, err := fuseki.ResolveFilterGraph(context.Background(), domain.Filters{
		KnowledgeAreas: []uuid.UUID{areaB},
	}, nil)
	if err != nil {
		t.Fatalf("ResolveFilterGraph erro = %v", err)
	}
	if len(filterGraph.Nodes) != 1 || filterGraph.Nodes[0].ID != areaB {
		t.Fatalf("nodes = %+v, esperado área selecionada", filterGraph.Nodes)
	}
	if len(filterGraph.Links) != 0 {
		t.Fatalf("links = %+v, esperado vazio", filterGraph.Links)
	}
	if queries := fake.recordedQueries(); len(queries) != 1 {
		t.Fatalf("consultas = %d, esperado 1 (só describe)", len(queries))
	}
}
