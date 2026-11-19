package domain

import (
	"context"

	"github.com/google/uuid"
)

// Store é a porta de persistência do módulo registry. A implementação
// Postgres concentra as transações de professor + disponibilidade e a
// validação hierárquica na criação de unidades organizacionais.
type Store interface {
	ListOrganizations(ctx context.Context) ([]Organization, error)
	GetOrganization(ctx context.Context, id uuid.UUID) (*Organization, error)
	CreateOrganization(ctx context.Context, input OrganizationCreate) (*Organization, error)
	UpdateOrganization(ctx context.Context, id uuid.UUID, patch OrganizationPatch) (*Organization, error)

	ListAcademicTerms(ctx context.Context, organizationID uuid.UUID) ([]AcademicTerm, error)
	GetAcademicTerm(ctx context.Context, organizationID, academicTermID uuid.UUID) (*AcademicTerm, error)
	CreateAcademicTerm(ctx context.Context, organizationID uuid.UUID, input AcademicTermCreate) (*AcademicTerm, error)
	UpdateAcademicTerm(ctx context.Context, organizationID, academicTermID uuid.UUID, patch AcademicTermPatch) (*AcademicTerm, error)

	ListOrganizationalUnitTypes(ctx context.Context, organizationID uuid.UUID) ([]OrganizationalUnitType, error)
	CreateOrganizationalUnitType(ctx context.Context, organizationID uuid.UUID, input OrganizationalUnitTypeCreate) (*OrganizationalUnitType, error)
	DeleteOrganizationalUnitType(ctx context.Context, organizationID, organizationalUnitTypeID uuid.UUID) error

	ListOrganizationalUnits(ctx context.Context, organizationID uuid.UUID) ([]OrganizationalUnit, error)
	GetOrganizationalUnit(ctx context.Context, organizationID, organizationalUnitID uuid.UUID) (*OrganizationalUnit, error)
	CreateOrganizationalUnit(ctx context.Context, organizationID uuid.UUID, input OrganizationalUnitCreate) (*OrganizationalUnit, error)
	UpdateOrganizationalUnit(ctx context.Context, organizationID, organizationalUnitID uuid.UUID, patch OrganizationalUnitPatch) (*OrganizationalUnit, error)

	ListProfessors(ctx context.Context) ([]Professor, error)
	GetProfessor(ctx context.Context, id uuid.UUID) (*Professor, error)
	CreateProfessor(ctx context.Context, input ProfessorCreate) (*Professor, error)
	UpdateProfessor(ctx context.Context, id uuid.UUID, patch ProfessorPatch) (*Professor, error)

	ListThemes(ctx context.Context, professorID uuid.UUID) ([]Theme, error)
	GetTheme(ctx context.Context, professorID, themeID uuid.UUID) (*Theme, error)
	CreateTheme(ctx context.Context, professorID uuid.UUID, input ThemeCreate) (*Theme, error)
	UpdateTheme(ctx context.Context, professorID, themeID uuid.UUID, patch ThemePatch) (*Theme, error)

	// UpsertKnowledgeArea grava a réplica local de um nó do catálogo de áreas
	// do `lattes` (idempotente por id; redelivery do consumer é seguro).
	UpsertKnowledgeArea(ctx context.Context, area KnowledgeArea) (*KnowledgeArea, error)
}
