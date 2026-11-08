package graph

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

// sparqlResponse é o subconjunto do SPARQL Results JSON
// (application/sparql-results+json) usado pelo módulo.
type sparqlResponse struct {
	Head struct {
		Vars []string `json:"vars"`
	} `json:"head"`
	Results struct {
		Bindings []sparqlRow `json:"bindings"`
	} `json:"results"`
}

// sparqlRow é uma solução da consulta: o nome da variável aponta para o
// binding correspondente.
type sparqlRow map[string]sparqlBinding

// sparqlBinding representa um termo RDF devolvido pelo Fuseki. O decoder lê
// apenas Value; Type/Datatype/Lang são mantidos para inspeção e testes.
type sparqlBinding struct {
	Type     string `json:"type"`
	Value    string `json:"value"`
	Datatype string `json:"datatype,omitempty"`
	Lang     string `json:"xml:lang,omitempty"`
}

// pageRow é uma linha da consulta de página.
type pageRow struct {
	ID       uuid.UUID
	Name     string
	SortName string
}

// termRow é uma linha da consulta de período letivo.
type termRow struct {
	ID           uuid.UUID
	AcademicYear int
	TermNumber   int
}

// decodeSPARQLResults valida e decodifica o envelope do SPARQL Results JSON.
func decodeSPARQLResults(data []byte) ([]sparqlRow, error) {
	var payload sparqlResponse
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, malformedResult("JSON inválido: %v", err)
	}
	return payload.Results.Bindings, nil
}

// decodeTotal devolve o total de professores distintos.
func decodeTotal(data []byte) (int, error) {
	rows, err := decodeSPARQLResults(data)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, malformedResult("resposta sem linha de total")
	}

	value, ok := bindingValue(rows[0], "total")
	if !ok {
		return 0, malformedResult("binding ?total ausente")
	}
	total, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || total < 0 {
		return 0, malformedResult("total inválido %q", value)
	}
	return total, nil
}

// decodeTerms decodifica os períodos letivos retornados. Linhas repetidas são
// descartadas; a ordem devolvida é a da resposta do Fuseki.
func decodeTerms(data []byte) ([]termRow, error) {
	rows, err := decodeSPARQLResults(data)
	if err != nil {
		return nil, err
	}

	terms := make([]termRow, 0, len(rows))
	seen := make(map[uuid.UUID]struct{}, len(rows))
	for _, row := range rows {
		rawTerm, ok := bindingValue(row, "term")
		if !ok {
			return nil, malformedResult("binding ?term ausente")
		}
		id, err := parseEntityIRI(rawTerm, entityAcademicTerm)
		if err != nil {
			return nil, malformedResult("IRI de período inválido %q: %v", rawTerm, err)
		}
		if _, duplicate := seen[id]; duplicate {
			continue
		}
		seen[id] = struct{}{}

		year, err := optionalInt(row, "academicYear")
		if err != nil {
			return nil, err
		}
		number, err := optionalInt(row, "termNumber")
		if err != nil {
			return nil, err
		}

		terms = append(terms, termRow{ID: id, AcademicYear: year, TermNumber: number})
	}
	return terms, nil
}

// decodePage decodifica os professores da página preservando a ordem devolvida
// pelo Fuseki (nome normalizado e UUID).
func decodePage(data []byte) ([]pageRow, error) {
	rows, err := decodeSPARQLResults(data)
	if err != nil {
		return nil, err
	}

	page := make([]pageRow, 0, len(rows))
	for _, row := range rows {
		rawProfessor, ok := bindingValue(row, "professor")
		if !ok {
			return nil, malformedResult("binding ?professor ausente")
		}
		id, err := parseEntityIRI(rawProfessor, entityProfessor)
		if err != nil {
			return nil, malformedResult("IRI de professor inválido %q: %v", rawProfessor, err)
		}
		name, _ := bindingValue(row, "name")
		sortName, _ := bindingValue(row, "sortName")
		page = append(page, pageRow{ID: id, Name: name, SortName: sortName})
	}
	return page, nil
}

// decodeDetails agrupa as linhas da consulta de detalhes por professor. As
// linhas são combinadas em Go, sem GROUP_CONCAT: múltiplas organizações e áreas
// geram várias linhas para o mesmo professor e aqui viram listas sem
// repetição. A ordem final é a ordem da página recebida em order.
func decodeDetails(data []byte, order []pageRow) ([]domain.Professor, error) {
	rows, err := decodeSPARQLResults(data)
	if err != nil {
		return nil, err
	}

	professors := make(map[uuid.UUID]*domain.Professor, len(order))
	seenOrganizations := make(map[uuid.UUID]map[uuid.UUID]struct{}, len(order))
	seenAreas := make(map[uuid.UUID]map[uuid.UUID]struct{}, len(order))

	for _, row := range rows {
		rawProfessor, ok := bindingValue(row, "professor")
		if !ok {
			return nil, malformedResult("binding ?professor ausente nos detalhes")
		}
		id, err := parseEntityIRI(rawProfessor, entityProfessor)
		if err != nil {
			return nil, malformedResult("IRI de professor inválido %q: %v", rawProfessor, err)
		}

		professor, exists := professors[id]
		if !exists {
			professor = &domain.Professor{ID: id, Organizations: []domain.Organization{}, KnowledgeAreas: []domain.KnowledgeArea{}}
			professors[id] = professor
			seenOrganizations[id] = make(map[uuid.UUID]struct{})
			seenAreas[id] = make(map[uuid.UUID]struct{})
		}
		if professor.Name == "" {
			if name, ok := bindingValue(row, "name"); ok {
				professor.Name = name
			}
		}

		if rawOrganization, ok := bindingValue(row, "organization"); ok {
			organizationID, err := parseEntityIRI(rawOrganization, entityOrganization, entityOrganizationalUnit)
			if err != nil {
				return nil, malformedResult("IRI de organização inválido %q: %v", rawOrganization, err)
			}
			if _, duplicate := seenOrganizations[id][organizationID]; !duplicate {
				seenOrganizations[id][organizationID] = struct{}{}

				organization := domain.Organization{ID: organizationID}
				organization.Name, _ = bindingValue(row, "organizationName")
				if rawInstitution, ok := bindingValue(row, "institution"); ok {
					institutionID, err := parseEntityIRI(rawInstitution, entityOrganization)
					if err != nil {
						return nil, malformedResult("IRI de instituição inválido %q: %v", rawInstitution, err)
					}
					organization.InstitutionID = institutionID
					organization.InstitutionName, _ = bindingValue(row, "institutionName")
				}
				professor.Organizations = append(professor.Organizations, organization)
			}
		}

		if rawArea, ok := bindingValue(row, "area"); ok {
			areaID, err := parseEntityIRI(rawArea, entityKnowledgeArea)
			if err != nil {
				return nil, malformedResult("IRI de área inválido %q: %v", rawArea, err)
			}
			if _, duplicate := seenAreas[id][areaID]; !duplicate {
				seenAreas[id][areaID] = struct{}{}

				area := domain.KnowledgeArea{ID: areaID}
				area.Name, _ = bindingValue(row, "areaName")
				area.Path, _ = bindingValue(row, "areaPath")
				professor.KnowledgeAreas = append(professor.KnowledgeAreas, area)
			}
		}

		if rawAvailable, ok := bindingValue(row, "available"); ok {
			available, err := strconv.ParseBool(strings.TrimSpace(rawAvailable))
			if err != nil {
				return nil, malformedResult("disponibilidade inválida %q", rawAvailable)
			}
			professor.Available = &available
		}
		// maxStudents só faz sentido quando existe registro de disponibilidade
		// no período de exibição.
		if rawMaxStudents, ok := bindingValue(row, "maxStudents"); ok && professor.Available != nil {
			maxStudents, err := strconv.Atoi(strings.TrimSpace(rawMaxStudents))
			if err != nil {
				return nil, malformedResult("maxStudents inválido %q", rawMaxStudents)
			}
			professor.MaxStudents = &maxStudents
		}

		if lattesURL, ok := bindingValue(row, "lattesURL"); ok && professor.LattesURL == "" {
			professor.LattesURL = lattesURL
		}
	}

	items := make([]domain.Professor, 0, len(order))
	for _, expected := range order {
		professor, ok := professors[expected.ID]
		if !ok {
			// A consulta de detalhes deveria devolver todos os IRIs da página;
			// se um deles faltar, preservamos o item mínimo para não quebrar a
			// correspondência entre total, página e conteúdo.
			items = append(items, domain.Professor{
				ID:             expected.ID,
				Name:           expected.Name,
				Organizations:  []domain.Organization{},
				KnowledgeAreas: []domain.KnowledgeArea{},
			})
			continue
		}
		if professor.Name == "" {
			professor.Name = expected.Name
		}
		items = append(items, *professor)
	}
	return items, nil
}

// latestTerm devolve o período de maior academicYear e, depois, maior
// termNumber. O UUID serve apenas como desempate determinístico.
func latestTerm(terms []termRow) termRow {
	best := terms[0]
	for _, term := range terms[1:] {
		switch {
		case term.AcademicYear > best.AcademicYear:
			best = term
		case term.AcademicYear == best.AcademicYear && term.TermNumber > best.TermNumber:
			best = term
		case term.AcademicYear == best.AcademicYear && term.TermNumber == best.TermNumber && term.ID.String() < best.ID.String():
			best = term
		}
	}
	return best
}

// bindingValue devolve o valor textual de um binding. Bindings ausentes ou com
// valor vazio são tratados como ausentes.
func bindingValue(row sparqlRow, name string) (string, bool) {
	binding, ok := row[name]
	if !ok || binding.Value == "" {
		return "", false
	}
	return binding.Value, true
}

// optionalInt lê um inteiro opcional de um binding. A ausência vale zero.
func optionalInt(row sparqlRow, name string) (int, error) {
	value, ok := bindingValue(row, name)
	if !ok {
		return 0, nil
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0, malformedResult("valor de ?%s inválido %q", name, value)
	}
	return parsed, nil
}

// parseEntityIRI valida o prefixo urn:bussola:<entidade>: e converte o sufixo
// canônico em UUID. Mais de uma entidade é aceita quando o vocabulário admite
// organização raiz ou unidade organizacional no mesmo binding.
func parseEntityIRI(value string, entities ...string) (uuid.UUID, error) {
	for _, entity := range entities {
		prefix := graphIRIPrefix + entity + ":"
		if strings.HasPrefix(value, prefix) {
			id, err := uuid.Parse(strings.TrimPrefix(value, prefix))
			if err != nil {
				return uuid.Nil, fmt.Errorf("UUID inválido: %w", err)
			}
			return id, nil
		}
	}
	return uuid.Nil, fmt.Errorf("esperado IRI de %s", strings.Join(entities, " ou "))
}

// malformedResult classifica qualquer resposta inválida do Fuseki como
// indisponibilidade do grafo, conforme o contrato HTTP (503).
func malformedResult(format string, args ...any) error {
	return fmt.Errorf("%w: resposta SPARQL inválida: %s", domain.ErrUnavailable, fmt.Sprintf(format, args...))
}
