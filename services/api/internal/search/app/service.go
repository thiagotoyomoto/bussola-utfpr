package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

const (
	defaultPageSize    = 20
	defaultPageSizeMax = 100

	maxKnowledgeAreas      = 20
	maxOrganizations       = 20
	maxOrganizationalUnits = 20

	maxPublicationTitleLength = 200
	maxProfessorNameLength    = 200
	maxThemeNameLength        = 200

	minPublicationYear = 1900
)

type Config struct {
	PageSizeDefault int
	PageSizeMax     int

	// PublicationTitles resolve publication.title em professores ranqueados
	// por BM25. Obrigatório apenas quando o filtro é usado.
	PublicationTitles domain.PublicationTitleStore

	// ThemeNames resolve theme.name em professores ranqueados por BM25.
	// Obrigatório apenas quando o filtro é usado.
	ThemeNames domain.ThemeNameStore

	// Now retorna o instante usado para derivar o ano atual (limite e
	// default de publication.year.max). Nil usa time.Now.
	Now func() time.Time
}

type SearchInput struct {
	KnowledgeAreas      []string
	Available           string
	Organizations       []string
	OrganizationalUnits []string
	PublicationTitle    string
	PublicationYearMin  string
	PublicationYearMax  string
	ProfessorName       string
	ProfessorID         string
	ThemeName           string
	ThemeCountMin       string
	ThemeCountMax       string
	Sort                string
	Order               string
	Page                string
	PageSize            string
}

type Service struct {
	graph             domain.Graph
	publicationTitles domain.PublicationTitleStore
	themeNames        domain.ThemeNameStore
	pageSizeDefault   int
	pageSizeMax       int
	now               func() time.Time
}

func NewService(graph domain.Graph, cfg Config) *Service {
	max := cfg.PageSizeMax
	if max < 1 {
		max = defaultPageSizeMax
	}

	pageSize := cfg.PageSizeDefault
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	if pageSize > max {
		pageSize = max
	}

	now := cfg.Now
	if now == nil {
		now = time.Now
	}

	return &Service{
		graph:             graph,
		publicationTitles: cfg.PublicationTitles,
		themeNames:        cfg.ThemeNames,
		pageSizeDefault:   pageSize,
		pageSizeMax:       max,
		now:               now,
	}
}

func (s *Service) currentYear() int {
	now := time.Now
	if s.now != nil {
		now = s.now
	}
	return now().Year()
}

func (s *Service) Search(ctx context.Context, input SearchInput) (domain.Result, error) {
	filters, page, err := s.build(input)
	if err != nil {
		return domain.Result{}, err
	}

	filters, empty, err := s.resolveTextFilters(ctx, filters)
	if err != nil {
		return domain.Result{}, err
	}
	if empty {
		return domain.Result{Items: []domain.Professor{}, Total: 0}, nil
	}

	result, err := s.graph.SearchProfessors(ctx, filters, page)
	if err != nil {
		return domain.Result{}, err
	}
	result = filterMatchedPublications(filters, result)
	result = filterMatchedThemes(filters, result)
	result = filterPublicationsByYear(filters, result)
	if result.Items == nil {
		result.Items = []domain.Professor{}
	}
	return result, nil
}

func (s *Service) SearchGraph(ctx context.Context, input SearchInput) (domain.Result, error) {
	filters, page, err := s.build(input)
	if err != nil {
		return domain.Result{}, err
	}

	filters, empty, err := s.resolveTextFilters(ctx, filters)
	if err != nil {
		return domain.Result{}, err
	}
	if empty {
		// Sem professores com match no texto, mas os filtros de entidade
		// continuam aparecendo no grafo como antes.
		result := domain.Result{Items: []domain.Professor{}, Total: 0}
		if hasEntityFilters(filters) {
			filterGraph, err := s.graph.ResolveFilterGraph(ctx, filters, result.Items)
			if err != nil {
				return domain.Result{}, err
			}
			result.FilterGraph = filterGraph
		}
		return result, nil
	}

	result, err := s.graph.SearchProfessors(ctx, filters, page)
	if err != nil {
		return domain.Result{}, err
	}
	result = filterMatchedPublications(filters, result)
	result = filterMatchedThemes(filters, result)
	result = filterPublicationsByYear(filters, result)
	if result.Items == nil {
		result.Items = []domain.Professor{}
	}

	if hasEntityFilters(filters) {
		filterGraph, err := s.graph.ResolveFilterGraph(ctx, filters, result.Items)
		if err != nil {
			return domain.Result{}, err
		}
		result.FilterGraph = filterGraph
	}
	return result, nil
}

// filterMatchedPublications mantem apenas as publicacoes com match BM25
// (IDs resolvidos no Postgres). Publicacoes sem nenhum termo sao descartadas
// e professores que ficarem sem nenhuma publicacao sao excluidos do resultado.
// Sem filtro textual devolve o resultado intacto. Quando o store nao informa
// PublicationIDs (fakes antigos), mantem o comportamento anterior sem filtrar.
// O Total e decrementado pelos professores excluidos na pagina (melhor esforco
// para deriva Postgres/grafo; em sincronia nenhum professor e excluido).
func filterMatchedPublications(filters domain.Filters, result domain.Result) domain.Result {
	if filters.PublicationTitle == "" || len(filters.PublicationProfessors) == 0 {
		return result
	}
	allowed := make(map[uuid.UUID]map[uuid.UUID]struct{}, len(filters.PublicationProfessors))
	hasIDs := false
	for _, match := range filters.PublicationProfessors {
		if len(match.PublicationIDs) == 0 {
			continue
		}
		hasIDs = true
		set := make(map[uuid.UUID]struct{}, len(match.PublicationIDs))
		for _, id := range match.PublicationIDs {
			set[id] = struct{}{}
		}
		allowed[match.ProfessorID] = set
	}
	if !hasIDs {
		return result
	}
	filtered := make([]domain.Professor, 0, len(result.Items))
	for _, professor := range result.Items {
		set, ok := allowed[professor.ID]
		if !ok {
			continue
		}
		kept := make([]domain.Publication, 0, len(professor.Publications))
		for _, publication := range professor.Publications {
			if _, ok := set[publication.ID]; ok {
				kept = append(kept, publication)
			}
		}
		if len(kept) == 0 {
			continue
		}
		professor.Publications = kept
		filtered = append(filtered, professor)
	}
	dropped := len(result.Items) - len(filtered)
	result.Items = filtered
	if dropped > 0 && result.Total >= dropped {
		result.Total -= dropped
	}
	return result
}

func hasEntityFilters(filters domain.Filters) bool {
	return len(filters.KnowledgeAreas) > 0 ||
		len(filters.Organization) > 0 ||
		len(filters.OrganizationalUnits) > 0
}

// resolveTextFilters troca publication.title e theme.name pelos professores
// ranqueados por BM25. Sem os filtros devolve os filtros originais; com
// filtro e nenhum match sinaliza empty para a busca retornar vazio sem
// consultar o grafo. professor.name não precisa de resolução: é filtrado
// direto no grafo (sem BM25).
func (s *Service) resolveTextFilters(ctx context.Context, filters domain.Filters) (domain.Filters, bool, error) {
	var err error
	var empty bool

	filters, empty, err = s.resolvePublicationTitle(ctx, filters)
	if err != nil {
		return domain.Filters{}, false, err
	}
	if empty {
		return filters, true, nil
	}

	filters, empty, err = s.resolveThemeName(ctx, filters)
	if err != nil {
		return domain.Filters{}, false, err
	}
	if empty {
		return filters, true, nil
	}

	return filters, false, nil
}

// resolvePublicationTitle troca o texto de publication.title pelos
// professores ranqueados por BM25. Sem o filtro devolve os filtros originais;
// com filtro e nenhum match sinaliza empty para a busca retornar vazio sem
// consultar o grafo.
func (s *Service) resolvePublicationTitle(ctx context.Context, filters domain.Filters) (domain.Filters, bool, error) {
	if filters.PublicationTitle == "" {
		return filters, false, nil
	}
	if s.publicationTitles == nil {
		return domain.Filters{}, false, fmt.Errorf(
			"%w: filtro publication.title indisponível",
			domain.ErrUnavailable,
		)
	}

	matches, err := s.publicationTitles.MatchProfessors(ctx, filters.PublicationTitle)
	if err != nil {
		return domain.Filters{}, false, err
	}
	if len(matches) == 0 {
		return filters, true, nil
	}

	filters.PublicationProfessors = matches
	return filters, false, nil
}

// resolveThemeName troca o texto de theme.name pelos professores ranqueados
// por BM25 sobre o título dos temas. Sem o filtro devolve os filtros
// originais; com filtro e nenhum match sinaliza empty.
func (s *Service) resolveThemeName(ctx context.Context, filters domain.Filters) (domain.Filters, bool, error) {
	if filters.ThemeName == "" {
		return filters, false, nil
	}
	if s.themeNames == nil {
		return domain.Filters{}, false, fmt.Errorf(
			"%w: filtro theme.name indisponível",
			domain.ErrUnavailable,
		)
	}

	matches, err := s.themeNames.MatchProfessors(ctx, filters.ThemeName)
	if err != nil {
		return domain.Filters{}, false, err
	}
	if len(matches) == 0 {
		return filters, true, nil
	}

	filters.ThemeProfessors = matches
	return filters, false, nil
}

// filterMatchedThemes mantém apenas os temas com match BM25 (IDs resolvidos
// no Postgres). Temas sem match são descartados e professores que ficarem
// sem nenhum tema são excluídos do resultado. Sem filtro textual devolve o
// resultado intacto. Quando o store não informa ThemeIDs (fakes antigos),
// mantém o comportamento anterior sem filtrar. O Total é decrementado pelos
// professores excluídos na página (melhor esforço para deriva
// Postgres/grafo; em sincronia nenhum professor é excluído).
func filterMatchedThemes(filters domain.Filters, result domain.Result) domain.Result {
	if filters.ThemeName == "" || len(filters.ThemeProfessors) == 0 {
		return result
	}
	allowed := make(map[uuid.UUID]map[uuid.UUID]struct{}, len(filters.ThemeProfessors))
	hasIDs := false
	for _, match := range filters.ThemeProfessors {
		if len(match.ThemeIDs) == 0 {
			continue
		}
		hasIDs = true
		set := make(map[uuid.UUID]struct{}, len(match.ThemeIDs))
		for _, id := range match.ThemeIDs {
			set[id] = struct{}{}
		}
		allowed[match.ProfessorID] = set
	}
	if !hasIDs {
		return result
	}
	filtered := make([]domain.Professor, 0, len(result.Items))
	for _, professor := range result.Items {
		set, ok := allowed[professor.ID]
		if !ok {
			continue
		}
		kept := make([]domain.Theme, 0, len(professor.Themes))
		for _, theme := range professor.Themes {
			if _, ok := set[theme.ID]; ok {
				kept = append(kept, theme)
			}
		}
		if len(kept) == 0 {
			continue
		}
		professor.Themes = kept
		filtered = append(filtered, professor)
	}
	dropped := len(result.Items) - len(filtered)
	result.Items = filtered
	if dropped > 0 && result.Total >= dropped {
		result.Total -= dropped
	}
	return result
}

func (s *Service) build(input SearchInput) (domain.Filters, domain.Page, error) {
	filters := domain.Filters{}

	publicationTitle, err := parseTextFilter("publication.title", input.PublicationTitle, maxPublicationTitleLength)
	if err != nil {
		return domain.Filters{}, domain.Page{}, err
	}
	filters.PublicationTitle = publicationTitle

	professorName, err := parseTextFilter("professor.name", input.ProfessorName, maxProfessorNameLength)
	if err != nil {
		return domain.Filters{}, domain.Page{}, err
	}
	filters.ProfessorName = professorName

	if raw := strings.TrimSpace(input.ProfessorID); raw != "" {
		id, err := parseUUID("professor.id", raw)
		if err != nil {
			return domain.Filters{}, domain.Page{}, err
		}
		filters.ProfessorID = &id
	}

	themeName, err := parseTextFilter("theme.name", input.ThemeName, maxThemeNameLength)
	if err != nil {
		return domain.Filters{}, domain.Page{}, err
	}
	filters.ThemeName = themeName

	yearMin, yearMax, err := s.parsePublicationYearRange(input.PublicationYearMin, input.PublicationYearMax)
	if err != nil {
		return domain.Filters{}, domain.Page{}, err
	}
	filters.PublicationYearMin = yearMin
	filters.PublicationYearMax = yearMax

	themeCountMin, themeCountMax, err := parseThemeCountRange(input.ThemeCountMin, input.ThemeCountMax)
	if err != nil {
		return domain.Filters{}, domain.Page{}, err
	}
	filters.ThemeCountMin = themeCountMin
	filters.ThemeCountMax = themeCountMax

	sortField, sortOrder, err := parseSort(input.Sort, input.Order)
	if err != nil {
		return domain.Filters{}, domain.Page{}, err
	}
	filters.SortField = sortField
	filters.SortOrder = sortOrder

	if len(input.KnowledgeAreas) > maxKnowledgeAreas {
		return domain.Filters{}, domain.Page{}, fmt.Errorf(
			"%w: knowledge_area aceita no máximo %d valores",
			domain.ErrInvalidInput, maxKnowledgeAreas,
		)
	}
	if len(input.KnowledgeAreas) > 0 {
		filters.KnowledgeAreas = make([]uuid.UUID, 0, len(input.KnowledgeAreas))
		for _, raw := range input.KnowledgeAreas {
			id, err := parseUUID("knowledge_area", raw)
			if err != nil {
				return domain.Filters{}, domain.Page{}, err
			}
			filters.KnowledgeAreas = append(filters.KnowledgeAreas, id)
		}
	}

	available, err := parseAvailable(input.Available)
	if err != nil {
		return domain.Filters{}, domain.Page{}, err
	}
	filters.Available = available

	if len(input.Organizations) > maxOrganizations {
		return domain.Filters{}, domain.Page{}, fmt.Errorf(
			"%w: organization aceita no máximo %d valores",
			domain.ErrInvalidInput, maxOrganizations,
		)
	}
	if len(input.Organizations) > 0 {
		filters.Organization = make([]uuid.UUID, 0, len(input.Organizations))
		for _, raw := range input.Organizations {
			id, err := parseUUID("organization", raw)
			if err != nil {
				return domain.Filters{}, domain.Page{}, err
			}
			filters.Organization = append(filters.Organization, id)
		}
	}

	if len(input.OrganizationalUnits) > maxOrganizationalUnits {
		return domain.Filters{}, domain.Page{}, fmt.Errorf(
			"%w: organizational_unit aceita no máximo %d valores",
			domain.ErrInvalidInput, maxOrganizationalUnits,
		)
	}
	if len(input.OrganizationalUnits) > 0 {
		filters.OrganizationalUnits = make([]uuid.UUID, 0, len(input.OrganizationalUnits))
		for _, raw := range input.OrganizationalUnits {
			id, err := parseUUID("organizational_unit", raw)
			if err != nil {
				return domain.Filters{}, domain.Page{}, err
			}
			filters.OrganizationalUnits = append(filters.OrganizationalUnits, id)
		}
	}

	page, err := s.parsePage(input.Page, input.PageSize)
	if err != nil {
		return domain.Filters{}, domain.Page{}, err
	}

	return filters, page, nil
}

func parseUUID(field, raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, fmt.Errorf("%w: %s deve ser um UUID canônico", domain.ErrInvalidInput, field)
	}
	return id, nil
}

func parsePublicationTitle(raw string) (string, error) {
	return parseTextFilter("publication.title", raw, maxPublicationTitleLength)
}

func parseTextFilter(field, raw string, max int) (string, error) {
	title := strings.TrimSpace(raw)
	if title == "" {
		return "", nil
	}
	if utf8.RuneCountInString(title) > max {
		return "", fmt.Errorf(
			"%w: %s aceita no máximo %d caracteres",
			domain.ErrInvalidInput, field, max,
		)
	}
	return title, nil
}

func parseAvailable(raw string) (*bool, error) {
	if raw == "" {
		return nil, nil
	}
	value, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: available deve ser true ou false", domain.ErrInvalidInput)
	}
	return &value, nil
}

// parseThemeCountRange valida theme.count.min/max como inteiros >= 0.
// Ausentes significam sem limite; min > max é inválido.
func parseThemeCountRange(rawMin, rawMax string) (*int, *int, error) {
	var min, max *int
	if trimmed := strings.TrimSpace(rawMin); trimmed != "" {
		value, err := strconv.Atoi(trimmed)
		if err != nil || value < 0 {
			return nil, nil, fmt.Errorf(
				"%w: theme.count.min deve ser um inteiro maior ou igual a 0",
				domain.ErrInvalidInput,
			)
		}
		min = &value
	}
	if trimmed := strings.TrimSpace(rawMax); trimmed != "" {
		value, err := strconv.Atoi(trimmed)
		if err != nil || value < 0 {
			return nil, nil, fmt.Errorf(
				"%w: theme.count.max deve ser um inteiro maior ou igual a 0",
				domain.ErrInvalidInput,
			)
		}
		max = &value
	}
	if min != nil && max != nil && *min > *max {
		return nil, nil, fmt.Errorf(
			"%w: theme.count.min não pode ser maior que theme.count.max",
			domain.ErrInvalidInput,
		)
	}
	return min, max, nil
}

// parseSort valida sort (name|theme_count|availability) e order (asc|desc).
// Sem sort/order mantém o comportamento padrão (relevância quando houver
// filtro textual rankeado, senão nome). Informar apenas order ativa a
// ordenação explícita por nome.
func parseSort(rawSort, rawOrder string) (domain.SortField, domain.SortOrder, error) {
	field := domain.SortField(strings.ToLower(strings.TrimSpace(rawSort)))
	if field != "" && !domain.IsValidSortField(field) {
		return "", "", fmt.Errorf(
			"%w: sort deve ser name, theme_count ou availability",
			domain.ErrInvalidInput,
		)
	}
	order := domain.SortOrder(strings.ToLower(strings.TrimSpace(rawOrder)))
	if order != "" && !domain.IsValidSortOrder(order) {
		return "", "", fmt.Errorf(
			"%w: order deve ser asc ou desc",
			domain.ErrInvalidInput,
		)
	}
	if order == "" {
		order = domain.SortOrderAsc
	}
	if field == "" && strings.TrimSpace(rawOrder) != "" {
		field = domain.SortFieldName
	}
	return field, order, nil
}

// parsePublicationYearRange valida publication.year.min/max como inteiros
// em [minPublicationYear, ano atual]. Ausentes significam sem limite, exceto
// que min sem max usa o ano atual como max. min > max é inválido.
func (s *Service) parsePublicationYearRange(rawMin, rawMax string) (*int, *int, error) {
	currentYear := s.currentYear()

	var min, max *int
	if trimmed := strings.TrimSpace(rawMin); trimmed != "" {
		value, err := strconv.Atoi(trimmed)
		if err != nil || value < minPublicationYear || value > currentYear {
			return nil, nil, fmt.Errorf(
				"%w: publication.year.min deve ser um inteiro entre %d e %d",
				domain.ErrInvalidInput, minPublicationYear, currentYear,
			)
		}
		min = &value
	}
	if trimmed := strings.TrimSpace(rawMax); trimmed != "" {
		value, err := strconv.Atoi(trimmed)
		if err != nil || value < minPublicationYear || value > currentYear {
			return nil, nil, fmt.Errorf(
				"%w: publication.year.max deve ser um inteiro entre %d e %d",
				domain.ErrInvalidInput, minPublicationYear, currentYear,
			)
		}
		max = &value
	}

	if min == nil && max == nil {
		return nil, nil, nil
	}
	if min != nil && max == nil {
		max = &currentYear
	}
	if min != nil && max != nil && *min > *max {
		return nil, nil, fmt.Errorf(
			"%w: publication.year.min não pode ser maior que publication.year.max",
			domain.ErrInvalidInput,
		)
	}
	return min, max, nil
}

// filterPublicationsByYear mantém apenas as publicações com ano dentro de
// [min, max]. Publicações sem ano são descartadas e professores que ficarem
// sem nenhuma publicação são excluídos do resultado. Sem filtro devolve o
// resultado intacto.
func filterPublicationsByYear(filters domain.Filters, result domain.Result) domain.Result {
	if filters.PublicationYearMin == nil && filters.PublicationYearMax == nil {
		return result
	}
	filtered := make([]domain.Professor, 0, len(result.Items))
	for _, professor := range result.Items {
		kept := make([]domain.Publication, 0, len(professor.Publications))
		for _, publication := range professor.Publications {
			if publication.Year == nil {
				continue
			}
			if filters.PublicationYearMin != nil && *publication.Year < *filters.PublicationYearMin {
				continue
			}
			if filters.PublicationYearMax != nil && *publication.Year > *filters.PublicationYearMax {
				continue
			}
			kept = append(kept, publication)
		}
		if len(kept) == 0 {
			continue
		}
		professor.Publications = kept
		filtered = append(filtered, professor)
	}
	dropped := len(result.Items) - len(filtered)
	result.Items = filtered
	if dropped > 0 && result.Total >= dropped {
		result.Total -= dropped
	}
	return result
}

func (s *Service) parsePage(rawPage, rawPageSize string) (domain.Page, error) {
	page := domain.Page{Page: 1, PageSize: s.pageSizeDefault}

	if rawPage != "" {
		value, err := strconv.Atoi(rawPage)
		if err != nil || value < 1 {
			return domain.Page{}, fmt.Errorf("%w: page deve ser um inteiro maior ou igual a 1", domain.ErrInvalidInput)
		}
		page.Page = value
	}

	if rawPageSize != "" {
		value, err := strconv.Atoi(rawPageSize)
		if err != nil || value < 1 || value > s.pageSizeMax {
			return domain.Page{}, fmt.Errorf(
				"%w: page_size deve ser um inteiro entre 1 e %d",
				domain.ErrInvalidInput, s.pageSizeMax,
			)
		}
		page.PageSize = value
	}

	return page, nil
}
