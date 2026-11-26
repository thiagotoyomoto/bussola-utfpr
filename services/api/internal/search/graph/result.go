package graph

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

type sparqlResponse struct {
	Head struct {
		Vars []string `json:"vars"`
	} `json:"head"`
	Results struct {
		Bindings []sparqlRow `json:"bindings"`
	} `json:"results"`
}

type sparqlRow map[string]sparqlBinding

type sparqlBinding struct {
	Type     string `json:"type"`
	Value    string `json:"value"`
	Datatype string `json:"datatype,omitempty"`
	Lang     string `json:"xml:lang,omitempty"`
}

type pageRow struct {
	ID       uuid.UUID
	Name     string
	SortName string
}

type termRow struct {
	ID    uuid.UUID
	Start string
	End   string
}

func decodeSPARQLResults(data []byte) ([]sparqlRow, error) {
	var payload sparqlResponse
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, malformedResult("JSON inválido: %v", err)
	}
	return payload.Results.Bindings, nil
}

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

		start, _ := bindingValue(row, "start")
		end, _ := bindingValue(row, "end")

		terms = append(terms, termRow{ID: id, Start: start, End: end})
	}
	return terms, nil
}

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

func decodeDetails(data []byte, order []pageRow) ([]domain.Professor, error) {
	rows, err := decodeSPARQLResults(data)
	if err != nil {
		return nil, err
	}

	professors := make(map[uuid.UUID]*domain.Professor, len(order))
	seenOrganizations := make(map[uuid.UUID]map[uuid.UUID]struct{}, len(order))
	seenAreas := make(map[uuid.UUID]map[uuid.UUID]struct{}, len(order))
	seenThemes := make(map[uuid.UUID]map[uuid.UUID]struct{}, len(order))
	seenPublications := make(map[uuid.UUID]map[uuid.UUID]struct{}, len(order))
	seenAvailabilityThemes := make(map[uuid.UUID]map[uuid.UUID]struct{}, len(order))
	availabilityIDs := make(map[uuid.UUID]uuid.UUID, len(order))
	availabilityTerms := make(map[uuid.UUID]uuid.UUID, len(order))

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
			professor = &domain.Professor{
				ID:             id,
				Organizations:  []domain.Organization{},
				KnowledgeAreas: []domain.KnowledgeArea{},
				Themes:         []domain.Theme{},
				Publications:   []domain.Publication{},
			}
			professors[id] = professor
			seenOrganizations[id] = make(map[uuid.UUID]struct{})
			seenAreas[id] = make(map[uuid.UUID]struct{})
			seenThemes[id] = make(map[uuid.UUID]struct{})
			seenPublications[id] = make(map[uuid.UUID]struct{})
			seenAvailabilityThemes[id] = make(map[uuid.UUID]struct{})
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
				organization.Abbreviation, _ = bindingValue(row, "organizationAbbreviation")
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

		if rawTheme, ok := bindingValue(row, "theme"); ok {
			themeID, err := parseEntityIRI(rawTheme, entityTccTheme)
			if err != nil {
				return nil, malformedResult("IRI de tema inválido %q: %v", rawTheme, err)
			}
			if _, duplicate := seenThemes[id][themeID]; !duplicate {
				seenThemes[id][themeID] = struct{}{}

				theme := domain.Theme{ID: themeID}
				theme.Title, _ = bindingValue(row, "themeTitle")
				theme.Description, _ = bindingValue(row, "themeDescription")
				if rawActive, ok := bindingValue(row, "themeActive"); ok {
					active, err := strconv.ParseBool(strings.TrimSpace(rawActive))
					if err != nil {
						return nil, malformedResult("tema ativo inválido %q", rawActive)
					}
					theme.Active = active
				}
				professor.Themes = append(professor.Themes, theme)
			}
		}

		if rawPublication, ok := bindingValue(row, "publication"); ok {
			publicationID, err := parseEntityIRI(rawPublication, entityPublication)
			if err != nil {
				return nil, malformedResult("IRI de publicação inválido %q: %v", rawPublication, err)
			}
			if _, duplicate := seenPublications[id][publicationID]; !duplicate {
				seenPublications[id][publicationID] = struct{}{}

				publication := domain.Publication{ID: publicationID}
				publication.Title, _ = bindingValue(row, "publicationTitle")
				publication.Details, _ = bindingValue(row, "publicationDetails")
				publication.Category, _ = bindingValue(row, "publicationCategory")
				if rawYear, ok := bindingValue(row, "publicationYear"); ok {
					year, err := strconv.Atoi(strings.TrimSpace(rawYear))
					if err != nil {
						return nil, malformedResult("ano de publicação inválido %q", rawYear)
					}
					publication.Year = &year
				}
				if doi, ok := bindingValue(row, "publicationDOI"); ok {
					publication.DOI = &doi
				}
				professor.Publications = append(professor.Publications, publication)
			}
		}

		if rawAvailable, ok := bindingValue(row, "available"); ok {
			available, err := strconv.ParseBool(strings.TrimSpace(rawAvailable))
			if err != nil {
				return nil, malformedResult("disponibilidade inválida %q", rawAvailable)
			}
			professor.Available = &available
		}

		if rawAvailability, ok := bindingValue(row, "availability"); ok {
			availabilityID, err := parseEntityIRI(rawAvailability, entityAvailability)
			if err != nil {
				return nil, malformedResult("IRI de disponibilidade inválido %q: %v", rawAvailability, err)
			}
			availabilityIDs[id] = availabilityID
		}

		if rawTerm, ok := bindingValue(row, "term"); ok {
			termID, err := parseEntityIRI(rawTerm, entityAcademicTerm)
			if err != nil {
				return nil, malformedResult("IRI de período inválido %q: %v", rawTerm, err)
			}
			availabilityTerms[id] = termID
		}

		if rawAvailabilityTheme, ok := bindingValue(row, "availabilityTheme"); ok {
			themeID, err := parseEntityIRI(rawAvailabilityTheme, entityTccTheme)
			if err != nil {
				return nil, malformedResult("IRI de tema da disponibilidade inválido %q: %v", rawAvailabilityTheme, err)
			}
			if seenAvailabilityThemes[id] == nil {
				seenAvailabilityThemes[id] = make(map[uuid.UUID]struct{})
			}
			seenAvailabilityThemes[id][themeID] = struct{}{}
		}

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

			items = append(items, domain.Professor{
				ID:             expected.ID,
				Name:           expected.Name,
				Organizations:  []domain.Organization{},
				KnowledgeAreas: []domain.KnowledgeArea{},
				Themes:         []domain.Theme{},
				Publications:   []domain.Publication{},
			})
			continue
		}
		if professor.Name == "" {
			professor.Name = expected.Name
		}
		if professor.Available != nil {
			availability := &domain.Availability{
				Available: *professor.Available,
				ThemeIDs:  []uuid.UUID{},
			}
			if *professor.Available {
				availability.Status = domain.AvailabilityStatusAvailable
			} else {
				availability.Status = domain.AvailabilityStatusUnavailable
			}
			if availabilityID, ok := availabilityIDs[expected.ID]; ok {
				availability.ID = availabilityID
			}
			if termID, ok := availabilityTerms[expected.ID]; ok {
				availability.AcademicTermID = termID
			}
			for themeID := range seenAvailabilityThemes[expected.ID] {
				availability.ThemeIDs = append(availability.ThemeIDs, themeID)
			}
			sort.Slice(availability.ThemeIDs, func(i, j int) bool {
				return availability.ThemeIDs[i].String() < availability.ThemeIDs[j].String()
			})
			professor.Availability = availability
		}
		// Só expõe os temas vinculados ao availability do período de
		// exibição (?availabilityTheme); temas fora do registro atual não
		// aparecem nem no /list nem no /graph.
		linked := seenAvailabilityThemes[expected.ID]
		if linked == nil {
			linked = map[uuid.UUID]struct{}{}
		}
		filtered := make([]domain.Theme, 0, len(professor.Themes))
		for _, theme := range professor.Themes {
			if _, ok := linked[theme.ID]; ok {
				filtered = append(filtered, theme)
			}
		}
		professor.Themes = filtered
		// A ordem das linhas SPARQL não é estável; ordena por título com o ID
		// como desempate para a resposta ser determinística.
		sort.Slice(professor.Publications, func(i, j int) bool {
			if professor.Publications[i].Title != professor.Publications[j].Title {
				return professor.Publications[i].Title < professor.Publications[j].Title
			}
			return professor.Publications[i].ID.String() < professor.Publications[j].ID.String()
		})
		items = append(items, *professor)
	}
	return items, nil
}

func latestTerm(terms []termRow) termRow {
	best := terms[0]
	for _, term := range terms[1:] {
		switch {
		case term.End > best.End:
			best = term
		case term.End == best.End && term.Start > best.Start:
			best = term
		case term.End == best.End && term.Start == best.Start && term.ID.String() < best.ID.String():
			best = term
		}
	}
	return best
}

func bindingValue(row sparqlRow, name string) (string, bool) {
	binding, ok := row[name]
	if !ok || binding.Value == "" {
		return "", false
	}
	return binding.Value, true
}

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

func malformedResult(format string, args ...any) error {
	return fmt.Errorf("%w: resposta SPARQL inválida: %s", domain.ErrUnavailable, fmt.Sprintf(format, args...))
}

func parseFilterEntityIRI(value string) (uuid.UUID, string, error) {
	for _, entity := range []string{entityKnowledgeArea, entityOrganization, entityOrganizationalUnit} {
		if id, err := parseEntityIRI(value, entity); err == nil {
			return id, entity, nil
		}
	}
	return uuid.Nil, "", fmt.Errorf("IRI de entidade inválido %q", value)
}

func decodeFilterEntities(body []byte, filters domain.Filters) ([]domain.FilterNode, error) {
	rows, err := decodeSPARQLResults(body)
	if err != nil {
		return nil, err
	}

	type described struct {
		label        string
		notation     string
		abbreviation string
	}
	byIRI := make(map[string]described, len(rows))
	for _, row := range rows {
		raw, ok := bindingValue(row, "entity")
		if !ok {
			return nil, malformedResult("binding ?entity ausente nos detalhes do filtro")
		}
		if _, _, err := parseFilterEntityIRI(raw); err != nil {
			return nil, malformedResult("IRI de entidade do filtro inválido %q: %v", raw, err)
		}
		entry := byIRI[raw]
		if label, ok := bindingValue(row, "label"); ok && entry.label == "" {
			entry.label = label
		}
		if notation, ok := bindingValue(row, "notation"); ok && entry.notation == "" {
			entry.notation = notation
		}
		if abbreviation, ok := bindingValue(row, "abbreviation"); ok && entry.abbreviation == "" {
			entry.abbreviation = abbreviation
		}
		byIRI[raw] = entry
	}

	nodes := make([]domain.FilterNode, 0,
		len(filters.KnowledgeAreas)+len(filters.Organization)+len(filters.OrganizationalUnits))
	for _, area := range filters.KnowledgeAreas {
		entry := byIRI[entityIRI(entityKnowledgeArea, area)]
		nodes = append(nodes, domain.FilterNode{
			ID:   area,
			Kind: domain.FilterNodeKnowledgeArea,
			Name: entry.label,
			Path: entry.notation,
		})
	}
	for _, org := range filters.Organization {
		entry := byIRI[entityIRI(entityOrganization, org)]
		nodes = append(nodes, domain.FilterNode{
			ID:   org,
			Kind: domain.FilterNodeOrganization,
			Name: entry.label,
		})
	}
	for _, unit := range filters.OrganizationalUnits {
		entry := byIRI[entityIRI(entityOrganizationalUnit, unit)]
		nodes = append(nodes, domain.FilterNode{
			ID:           unit,
			Kind:         domain.FilterNodeOrganizationalUnit,
			Name:         entry.label,
			Abbreviation: entry.abbreviation,
		})
	}
	return nodes, nil
}

// decodeFilterAreaAncestors returns every broader ancestor of the given page
// areas (Computação acima de Sistemas de Informação, e assim por diante)
// with direct broader edges ancestor->parent for the full chain.
func decodeFilterAreaAncestors(body []byte) ([]domain.FilterNode, []domain.FilterLink, error) {
	rows, err := decodeSPARQLResults(body)
	if err != nil {
		return nil, nil, err
	}

	type described struct {
		label    string
		notation string
	}
	byIRI := make(map[string]*described)
	byID := make(map[uuid.UUID]string)
	ensure := func(raw string) *described {
		if entry, ok := byIRI[raw]; ok {
			return entry
		}
		entry := &described{}
		byIRI[raw] = entry
		if id, err := parseEntityIRI(raw, entityKnowledgeArea); err == nil {
			byID[id] = raw
		}
		return entry
	}

	links := make([]domain.FilterLink, 0, len(rows))
	seenLinks := make(map[[2]uuid.UUID]struct{}, len(rows))
	for _, row := range rows {
		rawAncestor, ok := bindingValue(row, "ancestor")
		if !ok {
			return nil, nil, malformedResult("binding ?ancestor ausente nos ancestrais do filtro")
		}
		ancestor, err := parseEntityIRI(rawAncestor, entityKnowledgeArea)
		if err != nil {
			return nil, nil, malformedResult("IRI de ancestral inválido %q: %v", rawAncestor, err)
		}
		entry := ensure(rawAncestor)
		if label, ok := bindingValue(row, "label"); ok && entry.label == "" {
			entry.label = label
		}
		if notation, ok := bindingValue(row, "notation"); ok && entry.notation == "" {
			entry.notation = notation
		}

		rawParent, ok := bindingValue(row, "parent")
		if !ok {
			continue
		}
		parent, err := parseEntityIRI(rawParent, entityKnowledgeArea)
		if err != nil {
			return nil, nil, malformedResult("IRI de ancestral pai inválido %q: %v", rawParent, err)
		}
		ensure(rawParent)
		if ancestor == parent {
			continue
		}
		key := [2]uuid.UUID{ancestor, parent}
		if _, duplicate := seenLinks[key]; duplicate {
			continue
		}
		seenLinks[key] = struct{}{}
		links = append(links, domain.FilterLink{From: ancestor, To: parent, Label: domain.FilterLinkBroader})
	}

	nodes := make([]domain.FilterNode, 0, len(byIRI))
	for id, raw := range byID {
		entry := byIRI[raw]
		nodes = append(nodes, domain.FilterNode{
			ID:   id,
			Kind: domain.FilterNodeKnowledgeArea,
			Name: entry.label,
			Path: entry.notation,
		})
	}
	return nodes, links, nil
}

func decodeFilterLinks(body []byte, fromVar, toVar, label string, fromEntities, toEntities []string) ([]domain.FilterLink, error) {
	rows, err := decodeSPARQLResults(body)
	if err != nil {
		return nil, err
	}

	links := make([]domain.FilterLink, 0, len(rows))
	seen := make(map[[2]uuid.UUID]struct{}, len(rows))
	for _, row := range rows {
		rawFrom, ok := bindingValue(row, fromVar)
		if !ok {
			return nil, malformedResult("binding ?%s ausente nos vínculos do filtro", fromVar)
		}
		rawTo, ok := bindingValue(row, toVar)
		if !ok {
			return nil, malformedResult("binding ?%s ausente nos vínculos do filtro", toVar)
		}
		from, err := parseEntityIRI(rawFrom, fromEntities...)
		if err != nil {
			return nil, malformedResult("IRI de origem do filtro inválido %q: %v", rawFrom, err)
		}
		to, err := parseEntityIRI(rawTo, toEntities...)
		if err != nil {
			return nil, malformedResult("IRI de destino do filtro inválido %q: %v", rawTo, err)
		}
		if from == to {
			continue
		}
		key := [2]uuid.UUID{from, to}
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		links = append(links, domain.FilterLink{From: from, To: to, Label: label})
	}
	return links, nil
}
