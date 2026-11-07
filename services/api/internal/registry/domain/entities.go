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

// Institution é uma instituição de ensino cadastrada.
type Institution struct {
	ID        uuid.UUID
	Name      string
	CreatedAt time.Time
	UpdatedAt *time.Time
}

// Department é um departamento vinculado a uma instituição.
type Department struct {
	ID            uuid.UUID
	InstitutionID uuid.UUID
	Name          string
	CreatedAt     time.Time
	UpdatedAt     *time.Time
}

// AcademicTerm é um período letivo do calendário de uma instituição.
// year + term identificam, por exemplo, 2026/1.
type AcademicTerm struct {
	ID            uuid.UUID
	InstitutionID uuid.UUID
	Year          int
	Term          int
	Name          string
	StartsOn      time.Time
	EndsOn        time.Time
	CreatedAt     time.Time
	UpdatedAt     *time.Time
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

// Professor é um docente vinculado a um departamento.
type Professor struct {
	ID             uuid.UUID
	DepartmentID   uuid.UUID
	FullName       string
	Availabilities []Availability
	CreatedAt      time.Time
	UpdatedAt      *time.Time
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

// InstitutionCreate são os dados aceitos na criação de uma instituição.
type InstitutionCreate struct {
	Name string
}

// InstitutionPatch são os campos opcionais da atualização de uma instituição.
type InstitutionPatch struct {
	Name *string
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

// DepartmentCreate são os dados aceitos na criação de um departamento.
type DepartmentCreate struct {
	Name string
}

// DepartmentPatch são os campos opcionais da atualização de um departamento.
type DepartmentPatch struct {
	Name *string
}

// ProfessorCreate são os dados aceitos na criação de um professor.
type ProfessorCreate struct {
	DepartmentID uuid.UUID
	FullName     string
	Availability *AvailabilityPatch
}

// ProfessorPatch são os campos opcionais da atualização de um professor.
type ProfessorPatch struct {
	DepartmentID *uuid.UUID
	FullName     *string
	Availability *AvailabilityPatch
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
