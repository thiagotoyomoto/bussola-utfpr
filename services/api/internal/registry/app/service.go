// Package app contém os casos de uso do módulo registry. Depende apenas das
// portas de domain, sem conhecer HTTP ou Postgres.
package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

// Service orquestra o cadastro e a consulta dos dados de registro.
type Service struct {
	store domain.Store
}

// NewService monta o serviço com a porta de persistência informada.
func NewService(store domain.Store) *Service {
	return &Service{store: store}
}

func (s *Service) ListInstitutions(ctx context.Context) ([]domain.Institution, error) {
	return s.store.ListInstitutions(ctx)
}

func (s *Service) GetInstitution(ctx context.Context, id uuid.UUID) (*domain.Institution, error) {
	if id == uuid.Nil {
		return nil, fmt.Errorf("%w: institution_id inválido", domain.ErrInvalidInput)
	}
	return s.store.GetInstitution(ctx, id)
}

func (s *Service) CreateInstitution(ctx context.Context, input domain.InstitutionCreate) (*domain.Institution, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: name é obrigatório", domain.ErrInvalidInput)
	}
	return s.store.CreateInstitution(ctx, domain.InstitutionCreate{Name: name})
}

func (s *Service) UpdateInstitution(ctx context.Context, id uuid.UUID, patch domain.InstitutionPatch) (*domain.Institution, error) {
	if id == uuid.Nil {
		return nil, fmt.Errorf("%w: institution_id inválido", domain.ErrInvalidInput)
	}
	if patch.Name == nil {
		return nil, fmt.Errorf("%w: informe ao menos um campo para atualizar", domain.ErrInvalidInput)
	}
	name := strings.TrimSpace(*patch.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: name não pode ser vazio", domain.ErrInvalidInput)
	}
	patch.Name = &name
	return s.store.UpdateInstitution(ctx, id, patch)
}

func (s *Service) ListAcademicTerms(ctx context.Context, institutionID uuid.UUID) ([]domain.AcademicTerm, error) {
	if institutionID == uuid.Nil {
		return nil, fmt.Errorf("%w: institution_id inválido", domain.ErrInvalidInput)
	}
	return s.store.ListAcademicTerms(ctx, institutionID)
}

func (s *Service) GetAcademicTerm(ctx context.Context, institutionID, academicTermID uuid.UUID) (*domain.AcademicTerm, error) {
	if institutionID == uuid.Nil || academicTermID == uuid.Nil {
		return nil, fmt.Errorf("%w: institution_id e academic_term_id são obrigatórios", domain.ErrInvalidInput)
	}
	return s.store.GetAcademicTerm(ctx, institutionID, academicTermID)
}

func (s *Service) CreateAcademicTerm(ctx context.Context, institutionID uuid.UUID, input domain.AcademicTermCreate) (*domain.AcademicTerm, error) {
	if institutionID == uuid.Nil {
		return nil, fmt.Errorf("%w: institution_id inválido", domain.ErrInvalidInput)
	}
	if err := validateAcademicTerm(
		input.Year, input.Term, input.Name, input.StartsOn, input.EndsOn,
	); err != nil {
		return nil, err
	}
	input.Name = strings.TrimSpace(input.Name)
	return s.store.CreateAcademicTerm(ctx, institutionID, input)
}

func (s *Service) UpdateAcademicTerm(ctx context.Context, institutionID, academicTermID uuid.UUID, patch domain.AcademicTermPatch) (*domain.AcademicTerm, error) {
	if institutionID == uuid.Nil || academicTermID == uuid.Nil {
		return nil, fmt.Errorf("%w: institution_id e academic_term_id são obrigatórios", domain.ErrInvalidInput)
	}
	if patch.Year == nil && patch.Term == nil && patch.Name == nil && patch.StartsOn == nil && patch.EndsOn == nil {
		return nil, fmt.Errorf("%w: informe ao menos um campo para atualizar", domain.ErrInvalidInput)
	}
	if patch.Year != nil && (*patch.Year < 1900 || *patch.Year > 9999) {
		return nil, fmt.Errorf("%w: year deve estar entre 1900 e 9999", domain.ErrInvalidInput)
	}
	if patch.Term != nil && (*patch.Term < 1 || *patch.Term > 4) {
		return nil, fmt.Errorf("%w: term deve estar entre 1 e 4", domain.ErrInvalidInput)
	}
	if patch.Name != nil {
		name := strings.TrimSpace(*patch.Name)
		if name == "" {
			return nil, fmt.Errorf("%w: name não pode ser vazio", domain.ErrInvalidInput)
		}
		patch.Name = &name
	}
	if patch.StartsOn != nil && patch.EndsOn != nil && !patch.EndsOn.After(*patch.StartsOn) {
		return nil, fmt.Errorf("%w: ends_on deve ser posterior a starts_on", domain.ErrInvalidInput)
	}
	return s.store.UpdateAcademicTerm(ctx, institutionID, academicTermID, patch)
}

func (s *Service) ListDepartments(ctx context.Context, institutionID uuid.UUID) ([]domain.Department, error) {
	if institutionID == uuid.Nil {
		return nil, fmt.Errorf("%w: institution_id inválido", domain.ErrInvalidInput)
	}
	return s.store.ListDepartments(ctx, institutionID)
}

func (s *Service) GetDepartment(ctx context.Context, institutionID, departmentID uuid.UUID) (*domain.Department, error) {
	if institutionID == uuid.Nil || departmentID == uuid.Nil {
		return nil, fmt.Errorf("%w: institution_id e department_id são obrigatórios", domain.ErrInvalidInput)
	}
	return s.store.GetDepartment(ctx, institutionID, departmentID)
}

func (s *Service) CreateDepartment(ctx context.Context, institutionID uuid.UUID, input domain.DepartmentCreate) (*domain.Department, error) {
	if institutionID == uuid.Nil {
		return nil, fmt.Errorf("%w: institution_id inválido", domain.ErrInvalidInput)
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: name é obrigatório", domain.ErrInvalidInput)
	}
	return s.store.CreateDepartment(ctx, institutionID, domain.DepartmentCreate{Name: name})
}

func (s *Service) UpdateDepartment(ctx context.Context, institutionID, departmentID uuid.UUID, patch domain.DepartmentPatch) (*domain.Department, error) {
	if institutionID == uuid.Nil || departmentID == uuid.Nil {
		return nil, fmt.Errorf("%w: institution_id e department_id são obrigatórios", domain.ErrInvalidInput)
	}
	if patch.Name == nil {
		return nil, fmt.Errorf("%w: informe ao menos um campo para atualizar", domain.ErrInvalidInput)
	}
	name := strings.TrimSpace(*patch.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: name não pode ser vazio", domain.ErrInvalidInput)
	}
	patch.Name = &name
	return s.store.UpdateDepartment(ctx, institutionID, departmentID, patch)
}

func (s *Service) ListProfessors(ctx context.Context) ([]domain.Professor, error) {
	return s.store.ListProfessors(ctx)
}

func (s *Service) GetProfessor(ctx context.Context, id uuid.UUID) (*domain.Professor, error) {
	if id == uuid.Nil {
		return nil, fmt.Errorf("%w: professor_id inválido", domain.ErrInvalidInput)
	}
	return s.store.GetProfessor(ctx, id)
}

func (s *Service) CreateProfessor(ctx context.Context, input domain.ProfessorCreate) (*domain.Professor, error) {
	if input.DepartmentID == uuid.Nil {
		return nil, fmt.Errorf("%w: department_id é obrigatório", domain.ErrInvalidInput)
	}
	fullName := strings.TrimSpace(input.FullName)
	if fullName == "" {
		return nil, fmt.Errorf("%w: full_name é obrigatório", domain.ErrInvalidInput)
	}
	if err := validateAvailability(input.Availability); err != nil {
		return nil, err
	}
	input.FullName = fullName
	return s.store.CreateProfessor(ctx, input)
}

func (s *Service) UpdateProfessor(ctx context.Context, id uuid.UUID, patch domain.ProfessorPatch) (*domain.Professor, error) {
	if id == uuid.Nil {
		return nil, fmt.Errorf("%w: professor_id inválido", domain.ErrInvalidInput)
	}
	if patch.DepartmentID == nil && patch.FullName == nil && patch.Availability == nil {
		return nil, fmt.Errorf("%w: informe ao menos um campo para atualizar", domain.ErrInvalidInput)
	}
	if patch.DepartmentID != nil && *patch.DepartmentID == uuid.Nil {
		return nil, fmt.Errorf("%w: department_id inválido", domain.ErrInvalidInput)
	}
	if patch.FullName != nil {
		fullName := strings.TrimSpace(*patch.FullName)
		if fullName == "" {
			return nil, fmt.Errorf("%w: full_name não pode ser vazio", domain.ErrInvalidInput)
		}
		patch.FullName = &fullName
	}
	if err := validateAvailability(patch.Availability); err != nil {
		return nil, err
	}
	return s.store.UpdateProfessor(ctx, id, patch)
}

func (s *Service) ListThemes(ctx context.Context, professorID uuid.UUID) ([]domain.Theme, error) {
	if professorID == uuid.Nil {
		return nil, fmt.Errorf("%w: professor_id inválido", domain.ErrInvalidInput)
	}
	return s.store.ListThemes(ctx, professorID)
}

func (s *Service) GetTheme(ctx context.Context, professorID, themeID uuid.UUID) (*domain.Theme, error) {
	if professorID == uuid.Nil || themeID == uuid.Nil {
		return nil, fmt.Errorf("%w: professor_id e theme_id são obrigatórios", domain.ErrInvalidInput)
	}
	return s.store.GetTheme(ctx, professorID, themeID)
}

func (s *Service) CreateTheme(ctx context.Context, professorID uuid.UUID, input domain.ThemeCreate) (*domain.Theme, error) {
	if professorID == uuid.Nil {
		return nil, fmt.Errorf("%w: professor_id inválido", domain.ErrInvalidInput)
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, fmt.Errorf("%w: title é obrigatório", domain.ErrInvalidInput)
	}
	input.Title = title
	input.Description = strings.TrimSpace(input.Description)
	return s.store.CreateTheme(ctx, professorID, input)
}

func (s *Service) UpdateTheme(ctx context.Context, professorID, themeID uuid.UUID, patch domain.ThemePatch) (*domain.Theme, error) {
	if professorID == uuid.Nil || themeID == uuid.Nil {
		return nil, fmt.Errorf("%w: professor_id e theme_id são obrigatórios", domain.ErrInvalidInput)
	}
	if patch.Title == nil && patch.Description == nil && patch.Active == nil {
		return nil, fmt.Errorf("%w: informe ao menos um campo para atualizar", domain.ErrInvalidInput)
	}
	if patch.Title != nil {
		title := strings.TrimSpace(*patch.Title)
		if title == "" {
			return nil, fmt.Errorf("%w: title não pode ser vazio", domain.ErrInvalidInput)
		}
		patch.Title = &title
	}
	if patch.Description != nil {
		description := strings.TrimSpace(*patch.Description)
		patch.Description = &description
	}
	return s.store.UpdateTheme(ctx, professorID, themeID, patch)
}

func validateAvailability(patch *domain.AvailabilityPatch) error {
	if patch == nil {
		return nil
	}
	if patch.AcademicTermID == nil || *patch.AcademicTermID == uuid.Nil {
		return fmt.Errorf("%w: academic_term_id é obrigatório na disponibilidade", domain.ErrInvalidInput)
	}
	if patch.MaxStudents != nil && *patch.MaxStudents < 0 {
		return fmt.Errorf("%w: max_students não pode ser negativo", domain.ErrInvalidInput)
	}
	if patch.Notes != nil {
		notes := strings.TrimSpace(*patch.Notes)
		patch.Notes = &notes
	}
	return nil
}

func validateAcademicTerm(
	year, term int,
	name string,
	startsOn, endsOn time.Time,
) error {
	if year < 1900 || year > 9999 {
		return fmt.Errorf("%w: year deve estar entre 1900 e 9999", domain.ErrInvalidInput)
	}
	if term < 1 || term > 4 {
		return fmt.Errorf("%w: term deve estar entre 1 e 4", domain.ErrInvalidInput)
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: name é obrigatório", domain.ErrInvalidInput)
	}
	if startsOn.IsZero() || endsOn.IsZero() {
		return fmt.Errorf("%w: starts_on e ends_on são obrigatórios", domain.ErrInvalidInput)
	}
	if !endsOn.After(startsOn) {
		return fmt.Errorf("%w: ends_on deve ser posterior a starts_on", domain.ErrInvalidInput)
	}
	return nil
}
