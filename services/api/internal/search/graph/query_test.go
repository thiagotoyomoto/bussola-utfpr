package graph

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

var (
	professorA = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60")
	professorB = uuid.MustParse("0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b")

	organization  = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000001")
	organizationB = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000002")
	unit          = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb")
	unitB         = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-aaaaaaaaaaaa")

	areaA = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-111111111111")
	areaB = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-222222222222")
	term  = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-333333333333")
)

func TestQueryStructure(t *testing.T) {
	builder := newTestBuilder(t)
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	terms := []uuid.UUID{term}

	const (
		areaAIRI   = "<urn:bussola:knowledge-area:018f4f2a-3c1b-7d2e-9a4f-111111111111>"
		areaBIRI   = "<urn:bussola:knowledge-area:018f4f2a-3c1b-7d2e-9a4f-222222222222>"
		orgIRI     = "<urn:bussola:organization:018f4f2a-3c1b-7d2e-9a4f-000000000001>"
		orgBIRI    = "<urn:bussola:organization:018f4f2a-3c1b-7d2e-9a4f-000000000002>"
		unitIRI    = "<urn:bussola:organizational-unit:018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb>"
		unitBIRI   = "<urn:bussola:organizational-unit:018f4f2a-3c1b-7d2e-9a4f-aaaaaaaaaaaa>"
		termIRI    = "<urn:bussola:academic-term:018f4f2a-3c1b-7d2e-9a4f-333333333333>"
		profAIRI   = "<urn:bussola:professor:018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60>"
		profBIRI   = "<urn:bussola:professor:0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b>"
		unitOrgIRI = "<urn:bussola:organization:018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb>"
	)

	cases := []struct {
		name     string
		query    string
		contains []string
		absent   []string
	}{
		{
			name:  "termos vigentes",
			query: builder.CurrentTermsQuery(now),
			contains: []string{
				"SELECT DISTINCT ?term ?start ?end",
				`"2026-11-08T12:00:00Z"^^xsd:dateTime`,
				"vivo:start",
				"ORDER BY ?term",
			},
			absent: []string{"LIMIT"},
		},
		{
			name:  "termo mais recente",
			query: builder.LatestTermQuery(),
			contains: []string{
				"SELECT DISTINCT ?term ?start ?end",
				"ORDER BY DESC(?end) DESC(?start)",
				"LIMIT 1",
			},
		},
		{
			name:  "total sem filtros",
			query: builder.TotalQuery(domain.Filters{}, nil),
			contains: []string{
				"SELECT (COUNT(DISTINCT ?professor) AS ?total)",
				"?professor a vivo:FacultyMember",
			},
			absent: []string{"VALUES", "FILTER", "LIMIT", "OFFSET"},
		},
		{
			name:  "página sem filtros",
			query: builder.PageQuery(domain.Filters{}, domain.Page{Page: 1, PageSize: 20}, nil),
			contains: []string{
				"SELECT DISTINCT ?professor ?name ?sortName",
				"ORDER BY ?sortName ?professor",
				"LIMIT 20",
				"OFFSET 0",
			},
			absent: []string{"VALUES", "FILTER"},
		},
		{
			name: "página com áreas em OR",
			query: builder.PageQuery(
				domain.Filters{KnowledgeAreas: []uuid.UUID{areaA, areaB}},
				domain.Page{Page: 1, PageSize: 20},
				nil,
			),
			contains: []string{
				"VALUES ?selectedArea",
				areaAIRI,
				areaBIRI,
				"?professor bussola:hasKnowledgeArea ?area",
				"?area skos:broader* ?selectedArea",
			},
		},
		{
			name: "página com available true",
			query: builder.PageQuery(
				domain.Filters{Available: boolPtr(true)},
				domain.Page{Page: 1, PageSize: 20},
				terms,
			),
			contains: []string{
				"VALUES ?term",
				termIRI,
				"bussola:isAvailable true",
				"bussola:forAcademicTerm ?term",
			},
			absent: []string{"FILTER NOT EXISTS"},
		},
		{
			name: "página com available false",
			query: builder.PageQuery(
				domain.Filters{Available: boolPtr(false)},
				domain.Page{Page: 1, PageSize: 20},
				terms,
			),
			contains: []string{
				"FILTER NOT EXISTS",
				termIRI,
			},
		},
		{
			name: "página com organizações em OR",
			query: builder.PageQuery(
				domain.Filters{Organization: []uuid.UUID{organization, organizationB}},
				domain.Page{Page: 1, PageSize: 20},
				nil,
			),
			contains: []string{
				"VALUES ?organization",
				orgIRI,
				orgBIRI,
				"?memberUnit bussola:organizationalUnitOf* ?organization",
				"FILTER NOT EXISTS { ?organization bussola:organizationalUnitOf ?parent . }",
			},
		},
		{
			name: "página com unidades em OR",
			query: builder.PageQuery(
				domain.Filters{OrganizationalUnits: []uuid.UUID{unit, unitB}},
				domain.Page{Page: 1, PageSize: 20},
				nil,
			),
			contains: []string{
				"VALUES ?organizationalUnit",
				unitIRI,
				unitBIRI,
				"?memberUnit bussola:organizationalUnitOf* ?organizationalUnit",
			},
			absent: []string{"FILTER NOT EXISTS"},
		},
		{
			name:  "total com filtros combinados",
			query: builder.TotalQuery(combinedFilters(), terms),
			contains: []string{
				"SELECT (COUNT(DISTINCT ?professor) AS ?total)",
				"VALUES ?selectedArea",
				"VALUES ?organization",
				"VALUES ?organizationalUnit",
				"VALUES ?term",
				termIRI,
			},
			absent: []string{"LIMIT", "OFFSET"},
		},
		{
			name:  "página com filtros combinados e paginação",
			query: builder.PageQuery(combinedFilters(), domain.Page{Page: 2, PageSize: 10}, terms),
			contains: []string{
				"SELECT DISTINCT ?professor ?name ?sortName",
				"VALUES ?selectedArea",
				"VALUES ?organization",
				"VALUES ?organizationalUnit",
				"VALUES ?term",
				"ORDER BY ?sortName ?professor",
				"LIMIT 10",
				"OFFSET 10",
			},
		},
		{
			name: "página com filtro de publicação ordena por relevância",
			query: builder.PageQuery(domain.Filters{
				PublicationTitle: "dados abertos",
				PublicationProfessors: []domain.PublicationTitleMatch{
					{ProfessorID: professorA, Score: -9.02, Rank: 1},
					{ProfessorID: professorB, Score: -4.51, Rank: 2},
				},
			}, domain.Page{Page: 1, PageSize: 20}, nil),
			contains: []string{
				"VALUES (?professor ?publicationRank) {",
				"(" + profAIRI + " 1)",
				"(" + profBIRI + " 2)",
				"ORDER BY ?publicationRank ?sortName ?professor",
			},
		},
		{
			name: "total com filtro de publicação sem matches",
			query: builder.TotalQuery(domain.Filters{
				PublicationTitle: "sem match",
			}, nil),
			contains: []string{
				"SELECT (COUNT(DISTINCT ?professor) AS ?total)",
				"VALUES ?professor { }",
			},
			absent: []string{"LIMIT", "OFFSET"},
		},
		{
			name: "página com filtro de publicação compartilha o mesmo rank em empates",
			query: builder.PageQuery(domain.Filters{
				PublicationTitle: "dados",
				PublicationProfessors: []domain.PublicationTitleMatch{
					{ProfessorID: professorA, Score: -4.51, Rank: 1},
					{ProfessorID: professorB, Score: -4.51, Rank: 1},
				},
			}, domain.Page{Page: 1, PageSize: 20}, nil),
			contains: []string{
				"(" + profAIRI + " 1)",
				"(" + profBIRI + " 1)",
				"ORDER BY ?publicationRank ?sortName ?professor",
			},
		},
		{
			name:  "detalhes com período de exibição",
			query: builder.DetailsQuery([]uuid.UUID{professorA, professorB}, &term, nil),
			contains: []string{
				"SELECT DISTINCT ?professor ?name ?organization ?organizationName ?organizationAbbreviation ?institution ?institutionName ?area ?areaName ?areaPath ?theme ?themeTitle ?themeDescription ?publication ?publicationTitle ?publicationDetails ?publicationCategory ?publicationYear ?publicationDOI ?availability ?term ?available ?availabilityTheme ?lattesURL",
				"VALUES ?professor",
				profAIRI,
				profBIRI,
				"VALUES ?term",
				termIRI,
				"?availability bussola:forTccTheme ?availabilityTheme",
				"vivo:abbreviation",
				"bussola:hasTccTheme ?theme",
				"bussola:TccTheme",
				"?professor brcris:hasPublication ?publication",
				"?publication a bibo:Document",
				"OPTIONAL { ?publication rdfs:label ?publicationTitle . }",
				"OPTIONAL { ?publication skos:definition ?publicationDetails . }",
				"OPTIONAL { ?publication bussola:category ?publicationCategory . }",
				"OPTIONAL { ?publication bussola:year ?publicationYear . }",
				"OPTIONAL { ?publication bibo:doi ?publicationDOI . }",
				"OPTIONAL { ?publication dcterms:modified ?publicationModified . }",
			},
			absent: []string{"VALUES ?selectedArea"},
		},
		{
			name:  "detalhes sem período de exibição",
			query: builder.DetailsQuery([]uuid.UUID{professorA}, nil, nil),
			contains: []string{
				"VALUES ?professor",
				profAIRI,
			},
			absent: []string{"VALUES ?term", "VALUES ?selectedArea"},
		},
		{
			name:  "detalhes com filtro de área restringe áreas",
			query: builder.DetailsQuery([]uuid.UUID{professorA}, nil, []uuid.UUID{areaA, areaB}),
			contains: []string{
				"VALUES ?professor",
				profAIRI,
				"VALUES ?selectedArea",
				areaAIRI,
				areaBIRI,
				"?area skos:broader* ?selectedArea",
			},
		},
		{
			name:  "detalhes divididos sem produto cartesiano",
			query: builder.DetailsPublicationsQuery([]uuid.UUID{professorA, professorB}),
			contains: []string{
				"SELECT DISTINCT ?professor ?publication ?publicationTitle",
				"VALUES ?professor",
				profAIRI,
				profBIRI,
				"?professor brcris:hasPublication ?publication",
			},
			absent: []string{
				"?organizationName",
				"?areaName",
				"?themeTitle",
				"?availability",
				"VALUES ?term",
				"VALUES ?selectedArea",
				"dcterms:modified ?publicationModified",
			},
		},
		{
			name:  "detalhes core sem publicações",
			query: builder.DetailsCoreQuery([]uuid.UUID{professorA}),
			contains: []string{
				"SELECT DISTINCT ?professor ?name ?organization",
				"VALUES ?professor",
				profAIRI,
				"?organization rdfs:label ?organizationName",
			},
			absent: []string{
				"?publicationTitle",
				"?areaName",
				"?themeTitle",
				"VALUES ?term",
			},
		},
		{
			name:  "detalhes de áreas com filtro",
			query: builder.DetailsAreasQuery([]uuid.UUID{professorA}, []uuid.UUID{areaA, areaB}),
			contains: []string{
				"SELECT DISTINCT ?professor ?area ?areaName ?areaPath",
				"VALUES ?selectedArea",
				areaAIRI,
				areaBIRI,
				"?area skos:broader* ?selectedArea",
			},
			absent: []string{"?publicationTitle", "?organizationName"},
		},
		{
			name:  "detalhes de disponibilidade com período",
			query: builder.DetailsAvailabilityQuery([]uuid.UUID{professorA}, term),
			contains: []string{
				"SELECT DISTINCT ?professor ?availability ?term ?available",
				"VALUES ?term",
				termIRI,
			},
			absent: []string{"?publicationTitle", "?organizationName"},
		},
		{
			name: "descrição das entidades do filtro",
			query: builder.FilterDescribeQuery(domain.Filters{
				KnowledgeAreas:      []uuid.UUID{areaA, areaB},
				Organization:        []uuid.UUID{organization, organizationB},
				OrganizationalUnits: []uuid.UUID{unit, unitB},
			}),
			contains: []string{
				"SELECT DISTINCT ?entity ?label ?notation ?abbreviation",
				"VALUES ?entity",
				areaAIRI,
				areaBIRI,
				orgIRI,
				orgBIRI,
				unitIRI,
				unitBIRI,
				"OPTIONAL { ?entity skos:prefLabel ?label . }",
				"OPTIONAL { ?entity rdfs:label ?label . }",
				"OPTIONAL { ?entity skos:notation ?notation . }",
				"OPTIONAL { ?entity vivo:abbreviation ?abbreviation . }",
			},
		},
		{
			name: "vínculos área -> área selecionada",
			query: builder.FilterAreaLinksQuery(domain.Filters{
				KnowledgeAreas: []uuid.UUID{areaA, areaB},
			}, []uuid.UUID{areaA}),
			contains: []string{
				"SELECT DISTINCT ?area ?selectedArea",
				"?area skos:broader* ?selectedArea",
				"FILTER(?area != ?selectedArea)",
			},
		},
		{
			name: "vínculos unidade -> organização/unidade selecionada",
			query: builder.FilterUnitLinksQuery(domain.Filters{
				Organization:        []uuid.UUID{organization},
				OrganizationalUnits: []uuid.UUID{unit, unitB},
			}, []uuid.UUID{unit}),
			contains: []string{
				"SELECT DISTINCT ?unit ?selected",
				unitIRI,
				unitOrgIRI,
				orgIRI,
				"?unit bussola:organizationalUnitOf* ?selected",
				"FILTER(?unit != ?selected)",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertQueryContains(t, tc.query, "PREFIX bussola:", "GRAPH <urn:bussola:search>")
			assertQueryContains(t, tc.query, tc.contains...)
			assertQueryAbsent(t, tc.query, tc.absent...)
		})
	}
}

func TestQueryPublicationYearFilterEvaluatedAfterSelectiveFilters(t *testing.T) {
	builder := newTestBuilder(t)
	min := 2020
	max := 2026
	filters := combinedFilters()
	filters.PublicationYearMin = &min
	filters.PublicationYearMax = &max

	query := builder.PageQuery(filters, domain.Page{Page: 1, PageSize: 20}, []uuid.UUID{term})

	assertQueryContains(t, query,
		"FILTER(?yearValue >= 2020)",
		"FILTER(?yearValue <= 2026)",
	)

	yearPos := strings.Index(query, "?professor brcris:hasPublication ?yearPublication")
	if yearPos < 0 {
		t.Fatalf("bloco de ano de publicação ausente:\n%s", query)
	}
	for _, marker := range []string{
		"?area skos:broader* ?selectedArea",
		"?memberUnit bussola:organizationalUnitOf* ?organization",
		"?memberUnit bussola:organizationalUnitOf* ?organizationalUnit",
	} {
		pos := strings.Index(query, marker)
		if pos < 0 {
			t.Fatalf("filtro seletivo %q ausente:\n%s", marker, query)
		}
		if pos > yearPos {
			t.Fatalf("filtro de ano (%d) foi colocado antes de %q (%d):\n%s", yearPos, marker, pos, query)
		}
	}
}

func TestQueryThemeCountFilter(t *testing.T) {
	builder := newTestBuilder(t)
	min := 1
	max := 3
	filters := domain.Filters{ThemeCountMin: &min, ThemeCountMax: &max}

	query := builder.PageQuery(filters, domain.Page{Page: 1, PageSize: 20}, []uuid.UUID{term})

	assertQueryContains(t, query,
		"OPTIONAL {",
		"SELECT ?professor (COUNT(DISTINCT ?themeCountTheme) AS ?themeCountRaw)",
		"VALUES ?themeCountTerm",
		"<urn:bussola:academic-term:"+term.String()+">",
		"?professor vivo:relatedBy ?themeCountAvailability",
		"?themeCountAvailability a bussola:AdvisingAvailability",
		"bussola:forAcademicTerm ?themeCountTerm",
		"bussola:forTccTheme ?themeCountTheme",
		"?professor bussola:hasTccTheme ?themeCountTheme",
		"GROUP BY ?professor",
		"BIND(COALESCE(?themeCountRaw, 0) AS ?themeCount)",
		"FILTER(?themeCount >= 1)",
		"FILTER(?themeCount <= 3)",
	)
	assertQueryAbsent(t, query, "?themeCount ?sortName ?professor")
}

func TestQuerySortingOptions(t *testing.T) {
	builder := newTestBuilder(t)
	page := domain.Page{Page: 1, PageSize: 20}
	terms := []uuid.UUID{term}

	t.Run("nome desc", func(t *testing.T) {
		query := builder.PageQuery(domain.Filters{
			SortField: domain.SortFieldName,
			SortOrder: domain.SortOrderDesc,
		}, page, terms)
		assertQueryContains(t, query, "SELECT DISTINCT ?professor ?name ?sortName", "ORDER BY DESC(?sortName) ?professor")
		assertQueryAbsent(t, query, "?themeCount", "?availabilityRank")
	})

	t.Run("quantidade de temas asc", func(t *testing.T) {
		query := builder.PageQuery(domain.Filters{
			SortField: domain.SortFieldThemeCount,
			SortOrder: domain.SortOrderAsc,
		}, page, terms)
		assertQueryContains(t, query,
			"SELECT DISTINCT ?professor ?name ?sortName ?themeCount",
			"COUNT(DISTINCT ?themeCountTheme)",
			"ORDER BY ?themeCount ?sortName ?professor",
		)
		assertQueryAbsent(t, query, "?availabilityRank")
	})

	t.Run("quantidade de temas desc", func(t *testing.T) {
		query := builder.PageQuery(domain.Filters{
			SortField: domain.SortFieldThemeCount,
			SortOrder: domain.SortOrderDesc,
		}, page, terms)
		assertQueryContains(t, query,
			"SELECT DISTINCT ?professor ?name ?sortName ?themeCount",
			"ORDER BY DESC(?themeCount) ?sortName ?professor",
		)
	})

	t.Run("disponibilidade desc", func(t *testing.T) {
		query := builder.PageQuery(domain.Filters{
			SortField: domain.SortFieldAvailability,
			SortOrder: domain.SortOrderDesc,
		}, page, terms)
		assertQueryContains(t, query,
			"SELECT DISTINCT ?professor ?name ?sortName ?availabilityRank",
			"?availabilitySortRecord a bussola:AdvisingAvailability",
			"bussola:isAvailable ?availabilitySortAvailable",
			"bussola:forAcademicTerm ?availabilitySortTerm",
			"VALUES ?availabilitySortTerm",
			"BIND(IF(?availabilitySortAvailable, 1, 0) AS ?availabilityRankValue)",
			"BIND(COALESCE(?availabilityRankRaw, -1) AS ?availabilityRank)",
			"ORDER BY DESC(?availabilityRank) ?sortName ?professor",
		)
	})

	t.Run("disponibilidade asc sem termos", func(t *testing.T) {
		query := builder.PageQuery(domain.Filters{
			SortField: domain.SortFieldAvailability,
			SortOrder: domain.SortOrderAsc,
		}, page, nil)
		assertQueryContains(t, query,
			"VALUES ?availabilitySortTerm { }",
			"ORDER BY ?availabilityRank ?sortName ?professor",
		)
	})

	t.Run("tema conta uma vez com filtro e ordenação", func(t *testing.T) {
		min := 0
		query := builder.PageQuery(domain.Filters{
			ThemeCountMin: &min,
			SortField:     domain.SortFieldThemeCount,
		}, page, terms)
		if count := strings.Count(query, "COUNT(DISTINCT ?themeCountTheme)"); count != 1 {
			t.Fatalf("bloco de contagem de temas repetido %d vezes:\n%s", count, query)
		}
	})

	t.Run("ordenação explícita por nome ignora relevância BM25", func(t *testing.T) {
		query := builder.PageQuery(domain.Filters{
			PublicationTitle: "dados",
			PublicationProfessors: []domain.PublicationTitleMatch{
				{ProfessorID: professorA, Score: -4.51, Rank: 1},
			},
			SortField: domain.SortFieldName,
		}, page, terms)
		assertQueryContains(t, query, "ORDER BY ?sortName ?professor")
		assertQueryAbsent(t, query, "ORDER BY ?publicationRank")
	})
}

func TestQuerySharesWhereBetweenTotalAndPageWithThemeCountFilter(t *testing.T) {
	builder := newTestBuilder(t)
	min := 2
	max := 4
	filters := domain.Filters{ThemeCountMin: &min, ThemeCountMax: &max}
	terms := []uuid.UUID{term}

	total := builder.TotalQuery(filters, terms)
	page := builder.PageQuery(filters, domain.Page{Page: 2, PageSize: 10}, terms)

	totalWhere := whereSection(t, total)
	pageWhere := whereSection(t, page)
	if totalWhere != pageWhere {
		t.Fatalf("WHERE de total e página divergem:\n--- total ---\n%s\n--- página ---\n%s", totalWhere, pageWhere)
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

func TestQuerySharesWhereBetweenTotalAndPageWithPublicationFilter(t *testing.T) {
	builder := newTestBuilder(t)
	filters := domain.Filters{
		PublicationTitle: "dados abertos",
		PublicationProfessors: []domain.PublicationTitleMatch{
			{ProfessorID: professorA, Score: -9.02, Rank: 1},
			{ProfessorID: professorB, Score: -4.51, Rank: 2},
		},
	}

	total := builder.TotalQuery(filters, nil)
	page := builder.PageQuery(filters, domain.Page{Page: 1, PageSize: 20}, nil)

	totalWhere := whereSection(t, total)
	pageWhere := whereSection(t, page)
	if totalWhere != pageWhere {
		t.Fatalf("WHERE de total e página divergem:\n--- total ---\n%s\n--- página ---\n%s", totalWhere, pageWhere)
	}
}

func TestQueryDetailsRestrictsPublicationsToPageProfessors(t *testing.T) {
	builder := newTestBuilder(t)
	professorIRI := "<urn:bussola:professor:" + professorA.String() + ">"

	query := builder.DetailsQuery([]uuid.UUID{professorA}, &term, nil)

	values := "        VALUES ?professor {\n            " + professorIRI + "\n        }"
	if !strings.Contains(query, values) {
		t.Fatalf("VALUES ?professor da página ausente:\n%s", query)
	}
	if strings.Contains(query, professorB.String()) {
		t.Fatalf("detalhes incluíram professor fora da página:\n%s", query)
	}
	if !strings.Contains(query, "?professor brcris:hasPublication ?publication") {
		t.Fatalf("bloco de publicações não usa a restrição ?professor:\n%s", query)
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
		domain.Filters{Organization: []uuid.UUID{upper}},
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
		KnowledgeAreas:      []uuid.UUID{areaA, areaB},
		Available:           boolPtr(true),
		Organization:        []uuid.UUID{organization, organizationB},
		OrganizationalUnits: []uuid.UUID{unit, unitB},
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

func assertQueryContains(t *testing.T, query string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(query, want) {
			t.Errorf("consulta não contém %q:\n%s", want, query)
		}
	}
}

func assertQueryAbsent(t *testing.T, query string, forbiddens ...string) {
	t.Helper()
	for _, forbidden := range forbiddens {
		if strings.Contains(query, forbidden) {
			t.Errorf("consulta contém %q, esperado ausente:\n%s", forbidden, query)
		}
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
