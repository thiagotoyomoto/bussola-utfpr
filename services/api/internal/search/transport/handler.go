package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/form/v4"
	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/search/app"
	"br.edu.utfpr.bussola/api/internal/search/domain"
)

var queryDecoder = form.NewDecoder()

var nonRepeatableParams = []string{
	"available",
	"order",
	"page",
	"page_size",
	"publication.title",
	"publication.year.min",
	"publication.year.max",
	"professor.name",
	"professor.id",
	"sort",
	"theme.count.max",
	"theme.count.min",
	"theme.name",
}

// searchQueryForm espelha os parâmetros de GET /search/v1/list (e /graph).
// O decoder do go-playground/form preenche os campos a partir da query string;
// a validação/normalização fica na camada app.
type searchQueryForm struct {
	KnowledgeAreas      []string `form:"knowledge_area"`
	Available           string   `form:"available"`
	Organizations       []string `form:"organization"`
	OrganizationalUnits []string `form:"organizational_unit"`
	PublicationTitle    string   `form:"publication.title"`
	PublicationYearMin  string   `form:"publication.year.min"`
	PublicationYearMax  string   `form:"publication.year.max"`
	ProfessorName       string   `form:"professor.name"`
	ProfessorID         string   `form:"professor.id"`
	ThemeName           string   `form:"theme.name"`
	ThemeCountMin       string   `form:"theme.count.min"`
	ThemeCountMax       string   `form:"theme.count.max"`
	Sort                string   `form:"sort"`
	Order               string   `form:"order"`
	Page                string   `form:"page"`
	PageSize            string   `form:"page_size"`
}

// knownQueryParams restringe a decodificação às chaves conhecidas. Isso
// preserva o contrato de ignorar parâmetros desconhecidos e evita que chaves
// com colchetes malformados cheguem ao parser interno do go-playground/form.
var knownQueryParams = []string{
	"knowledge_area",
	"available",
	"organization",
	"organizational_unit",
	"publication.title",
	"publication.year.min",
	"publication.year.max",
	"professor.name",
	"professor.id",
	"theme.name",
	"theme.count.min",
	"theme.count.max",
	"sort",
	"order",
	"page",
	"page_size",
}

type Service interface {
	Search(ctx context.Context, input app.SearchInput) (domain.Result, error)
	SearchGraph(ctx context.Context, input app.SearchInput) (domain.Result, error)
}

type Handler struct {
	svc             Service
	defaultPageSize int
}

func NewHandler(svc Service, defaultPageSize int) *Handler {
	if defaultPageSize < 1 {
		defaultPageSize = 20
	}
	return &Handler{svc: svc, defaultPageSize: defaultPageSize}
}

func (h *Handler) Register(r chi.Router) {
	r.Route("/search", func(r chi.Router) {
		h.registerV1(r)
	})
}

func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	h.Register(r)
	return r
}

func (h *Handler) registerV1(r chi.Router) {
	r.Route("/v1", func(r chi.Router) {
		r.Get("/", h.Search)
		r.Get("/list", h.Search)
		r.Get("/graph", h.SearchGraph)
	})
}

func (h *Handler) Search(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		h.writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: http.StatusText(http.StatusMethodNotAllowed)})
		return
	}

	input, err := h.parseInput(r.URL.Query())
	if err != nil {
		h.writeError(w, err)
		return
	}

	result, err := h.svc.Search(r.Context(), input)
	if err != nil {
		h.writeError(w, err)
		return
	}

	page, pageSize := effectivePage(input)

	data := make([]professorResponse, 0, len(result.Items))
	for _, professor := range result.Items {
		data = append(data, newProfessorResponse(professor))
	}

	h.writeJSON(w, http.StatusOK, searchResponse{
		Metadata: metadataResponse{
			Total:    result.Total,
			Page:     page,
			PageSize: pageSize,
		},
		Data: data,
	})
}

func (h *Handler) SearchGraph(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		h.writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: http.StatusText(http.StatusMethodNotAllowed)})
		return
	}

	input, err := h.parseInput(r.URL.Query())
	if err != nil {
		h.writeError(w, err)
		return
	}

	result, err := h.svc.SearchGraph(r.Context(), input)
	if err != nil {
		h.writeError(w, err)
		return
	}

	page, pageSize := effectivePage(input)

	h.writeJSON(w, http.StatusOK, graphResponse{
		Metadata: metadataResponse{
			Total:    result.Total,
			Page:     page,
			PageSize: pageSize,
		},
		Data: newGraphData(result),
	})
}

func (h *Handler) parseInput(query url.Values) (app.SearchInput, error) {
	for _, key := range nonRepeatableParams {
		if len(query[key]) > 1 {
			return app.SearchInput{}, fmt.Errorf(
				"%w: %s não pode ser repetido", domain.ErrInvalidInput, key,
			)
		}
	}

	formValues := searchQueryForm{
		Page:     "1",
		PageSize: strconv.Itoa(h.defaultPageSize),
	}
	if err := queryDecoder.Decode(&formValues, filterKnownQuery(query)); err != nil {
		return app.SearchInput{}, fmt.Errorf(
			"%w: parâmetros inválidos: %v", domain.ErrInvalidInput, err,
		)
	}

	return app.SearchInput{
		KnowledgeAreas:      formValues.KnowledgeAreas,
		Available:           formValues.Available,
		Organizations:       formValues.Organizations,
		OrganizationalUnits: formValues.OrganizationalUnits,
		PublicationTitle:    formValues.PublicationTitle,
		PublicationYearMin:  formValues.PublicationYearMin,
		PublicationYearMax:  formValues.PublicationYearMax,
		ProfessorName:       formValues.ProfessorName,
		ProfessorID:         formValues.ProfessorID,
		ThemeName:           formValues.ThemeName,
		ThemeCountMin:       formValues.ThemeCountMin,
		ThemeCountMax:       formValues.ThemeCountMax,
		Sort:                formValues.Sort,
		Order:               formValues.Order,
		Page:                formValues.Page,
		PageSize:            formValues.PageSize,
	}, nil
}

func filterKnownQuery(query url.Values) url.Values {
	filtered := make(url.Values, len(knownQueryParams))
	for _, key := range knownQueryParams {
		if values, ok := query[key]; ok {
			filtered[key] = append([]string(nil), values...)
		}
	}
	return filtered
}

func effectivePage(input app.SearchInput) (int, int) {
	page := 1
	if value, err := strconv.Atoi(input.Page); err == nil && value >= 1 {
		page = value
	}

	pageSize := 20
	if value, err := strconv.Atoi(input.PageSize); err == nil && value >= 1 {
		pageSize = value
	}

	return page, pageSize
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (h *Handler) writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	message := http.StatusText(status)

	switch {
	case errors.Is(err, domain.ErrInvalidInput):
		status = http.StatusBadRequest
		message = err.Error()
	case errors.Is(err, domain.ErrUnavailable):
		status = http.StatusServiceUnavailable
		message = http.StatusText(status)
	case errors.Is(err, domain.ErrTimeout):
		status = http.StatusGatewayTimeout
		message = http.StatusText(status)
	}

	h.writeJSON(w, status, errorResponse{Error: message})
}

type errorResponse struct {
	Error string `json:"error"`
}

type searchResponse struct {
	Metadata metadataResponse    `json:"metadata"`
	Data     []professorResponse `json:"data"`
}

type metadataResponse struct {
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}

type organizationResponse struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	InstitutionID   string `json:"institution_id"`
	InstitutionName string `json:"institution_name"`
}

type knowledgeAreaResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type themeResponse struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type publicationResponse struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Details  string  `json:"details"`
	Category string  `json:"category"`
	Year     *int    `json:"year"`
	DOI      *string `json:"doi"`
}

type professorResponse struct {
	ID             string                  `json:"id"`
	Name           string                  `json:"name"`
	Organizations  []organizationResponse  `json:"organizations"`
	KnowledgeAreas []knowledgeAreaResponse `json:"knowledge_areas"`
	Themes         []themeResponse         `json:"themes"`
	Publications   []publicationResponse   `json:"publications"`
	Available      *bool                   `json:"available"`
	Availability   *availabilityResponse   `json:"availability"`
	LattesURL      string                  `json:"lattes_url,omitempty"`
}

// availabilityResponse expõe o registro de disponibilidade do período de
// exibição: status novo (available|unavailable), booleano derivado e temas
// vinculados ao registro.
type availabilityResponse struct {
	ID             string   `json:"id"`
	AcademicTermID string   `json:"academic_term_id"`
	Status         string   `json:"status"`
	Available      bool     `json:"available"`
	ThemeIDs       []string `json:"theme_ids"`
}

func newAvailabilityResponse(availability *domain.Availability) *availabilityResponse {
	if availability == nil {
		return nil
	}
	themeIDs := make([]string, 0, len(availability.ThemeIDs))
	for _, themeID := range availability.ThemeIDs {
		themeIDs = append(themeIDs, themeID.String())
	}
	return &availabilityResponse{
		ID:             availability.ID.String(),
		AcademicTermID: availability.AcademicTermID.String(),
		Status:         string(availability.Status),
		Available:      availability.Available,
		ThemeIDs:       themeIDs,
	}
}

func newProfessorResponse(professor domain.Professor) professorResponse {
	organizations := make([]organizationResponse, 0, len(professor.Organizations))
	for _, organization := range professor.Organizations {
		organizations = append(organizations, organizationResponse{
			ID:              organization.ID.String(),
			Name:            organization.Name,
			InstitutionID:   organization.InstitutionID.String(),
			InstitutionName: organization.InstitutionName,
		})
	}

	knowledgeAreas := make([]knowledgeAreaResponse, 0, len(professor.KnowledgeAreas))
	for _, knowledgeArea := range professor.KnowledgeAreas {
		knowledgeAreas = append(knowledgeAreas, knowledgeAreaResponse{
			ID:   knowledgeArea.ID.String(),
			Name: knowledgeArea.Name,
			Path: knowledgeArea.Path,
		})
	}

	themes := make([]themeResponse, 0, len(professor.Themes))
	for _, theme := range professor.Themes {
		themes = append(themes, themeResponse{
			ID:          theme.ID.String(),
			Title:       theme.Title,
			Description: theme.Description,
		})
	}

	publications := make([]publicationResponse, 0, len(professor.Publications))
	for _, publication := range professor.Publications {
		publications = append(publications, publicationResponse{
			ID:       publication.ID.String(),
			Title:    publication.Title,
			Details:  publication.Details,
			Category: publication.Category,
			Year:     publication.Year,
			DOI:      publication.DOI,
		})
	}

	return professorResponse{
		ID:             professor.ID.String(),
		Name:           professor.Name,
		Organizations:  organizations,
		KnowledgeAreas: knowledgeAreas,
		Themes:         themes,
		Publications:   publications,
		Available:      professor.Available,
		Availability:   newAvailabilityResponse(professor.Availability),
		LattesURL:      professor.LattesURL,
	}
}

const (
	graphNodeProfessor          = "professor"
	graphNodeOrganizationalUnit = "organizational_unit"
	graphNodeOrganization       = "organization"
	graphNodeKnowledgeArea      = "knowledge_area"
	graphNodeTccTheme           = "tcc_theme"
	graphNodeAvailability       = "availability"
	graphNodePublication        = "publication"

	graphEdgeFacultyMemberIn      = "facultyMemberIn"
	graphEdgeOrganizationalUnitOf = "organizationalUnitOf"
	graphEdgeHasKnowledgeArea     = "hasKnowledgeArea"
	graphEdgeHasTccTheme          = "hasTccTheme"
	graphEdgeHasAvailability      = "hasAvailability"
	graphEdgeHasPublication       = "hasPublication"
)

type graphNode struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Label string `json:"label"`
	Name  string `json:"name,omitempty"`
	Path  string `json:"path,omitempty"`
}

type graphEdge struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Target string `json:"target"`
	Label  string `json:"label"`
}

type graphData struct {
	Nodes []graphNode `json:"nodes"`
	Edges []graphEdge `json:"edges"`
}

type graphResponse struct {
	Metadata metadataResponse `json:"metadata"`
	Data     graphData        `json:"data"`
}

func newGraphData(result domain.Result) graphData {
	nodes := make([]graphNode, 0, len(result.Items)*3)
	edges := make([]graphEdge, 0, len(result.Items)*3)
	seenNodes := make(map[string]struct{}, len(result.Items)*3)
	seenEdges := make(map[string]struct{}, len(result.Items)*3)

	addNode := func(node graphNode) {
		if _, duplicate := seenNodes[node.ID]; duplicate {
			return
		}
		seenNodes[node.ID] = struct{}{}
		nodes = append(nodes, node)
	}
	addEdge := func(source, target, label string) {
		id := source + "-" + target
		if _, duplicate := seenEdges[id]; duplicate {
			return
		}
		seenEdges[id] = struct{}{}
		edges = append(edges, graphEdge{ID: id, Source: source, Target: target, Label: label})
	}

	for _, professor := range result.Items {
		professorID := professor.ID.String()
		addNode(graphNode{
			ID:    professorID,
			Type:  graphNodeProfessor,
			Label: professor.Name,
		})

		for _, organization := range professor.Organizations {
			unitID := organization.ID.String()
			unitLabel := organization.Abbreviation
			if unitLabel == "" {
				unitLabel = organization.Name
			}
			addNode(graphNode{
				ID:    unitID,
				Type:  graphNodeOrganizationalUnit,
				Label: unitLabel,
			})
			addEdge(professorID, unitID, graphEdgeFacultyMemberIn)

			if organization.InstitutionID != uuid.Nil {
				institutionID := organization.InstitutionID.String()
				addNode(graphNode{
					ID:    institutionID,
					Type:  graphNodeOrganization,
					Label: organization.InstitutionName,
				})
				addEdge(unitID, institutionID, graphEdgeOrganizationalUnitOf)
			}
		}

		for _, area := range professor.KnowledgeAreas {
			areaID := area.ID.String()
			addNode(graphNode{
				ID:    areaID,
				Type:  graphNodeKnowledgeArea,
				Label: area.Name,
			})
			addEdge(professorID, areaID, graphEdgeHasKnowledgeArea)
		}

		for _, theme := range professor.Themes {
			themeID := theme.ID.String()
			addNode(graphNode{
				ID:    themeID,
				Type:  graphNodeTccTheme,
				Label: theme.Title,
			})
			addEdge(professorID, themeID, graphEdgeHasTccTheme)
		}

		for _, publication := range professor.Publications {
			publicationID := publication.ID.String()
			label := publication.Title
			if label == "" {
				label = publicationID
			}
			addNode(graphNode{
				ID:    publicationID,
				Type:  graphNodePublication,
				Label: label,
			})
			addEdge(professorID, publicationID, graphEdgeHasPublication)
		}

		if professor.Availability != nil {
			availabilityID := professor.Availability.ID.String()
			addNode(graphNode{
				ID:    availabilityID,
				Type:  graphNodeAvailability,
				Label: string(professor.Availability.Status),
			})
			addEdge(professorID, availabilityID, graphEdgeHasAvailability)
		}
	}

	for _, node := range result.FilterGraph.Nodes {
		label := node.Name
		if node.Kind == domain.FilterNodeOrganizationalUnit && node.Abbreviation != "" {
			label = node.Abbreviation
		}
		if label == "" {
			label = node.ID.String()
		}
		entry := graphNode{
			ID:    node.ID.String(),
			Type:  string(node.Kind),
			Label: label,
		}
		addNode(entry)
	}

	for _, link := range result.FilterGraph.Links {
		addEdge(link.From.String(), link.To.String(), link.Label)
	}

	return graphData{Nodes: nodes, Edges: edges}
}
