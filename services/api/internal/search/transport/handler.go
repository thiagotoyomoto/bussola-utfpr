// Package transport expõe os endpoints HTTP do módulo de busca.
package transport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

// Service é o contrato consumido pelos handlers. *app.Service o implementa.
type Service interface {
	Search(ctx context.Context, filters domain.Filters, page domain.Page) (domain.Result, error)
}

// Handler adapta o serviço de busca para HTTP.
type Handler struct {
	svc             Service
	defaultPageSize int
}

// NewHandler cria o handler com o serviço e o tamanho de página padrão.
func NewHandler(svc Service, defaultPageSize int) *Handler {
	if defaultPageSize < 1 {
		defaultPageSize = 20
	}
	return &Handler{svc: svc, defaultPageSize: defaultPageSize}
}

// Register registra as rotas do módulo no mux informado.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /search", h.Search)
}

// Search atende GET /search.
//
// O parse dos filtros e a validação de entrada ficam para a task 06; nesta
// etapa a rota existe para fechar a composição e já devolve o envelope final
// do contrato, com data como array vazio.
func (h *Handler) Search(w http.ResponseWriter, r *http.Request) {
	page := domain.Page{Page: 1, PageSize: h.defaultPageSize}
	result, err := h.svc.Search(r.Context(), domain.Filters{}, page)
	if err != nil {
		h.writeError(w, err)
		return
	}

	data := make([]professorResponse, 0, len(result.Items))
	for _, professor := range result.Items {
		data = append(data, newProfessorResponse(professor))
	}

	h.writeJSON(w, http.StatusOK, searchResponse{
		Metadata: metadataResponse{
			Total:    result.Total,
			Page:     page.Page,
			PageSize: page.PageSize,
		},
		Data: data,
	})
}

// --- Helpers ---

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

	h.writeJSON(w, status, map[string]string{"error": message})
}

// --- Contratos JSON ---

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
