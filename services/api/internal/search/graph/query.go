package graph

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/graph_events"
	"br.edu.utfpr.bussola/api/internal/search/domain"
)

const (
	graphIRIPrefix = "urn:bussola:"

	entityProfessor          = "professor"
	entityOrganization       = "organization"
	entityOrganizationalUnit = "organizational-unit"
	entityKnowledgeArea      = "knowledge-area"
	entityAcademicTerm       = "academic-term"
	entityAvailability       = "availability"
	entityTccTheme           = "tcc-theme"
	entityPublication        = "publication"
)

const queryPrefixes = `PREFIX bussola: <https://bussolautfpr.com.br/ontology/>
PREFIX vivo:    <http://vivoweb.org/ontology/core#>
PREFIX foaf:    <http://xmlns.com/foaf/0.1/>
PREFIX skos:    <http://www.w3.org/2004/02/skos/core#>
PREFIX dcterms: <http://purl.org/dc/terms/>
PREFIX xsd:     <http://www.w3.org/2001/XMLSchema#>
PREFIX rdfs:    <http://www.w3.org/2000/01/rdf-schema#>
PREFIX brcris:  <https://brcris.ibict.br/ontology/>
PREFIX bibo:    <http://purl.org/ontology/bibo/>`

const baseBlock = `?professor a vivo:FacultyMember ;
           foaf:name ?name .

OPTIONAL { ?professor bussola:normalizedName ?normalizedName . }
BIND(LCASE(STR(COALESCE(?normalizedName, ?name))) AS ?sortName)`

const professorDetailsBlock = `?professor foaf:name ?name .`

const organizationDetailsBlock = `OPTIONAL {
    ?professor bussola:facultyMemberIn ?organization .
    ?organization rdfs:label ?organizationName .
    OPTIONAL { ?organization vivo:abbreviation ?organizationAbbreviation . }
    OPTIONAL {
        ?organization bussola:organizationalUnitOf* ?institution .
        ?institution rdfs:label ?institutionName .
        FILTER NOT EXISTS { ?institution bussola:organizationalUnitOf ?parent . }
    }
}`

const themeDetailsBlock = `OPTIONAL {
    ?professor bussola:hasTccTheme ?theme .
    ?theme a bussola:TccTheme ;
           rdfs:label ?themeTitle .
    OPTIONAL { ?theme skos:definition ?themeDescription . }
}`

const lattesDetailsBlock = `OPTIONAL { ?professor bussola:lattesURL ?lattesURL . }`

// publicationDetailsBlock lista as publicações ligadas ao professor por
// brcris:hasPublication. O graph-writer materializa todo bibo:Document com a
// tipagem base e, quando a categoria é mapeada, também a subclasse BIBO; por
// isso a tipagem base basta para localizar todos os nós. Campos opcionais
// (ano, DOI, definição, modificação) ficam em OPTIONAL próprios para não
// descartar a publicação quando a tripla não existe.
const publicationDetailsBlock = `OPTIONAL {
    ?professor brcris:hasPublication ?publication .
    ?publication a bibo:Document .
    OPTIONAL { ?publication rdfs:label ?publicationTitle . }
    OPTIONAL { ?publication skos:definition ?publicationDetails . }
    OPTIONAL { ?publication bussola:category ?publicationCategory . }
    OPTIONAL { ?publication bussola:year ?publicationYear . }
    OPTIONAL { ?publication bibo:doi ?publicationDOI . }
    OPTIONAL { ?publication dcterms:modified ?publicationModified . }
}`

// detailsPublicationsBlock é a versão enxuta para a consulta dividida: sem
// dcterms:modified (não selecionado) para reduzir o trabalho do Fuseki.
const detailsPublicationsBlock = `OPTIONAL {
    ?professor brcris:hasPublication ?publication .
    ?publication a bibo:Document .
    OPTIONAL { ?publication rdfs:label ?publicationTitle . }
    OPTIONAL { ?publication skos:definition ?publicationDetails . }
    OPTIONAL { ?publication bussola:category ?publicationCategory . }
    OPTIONAL { ?publication bussola:year ?publicationYear . }
    OPTIONAL { ?publication bibo:doi ?publicationDOI . }
}`

// knowledgeAreaDetailsBlock lista só as áreas com relação direta
// (bussola:hasKnowledgeArea). Com filtro de knowledge_area, restringe às
// áreas selecionadas e suas descendentes (?area skos:broader*
// ?selectedArea, a mesma semântica do filtro): áreas de outros ramos nem
// são buscadas. Sem filtro, traz todas as áreas diretas do professor; a
// poda para folhas (só a mais específica de cada ramo) é feita em Go em
// keepLeafKnowledgeAreas.
func knowledgeAreaDetailsBlock(selected []uuid.UUID) string {
	var filter strings.Builder
	if len(selected) > 0 {
		filter.WriteString("    VALUES ?selectedArea {\n")
		for _, area := range selected {
			filter.WriteString("        <")
			filter.WriteString(entityIRI(entityKnowledgeArea, area))
			filter.WriteString(">\n")
		}
		filter.WriteString("    }\n")
		filter.WriteString("    ?area skos:broader* ?selectedArea .\n")
	}
	return `OPTIONAL {
    ?professor bussola:hasKnowledgeArea ?area .
` + filter.String() + `    OPTIONAL { ?area skos:prefLabel ?areaName . }
    OPTIONAL { ?area skos:notation ?areaPath . }
}`
}

const detailsSelect = `SELECT DISTINCT ?professor ?name ?organization ?organizationName ?organizationAbbreviation ?institution ?institutionName ?area ?areaName ?areaPath ?theme ?themeTitle ?themeDescription ?publication ?publicationTitle ?publicationDetails ?publicationCategory ?publicationYear ?publicationDOI ?availability ?term ?available ?availabilityTheme ?lattesURL`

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
		"SELECT DISTINCT ?term ?start ?end",
		"WHERE {",
		"    GRAPH <" + b.graph + "> {",
		"        ?term a vivo:AcademicTerm ;",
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
		"SELECT DISTINCT ?term ?start ?end",
		"WHERE {",
		"    GRAPH <" + b.graph + "> {",
		"        ?term a vivo:AcademicTerm ;",
		"              vivo:start [ vivo:dateTime ?start ] ;",
		"              vivo:end [ vivo:dateTime ?end ] .",
		"    }",
		"}",
		"ORDER BY DESC(?end) DESC(?start) ?term",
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

	sortBlocks := make([]string, 0, 2)
	if filters.SortField == domain.SortFieldThemeCount && !hasThemeCountFilter(filters) {
		sortBlocks = append(sortBlocks, themeCountBlock(b.graph, terms))
	}
	if filters.SortField == domain.SortFieldAvailability {
		sortBlocks = append(sortBlocks, availabilityRankBlock(b.graph, terms))
	}

	selectHeader := "SELECT DISTINCT ?professor ?name ?sortName"
	if filters.SortField == domain.SortFieldThemeCount {
		selectHeader += " ?themeCount"
	}
	if filters.SortField == domain.SortFieldAvailability {
		selectHeader += " ?availabilityRank"
	}

	order := pageOrder(filters)
	suffix := fmt.Sprintf("%s\nLIMIT %d\nOFFSET %d", order, limit, offset)
	return b.filteredQuery(
		selectHeader,
		filters,
		terms,
		suffix,
		sortBlocks...,
	)
}

func pageOrder(filters domain.Filters) string {
	desc := filters.SortOrder == domain.SortOrderDesc
	orderVar := func(variable string) string {
		if desc {
			return "DESC(" + variable + ")"
		}
		return variable
	}

	switch filters.SortField {
	case domain.SortFieldName:
		return "ORDER BY " + orderVar("?sortName") + " ?professor"
	case domain.SortFieldThemeCount:
		return "ORDER BY " + orderVar("?themeCount") + " ?sortName ?professor"
	case domain.SortFieldAvailability:
		return "ORDER BY " + orderVar("?availabilityRank") + " ?sortName ?professor"
	}

	if len(filters.PublicationProfessors) > 0 || len(filters.ThemeProfessors) > 0 {
		// Relevância BM25 primeiro; empates no score compartilham o mesmo
		// rank e são desempatados por nome, como na ordenação default.
		// Com os dois filtros textuais ativos, a publicação ordena antes
		// do tema para manter a ordem determinística.
		parts := []string{"ORDER BY"}
		if len(filters.PublicationProfessors) > 0 {
			parts = append(parts, orderVar("?publicationRank"))
		}
		if len(filters.ThemeProfessors) > 0 {
			parts = append(parts, orderVar("?themeRank"))
		}
		parts = append(parts, "?sortName", "?professor")
		return strings.Join(parts, " ")
	}
	return "ORDER BY " + orderVar("?sortName") + " ?professor"
}

// DetailsQuery busca os detalhes da página em uma única consulta.
// Deprecated: mantida para compatibilidade dos testes de estrutura. O
// SearchProfessors usa as consultas divididas abaixo para evitar o produto
// cartesiano (áreas × temas × publicações) que estourava o limite de 10 MiB
// com page_size >= 3. Ver DetailsCoreQuery e demais.
func (b *QueryBuilder) DetailsQuery(professors []uuid.UUID, displayTerm *uuid.UUID, selectedAreas []uuid.UUID) string {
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
		knowledgeAreaDetailsBlock(selectedAreas),
		themeDetailsBlock,
	}
	if displayTerm != nil && *displayTerm != uuid.Nil {
		blocks = append(blocks, availabilityDetailsBlock(*displayTerm))
	}
	blocks = append(blocks, publicationDetailsBlock, lattesDetailsBlock)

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

// Consultas de detalhes divididas: cada uma retorna apenas um aspecto dos
// professores da página, eliminando o produto cartesiano da DetailsQuery
// única (que com ~100 publicações por professor gerava ~6 MB para 1
// professor e ~18 MB para 5, estourando maxResponseBytes e devolvendo 503).
// Todas restringem via VALUES ?professor aos IDs da página.
func (b *QueryBuilder) DetailsCoreQuery(professors []uuid.UUID) string {
	return b.detailsSplitQuery(
		"SELECT DISTINCT ?professor ?name ?organization ?organizationName ?organizationAbbreviation ?institution ?institutionName ?lattesURL",
		professors,
		[]string{professorDetailsBlock, organizationDetailsBlock, lattesDetailsBlock},
	)
}

func (b *QueryBuilder) DetailsAreasQuery(professors []uuid.UUID, selectedAreas []uuid.UUID) string {
	return b.detailsSplitQuery(
		"SELECT DISTINCT ?professor ?area ?areaName ?areaPath",
		professors,
		[]string{knowledgeAreaDetailsBlock(selectedAreas)},
	)
}

func (b *QueryBuilder) DetailsThemesQuery(professors []uuid.UUID) string {
	return b.detailsSplitQuery(
		"SELECT DISTINCT ?professor ?theme ?themeTitle ?themeDescription",
		professors,
		[]string{themeDetailsBlock},
	)
}

func (b *QueryBuilder) DetailsAvailabilityQuery(professors []uuid.UUID, displayTerm uuid.UUID) string {
	return b.detailsSplitQuery(
		"SELECT DISTINCT ?professor ?availability ?term ?available ?availabilityTheme",
		professors,
		[]string{availabilityDetailsBlock(displayTerm)},
	)
}

func (b *QueryBuilder) DetailsPublicationsQuery(professors []uuid.UUID) string {
	return b.detailsSplitQuery(
		"SELECT DISTINCT ?professor ?publication ?publicationTitle ?publicationDetails ?publicationCategory ?publicationYear ?publicationDOI",
		professors,
		[]string{detailsPublicationsBlock},
	)
}

func (b *QueryBuilder) detailsSplitQuery(header string, professors []uuid.UUID, blocks []string) string {
	var builder strings.Builder
	builder.WriteString(header)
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

func (b *QueryBuilder) FilterDescribeQuery(filters domain.Filters) string {
	var entities strings.Builder
	entities.WriteString("VALUES ?entity {\n")
	for _, area := range filters.KnowledgeAreas {
		entities.WriteString("    <")
		entities.WriteString(entityIRI(entityKnowledgeArea, area))
		entities.WriteString(">\n")
	}
	for _, org := range filters.Organization {
		entities.WriteString("    <")
		entities.WriteString(entityIRI(entityOrganization, org))
		entities.WriteString(">\n")
	}
	for _, unit := range filters.OrganizationalUnits {
		entities.WriteString("    <")
		entities.WriteString(entityIRI(entityOrganizationalUnit, unit))
		entities.WriteString(">\n")
	}
	entities.WriteString("}")
	body := strings.Join([]string{
		"SELECT DISTINCT ?entity ?label ?notation ?abbreviation",
		"WHERE {",
		"    GRAPH <" + b.graph + "> {",
		indentBlock(entities.String(), "        "),
		"        OPTIONAL { ?entity skos:prefLabel ?label . }",
		"        OPTIONAL { ?entity rdfs:label ?label . }",
		"        OPTIONAL { ?entity skos:notation ?notation . }",
		"        OPTIONAL { ?entity vivo:abbreviation ?abbreviation . }",
		"    }",
		"}",
	}, "\n")
	return queryPrefixes + "\n\n" + body
}

func (b *QueryBuilder) FilterAreaLinksQuery(filters domain.Filters, areas []uuid.UUID) string {
	var from, to strings.Builder
	from.WriteString("VALUES ?area {\n")
	for _, area := range areas {
		from.WriteString("    <")
		from.WriteString(entityIRI(entityKnowledgeArea, area))
		from.WriteString(">\n")
	}
	from.WriteString("}")
	to.WriteString("VALUES ?selectedArea {\n")
	for _, area := range filters.KnowledgeAreas {
		to.WriteString("    <")
		to.WriteString(entityIRI(entityKnowledgeArea, area))
		to.WriteString(">\n")
	}
	to.WriteString("}")
	body := strings.Join([]string{
		"SELECT DISTINCT ?area ?selectedArea",
		"WHERE {",
		"    GRAPH <" + b.graph + "> {",
		indentBlock(from.String(), "        "),
		indentBlock(to.String(), "        "),
		"        ?area skos:broader* ?selectedArea .",
		"        FILTER(?area != ?selectedArea)",
		"    }",
		"}",
	}, "\n")
	return queryPrefixes + "\n\n" + body
}

func (b *QueryBuilder) FilterUnitLinksQuery(filters domain.Filters, units []uuid.UUID) string {
	var from, to strings.Builder
	from.WriteString("VALUES ?unit {\n")
	for _, unit := range units {
		from.WriteString("    <")
		from.WriteString(entityIRI(entityOrganizationalUnit, unit))
		from.WriteString(">\n")
		from.WriteString("    <")
		from.WriteString(entityIRI(entityOrganization, unit))
		from.WriteString(">\n")
	}
	from.WriteString("}")
	to.WriteString("VALUES ?selected {\n")
	for _, org := range filters.Organization {
		to.WriteString("    <")
		to.WriteString(entityIRI(entityOrganization, org))
		to.WriteString(">\n")
	}
	for _, unit := range filters.OrganizationalUnits {
		to.WriteString("    <")
		to.WriteString(entityIRI(entityOrganizationalUnit, unit))
		to.WriteString(">\n")
	}
	to.WriteString("}")
	body := strings.Join([]string{
		"SELECT DISTINCT ?unit ?selected",
		"WHERE {",
		"    GRAPH <" + b.graph + "> {",
		indentBlock(from.String(), "        "),
		indentBlock(to.String(), "        "),
		"        ?unit bussola:organizationalUnitOf* ?selected .",
		"        FILTER(?unit != ?selected)",
		"    }",
		"}",
	}, "\n")
	return queryPrefixes + "\n\n" + body
}

func (b *QueryBuilder) filteredQuery(header string, filters domain.Filters, terms []uuid.UUID, suffix string, sortBlocks ...string) string {
	blocks := filterBlocks(b.graph, filters, terms)
	blocks = append(blocks, sortBlocks...)
	where := graphWhere(b.graph, blocks)
	query := header + "\nWHERE {\n" + where + "\n}"
	if suffix != "" {
		query += "\n" + suffix
	}
	return queryPrefixes + "\n\n" + query
}

func filterBlocks(graph string, filters domain.Filters, terms []uuid.UUID) []string {
	blocks := []string{baseBlock}

	if len(filters.PublicationProfessors) > 0 {
		blocks = append(blocks, publicationProfessorsBlock(filters.PublicationProfessors))
	} else if filters.PublicationTitle != "" {
		// Filtro ativo sem nenhum professor com match: nenhuma solução,
		// mesmo que o grafo ainda seja consultado.
		blocks = append(blocks, "VALUES ?professor { }")
	}

	if len(filters.ThemeProfessors) > 0 {
		blocks = append(blocks, themeProfessorsBlock(filters.ThemeProfessors))
	} else if filters.ThemeName != "" {
		blocks = append(blocks, "VALUES ?professor { }")
	}

	if filters.ProfessorID != nil {
		blocks = append(blocks, professorIDBlock(*filters.ProfessorID))
	}

	if strings.TrimSpace(filters.ProfessorName) != "" {
		blocks = append(blocks, professorNameBlock(filters.ProfessorName))
	}

	if hasThemeCountFilter(filters) {
		blocks = append(blocks, themeCountBlock(graph, terms))
		blocks = append(blocks, themeCountFilterBlock(filters))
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

	if len(filters.Organization) > 0 || len(filters.OrganizationalUnits) > 0 {
		blocks = append(blocks, "?professor bussola:facultyMemberIn ?memberUnit .")
	}

	if len(filters.Organization) > 0 {
		var orgs strings.Builder
		orgs.WriteString("VALUES ?organization {\n")
		for _, org := range filters.Organization {
			orgs.WriteString("    <")
			orgs.WriteString(entityIRI(entityOrganization, org))
			orgs.WriteString(">\n")
		}
		orgs.WriteString("}\n")
		orgs.WriteString("?memberUnit bussola:organizationalUnitOf* ?organization .\n")
		orgs.WriteString("FILTER NOT EXISTS { ?organization bussola:organizationalUnitOf ?parent . }")
		blocks = append(blocks, orgs.String())
	}

	if len(filters.OrganizationalUnits) > 0 {
		var units strings.Builder
		units.WriteString("VALUES ?organizationalUnit {\n")
		for _, unit := range filters.OrganizationalUnits {
			units.WriteString("    <")
			units.WriteString(entityIRI(entityOrganizationalUnit, unit))
			units.WriteString(">\n")
		}
		units.WriteString("}\n")
		units.WriteString("?memberUnit bussola:organizationalUnitOf* ?organizationalUnit .")
		blocks = append(blocks, units.String())
	}

	if filters.Available != nil {
		switch {
		case *filters.Available:
			blocks = append(blocks, availableTrueBlock(terms))
		case len(terms) > 0:

			blocks = append(blocks, availableFalseBlock(terms))
		}
	}

	// O filtro de ano percorre brcris:hasPublication, que é o join mais
	// volumoso da consulta. Ele fica por último para que o Fuseki aplique
	// antes os filtros seletivos (áreas, organização/unidades, texto e
	// disponibilidade); quando vinha primeiro, a junção com publicações era
	// expandida para todos os docentes e a consulta passava de 5s.
	if filters.PublicationYearMin != nil || filters.PublicationYearMax != nil {
		blocks = append(blocks, publicationYearBlock(filters.PublicationYearMin, filters.PublicationYearMax))
	}

	return blocks
}

// publicationProfessorsBlock restringe ?professor aos docentes com match no
// título, com o rank BM25 usado pelo ORDER BY. Professores com o mesmo score
// compartilham o rank para o desempate por nome.
func publicationProfessorsBlock(matches []domain.PublicationTitleMatch) string {
	var builder strings.Builder
	builder.WriteString("VALUES (?professor ?publicationRank) {\n")
	for _, match := range matches {
		builder.WriteString("    (<")
		builder.WriteString(entityIRI(entityProfessor, match.ProfessorID))
		builder.WriteString("> ")
		builder.WriteString(strconv.Itoa(match.Rank))
		builder.WriteString(")\n")
	}
	builder.WriteString("}")
	return builder.String()
}

// themeProfessorsBlock restringe ?professor aos docentes com match no nome
// do tema, com o rank BM25 usado pelo ORDER BY. Mesma semântica do bloco de
// publicações: empates no score compartilham o rank.
func themeProfessorsBlock(matches []domain.ThemeNameMatch) string {
	var builder strings.Builder
	builder.WriteString("VALUES (?professor ?themeRank) {\n")
	for _, match := range matches {
		builder.WriteString("    (<")
		builder.WriteString(entityIRI(entityProfessor, match.ProfessorID))
		builder.WriteString("> ")
		builder.WriteString(strconv.Itoa(match.Rank))
		builder.WriteString(")\n")
	}
	builder.WriteString("}")
	return builder.String()
}

// publicationYearBlock exige ao menos uma publicação do professor com ano
// (bussola:year) dentro de [min, max]. Limites nil significam sem limite
// naquele extremo. Publicações sem ano não satisfazem o filtro.
func publicationYearBlock(min, max *int) string {
	lines := []string{
		"?professor brcris:hasPublication ?yearPublication .",
		"?yearPublication bussola:year ?yearValue .",
	}
	if min != nil {
		lines = append(lines, fmt.Sprintf("FILTER(?yearValue >= %d)", *min))
	}
	if max != nil {
		lines = append(lines, fmt.Sprintf("FILTER(?yearValue <= %d)", *max))
	}
	return strings.Join(lines, "\n")
}

func hasThemeCountFilter(filters domain.Filters) bool {
	return filters.ThemeCountMin != nil || filters.ThemeCountMax != nil
}

// themeCountBlock calcula, por professor, a quantidade de temas ofertados no
// período letivo (temas ligados ao registro de disponibilidade e presentes em
// bussola:hasTccTheme). O OPTIONAL + COALESCE garante zero para docentes sem
// tema/disponibilidade. O bloco só é incluído quando o filtro ou a ordenação
// por quantidade de temas está ativo.
func themeCountBlock(graph string, terms []uuid.UUID) string {
	inner := strings.Join([]string{
		"SELECT ?professor (COUNT(DISTINCT ?themeCountTheme) AS ?themeCountRaw)",
		"WHERE {",
		"    GRAPH <" + graph + "> {",
		indentBlock(namedTermValues("themeCountTerm", terms), "        "),
		"        ?professor vivo:relatedBy ?themeCountAvailability .",
		"        ?themeCountAvailability a bussola:AdvisingAvailability ;",
		"                               bussola:forAcademicTerm ?themeCountTerm ;",
		"                               bussola:forTccTheme ?themeCountTheme .",
		"        ?professor bussola:hasTccTheme ?themeCountTheme .",
		"        ?themeCountTheme a bussola:TccTheme .",
		"    }",
		"}",
		"GROUP BY ?professor",
	}, "\n")
	lines := []string{
		"OPTIONAL {",
		indentBlock(inner, "    "),
		"}",
		"BIND(COALESCE(?themeCountRaw, 0) AS ?themeCount)",
	}
	return strings.Join(lines, "\n")
}

func themeCountFilterBlock(filters domain.Filters) string {
	lines := make([]string, 0, 2)
	if filters.ThemeCountMin != nil {
		lines = append(lines, fmt.Sprintf("FILTER(?themeCount >= %d)", *filters.ThemeCountMin))
	}
	if filters.ThemeCountMax != nil {
		lines = append(lines, fmt.Sprintf("FILTER(?themeCount <= %d)", *filters.ThemeCountMax))
	}
	return strings.Join(lines, "\n")
}

// availabilityRankBlock calcula a ordem de disponibilidade no período letivo:
// 1 = disponível (true) em ao menos um período, 0 = apenas indisponível
// explícito e -1 = sem registro. A ordenação desc coloca disponíveis primeiro;
// asc coloca os sem registro primeiro.
func availabilityRankBlock(graph string, terms []uuid.UUID) string {
	inner := strings.Join([]string{
		"SELECT ?professor (MAX(?availabilityRankValue) AS ?availabilityRankRaw)",
		"WHERE {",
		"    GRAPH <" + graph + "> {",
		"        ?professor vivo:relatedBy ?availabilitySortRecord .",
		"        ?availabilitySortRecord a bussola:AdvisingAvailability ;",
		"                               bussola:isAvailable ?availabilitySortAvailable ;",
		"                               bussola:forAcademicTerm ?availabilitySortTerm .",
		indentBlock(namedTermValues("availabilitySortTerm", terms), "        "),
		"    }",
		"    BIND(IF(?availabilitySortAvailable, 1, 0) AS ?availabilityRankValue)",
		"}",
		"GROUP BY ?professor",
	}, "\n")
	lines := []string{
		"OPTIONAL {",
		indentBlock(inner, "    "),
		"}",
		"BIND(COALESCE(?availabilityRankRaw, -1) AS ?availabilityRank)",
	}
	return strings.Join(lines, "\n")
}

// professorIDBlock restringe a busca a um único docente (UUID canônico).
func professorIDBlock(id uuid.UUID) string {
	return "VALUES ?professor { <" + entityIRI(entityProfessor, id) + "> }"
}

// professorNameBlock filtra pelo nome do docente sem BM25: full text básico
// por tokens, case insensitive e ignorando acentos. O input é normalizado
// com a mesma regra do bussola:normalizedName (minúsculas, sem acentos,
// espaços colapsados) e cada token precisa aparecer em ?sortName
// (LCASE de normalizedName com fallback para foaf:name). Tokens AND garantem
// que "maria silva" encontre "Maria Conceição Silva".
func professorNameBlock(name string) string {
	normalized := graph_events.NormalizePersonName(name)
	tokens := strings.Fields(normalized)
	if len(tokens) == 0 {
		return "VALUES ?professor { }"
	}
	lines := make([]string, 0, len(tokens))
	for _, token := range tokens {
		lines = append(lines,
			`FILTER(CONTAINS(?sortName, "`+sparqlEscape(token)+`"))`,
		)
	}
	return strings.Join(lines, "\n")
}

// sparqlEscape escapa literais de string SPARQL delimitados por aspas
// duplas (barra, aspas, quebras de linha e carriage return).
func sparqlEscape(value string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		"\n", `\n`,
		"\r", `\r`,
	)
	return replacer.Replace(value)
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
		"    OPTIONAL {",
		"        ?availability bussola:forTccTheme ?availabilityTheme .",
		"        ?availabilityTheme a bussola:TccTheme .",
		"    }",
		"}",
	}, "\n")
}

func termValues(terms []uuid.UUID) string {
	return namedTermValues("term", terms)
}

func namedTermValues(variable string, terms []uuid.UUID) string {
	if len(terms) == 0 {
		return "VALUES ?" + variable + " { }"
	}
	var builder strings.Builder
	builder.WriteString("VALUES ?")
	builder.WriteString(variable)
	builder.WriteString(" {\n")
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
