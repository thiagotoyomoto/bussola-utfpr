package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

var (
	professorA = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60")
	professorB = uuid.MustParse("0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b")

	institution = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000001")
	unit        = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb")

	areaA = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-111111111111")
	areaB = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-222222222222")
	term  = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-333333333333")
)

func TestQueryGolden(t *testing.T) {
	builder := newTestBuilder(t)
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	terms := []uuid.UUID{term}

	cases := []struct {
		name   string
		golden string
		got    string
	}{
		{
			name:   "termos vigentes",
			golden: "terms_current.rq",
			got:    builder.CurrentTermsQuery(now),
		},
		{
			name:   "termo mais recente",
			golden: "terms_latest.rq",
			got:    builder.LatestTermQuery(),
		},
		{
			name:   "total sem filtros",
			golden: "total_no_filters.rq",
			got:    builder.TotalQuery(domain.Filters{}, nil),
		},
		{
			name:   "página sem filtros",
			golden: "page_no_filters.rq",
			got:    builder.PageQuery(domain.Filters{}, domain.Page{Page: 1, PageSize: 20}, nil),
		},
		{
			name:   "página com nome",
			golden: "page_name.rq",
			got:    builder.PageQuery(domain.Filters{Name: "maria"}, domain.Page{Page: 1, PageSize: 20}, nil),
		},
		{
			name:   "página com áreas em OR",
			golden: "page_areas.rq",
			got: builder.PageQuery(
				domain.Filters{KnowledgeAreas: []uuid.UUID{areaA, areaB}},
				domain.Page{Page: 1, PageSize: 20},
				nil,
			),
		},
		{
			name:   "página com available true",
			golden: "page_available_true.rq",
			got: builder.PageQuery(
				domain.Filters{Available: boolPtr(true)},
				domain.Page{Page: 1, PageSize: 20},
				terms,
			),
		},
		{
			name:   "página com available false",
			golden: "page_available_false.rq",
			got: builder.PageQuery(
				domain.Filters{Available: boolPtr(false)},
				domain.Page{Page: 1, PageSize: 20},
				terms,
			),
		},
		{
			name:   "página com instituição",
			golden: "page_institution.rq",
			got: builder.PageQuery(
				domain.Filters{Institution: uuidPtr(institution)},
				domain.Page{Page: 1, PageSize: 20},
				nil,
			),
		},
		{
			name:   "página com organização",
			golden: "page_organization.rq",
			got: builder.PageQuery(
				domain.Filters{Organization: uuidPtr(unit)},
				domain.Page{Page: 1, PageSize: 20},
				nil,
			),
		},
		{
			name:   "total com filtros combinados",
			golden: "total_combined.rq",
			got:    builder.TotalQuery(combinedFilters(), terms),
		},
		{
			name:   "página com filtros combinados e paginação",
			golden: "page_combined.rq",
			got:    builder.PageQuery(combinedFilters(), domain.Page{Page: 2, PageSize: 10}, terms),
		},
		{
			name:   "detalhes com período de exibição",
			golden: "details.rq",
			got:    builder.DetailsQuery([]uuid.UUID{professorA, professorB}, &term),
		},
		{
			name:   "detalhes sem período de exibição",
			golden: "details_without_term.rq",
			got:    builder.DetailsQuery([]uuid.UUID{professorA}, nil),
		},
		{
			name:   "página com tentativa de injeção no nome",
			golden: "page_name_injection.rq",
			got: builder.PageQuery(
				domain.Filters{Name: `" . ?s ?p ?o . #`},
				domain.Page{Page: 1, PageSize: 20},
				nil,
			),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertGolden(t, tc.golden, tc.got)
		})
	}
}

func TestQuerySharesWhereBetweenTotalAndPage(t *testing.T) {
	builder := newTestBuilder(t)
	terms := []uuid.UUID{term}

	total := builder.TotalQuery(combinedFilters(), terms)
	page := builder.PageQuery(combinedFilters(), domain.Page{Page: 2, PageSize: 10}, terms)

	totalWhere := whereSection(t, total)
	pageWhere := whereSection(t, page)
	if totalWhere != pageWhere {
		t.Fatalf("WHERE de total e página divergem:\n--- total ---\n%s\n--- página ---\n%s", totalWhere, pageWhere)
	}
}

func TestQueryEscapesNameLiteral(t *testing.T) {
	input := "a\\b\"c\nd\re\tf"
	want := `a\\b\"c\nd\re\tf`
	if got := escapeLiteral(input); got != want {
		t.Fatalf("escapeLiteral(%q) = %q, quer %q", input, got, want)
	}
}

func TestQueryInjectionDoesNotChangeStructure(t *testing.T) {
	builder := newTestBuilder(t)
	query := builder.PageQuery(
		domain.Filters{Name: `" . ?s ?p ?o . #`},
		domain.Page{Page: 1, PageSize: 20},
		nil,
	)

	if !strings.Contains(query, `\" . ?s ?p ?o . #`) {
		t.Fatalf("literal escapado não encontrado na consulta:\n%s", query)
	}
	// A entrada crua contém uma aspa; se ela fosse interpolada sem escape,
	// haveria quatro aspas na linha do FILTER em vez de três.
	if count := strings.Count(query, `"`); count != 3 {
		t.Fatalf("esperava 3 aspas no literal escapado, encontrou %d:\n%s", count, query)
	}
	if !strings.HasSuffix(query, "ORDER BY ?sortName ?professor\nLIMIT 20\nOFFSET 0") {
		t.Fatalf("estrutura da consulta foi alterada:\n%s", query)
	}
	if count := strings.Count(query, "FILTER("); count != 1 {
		t.Fatalf("esperava exatamente um FILTER de nome, encontrou %d:\n%s", count, query)
	}
}

func TestQueryAvailableFalseWithoutTermsDoesNotRestrict(t *testing.T) {
	builder := newTestBuilder(t)
	query := builder.PageQuery(
		domain.Filters{Available: boolPtr(false)},
		domain.Page{Page: 1, PageSize: 20},
		nil,
	)

	if strings.Contains(query, "FILTER NOT EXISTS") || strings.Contains(query, "VALUES ?term") {
		t.Fatalf("available=false sem período deveria retornar todos os professores:\n%s", query)
	}
}

func TestQueryAvailableTrueWithoutTermsMatchesNothing(t *testing.T) {
	builder := newTestBuilder(t)
	query := builder.PageQuery(
		domain.Filters{Available: boolPtr(true)},
		domain.Page{Page: 1, PageSize: 20},
		nil,
	)

	if !strings.Contains(query, "VALUES ?term { }") {
		t.Fatalf("available=true sem período deveria usar VALUES vazio:\n%s", query)
	}
}

func TestQueryRejectsInvalidGraphIRI(t *testing.T) {
	invalid := []string{
		"",
		"urn:bussola:",
		"http://example.com/graph",
		"urn:bussola:search graph",
		"urn:bussola:search>",
		"urn:bussola:se<arch",
		"urn:bussola:search\n",
		"urn:bussola:se\tarch",
	}
	for _, graph := range invalid {
		t.Run(graph, func(t *testing.T) {
			if _, err := NewQueryBuilder(graph); err == nil {
				t.Fatalf("NewQueryBuilder(%q) deveria falhar", graph)
			}
		})
	}

	if _, err := NewQueryBuilder("urn:bussola:test-search"); err != nil {
		t.Fatalf("IRI válido rejeitado: %v", err)
	}
}

func TestQueryUsesCanonicalUUIDs(t *testing.T) {
	builder := newTestBuilder(t)
	upper := uuid.MustParse("018F4F2A-3C1B-7D2E-9A4F-1B2C3D4E5F60")

	query := builder.PageQuery(
		domain.Filters{Institution: &upper},
		domain.Page{Page: 1, PageSize: 20},
		nil,
	)

	const canonical = "<urn:bussola:organization:018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60>"
	if !strings.Contains(query, canonical) {
		t.Fatalf("IRI canônico ausente:\n%s", query)
	}
	if strings.Contains(query, "018F4F2A") {
		t.Fatalf("UUID não foi formatado em minúsculas:\n%s", query)
	}
}

func combinedFilters() domain.Filters {
	return domain.Filters{
		Name:           "joao",
		KnowledgeAreas: []uuid.UUID{areaA, areaB},
		Available:      boolPtr(true),
		Institution:    uuidPtr(institution),
		Organization:   uuidPtr(unit),
	}
}

func newTestBuilder(t *testing.T) *QueryBuilder {
	t.Helper()
	builder, err := NewQueryBuilder("urn:bussola:search")
	if err != nil {
		t.Fatalf("NewQueryBuilder: %v", err)
	}
	return builder
}

func assertGolden(t *testing.T, name, got string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("ler golden %s: %v", name, err)
	}
	want := strings.TrimSpace(string(raw))
	got = strings.TrimSpace(got)
	if got != want {
		t.Fatalf("golden %s divergente\n--- obtido ---\n%s\n--- esperado ---\n%s", name, got, want)
	}
}

func whereSection(t *testing.T, query string) string {
	t.Helper()
	start := strings.Index(query, "WHERE {")
	if start < 0 {
		t.Fatalf("consulta sem WHERE:\n%s", query)
	}
	end := strings.LastIndex(query, "\n}")
	if end < start {
		t.Fatalf("consulta sem fechamento do WHERE:\n%s", query)
	}
	return query[start : end+2]
}

func boolPtr(value bool) *bool {
	return &value
}

func uuidPtr(value uuid.UUID) *uuid.UUID {
	return &value
}
