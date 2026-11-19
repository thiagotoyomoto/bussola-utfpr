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

	"br.edu.utfpr.bussola/api/internal/search/app"
	"br.edu.utfpr.bussola/api/internal/search/domain"
)

var nonRepeatableParams = []string{
	"name",
	"available",
	"institution",
	"organization",
	"page",
	"page_size",
}

type Service interface {
	Search(ctx context.Context, input app.SearchInput) (domain.Result, error)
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

// Register monta as rotas do módulo search no roteador compartilhado.
// O versionamento usa subrouters chi: /search -> /v1. O chi casa tanto
// /search/v1 quanto /search/v1/ para o GET raiz da v1.
func (h *Handler) Register(r chi.Router) {
	r.Route("/search", func(r chi.Router) {
		h.registerV1(r)
	})
}

// Routes devolve um roteador standalone do módulo search, para rodar
// como microsserviço sem mudar código.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	h.Register(r)
	return r
}

func (h *Handler) registerV1(r chi.Router) {
	r.Route("/v1", func(r chi.Router) {
		r.Get("/", h.Search)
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

func (h *Handler) parseInput(query url.Values) (app.SearchInput, error) {
	for _, key := range nonRepeatableParams {
		if len(query[key]) > 1 {
			return app.SearchInput{}, fmt.Errorf(
				"%w: %s não pode ser repetido", domain.ErrInvalidInput, key,
			)
		}
	}

	return app.SearchInput{
		Name:           query.Get("name"),
		KnowledgeAreas: append([]string(nil), query["knowledge_area"]...),
		Available:      query.Get("available"),
		Institution:    query.Get("institution"),
		Organization:   query.Get("organization"),
		Page:           valueOrDefault(query, "page", "1"),
		PageSize:       valueOrDefault(query, "page_size", strconv.Itoa(h.defaultPageSize)),
	}, nil
}

func valueOrDefault(query url.Values, key, fallback string) string {
	if !query.Has(key) {
		return fallback
	}
	return query.Get(key)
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

type professorResponse struct {
	ID             string                  `json:"id"`
	Name           string                  `json:"name"`
	Organizations  []organizationResponse  `json:"organizations"`
	KnowledgeAreas []knowledgeAreaResponse `json:"knowledge_areas"`
	Available      *bool                   `json:"available"`
	MaxStudents    *int                    `json:"max_students"`
	LattesURL      string                  `json:"lattes_url,omitempty"`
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

	return professorResponse{
		ID:             professor.ID.String(),
		Name:           professor.Name,
		Organizations:  organizations,
		KnowledgeAreas: knowledgeAreas,
		Available:      professor.Available,
		MaxStudents:    professor.MaxStudents,
		LattesURL:      professor.LattesURL,
	}
}
