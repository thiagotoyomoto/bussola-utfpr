package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

type fakeStore struct {
	domain.Store

	createdOrganization domain.OrganizationCreate
	organizationPatch   domain.OrganizationPatch
	createdAcademicTerm domain.AcademicTermCreate
	academicTermPatch   domain.AcademicTermPatch
	createdUnit         domain.OrganizationalUnitCreate
	unitPatch           domain.OrganizationalUnitPatch
	createUnitTypeInput domain.OrganizationalUnitTypeCreate
	listUnitTypesOrgID  uuid.UUID
	createUnitTypeOrgID uuid.UUID
	deleteUnitTypeOrgID uuid.UUID
	deleteUnitTypeID    uuid.UUID
	createdProfessor    domain.ProfessorCreate
	professorPatch      domain.ProfessorPatch
	deletedProfessorID  uuid.UUID
	gotProfessorEmail   string
	gotProfessorUserID  uuid.UUID
	byUserProfessor     *domain.Professor
	linkedProfessorID   uuid.UUID
	linkedUserID        uuid.UUID
	linkErr             error
	createdTheme        domain.ThemeCreate
	themePatch          domain.ThemePatch
	createdCourse       domain.CourseCreate
	coursePatch         domain.CoursePatch
}

func (f *fakeStore) CreateOrganization(_ context.Context, input domain.OrganizationCreate) (*domain.Organization, error) {
	f.createdOrganization = input
	return &domain.Organization{Kind: input.Kind, Name: input.Name}, nil
}

func (f *fakeStore) UpdateOrganization(_ context.Context, _ uuid.UUID, patch domain.OrganizationPatch) (*domain.Organization, error) {
	f.organizationPatch = patch
	return &domain.Organization{}, nil
}

func (f *fakeStore) CreateAcademicTerm(_ context.Context, _ uuid.UUID, input domain.AcademicTermCreate) (*domain.AcademicTerm, error) {
	f.createdAcademicTerm = input
	return &domain.AcademicTerm{Name: input.Name}, nil
}

func (f *fakeStore) UpdateAcademicTerm(_ context.Context, _, _ uuid.UUID, patch domain.AcademicTermPatch) (*domain.AcademicTerm, error) {
	f.academicTermPatch = patch
	return &domain.AcademicTerm{}, nil
}

func (f *fakeStore) ListOrganizationalUnitTypes(_ context.Context, organizationID uuid.UUID) ([]domain.OrganizationalUnitType, error) {
	f.listUnitTypesOrgID = organizationID
	return []domain.OrganizationalUnitType{}, nil
}

func (f *fakeStore) CreateOrganizationalUnitType(_ context.Context, organizationID uuid.UUID, input domain.OrganizationalUnitTypeCreate) (*domain.OrganizationalUnitType, error) {
	f.createUnitTypeOrgID = organizationID
	f.createUnitTypeInput = input
	return &domain.OrganizationalUnitType{
		OrganizationID: organizationID,
		Name:           input.Name,
		ParentTypeID:   input.ParentTypeID,
		Level:          1,
	}, nil
}

func (f *fakeStore) DeleteOrganizationalUnitType(_ context.Context, organizationID, unitTypeID uuid.UUID) error {
	f.deleteUnitTypeOrgID = organizationID
	f.deleteUnitTypeID = unitTypeID
	return nil
}

func (f *fakeStore) CreateOrganizationalUnit(_ context.Context, _ uuid.UUID, input domain.OrganizationalUnitCreate) (*domain.OrganizationalUnit, error) {
	f.createdUnit = input
	return &domain.OrganizationalUnit{Name: input.Name, TypeID: input.TypeID}, nil
}

func (f *fakeStore) UpdateOrganizationalUnit(_ context.Context, _, _ uuid.UUID, patch domain.OrganizationalUnitPatch) (*domain.OrganizationalUnit, error) {
	f.unitPatch = patch
	return &domain.OrganizationalUnit{}, nil
}

func (f *fakeStore) CreateProfessor(_ context.Context, input domain.ProfessorCreate) (*domain.Professor, error) {
	f.createdProfessor = input
	return &domain.Professor{
		OrganizationalUnitID: input.OrganizationalUnitID,
		FullName:             input.FullName,
		Email:                input.Email,
	}, nil
}

func (f *fakeStore) GetProfessorByEmail(_ context.Context, email string) (*domain.Professor, error) {
	f.gotProfessorEmail = email
	return &domain.Professor{Email: email}, nil
}

func (f *fakeStore) GetProfessorByUserID(_ context.Context, userID uuid.UUID) (*domain.Professor, error) {
	f.gotProfessorUserID = userID
	if f.byUserProfessor != nil {
		return f.byUserProfessor, nil
	}
	return &domain.Professor{}, nil
}

func (f *fakeStore) UpdateProfessor(_ context.Context, _ uuid.UUID, patch domain.ProfessorPatch) (*domain.Professor, error) {
	f.professorPatch = patch
	return &domain.Professor{}, nil
}

func (f *fakeStore) DeleteProfessor(_ context.Context, id uuid.UUID) error {
	f.deletedProfessorID = id
	return nil
}

func (f *fakeStore) LinkProfessorUser(_ context.Context, professorID, userID uuid.UUID) error {
	f.linkedProfessorID = professorID
	f.linkedUserID = userID
	return f.linkErr
}

func (f *fakeStore) CreateTheme(_ context.Context, _ uuid.UUID, input domain.ThemeCreate) (*domain.Theme, error) {
	f.createdTheme = input
	return &domain.Theme{Title: input.Title}, nil
}

func (f *fakeStore) UpdateTheme(_ context.Context, _, _ uuid.UUID, patch domain.ThemePatch) (*domain.Theme, error) {
	f.themePatch = patch
	return &domain.Theme{}, nil
}

func (f *fakeStore) CreateCourse(_ context.Context, _, _ uuid.UUID, input domain.CourseCreate) (*domain.Course, error) {
	f.createdCourse = input
	return &domain.Course{Name: input.Name, DegreeLevel: input.DegreeLevel}, nil
}

func (f *fakeStore) UpdateCourse(_ context.Context, _, _, _ uuid.UUID, patch domain.CoursePatch) (*domain.Course, error) {
	f.coursePatch = patch
	return &domain.Course{}, nil
}

func (f *fakeStore) DeleteCourse(_ context.Context, _, _, _ uuid.UUID) error {
	return nil
}

func TestCreateOrganizationTrimsFields(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)

	if _, err := service.CreateOrganization(context.Background(), domain.OrganizationCreate{
		Kind:        domain.OrganizationKindUniversity,
		Name:        "  UTFPR  ",
		Acronym:     "  UTFPR ",
		Description: "  Instituição federal  ",
	}); err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	if store.createdOrganization.Name != "UTFPR" {
		t.Fatalf("name = %q", store.createdOrganization.Name)
	}
	if store.createdOrganization.Acronym != "UTFPR" {
		t.Fatalf("acronym = %q", store.createdOrganization.Acronym)
	}
	if store.createdOrganization.Description != "Instituição federal" {
		t.Fatalf("description = %q", store.createdOrganization.Description)
	}
	if store.createdOrganization.Kind != domain.OrganizationKindUniversity {
		t.Fatalf("kind = %q", store.createdOrganization.Kind)
	}

	if _, err := service.CreateOrganization(context.Background(), domain.OrganizationCreate{
		Kind: "empresa", Name: "UTFPR",
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("invalid kind error = %v", err)
	}
	if _, err := service.CreateOrganization(context.Background(), domain.OrganizationCreate{
		Name: "UTFPR",
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("missing kind error = %v", err)
	}
	if _, err := service.CreateOrganization(context.Background(), domain.OrganizationCreate{
		Kind: domain.OrganizationKindUniversity, Name: "  ",
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank name error = %v", err)
	}
	if _, err := service.CreateOrganization(context.Background(), domain.OrganizationCreate{
		Kind: domain.OrganizationKindUniversity, Name: strings.Repeat("a", 256),
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("long name error = %v", err)
	}
	if _, err := service.CreateOrganization(context.Background(), domain.OrganizationCreate{
		Kind: domain.OrganizationKindUniversity, Name: "UTFPR", Acronym: strings.Repeat("a", 61),
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("long acronym error = %v", err)
	}
}

func TestUpdateOrganizationValidation(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)

	name := " UTFPR Curitiba "
	if _, err := service.UpdateOrganization(context.Background(), uuid.New(), domain.OrganizationPatch{Name: &name}); err != nil {
		t.Fatalf("UpdateOrganization() error = %v", err)
	}
	if store.organizationPatch.Name == nil || *store.organizationPatch.Name != "UTFPR Curitiba" {
		t.Fatalf("patch = %+v", store.organizationPatch)
	}

	if _, err := service.UpdateOrganization(context.Background(), uuid.New(), domain.OrganizationPatch{}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("empty patch error = %v", err)
	}
	blank := " "
	if _, err := service.UpdateOrganization(context.Background(), uuid.New(), domain.OrganizationPatch{Name: &blank}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank name error = %v", err)
	}
	invalidKind := domain.OrganizationKind("empresa")
	if _, err := service.UpdateOrganization(context.Background(), uuid.New(), domain.OrganizationPatch{Kind: &invalidKind}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("invalid kind error = %v", err)
	}
	longAcronym := strings.Repeat("a", 61)
	if _, err := service.UpdateOrganization(context.Background(), uuid.New(), domain.OrganizationPatch{Acronym: &longAcronym}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("long acronym error = %v", err)
	}
	if _, err := service.UpdateOrganization(context.Background(), uuid.Nil, domain.OrganizationPatch{Name: &name}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("nil id error = %v", err)
	}
}

func TestOrganizationalUnitTypeValidation(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)
	ctx := context.Background()
	organizationID := uuid.New()
	parentTypeID := uuid.New()

	if _, err := service.CreateOrganizationalUnitType(ctx, organizationID, domain.OrganizationalUnitTypeCreate{
		Name:         " Campus ",
		ParentTypeID: &parentTypeID,
	}); err != nil {
		t.Fatalf("CreateOrganizationalUnitType() error = %v", err)
	}
	if store.createUnitTypeOrgID != organizationID {
		t.Fatalf("organization_id = %s", store.createUnitTypeOrgID)
	}
	if store.createUnitTypeInput.Name != "Campus" {
		t.Fatalf("name = %q", store.createUnitTypeInput.Name)
	}
	if store.createUnitTypeInput.ParentTypeID == nil || *store.createUnitTypeInput.ParentTypeID != parentTypeID {
		t.Fatalf("parent_type_id = %+v", store.createUnitTypeInput.ParentTypeID)
	}

	if _, err := service.CreateOrganizationalUnitType(ctx, organizationID, domain.OrganizationalUnitTypeCreate{
		Name: " Departamento ",
	}); err != nil {
		t.Fatalf("CreateOrganizationalUnitType() root error = %v", err)
	}
	if store.createUnitTypeInput.Name != "Departamento" || store.createUnitTypeInput.ParentTypeID != nil {
		t.Fatalf("root input = %+v", store.createUnitTypeInput)
	}

	if _, err := service.CreateOrganizationalUnitType(ctx, uuid.Nil, domain.OrganizationalUnitTypeCreate{
		Name: "Campus",
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("nil organization error = %v", err)
	}
	if _, err := service.CreateOrganizationalUnitType(ctx, organizationID, domain.OrganizationalUnitTypeCreate{
		Name: "   ",
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank name error = %v", err)
	}
	if _, err := service.CreateOrganizationalUnitType(ctx, organizationID, domain.OrganizationalUnitTypeCreate{
		Name: strings.Repeat("a", 121),
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("long name error = %v", err)
	}
	nilParent := uuid.Nil
	if _, err := service.CreateOrganizationalUnitType(ctx, organizationID, domain.OrganizationalUnitTypeCreate{
		Name:         "Campus",
		ParentTypeID: &nilParent,
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("nil parent error = %v", err)
	}

	if _, err := service.ListOrganizationalUnitTypes(ctx, organizationID); err != nil {
		t.Fatalf("ListOrganizationalUnitTypes() error = %v", err)
	}
	if store.listUnitTypesOrgID != organizationID {
		t.Fatalf("list organization_id = %s", store.listUnitTypesOrgID)
	}

	unitTypeID := uuid.New()
	if err := service.DeleteOrganizationalUnitType(ctx, organizationID, unitTypeID); err != nil {
		t.Fatalf("DeleteOrganizationalUnitType() error = %v", err)
	}
	if store.deleteUnitTypeOrgID != organizationID || store.deleteUnitTypeID != unitTypeID {
		t.Fatalf("delete ids = %s/%s", store.deleteUnitTypeOrgID, store.deleteUnitTypeID)
	}
	if err := service.DeleteOrganizationalUnitType(ctx, uuid.Nil, unitTypeID); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("delete nil organization error = %v", err)
	}
	if err := service.DeleteOrganizationalUnitType(ctx, organizationID, uuid.Nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("delete nil type error = %v", err)
	}
}

func TestAcademicTermValidation(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)

	startsOn := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	endsOn := time.Date(2026, 7, 15, 0, 0, 0, 0, time.UTC)
	if _, err := service.CreateAcademicTerm(context.Background(), uuid.New(), domain.AcademicTermCreate{
		Name:     " 2026.1 ",
		StartsOn: startsOn,
		EndsOn:   endsOn,
	}); err != nil {
		t.Fatalf("CreateAcademicTerm() error = %v", err)
	}
	if store.createdAcademicTerm.Name != "2026.1" {
		t.Fatalf("name = %q", store.createdAcademicTerm.Name)
	}

	if _, err := service.CreateAcademicTerm(context.Background(), uuid.New(), domain.AcademicTermCreate{
		Name: "2026.1", StartsOn: endsOn, EndsOn: startsOn,
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("inverted period error = %v", err)
	}
	if _, err := service.CreateAcademicTerm(context.Background(), uuid.New(), domain.AcademicTermCreate{
		Name: "   ", StartsOn: startsOn, EndsOn: endsOn,
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank name error = %v", err)
	}
	if _, err := service.UpdateAcademicTerm(context.Background(), uuid.New(), uuid.New(), domain.AcademicTermPatch{}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("empty patch error = %v", err)
	}
}

func TestCreateOrganizationalUnitValidatesFields(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)

	typeID := uuid.New()
	if _, err := service.CreateOrganizationalUnit(context.Background(), uuid.New(), domain.OrganizationalUnitCreate{
		TypeID:      typeID,
		Name:        " DAINF ",
		Acronym:     " DAINF ",
		Description: " departamento ",
	}); err != nil {
		t.Fatalf("CreateOrganizationalUnit() error = %v", err)
	}
	if store.createdUnit.Name != "DAINF" {
		t.Fatalf("name = %q", store.createdUnit.Name)
	}
	if store.createdUnit.Acronym != "DAINF" || store.createdUnit.Description != "departamento" {
		t.Fatalf("unit = %+v", store.createdUnit)
	}
	if store.createdUnit.TypeID != typeID {
		t.Fatalf("type_id = %s", store.createdUnit.TypeID)
	}

	if _, err := service.CreateOrganizationalUnit(context.Background(), uuid.Nil, domain.OrganizationalUnitCreate{
		TypeID: typeID, Name: "DAINF",
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("nil organization error = %v", err)
	}
	if _, err := service.CreateOrganizationalUnit(context.Background(), uuid.New(), domain.OrganizationalUnitCreate{
		Name: "DAINF",
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("missing type error = %v", err)
	}
	if _, err := service.CreateOrganizationalUnit(context.Background(), uuid.New(), domain.OrganizationalUnitCreate{
		TypeID: typeID,
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank name error = %v", err)
	}
	if _, err := service.CreateOrganizationalUnit(context.Background(), uuid.New(), domain.OrganizationalUnitCreate{
		TypeID: typeID, Name: strings.Repeat("a", 256),
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("long name error = %v", err)
	}
	if _, err := service.CreateOrganizationalUnit(context.Background(), uuid.New(), domain.OrganizationalUnitCreate{
		TypeID: typeID, Name: "DAINF", Acronym: strings.Repeat("a", 61),
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("long acronym error = %v", err)
	}
	nilParent := uuid.Nil
	if _, err := service.CreateOrganizationalUnit(context.Background(), uuid.New(), domain.OrganizationalUnitCreate{
		TypeID: typeID, Name: "DAINF", ParentID: &nilParent,
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("nil parent error = %v", err)
	}
}

func TestUpdateOrganizationalUnitRequiresName(t *testing.T) {
	service := NewService(&fakeStore{})

	if _, err := service.UpdateOrganizationalUnit(context.Background(), uuid.New(), uuid.New(), domain.OrganizationalUnitPatch{}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("empty patch error = %v", err)
	}

	blank := "  "
	if _, err := service.UpdateOrganizationalUnit(context.Background(), uuid.New(), uuid.New(), domain.OrganizationalUnitPatch{Name: &blank}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank name error = %v", err)
	}
}

func TestValidOrganizationKinds(t *testing.T) {
	for _, kind := range []domain.OrganizationKind{
		domain.OrganizationKindUniversity,
		domain.OrganizationKindResearchCenter,
		domain.OrganizationKindInstitute,
		domain.OrganizationKindCollege,
		domain.OrganizationKindOther,
	} {
		if !domain.IsValidOrganizationKind(kind) {
			t.Fatalf("kind %q deveria ser válido", kind)
		}
	}
	if domain.IsValidOrganizationKind("") || domain.IsValidOrganizationKind("company") {
		t.Fatal("kind inválido aceito")
	}
}

func TestInvalidUUIDs(t *testing.T) {
	service := NewService(&fakeStore{})
	ctx := context.Background()
	id := uuid.New()
	name := "DAINF"

	tests := []struct {
		name string
		call func() error
	}{
		{"GetOrganization", func() error {
			_, err := service.GetOrganization(ctx, uuid.Nil)
			return err
		}},
		{"ListAcademicTerms", func() error {
			_, err := service.ListAcademicTerms(ctx, uuid.Nil)
			return err
		}},
		{"GetAcademicTerm", func() error {
			_, err := service.GetAcademicTerm(ctx, uuid.Nil, id)
			return err
		}},
		{"CreateAcademicTerm", func() error {
			_, err := service.CreateAcademicTerm(ctx, uuid.Nil, domain.AcademicTermCreate{})
			return err
		}},
		{"UpdateAcademicTerm", func() error {
			_, err := service.UpdateAcademicTerm(ctx, id, uuid.Nil, domain.AcademicTermPatch{})
			return err
		}},
		{"ListOrganizationalUnitTypes", func() error {
			_, err := service.ListOrganizationalUnitTypes(ctx, uuid.Nil)
			return err
		}},
		{"CreateOrganizationalUnitType", func() error {
			_, err := service.CreateOrganizationalUnitType(ctx, uuid.Nil, domain.OrganizationalUnitTypeCreate{Name: "Campus"})
			return err
		}},
		{"DeleteOrganizationalUnitType", func() error {
			return service.DeleteOrganizationalUnitType(ctx, id, uuid.Nil)
		}},
		{"ListOrganizationalUnits", func() error {
			_, err := service.ListOrganizationalUnits(ctx, uuid.Nil, "", 0, 0)
			return err
		}},
		{"GetOrganizationalUnit", func() error {
			_, err := service.GetOrganizationalUnit(ctx, uuid.Nil, id)
			return err
		}},
		{"UpdateOrganizationalUnit", func() error {
			_, err := service.UpdateOrganizationalUnit(
				ctx, id, uuid.Nil, domain.OrganizationalUnitPatch{Name: &name},
			)
			return err
		}},
		{"GetProfessor", func() error {
			_, err := service.GetProfessor(ctx, uuid.Nil)
			return err
		}},
		{"DeleteProfessor", func() error {
			return service.DeleteProfessor(ctx, uuid.Nil)
		}},
		{"ListThemes", func() error {
			_, err := service.ListThemes(ctx, uuid.Nil)
			return err
		}},
		{"GetTheme", func() error {
			_, err := service.GetTheme(ctx, id, uuid.Nil)
			return err
		}},
		{"CreateTheme", func() error {
			_, err := service.CreateTheme(ctx, uuid.Nil, domain.ThemeCreate{Title: "tema"})
			return err
		}},
		{"UpdateTheme", func() error {
			_, err := service.UpdateTheme(ctx, id, uuid.Nil, domain.ThemePatch{})
			return err
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); !errors.Is(err, domain.ErrInvalidInput) {
				t.Fatalf("error = %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestCreateProfessorValidation(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)

	unitID := uuid.New()
	if _, err := service.CreateProfessor(context.Background(), domain.ProfessorCreate{
		OrganizationalUnitID: unitID,
		FullName:             " Ada ",
		Email:                " Ada.Lovelace@UTFPR.EDU.BR ",
	}); err != nil {
		t.Fatalf("CreateProfessor() error = %v", err)
	}
	if store.createdProfessor.FullName != "Ada" {
		t.Fatalf("full name = %q", store.createdProfessor.FullName)
	}
	if store.createdProfessor.Email != "ada.lovelace@utfpr.edu.br" {
		t.Fatalf("email = %q", store.createdProfessor.Email)
	}
	if store.createdProfessor.OrganizationalUnitID != unitID {
		t.Fatalf("organizational_unit_id = %s", store.createdProfessor.OrganizationalUnitID)
	}

	if _, err := service.CreateProfessor(context.Background(), domain.ProfessorCreate{FullName: "Ada"}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("missing unit error = %v", err)
	}
	if _, err := service.CreateProfessor(context.Background(), domain.ProfessorCreate{OrganizationalUnitID: uuid.New()}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("missing name error = %v", err)
	}
	if _, err := service.CreateProfessor(context.Background(), domain.ProfessorCreate{
		OrganizationalUnitID: unitID,
		FullName:             "Ada",
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("missing email error = %v", err)
	}
	if _, err := service.CreateProfessor(context.Background(), domain.ProfessorCreate{
		OrganizationalUnitID: unitID,
		FullName:             "Ada",
		Email:                "nao-e-email",
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("invalid email error = %v", err)
	}
	if _, err := service.CreateProfessor(context.Background(), domain.ProfessorCreate{
		OrganizationalUnitID: unitID,
		FullName:             "Ada",
		Email:                "ada@gmail.com",
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("non-institutional email error = %v", err)
	}
	if _, err := service.GetProfessorByEmail(context.Background(), " Ada@UTFPR.edu.br "); err != nil {
		t.Fatalf("GetProfessorByEmail() error = %v", err)
	}
	if store.gotProfessorEmail != "ada@utfpr.edu.br" {
		t.Fatalf("lookup email = %q", store.gotProfessorEmail)
	}
	if _, err := service.GetProfessorByEmail(context.Background(), " "); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("missing lookup email error = %v", err)
	}
}

func TestUpdateProfessorValidation(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)

	if _, err := service.UpdateProfessor(context.Background(), uuid.New(), domain.ProfessorPatch{}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("empty patch error = %v", err)
	}
	blank := " "
	if _, err := service.UpdateProfessor(context.Background(), uuid.New(), domain.ProfessorPatch{FullName: &blank}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank name error = %v", err)
	}
	nilUnit := uuid.Nil
	if _, err := service.UpdateProfessor(context.Background(), uuid.New(), domain.ProfessorPatch{OrganizationalUnitID: &nilUnit}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("nil unit error = %v", err)
	}
	email := " Ada@UTFPR.edu.br "
	if _, err := service.UpdateProfessor(context.Background(), uuid.New(), domain.ProfessorPatch{Email: &email}); err != nil {
		t.Fatalf("UpdateProfessor(email) error = %v", err)
	}
	if store.professorPatch.Email == nil || *store.professorPatch.Email != "ada@utfpr.edu.br" {
		t.Fatalf("email patch = %v", store.professorPatch.Email)
	}
	invalidEmail := "nao-e-email"
	if _, err := service.UpdateProfessor(context.Background(), uuid.New(), domain.ProfessorPatch{Email: &invalidEmail}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("invalid email error = %v", err)
	}
	blankEmail := "   "
	if _, err := service.UpdateProfessor(context.Background(), uuid.New(), domain.ProfessorPatch{Email: &blankEmail}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank email error = %v", err)
	}
}

func TestLinkProfessorUserValidation(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)
	professorID := uuid.New()
	userID := uuid.New()

	if err := service.LinkProfessorUser(context.Background(), professorID, userID); err != nil {
		t.Fatalf("LinkProfessorUser() error = %v", err)
	}
	if store.linkedProfessorID != professorID || store.linkedUserID != userID {
		t.Fatalf("link = %s/%s", store.linkedProfessorID, store.linkedUserID)
	}
	if err := service.LinkProfessorUser(context.Background(), uuid.Nil, userID); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("nil professor error = %v", err)
	}
	if err := service.LinkProfessorUser(context.Background(), professorID, uuid.Nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("nil user error = %v", err)
	}
}

func TestGetProfessorByUserIDValidation(t *testing.T) {
	store := &fakeStore{byUserProfessor: &domain.Professor{FullName: "Docente"}}
	service := NewService(store)
	userID := uuid.New()

	got, err := service.GetProfessorByUserID(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetProfessorByUserID() error = %v", err)
	}
	if got == nil || got.FullName != "Docente" || store.gotProfessorUserID != userID {
		t.Fatalf("professor = %+v, userID = %s", got, store.gotProfessorUserID)
	}
	if _, err := service.GetProfessorByUserID(context.Background(), uuid.Nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("nil user error = %v", err)
	}
}

func TestDeleteProfessor(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)
	professorID := uuid.New()

	if err := service.DeleteProfessor(context.Background(), professorID); err != nil {
		t.Fatalf("DeleteProfessor() error = %v", err)
	}
	if store.deletedProfessorID != professorID {
		t.Fatalf("deleted professor id = %s; esperava %s", store.deletedProfessorID, professorID)
	}
	if err := service.DeleteProfessor(context.Background(), uuid.Nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("nil professor error = %v", err)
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

func TestCourseValidation(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)
	ctx := context.Background()
	organizationID := uuid.New()
	unitID := uuid.New()

	if _, err := service.CreateCourse(ctx, organizationID, unitID, domain.CourseCreate{
		Name:        " Engenharia de Computação ",
		Acronym:     " EC ",
		Description: " Bacharelado ",
		DegreeLevel: domain.DegreeLevelUndergraduate,
	}); err != nil {
		t.Fatalf("CreateCourse() error = %v", err)
	}

	if _, err := service.CreateCourse(ctx, uuid.Nil, unitID, domain.CourseCreate{
		Name: "EC", DegreeLevel: domain.DegreeLevelUndergraduate,
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("nil organization error = %v", err)
	}
	if _, err := service.CreateCourse(ctx, organizationID, unitID, domain.CourseCreate{
		Name: "   ", DegreeLevel: domain.DegreeLevelMaster,
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank name error = %v", err)
	}
	if _, err := service.CreateCourse(ctx, organizationID, unitID, domain.CourseCreate{
		Name: "Mestrado", DegreeLevel: "DOUTORADO",
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("lowercase level error = %v", err)
	}

	if _, err := service.UpdateCourse(ctx, organizationID, unitID, uuid.New(), domain.CoursePatch{}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("empty patch error = %v", err)
	}
	blank := "  "
	if _, err := service.UpdateCourse(ctx, organizationID, unitID, uuid.New(), domain.CoursePatch{Name: &blank}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank patch name error = %v", err)
	}
	if err := service.DeleteCourse(ctx, uuid.Nil, unitID, uuid.New()); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("nil organization delete error = %v", err)
	}
}
