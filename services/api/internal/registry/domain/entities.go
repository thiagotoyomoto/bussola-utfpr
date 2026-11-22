package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("registry: not found")

	ErrConflict = errors.New("registry: conflict")

	ErrInvalidInput = errors.New("registry: invalid input")
)

type OrganizationKind string

const (
	OrganizationKindUniversity     OrganizationKind = "university"
	OrganizationKindResearchCenter OrganizationKind = "research_center"
	OrganizationKindInstitute      OrganizationKind = "institute"
	OrganizationKindCollege        OrganizationKind = "college"
	OrganizationKindOther          OrganizationKind = "other"
)

func IsValidOrganizationKind(kind OrganizationKind) bool {
	switch kind {
	case OrganizationKindUniversity,
		OrganizationKindResearchCenter,
		OrganizationKindInstitute,
		OrganizationKindCollege,
		OrganizationKindOther:
		return true
	default:
		return false
	}
}

type Organization struct {
	ID          uuid.UUID
	Kind        OrganizationKind
	Name        string
	Acronym     string
	Description string
	CreatedAt   time.Time
	UpdatedAt   *time.Time
}

type OrganizationalUnit struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	ParentID       *uuid.UUID
	TypeID         uuid.UUID
	TypeName       string
	Name           string
	Acronym        string
	Description    string
	CreatedAt      time.Time
	UpdatedAt      *time.Time
}

type OrganizationalUnitType struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	ParentTypeID   *uuid.UUID
	Name           string
	Level          int
	CreatedAt      time.Time
	UpdatedAt      *time.Time
}

type AcademicTerm struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	Name           string
	StartsOn       time.Time
	EndsOn         time.Time
	CreatedAt      time.Time
	UpdatedAt      *time.Time
}

type ProfessorAvailability struct {
	AcademicTermID *uuid.UUID
	Available      bool
	MaxStudents    int
	Notes          string
}

type ProfessorAvailabilityPatch struct {
	AcademicTermID *uuid.UUID
	Available      *bool
	MaxStudents    *int
	Notes          *string
}

type Professor struct {
	ID                   uuid.UUID
	OrganizationalUnitID uuid.UUID
	FullName             string
	Availabilities       []ProfessorAvailability
	CreatedAt            time.Time
	UpdatedAt            *time.Time
}

type Theme struct {
	ID          uuid.UUID
	ProfessorID uuid.UUID
	Title       string
	Description string
	Active      bool
	CreatedAt   time.Time
	UpdatedAt   *time.Time
}

type KnowledgeArea struct {
	ID         uuid.UUID
	Name       string
	Normalized string
	ParentID   *uuid.UUID
	Level      int
	Path       string
	CreatedAt  time.Time
	UpdatedAt  *time.Time
}

type OrganizationCreate struct {
	Kind        OrganizationKind
	Name        string
	Acronym     string
	Description string
}

type OrganizationPatch struct {
	Kind        *OrganizationKind
	Name        *string
	Acronym     *string
	Description *string
}

type OrganizationalUnitCreate struct {
	TypeID      uuid.UUID
	ParentID    *uuid.UUID
	Name        string
	Acronym     string
	Description string
}

type OrganizationalUnitPatch struct {
	Name *string
}

type OrganizationalUnitTypeCreate struct {
	Name         string
	ParentTypeID *uuid.UUID
}

type AcademicTermCreate struct {
	Name     string
	StartsOn time.Time
	EndsOn   time.Time
}

type AcademicTermPatch struct {
	Name     *string
	StartsOn *time.Time
	EndsOn   *time.Time
}

type ProfessorCreate struct {
	OrganizationalUnitID uuid.UUID
	FullName             string
}

type ProfessorPatch struct {
	OrganizationalUnitID *uuid.UUID
	FullName             *string
	Availability         *ProfessorAvailabilityPatch
}

type ThemeCreate struct {
	Title       string
	Description string
	Active      *bool
}

type ThemePatch struct {
	Title       *string
	Description *string
	Active      *bool
}

// DegreeLevel identifica o nível do curso em caixa alta.
type DegreeLevel string

const (
	DegreeLevelUndergraduate  DegreeLevel = "UNDERGRADUATE"
	DegreeLevelSpecialization DegreeLevel = "SPECIALIZATION"
	DegreeLevelMaster         DegreeLevel = "MASTER"
	DegreeLevelDoctoral       DegreeLevel = "DOCTORAL"
)

// IsValidDegreeLevel valida o nível do curso.
func IsValidDegreeLevel(level DegreeLevel) bool {
	switch level {
	case DegreeLevelUndergraduate,
		DegreeLevelSpecialization,
		DegreeLevelMaster,
		DegreeLevelDoctoral:
		return true
	default:
		return false
	}
}

// CourseModality identifica a modalidade da graduação em caixa alta.
type CourseModality string

const (
	CourseModalityBacharelado  CourseModality = "BACHARELADO"
	CourseModalityLicenciatura CourseModality = "LICENCIATURA"
	CourseModalityTecnologia   CourseModality = "TECNOLOGIA"
)

// IsValidCourseModality valida a modalidade da graduação.
func IsValidCourseModality(modality CourseModality) bool {
	switch modality {
	case CourseModalityBacharelado,
		CourseModalityLicenciatura,
		CourseModalityTecnologia:
		return true
	default:
		return false
	}
}

// Course representa um curso ofertado por uma unidade organizacional.
type Course struct {
	ID                   uuid.UUID
	OrganizationalUnitID uuid.UUID
	Name                 string
	Acronym              string
	Description          string
	DegreeLevel          DegreeLevel
	Modality             *CourseModality
	Active               bool
	CreatedAt            time.Time
	UpdatedAt            *time.Time
}

// CourseCreate carrega os campos de criação de curso.
type CourseCreate struct {
	OrganizationalUnitID uuid.UUID
	Name                 string
	Acronym              string
	Description          string
	DegreeLevel          DegreeLevel
	Modality             *CourseModality
	Active               *bool
}

// CoursePatch carrega os campos de atualização parcial de curso.
type CoursePatch struct {
	Name        *string
	Acronym     *string
	Description *string
	DegreeLevel *DegreeLevel
	Modality    *CourseModality
	Active      *bool
}
