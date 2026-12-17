package app

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"

	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

const (
	maxNameLength                       = 255
	maxEmailLength                      = 255
	maxAcronymLength                    = 60
	maxOrganizationalUnitTypeNameLength = 120

	defaultKnowledgeAreaPage     = 1
	defaultKnowledgeAreaPageSize = 20
	maxKnowledgeAreaPageSize     = 100
	maxKnowledgeAreaQueryLength  = 100

	maxOrganizationalUnitQueryLength = 100
	maxOrganizationalUnitPageSize    = 100

	maxPublicationPageSize       = 100
	maxPublicationQueryLength    = 200
	maxPublicationCategoryLength = 255
	minPublicationYear           = 1900
	maxPublicationYear           = 2100
)

type Service struct {
	store domain.Store
}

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
		return nil, fmt.Errorf("%w: invalid organization_id", domain.ErrInvalidInput)
	}
	if err := validateAcademicTerm(
		input.Name, input.StartsOn, input.EndsOn,
	); err != nil {
		return nil, err
	}
	input.Name = strings.TrimSpace(input.Name)
	return s.store.CreateAcademicTerm(ctx, organizationID, input)
}

func (s *Service) UpdateAcademicTerm(ctx context.Context, organizationID, academicTermID uuid.UUID, patch domain.AcademicTermPatch) (*domain.AcademicTerm, error) {
	if organizationID == uuid.Nil || academicTermID == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id and academic_term_id are required", domain.ErrInvalidInput)
	}
	if patch.Name == nil && patch.StartsOn == nil && patch.EndsOn == nil {
		return nil, fmt.Errorf("%w: at least one field is required", domain.ErrInvalidInput)
	}
	if patch.Name != nil {
		name := strings.TrimSpace(*patch.Name)
		if name == "" {
			return nil, fmt.Errorf("%w: name must not be empty", domain.ErrInvalidInput)
		}
		patch.Name = &name
	}
	if patch.StartsOn != nil && patch.EndsOn != nil && !patch.EndsOn.After(*patch.StartsOn) {
		return nil, fmt.Errorf("%w: ends_on must be after starts_on", domain.ErrInvalidInput)
	}
	return s.store.UpdateAcademicTerm(ctx, organizationID, academicTermID, patch)
}

func (s *Service) ListOrganizationalUnits(ctx context.Context, organizationID uuid.UUID, q string, page, pageSize int) ([]domain.OrganizationalUnit, error) {
	if organizationID == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id inválido", domain.ErrInvalidInput)
	}
	trimmed := strings.TrimSpace(q)
	if utf8.RuneCountInString(trimmed) > maxOrganizationalUnitQueryLength {
		return nil, fmt.Errorf(
			"%w: q deve ter no máximo %d caracteres",
			domain.ErrInvalidInput, maxOrganizationalUnitQueryLength,
		)
	}
	// page <= 0 desliga a paginação (retorna tudo); paginado exige page_size válido.
	if page >= 1 && (pageSize < 1 || pageSize > maxOrganizationalUnitPageSize) {
		return nil, fmt.Errorf(
			"%w: page_size deve ser um inteiro entre 1 e %d",
			domain.ErrInvalidInput, maxOrganizationalUnitPageSize,
		)
	}
	return s.store.ListOrganizationalUnits(ctx, organizationID, trimmed, page, pageSize)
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

func (s *Service) GetProfessorByEmail(ctx context.Context, email string) (*domain.Professor, error) {
	normalized, err := normalizeProfessorEmail(email)
	if err != nil {
		return nil, err
	}
	return s.store.GetProfessorByEmail(ctx, normalized)
}

func (s *Service) GetProfessorByUserID(ctx context.Context, userID uuid.UUID) (*domain.Professor, error) {
	if userID == uuid.Nil {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrInvalidInput)
	}
	return s.store.GetProfessorByUserID(ctx, userID)
}

func (s *Service) CreateProfessor(ctx context.Context, input domain.ProfessorCreate) (*domain.Professor, error) {
	if input.OrganizationalUnitID == uuid.Nil {
		return nil, fmt.Errorf("%w: organizational_unit_id é obrigatório", domain.ErrInvalidInput)
	}
	fullName := strings.TrimSpace(input.FullName)
	if fullName == "" {
		return nil, fmt.Errorf("%w: full_name é obrigatório", domain.ErrInvalidInput)
	}
	email, err := normalizeProfessorEmail(input.Email)
	if err != nil {
		return nil, err
	}
	input.FullName = fullName
	input.Email = email
	return s.store.CreateProfessor(ctx, input)
}

func (s *Service) UpdateProfessor(ctx context.Context, id uuid.UUID, patch domain.ProfessorPatch) (*domain.Professor, error) {
	if id == uuid.Nil {
		return nil, fmt.Errorf("%w: professor_id inválido", domain.ErrInvalidInput)
	}
	if patch.OrganizationalUnitID == nil && patch.FullName == nil && patch.Email == nil && patch.Availability == nil {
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
	if patch.Email != nil {
		email, err := normalizeProfessorEmail(*patch.Email)
		if err != nil {
			return nil, err
		}
		patch.Email = &email
	}
	if err := validateAvailability(patch.Availability); err != nil {
		return nil, err
	}
	return s.store.UpdateProfessor(ctx, id, patch)
}

func normalizeProfessorEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" {
		return "", fmt.Errorf("%w: email institucional é obrigatório", domain.ErrInvalidInput)
	}
	if utf8.RuneCountInString(email) > maxEmailLength {
		return "", fmt.Errorf("%w: email deve ter no máximo %d caracteres", domain.ErrInvalidInput, maxEmailLength)
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Name != "" || addr.Address != email {
		return "", fmt.Errorf("%w: email institucional inválido", domain.ErrInvalidInput)
	}
	local, domainPart, found := strings.Cut(email, "@")
	if !found || local == "" || domainPart == "" || !strings.Contains(domainPart, ".") {
		return "", fmt.Errorf("%w: email institucional inválido", domain.ErrInvalidInput)
	}
	if domainPart != "utfpr.edu.br" && !strings.HasSuffix(domainPart, ".utfpr.edu.br") {
		return "", fmt.Errorf("%w: email institucional deve pertencer a utfpr.edu.br", domain.ErrInvalidInput)
	}
	return email, nil
}

func (s *Service) DeleteProfessor(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return fmt.Errorf("%w: professor_id inválido", domain.ErrInvalidInput)
	}
	return s.store.DeleteProfessor(ctx, id)
}

func (s *Service) LinkProfessorUser(ctx context.Context, professorID, userID uuid.UUID) error {
	if professorID == uuid.Nil {
		return fmt.Errorf("%w: professor_id inválido", domain.ErrInvalidInput)
	}
	if userID == uuid.Nil {
		return fmt.Errorf("%w: user_id inválido", domain.ErrInvalidInput)
	}
	return s.store.LinkProfessorUser(ctx, professorID, userID)
}

func (s *Service) ListThemes(ctx context.Context, professorID uuid.UUID) ([]domain.Theme, error) {
	if professorID == uuid.Nil {
		return nil, fmt.Errorf("%w: professor_id inválido", domain.ErrInvalidInput)
	}
	return s.store.ListThemes(ctx, professorID)
}

func (s *Service) ListPublications(
	ctx context.Context,
	professorID uuid.UUID,
	query string,
	categories []string,
	yearMin, yearMax *int,
	page, pageSize int,
) (domain.PublicationPage, error) {
	if professorID == uuid.Nil {
		return domain.PublicationPage{}, fmt.Errorf("%w: professor_id inválido", domain.ErrInvalidInput)
	}
	if page < 1 {
		return domain.PublicationPage{}, fmt.Errorf("%w: page deve ser um inteiro maior ou igual a 1", domain.ErrInvalidInput)
	}
	if pageSize < 1 || pageSize > maxPublicationPageSize {
		return domain.PublicationPage{}, fmt.Errorf(
			"%w: page_size deve ser um inteiro entre 1 e %d",
			domain.ErrInvalidInput, maxPublicationPageSize,
		)
	}
	trimmedQuery := strings.TrimSpace(query)
	if utf8.RuneCountInString(trimmedQuery) > maxPublicationQueryLength {
		return domain.PublicationPage{}, fmt.Errorf(
			"%w: q deve ter no máximo %d caracteres",
			domain.ErrInvalidInput, maxPublicationQueryLength,
		)
	}
	var trimmedCategories []string
	seenCategories := make(map[string]struct{}, len(categories))
	for _, category := range categories {
		trimmed := strings.TrimSpace(category)
		if trimmed == "" {
			continue
		}
		if utf8.RuneCountInString(trimmed) > maxPublicationCategoryLength {
			return domain.PublicationPage{}, fmt.Errorf(
				"%w: category deve ter no máximo %d caracteres",
				domain.ErrInvalidInput, maxPublicationCategoryLength,
			)
		}
		if _, exists := seenCategories[trimmed]; exists {
			continue
		}
		seenCategories[trimmed] = struct{}{}
		trimmedCategories = append(trimmedCategories, trimmed)
	}
	if yearMin != nil && (*yearMin < minPublicationYear || *yearMin > maxPublicationYear) {
		return domain.PublicationPage{}, fmt.Errorf(
			"%w: year_min deve ser um inteiro entre %d e %d",
			domain.ErrInvalidInput, minPublicationYear, maxPublicationYear,
		)
	}
	if yearMax != nil && (*yearMax < minPublicationYear || *yearMax > maxPublicationYear) {
		return domain.PublicationPage{}, fmt.Errorf(
			"%w: year_max deve ser um inteiro entre %d e %d",
			domain.ErrInvalidInput, minPublicationYear, maxPublicationYear,
		)
	}
	if yearMin != nil && yearMax != nil && *yearMin > *yearMax {
		return domain.PublicationPage{}, fmt.Errorf(
			"%w: year_min não pode ser maior que year_max",
			domain.ErrInvalidInput,
		)
	}

	items, total, err := s.store.ListPublications(
		ctx,
		professorID,
		domain.PublicationFilter{
			Query:      trimmedQuery,
			Categories: trimmedCategories,
			YearMin:    yearMin,
			YearMax:    yearMax,
		},
		pageSize,
		(page-1)*pageSize,
	)
	if err != nil {
		return domain.PublicationPage{}, err
	}
	if items == nil {
		items = []domain.Publication{}
	}

	totalPublications, categories, years, err := s.store.ListPublicationFilters(ctx, professorID)
	if err != nil {
		return domain.PublicationPage{}, err
	}
	if categories == nil {
		categories = []string{}
	}
	if years == nil {
		years = []int{}
	}

	return domain.PublicationPage{
		Items:             items,
		Total:             total,
		TotalPublications: totalPublications,
		Page:              page,
		PageSize:          pageSize,
		Categories:        categories,
		Years:             years,
	}, nil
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

func (s *Service) ListAvailabilities(ctx context.Context, professorID uuid.UUID) ([]domain.Availability, error) {
	if professorID == uuid.Nil {
		return nil, fmt.Errorf("%w: invalid professor_id", domain.ErrInvalidInput)
	}
	return s.store.ListAvailabilities(ctx, professorID)
}

func (s *Service) GetAvailability(ctx context.Context, professorID, availabilityID uuid.UUID) (*domain.Availability, error) {
	if professorID == uuid.Nil || availabilityID == uuid.Nil {
		return nil, fmt.Errorf("%w: professor_id and availability_id are required", domain.ErrInvalidInput)
	}
	return s.store.GetAvailability(ctx, professorID, availabilityID)
}

func (s *Service) CreateAvailability(ctx context.Context, professorID uuid.UUID, input domain.AvailabilityCreate) (*domain.Availability, error) {
	if professorID == uuid.Nil {
		return nil, fmt.Errorf("%w: invalid professor_id", domain.ErrInvalidInput)
	}
	if input.AcademicTermID == uuid.Nil {
		return nil, fmt.Errorf("%w: academic_term_id is required", domain.ErrInvalidInput)
	}
	if input.Status == "" {
		input.Status = domain.AvailabilityStatusNotInformed
	}
	if !domain.IsValidAvailabilityStatus(input.Status) {
		return nil, fmt.Errorf("%w: status must be available, unavailable or not_informed", domain.ErrInvalidInput)
	}
	cleaned, err := cleanThemeIDs(input.ThemeIDs)
	if err != nil {
		return nil, err
	}
	input.ThemeIDs = cleaned
	return s.store.CreateAvailability(ctx, professorID, input)
}

func (s *Service) UpdateAvailability(ctx context.Context, professorID, availabilityID uuid.UUID, patch domain.AvailabilityPatch) (*domain.Availability, error) {
	if professorID == uuid.Nil || availabilityID == uuid.Nil {
		return nil, fmt.Errorf("%w: professor_id and availability_id are required", domain.ErrInvalidInput)
	}
	if patch.Status == nil && patch.ThemeIDs == nil {
		return nil, fmt.Errorf("%w: at least one field is required", domain.ErrInvalidInput)
	}
	if patch.Status != nil && !domain.IsValidAvailabilityStatus(*patch.Status) {
		return nil, fmt.Errorf("%w: status must be available, unavailable or not_informed", domain.ErrInvalidInput)
	}
	if patch.ThemeIDs != nil {
		cleaned, err := cleanThemeIDs(*patch.ThemeIDs)
		if err != nil {
			return nil, err
		}
		patch.ThemeIDs = &cleaned
	}
	return s.store.UpdateAvailability(ctx, professorID, availabilityID, patch)
}

// ListCourses lista os cursos de uma unidade organizacional.
func (s *Service) ListCourses(ctx context.Context, organizationID, organizationalUnitID uuid.UUID) ([]domain.Course, error) {
	if organizationID == uuid.Nil || organizationalUnitID == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id e organizational_unit_id são obrigatórios", domain.ErrInvalidInput)
	}
	return s.store.ListCourses(ctx, organizationID, organizationalUnitID)
}

// GetCourse busca um curso da unidade organizacional.
func (s *Service) GetCourse(ctx context.Context, organizationID, organizationalUnitID, courseID uuid.UUID) (*domain.Course, error) {
	if organizationID == uuid.Nil || organizationalUnitID == uuid.Nil || courseID == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id, organizational_unit_id e course_id são obrigatórios", domain.ErrInvalidInput)
	}
	return s.store.GetCourse(ctx, organizationID, organizationalUnitID, courseID)
}

// CreateCourse valida e cria um curso ligado à unidade organizacional.
func (s *Service) CreateCourse(ctx context.Context, organizationID, organizationalUnitID uuid.UUID, input domain.CourseCreate) (*domain.Course, error) {
	if organizationID == uuid.Nil || organizationalUnitID == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id e organizational_unit_id são obrigatórios", domain.ErrInvalidInput)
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
	if !domain.IsValidDegreeLevel(input.DegreeLevel) {
		return nil, fmt.Errorf("%w: degree_level inválido", domain.ErrInvalidInput)
	}
	return s.store.CreateCourse(ctx, organizationID, organizationalUnitID, domain.CourseCreate{
		Name:        name,
		Acronym:     acronym,
		Description: strings.TrimSpace(input.Description),
		DegreeLevel: input.DegreeLevel,
		Active:      input.Active,
	})
}

// UpdateCourse valida e atualiza um curso da unidade organizacional.
func (s *Service) UpdateCourse(ctx context.Context, organizationID, organizationalUnitID, courseID uuid.UUID, patch domain.CoursePatch) (*domain.Course, error) {
	if organizationID == uuid.Nil || organizationalUnitID == uuid.Nil || courseID == uuid.Nil {
		return nil, fmt.Errorf("%w: organization_id, organizational_unit_id e course_id são obrigatórios", domain.ErrInvalidInput)
	}
	if patch.Name == nil && patch.Acronym == nil && patch.Description == nil && patch.DegreeLevel == nil && patch.Active == nil {
		return nil, fmt.Errorf("%w: informe ao menos um campo para atualizar", domain.ErrInvalidInput)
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
	if patch.DegreeLevel != nil && !domain.IsValidDegreeLevel(*patch.DegreeLevel) {
		return nil, fmt.Errorf("%w: degree_level inválido", domain.ErrInvalidInput)
	}
	return s.store.UpdateCourse(ctx, organizationID, organizationalUnitID, courseID, patch)
}

// DeleteCourse remove logicamente um curso da unidade organizacional.
func (s *Service) DeleteCourse(ctx context.Context, organizationID, organizationalUnitID, courseID uuid.UUID) error {
	if organizationID == uuid.Nil || organizationalUnitID == uuid.Nil || courseID == uuid.Nil {
		return fmt.Errorf("%w: organization_id, organizational_unit_id e course_id são obrigatórios", domain.ErrInvalidInput)
	}
	return s.store.DeleteCourse(ctx, organizationID, organizationalUnitID, courseID)
}

// ListKnowledgeAreas lista as áreas de conhecimento de forma paginada.
// q é opcional: texto livre ou caminho hierárquico parcial
// ("grande-area/area/..."); a busca é insensível a acentos e caixa.
func (s *Service) ListKnowledgeAreas(ctx context.Context, page, pageSize int, q string) (domain.KnowledgeAreaPage, error) {
	if page < 1 {
		return domain.KnowledgeAreaPage{}, fmt.Errorf("%w: page deve ser um inteiro maior ou igual a 1", domain.ErrInvalidInput)
	}
	if pageSize < 1 || pageSize > maxKnowledgeAreaPageSize {
		return domain.KnowledgeAreaPage{}, fmt.Errorf(
			"%w: page_size deve ser um inteiro entre 1 e %d",
			domain.ErrInvalidInput, maxKnowledgeAreaPageSize,
		)
	}
	trimmed := strings.TrimSpace(q)
	if utf8.RuneCountInString(trimmed) > maxKnowledgeAreaQueryLength {
		return domain.KnowledgeAreaPage{}, fmt.Errorf(
			"%w: q deve ter no máximo %d caracteres",
			domain.ErrInvalidInput, maxKnowledgeAreaQueryLength,
		)
	}
	normalized := normalizeKnowledgeAreaQuery(trimmed)
	if trimmed != "" && normalized == "" {
		return domain.KnowledgeAreaPage{
			Items:    []domain.KnowledgeArea{},
			Total:    0,
			Page:     page,
			PageSize: pageSize,
		}, nil
	}
	limit := pageSize
	offset := (page - 1) * pageSize
	items, total, err := s.store.ListKnowledgeAreas(ctx, limit, offset, normalized)
	if err != nil {
		return domain.KnowledgeAreaPage{}, err
	}
	if items == nil {
		items = []domain.KnowledgeArea{}
	}
	return domain.KnowledgeAreaPage{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// normalizeKnowledgeAreaQuery normaliza a busca preservando '/' como
// separador de nível: cada segmento passa pela mesma normalização dos
// slugs (minúsculas, sem acento, resto vira '-'), segmentos vazios são
// descartados. "Ciências Exatas / Ciência" vira
// "ciencias-exatas/ciencia".
func normalizeKnowledgeAreaQuery(q string) string {
	trimmed := strings.TrimSpace(q)
	if trimmed == "" {
		return ""
	}
	parts := strings.Split(trimmed, "/")
	segments := make([]string, 0, len(parts))
	for _, part := range parts {
		if normalized := normalizeKnowledgeAreaSegment(part); normalized != "" {
			segments = append(segments, normalized)
		}
	}
	return strings.Join(segments, "/")
}

func normalizeKnowledgeAreaSegment(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return ""
	}

	var builder strings.Builder
	builder.Grow(len(value))
	pendingSeparator := false
	for _, r := range norm.NFD.String(value) {
		switch {
		case unicode.Is(unicode.Mn, r):

		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			if pendingSeparator && builder.Len() > 0 {
				builder.WriteByte('-')
			}
			pendingSeparator = false
			builder.WriteRune(r)
		default:
			pendingSeparator = true
		}
	}
	return builder.String()
}

func cleanThemeIDs(ids []uuid.UUID) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return []uuid.UUID{}, nil
	}
	seen := make(map[uuid.UUID]struct{}, len(ids))
	cleaned := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			return nil, fmt.Errorf("%w: theme_ids contains invalid id", domain.ErrInvalidInput)
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		cleaned = append(cleaned, id)
	}
	return cleaned, nil
}

func validateAvailability(patch *domain.ProfessorAvailabilityPatch) error {
	if patch == nil {
		return nil
	}
	if patch.AcademicTermID == nil || *patch.AcademicTermID == uuid.Nil {
		return fmt.Errorf("%w: academic_term_id é obrigatório na disponibilidade", domain.ErrInvalidInput)
	}
	if patch.Notes != nil {
		notes := strings.TrimSpace(*patch.Notes)
		patch.Notes = &notes
	}
	return nil
}

func validateAcademicTerm(
	name string,
	startsOn, endsOn time.Time,
) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: name is required", domain.ErrInvalidInput)
	}
	if startsOn.IsZero() || endsOn.IsZero() {
		return fmt.Errorf("%w: starts_on and ends_on are required", domain.ErrInvalidInput)
	}
	if !endsOn.After(startsOn) {
		return fmt.Errorf("%w: ends_on must be after starts_on", domain.ErrInvalidInput)
	}
	return nil
}
