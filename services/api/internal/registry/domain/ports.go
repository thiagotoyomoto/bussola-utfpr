package domain

import (
	"context"

	"github.com/google/uuid"
)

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

	// Lista unidades da organização com filtro textual opcional e paginação
	// opcional: page conta de 1; page <= 0 desliga a paginação (retorna tudo).
	ListOrganizationalUnits(ctx context.Context, organizationID uuid.UUID, query string, page, pageSize int) ([]OrganizationalUnit, error)
	GetOrganizationalUnit(ctx context.Context, organizationID, organizationalUnitID uuid.UUID) (*OrganizationalUnit, error)
	CreateOrganizationalUnit(ctx context.Context, organizationID uuid.UUID, input OrganizationalUnitCreate) (*OrganizationalUnit, error)
	UpdateOrganizationalUnit(ctx context.Context, organizationID, organizationalUnitID uuid.UUID, patch OrganizationalUnitPatch) (*OrganizationalUnit, error)

	ListProfessors(ctx context.Context) ([]Professor, error)
	GetProfessor(ctx context.Context, id uuid.UUID) (*Professor, error)
	GetProfessorByEmail(ctx context.Context, email string) (*Professor, error)
	GetProfessorByUserID(ctx context.Context, userID uuid.UUID) (*Professor, error)
	CreateProfessor(ctx context.Context, input ProfessorCreate) (*Professor, error)
	UpdateProfessor(ctx context.Context, id uuid.UUID, patch ProfessorPatch) (*Professor, error)
	DeleteProfessor(ctx context.Context, id uuid.UUID) error
	LinkProfessorUser(ctx context.Context, professorID, userID uuid.UUID) error

	ListThemes(ctx context.Context, professorID uuid.UUID) ([]Theme, error)
	GetTheme(ctx context.Context, professorID, themeID uuid.UUID) (*Theme, error)
	CreateTheme(ctx context.Context, professorID uuid.UUID, input ThemeCreate) (*Theme, error)
	UpdateTheme(ctx context.Context, professorID, themeID uuid.UUID, patch ThemePatch) (*Theme, error)

	ListPublications(ctx context.Context, professorID uuid.UUID, filter PublicationFilter, limit, offset int) ([]Publication, int, error)
	// ListPublicationFilters devolve o total de publicações do docente e as
	// opções distintas de categoria e ano (anos em ordem decrescente).
	ListPublicationFilters(ctx context.Context, professorID uuid.UUID) (int, []string, []int, error)

	ListAvailabilities(ctx context.Context, professorID uuid.UUID) ([]Availability, error)
	GetAvailability(ctx context.Context, professorID, availabilityID uuid.UUID) (*Availability, error)
	CreateAvailability(ctx context.Context, professorID uuid.UUID, input AvailabilityCreate) (*Availability, error)
	UpdateAvailability(ctx context.Context, professorID, availabilityID uuid.UUID, patch AvailabilityPatch) (*Availability, error)

	ListCourses(ctx context.Context, organizationID, organizationalUnitID uuid.UUID) ([]Course, error)
	GetCourse(ctx context.Context, organizationID, organizationalUnitID, courseID uuid.UUID) (*Course, error)
	CreateCourse(ctx context.Context, organizationID, organizationalUnitID uuid.UUID, input CourseCreate) (*Course, error)
	UpdateCourse(ctx context.Context, organizationID, organizationalUnitID, courseID uuid.UUID, patch CoursePatch) (*Course, error)
	DeleteCourse(ctx context.Context, organizationID, organizationalUnitID, courseID uuid.UUID) error

	UpsertKnowledgeArea(ctx context.Context, area KnowledgeArea) (*KnowledgeArea, error)

	// ListKnowledgeAreas lista as áreas com filtro opcional por texto.
	// query é a busca já normalizada (minúsculas, sem acento, segmentos
	// unidos por '/'); vazio desativa o filtro.
	ListKnowledgeAreas(ctx context.Context, limit, offset int, query string) ([]KnowledgeArea, int, error)
}
