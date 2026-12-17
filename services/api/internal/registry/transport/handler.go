package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/contracts"
	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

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

	ListOrganizationalUnits(ctx context.Context, organizationID uuid.UUID, q string, page, pageSize int) ([]domain.OrganizationalUnit, error)
	GetOrganizationalUnit(ctx context.Context, organizationID, organizationalUnitID uuid.UUID) (*domain.OrganizationalUnit, error)
	CreateOrganizationalUnit(ctx context.Context, organizationID uuid.UUID, input domain.OrganizationalUnitCreate) (*domain.OrganizationalUnit, error)
	UpdateOrganizationalUnit(ctx context.Context, organizationID, organizationalUnitID uuid.UUID, patch domain.OrganizationalUnitPatch) (*domain.OrganizationalUnit, error)

	ListProfessors(ctx context.Context) ([]domain.Professor, error)
	GetProfessor(ctx context.Context, id uuid.UUID) (*domain.Professor, error)
	GetProfessorByEmail(ctx context.Context, email string) (*domain.Professor, error)
	GetProfessorByUserID(ctx context.Context, userID uuid.UUID) (*domain.Professor, error)
	CreateProfessor(ctx context.Context, input domain.ProfessorCreate) (*domain.Professor, error)
	UpdateProfessor(ctx context.Context, id uuid.UUID, patch domain.ProfessorPatch) (*domain.Professor, error)
	DeleteProfessor(ctx context.Context, id uuid.UUID) error
	LinkProfessorUser(ctx context.Context, professorID, userID uuid.UUID) error

	ListThemes(ctx context.Context, professorID uuid.UUID) ([]domain.Theme, error)
	GetTheme(ctx context.Context, professorID, themeID uuid.UUID) (*domain.Theme, error)
	CreateTheme(ctx context.Context, professorID uuid.UUID, input domain.ThemeCreate) (*domain.Theme, error)
	UpdateTheme(ctx context.Context, professorID, themeID uuid.UUID, patch domain.ThemePatch) (*domain.Theme, error)

	ListPublications(ctx context.Context, professorID uuid.UUID, query string, categories []string, yearMin, yearMax *int, page, pageSize int) (domain.PublicationPage, error)

	ListAvailabilities(ctx context.Context, professorID uuid.UUID) ([]domain.Availability, error)
	GetAvailability(ctx context.Context, professorID, availabilityID uuid.UUID) (*domain.Availability, error)
	CreateAvailability(ctx context.Context, professorID uuid.UUID, input domain.AvailabilityCreate) (*domain.Availability, error)
	UpdateAvailability(ctx context.Context, professorID, availabilityID uuid.UUID, patch domain.AvailabilityPatch) (*domain.Availability, error)

	ListCourses(ctx context.Context, organizationID, organizationalUnitID uuid.UUID) ([]domain.Course, error)
	GetCourse(ctx context.Context, organizationID, organizationalUnitID, courseID uuid.UUID) (*domain.Course, error)
	CreateCourse(ctx context.Context, organizationID, organizationalUnitID uuid.UUID, input domain.CourseCreate) (*domain.Course, error)
	UpdateCourse(ctx context.Context, organizationID, organizationalUnitID, courseID uuid.UUID, patch domain.CoursePatch) (*domain.Course, error)
	DeleteCourse(ctx context.Context, organizationID, organizationalUnitID, courseID uuid.UUID) error

	ListKnowledgeAreas(ctx context.Context, page, pageSize int, q string) (domain.KnowledgeAreaPage, error)
}

type Handler struct {
	svc          Service
	authenticate func(http.Handler) http.Handler
}

func NewHandler(svc Service, authenticate ...func(http.Handler) http.Handler) *Handler {
	var middleware func(http.Handler) http.Handler
	if len(authenticate) > 0 {
		middleware = authenticate[0]
	}
	return &Handler{svc: svc, authenticate: middleware}
}

func (h *Handler) Register(r chi.Router) {
	r.Route("/registry", func(r chi.Router) {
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
		r.Get("/organization", h.listOrganizations)
		r.Post("/organization", h.createOrganization)
		r.Get("/organization/{organization_id}", h.getOrganization)
		r.Patch("/organization/{organization_id}", h.updateOrganization)

		r.Get("/organization/{organization_id}/organizational-unit-type", h.listOrganizationalUnitTypes)
		r.Post("/organization/{organization_id}/organizational-unit-type", h.createOrganizationalUnitType)
		r.Delete("/organization/{organization_id}/organizational-unit-type/{organizational_unit_type_id}", h.deleteOrganizationalUnitType)

		r.Get("/organization/{organization_id}/academic-term", h.listAcademicTerms)
		r.Post("/organization/{organization_id}/academic-term", h.createAcademicTerm)
		r.Get("/organization/{organization_id}/academic-term/{academic_term_id}", h.getAcademicTerm)
		r.Patch("/organization/{organization_id}/academic-term/{academic_term_id}", h.updateAcademicTerm)

		r.Get("/organization/{organization_id}/organizational-unit", h.listOrganizationalUnits)
		r.Post("/organization/{organization_id}/organizational-unit", h.createOrganizationalUnit)
		r.Get("/organization/{organization_id}/organizational-unit/{organizational_unit_id}", h.getOrganizationalUnit)
		r.Patch("/organization/{organization_id}/organizational-unit/{organizational_unit_id}", h.updateOrganizationalUnit)

		r.Get("/professor", h.listProfessors)
		r.Post("/professor", h.createProfessor)
		r.Get("/professor/by-email", h.getProfessorByEmail)
		r.With(h.withAuthentication).Get("/professor/by-user", h.getProfessorByUser)
		r.Get("/professor/{professor_id}", h.getProfessor)
		r.Patch("/professor/{professor_id}", h.updateProfessor)
		r.Delete("/professor/{professor_id}", h.deleteProfessor)
		r.Post("/professor/{professor_id}/user", h.linkProfessorUser)

		r.Get("/professor/{professor_id}/theme", h.listThemes)
		r.Post("/professor/{professor_id}/theme", h.createTheme)
		r.Get("/professor/{professor_id}/theme/{theme_id}", h.getTheme)
		r.Patch("/professor/{professor_id}/theme/{theme_id}", h.updateTheme)

		r.Get("/professor/{professor_id}/publication", h.listPublications)

		r.Get("/professor/{professor_id}/availability", h.listAvailabilities)
		r.Post("/professor/{professor_id}/availability", h.createAvailability)
		r.Get("/professor/{professor_id}/availability/{availability_id}", h.getAvailability)
		r.Patch("/professor/{professor_id}/availability/{availability_id}", h.updateAvailability)

		r.Get("/organization/{organization_id}/organizational-unit/{organizational_unit_id}/course", h.listCourses)
		r.Post("/organization/{organization_id}/organizational-unit/{organizational_unit_id}/course", h.createCourse)
		r.Get("/organization/{organization_id}/organizational-unit/{organizational_unit_id}/course/{course_id}", h.getCourse)
		r.Patch("/organization/{organization_id}/organizational-unit/{organizational_unit_id}/course/{course_id}", h.updateCourse)
		r.Delete("/organization/{organization_id}/organizational-unit/{organizational_unit_id}/course/{course_id}", h.deleteCourse)

		r.Get("/knowledge-area", h.listKnowledgeAreas)
	})
}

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
	if request.Name == nil ||
		request.StartsOn == nil || request.EndsOn == nil {
		h.writeError(w, fmt.Errorf(
			"%w: name, starts_on and ends_on are required",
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

func (h *Handler) listOrganizationalUnits(w http.ResponseWriter, r *http.Request) {
	organizationID, err := pathUUID(r, "organization_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	q, err := parseOptionalQueryParam(r, "q", 100)
	if err != nil {
		h.writeError(w, err)
		return
	}
	page, pageSize, err := parseOptionalPagination(r)
	if err != nil {
		h.writeError(w, err)
		return
	}
	units, err := h.svc.ListOrganizationalUnits(r.Context(), organizationID, q, page, pageSize)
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

func (h *Handler) getProfessorByEmail(w http.ResponseWriter, r *http.Request) {
	email := strings.TrimSpace(r.URL.Query().Get("email"))
	if email == "" {
		h.writeError(w, fmt.Errorf("%w: email é obrigatório", domain.ErrInvalidInput))
		return
	}
	professor, err := h.svc.GetProfessorByEmail(r.Context(), email)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, contracts.Professor{
		ID:                   professor.ID,
		OrganizationalUnitID: professor.OrganizationalUnitID,
		FullName:             professor.FullName,
		Email:                professor.Email,
	})
}

func (h *Handler) withAuthentication(next http.Handler) http.Handler {
	if h.authenticate == nil {
		return next
	}
	return h.authenticate(next)
}

func (h *Handler) getProfessorByUser(w http.ResponseWriter, r *http.Request) {
	user, ok := contracts.AuthenticatedUserFromContext(r.Context())
	if !ok || user.ID == uuid.Nil {
		h.writeJSON(w, http.StatusUnauthorized, map[string]string{"error": http.StatusText(http.StatusUnauthorized)})
		return
	}
	professor, err := h.svc.GetProfessorByUserID(r.Context(), user.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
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
	if request.Email == nil || strings.TrimSpace(*request.Email) == "" {
		h.writeError(w, fmt.Errorf("%w: email é obrigatório", domain.ErrInvalidInput))
		return
	}
	professor, err := h.svc.CreateProfessor(r.Context(), domain.ProfessorCreate{
		OrganizationalUnitID: *request.OrganizationalUnitID,
		FullName:             *request.FullName,
		Email:                *request.Email,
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
		Email:                request.Email,
		Availability:         request.Availability.toPatch(),
	})
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newProfessorResponse(*professor))
}

func (h *Handler) deleteProfessor(w http.ResponseWriter, r *http.Request) {
	professorID, err := pathUUID(r, "professor_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	if err := h.svc.DeleteProfessor(r.Context(), professorID); err != nil {
		h.writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) linkProfessorUser(w http.ResponseWriter, r *http.Request) {
	professorID, err := pathUUID(r, "professor_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request professorUserLinkRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	if request.UserID == nil || *request.UserID == uuid.Nil {
		h.writeError(w, fmt.Errorf("%w: user_id é obrigatório", domain.ErrInvalidInput))
		return
	}
	if err := h.svc.LinkProfessorUser(r.Context(), professorID, *request.UserID); err != nil {
		h.writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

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

func (h *Handler) listAvailabilities(w http.ResponseWriter, r *http.Request) {
	professorID, err := pathUUID(r, "professor_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	items, err := h.svc.ListAvailabilities(r.Context(), professorID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	response := make([]availabilityResponse, 0, len(items))
	for _, item := range items {
		response = append(response, newAvailabilityResponse(item))
	}
	h.writeJSON(w, http.StatusOK, response)
}

func (h *Handler) getAvailability(w http.ResponseWriter, r *http.Request) {
	professorID, err := pathUUID(r, "professor_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	availabilityID, err := pathUUID(r, "availability_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	item, err := h.svc.GetAvailability(r.Context(), professorID, availabilityID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newAvailabilityResponse(*item))
}

func (h *Handler) createAvailability(w http.ResponseWriter, r *http.Request) {
	professorID, err := pathUUID(r, "professor_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request availabilityRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	if request.AcademicTermID == nil {
		h.writeError(w, fmt.Errorf("%w: academic_term_id is required", domain.ErrInvalidInput))
		return
	}
	status := domain.AvailabilityStatusNotInformed
	if request.Status != nil {
		status = domain.AvailabilityStatus(*request.Status)
	}
	themeIDs := []uuid.UUID{}
	if request.ThemeIDs != nil {
		themeIDs = *request.ThemeIDs
	}
	item, err := h.svc.CreateAvailability(r.Context(), professorID, domain.AvailabilityCreate{
		AcademicTermID: *request.AcademicTermID,
		Status:         status,
		ThemeIDs:       themeIDs,
	})
	if err != nil {
		h.writeError(w, err)
		return
	}
	w.Header().Set(
		"Location",
		"/registry/v1/professor/"+professorID.String()+"/availability/"+item.ID.String(),
	)
	h.writeJSON(w, http.StatusCreated, newAvailabilityResponse(*item))
}

func (h *Handler) updateAvailability(w http.ResponseWriter, r *http.Request) {
	professorID, err := pathUUID(r, "professor_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	availabilityID, err := pathUUID(r, "availability_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request availabilityPatchRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	if request.AcademicTermID != nil {
		h.writeError(w, fmt.Errorf("%w: academic_term_id is immutable", domain.ErrInvalidInput))
		return
	}
	var status *domain.AvailabilityStatus
	if request.Status != nil {
		parsed := domain.AvailabilityStatus(*request.Status)
		status = &parsed
	}
	item, err := h.svc.UpdateAvailability(r.Context(), professorID, availabilityID, domain.AvailabilityPatch{
		Status:   status,
		ThemeIDs: request.ThemeIDs,
	})
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newAvailabilityResponse(*item))
}

func courseIDs(r *http.Request) (uuid.UUID, uuid.UUID, uuid.UUID, error) {
	organizationID, err := pathUUID(r, "organization_id")
	if err != nil {
		return uuid.Nil, uuid.Nil, uuid.Nil, err
	}
	unitID, err := pathUUID(r, "organizational_unit_id")
	if err != nil {
		return uuid.Nil, uuid.Nil, uuid.Nil, err
	}
	courseID, err := pathUUID(r, "course_id")
	return organizationID, unitID, courseID, err
}

func courseScopeIDs(r *http.Request) (uuid.UUID, uuid.UUID, error) {
	organizationID, err := pathUUID(r, "organization_id")
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	unitID, err := pathUUID(r, "organizational_unit_id")
	return organizationID, unitID, err
}

func (h *Handler) listCourses(w http.ResponseWriter, r *http.Request) {
	organizationID, unitID, err := courseScopeIDs(r)
	if err != nil {
		h.writeError(w, err)
		return
	}
	courses, err := h.svc.ListCourses(r.Context(), organizationID, unitID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	response := make([]courseResponse, 0, len(courses))
	for _, course := range courses {
		response = append(response, newCourseResponse(course))
	}
	h.writeJSON(w, http.StatusOK, response)
}

func (h *Handler) getCourse(w http.ResponseWriter, r *http.Request) {
	organizationID, unitID, courseID, err := courseIDs(r)
	if err != nil {
		h.writeError(w, err)
		return
	}
	course, err := h.svc.GetCourse(r.Context(), organizationID, unitID, courseID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newCourseResponse(*course))
}

func (h *Handler) createCourse(w http.ResponseWriter, r *http.Request) {
	organizationID, unitID, err := courseScopeIDs(r)
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request courseRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	if request.Name == nil {
		h.writeError(w, fmt.Errorf("%w: name é obrigatório", domain.ErrInvalidInput))
		return
	}
	if request.DegreeLevel == nil {
		h.writeError(w, fmt.Errorf("%w: degree_level é obrigatório", domain.ErrInvalidInput))
		return
	}
	input := domain.CourseCreate{
		Name:        *request.Name,
		DegreeLevel: domain.DegreeLevel(*request.DegreeLevel),
	}
	if request.Acronym != nil {
		input.Acronym = *request.Acronym
	}
	if request.Description != nil {
		input.Description = *request.Description
	}
	if request.Active != nil {
		input.Active = request.Active
	}
	course, err := h.svc.CreateCourse(r.Context(), organizationID, unitID, input)
	if err != nil {
		h.writeError(w, err)
		return
	}
	w.Header().Set(
		"Location",
		"/registry/v1/organization/"+organizationID.String()+"/organizational-unit/"+unitID.String()+"/course/"+course.ID.String(),
	)
	h.writeJSON(w, http.StatusCreated, newCourseResponse(*course))
}

func (h *Handler) updateCourse(w http.ResponseWriter, r *http.Request) {
	organizationID, unitID, courseID, err := courseIDs(r)
	if err != nil {
		h.writeError(w, err)
		return
	}
	var request courseRequest
	if err := decodeJSON(r, &request); err != nil {
		h.writeError(w, err)
		return
	}
	patch := domain.CoursePatch{
		Name:        request.Name,
		Acronym:     request.Acronym,
		Description: request.Description,
		Active:      request.Active,
	}
	if request.DegreeLevel != nil {
		level := domain.DegreeLevel(*request.DegreeLevel)
		patch.DegreeLevel = &level
	}
	course, err := h.svc.UpdateCourse(r.Context(), organizationID, unitID, courseID, patch)
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, newCourseResponse(*course))
}

func (h *Handler) deleteCourse(w http.ResponseWriter, r *http.Request) {
	organizationID, unitID, courseID, err := courseIDs(r)
	if err != nil {
		h.writeError(w, err)
		return
	}
	if err := h.svc.DeleteCourse(r.Context(), organizationID, unitID, courseID); err != nil {
		h.writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listKnowledgeAreas(w http.ResponseWriter, r *http.Request) {
	page, pageSize, err := parsePagination(r)
	if err != nil {
		h.writeError(w, err)
		return
	}
	q, err := parseKnowledgeAreaQuery(r)
	if err != nil {
		h.writeError(w, err)
		return
	}
	paged, err := h.svc.ListKnowledgeAreas(r.Context(), page, pageSize, q)
	if err != nil {
		h.writeError(w, err)
		return
	}
	items := make([]knowledgeAreaResponse, 0, len(paged.Items))
	for _, area := range paged.Items {
		items = append(items, newKnowledgeAreaResponse(area))
	}
	h.writeJSON(w, http.StatusOK, knowledgeAreaListResponse{
		Meta: knowledgeAreaMeta{
			Page:     paged.Page,
			PageSize: paged.PageSize,
			Total:    paged.Total,
		},
		Data: items,
	})
}

func parsePagination(r *http.Request) (int, int, error) {
	page := 1
	pageSize := 20
	query := r.URL.Query()

	if values, ok := query["page"]; ok {
		if len(values) != 1 {
			return 0, 0, fmt.Errorf("%w: page não pode ser repetido", domain.ErrInvalidInput)
		}
		if values[0] != "" {
			parsed, err := strconv.Atoi(values[0])
			if err != nil || parsed < 1 {
				return 0, 0, fmt.Errorf("%w: page deve ser um inteiro maior ou igual a 1", domain.ErrInvalidInput)
			}
			page = parsed
		}
	}
	if values, ok := query["page_size"]; ok {
		if len(values) != 1 {
			return 0, 0, fmt.Errorf("%w: page_size não pode ser repetido", domain.ErrInvalidInput)
		}
		if values[0] != "" {
			parsed, err := strconv.Atoi(values[0])
			if err != nil || parsed < 1 || parsed > 100 {
				return 0, 0, fmt.Errorf("%w: page_size deve ser um inteiro entre 1 e 100", domain.ErrInvalidInput)
			}
			pageSize = parsed
		}
	}
	return page, pageSize, nil
}

func parseKnowledgeAreaQuery(r *http.Request) (string, error) {
	return parseOptionalQueryParam(r, "q", 100)
}

// parseOptionalPagination lê page/page_size quando presentes (mesmas regras
// e defaults de parsePagination) e devolve 0, 0 quando ausentes — o que
// desliga a paginação no serviço (retorna tudo).
func parseOptionalPagination(r *http.Request) (int, int, error) {
	query := r.URL.Query()
	if _, ok := query["page"]; !ok {
		if _, ok := query["page_size"]; !ok {
			return 0, 0, nil
		}
	}
	return parsePagination(r)
}

func (h *Handler) listPublications(w http.ResponseWriter, r *http.Request) {
	professorID, err := pathUUID(r, "professor_id")
	if err != nil {
		h.writeError(w, err)
		return
	}
	page, pageSize, err := parsePagination(r)
	if err != nil {
		h.writeError(w, err)
		return
	}
	q, err := parseOptionalQueryParam(r, "q", 200)
	if err != nil {
		h.writeError(w, err)
		return
	}
	filterCategories, err := parseOptionalQueryParams(r, "category", 255)
	if err != nil {
		h.writeError(w, err)
		return
	}
	yearMin, err := parseOptionalYearParam(r, "year_min", "year.min", "min_year")
	if err != nil {
		h.writeError(w, err)
		return
	}
	yearMax, err := parseOptionalYearParam(r, "year_max", "year.max", "max_year")
	if err != nil {
		h.writeError(w, err)
		return
	}

	paged, err := h.svc.ListPublications(r.Context(), professorID, q, filterCategories, yearMin, yearMax, page, pageSize)
	if err != nil {
		h.writeError(w, err)
		return
	}
	items := make([]publicationResponse, 0, len(paged.Items))
	for _, publication := range paged.Items {
		items = append(items, newPublicationResponse(publication))
	}
	categories := paged.Categories
	if categories == nil {
		categories = []string{}
	}
	years := paged.Years
	if years == nil {
		years = []int{}
	}
	h.writeJSON(w, http.StatusOK, publicationListResponse{
		Meta: publicationMeta{
			Page:     paged.Page,
			PageSize: paged.PageSize,
			Total:    paged.Total,
		},
		TotalPublications: paged.TotalPublications,
		Filters: publicationFilterOptionsResponse{
			Categories: categories,
			Years:      years,
		},
		Data: items,
	})
}

func parseOptionalYearParam(r *http.Request, names ...string) (*int, error) {
	query := r.URL.Query()
	name := ""
	var values []string
	for _, candidate := range names {
		if found, ok := query[candidate]; ok {
			name = candidate
			values = found
			break
		}
	}
	if name == "" {
		return nil, nil
	}
	if len(values) != 1 {
		return nil, fmt.Errorf("%w: %s não pode ser repetido", domain.ErrInvalidInput, name)
	}
	trimmed := strings.TrimSpace(values[0])
	if trimmed == "" {
		return nil, nil
	}
	parsed, err := strconv.Atoi(trimmed)
	if err != nil || parsed < 1900 || parsed > 2100 {
		return nil, fmt.Errorf("%w: %s deve ser um inteiro entre 1900 e 2100", domain.ErrInvalidInput, name)
	}
	return &parsed, nil
}

func parseOptionalQueryParam(r *http.Request, name string, maxRunes int) (string, error) {
	values, ok := r.URL.Query()[name]
	if !ok {
		return "", nil
	}
	if len(values) != 1 {
		return "", fmt.Errorf("%w: %s não pode ser repetido", domain.ErrInvalidInput, name)
	}
	trimmed := strings.TrimSpace(values[0])
	if trimmed == "" {
		return "", nil
	}
	if utf8.RuneCountInString(trimmed) > maxRunes {
		return "", fmt.Errorf("%w: %s deve ter no máximo %d caracteres", domain.ErrInvalidInput, name, maxRunes)
	}
	return trimmed, nil
}

func parseOptionalQueryParams(r *http.Request, name string, maxRunes int) ([]string, error) {
	values, ok := r.URL.Query()[name]
	if !ok {
		return nil, nil
	}
	var parsed []string
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		if utf8.RuneCountInString(trimmed) > maxRunes {
			return nil, fmt.Errorf("%w: %s deve ter no máximo %d caracteres", domain.ErrInvalidInput, name, maxRunes)
		}
		parsed = append(parsed, trimmed)
	}
	return parsed, nil
}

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
	value := chi.URLParam(r, name)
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

type organizationalUnitTypeRefResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type organizationalUnitResponse struct {
	ID             string                            `json:"id"`
	OrganizationID string                            `json:"organization_id"`
	ParentID       *uuid.UUID                        `json:"parent_id"`
	Type           organizationalUnitTypeRefResponse `json:"type"`
	Name           string                            `json:"name"`
	Acronym        string                            `json:"acronym"`
	Description    string                            `json:"description"`
	CreatedAt      time.Time                         `json:"created_at"`
	UpdatedAt      *time.Time                        `json:"updated_at"`
}

func newOrganizationalUnitResponse(unit domain.OrganizationalUnit) organizationalUnitResponse {
	return organizationalUnitResponse{
		ID:             unit.ID.String(),
		OrganizationID: unit.OrganizationID.String(),
		ParentID:       unit.ParentID,
		Type: organizationalUnitTypeRefResponse{
			ID:   unit.TypeID.String(),
			Name: unit.TypeName,
		},
		Name:        unit.Name,
		Acronym:     unit.Acronym,
		Description: unit.Description,
		CreatedAt:   unit.CreatedAt,
		UpdatedAt:   unit.UpdatedAt,
	}
}

type academicTermRequest struct {
	Name     *string `json:"name"`
	StartsOn *string `json:"starts_on"`
	EndsOn   *string `json:"ends_on"`
}

type academicTermResponse struct {
	ID             string     `json:"id"`
	OrganizationID string     `json:"organization_id"`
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
		Name:           term.Name,
		StartsOn:       term.StartsOn.Format("2006-01-02"),
		EndsOn:         term.EndsOn.Format("2006-01-02"),
		CreatedAt:      term.CreatedAt,
		UpdatedAt:      term.UpdatedAt,
	}
}

type professorAvailabilityRequest struct {
	AcademicTermID *uuid.UUID `json:"academic_term_id"`
	Available      *bool      `json:"available"`
	Notes          *string    `json:"notes"`
}

func (a *professorAvailabilityRequest) toPatch() *domain.ProfessorAvailabilityPatch {
	if a == nil {
		return nil
	}
	return &domain.ProfessorAvailabilityPatch{
		AcademicTermID: a.AcademicTermID,
		Available:      a.Available,
		Notes:          a.Notes,
	}
}

type professorCreateRequest struct {
	OrganizationalUnitID *uuid.UUID `json:"organizational_unit_id"`
	FullName             *string    `json:"full_name"`
	Email                *string    `json:"email"`
}

type professorRequest struct {
	OrganizationalUnitID *uuid.UUID                    `json:"organizational_unit_id"`
	FullName             *string                       `json:"full_name"`
	Email                *string                       `json:"email"`
	Availability         *professorAvailabilityRequest `json:"availability"`
}

type professorUserLinkRequest struct {
	UserID *uuid.UUID `json:"user_id"`
}

type professorResponse struct {
	ID                   string `json:"id"`
	OrganizationalUnitID string `json:"organizational_unit_id"`
	FullName             string `json:"full_name"`
	Email                string `json:"email"`
	// Availability expõe as disponibilidades no modelo novo (status +
	// theme_ids), o mesmo que alimenta o grafo e o /search.
	Availability []availabilityResponse `json:"availability"`
	CreatedAt    time.Time              `json:"created_at"`
	UpdatedAt    *time.Time             `json:"updated_at,omitempty"`
}

func newProfessorResponse(professor domain.Professor) professorResponse {
	response := professorResponse{
		ID:                   professor.ID.String(),
		OrganizationalUnitID: professor.OrganizationalUnitID.String(),
		FullName:             professor.FullName,
		Email:                professor.Email,
		Availability:         make([]availabilityResponse, 0, len(professor.Availability)),
		CreatedAt:            professor.CreatedAt,
		UpdatedAt:            professor.UpdatedAt,
	}
	for _, availability := range professor.Availability {
		response.Availability = append(response.Availability, newAvailabilityResponse(availability))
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

type availabilityRequest struct {
	AcademicTermID *uuid.UUID   `json:"academic_term_id"`
	Status         *string      `json:"status"`
	ThemeIDs       *[]uuid.UUID `json:"theme_ids"`
}

type availabilityPatchRequest struct {
	AcademicTermID *uuid.UUID   `json:"academic_term_id"`
	Status         *string      `json:"status"`
	ThemeIDs       *[]uuid.UUID `json:"theme_ids"`
}

type availabilityAcademicTermResponse struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	StartsOn  string     `json:"starts_on"`
	EndsOn    string     `json:"ends_on"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

func newAvailabilityAcademicTermResponse(term domain.AcademicTerm) availabilityAcademicTermResponse {
	return availabilityAcademicTermResponse{
		ID:        term.ID.String(),
		Name:      term.Name,
		StartsOn:  term.StartsOn.Format("2006-01-02"),
		EndsOn:    term.EndsOn.Format("2006-01-02"),
		CreatedAt: term.CreatedAt,
		UpdatedAt: term.UpdatedAt,
	}
}

type availabilityResponse struct {
	ID string `json:"id"`
	// AcademicTerm expande o período letivo sem organization_id (já está
	// no path da organização).
	AcademicTerm availabilityAcademicTermResponse `json:"academic_term"`
	Status       string                           `json:"status"`
	ThemeIDs     []uuid.UUID                      `json:"theme_ids"`
	CreatedAt    time.Time                        `json:"created_at"`
	UpdatedAt    *time.Time                       `json:"updated_at,omitempty"`
}

func newAvailabilityResponse(item domain.Availability) availabilityResponse {
	themeIDs := item.ThemeIDs
	if themeIDs == nil {
		themeIDs = []uuid.UUID{}
	}
	return availabilityResponse{
		ID:           item.ID.String(),
		AcademicTerm: newAvailabilityAcademicTermResponse(item.AcademicTerm),
		Status:       string(item.Status),
		ThemeIDs:     themeIDs,
		CreatedAt:    item.CreatedAt,
		UpdatedAt:    item.UpdatedAt,
	}
}

type courseRequest struct {
	Name        *string `json:"name"`
	Acronym     *string `json:"acronym"`
	Description *string `json:"description"`
	DegreeLevel *string `json:"degree_level"`
	Active      *bool   `json:"active"`
}

type courseResponse struct {
	ID                   string     `json:"id"`
	OrganizationalUnitID string     `json:"organizational_unit_id"`
	Name                 string     `json:"name"`
	Acronym              string     `json:"acronym"`
	Description          string     `json:"description"`
	DegreeLevel          string     `json:"degree_level"`
	Active               bool       `json:"active"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            *time.Time `json:"updated_at,omitempty"`
}

func newCourseResponse(course domain.Course) courseResponse {
	return courseResponse{
		ID:                   course.ID.String(),
		OrganizationalUnitID: course.OrganizationalUnitID.String(),
		Name:                 course.Name,
		Acronym:              course.Acronym,
		Description:          course.Description,
		DegreeLevel:          string(course.DegreeLevel),
		Active:               course.Active,
		CreatedAt:            course.CreatedAt,
		UpdatedAt:            course.UpdatedAt,
	}
}

type knowledgeAreaMeta struct {
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
	Total    int `json:"total"`
}

type knowledgeAreaResponse struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Normalized string     `json:"normalized"`
	ParentID   *uuid.UUID `json:"parent_id"`
	Level      int        `json:"level"`
	Path       string     `json:"path"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  *time.Time `json:"updated_at,omitempty"`
}

type knowledgeAreaListResponse struct {
	Meta knowledgeAreaMeta       `json:"meta"`
	Data []knowledgeAreaResponse `json:"data"`
}

type publicationMeta struct {
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
	Total    int `json:"total"`
}

type publicationFilterOptionsResponse struct {
	Categories []string `json:"categories"`
	Years      []int    `json:"years"`
}

type publicationResponse struct {
	ID          string     `json:"id"`
	ProfessorID string     `json:"professor_id"`
	Category    string     `json:"category"`
	Title       string     `json:"title"`
	Details     string     `json:"details"`
	Year        *int       `json:"year"`
	DOI         *string    `json:"doi"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   *time.Time `json:"updated_at,omitempty"`
}

func newPublicationResponse(publication domain.Publication) publicationResponse {
	return publicationResponse{
		ID:          publication.ID.String(),
		ProfessorID: publication.ProfessorID.String(),
		Category:    publication.Category,
		Title:       publication.Title,
		Details:     publication.Details,
		Year:        publication.Year,
		DOI:         publication.DOI,
		CreatedAt:   publication.CreatedAt,
		UpdatedAt:   publication.UpdatedAt,
	}
}

type publicationListResponse struct {
	Meta              publicationMeta                  `json:"meta"`
	TotalPublications int                              `json:"total_publications"`
	Filters           publicationFilterOptionsResponse `json:"filters"`
	Data              []publicationResponse            `json:"data"`
}

func newKnowledgeAreaResponse(area domain.KnowledgeArea) knowledgeAreaResponse {
	return knowledgeAreaResponse{
		ID:         area.ID.String(),
		Name:       area.Name,
		Normalized: area.Normalized,
		ParentID:   area.ParentID,
		Level:      area.Level,
		Path:       area.Path,
		CreatedAt:  area.CreatedAt,
		UpdatedAt:  area.UpdatedAt,
	}
}
