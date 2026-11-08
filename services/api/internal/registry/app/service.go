// Package app contém os casos de uso do módulo registry. Depende apenas das
// portas de domain, sem conhecer HTTP ou Postgres.
package app

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

const (
	maxNameLength                       = 255
	maxAcronymLength                    = 60
	maxOrganizationalUnitTypeNameLength = 120
)

// Service orquestra o cadastro e a consulta dos dados de registro.
type Service struct {
	store domain.Store
}

// NewService monta o serviço com a porta de persistência informada.
func NewService(store domain.Store) *Service {
	return &Service{store: store}
}

func (s *Service) ListOrganizations(ctx context.Context) ([]domain.Organization, error) {
	return s.store.ListOrganizations(ctx)
}

func (s *Service) GetOrganization(ctx context.Context, id uuid.UUID) (*domain.Organization, error) {
	if id == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id inválido", domain.ErrInvalidInput)
	}
	return s.store.GetOrganization(ctx, id)
}

func (s *Service) CreateOrganization(ctx context.Context, input domain.OrganizationCreate) (*domain.Organization, error) {
	if !domain.IsValidOrganizationKind(input.Kind) {
		return nil, fmt.Errorf("%w: kind é obrigatório e deve ser um dos valores suportados", domain.ErrInvalidInput)
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: name é obrigatório", domain.ErrInvalidInput)
	}
	if utf8.RuneCountInString(name) > maxNameLength {
		return nil, fmt.Errorf("%w: name deve ter no máximo %d caracteres", domain.ErrInvalidInput, maxNameLength)
	}
	acronym := strings.TrimSpace(input.Acronym)
	if utf8.RuneCountInString(acronym) > maxAcronymLength {
		return nil, fmt.Errorf("%w: acronym deve ter no máximo %d caracteres", domain.ErrInvalidInput, maxAcronymLength)
	}
	description := strings.TrimSpace(input.Description)

	return s.store.CreateOrganization(ctx, domain.OrganizationCreate{
		Kind:        input.Kind,
		Name:        name,
		Acronym:     acronym,
		Description: description,
	})
}

func (s *Service) UpdateOrganization(ctx context.Context, id uuid.UUID, patch domain.OrganizationPatch) (*domain.Organization, error) {
	if id == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id inválido", domain.ErrInvalidInput)
	}
	if patch.Kind == nil && patch.Name == nil && patch.Acronym == nil && patch.Description == nil {
		return nil, fmt.Errorf("%w: informe ao menos um campo para atualizar", domain.ErrInvalidInput)
	}
	if patch.Kind != nil && !domain.IsValidOrganizationKind(*patch.Kind) {
		return nil, fmt.Errorf("%w: kind inválido", domain.ErrInvalidInput)
	}
	if patch.Name != nil {
		name := strings.TrimSpace(*patch.Name)
		if name == "" {
			return nil, fmt.Errorf("%w: name não pode ser vazio", domain.ErrInvalidInput)
		}
		if utf8.RuneCountInString(name) > maxNameLength {
			return nil, fmt.Errorf("%w: name deve ter no máximo %d caracteres", domain.ErrInvalidInput, maxNameLength)
		}
		patch.Name = &name
	}
	if patch.Acronym != nil {
		acronym := strings.TrimSpace(*patch.Acronym)
		if utf8.RuneCountInString(acronym) > maxAcronymLength {
			return nil, fmt.Errorf("%w: acronym deve ter no máximo %d caracteres", domain.ErrInvalidInput, maxAcronymLength)
		}
		patch.Acronym = &acronym
	}
	if patch.Description != nil {
		description := strings.TrimSpace(*patch.Description)
		patch.Description = &description
	}
	return s.store.UpdateOrganization(ctx, id, patch)
}

// --- Tipos de unidade organizacional ---

func (s *Service) ListOrganizationalUnitTypes(ctx context.Context, organizationID uuid.UUID) ([]domain.OrganizationalUnitType, error) {
	if organizationID == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id inválido", domain.ErrInvalidInput)
	}
	return s.store.ListOrganizationalUnitTypes(ctx, organizationID)
}

func (s *Service) CreateOrganizationalUnitType(ctx context.Context, organizationID uuid.UUID, input domain.OrganizationalUnitTypeCreate) (*domain.OrganizationalUnitType, error) {
	if organizationID == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id inválido", domain.ErrInvalidInput)
	}
	if input.ParentTypeID != nil && *input.ParentTypeID == uuid.Nil {
		return nil, fmt.Errorf("%w: parent_type_id inválido", domain.ErrInvalidInput)
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: name é obrigatório", domain.ErrInvalidInput)
	}
	if utf8.RuneCountInString(name) > maxOrganizationalUnitTypeNameLength {
		return nil, fmt.Errorf(
			"%w: name deve ter no máximo %d caracteres",
			domain.ErrInvalidInput, maxOrganizationalUnitTypeNameLength,
		)
	}

	return s.store.CreateOrganizationalUnitType(ctx, organizationID, domain.OrganizationalUnitTypeCreate{
		Name:         name,
		ParentTypeID: input.ParentTypeID,
	})
}

func (s *Service) DeleteOrganizationalUnitType(ctx context.Context, organizationID, organizationalUnitTypeID uuid.UUID) error {
	if organizationID == uuid.Nil || organizationalUnitTypeID == uuid.Nil {
		return fmt.Errorf(
			"%w: organization_id e organizational_unit_type_id são obrigatórios",
			domain.ErrInvalidInput,
		)
	}
	return s.store.DeleteOrganizationalUnitType(ctx, organizationID, organizationalUnitTypeID)
}

// --- Períodos letivos ---

func (s *Service) ListAcademicTerms(ctx context.Context, organizationID uuid.UUID) ([]domain.AcademicTerm, error) {
	if organizationID == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id inválido", domain.ErrInvalidInput)
	}
	return s.store.ListAcademicTerms(ctx, organizationID)
}

func (s *Service) GetAcademicTerm(ctx context.Context, organizationID, academicTermID uuid.UUID) (*domain.AcademicTerm, error) {
	if organizationID == uuid.Nil || academicTermID == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id e academic_term_id são obrigatórios", domain.ErrInvalidInput)
	}
	return s.store.GetAcademicTerm(ctx, organizationID, academicTermID)
}

func (s *Service) CreateAcademicTerm(ctx context.Context, organizationID uuid.UUID, input domain.AcademicTermCreate) (*domain.AcademicTerm, error) {
	if organizationID == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id inválido", domain.ErrInvalidInput)
	}
	if err := validateAcademicTerm(
		input.Year, input.Term, input.Name, input.StartsOn, input.EndsOn,
	); err != nil {
		return nil, err
	}
	input.Name = strings.TrimSpace(input.Name)
	return s.store.CreateAcademicTerm(ctx, organizationID, input)
}

func (s *Service) UpdateAcademicTerm(ctx context.Context, organizationID, academicTermID uuid.UUID, patch domain.AcademicTermPatch) (*domain.AcademicTerm, error) {
	if organizationID == uuid.Nil || academicTermID == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id e academic_term_id são obrigatórios", domain.ErrInvalidInput)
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
	return s.store.UpdateAcademicTerm(ctx, organizationID, academicTermID, patch)
}

func (s *Service) ListOrganizationalUnits(ctx context.Context, organizationID uuid.UUID) ([]domain.OrganizationalUnit, error) {
	if organizationID == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id inválido", domain.ErrInvalidInput)
	}
	return s.store.ListOrganizationalUnits(ctx, organizationID)
}

func (s *Service) GetOrganizationalUnit(ctx context.Context, organizationID, organizationalUnitID uuid.UUID) (*domain.OrganizationalUnit, error) {
	if organizationID == uuid.Nil || organizationalUnitID == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id e organizational_unit_id são obrigatórios", domain.ErrInvalidInput)
	}
	return s.store.GetOrganizationalUnit(ctx, organizationID, organizationalUnitID)
}

func (s *Service) CreateOrganizationalUnit(ctx context.Context, organizationID uuid.UUID, input domain.OrganizationalUnitCreate) (*domain.OrganizationalUnit, error) {
	if organizationID == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id inválido", domain.ErrInvalidInput)
	}
	if input.TypeID == uuid.Nil {
		return nil, fmt.Errorf("%w: type_id é obrigatório", domain.ErrInvalidInput)
	}
	if input.ParentID != nil && *input.ParentID == uuid.Nil {
		return nil, fmt.Errorf("%w: parent_id inválido", domain.ErrInvalidInput)
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: name é obrigatório", domain.ErrInvalidInput)
	}
	if utf8.RuneCountInString(name) > maxNameLength {
		return nil, fmt.Errorf("%w: name deve ter no máximo %d caracteres", domain.ErrInvalidInput, maxNameLength)
	}
	acronym := strings.TrimSpace(input.Acronym)
	if utf8.RuneCountInString(acronym) > maxAcronymLength {
		return nil, fmt.Errorf("%w: acronym deve ter no máximo %d caracteres", domain.ErrInvalidInput, maxAcronymLength)
	}
	description := strings.TrimSpace(input.Description)

	return s.store.CreateOrganizationalUnit(ctx, organizationID, domain.OrganizationalUnitCreate{
		TypeID:      input.TypeID,
		ParentID:    input.ParentID,
		Name:        name,
		Acronym:     acronym,
		Description: description,
	})
}

func (s *Service) UpdateOrganizationalUnit(ctx context.Context, organizationID, organizationalUnitID uuid.UUID, patch domain.OrganizationalUnitPatch) (*domain.OrganizationalUnit, error) {
	if organizationID == uuid.Nil || organizationalUnitID == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id e organizational_unit_id são obrigatórios", domain.ErrInvalidInput)
	}
	if patch.Name == nil {
		return nil, fmt.Errorf("%w: informe ao menos um campo para atualizar", domain.ErrInvalidInput)
	}
	name := strings.TrimSpace(*patch.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: name não pode ser vazio", domain.ErrInvalidInput)
	}
	if utf8.RuneCountInString(name) > maxNameLength {
		return nil, fmt.Errorf("%w: name deve ter no máximo %d caracteres", domain.ErrInvalidInput, maxNameLength)
	}
	patch.Name = &name
	return s.store.UpdateOrganizationalUnit(ctx, organizationID, organizationalUnitID, patch)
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
	if input.OrganizationalUnitID == uuid.Nil {
		return nil, fmt.Errorf("%w: organizational_unit_id é obrigatório", domain.ErrInvalidInput)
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
	if patch.OrganizationalUnitID == nil && patch.FullName == nil && patch.Availability == nil {
		return nil, fmt.Errorf("%w: informe ao menos um campo para atualizar", domain.ErrInvalidInput)
	}
	if patch.OrganizationalUnitID != nil && *patch.OrganizationalUnitID == uuid.Nil {
		return nil, fmt.Errorf("%w: organizational_unit_id inválido", domain.ErrInvalidInput)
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
