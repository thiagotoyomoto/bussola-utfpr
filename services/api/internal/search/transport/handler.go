// Package transport expõe os endpoints HTTP do módulo de busca.
package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"br.edu.utfpr.bussola/api/internal/search/app"
	"br.edu.utfpr.bussola/api/internal/search/domain"
)

// nonRepeatableParams são os parâmetros que aceitam apenas um valor por
// requisição. A repetição é rejeitada com 400 antes de chegar ao caso de uso.
var nonRepeatableParams = []string{
	"name",
	"available",
	"institution",
	"organization",
	"page",
	"page_size",
}

// Service é o contrato consumido pelos handlers. *app.Service o implementa.
type Service interface {
	Search(ctx context.Context, input app.SearchInput) (domain.Result, error)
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
	mux.HandleFunc("GET /search/v1", h.Search)
}

// Search atende GET /search/v1. O parse dos parâmetros é estrito: parâmetros
// repetidos (exceto knowledge_area) devolvem 400 e parâmetros desconhecidos são
// ignorados. A validação de UUIDs, booleano e paginação é delegada ao caso de
// uso, que devolve domain.ErrInvalidInput.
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

// parseInput converte a query string no contrato do caso de uso. Os defaults de
// page/page_size já são aplicados aqui para que a resposta reflita exatamente a
// paginação usada na consulta.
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

// effectivePage devolve a paginação usada na resposta. Os valores já foram
// validados pelo caso de uso; o fallback protege apenas contra um Service que
// não aplique o contrato.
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

// --- Helpers ---

func (h *Handler) writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// writeError mapeia os erros do módulo para o contrato HTTP. Apenas
// ErrInvalidInput expõe a mensagem detalhada; indisponibilidade, timeout e
// erros inesperados não vazam detalhes internos.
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

// --- Contratos JSON ---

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
