package graph

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

const (
	xsdBoolean = "http://www.w3.org/2001/XMLSchema#boolean"
	xsdInteger = "http://www.w3.org/2001/XMLSchema#integer"
	xsdDate    = "http://www.w3.org/2001/XMLSchema#dateTime"
)

func TestDecodeTotal(t *testing.T) {
	t.Run("literal tipado", func(t *testing.T) {
		body := resultsJSON(t, sparqlRow{"total": typedBinding("42", xsdInteger)})
		total, err := decodeTotal(body)
		if err != nil {
			t.Fatalf("decodeTotal erro = %v", err)
		}
		if total != 42 {
			t.Fatalf("total = %d, esperado 42", total)
		}
	})

	t.Run("zero", func(t *testing.T) {
		body := resultsJSON(t, sparqlRow{"total": literalBinding("0")})
		total, err := decodeTotal(body)
		if err != nil || total != 0 {
			t.Fatalf("decodeTotal = (%d, %v), esperado (0, nil)", total, err)
		}
	})

	cases := []struct {
		name string
		body []byte
	}{
		{name: "JSON malformado", body: []byte(`{"results":`)},
		{name: "sem linhas", body: resultsJSON(t)},
		{name: "sem binding total", body: resultsJSON(t, sparqlRow{})},
		{name: "total não numérico", body: resultsJSON(t, sparqlRow{"total": literalBinding("muitos")})},
		{name: "total negativo", body: resultsJSON(t, sparqlRow{"total": literalBinding("-1")})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := decodeTotal(tc.body); !errors.Is(err, domain.ErrUnavailable) {
				t.Fatalf("erro = %v, esperado ErrUnavailable", err)
			}
		})
	}
}

func TestDecodeTerms(t *testing.T) {
	body := resultsJSON(t,
		sparqlRow{
			"term":  uriBinding(entityIRI(entityAcademicTerm, term)),
			"start": typedBinding("2026-08-03T00:00:00Z", xsdDate),
			"end":   typedBinding("2026-12-12T00:00:00Z", xsdDate),
		},

		sparqlRow{
			"term":  uriBinding(entityIRI(entityAcademicTerm, term)),
			"start": typedBinding("2026-08-03T00:00:00Z", xsdDate),
			"end":   typedBinding("2026-12-12T00:00:00Z", xsdDate),
		},
		sparqlRow{
			"term":  uriBinding(entityIRI(entityAcademicTerm, professorA)),
			"start": typedBinding("2026-03-02T00:00:00Z", xsdDate),
			"end":   typedBinding("2026-07-10T00:00:00Z", xsdDate),
		},
	)

	terms, err := decodeTerms(body)
	if err != nil {
		t.Fatalf("decodeTerms erro = %v", err)
	}
	if len(terms) != 2 {
		t.Fatalf("len(terms) = %d, esperado 2", len(terms))
	}
	if terms[0].ID != term || terms[0].End != "2026-12-12T00:00:00Z" {
		t.Fatalf("primeiro período inesperado: %+v", terms[0])
	}
	if terms[1].ID != professorA || terms[1].Start != "2026-03-02T00:00:00Z" {
		t.Fatalf("segundo período inesperado: %+v", terms[1])
	}

	if latest := latestTerm(terms); latest.ID != term {
		t.Fatalf("latestTerm = %s, esperado %s", latest.ID, term)
	}
}

func TestDecodeTermsDesempate(t *testing.T) {
	high := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-999999999999")
	low := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000099")

	terms := []termRow{
		{ID: high, Start: "2026-03-02T00:00:00Z", End: "2026-07-10T00:00:00Z"},
		{ID: low, Start: "2026-03-02T00:00:00Z", End: "2026-07-10T00:00:00Z"},
	}
	if got := latestTerm(terms); got.ID != low {
		t.Fatalf("desempate por UUID = %s, esperado %s", got.ID, low)
	}

	terms = append(terms, termRow{ID: high, Start: "2026-08-03T00:00:00Z", End: "2026-12-12T00:00:00Z"})
	if got := latestTerm(terms); got.End != "2026-12-12T00:00:00Z" {
		t.Fatalf("maior end não foi escolhido: %+v", got)
	}
}

func TestDecodeTermsOptionalNumbers(t *testing.T) {
	body := resultsJSON(t, sparqlRow{"term": uriBinding(entityIRI(entityAcademicTerm, term))})
	terms, err := decodeTerms(body)
	if err != nil {
		t.Fatalf("decodeTerms erro = %v", err)
	}
	if len(terms) != 1 || terms[0].Start != "" || terms[0].End != "" {
		t.Fatalf("período inesperado: %+v", terms)
	}
}

func TestDecodeTermsMalformed(t *testing.T) {
	cases := []struct {
		name string
		body []byte
	}{
		{name: "JSON malformado", body: []byte(`not-json`)},
		{name: "sem termo", body: resultsJSON(t, sparqlRow{})},
		{name: "IRI inválido", body: resultsJSON(t, sparqlRow{"term": uriBinding("urn:bussola:professor:" + term.String())})},
		{name: "UUID inválido", body: resultsJSON(t, sparqlRow{"term": uriBinding("urn:bussola:academic-term:abc")})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := decodeTerms(tc.body); !errors.Is(err, domain.ErrUnavailable) {
				t.Fatalf("erro = %v, esperado ErrUnavailable", err)
			}
		})
	}
}

func TestDecodePage(t *testing.T) {
	body := resultsJSON(t,
		sparqlRow{
			"professor": uriBinding(entityIRI(entityProfessor, professorB)),
			"name":      literalBinding("João da Silva"),
			"sortName":  literalBinding("joao da silva"),
		},
		sparqlRow{
			"professor": uriBinding(entityIRI(entityProfessor, professorA)),
			"name":      literalBinding("Maria Silva"),
			"sortName":  literalBinding("maria silva"),
		},
	)

	rows, err := decodePage(body)
	if err != nil {
		t.Fatalf("decodePage erro = %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("len(rows) = %d, esperado 2", len(rows))
	}
	if rows[0].ID != professorB || rows[0].Name != "João da Silva" || rows[0].SortName != "joao da silva" {
		t.Fatalf("primeira linha inesperada: %+v", rows[0])
	}
	if rows[1].ID != professorA {
		t.Fatalf("ordem da página não preservada: %+v", rows)
	}
}

func TestDecodePageMalformed(t *testing.T) {
	cases := []struct {
		name string
		body []byte
	}{
		{name: "JSON malformado", body: []byte(`{`)},
		{name: "sem professor", body: resultsJSON(t, sparqlRow{"name": literalBinding("Maria")})},
		{name: "IRI inválido", body: resultsJSON(t, sparqlRow{"professor": uriBinding("urn:bussola:organization:" + professorA.String())})},
		{name: "UUID inválido", body: resultsJSON(t, sparqlRow{"professor": uriBinding("urn:bussola:professor:xyz")})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := decodePage(tc.body); !errors.Is(err, domain.ErrUnavailable) {
				t.Fatalf("erro = %v, esperado ErrUnavailable", err)
			}
		})
	}
}

func TestDecodeDetailsGroupsAndPreservesPageOrder(t *testing.T) {
	otherUnit := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-cccccccccccc")
	missing := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-dddddddddddd")
	themeA := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-777777777777")
	themeB := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-888888888888")
	availabilityID := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-555555555555")

	body := resultsJSON(t,
		detailsRow(professorA, "Maria Silva", unit, "Departamento de Informática", organization, "UTFPR", areaA, "Engenharia de Software", "exatas/comp/eng"),
		detailsRow(professorA, "Maria Silva", unit, "Departamento de Informática", organization, "UTFPR", areaB, "Ciência da Computação", "exatas/comp"),
		detailsRow(professorA, "Maria Silva", otherUnit, "Campus Curitiba", organization, "UTFPR", areaA, "Engenharia de Software", "exatas/comp/eng"),
		sparqlRow{
			"professor":         uriBinding(entityIRI(entityProfessor, professorA)),
			"name":              literalBinding("Maria Silva"),
			"theme":             uriBinding(entityIRI(entityTccTheme, themeA)),
			"themeTitle":        literalBinding("Busca semântica"),
			"themeDescription":  literalBinding("Pesquisa"),
			"themeActive":       typedBinding("true", xsdBoolean),
			"availabilityTheme": uriBinding(entityIRI(entityTccTheme, themeA)),
		},
		sparqlRow{
			"professor":   uriBinding(entityIRI(entityProfessor, professorA)),
			"name":        literalBinding("Maria Silva"),
			"theme":       uriBinding(entityIRI(entityTccTheme, themeA)),
			"themeTitle":  literalBinding("Busca semântica"),
			"themeActive": typedBinding("true", xsdBoolean),
		},
		sparqlRow{
			"professor":         uriBinding(entityIRI(entityProfessor, professorA)),
			"name":              literalBinding("Maria Silva"),
			"theme":             uriBinding(entityIRI(entityTccTheme, themeB)),
			"themeTitle":        literalBinding("Tema inativo"),
			"themeActive":       typedBinding("false", xsdBoolean),
			"availabilityTheme": uriBinding(entityIRI(entityTccTheme, themeB)),
		},
		sparqlRow{
			"professor":    uriBinding(entityIRI(entityProfessor, professorA)),
			"name":         literalBinding("Maria Silva"),
			"availability": uriBinding(entityIRI(entityAvailability, availabilityID)),
			"term":         uriBinding(entityIRI(entityAcademicTerm, term)),
			"available":    typedBinding("true", xsdBoolean),
			"maxStudents":  typedBinding("3", xsdInteger),
			"lattesURL":    literalBinding("http://lattes.cnpq.br/1234567890123456"),
			"start":        typedBinding("2026-08-03T00:00:00", xsdDate),
		},
		sparqlRow{
			"professor":   uriBinding(entityIRI(entityProfessor, professorB)),
			"name":        literalBinding("João da Silva"),
			"available":   typedBinding("false", xsdBoolean),
			"maxStudents": typedBinding("0", xsdInteger),
		},
		sparqlRow{
			"professor": uriBinding(entityIRI(entityProfessor, term)),
			"name":      literalBinding("Sem Registro"),
		},
	)

	order := []pageRow{
		{ID: professorB, Name: "João da Silva"},
		{ID: professorA, Name: "Maria Silva"},
		{ID: term, Name: "Sem Registro"},
		{ID: missing, Name: "Fora dos detalhes"},
	}

	items, err := decodeDetails(body, order)
	if err != nil {
		t.Fatalf("decodeDetails erro = %v", err)
	}
	if len(items) != 4 {
		t.Fatalf("len(items) = %d, esperado 4", len(items))
	}
	if items[0].ID != professorB || items[1].ID != professorA || items[2].ID != term || items[3].ID != missing {
		t.Fatalf("ordem da página não preservada: %+v", items)
	}

	maria := items[1]
	if maria.Name != "Maria Silva" {
		t.Fatalf("nome = %q", maria.Name)
	}
	if len(maria.Organizations) != 2 {
		t.Fatalf("organizações = %d, esperado 2 (sem repetição): %+v", len(maria.Organizations), maria.Organizations)
	}
	if maria.Organizations[0].ID != unit || maria.Organizations[0].Name != "Departamento de Informática" {
		t.Fatalf("primeira organização inesperada: %+v", maria.Organizations[0])
	}
	if maria.Organizations[0].InstitutionID != organization || maria.Organizations[0].InstitutionName != "UTFPR" {
		t.Fatalf("instituição inesperada: %+v", maria.Organizations[0])
	}
	if maria.Organizations[1].ID != otherUnit {
		t.Fatalf("segunda organização inesperada: %+v", maria.Organizations[1])
	}
	if len(maria.KnowledgeAreas) != 1 {
		t.Fatalf("áreas = %d, esperado 1 (só folha, sem ancestral): %+v", len(maria.KnowledgeAreas), maria.KnowledgeAreas)
	}
	if maria.KnowledgeAreas[0].ID != areaA || maria.KnowledgeAreas[0].Path != "exatas/comp/eng" {
		t.Fatalf("área folha inesperada: %+v", maria.KnowledgeAreas[0])
	}
	if len(maria.Themes) != 2 {
		t.Fatalf("temas = %d, esperado 2 (sem repetição): %+v", len(maria.Themes), maria.Themes)
	}
	if maria.Themes[0].ID != themeA || maria.Themes[0].Title != "Busca semântica" ||
		maria.Themes[0].Description != "Pesquisa" || !maria.Themes[0].Active {
		t.Fatalf("primeiro tema inesperado: %+v", maria.Themes[0])
	}
	if maria.Themes[1].ID != themeB || maria.Themes[1].Active {
		t.Fatalf("segundo tema inesperado: %+v", maria.Themes[1])
	}
	if maria.Available == nil || !*maria.Available {
		t.Fatalf("available = %v, esperado true", maria.Available)
	}
	if maria.MaxStudents == nil || *maria.MaxStudents != 3 {
		t.Fatalf("max_students = %v, esperado 3", maria.MaxStudents)
	}
	if maria.LattesURL != "http://lattes.cnpq.br/1234567890123456" {
		t.Fatalf("lattesURL = %q", maria.LattesURL)
	}

	joao := items[0]
	if joao.Available == nil || *joao.Available {
		t.Fatalf("available = %v, esperado false", joao.Available)
	}
	if joao.MaxStudents == nil || *joao.MaxStudents != 0 {
		t.Fatalf("max_students = %v, esperado 0", joao.MaxStudents)
	}
	if joao.LattesURL != "" || len(joao.Organizations) != 0 || len(joao.KnowledgeAreas) != 0 || len(joao.Themes) != 0 || len(joao.Publications) != 0 {
		t.Fatalf("campos opcionais deveriam estar vazios: %+v", joao)
	}

	semRegistro := items[2]
	if semRegistro.Available != nil || semRegistro.MaxStudents != nil {
		t.Fatalf("professor sem registro deveria ter available/max_students nulos: %+v", semRegistro)
	}

	fallback := items[3]
	if fallback.Name != "Fora dos detalhes" || fallback.Organizations == nil || fallback.KnowledgeAreas == nil || fallback.Themes == nil || fallback.Publications == nil {
		t.Fatalf("fallback da página inesperado: %+v", fallback)
	}
}

func TestDecodeDetailsGroupsPublications(t *testing.T) {
	publicationA := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-a00000000001")
	publicationB := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-a00000000002")

	body := resultsJSON(t,
		sparqlRow{
			"professor":           uriBinding(entityIRI(entityProfessor, professorA)),
			"name":                literalBinding("Maria Silva"),
			"publication":         uriBinding(entityIRI(entityPublication, publicationA)),
			"publicationTitle":    literalBinding("Dados abertos no setor público"),
			"publicationDetails":  literalBinding("Capítulo sobre transparência."),
			"publicationCategory": literalBinding("Capítulos de livros publicados"),
			"publicationYear":     typedBinding("2024", xsdInteger),
			"publicationDOI":      literalBinding("10.1000/bussola.1"),
		},
		// A mesma publicação aparece de novo no produto cartesiano com outra
		// linha de detalhe e não pode duplicar o item.
		sparqlRow{
			"professor":           uriBinding(entityIRI(entityProfessor, professorA)),
			"name":                literalBinding("Maria Silva"),
			"publication":         uriBinding(entityIRI(entityPublication, publicationA)),
			"publicationTitle":    literalBinding("Dados abertos no setor público"),
			"publicationDetails":  literalBinding("Capítulo sobre transparência."),
			"publicationCategory": literalBinding("Capítulos de livros publicados"),
			"publicationYear":     typedBinding("2024", xsdInteger),
			"publicationDOI":      literalBinding("10.1000/bussola.1"),
			"lattesURL":           literalBinding("http://lattes.cnpq.br/1234567890123456"),
		},
		sparqlRow{
			"professor":           uriBinding(entityIRI(entityProfessor, professorA)),
			"name":                literalBinding("Maria Silva"),
			"publication":         uriBinding(entityIRI(entityPublication, publicationB)),
			"publicationTitle":    literalBinding("Aprendizagem de máquina"),
			"publicationDetails":  literalBinding("Estudo aplicado."),
			"publicationCategory": literalBinding("Artigos completos publicados em periódicos"),
		},
		sparqlRow{
			"professor": uriBinding(entityIRI(entityProfessor, professorB)),
			"name":      literalBinding("João da Silva"),
		},
	)

	items, err := decodeDetails(body, []pageRow{
		{ID: professorA, Name: "Maria Silva"},
		{ID: professorB, Name: "João da Silva"},
	})
	if err != nil {
		t.Fatalf("decodeDetails erro = %v", err)
	}

	maria := items[0]
	if len(maria.Publications) != 2 {
		t.Fatalf("publicações = %d, esperado 2 sem repetição: %+v", len(maria.Publications), maria.Publications)
	}
	// Ordenação determinística por título.
	if maria.Publications[0].ID != publicationB || maria.Publications[0].Title != "Aprendizagem de máquina" {
		t.Fatalf("primeira publicação inesperada: %+v", maria.Publications[0])
	}
	if maria.Publications[0].Year != nil || maria.Publications[0].DOI != nil {
		t.Fatalf("ano/DOI deveriam ser nulos sem as triplas: %+v", maria.Publications[0])
	}
	if maria.Publications[0].Details != "Estudo aplicado." ||
		maria.Publications[0].Category != "Artigos completos publicados em periódicos" {
		t.Fatalf("detalhes da publicação inesperados: %+v", maria.Publications[0])
	}

	if maria.Publications[1].ID != publicationA ||
		maria.Publications[1].Title != "Dados abertos no setor público" ||
		maria.Publications[1].Details != "Capítulo sobre transparência." ||
		maria.Publications[1].Category != "Capítulos de livros publicados" {
		t.Fatalf("segunda publicação inesperada: %+v", maria.Publications[1])
	}
	if maria.Publications[1].Year == nil || *maria.Publications[1].Year != 2024 {
		t.Fatalf("ano = %v, esperado 2024", maria.Publications[1].Year)
	}
	if maria.Publications[1].DOI == nil || *maria.Publications[1].DOI != "10.1000/bussola.1" {
		t.Fatalf("DOI = %v, esperado 10.1000/bussola.1", maria.Publications[1].DOI)
	}

	if items[1].Publications == nil || len(items[1].Publications) != 0 {
		t.Fatalf("João deveria ter publicações vazias (não nulas): %+v", items[1].Publications)
	}
}

func TestDecodeDetailsAvailability(t *testing.T) {
	availabilityID := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-555555555555")
	themeA := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-777777777777")
	themeB := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-888888888888")

	body := resultsJSON(t,
		sparqlRow{
			"professor":         uriBinding(entityIRI(entityProfessor, professorA)),
			"name":              literalBinding("Maria Silva"),
			"availability":      uriBinding(entityIRI(entityAvailability, availabilityID)),
			"term":              uriBinding(entityIRI(entityAcademicTerm, term)),
			"available":         typedBinding("true", xsdBoolean),
			"availabilityTheme": uriBinding(entityIRI(entityTccTheme, themeA)),
		},
		sparqlRow{
			"professor":         uriBinding(entityIRI(entityProfessor, professorA)),
			"name":              literalBinding("Maria Silva"),
			"availability":      uriBinding(entityIRI(entityAvailability, availabilityID)),
			"term":              uriBinding(entityIRI(entityAcademicTerm, term)),
			"available":         typedBinding("true", xsdBoolean),
			"availabilityTheme": uriBinding(entityIRI(entityTccTheme, themeB)),
		},
		sparqlRow{
			"professor":         uriBinding(entityIRI(entityProfessor, professorA)),
			"name":              literalBinding("Maria Silva"),
			"availability":      uriBinding(entityIRI(entityAvailability, availabilityID)),
			"term":              uriBinding(entityIRI(entityAcademicTerm, term)),
			"available":         typedBinding("true", xsdBoolean),
			"availabilityTheme": uriBinding(entityIRI(entityTccTheme, themeA)),
		},
		sparqlRow{
			"professor": uriBinding(entityIRI(entityProfessor, professorB)),
			"name":      literalBinding("João da Silva"),
		},
	)

	items, err := decodeDetails(body, []pageRow{{ID: professorA, Name: "Maria Silva"}, {ID: professorB, Name: "João da Silva"}})
	if err != nil {
		t.Fatalf("decodeDetails erro = %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("len(items) = %d, esperado 2", len(items))
	}

	maria := items[0]
	if maria.Availability == nil {
		t.Fatal("availability de Maria nula, esperado objeto")
	}
	if maria.Availability.ID != availabilityID {
		t.Fatalf("availability.id = %s, esperado %s", maria.Availability.ID, availabilityID)
	}
	if maria.Availability.AcademicTermID != term {
		t.Fatalf("availability.academic_term_id = %s, esperado %s", maria.Availability.AcademicTermID, term)
	}
	if maria.Availability.Status != domain.AvailabilityStatusAvailable || !maria.Availability.Available {
		t.Fatalf("availability inesperada: %+v", maria.Availability)
	}
	if len(maria.Availability.ThemeIDs) != 2 {
		t.Fatalf("theme_ids = %v, esperado 2 temas sem repetição", maria.Availability.ThemeIDs)
	}
	byTheme := map[uuid.UUID]bool{}
	for _, themeID := range maria.Availability.ThemeIDs {
		byTheme[themeID] = true
	}
	if !byTheme[themeA] || !byTheme[themeB] {
		t.Fatalf("theme_ids = %v, esperado [%s %s]", maria.Availability.ThemeIDs, themeA, themeB)
	}
	if maria.Available == nil || !*maria.Available {
		t.Fatalf("available derivado = %v, esperado true", maria.Available)
	}

	if items[1].Availability != nil {
		t.Fatalf("availability de João = %+v, esperado nil sem registro", items[1].Availability)
	}
}

func TestDecodeDetailsAvailabilityUnavailable(t *testing.T) {
	availabilityID := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-555555555555")

	body := resultsJSON(t, sparqlRow{
		"professor":    uriBinding(entityIRI(entityProfessor, professorA)),
		"name":         literalBinding("Maria Silva"),
		"availability": uriBinding(entityIRI(entityAvailability, availabilityID)),
		"term":         uriBinding(entityIRI(entityAcademicTerm, term)),
		"available":    typedBinding("false", xsdBoolean),
	})

	items, err := decodeDetails(body, []pageRow{{ID: professorA, Name: "Maria Silva"}})
	if err != nil {
		t.Fatalf("decodeDetails erro = %v", err)
	}
	availability := items[0].Availability
	if availability == nil {
		t.Fatal("availability nula, esperado objeto")
	}
	if availability.Status != domain.AvailabilityStatusUnavailable || availability.Available {
		t.Fatalf("availability inesperada: %+v", availability)
	}
	if len(availability.ThemeIDs) != 0 {
		t.Fatalf("theme_ids = %v, esperado vazio", availability.ThemeIDs)
	}
}

func TestDecodeDetailsFiltersUnlinkedThemes(t *testing.T) {
	availabilityID := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-555555555555")
	themeA := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-777777777777")
	themeB := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-888888888888")

	body := resultsJSON(t,
		sparqlRow{
			"professor":   uriBinding(entityIRI(entityProfessor, professorA)),
			"name":        literalBinding("Maria Silva"),
			"theme":       uriBinding(entityIRI(entityTccTheme, themeA)),
			"themeTitle":  literalBinding("Tema ofertado"),
			"themeActive": typedBinding("true", xsdBoolean),
		},
		sparqlRow{
			"professor":   uriBinding(entityIRI(entityProfessor, professorA)),
			"name":        literalBinding("Maria Silva"),
			"theme":       uriBinding(entityIRI(entityTccTheme, themeB)),
			"themeTitle":  literalBinding("Tema fora da oferta"),
			"themeActive": typedBinding("true", xsdBoolean),
		},
		sparqlRow{
			"professor":         uriBinding(entityIRI(entityProfessor, professorA)),
			"name":              literalBinding("Maria Silva"),
			"availability":      uriBinding(entityIRI(entityAvailability, availabilityID)),
			"term":              uriBinding(entityIRI(entityAcademicTerm, term)),
			"available":         typedBinding("true", xsdBoolean),
			"availabilityTheme": uriBinding(entityIRI(entityTccTheme, themeA)),
		},
	)

	items, err := decodeDetails(body, []pageRow{{ID: professorA, Name: "Maria Silva"}})
	if err != nil {
		t.Fatalf("decodeDetails erro = %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len(items) = %d, esperado 1", len(items))
	}
	if len(items[0].Themes) != 1 || items[0].Themes[0].ID != themeA {
		t.Fatalf("temas = %+v, esperado só o vinculado ao availability", items[0].Themes)
	}
	if len(items[0].Availability.ThemeIDs) != 1 || items[0].Availability.ThemeIDs[0] != themeA {
		t.Fatalf("theme_ids = %v, esperado [%s]", items[0].Availability.ThemeIDs, themeA)
	}
}

func TestDecodeDetailsMaxStudentsSemAvailable(t *testing.T) {
	body := resultsJSON(t, sparqlRow{
		"professor":   uriBinding(entityIRI(entityProfessor, professorA)),
		"name":        literalBinding("Maria"),
		"maxStudents": typedBinding("5", xsdInteger),
	})

	items, err := decodeDetails(body, []pageRow{{ID: professorA, Name: "Maria"}})
	if err != nil {
		t.Fatalf("decodeDetails erro = %v", err)
	}
	if items[0].Available != nil || items[0].MaxStudents != nil {
		t.Fatalf("max_students deveria ser nulo sem disponibilidade: %+v", items[0])
	}
}

func TestDecodeDetailsMalformed(t *testing.T) {
	cases := []struct {
		name string
		body []byte
	}{
		{name: "JSON malformado", body: []byte(`[`)},
		{name: "professor ausente", body: resultsJSON(t, sparqlRow{"name": literalBinding("Maria")})},
		{name: "IRI de professor inválido", body: resultsJSON(t, sparqlRow{
			"professor": uriBinding("urn:bussola:organization:" + professorA.String()),
		})},
		{name: "disponibilidade inválida", body: resultsJSON(t, sparqlRow{
			"professor": uriBinding(entityIRI(entityProfessor, professorA)),
			"available": literalBinding("talvez"),
		})},
		{name: "maxStudents inválido", body: resultsJSON(t, sparqlRow{
			"professor":   uriBinding(entityIRI(entityProfessor, professorA)),
			"available":   typedBinding("true", xsdBoolean),
			"maxStudents": literalBinding("muitos"),
		})},
		{name: "organização inválida", body: resultsJSON(t, sparqlRow{
			"professor":    uriBinding(entityIRI(entityProfessor, professorA)),
			"organization": uriBinding("urn:bussola:knowledge-area:" + unit.String()),
		})},
		{name: "instituição inválida", body: resultsJSON(t, sparqlRow{
			"professor":    uriBinding(entityIRI(entityProfessor, professorA)),
			"organization": uriBinding(entityIRI(entityOrganizationalUnit, unit)),
			"institution":  uriBinding("urn:bussola:organizational-unit:" + organization.String()),
		})},
		{name: "área inválida", body: resultsJSON(t, sparqlRow{
			"professor": uriBinding(entityIRI(entityProfessor, professorA)),
			"area":      uriBinding("urn:bussola:professor:" + areaA.String()),
		})},
		{name: "tema inválido", body: resultsJSON(t, sparqlRow{
			"professor": uriBinding(entityIRI(entityProfessor, professorA)),
			"theme":     uriBinding("urn:bussola:professor:" + areaA.String()),
		})},
		{name: "disponibilidade inválida", body: resultsJSON(t, sparqlRow{
			"professor":    uriBinding(entityIRI(entityProfessor, professorA)),
			"availability": uriBinding("urn:bussola:professor:" + professorA.String()),
		})},
		{name: "período da disponibilidade inválido", body: resultsJSON(t, sparqlRow{
			"professor": uriBinding(entityIRI(entityProfessor, professorA)),
			"term":      uriBinding("urn:bussola:professor:" + professorA.String()),
		})},
		{name: "tema da disponibilidade inválido", body: resultsJSON(t, sparqlRow{
			"professor":         uriBinding(entityIRI(entityProfessor, professorA)),
			"availabilityTheme": uriBinding("urn:bussola:professor:" + areaA.String()),
		})},
		{name: "tema ativo inválido", body: resultsJSON(t, sparqlRow{
			"professor":   uriBinding(entityIRI(entityProfessor, professorA)),
			"theme":       uriBinding(entityIRI(entityTccTheme, areaA)),
			"themeTitle":  literalBinding("Tema"),
			"themeActive": literalBinding("talvez"),
		})},
		{name: "publicação inválida", body: resultsJSON(t, sparqlRow{
			"professor":   uriBinding(entityIRI(entityProfessor, professorA)),
			"publication": uriBinding("urn:bussola:professor:" + areaA.String()),
		})},
		{name: "ano da publicação inválido", body: resultsJSON(t, sparqlRow{
			"professor":       uriBinding(entityIRI(entityProfessor, professorA)),
			"publication":     uriBinding(entityIRI(entityPublication, areaA)),
			"publicationYear": literalBinding("há muito tempo"),
		})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := decodeDetails(tc.body, []pageRow{{ID: professorA, Name: "Maria"}}); !errors.Is(err, domain.ErrUnavailable) {
				t.Fatalf("erro = %v, esperado ErrUnavailable", err)
			}
		})
	}
}

func TestDecodeDetailsEmptyResponse(t *testing.T) {
	items, err := decodeDetails(resultsJSON(t), []pageRow{{ID: professorA, Name: "Maria"}})
	if err != nil {
		t.Fatalf("decodeDetails erro = %v", err)
	}
	if len(items) != 1 || items[0].ID != professorA || items[0].Name != "Maria" {
		t.Fatalf("fallback inesperado: %+v", items)
	}
	if len(items[0].Organizations) != 0 || len(items[0].KnowledgeAreas) != 0 || len(items[0].Themes) != 0 || len(items[0].Publications) != 0 {
		t.Fatalf("listas deveriam ser vazias: %+v", items[0])
	}
	if items[0].Publications == nil {
		t.Fatal("publications = nil, esperado []")
	}
}

func TestDecodeDetailsAbbreviation(t *testing.T) {
	row := detailsRow(professorA, "Maria Silva", unit, "Departamento de Informática", uuid.Nil, "", uuid.Nil, "", "")
	row["organizationAbbreviation"] = literalBinding("DAINF")

	items, err := decodeDetails(resultsJSON(t, row), []pageRow{{ID: professorA, Name: "Maria Silva"}})
	if err != nil {
		t.Fatalf("decodeDetails erro = %v", err)
	}
	if len(items) != 1 || len(items[0].Organizations) != 1 {
		t.Fatalf("detalhes inesperados: %+v", items)
	}
	if got := items[0].Organizations[0].Abbreviation; got != "DAINF" {
		t.Fatalf("abreviação = %q, esperado DAINF", got)
	}

	without := detailsRow(professorA, "Maria Silva", unit, "Departamento de Informática", uuid.Nil, "", uuid.Nil, "", "")
	plain, err := decodeDetails(resultsJSON(t, without), []pageRow{{ID: professorA, Name: "Maria Silva"}})
	if err != nil {
		t.Fatalf("decodeDetails erro = %v", err)
	}
	if got := plain[0].Organizations[0].Abbreviation; got != "" {
		t.Fatalf("abreviação = %q, esperado vazio sem o binding", got)
	}
}

func TestDecodeDetailsKeepsOnlyLeafAreas(t *testing.T) {
	grandparent := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-444444444444")
	body := resultsJSON(t,
		sparqlRow{
			"professor": uriBinding(entityIRI(entityProfessor, professorA)),
			"name":      literalBinding("Maria Silva"),
			"area":      uriBinding(entityIRI(entityKnowledgeArea, grandparent)),
			"areaName":  literalBinding("Exatas"),
			"areaPath":  literalBinding("exatas"),
		},
		sparqlRow{
			"professor": uriBinding(entityIRI(entityProfessor, professorA)),
			"name":      literalBinding("Maria Silva"),
			"area":      uriBinding(entityIRI(entityKnowledgeArea, areaB)),
			"areaName":  literalBinding("Computação"),
			"areaPath":  literalBinding("exatas/comp"),
		},
		sparqlRow{
			"professor": uriBinding(entityIRI(entityProfessor, professorA)),
			"name":      literalBinding("Maria Silva"),
			"area":      uriBinding(entityIRI(entityKnowledgeArea, areaA)),
			"areaName":  literalBinding("Engenharia de Software"),
			"areaPath":  literalBinding("exatas/comp/eng"),
		},
	)

	items, err := decodeDetails(body, []pageRow{{ID: professorA, Name: "Maria Silva"}})
	if err != nil {
		t.Fatalf("decodeDetails erro = %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len(items) = %d, esperado 1", len(items))
	}
	if len(items[0].KnowledgeAreas) != 1 || items[0].KnowledgeAreas[0].ID != areaA {
		t.Fatalf("áreas = %+v, esperado só a folha areaA", items[0].KnowledgeAreas)
	}
}

func TestDecodeDetailsKeepsAreasWithoutPath(t *testing.T) {
	other := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-555555555555")
	body := resultsJSON(t,
		sparqlRow{
			"professor": uriBinding(entityIRI(entityProfessor, professorA)),
			"name":      literalBinding("Maria Silva"),
			"area":      uriBinding(entityIRI(entityKnowledgeArea, areaA)),
			"areaName":  literalBinding("Engenharia de Software"),
		},
		sparqlRow{
			"professor": uriBinding(entityIRI(entityProfessor, professorA)),
			"name":      literalBinding("Maria Silva"),
			"area":      uriBinding(entityIRI(entityKnowledgeArea, other)),
			"areaName":  literalBinding("Outra área"),
		},
	)

	items, err := decodeDetails(body, []pageRow{{ID: professorA, Name: "Maria Silva"}})
	if err != nil {
		t.Fatalf("decodeDetails erro = %v", err)
	}
	if len(items[0].KnowledgeAreas) != 2 {
		t.Fatalf("áreas sem path deveriam ser mantidas: %+v", items[0].KnowledgeAreas)
	}
}

func TestDecodeFilterEntitiesMalformed(t *testing.T) {
	filters := domain.Filters{KnowledgeAreas: []uuid.UUID{areaA}}

	if _, err := decodeFilterEntities(resultsJSON(t, sparqlRow{
		"label": literalBinding("Sem entidade"),
	}), filters); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("erro = %v, esperado ErrUnavailable", err)
	}

	if _, err := decodeFilterEntities(resultsJSON(t, sparqlRow{
		"entity": uriBinding("urn:bussola:professor:" + professorA.String()),
		"label":  literalBinding("Tipo errado"),
	}), filters); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("erro = %v, esperado ErrUnavailable", err)
	}
}

func TestDecodeFilterLinksMalformed(t *testing.T) {
	from := []string{entityKnowledgeArea}
	to := []string{entityKnowledgeArea}

	if _, err := decodeFilterLinks(resultsJSON(t, sparqlRow{
		"selectedArea": uriBinding(entityIRI(entityKnowledgeArea, areaB)),
	}), "area", "selectedArea", domain.FilterLinkBroader, from, to); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("erro = %v, esperado ErrUnavailable", err)
	}

	if _, err := decodeFilterLinks(resultsJSON(t, sparqlRow{
		"area":         uriBinding(entityIRI(entityKnowledgeArea, areaA)),
		"selectedArea": uriBinding("urn:bussola:professor:" + professorA.String()),
	}), "area", "selectedArea", domain.FilterLinkBroader, from, to); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("erro = %v, esperado ErrUnavailable", err)
	}
}

func detailsRow(professor uuid.UUID, name string, organization uuid.UUID, organizationName string, institutionID uuid.UUID, institutionName string, area uuid.UUID, areaName, areaPath string) sparqlRow {
	row := sparqlRow{
		"professor": uriBinding(entityIRI(entityProfessor, professor)),
		"name":      literalBinding(name),
	}
	if organization != uuid.Nil {
		row["organization"] = uriBinding(entityIRI(entityOrganizationalUnit, organization))
	}
	if organizationName != "" {
		row["organizationName"] = literalBinding(organizationName)
	}
	if institutionID != uuid.Nil {
		row["institution"] = uriBinding(entityIRI(entityOrganization, institutionID))
	}
	if institutionName != "" {
		row["institutionName"] = literalBinding(institutionName)
	}
	if area != uuid.Nil {
		row["area"] = uriBinding(entityIRI(entityKnowledgeArea, area))
	}
	if areaName != "" {
		row["areaName"] = literalBinding(areaName)
	}
	if areaPath != "" {
		row["areaPath"] = literalBinding(areaPath)
	}
	return row
}

func resultsJSON(t *testing.T, rows ...sparqlRow) []byte {
	t.Helper()
	payload := map[string]any{
		"head": map[string]any{"vars": []string{}},
		"results": map[string]any{
			"bindings": rows,
		},
	}
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal da resposta SPARQL: %v", err)
	}
	return data
}

func uriBinding(value string) sparqlBinding {
	return sparqlBinding{Type: "uri", Value: value}
}

func literalBinding(value string) sparqlBinding {
	return sparqlBinding{Type: "literal", Value: value}
}

func typedBinding(value, datatype string) sparqlBinding {
	return sparqlBinding{Type: "literal", Value: value, Datatype: datatype}
}
