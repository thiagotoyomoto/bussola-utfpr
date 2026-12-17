package transport

import (
	"context"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/contracts"
	"br.edu.utfpr.bussola/api/internal/registry/app"
	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

var (
	organizationID               = uuid.MustParse("018f0a2b-0000-7000-8000-000000000001")
	organizationalUnitID         = uuid.MustParse("018f0a2b-0000-7000-8000-000000000002")
	organizationalUnitType       = uuid.MustParse("018f0a2b-0000-7000-8000-000000000003")
	professorID                  = uuid.MustParse("018f0a2b-0000-7000-8000-000000000004")
	themeID                      = uuid.MustParse("018f0a2b-0000-7000-8000-000000000005")
	academicTermID               = uuid.MustParse("018f0a2b-0000-7000-8000-000000000006")
	parentOrganizationalUnit     = uuid.MustParse("018f0a2b-0000-7000-8000-000000000007")
	parentOrganizationalUnitType = uuid.MustParse("018f0a2b-0000-7000-8000-000000000008")
	now                          = time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
)

type fakeService struct {
	err error

	organizations           []domain.Organization
	organization            *domain.Organization
	academicTerms           []domain.AcademicTerm
	academicTerm            *domain.AcademicTerm
	organizationalUnits     []domain.OrganizationalUnit
	organizationalUnit      *domain.OrganizationalUnit
	organizationalUnitTypes []domain.OrganizationalUnitType
	organizationalUnitType  *domain.OrganizationalUnitType
	professors              []domain.Professor
	professor               *domain.Professor
	themes                  []domain.Theme
	theme                   *domain.Theme
	availabilities          []domain.Availability
	availability            *domain.Availability
	courses                 []domain.Course
	course                  *domain.Course
	knowledgeAreas          domain.KnowledgeAreaPage

	createOrganizationInput domain.OrganizationCreate
	updateOrganizationPatch domain.OrganizationPatch
	createAcademicTermInput domain.AcademicTermCreate
	updateAcademicTermPatch domain.AcademicTermPatch
	createUnitInput         domain.OrganizationalUnitCreate
	updateUnitPatch         domain.OrganizationalUnitPatch
	createUnitTypeInput     domain.OrganizationalUnitTypeCreate
	createProfessorInput    domain.ProfessorCreate
	updateProfessorPatch    domain.ProfessorPatch
	createThemeInput        domain.ThemeCreate
	updateThemePatch        domain.ThemePatch
	createAvailabilityInput domain.AvailabilityCreate
	updateAvailabilityPatch domain.AvailabilityPatch
	createCourseInput       domain.CourseCreate
	updateCoursePatch       domain.CoursePatch

	gotOrganizationID           uuid.UUID
	gotAcademicTermID           uuid.UUID
	gotOrganizationalUnitID     uuid.UUID
	gotOrganizationalUnitTypeID uuid.UUID
	gotProfessorID              uuid.UUID
	gotProfessorEmail           string
	gotProfessorUserID          uuid.UUID
	linkedProfessorID           uuid.UUID
	linkedUserID                uuid.UUID
	linkUserCalls               int
	gotThemeID                  uuid.UUID
	gotAvailabilityID           uuid.UUID
	gotCourseID                 uuid.UUID
}

func (f *fakeService) ListOrganizations(context.Context) ([]domain.Organization, error) {
	return f.organizations, f.err
}

func (f *fakeService) GetOrganization(_ context.Context, id uuid.UUID) (*domain.Organization, error) {
	f.gotOrganizationID = id
	return f.organization, f.err
}

func (f *fakeService) CreateOrganization(_ context.Context, input domain.OrganizationCreate) (*domain.Organization, error) {
	f.createOrganizationInput = input
	return f.organization, f.err
}

func (f *fakeService) UpdateOrganization(_ context.Context, id uuid.UUID, patch domain.OrganizationPatch) (*domain.Organization, error) {
	f.gotOrganizationID = id
	f.updateOrganizationPatch = patch
	return f.organization, f.err
}

func (f *fakeService) ListAcademicTerms(_ context.Context, organizationID uuid.UUID) ([]domain.AcademicTerm, error) {
	f.gotOrganizationID = organizationID
	return f.academicTerms, f.err
}

func (f *fakeService) GetAcademicTerm(_ context.Context, organizationID, termID uuid.UUID) (*domain.AcademicTerm, error) {
	f.gotOrganizationID = organizationID
	f.gotAcademicTermID = termID
	return f.academicTerm, f.err
}

func (f *fakeService) CreateAcademicTerm(_ context.Context, organizationID uuid.UUID, input domain.AcademicTermCreate) (*domain.AcademicTerm, error) {
	f.gotOrganizationID = organizationID
	f.createAcademicTermInput = input
	return f.academicTerm, f.err
}

func (f *fakeService) UpdateAcademicTerm(_ context.Context, organizationID, termID uuid.UUID, patch domain.AcademicTermPatch) (*domain.AcademicTerm, error) {
	f.gotOrganizationID = organizationID
	f.gotAcademicTermID = termID
	f.updateAcademicTermPatch = patch
	return f.academicTerm, f.err
}

func (f *fakeService) ListOrganizationalUnitTypes(_ context.Context, organizationID uuid.UUID) ([]domain.OrganizationalUnitType, error) {
	f.gotOrganizationID = organizationID
	return f.organizationalUnitTypes, f.err
}

func (f *fakeService) CreateOrganizationalUnitType(_ context.Context, organizationID uuid.UUID, input domain.OrganizationalUnitTypeCreate) (*domain.OrganizationalUnitType, error) {
	f.gotOrganizationID = organizationID
	f.createUnitTypeInput = input
	return f.organizationalUnitType, f.err
}

func (f *fakeService) DeleteOrganizationalUnitType(_ context.Context, organizationID, unitTypeID uuid.UUID) error {
	f.gotOrganizationID = organizationID
	f.gotOrganizationalUnitTypeID = unitTypeID
	return f.err
}

func (f *fakeService) ListOrganizationalUnits(_ context.Context, id uuid.UUID, _ string, _, _ int) ([]domain.OrganizationalUnit, error) {
	f.gotOrganizationID = id
	return f.organizationalUnits, f.err
}

func (f *fakeService) GetOrganizationalUnit(_ context.Context, organizationID, unitID uuid.UUID) (*domain.OrganizationalUnit, error) {
	f.gotOrganizationID = organizationID
	f.gotOrganizationalUnitID = unitID
	return f.organizationalUnit, f.err
}

func (f *fakeService) CreateOrganizationalUnit(_ context.Context, organizationID uuid.UUID, input domain.OrganizationalUnitCreate) (*domain.OrganizationalUnit, error) {
	f.gotOrganizationID = organizationID
	f.createUnitInput = input
	return f.organizationalUnit, f.err
}

func (f *fakeService) UpdateOrganizationalUnit(_ context.Context, organizationID, unitID uuid.UUID, patch domain.OrganizationalUnitPatch) (*domain.OrganizationalUnit, error) {
	f.gotOrganizationID = organizationID
	f.gotOrganizationalUnitID = unitID
	f.updateUnitPatch = patch
	return f.organizationalUnit, f.err
}

func (f *fakeService) ListProfessors(context.Context) ([]domain.Professor, error) {
	return f.professors, f.err
}

func (f *fakeService) GetProfessor(_ context.Context, id uuid.UUID) (*domain.Professor, error) {
	f.gotProfessorID = id
	return f.professor, f.err
}

func (f *fakeService) GetProfessorByEmail(_ context.Context, email string) (*domain.Professor, error) {
	f.gotProfessorEmail = email
	return f.professor, f.err
}

func (f *fakeService) CreateProfessor(_ context.Context, input domain.ProfessorCreate) (*domain.Professor, error) {
	f.createProfessorInput = input
	return f.professor, f.err
}

func (f *fakeService) UpdateProfessor(_ context.Context, id uuid.UUID, patch domain.ProfessorPatch) (*domain.Professor, error) {
	f.gotProfessorID = id
	f.updateProfessorPatch = patch
	return f.professor, f.err
}

func (f *fakeService) DeleteProfessor(_ context.Context, id uuid.UUID) error {
	f.gotProfessorID = id
	return f.err
}

func (f *fakeService) GetProfessorByUserID(_ context.Context, userID uuid.UUID) (*domain.Professor, error) {
	f.gotProfessorUserID = userID
	return f.professor, f.err
}

func (f *fakeService) LinkProfessorUser(_ context.Context, professorID, userID uuid.UUID) error {
	f.linkUserCalls++
	f.linkedProfessorID = professorID
	f.linkedUserID = userID
	return f.err
}

func (f *fakeService) ListThemes(_ context.Context, id uuid.UUID) ([]domain.Theme, error) {
	f.gotProfessorID = id
	return f.themes, f.err
}

func (f *fakeService) GetTheme(_ context.Context, professor, theme uuid.UUID) (*domain.Theme, error) {
	f.gotProfessorID = professor
	f.gotThemeID = theme
	return f.theme, f.err
}

func (f *fakeService) CreateTheme(_ context.Context, professor uuid.UUID, input domain.ThemeCreate) (*domain.Theme, error) {
	f.gotProfessorID = professor
	f.createThemeInput = input
	return f.theme, f.err
}

func (f *fakeService) UpdateTheme(_ context.Context, professor, theme uuid.UUID, patch domain.ThemePatch) (*domain.Theme, error) {
	f.gotProfessorID = professor
	f.gotThemeID = theme
	f.updateThemePatch = patch
	return f.theme, f.err
}

func (f *fakeService) ListPublications(_ context.Context, professorID uuid.UUID, _ string, _ []string, _, _ *int, page, pageSize int) (domain.PublicationPage, error) {
	f.gotProfessorID = professorID
	return domain.PublicationPage{
		Items:    []domain.Publication{},
		Page:     page,
		PageSize: pageSize,
	}, f.err
}

func (f *fakeService) ListAvailabilities(_ context.Context, id uuid.UUID) ([]domain.Availability, error) {
	f.gotProfessorID = id
	return f.availabilities, f.err
}

func (f *fakeService) GetAvailability(_ context.Context, professor, availability uuid.UUID) (*domain.Availability, error) {
	f.gotProfessorID = professor
	f.gotAvailabilityID = availability
	return f.availability, f.err
}

func (f *fakeService) CreateAvailability(_ context.Context, professor uuid.UUID, input domain.AvailabilityCreate) (*domain.Availability, error) {
	f.gotProfessorID = professor
	f.createAvailabilityInput = input
	return f.availability, f.err
}

func (f *fakeService) UpdateAvailability(_ context.Context, professor, availability uuid.UUID, patch domain.AvailabilityPatch) (*domain.Availability, error) {
	f.gotProfessorID = professor
	f.gotAvailabilityID = availability
	f.updateAvailabilityPatch = patch
	return f.availability, f.err
}

func (f *fakeService) ListCourses(_ context.Context, organizationID, unitID uuid.UUID) ([]domain.Course, error) {
	f.gotOrganizationID = organizationID
	f.gotOrganizationalUnitID = unitID
	return f.courses, f.err
}

func (f *fakeService) GetCourse(_ context.Context, organizationID, unitID, courseID uuid.UUID) (*domain.Course, error) {
	f.gotOrganizationID = organizationID
	f.gotOrganizationalUnitID = unitID
	f.gotCourseID = courseID
	return f.course, f.err
}

func (f *fakeService) CreateCourse(_ context.Context, organizationID, unitID uuid.UUID, input domain.CourseCreate) (*domain.Course, error) {
	f.gotOrganizationID = organizationID
	f.gotOrganizationalUnitID = unitID
	f.createCourseInput = input
	return f.course, f.err
}

func (f *fakeService) UpdateCourse(_ context.Context, organizationID, unitID, courseID uuid.UUID, patch domain.CoursePatch) (*domain.Course, error) {
	f.gotOrganizationID = organizationID
	f.gotOrganizationalUnitID = unitID
	f.gotCourseID = courseID
	f.updateCoursePatch = patch
	return f.course, f.err
}

func (f *fakeService) DeleteCourse(_ context.Context, organizationID, unitID, courseID uuid.UUID) error {
	f.gotOrganizationID = organizationID
	f.gotOrganizationalUnitID = unitID
	f.gotCourseID = courseID
	return f.err
}

func (f *fakeService) ListKnowledgeAreas(_ context.Context, page, pageSize int, _ string) (domain.KnowledgeAreaPage, error) {
	if f.err != nil {
		return domain.KnowledgeAreaPage{}, f.err
	}
	if f.knowledgeAreas.Items == nil {
		return domain.KnowledgeAreaPage{
			Items:    []domain.KnowledgeArea{},
			Total:    0,
			Page:     page,
			PageSize: pageSize,
		}, nil
	}
	f.knowledgeAreas.Page = page
	f.knowledgeAreas.PageSize = pageSize
	return f.knowledgeAreas, nil
}

func newTestMux(svc Service) http.Handler {
	mux := chi.NewRouter()
	NewHandler(svc).Register(mux)
	return mux
}

func TestCreateAndGetOrganization(t *testing.T) {
	svc := &fakeService{
		organization: &domain.Organization{
			ID: organizationID, Kind: domain.OrganizationKindUniversity,
			Name: "UTFPR", Acronym: "UTFPR", Description: "Instituição federal",
			CreatedAt: now,
		},
	}
	mux := newTestMux(svc)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/registry/v1/organization", strings.NewReader(
		`{"kind":"university","name":" UTFPR ","acronym":"UTFPR","description":"Instituição federal"}`,
	))
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d (body=%s)", rec.Code, http.StatusCreated, rec.Body)
	}
	if got := rec.Header().Get("Location"); got != "/registry/v1/organization/"+organizationID.String() {
		t.Fatalf("Location = %q", got)
	}
	if svc.createOrganizationInput.Kind != domain.OrganizationKindUniversity {
		t.Fatalf("kind = %q", svc.createOrganizationInput.Kind)
	}
	if svc.createOrganizationInput.Name != " UTFPR " {

		t.Fatalf("input = %q", svc.createOrganizationInput.Name)
	}
	if svc.createOrganizationInput.Acronym != "UTFPR" || svc.createOrganizationInput.Description != "Instituição federal" {
		t.Fatalf("input = %+v", svc.createOrganizationInput)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/registry/v1/organization/"+organizationID.String(), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var organization organizationResponse
	if err := json.NewDecoder(rec.Body).Decode(&organization); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if organization.ID != organizationID.String() || organization.Name != "UTFPR" ||
		organization.Kind != domain.OrganizationKindUniversity {
		t.Fatalf("organization = %+v", organization)
	}
	if svc.gotOrganizationID != organizationID {
		t.Fatalf("gotOrganizationID = %s", svc.gotOrganizationID)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPatch, "/registry/v1/organization/"+organizationID.String(),
		strings.NewReader(`{"name":"UTFPR Curitiba","kind":"college"}`),
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.gotOrganizationID != organizationID ||
		svc.updateOrganizationPatch.Name == nil || *svc.updateOrganizationPatch.Name != "UTFPR Curitiba" ||
		svc.updateOrganizationPatch.Kind == nil || *svc.updateOrganizationPatch.Kind != domain.OrganizationKindCollege {
		t.Fatalf("patch = %s/%+v", svc.gotOrganizationID, svc.updateOrganizationPatch)
	}
}

type organizationValidationStore struct {
	domain.Store
	calls   int
	created domain.OrganizationCreate
}

func (s *organizationValidationStore) CreateOrganization(_ context.Context, input domain.OrganizationCreate) (*domain.Organization, error) {
	s.calls++
	s.created = input
	return &domain.Organization{
		ID: organizationID, Kind: input.Kind, Name: input.Name, CreatedAt: now,
	}, nil
}

func TestCreateOrganizationValidationThroughService(t *testing.T) {
	store := &organizationValidationStore{}
	mux := newTestMux(app.NewService(store))

	for _, body := range []string{
		`{"kind":"empresa","name":"UTFPR"}`,
		`{"kind":"university","name":"   "}`,
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/registry/v1/organization", strings.NewReader(body)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST %s status = %d, want %d (body=%s)", body, rec.Code, http.StatusBadRequest, rec.Body)
		}
	}
	if store.calls != 0 {
		t.Fatalf("store chamado %d vezes em entradas inválidas", store.calls)
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost, "/registry/v1/organization",
		strings.NewReader(`{"kind":"university","name":"  UTFPR  "}`),
	))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST status = %d (body=%s)", rec.Code, rec.Body)
	}
	if store.created.Kind != domain.OrganizationKindUniversity || store.created.Name != "UTFPR" {
		t.Fatalf("input = %+v", store.created)
	}
	var organization organizationResponse
	if err := json.NewDecoder(rec.Body).Decode(&organization); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if organization.Name != "UTFPR" {
		t.Fatalf("organization = %+v", organization)
	}
}

func TestListOrganizationsReturnsEmptyArray(t *testing.T) {
	mux := newTestMux(&fakeService{})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/registry/v1/organization", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
		t.Fatalf("body = %q, want []", got)
	}
}

func TestListOrganizationsReturnsFields(t *testing.T) {
	svc := &fakeService{
		organizations: []domain.Organization{{
			ID: organizationID, Kind: domain.OrganizationKindUniversity,
			Name: "UTFPR", Acronym: "UTFPR", Description: "Instituição federal",
			CreatedAt: now,
		}},
	}
	mux := newTestMux(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/registry/v1/organization", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (body=%s)", rec.Code, rec.Body)
	}
	var organizations []organizationResponse
	if err := json.NewDecoder(rec.Body).Decode(&organizations); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(organizations) != 1 {
		t.Fatalf("organizations = %+v", organizations)
	}
	organization := organizations[0]
	if organization.ID != organizationID.String() ||
		organization.Kind != domain.OrganizationKindUniversity ||
		organization.Name != "UTFPR" ||
		organization.Acronym != "UTFPR" ||
		organization.Description != "Instituição federal" ||
		!organization.CreatedAt.Equal(now) {
		t.Fatalf("organization = %+v", organization)
	}
}

func TestAcademicTermRoutes(t *testing.T) {
	svc := &fakeService{
		academicTerm: &domain.AcademicTerm{
			ID: academicTermID, OrganizationID: organizationID,
			Name:      "2026.1",
			StartsOn:  time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
			EndsOn:    time.Date(2026, 7, 15, 0, 0, 0, 0, time.UTC),
			CreatedAt: now,
		},
	}
	mux := newTestMux(svc)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodPost, "/registry/v1/organization/"+organizationID.String()+"/academic-term",
		strings.NewReader(`{
			"name":"2026.1",
			"starts_on":"2026-03-01",
			"ends_on":"2026-07-15"
		}`),
	)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST status = %d (body=%s)", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Location"); got != "/registry/v1/organization/"+organizationID.String()+"/academic-term/"+academicTermID.String() {
		t.Fatalf("Location = %q", got)
	}
	if svc.gotOrganizationID != organizationID || svc.createAcademicTermInput.Name != "2026.1" {
		t.Fatalf("input = %s/%+v", svc.gotOrganizationID, svc.createAcademicTermInput)
	}
	if svc.createAcademicTermInput.StartsOn.Format("2006-01-02") != "2026-03-01" {
		t.Fatalf("starts_on = %s", svc.createAcademicTermInput.StartsOn)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet,
		"/registry/v1/organization/"+organizationID.String()+"/academic-term/"+academicTermID.String(),
		nil,
	))
	if rec.Code != http.StatusOK || svc.gotAcademicTermID != academicTermID {
		t.Fatalf("GET status = %d, termID = %s", rec.Code, svc.gotAcademicTermID)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPatch,
		"/registry/v1/organization/"+organizationID.String()+"/academic-term/"+academicTermID.String(),
		strings.NewReader(`{"name":"2026.1 retificado"}`),
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.updateAcademicTermPatch.Name == nil || *svc.updateAcademicTermPatch.Name != "2026.1 retificado" {
		t.Fatalf("patch = %+v", svc.updateAcademicTermPatch)
	}
}

func TestOrganizationalUnitRoutes(t *testing.T) {
	parentID := parentOrganizationalUnit
	svc := &fakeService{
		organizationalUnit: &domain.OrganizationalUnit{
			ID: organizationalUnitID, OrganizationID: organizationID,
			ParentID: &parentID, TypeID: organizationalUnitType, TypeName: "Departamento",
			Name: "DAINF", Acronym: "DAINF", Description: "Departamento",
			CreatedAt: now,
		},
	}
	mux := newTestMux(svc)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodPost, "/registry/v1/organization/"+organizationID.String()+"/organizational-unit",
		strings.NewReader(`{
			"type_id":"`+organizationalUnitType.String()+`",
			"parent_id":"`+parentOrganizationalUnit.String()+`",
			"name":"DAINF",
			"acronym":"DAINF",
			"description":"Departamento"
		}`),
	)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST status = %d (body=%s)", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Location"); got != "/registry/v1/organization/"+organizationID.String()+"/organizational-unit/"+organizationalUnitID.String() {
		t.Fatalf("Location = %q", got)
	}
	if svc.gotOrganizationID != organizationID || svc.createUnitInput.Name != "DAINF" {
		t.Fatalf("input = %s/%q", svc.gotOrganizationID, svc.createUnitInput.Name)
	}
	if svc.createUnitInput.TypeID != organizationalUnitType {
		t.Fatalf("type_id = %s", svc.createUnitInput.TypeID)
	}
	if svc.createUnitInput.ParentID == nil || *svc.createUnitInput.ParentID != parentOrganizationalUnit {
		t.Fatalf("parent_id = %+v", svc.createUnitInput.ParentID)
	}
	if svc.createUnitInput.Acronym != "DAINF" || svc.createUnitInput.Description != "Departamento" {
		t.Fatalf("input = %+v", svc.createUnitInput)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet,
		"/registry/v1/organization/"+organizationID.String()+"/organizational-unit/"+organizationalUnitID.String(),
		nil,
	))
	if rec.Code != http.StatusOK || svc.gotOrganizationalUnitID != organizationalUnitID {
		t.Fatalf("GET status = %d, unitID = %s", rec.Code, svc.gotOrganizationalUnitID)
	}
	var unit organizationalUnitResponse
	if err := json.NewDecoder(rec.Body).Decode(&unit); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if unit.Type.ID != organizationalUnitType.String() || unit.Type.Name != "Departamento" ||
		unit.ParentID == nil || *unit.ParentID != parentOrganizationalUnit {
		t.Fatalf("unit = %+v", unit)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPatch,
		"/registry/v1/organization/"+organizationID.String()+"/organizational-unit/"+organizationalUnitID.String(),
		strings.NewReader(`{"name":"DAELN"}`),
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.gotOrganizationalUnitID != organizationalUnitID || svc.updateUnitPatch.Name == nil || *svc.updateUnitPatch.Name != "DAELN" {
		t.Fatalf("patch = %s/%+v", svc.gotOrganizationalUnitID, svc.updateUnitPatch)
	}
}

func TestOrganizationalUnitTypeRoutes(t *testing.T) {
	parentTypeID := parentOrganizationalUnitType
	svc := &fakeService{
		organization: &domain.Organization{
			ID: organizationID, Kind: domain.OrganizationKindUniversity, Name: "UTFPR",
		},
		organizationalUnitTypes: []domain.OrganizationalUnitType{
			{
				ID: organizationalUnitType, OrganizationID: organizationID,
				Name: "Campus", Level: 1, CreatedAt: now,
			},
			{
				ID: parentOrganizationalUnitType, OrganizationID: organizationID,
				ParentTypeID: &organizationalUnitType, Name: "Departamento",
				Level: 2, CreatedAt: now,
			},
		},
		organizationalUnitType: &domain.OrganizationalUnitType{
			ID: organizationalUnitType, OrganizationID: organizationID,
			Name: "Campus", Level: 1, CreatedAt: now,
		},
	}
	mux := newTestMux(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet,
		"/registry/v1/organization/"+organizationID.String()+"/organizational-unit-type",
		nil,
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.gotOrganizationID != organizationID {
		t.Fatalf("organization_id = %s", svc.gotOrganizationID)
	}
	var list organizationalUnitTypeListResponse
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if list.OrganizationID != organizationID.String() ||
		list.OrganizationKind != domain.OrganizationKindUniversity {
		t.Fatalf("list = %+v", list)
	}
	if len(list.Items) != 2 {
		t.Fatalf("items = %+v", list.Items)
	}
	if list.Items[0].Level != 1 || list.Items[0].ParentTypeID != nil ||
		list.Items[1].Level != 2 || list.Items[1].ParentTypeID == nil ||
		*list.Items[1].ParentTypeID != organizationalUnitType {
		t.Fatalf("items = %+v", list.Items)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost,
		"/registry/v1/organization/"+organizationID.String()+"/organizational-unit-type",
		strings.NewReader(`{"name":" Campus "}`),
	))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST root status = %d (body=%s)", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Location"); got != "/registry/v1/organization/"+organizationID.String()+"/organizational-unit-type/"+organizationalUnitType.String() {
		t.Fatalf("Location = %q", got)
	}
	if svc.gotOrganizationID != organizationID || svc.createUnitTypeInput.Name != " Campus " ||
		svc.createUnitTypeInput.ParentTypeID != nil {
		t.Fatalf("root input = %s/%+v", svc.gotOrganizationID, svc.createUnitTypeInput)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost,
		"/registry/v1/organization/"+organizationID.String()+"/organizational-unit-type",
		strings.NewReader(`{"name":"Departamento","parent_type_id":"`+parentTypeID.String()+`"}`),
	))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST child status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.createUnitTypeInput.Name != "Departamento" ||
		svc.createUnitTypeInput.ParentTypeID == nil ||
		*svc.createUnitTypeInput.ParentTypeID != parentTypeID {
		t.Fatalf("child input = %+v", svc.createUnitTypeInput)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodDelete,
		"/registry/v1/organization/"+organizationID.String()+"/organizational-unit-type/"+organizationalUnitType.String(),
		nil,
	))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE status = %d (body=%s)", rec.Code, rec.Body)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("DELETE body = %q", rec.Body)
	}
	if svc.gotOrganizationID != organizationID ||
		svc.gotOrganizationalUnitTypeID != organizationalUnitType {
		t.Fatalf("delete ids = %s/%s", svc.gotOrganizationID, svc.gotOrganizationalUnitTypeID)
	}
}

func TestListOrganizationalUnitTypesReturnsEmptyItems(t *testing.T) {
	mux := newTestMux(&fakeService{
		organization: &domain.Organization{
			ID: organizationID, Kind: domain.OrganizationKindResearchCenter, Name: "Centro",
		},
	})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet,
		"/registry/v1/organization/"+organizationID.String()+"/organizational-unit-type",
		nil,
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (body=%s)", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("body = %q, want items []", rec.Body)
	}
	var list organizationalUnitTypeListResponse
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if list.Items == nil || len(list.Items) != 0 {
		t.Fatalf("items = %+v", list.Items)
	}
	if list.OrganizationKind != domain.OrganizationKindResearchCenter {
		t.Fatalf("kind = %q", list.OrganizationKind)
	}
}

func TestOrganizationalUnitTypeErrors(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		body   string
		err    error
		want   int
	}{
		{
			name: "list not found", method: http.MethodGet,
			path: "/registry/v1/organization/" + organizationID.String() + "/organizational-unit-type",
			err:  domain.ErrNotFound, want: http.StatusNotFound,
		},
		{
			name: "create not found", method: http.MethodPost,
			path: "/registry/v1/organization/" + organizationID.String() + "/organizational-unit-type",
			body: `{"name":"Campus"}`,
			err:  domain.ErrNotFound, want: http.StatusNotFound,
		},
		{
			name: "create invalid", method: http.MethodPost,
			path: "/registry/v1/organization/" + organizationID.String() + "/organizational-unit-type",
			body: `{"name":"Campus"}`,
			err:  domain.ErrInvalidInput, want: http.StatusBadRequest,
		},
		{
			name: "create conflict", method: http.MethodPost,
			path: "/registry/v1/organization/" + organizationID.String() + "/organizational-unit-type",
			body: `{"name":"Campus"}`,
			err:  domain.ErrConflict, want: http.StatusConflict,
		},
		{
			name: "delete conflict", method: http.MethodDelete,
			path: "/registry/v1/organization/" + organizationID.String() + "/organizational-unit-type/" + organizationalUnitType.String(),
			err:  domain.ErrConflict, want: http.StatusConflict,
		},
		{
			name: "delete not found", method: http.MethodDelete,
			path: "/registry/v1/organization/" + organizationID.String() + "/organizational-unit-type/" + organizationalUnitType.String(),
			err:  domain.ErrNotFound, want: http.StatusNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux := newTestMux(&fakeService{err: tt.err})
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body)))
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d (body=%s)", rec.Code, tt.want, rec.Body)
			}
		})
	}
}

func TestProfessorRoutes(t *testing.T) {
	availabilityItemID := uuid.MustParse("018f0a2b-0000-7000-8000-000000000009")
	svc := &fakeService{
		professor: &domain.Professor{
			ID: professorID, OrganizationalUnitID: organizationalUnitID, FullName: "Ada Lovelace",
			Email: "ada@utfpr.edu.br",
			Availabilities: []domain.ProfessorAvailability{{
				AcademicTermID: &academicTermID,
				Available:      true,
				Notes:          "TCC 1",
			}},
			Availability: []domain.Availability{{
				ID:             availabilityItemID,
				ProfessorID:    professorID,
				AcademicTermID: academicTermID,
				AcademicTerm: domain.AcademicTerm{
					ID:             academicTermID,
					OrganizationID: organizationID,
					Name:           "2026/2",
				},
				Status:   domain.AvailabilityStatusAvailable,
				ThemeIDs: []uuid.UUID{themeID},
			}},
			CreatedAt: now,
		},
	}
	mux := newTestMux(svc)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/registry/v1/professor", strings.NewReader(`{
		"organizational_unit_id":"`+organizationalUnitID.String()+`",
		"full_name":"Ada Lovelace",
		"email":"ada@utfpr.edu.br"
	}`))
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.createProfessorInput.OrganizationalUnitID != organizationalUnitID || svc.createProfessorInput.FullName != "Ada Lovelace" || svc.createProfessorInput.Email != "ada@utfpr.edu.br" {
		t.Fatalf("input = %+v", svc.createProfessorInput)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/registry/v1/professor/"+professorID.String(), nil))
	if rec.Code != http.StatusOK || svc.gotProfessorID != professorID {
		t.Fatalf("GET status = %d, id = %s", rec.Code, svc.gotProfessorID)
	}
	var professor professorResponse
	if err := json.NewDecoder(rec.Body).Decode(&professor); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if professor.OrganizationalUnitID != organizationalUnitID.String() {
		t.Fatalf("organizational_unit_id = %q", professor.OrganizationalUnitID)
	}
	if professor.Email != "ada@utfpr.edu.br" {
		t.Fatalf("email = %q", professor.Email)
	}
	if len(professor.Availability) != 1 {
		t.Fatalf("availability = %+v, esperado 1 item", professor.Availability)
	}
	availabilityItem := professor.Availability[0]
	if availabilityItem.ID != availabilityItemID.String() ||
		availabilityItem.AcademicTerm.ID != academicTermID.String() ||
		availabilityItem.AcademicTerm.Name != "2026/2" ||
		availabilityItem.Status != string(domain.AvailabilityStatusAvailable) ||
		len(availabilityItem.ThemeIDs) != 1 ||
		availabilityItem.ThemeIDs[0] != themeID {
		t.Fatalf("availability = %+v", availabilityItem)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPatch, "/registry/v1/professor/"+professorID.String(),
		strings.NewReader(`{"full_name":"Ada L.","email":"ada.lovelace@utfpr.edu.br"}`),
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.gotProfessorID != professorID || svc.updateProfessorPatch.FullName == nil || *svc.updateProfessorPatch.FullName != "Ada L." {
		t.Fatalf("patch = %s/%+v", svc.gotProfessorID, svc.updateProfessorPatch)
	}
	if svc.updateProfessorPatch.Email == nil || *svc.updateProfessorPatch.Email != "ada.lovelace@utfpr.edu.br" {
		t.Fatalf("email patch = %v", svc.updateProfessorPatch.Email)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPatch, "/registry/v1/professor/"+professorID.String(),
		strings.NewReader(`{"availability":{
			"academic_term_id":"`+academicTermID.String()+`",
			"available":false,
			"notes":"Semestre reduzido"
		}}`),
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH availability status = %d (body=%s)", rec.Code, rec.Body)
	}
	availability := svc.updateProfessorPatch.Availability
	if availability == nil || availability.AcademicTermID == nil ||
		*availability.AcademicTermID != academicTermID ||
		availability.Available == nil || *availability.Available ||
		availability.Notes == nil || *availability.Notes != "Semestre reduzido" {
		t.Fatalf("availability patch = %+v", availability)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodDelete, "/registry/v1/professor/"+professorID.String(), nil,
	))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.gotProfessorID != professorID {
		t.Fatalf("DELETE professor id = %s", svc.gotProfessorID)
	}
}

func TestGetProfessorByEmailRoute(t *testing.T) {
	svc := &fakeService{
		professor: &domain.Professor{
			ID:                   professorID,
			OrganizationalUnitID: organizationalUnitID,
			FullName:             "Ada Lovelace",
			Email:                "ada@utfpr.edu.br",
			Availability:         []domain.Availability{},
			CreatedAt:            now,
		},
	}
	mux := newTestMux(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet,
		"/registry/v1/professor/by-email?email=Ada%40UTFPR.edu.br",
		nil,
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET by-email status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.gotProfessorEmail != "Ada@UTFPR.edu.br" {
		t.Fatalf("email consultado = %q", svc.gotProfessorEmail)
	}
	var payload struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if payload.ID != professorID.String() || payload.Email != "ada@utfpr.edu.br" {
		t.Fatalf("payload = %+v", payload)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet, "/registry/v1/professor/by-email?email=", nil,
	))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("GET by-email sem email status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost, "/registry/v1/professor",
		strings.NewReader(`{"organizational_unit_id":"`+organizationalUnitID.String()+`","full_name":"Ada Lovelace"}`),
	))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST sem email status = %d", rec.Code)
	}
}

func TestGetProfessorByUserRoute(t *testing.T) {
	userID := uuid.MustParse("00000000-0000-0000-0000-0000000000b1")
	svc := &fakeService{
		professor: &domain.Professor{
			ID:                   professorID,
			OrganizationalUnitID: organizationalUnitID,
			FullName:             "Ada Lovelace",
			Email:                "ada@utfpr.edu.br",
			Availability:         []domain.Availability{},
			CreatedAt:            now,
		},
	}
	authMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := contracts.WithAuthenticatedUser(r.Context(), contracts.AuthenticatedUser{ID: userID})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	mux := chi.NewRouter()
	NewHandler(svc, authMiddleware).Register(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/registry/v1/professor/by-user", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET by-user status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.gotProfessorUserID != userID {
		t.Fatalf("userID = %s, esperava %s", svc.gotProfessorUserID, userID)
	}
	var payload professorResponse
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if payload.ID != professorID.String() || payload.Email != "ada@utfpr.edu.br" {
		t.Fatalf("payload = %+v", payload)
	}

	rec = httptest.NewRecorder()
	unauthenticated := chi.NewRouter()
	NewHandler(&fakeService{}).Register(unauthenticated)
	unauthenticated.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/registry/v1/professor/by-user", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET by-user sem usuário status = %d", rec.Code)
	}

	notFound := chi.NewRouter()
	NewHandler(&fakeService{err: domain.ErrNotFound}, authMiddleware).Register(notFound)
	rec = httptest.NewRecorder()
	notFound.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/registry/v1/professor/by-user", nil))
	if rec.Code != http.StatusNotFound || rec.Body.Len() != 0 {
		t.Fatalf("GET by-user sem vínculo status = %d body = %q", rec.Code, rec.Body.String())
	}
}

func TestLinkProfessorUserRoute(t *testing.T) {
	svc := &fakeService{}
	mux := newTestMux(svc)
	userID := uuid.New()

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost,
		"/registry/v1/professor/"+professorID.String()+"/user",
		strings.NewReader(`{"user_id":"`+userID.String()+`"}`),
	))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("POST link user status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.linkUserCalls != 1 || svc.linkedProfessorID != professorID || svc.linkedUserID != userID {
		t.Fatalf("link = %d/%s/%s", svc.linkUserCalls, svc.linkedProfessorID, svc.linkedUserID)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost,
		"/registry/v1/professor/"+professorID.String()+"/user",
		strings.NewReader(`{}`),
	))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST link user sem user_id status = %d", rec.Code)
	}
}

var courseID = uuid.MustParse("018f0a2b-0000-7000-8000-000000000008")

func TestCourseRoutes(t *testing.T) {
	svc := &fakeService{
		course: &domain.Course{
			ID: courseID, OrganizationalUnitID: organizationalUnitID,
			Name: "Engenharia de Computação", Acronym: "EC",
			DegreeLevel: domain.DegreeLevelUndergraduate,
			Active:      true, CreatedAt: now,
		},
	}
	mux := newTestMux(svc)
	base := "/registry/v1/organization/" + organizationID.String() +
		"/organizational-unit/" + organizationalUnitID.String() + "/course"

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost, base,
		strings.NewReader(`{"name":"Engenharia de Computação","degree_level":"UNDERGRADUATE"}`),
	))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.gotOrganizationID != organizationID || svc.gotOrganizationalUnitID != organizationalUnitID {
		t.Fatalf("scope = %s/%s", svc.gotOrganizationID, svc.gotOrganizationalUnitID)
	}
	if svc.createCourseInput.Name != "Engenharia de Computação" || svc.createCourseInput.DegreeLevel != domain.DegreeLevelUndergraduate {
		t.Fatalf("input = %+v", svc.createCourseInput)
	}
	if got := rec.Header().Get("Location"); got != base+"/"+courseID.String() {
		t.Fatalf("Location = %q", got)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, base+"/"+courseID.String(), nil))
	if rec.Code != http.StatusOK || svc.gotCourseID != courseID {
		t.Fatalf("GET status = %d, courseID = %s", rec.Code, svc.gotCourseID)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPatch, base+"/"+courseID.String(),
		strings.NewReader(`{"name":"EC"}`),
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d (body=%s)", rec.Code, rec.Body)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, base+"/"+courseID.String(), nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE status = %d (body=%s)", rec.Code, rec.Body)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost, base, strings.NewReader(`{"degree_level":"UNDERGRADUATE"}`),
	))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing name status = %d (body=%s)", rec.Code, rec.Body)
	}
}

func TestThemeRoutes(t *testing.T) {
	svc := &fakeService{
		theme: &domain.Theme{
			ID: themeID, ProfessorID: professorID, Title: "Busca semântica",
			Description: "Pesquisa", Active: true, CreatedAt: now,
		},
	}
	mux := newTestMux(svc)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodPost, "/registry/v1/professor/"+professorID.String()+"/theme",
		strings.NewReader(`{"title":"Busca semântica","description":"Pesquisa"}`),
	)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.gotProfessorID != professorID || svc.createThemeInput.Title != "Busca semântica" {
		t.Fatalf("input = %s/%+v", svc.gotProfessorID, svc.createThemeInput)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet,
		"/registry/v1/professor/"+professorID.String()+"/theme/"+themeID.String(),
		nil,
	))
	if rec.Code != http.StatusOK || svc.gotThemeID != themeID {
		t.Fatalf("GET status = %d, themeID = %s", rec.Code, svc.gotThemeID)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPatch,
		"/registry/v1/professor/"+professorID.String()+"/theme/"+themeID.String(),
		strings.NewReader(`{"active":false}`),
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.gotThemeID != themeID || svc.updateThemePatch.Active == nil || *svc.updateThemePatch.Active {
		t.Fatalf("patch = %s/%+v", svc.gotThemeID, svc.updateThemePatch)
	}
}

func TestErrorMapping(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: "not found", err: domain.ErrNotFound, want: http.StatusNotFound},
		{name: "conflict", err: domain.ErrConflict, want: http.StatusConflict},
		{name: "invalid", err: domain.ErrInvalidInput, want: http.StatusBadRequest},
		{name: "internal", err: context.DeadlineExceeded, want: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux := newTestMux(&fakeService{err: tt.err})
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/registry/v1/organization/"+organizationID.String(), nil))
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestInvalidUUIDAndBody(t *testing.T) {
	mux := newTestMux(&fakeService{})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/registry/v1/organization/not-a-uuid", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid uuid status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet,
		"/registry/v1/organization/"+organizationID.String()+"/organizational-unit/not-a-uuid",
		nil,
	))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid organizational unit uuid status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/registry/v1/professor/not-a-uuid", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid professor uuid status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost,
		"/registry/v1/organization/"+organizationID.String()+"/organizational-unit",
		strings.NewReader(`{"type_id":"not-a-uuid","name":"DAINF"}`),
	))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid type_id status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost,
		"/registry/v1/professor",
		strings.NewReader(`{"organizational_unit_id":"not-a-uuid","full_name":"Ada"}`),
	))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid organizational_unit_id status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/registry/v1/organization", strings.NewReader(`{`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid json status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/registry/v1/organization", strings.NewReader(`{}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing kind status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost, "/registry/v1/organization", strings.NewReader(`{"kind":"university"}`),
	))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing name status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost, "/registry/v1/organization/"+organizationID.String()+"/organizational-unit",
		strings.NewReader(`{"name":"DAINF"}`),
	))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing type_id status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost,
		"/registry/v1/organization/"+organizationID.String()+"/organizational-unit-type",
		strings.NewReader(`{"name":"Campus","parent_type_id":"not-a-uuid"}`),
	))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid parent_type_id status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost,
		"/registry/v1/organization/"+organizationID.String()+"/organizational-unit-type",
		strings.NewReader(`{"parent_type_id":"`+parentOrganizationalUnitType.String()+`"}`),
	))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing type name status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost,
		"/registry/v1/organization/"+organizationID.String()+"/organizational-unit-type",
		strings.NewReader(`{`),
	))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid type json status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodDelete,
		"/registry/v1/organization/"+organizationID.String()+"/organizational-unit-type/not-a-uuid",
		nil,
	))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid organizational_unit_type_id status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost, "/registry/v1/professor", strings.NewReader(`{"full_name":"Ada"}`),
	))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing organizational_unit_id status = %d", rec.Code)
	}
}

func TestUnknownRoutesAreNotRegistered(t *testing.T) {
	mux := newTestMux(&fakeService{})

	paths := []string{
		"/registry/v1/organization/" + organizationID.String() + "/unknown",
	}
	for _, path := range paths {
		for _, method := range []string{
			http.MethodGet,
			http.MethodPost,
			http.MethodPatch,
			http.MethodDelete,
		} {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("%s %s status = %d, want %d", method, path, rec.Code, http.StatusNotFound)
			}
		}
	}
}
