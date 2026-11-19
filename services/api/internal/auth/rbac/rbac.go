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

//go:embed model.conf
var modelText string

const defaultTableName = "auth.casbin_rule"

const (
	RoleGuest        = "guest"
	RoleStudent      = "student"
	RoleProfessor    = "professor"
	RoleTCCProfessor = "tcc-professor"
	RoleCoordinator  = "coordinator"
	RoleAdmin        = "admin"
)

var (
	ErrSubjectRequired = errors.New("rbac: subject is required")

	ErrRoleRequired = errors.New("rbac: role is required")

	ErrPoolRequired = errors.New("rbac: pgx pool is required")

	ErrInvalidBaseRole = errors.New("rbac: invalid base role")
)

type Authorizer interface {
	HasRole(ctx context.Context, subject, role string) (bool, error)
	Grant(ctx context.Context, subject, role string) error
	Revoke(ctx context.Context, subject, role string) error
	RolesFor(ctx context.Context, subject string) ([]string, error)

	EnsureBaseRole(ctx context.Context, subject, baseRole string) error
}

type Enforcer struct {
	enforcer *casbin.SyncedEnforcer
}

var _ Authorizer = (*Enforcer)(nil)

type options struct {
	tableName string
}

type Option func(*options)

func WithTableName(tableName string) Option {
	return func(o *options) {
		o.tableName = tableName
	}
}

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

func (e *Enforcer) Grant(ctx context.Context, subject, role string) error {
	if err := validateSubjectRole(ctx, subject, role); err != nil {
		return err
	}
	if _, err := e.enforcer.AddGroupingPolicy(subject, role); err != nil {
		return fmt.Errorf("rbac: grant role: %w", err)
	}
	return nil
}

func (e *Enforcer) Revoke(ctx context.Context, subject, role string) error {
	if err := validateSubjectRole(ctx, subject, role); err != nil {
		return err
	}
	if _, err := e.enforcer.RemoveGroupingPolicy(subject, role); err != nil {
		return fmt.Errorf("rbac: revoke role: %w", err)
	}
	return nil
}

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
