package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

var (
	institutionID  = uuid.MustParse("018f0a2b-0000-7000-8000-000000000001")
	departmentID   = uuid.MustParse("018f0a2b-0000-7000-8000-000000000002")
	professorID    = uuid.MustParse("018f0a2b-0000-7000-8000-000000000003")
	themeID        = uuid.MustParse("018f0a2b-0000-7000-8000-000000000004")
	academicTermID = uuid.MustParse("018f0a2b-0000-7000-8000-000000000005")
	now            = time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
)

type fakeService struct {
	err error

	institutions  []domain.Institution
	institution   *domain.Institution
	academicTerms []domain.AcademicTerm
	academicTerm  *domain.AcademicTerm
	departments   []domain.Department
	department    *domain.Department
	professors    []domain.Professor
	professor     *domain.Professor
	themes        []domain.Theme
	theme         *domain.Theme

	createInstitutionInput  domain.InstitutionCreate
	updateInstitutionPatch  domain.InstitutionPatch
	createAcademicTermInput domain.AcademicTermCreate
	updateAcademicTermPatch domain.AcademicTermPatch
	createDepartmentInput   domain.DepartmentCreate
	updateDepartmentPatch   domain.DepartmentPatch
	createProfessorInput    domain.ProfessorCreate
	updateProfessorPatch    domain.ProfessorPatch
	createThemeInput        domain.ThemeCreate
	updateThemePatch        domain.ThemePatch

	gotInstitutionID  uuid.UUID
	gotAcademicTermID uuid.UUID
	gotDepartmentID   uuid.UUID
	gotProfessorID    uuid.UUID
	gotThemeID        uuid.UUID
}

func (f *fakeService) ListInstitutions(context.Context) ([]domain.Institution, error) {
	return f.institutions, f.err
}

func (f *fakeService) GetInstitution(_ context.Context, id uuid.UUID) (*domain.Institution, error) {
	f.gotInstitutionID = id
	return f.institution, f.err
}

func (f *fakeService) CreateInstitution(_ context.Context, input domain.InstitutionCreate) (*domain.Institution, error) {
	f.createInstitutionInput = input
	return f.institution, f.err
}

func (f *fakeService) UpdateInstitution(_ context.Context, id uuid.UUID, patch domain.InstitutionPatch) (*domain.Institution, error) {
	f.gotInstitutionID = id
	f.updateInstitutionPatch = patch
	return f.institution, f.err
}

func (f *fakeService) ListAcademicTerms(_ context.Context, institutionID uuid.UUID) ([]domain.AcademicTerm, error) {
	f.gotInstitutionID = institutionID
	return f.academicTerms, f.err
}

func (f *fakeService) GetAcademicTerm(_ context.Context, institutionID, termID uuid.UUID) (*domain.AcademicTerm, error) {
	f.gotInstitutionID = institutionID
	f.gotAcademicTermID = termID
	return f.academicTerm, f.err
}

func (f *fakeService) CreateAcademicTerm(_ context.Context, institutionID uuid.UUID, input domain.AcademicTermCreate) (*domain.AcademicTerm, error) {
	f.gotInstitutionID = institutionID
	f.createAcademicTermInput = input
	return f.academicTerm, f.err
}

func (f *fakeService) UpdateAcademicTerm(_ context.Context, institutionID, termID uuid.UUID, patch domain.AcademicTermPatch) (*domain.AcademicTerm, error) {
	f.gotInstitutionID = institutionID
	f.gotAcademicTermID = termID
	f.updateAcademicTermPatch = patch
	return f.academicTerm, f.err
}

func (f *fakeService) ListDepartments(_ context.Context, id uuid.UUID) ([]domain.Department, error) {
	f.gotInstitutionID = id
	return f.departments, f.err
}

func (f *fakeService) GetDepartment(_ context.Context, institution, department uuid.UUID) (*domain.Department, error) {
	f.gotInstitutionID = institution
	f.gotDepartmentID = department
	return f.department, f.err
}

func (f *fakeService) CreateDepartment(_ context.Context, institution uuid.UUID, input domain.DepartmentCreate) (*domain.Department, error) {
	f.gotInstitutionID = institution
	f.createDepartmentInput = input
	return f.department, f.err
}

func (f *fakeService) UpdateDepartment(_ context.Context, institution, department uuid.UUID, patch domain.DepartmentPatch) (*domain.Department, error) {
	f.gotInstitutionID = institution
	f.gotDepartmentID = department
	f.updateDepartmentPatch = patch
	return f.department, f.err
}

func (f *fakeService) ListProfessors(context.Context) ([]domain.Professor, error) {
	return f.professors, f.err
}

func (f *fakeService) GetProfessor(_ context.Context, id uuid.UUID) (*domain.Professor, error) {
	f.gotProfessorID = id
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

func newTestMux(svc Service) *http.ServeMux {
	mux := http.NewServeMux()
	NewHandler(svc).Register(mux)
	return mux
}

func TestCreateAndGetInstitution(t *testing.T) {
	svc := &fakeService{
		institution: &domain.Institution{ID: institutionID, Name: "UTFPR", CreatedAt: now},
	}
	mux := newTestMux(svc)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/institution", strings.NewReader(`{"name":" UTFPR "}`))
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d (body=%s)", rec.Code, http.StatusCreated, rec.Body)
	}
	if got := rec.Header().Get("Location"); got != "/institution/"+institutionID.String() {
		t.Fatalf("Location = %q", got)
	}
	if svc.createInstitutionInput.Name != " UTFPR " {
		// A normalização/validação é responsabilidade do serviço.
		t.Fatalf("input = %q", svc.createInstitutionInput.Name)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/institution/"+institutionID.String(), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var institution institutionResponse
	if err := json.NewDecoder(rec.Body).Decode(&institution); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if institution.ID != institutionID.String() || institution.Name != "UTFPR" {
		t.Fatalf("institution = %+v", institution)
	}
	if svc.gotInstitutionID != institutionID {
		t.Fatalf("gotInstitutionID = %s", svc.gotInstitutionID)
	}

	// PATCH /institution/{institution_id}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPatch, "/institution/"+institutionID.String(),
		strings.NewReader(`{"name":"UTFPR Curitiba"}`),
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.gotInstitutionID != institutionID || svc.updateInstitutionPatch.Name == nil || *svc.updateInstitutionPatch.Name != "UTFPR Curitiba" {
		t.Fatalf("patch = %s/%+v", svc.gotInstitutionID, svc.updateInstitutionPatch)
	}
}

func TestListInstitutionsReturnsEmptyArray(t *testing.T) {
	mux := newTestMux(&fakeService{})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/institution", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
		t.Fatalf("body = %q, want []", got)
	}
}

func TestAcademicTermRoutes(t *testing.T) {
	svc := &fakeService{
		academicTerm: &domain.AcademicTerm{
			ID: academicTermID, InstitutionID: institutionID, Year: 2026, Term: 1,
			Name:      "2026/1",
			StartsOn:  time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
			EndsOn:    time.Date(2026, 7, 15, 0, 0, 0, 0, time.UTC),
			CreatedAt: now,
		},
	}
	mux := newTestMux(svc)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodPost, "/institution/"+institutionID.String()+"/academic-term",
		strings.NewReader(`{
			"year":2026,
			"term":1,
			"name":"2026/1",
			"starts_on":"2026-03-01",
			"ends_on":"2026-07-15"
		}`),
	)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST status = %d (body=%s)", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Location"); got != "/institution/"+institutionID.String()+"/academic-term/"+academicTermID.String() {
		t.Fatalf("Location = %q", got)
	}
	if svc.gotInstitutionID != institutionID || svc.createAcademicTermInput.Year != 2026 {
		t.Fatalf("input = %s/%+v", svc.gotInstitutionID, svc.createAcademicTermInput)
	}
	if svc.createAcademicTermInput.StartsOn.Format("2006-01-02") != "2026-03-01" {
		t.Fatalf("starts_on = %s", svc.createAcademicTermInput.StartsOn)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet,
		"/institution/"+institutionID.String()+"/academic-term/"+academicTermID.String(),
		nil,
	))
	if rec.Code != http.StatusOK || svc.gotAcademicTermID != academicTermID {
		t.Fatalf("GET status = %d, termID = %s", rec.Code, svc.gotAcademicTermID)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPatch,
		"/institution/"+institutionID.String()+"/academic-term/"+academicTermID.String(),
		strings.NewReader(`{"name":"2026/1 retificado"}`),
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.updateAcademicTermPatch.Name == nil || *svc.updateAcademicTermPatch.Name != "2026/1 retificado" {
		t.Fatalf("patch = %+v", svc.updateAcademicTermPatch)
	}
}

func TestDepartmentRoutes(t *testing.T) {
	svc := &fakeService{
		department: &domain.Department{
			ID: departmentID, InstitutionID: institutionID, Name: "DAINF", CreatedAt: now,
		},
	}
	mux := newTestMux(svc)

	// POST /institution/{id}/department
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodPost, "/institution/"+institutionID.String()+"/department",
		strings.NewReader(`{"name":"DAINF"}`),
	)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.gotInstitutionID != institutionID || svc.createDepartmentInput.Name != "DAINF" {
		t.Fatalf("input = %s/%q", svc.gotInstitutionID, svc.createDepartmentInput.Name)
	}

	// GET /institution/{id}/department/{department_id}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet,
		"/institution/"+institutionID.String()+"/department/"+departmentID.String(),
		nil,
	))
	if rec.Code != http.StatusOK || svc.gotDepartmentID != departmentID {
		t.Fatalf("GET status = %d, departmentID = %s", rec.Code, svc.gotDepartmentID)
	}

	// PATCH /institution/{institution_id}/department/{department_id}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPatch,
		"/institution/"+institutionID.String()+"/department/"+departmentID.String(),
		strings.NewReader(`{"name":"DAELN"}`),
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.gotDepartmentID != departmentID || svc.updateDepartmentPatch.Name == nil || *svc.updateDepartmentPatch.Name != "DAELN" {
		t.Fatalf("patch = %s/%+v", svc.gotDepartmentID, svc.updateDepartmentPatch)
	}
}

func TestProfessorRoutes(t *testing.T) {
	svc := &fakeService{
		professor: &domain.Professor{
			ID: professorID, DepartmentID: departmentID, FullName: "Ada Lovelace",
			Availabilities: []domain.Availability{{
				AcademicTermID: &academicTermID,
				Available:      true,
				MaxStudents:    2,
				Notes:          "TCC 1",
			}},
			CreatedAt: now,
		},
	}
	mux := newTestMux(svc)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/professor", strings.NewReader(`{
		"department_id":"`+departmentID.String()+`",
		"full_name":"Ada Lovelace",
		"availability":{
			"academic_term_id":"`+academicTermID.String()+`",
			"available":true,
			"max_students":2,
			"notes":"TCC 1"
		}
	}`))
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.createProfessorInput.DepartmentID != departmentID || svc.createProfessorInput.FullName != "Ada Lovelace" {
		t.Fatalf("input = %+v", svc.createProfessorInput)
	}
	if svc.createProfessorInput.Availability == nil ||
		svc.createProfessorInput.Availability.AcademicTermID == nil ||
		*svc.createProfessorInput.Availability.AcademicTermID != academicTermID {
		t.Fatalf("availability = %+v", svc.createProfessorInput.Availability)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/professor/"+professorID.String(), nil))
	if rec.Code != http.StatusOK || svc.gotProfessorID != professorID {
		t.Fatalf("GET status = %d, id = %s", rec.Code, svc.gotProfessorID)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPatch, "/professor/"+professorID.String(),
		strings.NewReader(`{"full_name":"Ada L."}`),
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d (body=%s)", rec.Code, rec.Body)
	}
	if svc.gotProfessorID != professorID || svc.updateProfessorPatch.FullName == nil || *svc.updateProfessorPatch.FullName != "Ada L." {
		t.Fatalf("patch = %s/%+v", svc.gotProfessorID, svc.updateProfessorPatch)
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
		http.MethodPost, "/professor/"+professorID.String()+"/theme",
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
		"/professor/"+professorID.String()+"/theme/"+themeID.String(),
		nil,
	))
	if rec.Code != http.StatusOK || svc.gotThemeID != themeID {
		t.Fatalf("GET status = %d, themeID = %s", rec.Code, svc.gotThemeID)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPatch,
		"/professor/"+professorID.String()+"/theme/"+themeID.String(),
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
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/institution/"+institutionID.String(), nil))
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestInvalidUUIDAndBody(t *testing.T) {
	mux := newTestMux(&fakeService{})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/institution/not-a-uuid", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid uuid status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/institution", strings.NewReader(`{`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid json status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/institution", strings.NewReader(`{}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing name status = %d", rec.Code)
	}
}
