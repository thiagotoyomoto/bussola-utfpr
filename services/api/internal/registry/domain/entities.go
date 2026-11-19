// Package domain contém as entidades, erros e portas do módulo registry.
package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrNotFound indica que o recurso não existe (ou foi removido).
	ErrNotFound = errors.New("registry: not found")
	// ErrConflict indica violação de unicidade ou de chave estrangeira.
	ErrConflict = errors.New("registry: conflict")
	// ErrInvalidInput indica dados de entrada inválidos.
	ErrInvalidInput = errors.New("registry: invalid input")
)

// OrganizationKind classifica o primeiro nível da estrutura organizacional.
// O conjunto é fixo e definido pelo sistema; o catálogo de tipos começa nas
// unidades imediatamente abaixo da organização.
type OrganizationKind string

const (
	OrganizationKindUniversity     OrganizationKind = "university"
	OrganizationKindResearchCenter OrganizationKind = "research_center"
	OrganizationKindInstitute      OrganizationKind = "institute"
	OrganizationKindCollege        OrganizationKind = "college"
	OrganizationKindOther          OrganizationKind = "other"
)

// IsValidOrganizationKind informa se kind pertence à lista fixa suportada.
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

// Organization é uma organização cadastrada (universidade, centro de pesquisa,
// instituto, faculdade ou outro).
type Organization struct {
	ID          uuid.UUID
	Kind        OrganizationKind
	Name        string
	Acronym     string
	Description string
	CreatedAt   time.Time
	UpdatedAt   *time.Time
}

// OrganizationalUnit é uma unidade hierárquica vinculada a uma organização e a
// um tipo do catálogo da própria organização.
type OrganizationalUnit struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	ParentID       *uuid.UUID
	TypeID         uuid.UUID
	Name           string
	Acronym        string
	Description    string
	CreatedAt      time.Time
	UpdatedAt      *time.Time
}

// OrganizationalUnitType é um tipo configurável do catálogo de uma
// organização. Level é derivado da cadeia de ParentTypeID: tipos raiz têm
// nível 1.
type OrganizationalUnitType struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	ParentTypeID   *uuid.UUID
	Name           string
	Level          int
	CreatedAt      time.Time
	UpdatedAt      *time.Time
}

// AcademicTerm é um período letivo do calendário de uma organização.
// year + term identificam, por exemplo, 2026/1.
type AcademicTerm struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	Year           int
	Term           int
	Name           string
	StartsOn       time.Time
	EndsOn         time.Time
	CreatedAt      time.Time
	UpdatedAt      *time.Time
}

// Availability descreve a disponibilidade de orientação de TCC de um professor
// em um período letivo.
type Availability struct {
	AcademicTermID *uuid.UUID
	Available      bool
	MaxStudents    int
	Notes          string
}

// AvailabilityPatch permite atualizar campos isolados da disponibilidade.
// AcademicTermID identifica o período; em criação/atualização é obrigatório.
type AvailabilityPatch struct {
	AcademicTermID *uuid.UUID
	Available      *bool
	MaxStudents    *int
	Notes          *string
}

// Professor é um docente vinculado a uma unidade organizacional.
type Professor struct {
	ID                   uuid.UUID
	OrganizationalUnitID uuid.UUID
	FullName             string
	Availabilities       []Availability
	CreatedAt            time.Time
	UpdatedAt            *time.Time
}

// Theme é um tema de TCC cadastrado por um professor.
type Theme struct {
	ID          uuid.UUID
	ProfessorID uuid.UUID
	Title       string
	Description string
	Active      bool
	CreatedAt   time.Time
	UpdatedAt   *time.Time
}

// KnowledgeArea é a réplica local de um nó do catálogo de áreas do
// conhecimento do módulo `lattes`. O ID é o mesmo do agregado de origem;
// ParentID é referência lógica (sem FK, para tolerar entrega fora de ordem).
type KnowledgeArea struct {
	ID           uuid.UUID
	Name         string
	Normalized   string
	ParentID     *uuid.UUID
	Level        int
	Path         string
	CreatedAt    time.Time
	UpdatedAt    *time.Time
}

// OrganizationCreate são os dados aceitos na criação de uma organização.
type OrganizationCreate struct {
	Kind        OrganizationKind
	Name        string
	Acronym     string
	Description string
}

// OrganizationPatch são os campos opcionais da atualização de uma organização.
type OrganizationPatch struct {
	Kind        *OrganizationKind
	Name        *string
	Acronym     *string
	Description *string
}

// OrganizationalUnitCreate são os dados aceitos na criação de uma unidade
// organizacional.
type OrganizationalUnitCreate struct {
	TypeID      uuid.UUID
	ParentID    *uuid.UUID
	Name        string
	Acronym     string
	Description string
}

// OrganizationalUnitPatch são os campos opcionais da atualização de uma
// unidade organizacional. Nesta entrega apenas Name é alterável.
type OrganizationalUnitPatch struct {
	Name *string
}

// OrganizationalUnitTypeCreate são os dados aceitos na criação de um tipo de
// unidade organizacional.
type OrganizationalUnitTypeCreate struct {
	Name         string
	ParentTypeID *uuid.UUID
}

// AcademicTermCreate são os dados aceitos na criação de um período letivo.
type AcademicTermCreate struct {
	Year     int
	Term     int
	Name     string
	StartsOn time.Time
	EndsOn   time.Time
}

// AcademicTermPatch são os campos opcionais da atualização de um período letivo.
type AcademicTermPatch struct {
	Year     *int
	Term     *int
	Name     *string
	StartsOn *time.Time
	EndsOn   *time.Time
}

// ProfessorCreate são os dados aceitos na criação de um professor.
type ProfessorCreate struct {
	OrganizationalUnitID uuid.UUID
	FullName             string
}

// ProfessorPatch são os campos opcionais da atualização de um professor.
type ProfessorPatch struct {
	OrganizationalUnitID *uuid.UUID
	FullName             *string
	Availability         *AvailabilityPatch
}

// ThemeCreate são os dados aceitos na criação de um tema.
type ThemeCreate struct {
	Title       string
	Description string
	Active      *bool
}

// ThemePatch são os campos opcionais da atualização de um tema.
type ThemePatch struct {
	Title       *string
	Description *string
	Active      *bool
}
