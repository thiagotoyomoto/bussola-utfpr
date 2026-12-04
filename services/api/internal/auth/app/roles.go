package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
	"br.edu.utfpr.bussola/api/internal/auth/policy"
	"br.edu.utfpr.bussola/api/internal/auth/rbac"
)

type RoleService struct {
	users domain.UserRepository
	authz rbac.Authorizer

	hasher         domain.PasswordHasher
	ids            domain.IDGenerator
	allowedDomains []string
	now            func() time.Time

	mu sync.Mutex
}

func NewRoleService(users domain.UserRepository, authz rbac.Authorizer) (*RoleService, error) {
	if users == nil {
		return nil, errors.New("auth: user repository is required for roles")
	}
	if authz == nil {
		return nil, errors.New("auth: authorizer is required for roles")
	}
	return &RoleService{users: users, authz: authz, now: time.Now}, nil
}

// WithCreation configura as dependências necessárias para Create (hash da senha,
// geração de ID e política de e-mail). Mantém compatibilidade com o construtor
// básico; Create falha sem essa configuração.
func (s *RoleService) WithCreation(hasher domain.PasswordHasher, ids domain.IDGenerator, allowedDomains []string) *RoleService {
	s.hasher = hasher
	s.ids = ids
	s.allowedDomains = append([]string(nil), allowedDomains...)
	if s.now == nil {
		s.now = time.Now
	}
	return s
}

var assignableRoles = map[string]struct{}{
	rbac.RoleStudent:      {},
	rbac.RoleProfessor:    {},
	rbac.RoleTCCProfessor: {},
	rbac.RoleCoordinator:  {},
	rbac.RoleAdmin:        {},
}

func (s *RoleService) List(ctx context.Context, userID uuid.UUID) ([]string, error) {
	if err := s.ensureUserExists(ctx, userID); err != nil {
		return nil, err
	}
	return s.rolesFor(ctx, userID)
}

func (s *RoleService) Grant(ctx context.Context, userID uuid.UUID, role string) ([]string, error) {
	role = strings.TrimSpace(role)
	if err := validateAssignableRole(role); err != nil {
		return nil, err
	}
	if err := s.ensureUserExists(ctx, userID); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	subject := userID.String()

	if role == rbac.RoleTCCProfessor {
		if err := s.ensureRole(ctx, subject, rbac.RoleProfessor); err != nil {
			return nil, err
		}
	}

	if err := s.authz.Grant(ctx, subject, role); err != nil {
		return nil, fmt.Errorf("auth: grant role: %w", err)
	}
	return s.rolesFor(ctx, userID)
}

func (s *RoleService) Revoke(ctx context.Context, userID uuid.UUID, role string) ([]string, error) {
	role = strings.TrimSpace(role)
	if err := validateAssignableRole(role); err != nil {
		return nil, err
	}
	if err := s.ensureUserExists(ctx, userID); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	subject := userID.String()
	current, err := s.authz.RolesFor(ctx, subject)
	if err != nil {
		return nil, fmt.Errorf("auth: list roles before revoke: %w", err)
	}
	current = sortedRoles(current)

	if !containsRole(current, role) {
		return current, nil
	}

	if role == rbac.RoleProfessor && containsRole(current, rbac.RoleTCCProfessor) {
		return nil, fmt.Errorf("%w: professor is required while tcc-professor is active", domain.ErrRoleInvariant)
	}
	if isBaseRole(role) && !hasOtherBaseRole(current, role) {
		return nil, fmt.Errorf("%w: cannot revoke the last base role %q", domain.ErrRoleInvariant, role)
	}

	if err := s.authz.Revoke(ctx, subject, role); err != nil {
		return nil, fmt.Errorf("auth: revoke role: %w", err)
	}
	return s.rolesFor(ctx, userID)
}

// passwordUserStore é o subconjunto do store Postgres necessário para criar
// contas locais. O subject continua sendo o UUID; o e-mail nunca é usado como
// subject no Casbin.
type passwordUserStore interface {
	UpsertPasswordUser(
		ctx context.Context,
		email string,
		name string,
		newUserID uuid.UUID,
		hash string,
		now time.Time,
	) (domain.User, bool, error)
}

const minPasswordLength = 12

// Create cria um usuário novo com senha e concede a role informada.
// Retorna ErrConflict se o e-mail já existir.
func (s *RoleService) Create(ctx context.Context, name, email, password, role string) (domain.User, []string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	role = strings.TrimSpace(role)
	name = strings.TrimSpace(name)
	if email == "" {
		return domain.User{}, nil, fmt.Errorf("%w: email is required", domain.ErrInvalidInput)
	}
	if err := validateAssignableRole(role); err != nil {
		return domain.User{}, nil, err
	}
	if utf8.RuneCountInString(password) < minPasswordLength {
		return domain.User{}, nil, fmt.Errorf("%w: mínimo de %d caracteres", domain.ErrInvalidInput, minPasswordLength)
	}
	if s.hasher == nil {
		return domain.User{}, nil, errors.New("auth: password hasher is required to create users")
	}
	if s.ids == nil {
		return domain.User{}, nil, errors.New("auth: id generator is required to create users")
	}
	if len(s.allowedDomains) == 0 {
		return domain.User{}, nil, errors.New("auth: allowed email domains are required to create users")
	}
	if err := policy.NewEmailDomains(s.allowedDomains, true).Validate(domain.Identity{Email: email, EmailVerified: true}); err != nil {
		return domain.User{}, nil, fmt.Errorf("%w: %w", domain.ErrInvalidInput, err)
	}
	if name == "" {
		if local, _, found := strings.Cut(email, "@"); found && local != "" {
			name = local
		} else {
			name = email
		}
	}

	existing, err := s.users.GetByEmail(ctx, email)
	if err == nil && existing != nil && existing.ID != uuid.Nil {
		return domain.User{}, nil, fmt.Errorf("%w: email %q already exists", domain.ErrConflict, email)
	}
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return domain.User{}, nil, fmt.Errorf("auth: check existing user: %w", err)
	}

	encodedHash, err := s.hasher.Hash(password)
	if err != nil {
		return domain.User{}, nil, fmt.Errorf("auth: hash password: %w", err)
	}

	store, ok := s.users.(passwordUserStore)
	if !ok {
		return domain.User{}, nil, errors.New("auth: user store does not support password creation")
	}
	now := time.Now().UTC()
	if s.now != nil {
		now = s.now().UTC()
	}
	user, created, err := store.UpsertPasswordUser(ctx, email, name, s.ids.New(), encodedHash, now)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return domain.User{}, nil, err
		}
		return domain.User{}, nil, fmt.Errorf("auth: create user: %w", err)
	}
	if !created {
		return domain.User{}, nil, fmt.Errorf("%w: email %q already exists", domain.ErrConflict, email)
	}

	roles, err := s.Grant(ctx, user.ID, role)
	if err != nil {
		return domain.User{}, nil, err
	}
	// Grant já recarrega o usuário via GetByID; retorna o snapshot criado.
	return user, roles, nil
}

func (s *RoleService) ensureUserExists(ctx context.Context, userID uuid.UUID) error {
	if userID == uuid.Nil {
		return domain.ErrNotFound
	}
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrNotFound
		}
		return fmt.Errorf("auth: resolve user for roles: %w", err)
	}
	if user == nil || user.ID == uuid.Nil {
		return domain.ErrNotFound
	}
	return nil
}

func (s *RoleService) ensureRole(ctx context.Context, subject, role string) error {
	has, err := s.authz.HasRole(ctx, subject, role)
	if err != nil {
		return fmt.Errorf("auth: check role %q: %w", role, err)
	}
	if has {
		return nil
	}
	if err := s.authz.Grant(ctx, subject, role); err != nil {
		return fmt.Errorf("auth: grant implied role %q: %w", role, err)
	}
	return nil
}

func (s *RoleService) rolesFor(ctx context.Context, userID uuid.UUID) ([]string, error) {
	roles, err := s.authz.RolesFor(ctx, userID.String())
	if err != nil {
		return nil, fmt.Errorf("auth: list roles: %w", err)
	}
	return sortedRoles(roles), nil
}

func validateAssignableRole(role string) error {
	if _, ok := assignableRoles[role]; !ok {
		return fmt.Errorf("%w: role %q is not assignable", domain.ErrInvalidInput, role)
	}
	return nil
}

func isBaseRole(role string) bool {
	return role == rbac.RoleStudent || role == rbac.RoleProfessor
}

func hasOtherBaseRole(roles []string, role string) bool {
	other := rbac.RoleProfessor
	if role == rbac.RoleProfessor {
		other = rbac.RoleStudent
	}
	return containsRole(roles, other)
}

func containsRole(roles []string, role string) bool {
	for _, current := range roles {
		if current == role {
			return true
		}
	}
	return false
}

func sortedRoles(roles []string) []string {
	out := append([]string(nil), roles...)
	sort.Strings(out)
	if out == nil {
		out = []string{}
	}
	return out
}
