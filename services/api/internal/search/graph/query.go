// Package graph implementa o adapter de consulta ao grafo de conhecimento do
// módulo de busca.
//
// Este arquivo concentra a construção das consultas SPARQL. O builder recebe
// apenas valores já validados pelo caso de uso (UUIDs canônicos, booleano,
// inteiros e nome normalizado) e nunca interpola entrada crua: IRIs são
// montados a partir de UUIDs e literais são escapados.
package graph

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

const (
	graphIRIPrefix = "urn:bussola:"

	entityProfessor          = "professor"
	entityOrganization       = "organization"
	entityOrganizationalUnit = "organizational-unit"
	entityKnowledgeArea      = "knowledge-area"
	entityAcademicTerm       = "academic-term"
)

const queryPrefixes = `PREFIX bussola: <https://bussola.utfpr.edu.br/ontology/>
PREFIX vivo:    <http://vivoweb.org/ontology/core#>
PREFIX foaf:    <http://xmlns.com/foaf/0.1/>
PREFIX skos:    <http://www.w3.org/2004/02/skos/core#>
PREFIX xsd:     <http://www.w3.org/2001/XMLSchema#>
PREFIX rdfs:    <http://www.w3.org/2000/01/rdf-schema#>`

// baseBlock liga o professor ao nome e calcula a chave de ordenação estável.
// O fallback LCASE(STR(?name)) cobre dados antigos sem bussola:normalizedName.
const baseBlock = `?professor a vivo:FacultyMember ;
           foaf:name ?name .

OPTIONAL { ?professor bussola:normalizedName ?normalizedName . }
BIND(LCASE(STR(COALESCE(?normalizedName, ?name))) AS ?sortName)`

const professorDetailsBlock = `?professor foaf:name ?name .`

const organizationDetailsBlock = `OPTIONAL {
    ?professor bussola:facultyMemberIn ?organization .
    ?organization rdfs:label ?organizationName .
    OPTIONAL {
        ?organization bussola:organizationalUnitOf* ?institution .
        ?institution rdfs:label ?institutionName .
        FILTER NOT EXISTS { ?institution bussola:organizationalUnitOf ?parent . }
    }
}`

const knowledgeAreaDetailsBlock = `OPTIONAL {
    ?professor bussola:hasKnowledgeArea ?area .
    OPTIONAL { ?area skos:prefLabel ?areaName . }
    OPTIONAL { ?area skos:notation ?areaPath . }
}`

const lattesDetailsBlock = `OPTIONAL { ?professor bussola:lattesURL ?lattesURL . }`

const detailsSelect = `SELECT DISTINCT ?professor ?name ?organization ?organizationName ?institution ?institutionName ?area ?areaName ?areaPath ?available ?maxStudents ?lattesURL`

// QueryBuilder monta as consultas SPARQL usadas pelo adapter Fuseki.
type QueryBuilder struct {
	graph string
}

// NewQueryBuilder cria um builder para o grafo informado. O IRI do grafo é
// validado para impedir que a configuração quebre a estrutura da consulta.
func NewQueryBuilder(graph string) (*QueryBuilder, error) {
	if err := validateGraphIRI(graph); err != nil {
		return nil, err
	}
	return &QueryBuilder{graph: graph}, nil
}

// CurrentTermsQuery devolve os períodos letivos vigentes no instante now. O
// adapter usa todos os períodos retornados em VALUES ?term.
func (b *QueryBuilder) CurrentTermsQuery(now time.Time) string {
	instant := now.UTC().Format(time.RFC3339)
	body := strings.Join([]string{
		"SELECT DISTINCT ?term ?academicYear ?termNumber",
		"WHERE {",
		"    GRAPH <" + b.graph + "> {",
		"        ?term a vivo:AcademicTerm ;",
		"              bussola:academicYear ?academicYear ;",
		"              bussola:termNumber ?termNumber ;",
		"              vivo:start [ vivo:dateTime ?start ] ;",
		"              vivo:end [ vivo:dateTime ?end ] .",
		"",
		`        FILTER(?start <= "` + instant + `"^^xsd:dateTime)`,
		`        FILTER(?end >= "` + instant + `"^^xsd:dateTime)`,
		"    }",
		"}",
		"ORDER BY ?term",
	}, "\n")
	return queryPrefixes + "\n\n" + body
}

// LatestTermQuery devolve o período letivo mais recente, usado como fallback
// quando não há período vigente. A exibição também usa esse período quando
// múltiplos períodos estão vigentes.
func (b *QueryBuilder) LatestTermQuery() string {
	body := strings.Join([]string{
		"SELECT DISTINCT ?term ?academicYear ?termNumber",
		"WHERE {",
		"    GRAPH <" + b.graph + "> {",
		"        ?term a vivo:AcademicTerm ;",
		"              bussola:academicYear ?academicYear ;",
		"              bussola:termNumber ?termNumber .",
		"    }",
		"}",
		"ORDER BY DESC(?academicYear) DESC(?termNumber) ?term",
		"LIMIT 1",
	}, "\n")
	return queryPrefixes + "\n\n" + body
}

// TotalQuery conta os professores distintos que satisfazem os filtros. Não
// inclui ORDER BY, LIMIT nem OFFSET.
func (b *QueryBuilder) TotalQuery(filters domain.Filters, terms []uuid.UUID) string {
	return b.filteredQuery(
		"SELECT (COUNT(DISTINCT ?professor) AS ?total)",
		filters,
		terms,
		"",
	)
}

// PageQuery devolve os professores da página, ordenados pelo nome normalizado
// e pelo IRI do professor. O mesmo WHERE de filtros é usado pela TotalQuery.
func (b *QueryBuilder) PageQuery(filters domain.Filters, page domain.Page, terms []uuid.UUID) string {
	limit := page.PageSize
	if limit < 0 {
		limit = 0
	}
	offset := (page.Page - 1) * page.PageSize
	if offset < 0 {
		offset = 0
	}

	suffix := fmt.Sprintf("ORDER BY ?sortName ?professor\nLIMIT %d\nOFFSET %d", limit, offset)
	return b.filteredQuery(
		"SELECT DISTINCT ?professor ?name ?sortName",
		filters,
		terms,
		suffix,
	)
}

// DetailsQuery devolve os dados de exibição dos professores da página. As
// linhas são agrupadas em Go pelo decoder; displayTerm seleciona o período de
// exibição de available/maxStudents e pode ser nil quando não há período.
func (b *QueryBuilder) DetailsQuery(professors []uuid.UUID, displayTerm *uuid.UUID) string {
	var builder strings.Builder
	builder.WriteString(detailsSelect)
	builder.WriteString("\nWHERE {\n")
	builder.WriteString("    GRAPH <")
	builder.WriteString(b.graph)
	builder.WriteString("> {\n")
	builder.WriteString("        VALUES ?professor {\n")
	for _, professor := range professors {
		builder.WriteString("            <")
		builder.WriteString(entityIRI(entityProfessor, professor))
		builder.WriteString(">\n")
	}
	builder.WriteString("        }\n\n")

	blocks := []string{
		professorDetailsBlock,
		organizationDetailsBlock,
		knowledgeAreaDetailsBlock,
	}
	if displayTerm != nil && *displayTerm != uuid.Nil {
		blocks = append(blocks, availabilityDetailsBlock(*displayTerm))
	}
	blocks = append(blocks, lattesDetailsBlock)

	for i, block := range blocks {
		if i > 0 {
			builder.WriteString("\n")
		}
		builder.WriteString(indentBlock(block, "        "))
		builder.WriteString("\n")
	}
	builder.WriteString("    }\n}")
	return queryPrefixes + "\n\n" + builder.String()
}

// filteredQuery monta uma consulta que compartilha o mesmo WHERE entre total e
// página. suffix recebe ORDER BY/LIMIT/OFFSET apenas na consulta de página.
func (b *QueryBuilder) filteredQuery(header string, filters domain.Filters, terms []uuid.UUID, suffix string) string {
	where := graphWhere(b.graph, filterBlocks(filters, terms))
	query := header + "\nWHERE {\n" + where + "\n}"
	if suffix != "" {
		query += "\n" + suffix
	}
	return queryPrefixes + "\n\n" + query
}

// filterBlocks devolve os blocos do WHERE na ordem em que aparecem na consulta.
// Parâmetros diferentes são combinados com AND e áreas repetidas com OR via
// VALUES ?selectedArea.
func filterBlocks(filters domain.Filters, terms []uuid.UUID) []string {
	blocks := []string{baseBlock}

	if filters.Name != "" {
		blocks = append(blocks, `FILTER(CONTAINS(?sortName, "`+escapeLiteral(filters.Name)+`"))`)
	}

	if len(filters.KnowledgeAreas) > 0 {
		var areas strings.Builder
		areas.WriteString("VALUES ?selectedArea {\n")
		for _, area := range filters.KnowledgeAreas {
			areas.WriteString("    <")
			areas.WriteString(entityIRI(entityKnowledgeArea, area))
			areas.WriteString(">\n")
		}
		areas.WriteString("}\n")
		areas.WriteString("?professor bussola:hasKnowledgeArea ?area .\n")
		areas.WriteString("?area skos:broader* ?selectedArea .")
		blocks = append(blocks, areas.String())
	}

	// O vínculo do professor com a unidade é incluído uma única vez, ainda que
	// institution e organization sejam informados juntos.
	if filters.Institution != nil || filters.Organization != nil {
		blocks = append(blocks, "?professor bussola:facultyMemberIn ?memberUnit .")
	}

	if filters.Institution != nil {
		blocks = append(blocks, strings.Join([]string{
			"VALUES ?institution { <" + entityIRI(entityOrganization, *filters.Institution) + "> }",
			"?memberUnit bussola:organizationalUnitOf* ?institution .",
			"FILTER NOT EXISTS { ?institution bussola:organizationalUnitOf ?parent . }",
		}, "\n"))
	}

	if filters.Organization != nil {
		blocks = append(blocks, strings.Join([]string{
			"VALUES ?organization {",
			"    <" + entityIRI(entityOrganization, *filters.Organization) + ">",
			"    <" + entityIRI(entityOrganizationalUnit, *filters.Organization) + ">",
			"}",
			"?memberUnit bussola:organizationalUnitOf* ?organization .",
		}, "\n"))
	}

	if filters.Available != nil {
		switch {
		case *filters.Available:
			blocks = append(blocks, availableTrueBlock(terms))
		case len(terms) > 0:
			// Sem período no grafo, available=false não restringe: todos os
			// professores são retornados com available/max_students nulos.
			blocks = append(blocks, availableFalseBlock(terms))
		}
	}

	return blocks
}

func availableTrueBlock(terms []uuid.UUID) string {
	return strings.Join([]string{
		termValues(terms),
		"?professor vivo:relatedBy ?availability .",
		"?availability a bussola:AdvisingAvailability ;",
		"              bussola:isAvailable true ;",
		"              bussola:forAcademicTerm ?term .",
	}, "\n")
}

func availableFalseBlock(terms []uuid.UUID) string {
	return strings.Join([]string{
		termValues(terms),
		"FILTER NOT EXISTS {",
		"    ?professor vivo:relatedBy ?availability .",
		"    ?availability a bussola:AdvisingAvailability ;",
		"                  bussola:isAvailable true ;",
		"                  bussola:forAcademicTerm ?term .",
		"}",
	}, "\n")
}

func availabilityDetailsBlock(term uuid.UUID) string {
	return strings.Join([]string{
		"OPTIONAL {",
		"    VALUES ?term { <" + entityIRI(entityAcademicTerm, term) + "> }",
		"    ?professor vivo:relatedBy ?availability .",
		"    ?availability a bussola:AdvisingAvailability ;",
		"                  bussola:isAvailable ?available ;",
		"                  bussola:forAcademicTerm ?term .",
		"    OPTIONAL { ?availability bussola:maxStudents ?maxStudents . }",
		"}",
	}, "\n")
}

func termValues(terms []uuid.UUID) string {
	if len(terms) == 0 {
		// VALUES vazio não casa nenhuma solução; o adapter evita executar a
		// consulta nesse cenário, mas o builder permanece seguro.
		return "VALUES ?term { }"
	}
	var builder strings.Builder
	builder.WriteString("VALUES ?term {\n")
	for _, term := range terms {
		builder.WriteString("    <")
		builder.WriteString(entityIRI(entityAcademicTerm, term))
		builder.WriteString(">\n")
	}
	builder.WriteString("}")
	return builder.String()
}

func graphWhere(graph string, blocks []string) string {
	var builder strings.Builder
	builder.WriteString("    GRAPH <")
	builder.WriteString(graph)
	builder.WriteString("> {\n")
	for i, block := range blocks {
		if i > 0 {
			builder.WriteString("\n")
		}
		builder.WriteString(indentBlock(block, "        "))
		builder.WriteString("\n")
	}
	builder.WriteString("    }")
	return builder.String()
}

func indentBlock(block, prefix string) string {
	lines := strings.Split(block, "\n")
	for i, line := range lines {
		if line == "" {
			continue
		}
		lines[i] = prefix + line
	}
	return strings.Join(lines, "\n")
}

// escapeLiteral escapa os caracteres especiais de um literal SPARQL. A entrada
// já chega normalizada e sem caracteres de controle; o escape é uma segunda
// barreira contra injeção.
func escapeLiteral(value string) string {
	return strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		"\n", `\n`,
		"\r", `\r`,
		"\t", `\t`,
	).Replace(value)
}

func entityIRI(entity string, id uuid.UUID) string {
	return graphIRIPrefix + entity + ":" + id.String()
}

func validateGraphIRI(value string) error {
	if !strings.HasPrefix(value, graphIRIPrefix) || len(value) == len(graphIRIPrefix) {
		return fmt.Errorf("graph: IRI do grafo deve iniciar por %q", graphIRIPrefix)
	}
	for _, r := range value {
		if r == '<' || r == '>' || unicode.IsSpace(r) || unicode.IsControl(r) {
			return errors.New("graph: IRI do grafo não pode conter espaços, caracteres de controle ou '<'/'>'")
		}
	}
	return nil
}
