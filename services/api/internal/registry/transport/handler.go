// Package transport expõe os endpoints HTTP do módulo registry.
package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

// Service é o contrato consumido pelos handlers. *app.Service o implementa.
type Service interface {
	ListOrganizations(ctx context.Context) ([]domain.Organization, error)
	GetOrganization(ctx context.Context, id uuid.UUID) (*domain.Organization, error)
	CreateOrganization(ctx context.Context, input domain.OrganizationCreate) (*domain.Organization, error)
	UpdateOrganization(ctx context.Context, id uuid.UUID, patch domain.OrganizationPatch) (*domain.Organization, error)

	ListAcademicTerms(ctx context.Context, organizationID uuid.UUID) ([]domain.AcademicTerm, error)
	GetAcademicTerm(ctx context.Context, organizationID, academicTermID uuid.UUID) (*domain.AcademicTerm, error)
	CreateAcademicTerm(ctx context.Context, organizationID uuid.UUID, input domain.AcademicTermCreate) (*domain.AcademicTerm, error)
	UpdateAcademicTerm(ctx context.Context, organizationID, academicTermID uuid.UUID, patch domain.AcademicTermPatch) (*domain.AcademicTerm, error)

	ListOrganizationalUnitTypes(ctx context.Context, organizationID uuid.UUID) ([]domain.OrganizationalUnitType, error)
	CreateOrganizationalUnitType(ctx context.Context, organizationID uuid.UUID, input domain.OrganizationalUnitTypeCreate) (*domain.OrganizationalUnitType, error)
	DeleteOrganizationalUnitType(ctx context.Context, organizationID, organizationalUnitTypeID uuid.UUID) error

	ListOrganizationalUnits(ctx context.Context, organizationID uuid.UUID) ([]domain.OrganizationalUnit, error)
	GetOrganizationalUnit(ctx context.Context, organizationID, organizationalUnitID uuid.UUID) (*domain.OrganizationalUnit, error)
	CreateOrganizationalUnit(ctx context.Context, organizationID uuid.UUID, input domain.OrganizationalUnitCreate) (*domain.OrganizationalUnit, error)
	UpdateOrganizationalUnit(ctx context.Context, organizationID, organizationalUnitID uuid.UUID, patch domain.OrganizationalUnitPatch) (*domain.OrganizationalUnit, error)

	ListProfessors(ctx context.Context) ([]domain.Professor, error)
	GetProfessor(ctx context.Context, id uuid.UUID) (*domain.Professor, error)
	CreateProfessor(ctx context.Context, input domain.ProfessorCreate) (*domain.Professor, error)
	UpdateProfessor(ctx context.Context, id uuid.UUID, patch domain.ProfessorPatch) (*domain.Professor, error)

	ListThemes(ctx context.Context, professorID uuid.UUID) ([]domain.Theme, error)
	GetTheme(ctx context.Context, professorID, themeID uuid.UUID) (*domain.Theme, error)
	CreateTheme(ctx context.Context, professorID uuid.UUID, input domain.ThemeCreate) (*domain.Theme, error)
	UpdateTheme(ctx context.Context, professorID, themeID uuid.UUID, patch domain.ThemePatch) (*domain.Theme, error)
}

// Handler adapta o serviço para HTTP.
type Handler struct {
	svc Service
}

func NewHandler(svc Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /registry/v1/organization", h.listOrganizations)
	mux.HandleFunc("POST /registry/v1/organization", h.createOrganization)
	mux.HandleFunc("GET /registry/v1/organization/{organization_id}", h.getOrganization)
	mux.HandleFunc("PATCH /registry/v1/organization/{organization_id}", h.updateOrganization)

	mux.HandleFunc("GET /registry/v1/organization/{organization_id}/organizational-unit-type", h.listOrganizationalUnitTypes)
	mux.HandleFunc("POST /registry/v1/organization/{organization_id}/organizational-unit-type", h.createOrganizationalUnitType)
	mux.HandleFunc("DELETE /registry/v1/organization/{organization_id}/organizational-unit-type/{organizational_unit_type_id}", h.deleteOrganizationalUnitType)

	mux.HandleFunc("GET /registry/v1/organization/{organization_id}/academic-term", h.listAcademicTerms)
	mux.HandleFunc("POST /registry/v1/organization/{organization_id}/academic-term", h.createAcademicTerm)
	mux.HandleFunc("GET /registry/v1/organization/{organization_id}/academic-term/{academic_term_id}", h.getAcademicTerm)
	mux.HandleFunc("PATCH /registry/v1/organization/{organization_id}/academic-term/{academic_term_id}", h.updateAcademicTerm)

	mux.HandleFunc("GET /registry/v1/organization/{organization_id}/organizational-unit", h.listOrganizationalUnits)
	mux.HandleFunc("POST /registry/v1/organization/{organization_id}/organizational-unit", h.createOrganizationalUnit)
	mux.HandleFunc("GET /registry/v1/organization/{organization_id}/organizational-unit/{organizational_unit_id}", h.getOrganizationalUnit)
	mux.HandleFunc("PATCH /registry/v1/organization/{organization_id}/organizational-unit/{organizational_unit_id}", h.updateOrganizationalUnit)

	mux.HandleFunc("GET /registry/v1/professor", h.listProfessors)
	mux.HandleFunc("POST /registry/v1/professor", h.createProfessor)
	mux.HandleFunc("GET /registry/v1/professor/{professor_id}", h.getProfessor)
	mux.HandleFunc("PATCH /registry/v1/professor/{professor_id}", h.updateProfessor)

	mux.HandleFunc("GET /registry/v1/professor/{professor_id}/theme", h.listThemes)
	mux.HandleFunc("POST /registry/v1/professor/{professor_id}/theme", h.createTheme)
	mux.HandleFunc("GET /registry/v1/professor/{professor_id}/theme/{theme_id}", h.getTheme)
	mux.HandleFunc("PATCH /registry/v1/professor/{professor_id}/theme/{theme_id}", h.updateTheme)
}

// --- Organizações ---

func (h *Handler) listOrganizations(w http.ResponseWriter, r *http.Request) {
	organizations, err := h.svc.ListOrganizations(r.Context())
	if err != nil {
		h.writeError(w, err)
		return
	}
	response := make([]organizationResponse, 0, len(organizations))
	for _, organization := range organizations {
		response = append(response, newOrganizationResponse(organization))
	}
	h.writeJSON(w, http.StatusOK, response)
}

func (h *Handler) getOrganization(w http.ResponseWriter, r *http.Request) {
	id, err := pathUUID(r, "organization_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	organization, err := h.svc.GetOrganization(r.Context(), id)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newOrganizationResponse(*organization))
}

func (h *Handler) createOrganization(w http.ResponseWriter, r *http.Request) {
	var request organizationRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	if request.Kind == nil {
		h.writeError(w, fmt.Errorf("%w: kind é obrigatório", domain.ErrInvalidInput))
		return
	}
	if request.Name == nil {
		h.writeError(w, fmt.Errorf("%w: name é obrigatório", domain.ErrInvalidInput))
		return
	}
	input := domain.OrganizationCreate{
		Kind: *request.Kind,
		Name: *request.Name,
	}
	if request.Acronym != nil {
		input.Acronym = *request.Acronym
	}
	if request.Description != nil {
		input.Description = *request.Description
	}
	organization, err := h.svc.CreateOrganization(r.Context(), input)
	if err != nil {
		h.writeError(w, err)
		return
	}
	w.Header().Set("Location", "/registry/v1/organization/"+organization.ID.String())
	h.writeJSON(w, http.StatusCreated, newOrganizationResponse(*organization))
}

func (h *Handler) updateOrganization(w http.ResponseWriter, r *http.Request) {
	id, err := pathUUID(r, "organization_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request organizationRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	organization, err := h.svc.UpdateOrganization(
		r.Context(), id, domain.OrganizationPatch{
			Kind:        request.Kind,
			Name:        request.Name,
			Acronym:     request.Acronym,
			Description: request.Description,
		},
	)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newOrganizationResponse(*organization))
}

// --- Tipos de unidade organizacional ---

func (h *Handler) listOrganizationalUnitTypes(w http.ResponseWriter, r *http.Request) {
	organizationID, err := pathUUID(r, "organization_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	organization, err := h.svc.GetOrganization(r.Context(), organizationID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	types, err := h.svc.ListOrganizationalUnitTypes(r.Context(), organizationID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	items := make([]organizationalUnitTypeResponse, 0, len(types))
	for _, unitType := range types {
		items = append(items, newOrganizationalUnitTypeResponse(unitType))
	}
	h.writeJSON(w, http.StatusOK, organizationalUnitTypeListResponse{
		OrganizationID:   organizationID.String(),
		OrganizationKind: organization.Kind,
		Items:            items,
	})
}

func (h *Handler) createOrganizationalUnitType(w http.ResponseWriter, r *http.Request) {
	organizationID, err := pathUUID(r, "organization_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request organizationalUnitTypeRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	if request.Name == nil {
		h.writeError(w, fmt.Errorf("%w: name é obrigatório", domain.ErrInvalidInput))
		return
	}
	unitType, err := h.svc.CreateOrganizationalUnitType(r.Context(), organizationID, domain.OrganizationalUnitTypeCreate{
		Name:         *request.Name,
		ParentTypeID: request.ParentTypeID,
	})
	if err != nil {
		h.writeError(w, err)
		return
	}
	w.Header().Set(
		"Location",
		"/registry/v1/organization/"+organizationID.String()+"/organizational-unit-type/"+unitType.ID.String(),
	)
	h.writeJSON(w, http.StatusCreated, newOrganizationalUnitTypeResponse(*unitType))
}

func (h *Handler) deleteOrganizationalUnitType(w http.ResponseWriter, r *http.Request) {
	organizationID, err := pathUUID(r, "organization_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	unitTypeID, err := pathUUID(r, "organizational_unit_type_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	if err := h.svc.DeleteOrganizationalUnitType(r.Context(), organizationID, unitTypeID); err != nil {
		h.writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Períodos letivos ---

func (h *Handler) listAcademicTerms(w http.ResponseWriter, r *http.Request) {
	organizationID, err := pathUUID(r, "organization_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	terms, err := h.svc.ListAcademicTerms(r.Context(), organizationID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	response := make([]academicTermResponse, 0, len(terms))
	for _, term := range terms {
		response = append(response, newAcademicTermResponse(term))
	}
	h.writeJSON(w, http.StatusOK, response)
}

func (h *Handler) getAcademicTerm(w http.ResponseWriter, r *http.Request) {
	organizationID, termID, err := academicTermIDs(r)
	if err != nil {
		h.writeError(w, err)
		return
	}
	term, err := h.svc.GetAcademicTerm(r.Context(), organizationID, termID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newAcademicTermResponse(*term))
}

func (h *Handler) createAcademicTerm(w http.ResponseWriter, r *http.Request) {
	organizationID, err := pathUUID(r, "organization_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request academicTermRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	if request.Year == nil || request.Term == nil || request.Name == nil ||
		request.StartsOn == nil || request.EndsOn == nil {
		h.writeError(w, fmt.Errorf(
			"%w: year, term, name, starts_on e ends_on são obrigatórios",
			domain.ErrInvalidInput,
		))
		return
	}
	startsOn, err := parseDate(*request.StartsOn)
	if err != nil {
		h.writeError(w, err)
		return
	}
	endsOn, err := parseDate(*request.EndsOn)
	if err != nil {
		h.writeError(w, err)
		return
	}
	term, err := h.svc.CreateAcademicTerm(r.Context(), organizationID, domain.AcademicTermCreate{
		Year:     *request.Year,
		Term:     *request.Term,
		Name:     *request.Name,
		StartsOn: startsOn,
		EndsOn:   endsOn,
	})
	if err != nil {
		h.writeError(w, err)
		return
	}
	w.Header().Set(
		"Location",
		"/registry/v1/organization/"+organizationID.String()+"/academic-term/"+term.ID.String(),
	)
	h.writeJSON(w, http.StatusCreated, newAcademicTermResponse(*term))
}

func (h *Handler) updateAcademicTerm(w http.ResponseWriter, r *http.Request) {
	organizationID, termID, err := academicTermIDs(r)
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request academicTermRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	patch := domain.AcademicTermPatch{
		Year: request.Year,
		Term: request.Term,
		Name: request.Name,
	}
	if request.StartsOn != nil {
		startsOn, err := parseDate(*request.StartsOn)
		if err != nil {
			h.writeError(w, err)
			return
		}
		patch.StartsOn = &startsOn
	}
	if request.EndsOn != nil {
		endsOn, err := parseDate(*request.EndsOn)
		if err != nil {
			h.writeError(w, err)
			return
		}
		patch.EndsOn = &endsOn
	}
	term, err := h.svc.UpdateAcademicTerm(r.Context(), organizationID, termID, patch)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newAcademicTermResponse(*term))
}

// --- Unidades organizacionais ---

func (h *Handler) listOrganizationalUnits(w http.ResponseWriter, r *http.Request) {
	organizationID, err := pathUUID(r, "organization_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	units, err := h.svc.ListOrganizationalUnits(r.Context(), organizationID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	response := make([]organizationalUnitResponse, 0, len(units))
	for _, unit := range units {
		response = append(response, newOrganizationalUnitResponse(unit))
	}
	h.writeJSON(w, http.StatusOK, response)
}

func (h *Handler) getOrganizationalUnit(w http.ResponseWriter, r *http.Request) {
	organizationID, err := pathUUID(r, "organization_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	unitID, err := pathUUID(r, "organizational_unit_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	unit, err := h.svc.GetOrganizationalUnit(r.Context(), organizationID, unitID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newOrganizationalUnitResponse(*unit))
}

func (h *Handler) createOrganizationalUnit(w http.ResponseWriter, r *http.Request) {
	organizationID, err := pathUUID(r, "organization_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request organizationalUnitRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	if request.TypeID == nil {
		h.writeError(w, fmt.Errorf("%w: type_id é obrigatório", domain.ErrInvalidInput))
		return
	}
	if request.Name == nil {
		h.writeError(w, fmt.Errorf("%w: name é obrigatório", domain.ErrInvalidInput))
		return
	}
	input := domain.OrganizationalUnitCreate{
		TypeID:   *request.TypeID,
		ParentID: request.ParentID,
		Name:     *request.Name,
	}
	if request.Acronym != nil {
		input.Acronym = *request.Acronym
	}
	if request.Description != nil {
		input.Description = *request.Description
	}
	unit, err := h.svc.CreateOrganizationalUnit(r.Context(), organizationID, input)
	if err != nil {
		h.writeError(w, err)
		return
	}
	w.Header().Set(
		"Location",
		"/registry/v1/organization/"+organizationID.String()+"/organizational-unit/"+unit.ID.String(),
	)
	h.writeJSON(w, http.StatusCreated, newOrganizationalUnitResponse(*unit))
}

func (h *Handler) updateOrganizationalUnit(w http.ResponseWriter, r *http.Request) {
	organizationID, err := pathUUID(r, "organization_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	unitID, err := pathUUID(r, "organizational_unit_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request organizationalUnitRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	unit, err := h.svc.UpdateOrganizationalUnit(
		r.Context(), organizationID, unitID, domain.OrganizationalUnitPatch{Name: request.Name},
	)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newOrganizationalUnitResponse(*unit))
}

// --- Professores ---

func (h *Handler) listProfessors(w http.ResponseWriter, r *http.Request) {
	professors, err := h.svc.ListProfessors(r.Context())
	if err != nil {
		h.writeError(w, err)
		return
	}
	response := make([]professorResponse, 0, len(professors))
	for _, professor := range professors {
		response = append(response, newProfessorResponse(professor))
	}
	h.writeJSON(w, http.StatusOK, response)
}

func (h *Handler) getProfessor(w http.ResponseWriter, r *http.Request) {
	id, err := pathUUID(r, "professor_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	professor, err := h.svc.GetProfessor(r.Context(), id)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newProfessorResponse(*professor))
}

func (h *Handler) createProfessor(w http.ResponseWriter, r *http.Request) {
	var request professorCreateRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	if request.OrganizationalUnitID == nil {
		h.writeError(w, fmt.Errorf("%w: organizational_unit_id é obrigatório", domain.ErrInvalidInput))
		return
	}
	if request.FullName == nil {
		h.writeError(w, fmt.Errorf("%w: full_name é obrigatório", domain.ErrInvalidInput))
		return
	}
	professor, err := h.svc.CreateProfessor(r.Context(), domain.ProfessorCreate{
		OrganizationalUnitID: *request.OrganizationalUnitID,
		FullName:             *request.FullName,
	})
	if err != nil {
		h.writeError(w, err)
		return
	}
	w.Header().Set("Location", "/registry/v1/professor/"+professor.ID.String())
	h.writeJSON(w, http.StatusCreated, newProfessorResponse(*professor))
}

func (h *Handler) updateProfessor(w http.ResponseWriter, r *http.Request) {
	professorID, err := pathUUID(r, "professor_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request professorRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	professor, err := h.svc.UpdateProfessor(r.Context(), professorID, domain.ProfessorPatch{
		OrganizationalUnitID: request.OrganizationalUnitID,
		FullName:             request.FullName,
		Availability:         request.Availability.toPatch(),
	})
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newProfessorResponse(*professor))
}

// --- Temas de TCC ---

func (h *Handler) listThemes(w http.ResponseWriter, r *http.Request) {
	professorID, err := pathUUID(r, "professor_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	themes, err := h.svc.ListThemes(r.Context(), professorID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	response := make([]themeResponse, 0, len(themes))
	for _, theme := range themes {
		response = append(response, newThemeResponse(theme))
	}
	h.writeJSON(w, http.StatusOK, response)
}

func (h *Handler) getTheme(w http.ResponseWriter, r *http.Request) {
	professorID, err := pathUUID(r, "professor_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	themeID, err := pathUUID(r, "theme_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	theme, err := h.svc.GetTheme(r.Context(), professorID, themeID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newThemeResponse(*theme))
}

func (h *Handler) createTheme(w http.ResponseWriter, r *http.Request) {
	professorID, err := pathUUID(r, "professor_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request themeRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	if request.Title == nil {
		h.writeError(w, fmt.Errorf("%w: title é obrigatório", domain.ErrInvalidInput))
		return
	}
	description := ""
	if request.Description != nil {
		description = *request.Description
	}
	theme, err := h.svc.CreateTheme(r.Context(), professorID, domain.ThemeCreate{
		Title:       *request.Title,
		Description: description,
		Active:      request.Active,
	})
	if err != nil {
		h.writeError(w, err)
		return
	}
	w.Header().Set(
		"Location",
		"/registry/v1/professor/"+professorID.String()+"/theme/"+theme.ID.String(),
	)
	h.writeJSON(w, http.StatusCreated, newThemeResponse(*theme))
}

func (h *Handler) updateTheme(w http.ResponseWriter, r *http.Request) {
	professorID, err := pathUUID(r, "professor_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	themeID, err := pathUUID(r, "theme_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request themeRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	theme, err := h.svc.UpdateTheme(r.Context(), professorID, themeID, domain.ThemePatch{
		Title:       request.Title,
		Description: request.Description,
		Active:      request.Active,
	})
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newThemeResponse(*theme))
}

// --- Helpers ---

func academicTermIDs(r *http.Request) (uuid.UUID, uuid.UUID, error) {
	organizationID, err := pathUUID(r, "organization_id")
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	termID, err := pathUUID(r, "academic_term_id")
	return organizationID, termID, err
}

func parseDate(value string) (time.Time, error) {
	date, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: data inválida %q (use AAAA-MM-DD)", domain.ErrInvalidInput, value)
	}
	return date, nil
}

func pathUUID(r *http.Request, name string) (uuid.UUID, error) {
	value := r.PathValue(name)
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: %s inválido", domain.ErrInvalidInput, name)
	}
	return id, nil
}

func decodeJSON(r *http.Request, target any) error {
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		return fmt.Errorf("%w: JSON inválido", domain.ErrInvalidInput)
	}
	return nil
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
	case errors.Is(err, domain.ErrNotFound):
		status = http.StatusNotFound
		message = http.StatusText(status)
	case errors.Is(err, domain.ErrConflict):
		status = http.StatusConflict
		message = http.StatusText(status)
	case errors.Is(err, domain.ErrInvalidInput):
		status = http.StatusBadRequest
		message = err.Error()
	}

	h.writeJSON(w, status, map[string]string{"error": message})
}

// --- Contratos JSON ---

type organizationRequest struct {
	Kind        *domain.OrganizationKind `json:"kind"`
	Name        *string                  `json:"name"`
	Acronym     *string                  `json:"acronym"`
	Description *string                  `json:"description"`
}

type organizationResponse struct {
	ID          string                  `json:"id"`
	Kind        domain.OrganizationKind `json:"kind"`
	Name        string                  `json:"name"`
	Acronym     string                  `json:"acronym"`
	Description string                  `json:"description"`
	CreatedAt   time.Time               `json:"created_at"`
	UpdatedAt   *time.Time              `json:"updated_at"`
}

func newOrganizationResponse(organization domain.Organization) organizationResponse {
	return organizationResponse{
		ID:          organization.ID.String(),
		Kind:        organization.Kind,
		Name:        organization.Name,
		Acronym:     organization.Acronym,
		Description: organization.Description,
		CreatedAt:   organization.CreatedAt,
		UpdatedAt:   organization.UpdatedAt,
	}
}

type organizationalUnitTypeRequest struct {
	Name         *string    `json:"name"`
	ParentTypeID *uuid.UUID `json:"parent_type_id"`
}

type organizationalUnitTypeResponse struct {
	ID             string     `json:"id"`
	OrganizationID string     `json:"organization_id"`
	Name           string     `json:"name"`
	ParentTypeID   *uuid.UUID `json:"parent_type_id"`
	Level          int        `json:"level"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      *time.Time `json:"updated_at"`
}

func newOrganizationalUnitTypeResponse(unitType domain.OrganizationalUnitType) organizationalUnitTypeResponse {
	return organizationalUnitTypeResponse{
		ID:             unitType.ID.String(),
		OrganizationID: unitType.OrganizationID.String(),
		Name:           unitType.Name,
		ParentTypeID:   unitType.ParentTypeID,
		Level:          unitType.Level,
		CreatedAt:      unitType.CreatedAt,
		UpdatedAt:      unitType.UpdatedAt,
	}
}

type organizationalUnitTypeListResponse struct {
	OrganizationID   string                           `json:"organization_id"`
	OrganizationKind domain.OrganizationKind          `json:"organization_kind"`
	Items            []organizationalUnitTypeResponse `json:"items"`
}

type organizationalUnitRequest struct {
	TypeID      *uuid.UUID `json:"type_id"`
	ParentID    *uuid.UUID `json:"parent_id"`
	Name        *string    `json:"name"`
	Acronym     *string    `json:"acronym"`
	Description *string    `json:"description"`
}

type organizationalUnitResponse struct {
	ID             string     `json:"id"`
	OrganizationID string     `json:"organization_id"`
	ParentID       *uuid.UUID `json:"parent_id"`
	TypeID         string     `json:"type_id"`
	Name           string     `json:"name"`
	Acronym        string     `json:"acronym"`
	Description    string     `json:"description"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      *time.Time `json:"updated_at"`
}

func newOrganizationalUnitResponse(unit domain.OrganizationalUnit) organizationalUnitResponse {
	return organizationalUnitResponse{
		ID:             unit.ID.String(),
		OrganizationID: unit.OrganizationID.String(),
		ParentID:       unit.ParentID,
		TypeID:         unit.TypeID.String(),
		Name:           unit.Name,
		Acronym:        unit.Acronym,
		Description:    unit.Description,
		CreatedAt:      unit.CreatedAt,
		UpdatedAt:      unit.UpdatedAt,
	}
}

type academicTermRequest struct {
	Year     *int    `json:"year"`
	Term     *int    `json:"term"`
	Name     *string `json:"name"`
	StartsOn *string `json:"starts_on"`
	EndsOn   *string `json:"ends_on"`
}

type academicTermResponse struct {
	ID             string     `json:"id"`
	OrganizationID string     `json:"organization_id"`
	Year           int        `json:"year"`
	Term           int        `json:"term"`
	Name           string     `json:"name"`
	StartsOn       string     `json:"starts_on"`
	EndsOn         string     `json:"ends_on"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      *time.Time `json:"updated_at,omitempty"`
}

func newAcademicTermResponse(term domain.AcademicTerm) academicTermResponse {
	return academicTermResponse{
		ID:             term.ID.String(),
		OrganizationID: term.OrganizationID.String(),
		Year:           term.Year,
		Term:           term.Term,
		Name:           term.Name,
		StartsOn:       term.StartsOn.Format("2006-01-02"),
		EndsOn:         term.EndsOn.Format("2006-01-02"),
		CreatedAt:      term.CreatedAt,
		UpdatedAt:      term.UpdatedAt,
	}
}

type availabilityRequest struct {
	AcademicTermID *uuid.UUID `json:"academic_term_id"`
	Available      *bool      `json:"available"`
	MaxStudents    *int       `json:"max_students"`
	Notes          *string    `json:"notes"`
}

func (a *availabilityRequest) toPatch() *domain.AvailabilityPatch {
	if a == nil {
		return nil
	}
	return &domain.AvailabilityPatch{
		AcademicTermID: a.AcademicTermID,
		Available:      a.Available,
		MaxStudents:    a.MaxStudents,
		Notes:          a.Notes,
	}
}

type availabilityResponse struct {
	AcademicTermID *uuid.UUID `json:"academic_term_id,omitempty"`
	Available      bool       `json:"available"`
	MaxStudents    int        `json:"max_students"`
	Notes          string     `json:"notes"`
}

type professorCreateRequest struct {
	OrganizationalUnitID *uuid.UUID `json:"organizational_unit_id"`
	FullName             *string    `json:"full_name"`
}

type professorRequest struct {
	OrganizationalUnitID *uuid.UUID           `json:"organizational_unit_id"`
	FullName             *string              `json:"full_name"`
	Availability         *availabilityRequest `json:"availability"`
}

type professorResponse struct {
	ID                   string                 `json:"id"`
	OrganizationalUnitID string                 `json:"organizational_unit_id"`
	FullName             string                 `json:"full_name"`
	Availabilities       []availabilityResponse `json:"availabilities"`
	CreatedAt            time.Time              `json:"created_at"`
	UpdatedAt            *time.Time             `json:"updated_at,omitempty"`
}

func newProfessorResponse(professor domain.Professor) professorResponse {
	response := professorResponse{
		ID:                   professor.ID.String(),
		OrganizationalUnitID: professor.OrganizationalUnitID.String(),
		FullName:             professor.FullName,
		Availabilities:       make([]availabilityResponse, 0, len(professor.Availabilities)),
		CreatedAt:            professor.CreatedAt,
		UpdatedAt:            professor.UpdatedAt,
	}
	for _, availability := range professor.Availabilities {
		response.Availabilities = append(response.Availabilities, availabilityResponse{
			AcademicTermID: availability.AcademicTermID,
			Available:      availability.Available,
			MaxStudents:    availability.MaxStudents,
			Notes:          availability.Notes,
		})
	}
	return response
}

type themeRequest struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Active      *bool   `json:"active"`
}

type themeResponse struct {
	ID          string     `json:"id"`
	ProfessorID string     `json:"professor_id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Active      bool       `json:"active"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   *time.Time `json:"updated_at,omitempty"`
}

func newThemeResponse(theme domain.Theme) themeResponse {
	return themeResponse{
		ID:          theme.ID.String(),
		ProfessorID: theme.ProfessorID.String(),
		Title:       theme.Title,
		Description: theme.Description,
		Active:      theme.Active,
		CreatedAt:   theme.CreatedAt,
		UpdatedAt:   theme.UpdatedAt,
	}
}
