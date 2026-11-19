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

type QueryBuilder struct {
	graph string
}

func NewQueryBuilder(graph string) (*QueryBuilder, error) {
	if err := validateGraphIRI(graph); err != nil {
		return nil, err
	}
	return &QueryBuilder{graph: graph}, nil
}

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

func (b *QueryBuilder) TotalQuery(filters domain.Filters, terms []uuid.UUID) string {
	return b.filteredQuery(
		"SELECT (COUNT(DISTINCT ?professor) AS ?total)",
		filters,
		terms,
		"",
	)
}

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

func (b *QueryBuilder) filteredQuery(header string, filters domain.Filters, terms []uuid.UUID, suffix string) string {
	where := graphWhere(b.graph, filterBlocks(filters, terms))
	query := header + "\nWHERE {\n" + where + "\n}"
	if suffix != "" {
		query += "\n" + suffix
	}
	return queryPrefixes + "\n\n" + query
}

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
