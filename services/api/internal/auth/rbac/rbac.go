// Package rbac concentra a infraestrutura de autorização baseada em roles do
// Bússola. O modelo RBAC é versionado em model.conf e embutido no binário; as
// policies são persistidas no Postgres existente via pgx-adapter, reutilizando
// o mesmo *pgxpool.Pool da API.
//
// A avaliação de permissões por recurso/ação ainda não é aplicada às rotas de
// negócio nesta etapa. O pacote oferece apenas a fundação (Enforcer e
// Authorizer) para as fases seguintes.
package rbac

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

// modelText é a definição RBAC embutida no binário. Manter o modelo em código
// evita depender do diretório de trabalho no boot e garante que a sintaxe seja
// validada sempre que um Enforcer é construído.
//
//go:embed model.conf
var modelText string

// defaultTableName é a tabela gerenciada pelo adapter, no schema próprio do
// módulo `auth`. O schema é versionado pelas migrations
// internal/auth/db/migrations/0007_create_casbin_rule (baseline standalone) e
// shared/0028_move_auth_to_auth_schema (move para bancos existentes); veja o
// README do pacote.
const defaultTableName = "auth.casbin_rule"

// Roles conhecidas pelo Bússola. `guest` não é persistida: ela representa a
// ausência de usuário autenticado no contexto.
const (
	RoleGuest        = "guest"
	RoleStudent      = "student"
	RoleProfessor    = "professor"
	RoleTCCProfessor = "tcc-professor"
	RoleCoordinator  = "coordinator"
	RoleAdmin        = "admin"
)

var (
	// ErrSubjectRequired indica um subject vazio. O subject do Casbin é o
	// auth.users.id.String(), nunca o e-mail.
	ErrSubjectRequired = errors.New("rbac: subject is required")
	// ErrRoleRequired indica uma role vazia.
	ErrRoleRequired = errors.New("rbac: role is required")
	// ErrPoolRequired indica que o pool do Postgres não foi fornecido.
	ErrPoolRequired = errors.New("rbac: pgx pool is required")
	// ErrInvalidBaseRole indica uma role base fora de student/professor.
	// Apenas as roles derivadas do e-mail podem ser garantidas no login.
	ErrInvalidBaseRole = errors.New("rbac: invalid base role")
)

// Authorizer é a porta usada pelo módulo auth para consultar e gerenciar as
// roles de um usuário. O subject é sempre `auth.users.id.String()`.
type Authorizer interface {
	HasRole(ctx context.Context, subject, role string) (bool, error)
	Grant(ctx context.Context, subject, role string) error
	Revoke(ctx context.Context, subject, role string) error
	RolesFor(ctx context.Context, subject string) ([]string, error)
	// EnsureBaseRole garante a role base (student ou professor) sem duplicar
	// a grouping policy e remove a base oposta. Roles manuais são preservadas.
	EnsureBaseRole(ctx context.Context, subject, baseRole string) error
}

// Enforcer implementa Authorizer sobre um casbin.SyncedEnforcer. O
// SyncedEnforcer serializa leituras e escritas em memória com RWMutex, o que
// torna seguro compartilhar a mesma instância entre requisições concorrentes.
type Enforcer struct {
	enforcer *casbin.SyncedEnforcer
}

var _ Authorizer = (*Enforcer)(nil)

type options struct {
	tableName string
}

// Option ajusta a construção do Enforcer. O uso normal não precisa de opções:
// a tabela padrão é auth.casbin_rule.
type Option func(*options)

// WithTableName troca o nome da tabela gerenciada pelo adapter. Use apenas em
// testes ou em ambientes com schema dedicado; a migration versionada cria
// auth.casbin_rule.
func WithTableName(tableName string) Option {
	return func(o *options) {
		o.tableName = tableName
	}
}

// NewEnforcer valida o modelo embutido, constrói o adapter sobre o pool
// existente, carrega as policies do Postgres e devolve um Enforcer pronto.
//
// A tabela deve existir (migrations 0028/shared ou 0007/auth); nenhum DDL é
// executado aqui para não divergir da migration fonte de verdade.
// AutoSave fica habilitado para que Grant/Revoke persistam
// imediatamente via grouping policies.
func NewEnforcer(ctx context.Context, pool *pgxpool.Pool, opts ...Option) (*Enforcer, error) {
	if pool == nil {
		return nil, ErrPoolRequired
	}

	settings := options{tableName: defaultTableName}
	for _, opt := range opts {
		if opt != nil {
			opt(&settings)
		}
	}
	settings.tableName = strings.TrimSpace(settings.tableName)
	if settings.tableName == "" {
		return nil, errors.New("rbac: table name is required")
	}

	modelFile, err := model.NewModelFromString(modelText)
	if err != nil {
		return nil, fmt.Errorf("rbac: parse model: %w", err)
	}

	adapter, err := newPolicyAdapter(ctx, pool, settings.tableName, modelFile)
	if err != nil {
		return nil, fmt.Errorf("rbac: create adapter: %w", err)
	}

	enforcer, err := casbin.NewSyncedEnforcer(modelFile, adapter)
	if err != nil {
		return nil, fmt.Errorf("rbac: create enforcer: %w", err)
	}
	enforcer.EnableAutoSave(true)
	if err := enforcer.LoadPolicy(); err != nil {
		return nil, fmt.Errorf("rbac: load policy: %w", err)
	}

	return &Enforcer{enforcer: enforcer}, nil
}

// HasRole informa se o subject possui a role diretamente (grouping policy).
func (e *Enforcer) HasRole(ctx context.Context, subject, role string) (bool, error) {
	if err := validateSubjectRole(ctx, subject, role); err != nil {
		return false, err
	}
	ok, err := e.enforcer.HasGroupingPolicy(subject, role)
	if err != nil {
		return false, fmt.Errorf("rbac: check role: %w", err)
	}
	return ok, nil
}

// Grant concede a role ao subject. A operação é idempotente: conceder uma role
// já existente não devolve erro. A grouping policy é persistida na hora pelo
// AutoSave; o adapter usa ON CONFLICT DO NOTHING para tolerar concorrência.
func (e *Enforcer) Grant(ctx context.Context, subject, role string) error {
	if err := validateSubjectRole(ctx, subject, role); err != nil {
		return err
	}
	if _, err := e.enforcer.AddGroupingPolicy(subject, role); err != nil {
		return fmt.Errorf("rbac: grant role: %w", err)
	}
	return nil
}

// Revoke remove a role do subject. A operação é idempotente: revogar uma role
// inexistente não devolve erro.
func (e *Enforcer) Revoke(ctx context.Context, subject, role string) error {
	if err := validateSubjectRole(ctx, subject, role); err != nil {
		return err
	}
	if _, err := e.enforcer.RemoveGroupingPolicy(subject, role); err != nil {
		return fmt.Errorf("rbac: revoke role: %w", err)
	}
	return nil
}

// EnsureBaseRole garante que o subject tenha exatamente a role base informada,
// sem duplicar a grouping policy, e remove a base oposta (student ↔
// professor). Roles manuais (tcc-professor, coordinator, admin) nunca são
// tocadas.
//
// A checagem e as escritas acontecem sob o lock do SyncedEnforcer, usando
// diretamente o Enforcer embutido para evitar reentrância do RWMutex. Isso
// evita que logins concorrentes com classes diferentes se intercalem e deixem
// o usuário sem nenhuma base.
func (e *Enforcer) EnsureBaseRole(ctx context.Context, subject, baseRole string) error {
	if err := validateSubjectRole(ctx, subject, baseRole); err != nil {
		return err
	}
	opposite, err := oppositeBaseRole(baseRole)
	if err != nil {
		return err
	}

	lock := e.enforcer.GetLock()
	lock.Lock()
	defer lock.Unlock()

	has, err := e.enforcer.Enforcer.HasGroupingPolicy(subject, baseRole)
	if err != nil {
		return fmt.Errorf("rbac: check base role: %w", err)
	}
	if !has {
		if _, err := e.enforcer.Enforcer.AddGroupingPolicy(subject, baseRole); err != nil {
			return fmt.Errorf("rbac: ensure base role: %w", err)
		}
	}

	hasOpposite, err := e.enforcer.Enforcer.HasGroupingPolicy(subject, opposite)
	if err != nil {
		return fmt.Errorf("rbac: check opposite base role: %w", err)
	}
	if hasOpposite {
		if _, err := e.enforcer.Enforcer.RemoveGroupingPolicy(subject, opposite); err != nil {
			return fmt.Errorf("rbac: remove opposite base role: %w", err)
		}
	}
	return nil
}

// oppositeBaseRole devolve a outra role base para o par student ↔ professor.
// Qualquer role fora do par é rejeitada: EnsureBaseRole só atribui roles
// derivadas do e-mail.
func oppositeBaseRole(role string) (string, error) {
	switch role {
	case RoleStudent:
		return RoleProfessor, nil
	case RoleProfessor:
		return RoleStudent, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidBaseRole, role)
	}
}

// CurrentRoles resolve as roles do usuário autenticado no contexto. Sem
// UserFromContext a requisição é tratada como guest, sem persistir nada no
// Casbin. Quando autenticado, devolve as roles do subject ordenadas.
func CurrentRoles(ctx context.Context, authorizer Authorizer) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	user, ok := domain.UserFromContext(ctx)
	if !ok {
		return []string{RoleGuest}, nil
	}
	if authorizer == nil {
		return []string{}, nil
	}

	roles, err := authorizer.RolesFor(ctx, user.ID.String())
	if err != nil {
		return nil, err
	}
	out := append([]string(nil), roles...)
	sort.Strings(out)
	if out == nil {
		out = []string{}
	}
	return out, nil
}

// RolesFor devolve as roles atribuídas diretamente ao subject, ordenadas. Um
// subject sem roles devolve uma lista vazia (não nil).
func (e *Enforcer) RolesFor(ctx context.Context, subject string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return nil, ErrSubjectRequired
	}

	roles, err := e.enforcer.GetRolesForUser(subject)
	if err != nil {
		return nil, fmt.Errorf("rbac: list roles: %w", err)
	}
	sort.Strings(roles)
	return roles, nil
}

func validateSubjectRole(ctx context.Context, subject, role string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(subject) == "" {
		return ErrSubjectRequired
	}
	if strings.TrimSpace(role) == "" {
		return ErrRoleRequired
	}
	return nil
}
