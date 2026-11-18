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

// Translator converte um evento de domínio em uma operação SPARQL Update
// idempotente para o grafo informado. Retornar uma string vazia significa que
// o evento não produz triplas (por exemplo, organizational_unit_type).
type Translator interface {
	Translate(event graph_events.Event, graph string) (string, error)
}

// SPARQLTranslator é o tradutor real de eventos para SPARQL Update.
//
// Cada upsert remove as triplas que o próprio agregado controla e reinsere o
// snapshot completo do evento. A remoção é escopada por predicado (e não por
// sujeito inteiro) quando mais de um agregado escreve no mesmo nó — caso do
// professor, que recebe facultyMemberIn do agregado professor, hasKnowledgeArea
// do currículo Lattes e lattesIdentifier/lattesURL da identidade Lattes. Assim,
// reaplicar um evento é idempotente sem apagar dados de outros agregados.
//
// Eventos Deleted removem todas as triplas do IRI do agregado. O worker
// processa os eventos em ordem de occurred_at (o claim já ordena por
// occurred_at, id), portanto eventos do mesmo aggregate_id são aplicados na
// mesma ordem em que ocorreram.
type SPARQLTranslator struct{}

var _ Translator = SPARQLTranslator{}

// NewSPARQLTranslator devolve o tradutor de produção. Ele não tem estado: toda
// a configuração vem do grafo passado em Translate.
func NewSPARQLTranslator() SPARQLTranslator {
	return SPARQLTranslator{}
}

// IRIs das entidades do grafo. Os valores coincidem com entityIRI em
// internal/search/graph/query.go; qualquer mudança aqui precisa ser refletida
// nas consultas de busca.
const (
	entityProfessor          = "professor"
	entityOrganization       = "organization"
	entityOrganizationalUnit = "organizational-unit"
	entityKnowledgeArea      = "knowledge-area"
	entityAcademicTerm       = "academic-term"
	entityAvailability       = "availability"
	entityTccTheme           = "tcc-theme"
)

// IRIs completos de classes, predicados e datatypes usados nas atualizações.
// Escrevemos os IRIs completos para que a atualização não dependa de um bloco
// de PREFIX e para deixar o mapeamento explícito.
const (
	rdfType = "<http://www.w3.org/1999/02/22-rdf-syntax-ns#type>"

	rdfsLabel = "<http://www.w3.org/2000/01/rdf-schema#label>"

	foafOrganization = "<http://xmlns.com/foaf/0.1/Organization>"
	foafName         = "<http://xmlns.com/foaf/0.1/name>"

	vivoFacultyMember = "<http://vivoweb.org/ontology/core#FacultyMember>"
	vivoAcademicTerm  = "<http://vivoweb.org/ontology/core#AcademicTerm>"
	vivoDateTimeValue = "<http://vivoweb.org/ontology/core#DateTimeValue>"
	vivoDateTime      = "<http://vivoweb.org/ontology/core#dateTime>"
	vivoStart         = "<http://vivoweb.org/ontology/core#start>"
	vivoEnd           = "<http://vivoweb.org/ontology/core#end>"
	vivoRelates       = "<http://vivoweb.org/ontology/core#relates>"
	vivoRelatedBy     = "<http://vivoweb.org/ontology/core#relatedBy>"

	skosConcept    = "<http://www.w3.org/2004/02/skos/core#Concept>"
	skosPrefLabel  = "<http://www.w3.org/2004/02/skos/core#prefLabel>"
	skosNotation   = "<http://www.w3.org/2004/02/skos/core#notation>"
	skosBroader    = "<http://www.w3.org/2004/02/skos/core#broader>"
	skosDefinition = "<http://www.w3.org/2004/02/skos/core#definition>"

	dctermsIdentifier = "<http://purl.org/dc/terms/identifier>"
	dctermsModified   = "<http://purl.org/dc/terms/modified>"
	// dctermsSubject é a ligação professor ↔ tema de TCC. A ontologia não
	// possui object property dedicada (decisão 7 do plano). Optamos pelo
	// predicado padrão dcterms:subject, cujo range natural é skos:Concept — e
	// bussola:TccTheme é subclasse de skos:Concept. Se bussola:hasTccTheme for
	// criada no futuro, a migração deve reescrever estas triplas.
	dctermsSubject = "<http://purl.org/dc/terms/subject>"

	brcrisLattesIdentifier = "<https://brcris.ibict.br/ontology/lattesIdentifier>"

	bussolaNormalizedName       = "<https://bussola.utfpr.edu.br/ontology/normalizedName>"
	bussolaFacultyMemberIn      = "<https://bussola.utfpr.edu.br/ontology/facultyMemberIn>"
	bussolaOrganizationalUnit   = "<https://bussola.utfpr.edu.br/ontology/OrganizationalUnit>"
	bussolaOrganizationalUnitOf = "<https://bussola.utfpr.edu.br/ontology/organizationalUnitOf>"
	bussolaAcademicYear         = "<https://bussola.utfpr.edu.br/ontology/academicYear>"
	bussolaTermNumber           = "<https://bussola.utfpr.edu.br/ontology/termNumber>"
	bussolaAcademicTermIn       = "<https://bussola.utfpr.edu.br/ontology/academicTermIn>"
	bussolaAdvisingAvailability = "<https://bussola.utfpr.edu.br/ontology/AdvisingAvailability>"
	bussolaForAcademicTerm      = "<https://bussola.utfpr.edu.br/ontology/forAcademicTerm>"
	bussolaIsAvailable          = "<https://bussola.utfpr.edu.br/ontology/isAvailable>"
	bussolaMaxStudents          = "<https://bussola.utfpr.edu.br/ontology/maxStudents>"
	bussolaKnowledgeArea        = "<https://bussola.utfpr.edu.br/ontology/KnowledgeArea>"
	bussolaHasKnowledgeArea     = "<https://bussola.utfpr.edu.br/ontology/hasKnowledgeArea>"
	bussolaTccTheme             = "<https://bussola.utfpr.edu.br/ontology/TccTheme>"
	bussolaIsActive             = "<https://bussola.utfpr.edu.br/ontology/isActive>"
	bussolaLattesURL            = "<https://bussola.utfpr.edu.br/ontology/lattesURL>"

	xsdDateTime = "<http://www.w3.org/2001/XMLSchema#dateTime>"
	xsdInteger  = "<http://www.w3.org/2001/XMLSchema#integer>"
	xsdBoolean  = "<http://www.w3.org/2001/XMLSchema#boolean>"
	xsdAnyURI   = "<http://www.w3.org/2001/XMLSchema#anyURI>"
)

// Translate escolhe o tradutor do agregado. Eventos do catálogo interno
// (organizational_unit_type) não produzem triplas e devolvem string vazia.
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
		// O tipo do catálogo é desnormalizado em organizational_unit
		// (type_name/type_level) e não tem IRI próprio no grafo.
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

	case graph_events.AggregateProfessorLattesIdentity:
		data, err := decodeData[graph_events.ProfessorLattesIdentityData](envelope.Data)
		if err != nil {
			return "", err
		}
		return translateProfessorLattesIdentity(graph, data)

	case graph_events.AggregateProfessorLattesCurriculum:
		data, err := decodeData[graph_events.ProfessorLattesCurriculumData](envelope.Data)
		if err != nil {
			return "", err
		}
		return translateProfessorLattesCurriculum(graph, data)

	default:
		return "", fmt.Errorf("graph-writer: agregado %q sem tradutor SPARQL", aggregateType)
	}
}

// translateOrganization: foaf:Organization + rdfs:label + dcterms:modified.
// A organização não recebe propriedades de outros agregados, então o upsert
// pode substituir todas as triplas do IRI.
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

	builder.insert([]string{
		triple(iri, rdfType, foafOrganization),
		triple(iri, rdfsLabel, languageLiteral(data.Name, "pt-BR")),
		triple(iri, dctermsModified, modified),
	})
	return builder.String(), nil
}

// translateOrganizationalUnit: foaf:Organization + bussola:OrganizationalUnit,
// ligada ao pai (parent_id) ou à organização raiz via
// bussola:organizationalUnitOf.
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

	builder.insert([]string{
		triple(iri, rdfType, foafOrganization),
		triple(iri, rdfType, bussolaOrganizationalUnit),
		triple(iri, rdfsLabel, languageLiteral(data.Name, "pt-BR")),
		triple(iri, bussolaOrganizationalUnitOf, parentIRI(data.ParentID, data.OrganizationID)),
		triple(iri, dctermsModified, modified),
	})
	return builder.String(), nil
}

// translateAcademicTerm: vivo:AcademicTerm com ano, número, organização e
// intervalo (vivo:start/vivo:end com nós brancos). Antes de remover o IRI, os
// nós brancos do intervalo são removidos para não deixar triplas órfãs entre
// reaplicações.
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
		triple(iri, bussolaAcademicYear, integerLiteral(data.Year)),
		triple(iri, bussolaTermNumber, integerLiteral(data.Term)),
		triple(iri, bussolaAcademicTermIn, entityIRI(entityOrganization, data.OrganizationID)),
		triple(iri, vivoStart, dateTimeNode(start)),
		triple(iri, vivoEnd, dateTimeNode(end)),
		triple(iri, dctermsModified, modified),
	})
	return builder.String(), nil
}

// translateProfessor atualiza apenas as triplas controladas pelo agregado
// professor. Identidade/currículo Lattes e disponibilidade escrevem no mesmo
// nó e não podem ser apagados por um ProfessorUpdated.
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

// translateProfessorAvailability cria o nó bussola:AdvisingAvailability, as
// propriedades lidas por query.go (forAcademicTerm/isAvailable/maxStudents) e
// a ligação inversa professor vivo:relatedBy disponibilidade. Notes fica
// apenas no Postgres, conforme o contrato do evento.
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

	modified, err := dateTimeLiteral(data.UpdatedAt)
	if err != nil {
		return "", fmt.Errorf("graph-writer: professor_availability %s: %w", data.ID, err)
	}

	triples := []string{
		triple(iri, rdfType, bussolaAdvisingAvailability),
		triple(iri, vivoRelates, professor),
		triple(iri, bussolaIsAvailable, booleanLiteral(data.Available)),
		triple(iri, bussolaMaxStudents, integerLiteral(data.MaxStudents)),
		triple(iri, dctermsModified, modified),
		triple(professor, vivoRelatedBy, iri),
	}
	if data.AcademicTermID != nil && *data.AcademicTermID != uuid.Nil {
		triples = append(triples,
			triple(iri, bussolaForAcademicTerm, entityIRI(entityAcademicTerm, *data.AcademicTermID)),
		)
	}
	builder.insert(triples)
	return builder.String(), nil
}

// translateTccTheme cria o tema como bussola:TccTheme/skos:Concept, grava
// isActive e dcterms:modified e liga o professor ao tema. A ligação usa
// dcterms:subject (ver comentário em dctermsSubject).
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

// translateProfessorLattesIdentity atualiza brcris:lattesIdentifier e
// bussola:lattesURL no nó do professor sem apagar o restante. O identificador
// de 16 dígitos é o formato atual do Lattes; o de 10 dígitos é o fallback
// quando o currículo ainda não trouxe o formato novo.
func translateProfessorLattesIdentity(graph string, data graph_events.ProfessorLattesIdentityData) (string, error) {
	if data.ProfessorID == uuid.Nil {
		return "", fmt.Errorf("graph-writer: professor_lattes_identity sem professor_id")
	}
	iri := entityIRI(entityProfessor, data.ProfessorID)

	lattesID := strings.TrimSpace(data.LattesID16)
	if lattesID == "" {
		lattesID = strings.TrimSpace(data.LattesID10)
	}

	modified, err := dateTimeLiteral(data.UpdatedAt)
	if err != nil {
		return "", fmt.Errorf("graph-writer: professor_lattes_identity %s: %w", data.ProfessorID, err)
	}

	builder := newUpdateBuilder(graph)
	builder.deletePredicates(iri, []string{
		brcrisLattesIdentifier,
		bussolaLattesURL,
		dctermsModified,
	})

	triples := []string{triple(iri, dctermsModified, modified)}
	if lattesID != "" {
		triples = append(triples, triple(iri, brcrisLattesIdentifier, literal(lattesID)))
	}
	if url := strings.TrimSpace(data.LattesURL); url != "" {
		triples = append(triples, triple(iri, bussolaLattesURL, anyURILiteral(url)))
	}
	builder.insert(triples)
	return builder.String(), nil
}

// translateProfessorLattesCurriculum materializa cada área do caminho como
// bussola:KnowledgeArea/skos:Concept (prefLabel, notation e broader) e
// substitui a lista de bussola:hasKnowledgeArea do professor pelo snapshot do
// currículo. Áreas compartilhadas por vários professores são reescritas de
// forma idempotente.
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

// parentIRI resolve o pai de uma unidade organizacional: parent_id quando
// presente, senão a organização raiz.
func parentIRI(parentID *uuid.UUID, organizationID uuid.UUID) string {
	if parentID != nil && *parentID != uuid.Nil {
		return entityIRI(entityOrganizationalUnit, *parentID)
	}
	return entityIRI(entityOrganization, organizationID)
}

// entityIRI monta o IRI canônico de uma entidade, idêntico ao de
// internal/search/graph/query.go.
func entityIRI(entity string, id uuid.UUID) string {
	return "<" + graphIRIPrefix + entity + ":" + id.String() + ">"
}

// updateBuilder acumula operações SPARQL Update em sequência. Todas as
// operações são idempotentes: aplicar a mesma string duas vezes produz o mesmo
// conjunto de triplas.
type updateBuilder struct {
	graph string
	ops   []string
}

func newUpdateBuilder(graph string) *updateBuilder {
	return &updateBuilder{graph: graph}
}

// deleteSubject remove todas as triplas do sujeito no grafo.
func (b *updateBuilder) deleteSubject(iri string) {
	b.deletePattern(iri + " ?p ?o .")
}

// deletePattern remove as triplas que casam com o padrão informado.
func (b *updateBuilder) deletePattern(pattern string) {
	b.ops = append(b.ops, "DELETE WHERE {\n    GRAPH <"+b.graph+"> {\n        "+pattern+"\n    }\n}")
}

// deleteBlankNodes remove o nó branco ligado ao sujeito pelo predicado
// informado (por exemplo, vivo:start) e as triplas internas desse nó. Deve ser
// usado antes de deleteSubject, que apaga a própria ligação.
func (b *updateBuilder) deleteBlankNodes(iri, predicate string) {
	b.deletePattern(iri + " " + predicate + " ?node .\n        ?node ?p ?o .")
}

// deletePredicates remove apenas os predicados controlados pelo agregado,
// preservando propriedades escritas por outros agregados no mesmo sujeito.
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

// insert adiciona as triplas em uma única operação INSERT DATA.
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

// String serializa as operações na ordem em que devem ser executadas. O
// Fuseki executa múltiplas operações separadas por ';' na mesma requisição.
func (b *updateBuilder) String() string {
	return strings.Join(b.ops, " ;\n")
}

// triple serializa uma tripla completa no formato N-Triples (IRIs já entre
// '<' e '>' e literais já escapados).
func triple(subject, predicate, object string) string {
	return subject + " " + predicate + " " + object + " ."
}

// dateTimeNode representa um vivo:DateTimeValue como nó branco com
// vivo:dateTime, como na fixture data/examples/search.ttl.
func dateTimeNode(value string) string {
	return "[ " + rdfType + " " + vivoDateTimeValue + " ; " + vivoDateTime + " " + value + " ]"
}

// dateTimeLiteral formata um instante como literal xsd:dateTime em UTC.
func dateTimeLiteral(value time.Time) (string, error) {
	if value.IsZero() {
		return "", fmt.Errorf("updated_at/data obrigatório")
	}
	return literal(value.UTC().Format(time.RFC3339Nano)) + "^^" + xsdDateTime, nil
}

// literal escapa um literal simples conforme a gramática SPARQL.
func literal(value string) string {
	return `"` + escapeSPARQLLiteral(value) + `"`
}

// integerLiteral serializa um inteiro no formato canônico do xsd:integer,
// conforme o range de bussola:academicYear, bussola:termNumber e
// bussola:maxStudents em ontology.rdf.
func integerLiteral(value int) string {
	return `"` + strconv.Itoa(value) + `"^^` + xsdInteger
}

// booleanLiteral serializa um booleano no formato canônico do xsd:boolean,
// conforme o range de bussola:isAvailable e bussola:isActive em ontology.rdf.
func booleanLiteral(value bool) string {
	return `"` + strconv.FormatBool(value) + `"^^` + xsdBoolean
}

// anyURILiteral serializa uma URI no formato xsd:anyURI, conforme o range de
// bussola:lattesURL em ontology.rdf. O valor é escapado como literal.
func anyURILiteral(value string) string {
	return literal(value) + "^^" + xsdAnyURI
}

// languageLiteral escapa um literal e aplica a etiqueta de idioma.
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

// decodeData decodifica apenas o contrato do agregado conhecido.
func decodeData[T any](raw json.RawMessage) (T, error) {
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return value, fmt.Errorf("graph-writer: decodificar data %T: %w", value, err)
	}
	return value, nil
}
