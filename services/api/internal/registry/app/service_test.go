package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

type fakeStore struct {
	domain.Store

	createdInstitution  domain.InstitutionCreate
	updateInstitution   domain.InstitutionPatch
	createdAcademicTerm domain.AcademicTermCreate
	academicTermPatch   domain.AcademicTermPatch
	createdDepartment   domain.DepartmentCreate
	departmentPatch     domain.DepartmentPatch
	createdProfessor    domain.ProfessorCreate
	professorPatch      domain.ProfessorPatch
	createdTheme        domain.ThemeCreate
	themePatch          domain.ThemePatch
}

func (f *fakeStore) CreateInstitution(_ context.Context, input domain.InstitutionCreate) (*domain.Institution, error) {
	f.createdInstitution = input
	return &domain.Institution{Name: input.Name}, nil
}

func (f *fakeStore) UpdateInstitution(_ context.Context, _ uuid.UUID, patch domain.InstitutionPatch) (*domain.Institution, error) {
	f.updateInstitution = patch
	return &domain.Institution{}, nil
}

func (f *fakeStore) CreateAcademicTerm(_ context.Context, _ uuid.UUID, input domain.AcademicTermCreate) (*domain.AcademicTerm, error) {
	f.createdAcademicTerm = input
	return &domain.AcademicTerm{Name: input.Name}, nil
}

func (f *fakeStore) UpdateAcademicTerm(_ context.Context, _, _ uuid.UUID, patch domain.AcademicTermPatch) (*domain.AcademicTerm, error) {
	f.academicTermPatch = patch
	return &domain.AcademicTerm{}, nil
}

func (f *fakeStore) CreateDepartment(_ context.Context, _ uuid.UUID, input domain.DepartmentCreate) (*domain.Department, error) {
	f.createdDepartment = input
	return &domain.Department{Name: input.Name}, nil
}

func (f *fakeStore) UpdateDepartment(_ context.Context, _, _ uuid.UUID, patch domain.DepartmentPatch) (*domain.Department, error) {
	f.departmentPatch = patch
	return &domain.Department{}, nil
}

func (f *fakeStore) CreateProfessor(_ context.Context, input domain.ProfessorCreate) (*domain.Professor, error) {
	f.createdProfessor = input
	return &domain.Professor{FullName: input.FullName}, nil
}

func (f *fakeStore) UpdateProfessor(_ context.Context, _ uuid.UUID, patch domain.ProfessorPatch) (*domain.Professor, error) {
	f.professorPatch = patch
	return &domain.Professor{}, nil
}

func (f *fakeStore) CreateTheme(_ context.Context, _ uuid.UUID, input domain.ThemeCreate) (*domain.Theme, error) {
	f.createdTheme = input
	return &domain.Theme{Title: input.Title}, nil
}

func (f *fakeStore) UpdateTheme(_ context.Context, _, _ uuid.UUID, patch domain.ThemePatch) (*domain.Theme, error) {
	f.themePatch = patch
	return &domain.Theme{}, nil
}

func TestCreateInstitutionTrimsName(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)

	if _, err := service.CreateInstitution(context.Background(), domain.InstitutionCreate{Name: "  UTFPR  "}); err != nil {
		t.Fatalf("CreateInstitution() error = %v", err)
	}
	if store.createdInstitution.Name != "UTFPR" {
		t.Fatalf("name = %q", store.createdInstitution.Name)
	}

	if _, err := service.CreateInstitution(context.Background(), domain.InstitutionCreate{Name: "  "}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank name error = %v", err)
	}
}

func TestUpdateInstitutionValidation(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)

	name := " UTFPR Curitiba "
	if _, err := service.UpdateInstitution(context.Background(), uuid.New(), domain.InstitutionPatch{Name: &name}); err != nil {
		t.Fatalf("UpdateInstitution() error = %v", err)
	}
	if store.updateInstitution.Name == nil || *store.updateInstitution.Name != "UTFPR Curitiba" {
		t.Fatalf("patch = %+v", store.updateInstitution)
	}

	if _, err := service.UpdateInstitution(context.Background(), uuid.New(), domain.InstitutionPatch{}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("empty patch error = %v", err)
	}
	blank := " "
	if _, err := service.UpdateInstitution(context.Background(), uuid.New(), domain.InstitutionPatch{Name: &blank}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank name error = %v", err)
	}
}

func TestAcademicTermValidation(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)

	startsOn := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	endsOn := time.Date(2026, 7, 15, 0, 0, 0, 0, time.UTC)
	if _, err := service.CreateAcademicTerm(context.Background(), uuid.New(), domain.AcademicTermCreate{
		Year:     2026,
		Term:     1,
		Name:     " 2026/1 ",
		StartsOn: startsOn,
		EndsOn:   endsOn,
	}); err != nil {
		t.Fatalf("CreateAcademicTerm() error = %v", err)
	}
	if store.createdAcademicTerm.Name != "2026/1" {
		t.Fatalf("name = %q", store.createdAcademicTerm.Name)
	}

	if _, err := service.CreateAcademicTerm(context.Background(), uuid.New(), domain.AcademicTermCreate{
		Year: 2026, Term: 1, Name: "2026/1", StartsOn: endsOn, EndsOn: startsOn,
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("inverted period error = %v", err)
	}
	if _, err := service.CreateAcademicTerm(context.Background(), uuid.New(), domain.AcademicTermCreate{
		Year: 2026, Term: 5, Name: "2026/5", StartsOn: startsOn, EndsOn: endsOn,
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("invalid term error = %v", err)
	}
	if _, err := service.UpdateAcademicTerm(context.Background(), uuid.New(), uuid.New(), domain.AcademicTermPatch{}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("empty patch error = %v", err)
	}
}

func TestCreateDepartmentValidatesName(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)

	if _, err := service.CreateDepartment(context.Background(), uuid.New(), domain.DepartmentCreate{Name: " DAINF "}); err != nil {
		t.Fatalf("CreateDepartment() error = %v", err)
	}
	if store.createdDepartment.Name != "DAINF" {
		t.Fatalf("name = %q", store.createdDepartment.Name)
	}

	if _, err := service.CreateDepartment(context.Background(), uuid.Nil, domain.DepartmentCreate{Name: "DAINF"}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("nil institution error = %v", err)
	}
	if _, err := service.CreateDepartment(context.Background(), uuid.New(), domain.DepartmentCreate{}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank name error = %v", err)
	}
}

func TestUpdateDepartmentRequiresName(t *testing.T) {
	service := NewService(&fakeStore{})

	if _, err := service.UpdateDepartment(context.Background(), uuid.New(), uuid.New(), domain.DepartmentPatch{}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("empty patch error = %v", err)
	}

	blank := "  "
	if _, err := service.UpdateDepartment(context.Background(), uuid.New(), uuid.New(), domain.DepartmentPatch{Name: &blank}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank name error = %v", err)
	}
}

func TestCreateProfessorValidation(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)

	termID := uuid.New()
	if _, err := service.CreateProfessor(context.Background(), domain.ProfessorCreate{
		DepartmentID: uuid.New(),
		FullName:     " Ada ",
		Availability: &domain.AvailabilityPatch{
			AcademicTermID: &termID,
			Available:      boolPtr(true),
			MaxStudents:    intPtr(2),
		},
	}); err != nil {
		t.Fatalf("CreateProfessor() error = %v", err)
	}
	if store.createdProfessor.FullName != "Ada" {
		t.Fatalf("full name = %q", store.createdProfessor.FullName)
	}

	if _, err := service.CreateProfessor(context.Background(), domain.ProfessorCreate{FullName: "Ada"}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("missing department error = %v", err)
	}
	if _, err := service.CreateProfessor(context.Background(), domain.ProfessorCreate{DepartmentID: uuid.New()}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("missing name error = %v", err)
	}
	if _, err := service.CreateProfessor(context.Background(), domain.ProfessorCreate{
		DepartmentID: uuid.New(),
		FullName:     "Ada",
		Availability: &domain.AvailabilityPatch{MaxStudents: intPtr(-1)},
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("missing academic term error = %v", err)
	}
	termID = uuid.New()
	if _, err := service.CreateProfessor(context.Background(), domain.ProfessorCreate{
		DepartmentID: uuid.New(),
		FullName:     "Ada",
		Availability: &domain.AvailabilityPatch{
			AcademicTermID: &termID,
			MaxStudents:    intPtr(-1),
		},
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("negative max students error = %v", err)
	}
}

func TestUpdateProfessorValidation(t *testing.T) {
	service := NewService(&fakeStore{})

	if _, err := service.UpdateProfessor(context.Background(), uuid.New(), domain.ProfessorPatch{}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("empty patch error = %v", err)
	}
	blank := " "
	if _, err := service.UpdateProfessor(context.Background(), uuid.New(), domain.ProfessorPatch{FullName: &blank}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank name error = %v", err)
	}
}

func TestThemeValidation(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)

	if _, err := service.CreateTheme(context.Background(), uuid.New(), domain.ThemeCreate{
		Title:       " Busca ",
		Description: " semântica ",
	}); err != nil {
		t.Fatalf("CreateTheme() error = %v", err)
	}
	if store.createdTheme.Title != "Busca" || store.createdTheme.Description != "semântica" {
		t.Fatalf("theme = %+v", store.createdTheme)
	}

	if _, err := service.CreateTheme(context.Background(), uuid.New(), domain.ThemeCreate{}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank title error = %v", err)
	}
	if _, err := service.UpdateTheme(context.Background(), uuid.New(), uuid.New(), domain.ThemePatch{}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("empty patch error = %v", err)
	}
	blank := " "
	if _, err := service.UpdateTheme(context.Background(), uuid.New(), uuid.New(), domain.ThemePatch{Title: &blank}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank title error = %v", err)
	}
}

func boolPtr(value bool) *bool { return &value }

func intPtr(value int) *int { return &value }
