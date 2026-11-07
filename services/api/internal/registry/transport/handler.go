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
	ListInstitutions(ctx context.Context) ([]domain.Institution, error)
	GetInstitution(ctx context.Context, id uuid.UUID) (*domain.Institution, error)
	CreateInstitution(ctx context.Context, input domain.InstitutionCreate) (*domain.Institution, error)
	UpdateInstitution(ctx context.Context, id uuid.UUID, patch domain.InstitutionPatch) (*domain.Institution, error)

	ListAcademicTerms(ctx context.Context, institutionID uuid.UUID) ([]domain.AcademicTerm, error)
	GetAcademicTerm(ctx context.Context, institutionID, academicTermID uuid.UUID) (*domain.AcademicTerm, error)
	CreateAcademicTerm(ctx context.Context, institutionID uuid.UUID, input domain.AcademicTermCreate) (*domain.AcademicTerm, error)
	UpdateAcademicTerm(ctx context.Context, institutionID, academicTermID uuid.UUID, patch domain.AcademicTermPatch) (*domain.AcademicTerm, error)

	ListDepartments(ctx context.Context, institutionID uuid.UUID) ([]domain.Department, error)
	GetDepartment(ctx context.Context, institutionID, departmentID uuid.UUID) (*domain.Department, error)
	CreateDepartment(ctx context.Context, institutionID uuid.UUID, input domain.DepartmentCreate) (*domain.Department, error)
	UpdateDepartment(ctx context.Context, institutionID, departmentID uuid.UUID, patch domain.DepartmentPatch) (*domain.Department, error)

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
	mux.HandleFunc("GET /institution", h.listInstitutions)
	mux.HandleFunc("POST /institution", h.createInstitution)
	mux.HandleFunc("GET /institution/{institution_id}", h.getInstitution)
	mux.HandleFunc("PATCH /institution/{institution_id}", h.updateInstitution)

	mux.HandleFunc("GET /institution/{institution_id}/academic-term", h.listAcademicTerms)
	mux.HandleFunc("POST /institution/{institution_id}/academic-term", h.createAcademicTerm)
	mux.HandleFunc("GET /institution/{institution_id}/academic-term/{academic_term_id}", h.getAcademicTerm)
	mux.HandleFunc("PATCH /institution/{institution_id}/academic-term/{academic_term_id}", h.updateAcademicTerm)

	mux.HandleFunc("GET /institution/{institution_id}/department", h.listDepartments)
	mux.HandleFunc("POST /institution/{institution_id}/department", h.createDepartment)
	mux.HandleFunc("GET /institution/{institution_id}/department/{department_id}", h.getDepartment)
	mux.HandleFunc("PATCH /institution/{institution_id}/department/{department_id}", h.updateDepartment)

	mux.HandleFunc("GET /professor", h.listProfessors)
	mux.HandleFunc("POST /professor", h.createProfessor)
	mux.HandleFunc("GET /professor/{professor_id}", h.getProfessor)
	mux.HandleFunc("PATCH /professor/{professor_id}", h.updateProfessor)

	mux.HandleFunc("GET /professor/{professor_id}/theme", h.listThemes)
	mux.HandleFunc("POST /professor/{professor_id}/theme", h.createTheme)
	mux.HandleFunc("GET /professor/{professor_id}/theme/{theme_id}", h.getTheme)
	mux.HandleFunc("PATCH /professor/{professor_id}/theme/{theme_id}", h.updateTheme)
}

// --- Instituições ---

func (h *Handler) listInstitutions(w http.ResponseWriter, r *http.Request) {
	institutions, err := h.svc.ListInstitutions(r.Context())
	if err != nil {
		h.writeError(w, err)
		return
	}
	response := make([]institutionResponse, 0, len(institutions))
	for _, institution := range institutions {
		response = append(response, newInstitutionResponse(institution))
	}
	h.writeJSON(w, http.StatusOK, response)
}

func (h *Handler) getInstitution(w http.ResponseWriter, r *http.Request) {
	id, err := pathUUID(r, "institution_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	institution, err := h.svc.GetInstitution(r.Context(), id)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newInstitutionResponse(*institution))
}

func (h *Handler) createInstitution(w http.ResponseWriter, r *http.Request) {
	var request institutionRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	if request.Name == nil {
		h.writeError(w, fmt.Errorf("%w: name é obrigatório", domain.ErrInvalidInput))
		return
	}
	institution, err := h.svc.CreateInstitution(r.Context(), domain.InstitutionCreate{Name: *request.Name})
	if err != nil {
		h.writeError(w, err)
		return
	}
	w.Header().Set("Location", "/institution/"+institution.ID.String())
	h.writeJSON(w, http.StatusCreated, newInstitutionResponse(*institution))
}

func (h *Handler) updateInstitution(w http.ResponseWriter, r *http.Request) {
	id, err := pathUUID(r, "institution_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request institutionRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	institution, err := h.svc.UpdateInstitution(
		r.Context(), id, domain.InstitutionPatch{Name: request.Name},
	)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newInstitutionResponse(*institution))
}

// --- Períodos letivos ---

func (h *Handler) listAcademicTerms(w http.ResponseWriter, r *http.Request) {
	institutionID, err := pathUUID(r, "institution_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	terms, err := h.svc.ListAcademicTerms(r.Context(), institutionID)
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
	institutionID, termID, err := academicTermIDs(r)
	if err != nil {
		h.writeError(w, err)
		return
	}
	term, err := h.svc.GetAcademicTerm(r.Context(), institutionID, termID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newAcademicTermResponse(*term))
}

func (h *Handler) createAcademicTerm(w http.ResponseWriter, r *http.Request) {
	institutionID, err := pathUUID(r, "institution_id")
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
	term, err := h.svc.CreateAcademicTerm(r.Context(), institutionID, domain.AcademicTermCreate{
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
		"/institution/"+institutionID.String()+"/academic-term/"+term.ID.String(),
	)
	h.writeJSON(w, http.StatusCreated, newAcademicTermResponse(*term))
}

func (h *Handler) updateAcademicTerm(w http.ResponseWriter, r *http.Request) {
	institutionID, termID, err := academicTermIDs(r)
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
	term, err := h.svc.UpdateAcademicTerm(r.Context(), institutionID, termID, patch)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newAcademicTermResponse(*term))
}

// --- Departamentos ---

func (h *Handler) listDepartments(w http.ResponseWriter, r *http.Request) {
	institutionID, err := pathUUID(r, "institution_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	departments, err := h.svc.ListDepartments(r.Context(), institutionID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	response := make([]departmentResponse, 0, len(departments))
	for _, department := range departments {
		response = append(response, newDepartmentResponse(department))
	}
	h.writeJSON(w, http.StatusOK, response)
}

func (h *Handler) getDepartment(w http.ResponseWriter, r *http.Request) {
	institutionID, err := pathUUID(r, "institution_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	departmentID, err := pathUUID(r, "department_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	department, err := h.svc.GetDepartment(r.Context(), institutionID, departmentID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newDepartmentResponse(*department))
}

func (h *Handler) createDepartment(w http.ResponseWriter, r *http.Request) {
	institutionID, err := pathUUID(r, "institution_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request departmentRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	if request.Name == nil {
		h.writeError(w, fmt.Errorf("%w: name é obrigatório", domain.ErrInvalidInput))
		return
	}
	department, err := h.svc.CreateDepartment(
		r.Context(), institutionID, domain.DepartmentCreate{Name: *request.Name},
	)
	if err != nil {
		h.writeError(w, err)
		return
	}
	w.Header().Set(
		"Location",
		"/institution/"+institutionID.String()+"/department/"+department.ID.String(),
	)
	h.writeJSON(w, http.StatusCreated, newDepartmentResponse(*department))
}

func (h *Handler) updateDepartment(w http.ResponseWriter, r *http.Request) {
	institutionID, err := pathUUID(r, "institution_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	departmentID, err := pathUUID(r, "department_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request departmentRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	department, err := h.svc.UpdateDepartment(
		r.Context(), institutionID, departmentID, domain.DepartmentPatch{Name: request.Name},
	)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newDepartmentResponse(*department))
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
	var request professorRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	if request.DepartmentID == nil {
		h.writeError(w, fmt.Errorf("%w: department_id é obrigatório", domain.ErrInvalidInput))
		return
	}
	if request.FullName == nil {
		h.writeError(w, fmt.Errorf("%w: full_name é obrigatório", domain.ErrInvalidInput))
		return
	}
	professor, err := h.svc.CreateProfessor(r.Context(), domain.ProfessorCreate{
		DepartmentID: *request.DepartmentID,
		FullName:     *request.FullName,
		Availability: request.Availability.toPatch(),
	})
	if err != nil {
		h.writeError(w, err)
		return
	}
	w.Header().Set("Location", "/professor/"+professor.ID.String())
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
		DepartmentID: request.DepartmentID,
		FullName:     request.FullName,
		Availability: request.Availability.toPatch(),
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
		"/professor/"+professorID.String()+"/theme/"+theme.ID.String(),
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
	institutionID, err := pathUUID(r, "institution_id")
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	termID, err := pathUUID(r, "academic_term_id")
	return institutionID, termID, err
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

type institutionRequest struct {
	Name *string `json:"name"`
}

type institutionResponse struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

func newInstitutionResponse(institution domain.Institution) institutionResponse {
	return institutionResponse{
		ID:        institution.ID.String(),
		Name:      institution.Name,
		CreatedAt: institution.CreatedAt,
		UpdatedAt: institution.UpdatedAt,
	}
}

type departmentRequest struct {
	Name *string `json:"name"`
}

type departmentResponse struct {
	ID            string     `json:"id"`
	InstitutionID string     `json:"institution_id"`
	Name          string     `json:"name"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     *time.Time `json:"updated_at,omitempty"`
}

func newDepartmentResponse(department domain.Department) departmentResponse {
	return departmentResponse{
		ID:            department.ID.String(),
		InstitutionID: department.InstitutionID.String(),
		Name:          department.Name,
		CreatedAt:     department.CreatedAt,
		UpdatedAt:     department.UpdatedAt,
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
	ID            string     `json:"id"`
	InstitutionID string     `json:"institution_id"`
	Year          int        `json:"year"`
	Term          int        `json:"term"`
	Name          string     `json:"name"`
	StartsOn      string     `json:"starts_on"`
	EndsOn        string     `json:"ends_on"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     *time.Time `json:"updated_at,omitempty"`
}

func newAcademicTermResponse(term domain.AcademicTerm) academicTermResponse {
	return academicTermResponse{
		ID:            term.ID.String(),
		InstitutionID: term.InstitutionID.String(),
		Year:          term.Year,
		Term:          term.Term,
		Name:          term.Name,
		StartsOn:      term.StartsOn.Format("2006-01-02"),
		EndsOn:        term.EndsOn.Format("2006-01-02"),
		CreatedAt:     term.CreatedAt,
		UpdatedAt:     term.UpdatedAt,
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

type professorRequest struct {
	DepartmentID *uuid.UUID           `json:"department_id"`
	FullName     *string              `json:"full_name"`
	Availability *availabilityRequest `json:"availability"`
}

type professorResponse struct {
	ID             string                 `json:"id"`
	DepartmentID   string                 `json:"department_id"`
	FullName       string                 `json:"full_name"`
	Availabilities []availabilityResponse `json:"availabilities"`
	CreatedAt      time.Time              `json:"created_at"`
	UpdatedAt      *time.Time             `json:"updated_at,omitempty"`
}

func newProfessorResponse(professor domain.Professor) professorResponse {
	response := professorResponse{
		ID:             professor.ID.String(),
		DepartmentID:   professor.DepartmentID.String(),
		FullName:       professor.FullName,
		Availabilities: make([]availabilityResponse, 0, len(professor.Availabilities)),
		CreatedAt:      professor.CreatedAt,
		UpdatedAt:      professor.UpdatedAt,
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
