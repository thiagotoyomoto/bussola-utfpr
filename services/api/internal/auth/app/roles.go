package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
	"br.edu.utfpr.bussola/api/internal/auth/rbac"
)

// RoleService orquestra a gestão manual de roles (tcc-professor, coordinator e
// admin) feita por administradores, aplicando as invariantes do modelo RBAC.
//
// A checagem de quem pode chamar (HasRole(caller, "admin")) fica no transporte,
// antes de qualquer método deste serviço. Aqui só entram operações já
// autorizadas; ainda assim, toda operação valida a existência do usuário alvo.
type RoleService struct {
	users domain.UserRepository
	authz rbac.Authorizer

	// mu serializa grant/revoke para que as invariantes check-then-act não se
	// intercalem entre requisições concorrentes no mesmo processo.
	mu sync.Mutex
}

// NewRoleService monta o caso de uso de gestão de roles. Ambos os repositórios
// são obrigatórios.
func NewRoleService(users domain.UserRepository, authz rbac.Authorizer) (*RoleService, error) {
	if users == nil {
		return nil, errors.New("auth: user repository is required for roles")
	}
	if authz == nil {
		return nil, errors.New("auth: authorizer is required for roles")
	}
	return &RoleService{users: users, authz: authz}, nil
}

// assignableRoles é o conjunto de roles que podem ser concedidas/revogadas
// manualmente. `guest` não entra: ela representa a ausência de autenticação e
// nunca é persistida no Casbin.
var assignableRoles = map[string]struct{}{
	rbac.RoleStudent:      {},
	rbac.RoleProfessor:    {},
	rbac.RoleTCCProfessor: {},
	rbac.RoleCoordinator:  {},
	rbac.RoleAdmin:        {},
}

// List devolve as roles do usuário alvo, ordenadas. Usuário inexistente
// retorna domain.ErrNotFound.
func (s *RoleService) List(ctx context.Context, userID uuid.UUID) ([]string, error) {
	if err := s.ensureUserExists(ctx, userID); err != nil {
		return nil, err
	}
	return s.rolesFor(ctx, userID)
}

// Grant concede uma role manual ou base ao usuário alvo. Conceder
// `tcc-professor` garante também `professor`, respeitando a invariante do
// plano. `coordinator` e `admin` são independentes e acumulam com a base.
//
// A operação é idempotente; o retorno é o conjunto de roles atualizado.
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

	// tcc-professor implica professor: garantir a base primeiro mantém a
	// invariante mesmo se a segunda escrita falhar (o retry é idempotente).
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

// Revoke remove uma role do usuário alvo, respeitando as invariantes:
//
//   - revogar `professor` com `tcc-professor` ativo é rejeitado
//     (domain.ErrRoleInvariant);
//   - nunca remover a última role base (`student`/`professor`) via revoke;
//   - revogar uma role ausente é no-op idempotente.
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

	// Revogar uma role que não existe não altera nada e não pode violar
	// invariante alguma.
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

// ensureUserExists valida que o UUID corresponde a um usuário em `users`.
// UUID nulo e usuário ausente devolvem domain.ErrNotFound (404 no transporte).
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

// ensureRole concede a role apenas quando ainda não existe, evitando depender
// da idempotência do adapter e mantendo a leitura consistente com RolesFor.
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
