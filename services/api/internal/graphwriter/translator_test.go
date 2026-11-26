package graphwriter

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

const translatorTestGraph = "urn:bussola:test-search"

var (
	translatorTestTime = time.Date(2026, time.November, 8, 12, 34, 56, 0, time.UTC)

	translatorOrgID          = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000001")
	translatorUnitID         = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-aaaaaaaaaaaa")
	translatorParentUnitID   = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb")
	translatorTermID         = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-444444444444")
	translatorProfessorID    = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60")
	translatorAvailabilityID = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-dddddddddd01")
	translatorThemeID        = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-666666666666")
	translatorAreaID         = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-111111111111")
	translatorParentAreaID   = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-222222222222")
	translatorCurriculumID   = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-777777777777")
	translatorArticleID      = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-333333333301")
	translatorBookID         = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-333333333302")
	translatorChapterID      = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-333333333303")
)

func organizationCreatedEvent(t *testing.T) graph_events.Event {
	t.Helper()
	return mustEvent(graph_events.NewOrganizationEvent(
		graph_events.OrganizationCreated,
		graph_events.OrganizationData{
			ID:        translatorOrgID,
			Kind:      "university",
			Name:      "Universidade Tecnológica Federal do Paraná",
			Acronym:   "UTFPR",
			UpdatedAt: translatorTestTime,
		},
		translatorTestTime,
	))
}

func deletedAt(t *testing.T) *time.Time {
	t.Helper()
	value := translatorTestTime.Add(time.Hour)
	return &value
}

func mustEvent(event graph_events.Event, err error) graph_events.Event {
	if err != nil {
		panic(err)
	}
	return event
}

func translateEvent(t *testing.T, event graph_events.Event) string {
	t.Helper()
	translator := NewSPARQLTranslator()
	update, err := translator.Translate(event, translatorTestGraph)
	if err != nil {
		t.Fatalf("Translate: %v", err)
	}
	again, err := translator.Translate(event, translatorTestGraph)
	if err != nil {
		t.Fatalf("Translate (segunda vez): %v", err)
	}
	if update != again {
		t.Fatalf("tradução não determinística:\n%s\n---\n%s", update, again)
	}
	return update
}

func requireContains(t *testing.T, update string, values ...string) {
	t.Helper()
	for _, value := range values {
		if !strings.Contains(update, value) {
			t.Fatalf("atualização não contém %q:\n%s", value, update)
		}
	}
}

func requireNotContains(t *testing.T, update string, values ...string) {
	t.Helper()
	for _, value := range values {
		if strings.Contains(update, value) {
			t.Fatalf("atualização não deveria conter %q:\n%s", value, update)
		}
	}
}

func professorIRI() string {
	return "<urn:bussola:professor:" + translatorProfessorID.String() + ">"
}

func publicationIRI(id uuid.UUID) string {
	return "<urn:bussola:publication:" + id.String() + ">"
}

func TestSPARQLTranslatorOrganizationUpsertIsIdempotent(t *testing.T) {
	event := organizationCreatedEvent(t)

	first := translateEvent(t, event)
	second := translateEvent(t, event)
	if first != second {
		t.Fatalf("traduções diferentes para o mesmo evento:\n%s\n---\n%s", first, second)
	}

	iri := "<urn:bussola:organization:" + translatorOrgID.String() + ">"
	requireContains(t, first,
		"DELETE WHERE {\n    GRAPH <"+translatorTestGraph+"> {\n        "+iri+" ?p ?o .",
		"INSERT DATA {\n    GRAPH <"+translatorTestGraph+"> {",
		triple(iri, rdfType, foafOrganization),
		triple(iri, rdfsLabel, languageLiteral("Universidade Tecnológica Federal do Paraná", "pt-BR")),
		triple(iri, vivoAbbreviation, literal("UTFPR")),
		triple(iri, dctermsModified, `"2026-11-08T12:34:56Z"^^<http://www.w3.org/2001/XMLSchema#dateTime>`),
	)
	if strings.Count(first, "INSERT DATA") != 1 {
		t.Fatalf("INSERT DATA = %d; esperava 1:\n%s", strings.Count(first, "INSERT DATA"), first)
	}
}

func TestSPARQLTranslatorDeletedRemovesTriples(t *testing.T) {
	deleted := deletedAt(t)

	tests := []struct {
		name  string
		event graph_events.Event
		iri   string
		extra []string
	}{
		{
			name: "organization",
			event: mustEvent(graph_events.NewOrganizationEvent(
				graph_events.OrganizationDeleted,
				graph_events.OrganizationData{ID: translatorOrgID, UpdatedAt: translatorTestTime, DeletedAt: deleted},
				translatorTestTime,
			)),
			iri: "<urn:bussola:organization:" + translatorOrgID.String() + ">",
		},
		{
			name: "organizational unit",
			event: mustEvent(graph_events.NewOrganizationalUnitEvent(
				graph_events.OrganizationalUnitDeleted,
				graph_events.OrganizationalUnitData{
					ID: translatorUnitID, OrganizationID: translatorOrgID,
					UpdatedAt: translatorTestTime, DeletedAt: deleted,
				},
				translatorTestTime,
			)),
			iri: "<urn:bussola:organizational-unit:" + translatorUnitID.String() + ">",
		},
		{
			name: "academic term",
			event: mustEvent(graph_events.NewAcademicTermEvent(
				graph_events.AcademicTermDeleted,
				graph_events.AcademicTermData{
					ID: translatorTermID, OrganizationID: translatorOrgID,
					UpdatedAt: translatorTestTime, DeletedAt: deleted,
				},
				translatorTestTime,
			)),
			iri: "<urn:bussola:academic-term:" + translatorTermID.String() + ">",
			extra: []string{
				"<urn:bussola:academic-term:" + translatorTermID.String() + "> " + vivoStart + " ?node",
				"<urn:bussola:academic-term:" + translatorTermID.String() + "> " + vivoEnd + " ?node",
			},
		},
		{
			name: "professor",
			event: mustEvent(graph_events.NewProfessorEvent(
				graph_events.ProfessorDeleted,
				graph_events.ProfessorData{
					ID: translatorProfessorID, OrganizationalUnitID: translatorUnitID,
					FullName: "Maria Silva", UpdatedAt: translatorTestTime, DeletedAt: deleted,
				},
				translatorTestTime,
			)),
			iri: professorIRI(),
		},
		{
			name: "tcc theme",
			event: mustEvent(graph_events.NewTccThemeEvent(
				graph_events.TccThemeDeleted,
				graph_events.TccThemeData{
					ID: translatorThemeID, ProfessorID: translatorProfessorID,
					Title: "Computação em nuvem", Active: true,
					UpdatedAt: translatorTestTime, DeletedAt: deleted,
				},
				translatorTestTime,
			)),
			iri: "<urn:bussola:tcc-theme:" + translatorThemeID.String() + ">",
			extra: []string{
				professorIRI() + " " + dctermsSubject + " <urn:bussola:tcc-theme:" + translatorThemeID.String() + "> .",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			update := translateEvent(t, test.event)
			requireContains(t, update, test.iri+" ?p ?o .")
			requireNotContains(t, update, "INSERT DATA")
			for _, extra := range test.extra {
				requireContains(t, update, extra)
			}
		})
	}
}

func TestSPARQLTranslatorOrganizationalUnitMapping(t *testing.T) {
	child := mustEvent(graph_events.NewOrganizationalUnitEvent(
		graph_events.OrganizationalUnitCreated,
		graph_events.OrganizationalUnitData{
			ID:             translatorUnitID,
			OrganizationID: translatorOrgID,
			ParentID:       &translatorParentUnitID,
			TypeName:       "Departamento",
			TypeLevel:      3,
			Name:           "Departamento de Informática",
			Acronym:        "DAINF",
			UpdatedAt:      translatorTestTime,
		},
		translatorTestTime,
	))
	iri := "<urn:bussola:organizational-unit:" + translatorUnitID.String() + ">"
	requireContains(t, translateEvent(t, child),
		triple(iri, rdfType, foafOrganization),
		triple(iri, rdfType, bussolaOrganizationalUnit),
		triple(iri, rdfsLabel, languageLiteral("Departamento de Informática", "pt-BR")),
		triple(iri, vivoAbbreviation, literal("DAINF")),
		triple(iri, bussolaOrganizationalUnitOf, "<urn:bussola:organizational-unit:"+translatorParentUnitID.String()+">"),
	)

	root := mustEvent(graph_events.NewOrganizationalUnitEvent(
		graph_events.OrganizationalUnitCreated,
		graph_events.OrganizationalUnitData{
			ID:             translatorUnitID,
			OrganizationID: translatorOrgID,
			Name:           "Campus Curitiba",
			UpdatedAt:      translatorTestTime,
		},
		translatorTestTime,
	))
	requireContains(t, translateEvent(t, root),
		triple(iri, bussolaOrganizationalUnitOf, "<urn:bussola:organization:"+translatorOrgID.String()+">"),
	)
	requireNotContains(t, translateEvent(t, root), vivoAbbreviation)
}

func TestSPARQLTranslatorAcademicTermMapping(t *testing.T) {
	event := mustEvent(graph_events.NewAcademicTermEvent(
		graph_events.AcademicTermCreated,
		graph_events.AcademicTermData{
			ID:             translatorTermID,
			OrganizationID: translatorOrgID,
			Name:           "2026.1",
			StartsOn:       time.Date(2026, time.March, 2, 0, 0, 0, 0, time.UTC),
			EndsOn:         time.Date(2026, time.July, 10, 0, 0, 0, 0, time.UTC),
			UpdatedAt:      translatorTestTime,
		},
		translatorTestTime,
	))
	iri := "<urn:bussola:academic-term:" + translatorTermID.String() + ">"
	update := translateEvent(t, event)

	requireContains(t, update,
		triple(iri, rdfType, vivoAcademicTerm),
		triple(iri, rdfsLabel, literal("2026.1")),
		triple(iri, bussolaAcademicTermIn, "<urn:bussola:organization:"+translatorOrgID.String()+">"),
		triple(iri, vivoStart, dateTimeNode(`"2026-03-02T00:00:00Z"^^<http://www.w3.org/2001/XMLSchema#dateTime>`)),
		triple(iri, vivoEnd, dateTimeNode(`"2026-07-10T00:00:00Z"^^<http://www.w3.org/2001/XMLSchema#dateTime>`)),
	)

	startCleanup := strings.Index(update, iri+" "+vivoStart+" ?node")
	subjectDelete := strings.Index(update, iri+" ?p ?o .\n    }\n}")
	if startCleanup < 0 || subjectDelete < 0 || startCleanup > subjectDelete {
		t.Fatalf("ordem das remoções inválida (start=%d, subject=%d):\n%s", startCleanup, subjectDelete, update)
	}
}

func TestSPARQLTranslatorProfessorUpsertPreservesOtherAggregates(t *testing.T) {
	event := mustEvent(graph_events.NewProfessorEvent(
		graph_events.ProfessorUpdated,
		graph_events.ProfessorData{
			ID:                   translatorProfessorID,
			OrganizationalUnitID: translatorUnitID,
			FullName:             "Maria Conceição Silva",
			UpdatedAt:            translatorTestTime,
		},
		translatorTestTime,
	))
	iri := professorIRI()
	update := translateEvent(t, event)

	requireContains(t, update,
		triple(iri, rdfType, vivoFacultyMember),
		triple(iri, foafName, literal("Maria Conceição Silva")),
		triple(iri, rdfsLabel, languageLiteral("Maria Conceição Silva", "pt-BR")),
		triple(iri, bussolaNormalizedName, literal("maria conceicao silva")),
		triple(iri, dctermsIdentifier, literal(translatorProfessorID.String())),
		triple(iri, bussolaFacultyMemberIn, "<urn:bussola:organizational-unit:"+translatorUnitID.String()+">"),
		"VALUES ?p {",
		bussolaFacultyMemberIn,
	)

	requireNotContains(t, update,
		"DELETE WHERE {\n    GRAPH <"+translatorTestGraph+"> {\n        "+iri+" ?p ?o .",
		bussolaHasKnowledgeArea,
	)
}

func TestSPARQLTranslatorAvailabilityMapping(t *testing.T) {
	event := mustEvent(graph_events.NewProfessorAvailabilityEvent(
		graph_events.ProfessorAvailabilityUpdated,
		graph_events.ProfessorAvailabilityData{
			ID:             translatorAvailabilityID,
			ProfessorID:    translatorProfessorID,
			AcademicTermID: translatorTermID,
			Status:         "available",
			ThemeIDs:       []uuid.UUID{translatorThemeID},
			UpdatedAt:      translatorTestTime,
		},
		translatorTestTime,
	))
	iri := "<urn:bussola:availability:" + translatorAvailabilityID.String() + ">"
	update := translateEvent(t, event)

	requireContains(t, update,
		triple(iri, rdfType, bussolaAdvisingAvailability),
		triple(iri, vivoRelates, professorIRI()),
		triple(iri, bussolaForAcademicTerm, "<urn:bussola:academic-term:"+translatorTermID.String()+">"),
		triple(iri, bussolaIsAvailable, booleanLiteral(true)),
		triple(iri, dctermsSubject, "<urn:bussola:tcc-theme:"+translatorThemeID.String()+">"),
		triple(professorIRI(), vivoRelatedBy, iri),
		triple(iri, dctermsModified, `"2026-11-08T12:34:56Z"^^<http://www.w3.org/2001/XMLSchema#dateTime>`),
	)
}

func TestSPARQLTranslatorLattesCurriculumMapping(t *testing.T) {
	event := mustEvent(graph_events.NewProfessorLattesCurriculumEvent(
		graph_events.ProfessorLattesCurriculumUpserted,
		graph_events.ProfessorLattesCurriculumData{
			ProfessorID:  translatorProfessorID,
			CurriculumID: translatorCurriculumID,
			Areas: []graph_events.KnowledgeAreaData{
				{
					ID: translatorParentAreaID, Name: "Ciência da Computação",
					Normalized: "ciencia-da-computacao",
					Path:       "ciencia-da-computacao",
					Level:      1,
				},
				{
					ID: translatorAreaID, Name: "Engenharia de Software",
					Normalized: "engenharia-de-software",
					Path:       "ciencia-da-computacao/engenharia-de-software",
					Level:      2, ParentID: &translatorParentAreaID,
				},
			},
			UpdatedAt: translatorTestTime,
		},
		translatorTestTime,
	))
	update := translateEvent(t, event)

	parentIRI := "<urn:bussola:knowledge-area:" + translatorParentAreaID.String() + ">"
	areaIRI := "<urn:bussola:knowledge-area:" + translatorAreaID.String() + ">"
	requireContains(t, update,
		triple(parentIRI, rdfType, skosConcept),
		triple(parentIRI, rdfType, bussolaKnowledgeArea),
		triple(parentIRI, skosPrefLabel, languageLiteral("Ciência da Computação", "pt-BR")),
		triple(parentIRI, skosNotation, literal("ciencia-da-computacao")),
		triple(areaIRI, skosBroader, parentIRI),
		triple(areaIRI, skosNotation, literal("ciencia-da-computacao/engenharia-de-software")),
		triple(professorIRI(), bussolaHasKnowledgeArea, parentIRI),
		triple(professorIRI(), bussolaHasKnowledgeArea, areaIRI),
		"VALUES ?p { "+bussolaHasKnowledgeArea,
	)

	requireNotContains(t, update, "DELETE WHERE {\n    GRAPH <"+translatorTestGraph+"> {\n        "+professorIRI()+" ?p ?o .")
}

func TestSPARQLTranslatorPublicationsMapping(t *testing.T) {
	year := 2024
	doi := "https://doi.org/10.1016/j.entcs.2024.01.001"
	event := mustEvent(graph_events.NewProfessorPublicationsEvent(
		graph_events.ProfessorPublicationsUpserted,
		graph_events.ProfessorPublicationsData{
			ProfessorID: translatorProfessorID,
			Publications: []graph_events.ProfessorPublicationData{
				{
					ID:       translatorArticleID,
					Position: 0,
					Category: "Artigos completos publicados em periódicos",
					Title:    "Subclasses of Circular-Arc Bigraphs",
					Details:  "KOLBERG, FABRICIO SCHIAVON. ELECTRONIC NOTES IN THEORETICAL COMPUTER SCIENCE, v. 346, p. 497-509, 2024.",
					Year:     &year,
					DOI:      &doi,
				},
				{
					ID:       translatorBookID,
					Position: 1,
					Category: "Livros publicados/organizados ou edições",
					Title:    "Introdução à Teoria dos Grafos",
					Details:  "Editora UTFPR, 2023.",
				},
			},
			UpdatedAt: translatorTestTime,
		},
		translatorTestTime,
	))
	articleIRI := publicationIRI(translatorArticleID)
	bookIRI := publicationIRI(translatorBookID)
	update := translateEvent(t, event)

	requireContains(t, update,
		"DELETE WHERE {\n    GRAPH <"+translatorTestGraph+"> {\n        "+
			professorIRI()+" "+brcrisHasPublication+" ?pub .\n        "+
			"?pub "+rdfType+" "+biboDocument+" .\n        ?pub ?p ?o .",
		triple(articleIRI, rdfType, biboDocument),
		triple(articleIRI, rdfType, biboArticle),
		triple(articleIRI, rdfsLabel, languageLiteral("Subclasses of Circular-Arc Bigraphs", "pt-BR")),
		triple(articleIRI, skosDefinition, literal("KOLBERG, FABRICIO SCHIAVON. ELECTRONIC NOTES IN THEORETICAL COMPUTER SCIENCE, v. 346, p. 497-509, 2024.")),
		triple(articleIRI, bussolaCategory, literal("Artigos completos publicados em periódicos")),
		triple(articleIRI, bussolaYear, integerLiteral(2024)),
		triple(articleIRI, biboDOI, literal(doi)),
		triple(articleIRI, dctermsModified, `"2026-11-08T12:34:56Z"^^<http://www.w3.org/2001/XMLSchema#dateTime>`),
		triple(bookIRI, rdfType, biboDocument),
		triple(bookIRI, rdfType, biboBook),
		triple(bookIRI, rdfsLabel, languageLiteral("Introdução à Teoria dos Grafos", "pt-BR")),
		triple(bookIRI, bussolaCategory, literal("Livros publicados/organizados ou edições")),
		triple(professorIRI(), brcrisHasPublication, articleIRI),
		triple(professorIRI(), brcrisHasPublication, bookIRI),
	)

	// A publicação sem ano/DOI não emite os triplas opcionais.
	requireNotContains(t, update,
		bookIRI+" "+bussolaYear,
		bookIRI+" "+biboDOI,
	)
	// O DELETE nunca é global por tipo: exige a ligação do professor.
	requireNotContains(t, update, "?prof ", "?pub a ")

	deleteIndex := strings.Index(update, "DELETE WHERE")
	firstInsertIndex := strings.Index(update, "INSERT DATA")
	if deleteIndex < 0 || firstInsertIndex < 0 || deleteIndex > firstInsertIndex {
		t.Fatalf("DELETE deveria vir antes do INSERT (delete=%d, insert=%d):\n%s", deleteIndex, firstInsertIndex, update)
	}
	if strings.Count(update, "DELETE WHERE") != 1 {
		t.Fatalf("DELETE WHERE = %d; esperava 1:\n%s", strings.Count(update, "DELETE WHERE"), update)
	}
	if strings.Count(update, "INSERT DATA") != 2 {
		t.Fatalf("INSERT DATA = %d; esperava 2:\n%s", strings.Count(update, "INSERT DATA"), update)
	}
}

func TestSPARQLTranslatorPublicationsFallbackAndChapter(t *testing.T) {
	event := mustEvent(graph_events.NewProfessorPublicationsEvent(
		graph_events.ProfessorPublicationsUpserted,
		graph_events.ProfessorPublicationsData{
			ProfessorID: translatorProfessorID,
			Publications: []graph_events.ProfessorPublicationData{
				{
					ID:       translatorChapterID,
					Position: 0,
					Category: "Capítulos de livros publicados",
					Title:    "Grafos e Algoritmos",
					Details:  "In: Livro de Computação. Curitiba: UTFPR, 2022.",
				},
				{
					ID:       translatorBookID,
					Position: 1,
					Category: "Trabalhos completos publicados em anais de congressos",
					Title:    "Produção em anais",
					Details:  "Detalhes da produção.",
				},
			},
			UpdatedAt: translatorTestTime,
		},
		translatorTestTime,
	))
	chapterIRI := publicationIRI(translatorChapterID)
	fallbackIRI := publicationIRI(translatorBookID)
	update := translateEvent(t, event)

	requireContains(t, update,
		triple(chapterIRI, rdfType, biboDocument),
		triple(chapterIRI, rdfType, biboChapter),
		triple(chapterIRI, bussolaCategory, literal("Capítulos de livros publicados")),
		triple(fallbackIRI, rdfType, biboDocument),
		triple(fallbackIRI, bussolaCategory, literal("Trabalhos completos publicados em anais de congressos")),
	)
	requireNotContains(t, update,
		triple(fallbackIRI, rdfType, biboArticle),
		triple(fallbackIRI, rdfType, biboBook),
		triple(fallbackIRI, rdfType, biboChapter),
		chapterIRI+" "+bussolaYear,
		chapterIRI+" "+biboDOI,
	)
}

func TestSPARQLTranslatorPublicationsFiltersNonGraphCategories(t *testing.T) {
	disallowedID := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-333333333304")
	event := mustEvent(graph_events.NewProfessorPublicationsEvent(
		graph_events.ProfessorPublicationsUpserted,
		graph_events.ProfessorPublicationsData{
			ProfessorID: translatorProfessorID,
			Publications: []graph_events.ProfessorPublicationData{
				{
					ID:       translatorArticleID,
					Position: 0,
					Category: "Artigos completos publicados em periódicos",
					Title:    "Artigo elegível",
					Details:  "Detalhes do artigo.",
				},
				{
					ID:       disallowedID,
					Position: 1,
					Category: "Resumos expandidos publicados em anais de congressos",
					Title:    "Resumo inelegível",
					Details:  "Detalhes do resumo.",
				},
			},
			UpdatedAt: translatorTestTime,
		},
		translatorTestTime,
	))
	update := translateEvent(t, event)

	requireContains(t, update,
		triple(publicationIRI(translatorArticleID), bussolaCategory, literal("Artigos completos publicados em periódicos")),
		triple(professorIRI(), brcrisHasPublication, publicationIRI(translatorArticleID)),
	)
	requireNotContains(t, update,
		"Resumos expandidos publicados em anais de congressos",
		publicationIRI(disallowedID),
	)
}

func TestSPARQLTranslatorTccThemeMapping(t *testing.T) {
	event := mustEvent(graph_events.NewTccThemeEvent(
		graph_events.TccThemeCreated,
		graph_events.TccThemeData{
			ID:          translatorThemeID,
			ProfessorID: translatorProfessorID,
			Title:       "Computação em nuvem",
			Description: "Estudo de ambientes de nuvem",
			Active:      true,
			UpdatedAt:   translatorTestTime,
		},
		translatorTestTime,
	))
	iri := "<urn:bussola:tcc-theme:" + translatorThemeID.String() + ">"
	update := translateEvent(t, event)

	requireContains(t, update,
		triple(iri, rdfType, bussolaTccTheme),
		triple(iri, rdfType, skosConcept),
		triple(iri, skosPrefLabel, languageLiteral("Computação em nuvem", "pt-BR")),
		triple(iri, skosDefinition, languageLiteral("Estudo de ambientes de nuvem", "pt-BR")),
		triple(iri, bussolaIsActive, booleanLiteral(true)),
		triple(professorIRI(), dctermsSubject, iri),
	)
}

func TestSPARQLTranslatorCourseMapping(t *testing.T) {
	courseID := uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-cccccccccccc")
	event := mustEvent(graph_events.NewCourseEvent(
		graph_events.CourseCreated,
		graph_events.CourseData{
			ID:                   courseID,
			OrganizationalUnitID: translatorUnitID,
			Name:                 "Engenharia de Computação",
			Acronym:              "EC",
			DegreeLevel:          "UNDERGRADUATE",
			Active:               true,
			UpdatedAt:            translatorTestTime,
		},
		translatorTestTime,
	))
	iri := "<urn:bussola:course:" + courseID.String() + ">"
	update := translateEvent(t, event)

	requireContains(t, update,
		triple(iri, rdfType, vivoCourse),
		triple(iri, rdfsLabel, languageLiteral("Engenharia de Computação", "pt-BR")),
		triple(iri, brcrisDegreeLevel, literal("UNDERGRADUATE")),
		triple(iri, bussolaCourseOf, "<urn:bussola:organizational-unit:"+translatorUnitID.String()+">"),
		triple(iri, vivoAbbreviation, literal("EC")),
		triple(iri, bussolaIsActive, booleanLiteral(true)),
	)
}

func TestSPARQLTranslatorOrganizationalUnitTypeHasNoTriples(t *testing.T) {
	deleted := deletedAt(t)
	event := mustEvent(graph_events.NewOrganizationalUnitTypeEvent(
		graph_events.OrganizationalUnitTypeDeleted,
		graph_events.OrganizationalUnitTypeData{
			ID:        uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-999999999999"),
			Name:      "Departamento",
			Level:     2,
			UpdatedAt: translatorTestTime,
			DeletedAt: deleted,
		},
		translatorTestTime,
	))
	if update := translateEvent(t, event); update != "" {
		t.Fatalf("update = %q; esperava vazio", update)
	}
}

func TestSPARQLTranslatorUnknownAggregate(t *testing.T) {
	event := organizationCreatedEvent(t)
	event.AggregateType = "unknown"

	if _, err := NewSPARQLTranslator().Translate(event, translatorTestGraph); err == nil {
		t.Fatal("esperava erro para agregado sem tradutor")
	}
}

func TestSPARQLTranslatorRejectsInvalidGraph(t *testing.T) {
	event := organizationCreatedEvent(t)
	if _, err := NewSPARQLTranslator().Translate(event, "http://example.com/graph"); err == nil {
		t.Fatal("esperava erro para grafo fora de urn:bussola:")
	}
}

func TestSPARQLTranslatorEscapesLiterals(t *testing.T) {
	event := mustEvent(graph_events.NewOrganizationEvent(
		graph_events.OrganizationCreated,
		graph_events.OrganizationData{
			ID:        translatorOrgID,
			Name:      "Instituto \"de\" Pesquisa\\Linha\nNova",
			UpdatedAt: translatorTestTime,
		},
		translatorTestTime,
	))
	update := translateEvent(t, event)
	requireContains(t, update, `"Instituto \"de\" Pesquisa\\Linha\nNova"@pt-BR`)
}
