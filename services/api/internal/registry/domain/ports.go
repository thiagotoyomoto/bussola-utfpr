package domain

import (
	"context"

	"github.com/google/uuid"
)

// Store é a porta de persistência do módulo registry. A implementação
// Postgres concentra as transações de professor + disponibilidade.
type Store interface {
	ListInstitutions(ctx context.Context) ([]Institution, error)
	GetInstitution(ctx context.Context, id uuid.UUID) (*Institution, error)
	CreateInstitution(ctx context.Context, input InstitutionCreate) (*Institution, error)
	UpdateInstitution(ctx context.Context, id uuid.UUID, patch InstitutionPatch) (*Institution, error)

	ListAcademicTerms(ctx context.Context, institutionID uuid.UUID) ([]AcademicTerm, error)
	GetAcademicTerm(ctx context.Context, institutionID, academicTermID uuid.UUID) (*AcademicTerm, error)
	CreateAcademicTerm(ctx context.Context, institutionID uuid.UUID, input AcademicTermCreate) (*AcademicTerm, error)
	UpdateAcademicTerm(ctx context.Context, institutionID, academicTermID uuid.UUID, patch AcademicTermPatch) (*AcademicTerm, error)

	ListDepartments(ctx context.Context, institutionID uuid.UUID) ([]Department, error)
	GetDepartment(ctx context.Context, institutionID, departmentID uuid.UUID) (*Department, error)
	CreateDepartment(ctx context.Context, institutionID uuid.UUID, input DepartmentCreate) (*Department, error)
	UpdateDepartment(ctx context.Context, institutionID, departmentID uuid.UUID, patch DepartmentPatch) (*Department, error)

	ListProfessors(ctx context.Context) ([]Professor, error)
	GetProfessor(ctx context.Context, id uuid.UUID) (*Professor, error)
	CreateProfessor(ctx context.Context, input ProfessorCreate) (*Professor, error)
	UpdateProfessor(ctx context.Context, id uuid.UUID, patch ProfessorPatch) (*Professor, error)

	ListThemes(ctx context.Context, professorID uuid.UUID) ([]Theme, error)
	GetTheme(ctx context.Context, professorID, themeID uuid.UUID) (*Theme, error)
	CreateTheme(ctx context.Context, professorID uuid.UUID, input ThemeCreate) (*Theme, error)
	UpdateTheme(ctx context.Context, professorID, themeID uuid.UUID, patch ThemePatch) (*Theme, error)
}
