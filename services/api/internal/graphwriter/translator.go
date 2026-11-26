package graphwriter

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

type Translator interface {
	Translate(event graph_events.Event, graph string) (string, error)
}

type SPARQLTranslator struct{}

var _ Translator = SPARQLTranslator{}

func NewSPARQLTranslator() SPARQLTranslator {
	return SPARQLTranslator{}
}

const (
	entityProfessor          = "professor"
	entityOrganization       = "organization"
	entityOrganizationalUnit = "organizational-unit"
	entityKnowledgeArea      = "knowledge-area"
	entityAcademicTerm       = "academic-term"
	entityAvailability       = "availability"
	entityTccTheme           = "tcc-theme"
	entityCourse             = "course"
	entityPublication        = "publication"
)

const (
	rdfType = "<http://www.w3.org/1999/02/22-rdf-syntax-ns#type>"

	rdfsLabel = "<http://www.w3.org/2000/01/rdf-schema#label>"

	foafOrganization = "<http://xmlns.com/foaf/0.1/Organization>"
	foafName         = "<http://xmlns.com/foaf/0.1/name>"

	vivoFacultyMember = "<http://vivoweb.org/ontology/core#FacultyMember>"
	vivoAcademicTerm  = "<http://vivoweb.org/ontology/core#AcademicTerm>"
	vivoCourse        = "<http://vivoweb.org/ontology/core#Course>"
	vivoDateTimeValue = "<http://vivoweb.org/ontology/core#DateTimeValue>"
	vivoDateTime      = "<http://vivoweb.org/ontology/core#dateTime>"
	vivoStart         = "<http://vivoweb.org/ontology/core#start>"
	vivoEnd           = "<http://vivoweb.org/ontology/core#end>"
	vivoRelates       = "<http://vivoweb.org/ontology/core#relates>"
	vivoRelatedBy     = "<http://vivoweb.org/ontology/core#relatedBy>"
	vivoAbbreviation  = "<http://vivoweb.org/ontology/core#abbreviation>"

	skosConcept    = "<http://www.w3.org/2004/02/skos/core#Concept>"
	skosPrefLabel  = "<http://www.w3.org/2004/02/skos/core#prefLabel>"
	skosNotation   = "<http://www.w3.org/2004/02/skos/core#notation>"
	skosBroader    = "<http://www.w3.org/2004/02/skos/core#broader>"
	skosDefinition = "<http://www.w3.org/2004/02/skos/core#definition>"

	dctermsIdentifier = "<http://purl.org/dc/terms/identifier>"
	dctermsModified   = "<http://purl.org/dc/terms/modified>"

	dctermsSubject = "<http://purl.org/dc/terms/subject>"

	bussolaNormalizedName       = "<https://bussola.utfpr.edu.br/ontology/normalizedName>"
	bussolaFacultyMemberIn      = "<https://bussola.utfpr.edu.br/ontology/facultyMemberIn>"
	bussolaOrganizationalUnit   = "<https://bussola.utfpr.edu.br/ontology/OrganizationalUnit>"
	bussolaOrganizationalUnitOf = "<https://bussola.utfpr.edu.br/ontology/organizationalUnitOf>"
	bussolaAcademicTermIn       = "<https://bussola.utfpr.edu.br/ontology/academicTermIn>"
	bussolaAdvisingAvailability = "<https://bussola.utfpr.edu.br/ontology/AdvisingAvailability>"
	bussolaForAcademicTerm      = "<https://bussola.utfpr.edu.br/ontology/forAcademicTerm>"
	bussolaIsAvailable          = "<https://bussola.utfpr.edu.br/ontology/isAvailable>"
	bussolaMaxStudents          = "<https://bussola.utfpr.edu.br/ontology/maxStudents>"
	bussolaKnowledgeArea        = "<https://bussola.utfpr.edu.br/ontology/KnowledgeArea>"
	bussolaHasKnowledgeArea     = "<https://bussola.utfpr.edu.br/ontology/hasKnowledgeArea>"
	bussolaTccTheme             = "<https://bussola.utfpr.edu.br/ontology/TccTheme>"
	bussolaIsActive             = "<https://bussola.utfpr.edu.br/ontology/isActive>"
	brcrisDegreeLevel           = "<https://brcris.ibict.br/ontology/degreeLevel>"
	bussolaCourseOf             = "<https://bussola.utfpr.edu.br/ontology/courseOf>"
	bussolaCategory             = "<https://bussola.utfpr.edu.br/ontology/category>"
	bussolaYear                 = "<https://bussola.utfpr.edu.br/ontology/year>"
	brcrisHasPublication        = "<https://brcris.ibict.br/ontology/hasPublication>"

	// No modelo semântico BrCris a publicação é um bibo:Document; as subclasses
	// abaixo refinam a tipagem conforme a categoria do Lattes.
	biboDocument = "<http://purl.org/ontology/bibo/Document>"
	biboArticle  = "<http://purl.org/ontology/bibo/Article>"
	biboBook     = "<http://purl.org/ontology/bibo/Book>"
	biboChapter  = "<http://purl.org/ontology/bibo/Chapter>"
	biboDOI      = "<http://purl.org/ontology/bibo/doi>"

	xsdDateTime = "<http://www.w3.org/2001/XMLSchema#dateTime>"
	xsdInteger  = "<http://www.w3.org/2001/XMLSchema#integer>"
	xsdBoolean  = "<http://www.w3.org/2001/XMLSchema#boolean>"
)

// publicationTypeByCategory mapeia as categorias do Lattes (strings exatas do
// HTML) para subclasses BIBO. Categorias não mapeadas usam bibo:Document puro.
var publicationTypeByCategory = map[string]string{
	"Artigos completos publicados em periódicos": biboArticle,
	"Livros publicados/organizados ou edições":   biboBook,
	"Capítulos de livros publicados":             biboChapter,
}

func (SPARQLTranslator) Translate(event graph_events.Event, graph string) (string, error) {
	if err := validateGraphIRI(graph); err != nil {
		return "", fmt.Errorf("graph-writer: grafo inválido: %w", err)
	}

	envelope, err := event.Envelope()
	if err != nil {
		return "", err
	}

	aggregateType := event.AggregateType
	if aggregateType == "" {
		aggregateType = envelope.Aggregate.Type
	}

	deleted := strings.HasSuffix(string(event.EventType), "Deleted")

	switch aggregateType {
	case graph_events.AggregateOrganization:
		data, err := decodeData[graph_events.OrganizationData](envelope.Data)
		if err != nil {
			return "", err
		}
		return translateOrganization(graph, data, deleted || data.DeletedAt != nil)

	case graph_events.AggregateOrganizationalUnit:
		data, err := decodeData[graph_events.OrganizationalUnitData](envelope.Data)
		if err != nil {
			return "", err
		}
		return translateOrganizationalUnit(graph, data, deleted || data.DeletedAt != nil)

	case graph_events.AggregateOrganizationalUnitType:

		return "", nil

	case graph_events.AggregateAcademicTerm:
		data, err := decodeData[graph_events.AcademicTermData](envelope.Data)
		if err != nil {
			return "", err
		}
		return translateAcademicTerm(graph, data, deleted || data.DeletedAt != nil)

	case graph_events.AggregateProfessor:
		data, err := decodeData[graph_events.ProfessorData](envelope.Data)
		if err != nil {
			return "", err
		}
		return translateProfessor(graph, data, deleted || data.DeletedAt != nil)

	case graph_events.AggregateProfessorAvailability:
		data, err := decodeData[graph_events.ProfessorAvailabilityData](envelope.Data)
		if err != nil {
			return "", err
		}
		return translateProfessorAvailability(graph, data, deleted || data.DeletedAt != nil)

	case graph_events.AggregateTccTheme:
		data, err := decodeData[graph_events.TccThemeData](envelope.Data)
		if err != nil {
			return "", err
		}
		return translateTccTheme(graph, data, deleted || data.DeletedAt != nil)

	case graph_events.AggregateCourse:
		data, err := decodeData[graph_events.CourseData](envelope.Data)
		if err != nil {
			return "", err
		}
		return translateCourse(graph, data, deleted || data.DeletedAt != nil)

	case graph_events.AggregateProfessorLattesCurriculum:
		data, err := decodeData[graph_events.ProfessorLattesCurriculumData](envelope.Data)
		if err != nil {
			return "", err
		}
		return translateProfessorLattesCurriculum(graph, data)

	case graph_events.AggregateProfessorPublication:
		data, err := decodeData[graph_events.ProfessorPublicationsData](envelope.Data)
		if err != nil {
			return "", err
		}
		return translateProfessorPublications(graph, data)

	default:
		return "", fmt.Errorf("graph-writer: agregado %q sem tradutor SPARQL", aggregateType)
	}
}

func translateOrganization(graph string, data graph_events.OrganizationData, deleted bool) (string, error) {
	if data.ID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: organization sem id")
	}
	iri := entityIRI(entityOrganization, data.ID)

	builder := newUpdateBuilder(graph)
	builder.deleteSubject(iri)
	if deleted {
		return builder.String(), nil
	}

	modified, err := dateTimeLiteral(data.UpdatedAt)
	if err != nil {
		return "", fmt.Errorf("graph-writer: organization %s: %w", data.ID, err)
	}

	triples := []string{
		triple(iri, rdfType, foafOrganization),
		triple(iri, rdfsLabel, languageLiteral(data.Name, "pt-BR")),
	}
	triples = append(triples, abbreviationTriples(iri, data.Acronym)...)
	triples = append(triples, triple(iri, dctermsModified, modified))
	builder.insert(triples)
	return builder.String(), nil
}

func translateOrganizationalUnit(graph string, data graph_events.OrganizationalUnitData, deleted bool) (string, error) {
	if data.ID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: organizational_unit sem id")
	}
	iri := entityIRI(entityOrganizationalUnit, data.ID)

	builder := newUpdateBuilder(graph)
	builder.deleteSubject(iri)
	if deleted {
		return builder.String(), nil
	}

	parent := data.OrganizationID
	if data.ParentID != nil {
		parent = *data.ParentID
	}
	if parent == uuid.Nil {
		return "", fmt.Errorf("graph-writer: organizational_unit %s sem organização/pai", data.ID)
	}

	modified, err := dateTimeLiteral(data.UpdatedAt)
	if err != nil {
		return "", fmt.Errorf("graph-writer: organizational_unit %s: %w", data.ID, err)
	}

	triples := []string{
		triple(iri, rdfType, foafOrganization),
		triple(iri, rdfType, bussolaOrganizationalUnit),
		triple(iri, rdfsLabel, languageLiteral(data.Name, "pt-BR")),
		triple(iri, bussolaOrganizationalUnitOf, parentIRI(data.ParentID, data.OrganizationID)),
	}
	triples = append(triples, abbreviationTriples(iri, data.Acronym)...)
	triples = append(triples, triple(iri, dctermsModified, modified))
	builder.insert(triples)
	return builder.String(), nil
}

func abbreviationTriples(iri, acronym string) []string {
	if acronym == "" {
		return nil
	}
	return []string{triple(iri, vivoAbbreviation, literal(acronym))}
}

func translateAcademicTerm(graph string, data graph_events.AcademicTermData, deleted bool) (string, error) {
	if data.ID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: academic_term sem id")
	}
	iri := entityIRI(entityAcademicTerm, data.ID)

	builder := newUpdateBuilder(graph)
	builder.deleteBlankNodes(iri, vivoStart)
	builder.deleteBlankNodes(iri, vivoEnd)
	builder.deleteSubject(iri)
	if deleted {
		return builder.String(), nil
	}
	if data.OrganizationID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: academic_term %s sem organização", data.ID)
	}

	modified, err := dateTimeLiteral(data.UpdatedAt)
	if err != nil {
		return "", fmt.Errorf("graph-writer: academic_term %s: %w", data.ID, err)
	}
	start, err := dateTimeLiteral(data.StartsOn)
	if err != nil {
		return "", fmt.Errorf("graph-writer: academic_term %s starts_on: %w", data.ID, err)
	}
	end, err := dateTimeLiteral(data.EndsOn)
	if err != nil {
		return "", fmt.Errorf("graph-writer: academic_term %s ends_on: %w", data.ID, err)
	}

	builder.insert([]string{
		triple(iri, rdfType, vivoAcademicTerm),
		triple(iri, rdfsLabel, literal(data.Name)),
		triple(iri, bussolaAcademicTermIn, entityIRI(entityOrganization, data.OrganizationID)),
		triple(iri, vivoStart, dateTimeNode(start)),
		triple(iri, vivoEnd, dateTimeNode(end)),
		triple(iri, dctermsModified, modified),
	})
	return builder.String(), nil
}

func translateProfessor(graph string, data graph_events.ProfessorData, deleted bool) (string, error) {
	if data.ID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: professor sem id")
	}
	iri := entityIRI(entityProfessor, data.ID)

	builder := newUpdateBuilder(graph)
	if deleted {
		builder.deleteSubject(iri)
		return builder.String(), nil
	}
	if data.OrganizationalUnitID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: professor %s sem unidade organizacional", data.ID)
	}

	modified, err := dateTimeLiteral(data.UpdatedAt)
	if err != nil {
		return "", fmt.Errorf("graph-writer: professor %s: %w", data.ID, err)
	}

	normalized := data.NormalizedName
	if normalized == "" {
		normalized = graph_events.NormalizePersonName(data.FullName)
	}

	builder.deletePredicates(iri, []string{
		rdfType,
		foafName,
		rdfsLabel,
		bussolaNormalizedName,
		dctermsIdentifier,
		bussolaFacultyMemberIn,
		dctermsModified,
	})
	builder.insert([]string{
		triple(iri, rdfType, vivoFacultyMember),
		triple(iri, foafName, literal(data.FullName)),
		triple(iri, rdfsLabel, languageLiteral(data.FullName, "pt-BR")),
		triple(iri, bussolaNormalizedName, literal(normalized)),
		triple(iri, dctermsIdentifier, literal(data.ID.String())),
		triple(iri, bussolaFacultyMemberIn, entityIRI(entityOrganizationalUnit, data.OrganizationalUnitID)),
		triple(iri, dctermsModified, modified),
	})
	return builder.String(), nil
}

func translateProfessorAvailability(graph string, data graph_events.ProfessorAvailabilityData, deleted bool) (string, error) {
	if data.ID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: professor_availability sem id")
	}
	if data.ProfessorID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: professor_availability %s sem professor", data.ID)
	}
	iri := entityIRI(entityAvailability, data.ID)
	professor := entityIRI(entityProfessor, data.ProfessorID)

	builder := newUpdateBuilder(graph)
	builder.deleteSubject(iri)
	if deleted {
		builder.deletePattern(professor + " " + vivoRelatedBy + " " + iri + " .")
		return builder.String(), nil
	}
	if data.AcademicTermID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: professor_availability %s sem academic_term", data.ID)
	}

	modified, err := dateTimeLiteral(data.UpdatedAt)
	if err != nil {
		return "", fmt.Errorf("graph-writer: professor_availability %s: %w", data.ID, err)
	}

	triples := []string{
		triple(iri, rdfType, bussolaAdvisingAvailability),
		triple(iri, vivoRelates, professor),
		triple(iri, bussolaForAcademicTerm, entityIRI(entityAcademicTerm, data.AcademicTermID)),
		triple(iri, bussolaIsAvailable, booleanLiteral(data.Status == "available")),
		triple(iri, dctermsModified, modified),
		triple(professor, vivoRelatedBy, iri),
	}
	for _, themeID := range data.ThemeIDs {
		if themeID == uuid.Nil {
			continue
		}
		triples = append(triples,
			triple(iri, dctermsSubject, entityIRI(entityTccTheme, themeID)),
		)
	}
	builder.insert(triples)
	return builder.String(), nil
}

func translateTccTheme(graph string, data graph_events.TccThemeData, deleted bool) (string, error) {
	if data.ID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: tcc_theme sem id")
	}
	if data.ProfessorID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: tcc_theme %s sem professor", data.ID)
	}
	iri := entityIRI(entityTccTheme, data.ID)
	professor := entityIRI(entityProfessor, data.ProfessorID)

	builder := newUpdateBuilder(graph)
	builder.deleteSubject(iri)
	if deleted {
		builder.deletePattern(professor + " " + dctermsSubject + " " + iri + " .")
		return builder.String(), nil
	}

	modified, err := dateTimeLiteral(data.UpdatedAt)
	if err != nil {
		return "", fmt.Errorf("graph-writer: tcc_theme %s: %w", data.ID, err)
	}

	triples := []string{
		triple(iri, rdfType, bussolaTccTheme),
		triple(iri, rdfType, skosConcept),
		triple(iri, rdfsLabel, languageLiteral(data.Title, "pt-BR")),
		triple(iri, skosPrefLabel, languageLiteral(data.Title, "pt-BR")),
		triple(iri, bussolaIsActive, booleanLiteral(data.Active)),
		triple(iri, dctermsModified, modified),
		triple(professor, dctermsSubject, iri),
	}
	if data.Description != "" {
		triples = append(triples,
			triple(iri, skosDefinition, languageLiteral(data.Description, "pt-BR")),
		)
	}
	builder.insert(triples)
	return builder.String(), nil
}

func translateCourse(graph string, data graph_events.CourseData, deleted bool) (string, error) {
	if data.ID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: course sem id")
	}
	iri := entityIRI(entityCourse, data.ID)

	builder := newUpdateBuilder(graph)
	builder.deleteSubject(iri)
	if deleted {
		return builder.String(), nil
	}
	if data.OrganizationalUnitID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: course %s sem unidade organizacional", data.ID)
	}

	modified, err := dateTimeLiteral(data.UpdatedAt)
	if err != nil {
		return "", fmt.Errorf("graph-writer: course %s: %w", data.ID, err)
	}

	triples := []string{
		triple(iri, rdfType, vivoCourse),
		triple(iri, rdfsLabel, languageLiteral(data.Name, "pt-BR")),
		triple(iri, brcrisDegreeLevel, literal(data.DegreeLevel)),
		triple(iri, bussolaCourseOf, entityIRI(entityOrganizationalUnit, data.OrganizationalUnitID)),
		triple(iri, bussolaIsActive, booleanLiteral(data.Active)),
		triple(iri, dctermsModified, modified),
	}
	triples = append(triples, abbreviationTriples(iri, data.Acronym)...)
	builder.insert(triples)
	return builder.String(), nil
}

func translateProfessorLattesCurriculum(graph string, data graph_events.ProfessorLattesCurriculumData) (string, error) {
	if data.ProfessorID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: professor_lattes_curriculum sem professor_id")
	}
	if data.CurriculumID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: professor_lattes_curriculum sem curriculum_id")
	}

	modified, err := dateTimeLiteral(data.UpdatedAt)
	if err != nil {
		return "", fmt.Errorf("graph-writer: professor_lattes_curriculum %s: %w", data.CurriculumID, err)
	}

	professor := entityIRI(entityProfessor, data.ProfessorID)
	builder := newUpdateBuilder(graph)
	builder.deletePredicates(professor, []string{
		bussolaHasKnowledgeArea,
		dctermsModified,
	})

	triples := []string{}
	seen := make(map[uuid.UUID]struct{}, len(data.Areas))
	for _, area := range data.Areas {
		if area.ID == uuid.Nil {
			return "", fmt.Errorf("graph-writer: professor_lattes_curriculum %s com área sem id", data.CurriculumID)
		}
		if _, duplicate := seen[area.ID]; duplicate {
			continue
		}
		seen[area.ID] = struct{}{}

		areaIRI := entityIRI(entityKnowledgeArea, area.ID)
		builder.deleteSubject(areaIRI)
		areaTriples := []string{
			triple(areaIRI, rdfType, skosConcept),
			triple(areaIRI, rdfType, bussolaKnowledgeArea),
			triple(areaIRI, skosPrefLabel, languageLiteral(area.Name, "pt-BR")),
			triple(areaIRI, skosNotation, literal(area.Path)),
			triple(areaIRI, dctermsModified, modified),
		}
		if area.ParentID != nil && *area.ParentID != uuid.Nil {
			areaTriples = append(areaTriples,
				triple(areaIRI, skosBroader, entityIRI(entityKnowledgeArea, *area.ParentID)),
			)
		}
		builder.insert(areaTriples)
		triples = append(triples, triple(professor, bussolaHasKnowledgeArea, areaIRI))
	}
	triples = append(triples, triple(professor, dctermsModified, modified))
	builder.insert(triples)
	return builder.String(), nil
}

func translateProfessorPublications(graph string, data graph_events.ProfessorPublicationsData) (string, error) {
	if data.ProfessorID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: professor_publication sem professor_id")
	}

	modified, err := dateTimeLiteral(data.UpdatedAt)
	if err != nil {
		return "", fmt.Errorf("graph-writer: professor_publication %s: %w", data.ProfessorID, err)
	}

	professor := entityIRI(entityProfessor, data.ProfessorID)
	builder := newUpdateBuilder(graph)

	// Remove as publicações do professor e a própria ligação, sem tocar em
	// outros bibo:Document do grafo (escopo por brcris:hasPublication).
	builder.deletePattern(professor + " " + brcrisHasPublication + " ?pub .\n" +
		"        ?pub " + rdfType + " " + biboDocument + " .\n" +
		"        ?pub ?p ?o .")

	seen := make(map[uuid.UUID]struct{}, len(data.Publications))
	for _, publication := range data.Publications {
		if publication.ID == uuid.Nil {
			return "", fmt.Errorf("graph-writer: professor_publication %s com publicação sem id", data.ProfessorID)
		}
		// Defesa em profundidade: eventos antigos do outbox podem conter
		// categorias fora do allowlist; o grafo mantém só as elegíveis.
		if !graph_events.IsGraphPublicationCategory(publication.Category) {
			continue
		}
		if _, duplicate := seen[publication.ID]; duplicate {
			continue
		}
		seen[publication.ID] = struct{}{}

		pubIRI := entityIRI(entityPublication, publication.ID)
		pubTriples := []string{
			triple(pubIRI, rdfType, biboDocument),
			triple(pubIRI, rdfsLabel, languageLiteral(publication.Title, "pt-BR")),
			triple(pubIRI, skosDefinition, literal(publication.Details)),
			triple(pubIRI, bussolaCategory, literal(publication.Category)),
		}
		if publicationType, ok := publicationTypeByCategory[publication.Category]; ok {
			pubTriples = append(pubTriples, triple(pubIRI, rdfType, publicationType))
		}
		if publication.Year != nil {
			pubTriples = append(pubTriples, triple(pubIRI, bussolaYear, integerLiteral(*publication.Year)))
		}
		if publication.DOI != nil {
			pubTriples = append(pubTriples, triple(pubIRI, biboDOI, literal(*publication.DOI)))
		}
		pubTriples = append(pubTriples,
			triple(pubIRI, dctermsModified, modified),
			triple(professor, brcrisHasPublication, pubIRI),
		)
		builder.insert(pubTriples)
	}

	return builder.String(), nil
}

func parentIRI(parentID *uuid.UUID, organizationID uuid.UUID) string {
	if parentID != nil && *parentID != uuid.Nil {
		return entityIRI(entityOrganizationalUnit, *parentID)
	}
	return entityIRI(entityOrganization, organizationID)
}

func entityIRI(entity string, id uuid.UUID) string {
	return "<" + graphIRIPrefix + entity + ":" + id.String() + ">"
}

type updateBuilder struct {
	graph string
	ops   []string
}

func newUpdateBuilder(graph string) *updateBuilder {
	return &updateBuilder{graph: graph}
}

func (b *updateBuilder) deleteSubject(iri string) {
	b.deletePattern(iri + " ?p ?o .")
}

func (b *updateBuilder) deletePattern(pattern string) {
	b.ops = append(b.ops, "DELETE WHERE {\n    GRAPH <"+b.graph+"> {\n        "+pattern+"\n    }\n}")
}

func (b *updateBuilder) deleteBlankNodes(iri, predicate string) {
	b.deletePattern(iri + " " + predicate + " ?node .\n        ?node ?p ?o .")
}

func (b *updateBuilder) deletePredicates(iri string, predicates []string) {
	if len(predicates) == 0 {
		return
	}
	values := make([]string, 0, len(predicates))
	for _, predicate := range predicates {
		values = append(values, predicate)
	}
	b.ops = append(b.ops, strings.Join([]string{
		"DELETE {",
		"    GRAPH <" + b.graph + "> {",
		"        " + iri + " ?p ?o .",
		"    }",
		"}",
		"WHERE {",
		"    VALUES ?p { " + strings.Join(values, " ") + " }",
		"    GRAPH <" + b.graph + "> {",
		"        " + iri + " ?p ?o .",
		"    }",
		"}",
	}, "\n"))
}

func (b *updateBuilder) insert(triples []string) {
	if len(triples) == 0 {
		return
	}
	var statement strings.Builder
	statement.WriteString("INSERT DATA {\n    GRAPH <")
	statement.WriteString(b.graph)
	statement.WriteString("> {\n")
	for _, value := range triples {
		statement.WriteString("        ")
		statement.WriteString(value)
		statement.WriteString("\n")
	}
	statement.WriteString("    }\n}")
	b.ops = append(b.ops, statement.String())
}

func (b *updateBuilder) String() string {
	return strings.Join(b.ops, " ;\n")
}

func triple(subject, predicate, object string) string {
	return subject + " " + predicate + " " + object + " ."
}

func dateTimeNode(value string) string {
	return "[ " + rdfType + " " + vivoDateTimeValue + " ; " + vivoDateTime + " " + value + " ]"
}

func dateTimeLiteral(value time.Time) (string, error) {
	if value.IsZero() {
		return "", fmt.Errorf("updated_at/data obrigatório")
	}
	return literal(value.UTC().Format(time.RFC3339Nano)) + "^^" + xsdDateTime, nil
}

func literal(value string) string {
	return `"` + escapeSPARQLLiteral(value) + `"`
}

func integerLiteral(value int) string {
	return `"` + strconv.Itoa(value) + `"^^` + xsdInteger
}

func booleanLiteral(value bool) string {
	return `"` + strconv.FormatBool(value) + `"^^` + xsdBoolean
}

func languageLiteral(value, language string) string {
	if language == "" {
		return literal(value)
	}
	return literal(value) + "@" + language
}

var sparqlLiteralEscaper = strings.NewReplacer(
	`\`, `\\`,
	`"`, `\"`,
	"\t", `\t`,
	"\b", `\b`,
	"\n", `\n`,
	"\r", `\r`,
	"\f", `\f`,
)

func escapeSPARQLLiteral(value string) string {
	return sparqlLiteralEscaper.Replace(value)
}

func decodeData[T any](raw json.RawMessage) (T, error) {
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return value, fmt.Errorf("graph-writer: decodificar data %T: %w", value, err)
	}
	return value, nil
}
