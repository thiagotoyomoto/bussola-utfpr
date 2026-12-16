package auth

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
	"br.edu.utfpr.bussola/api/internal/auth/rbac"
)

// DefaultUsersEmailDomain é o domínio das contas padrão criadas no boot.
const DefaultUsersEmailDomain = "bussolautfpr.com.br"

// DefaultUser descreve uma conta padrão de desenvolvimento/teste.
type DefaultUser struct {
	Name     string
	Email    string
	Password string
	Role     string
}

var defaultUserRoles = []string{
	rbac.RoleStudent,
	rbac.RoleProfessor,
	rbac.RoleTCCProfessor,
	rbac.RoleCoordinator,
	rbac.RoleAdmin,
}

// DefaultUsers retorna um usuário padrão para cada role atribuível do sistema
// (guest representa ausência de autenticação e não é uma conta real).
func DefaultUsers() []DefaultUser {
	users := make([]DefaultUser, 0, len(defaultUserRoles))
	for _, role := range defaultUserRoles {
		users = append(users, DefaultUser{
			Name:     role,
			Email:    role + "@" + DefaultUsersEmailDomain,
			Password: role,
			Role:     role,
		})
	}
	return users
}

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

type DefaultUsersBootstrapConfig struct {
	Users domain.UserRepository

	Authorizer rbac.Authorizer

	Hasher domain.PasswordHasher

	IDs domain.IDGenerator

	Logger *log.Logger
}

// BootstrapDefaultUsers garante que exista um usuário padrão para cada role
// atribuível. Usuários já existentes (pelo e-mail) não são alterados.
func BootstrapDefaultUsers(ctx context.Context, cfg DefaultUsersBootstrapConfig) error {
	if cfg.Users == nil {
		return errors.New("auth: bootstrap default users: user repository is required")
	}
	if cfg.Authorizer == nil {
		return errors.New("auth: bootstrap default users: authorizer is required")
	}
	if cfg.Hasher == nil {
		return errors.New("auth: bootstrap default users: password hasher is required")
	}
	if cfg.IDs == nil {
		return errors.New("auth: bootstrap default users: id generator is required")
	}
	store, ok := cfg.Users.(passwordUserStore)
	if !ok {
		return errors.New("auth: bootstrap default users: user store does not support password creation")
	}

	logger := cfg.Logger
	if logger == nil {
		logger = log.Default()
	}

	for _, spec := range DefaultUsers() {
		if err := ctx.Err(); err != nil {
			return err
		}

		_, err := cfg.Users.GetByEmail(ctx, spec.Email)
		if err == nil {
			logger.Printf("auth: bootstrap default users: usuário %q já existe", spec.Email)
			continue
		}
		if !errors.Is(err, domain.ErrNotFound) {
			logger.Printf("auth: bootstrap default users: buscar usuário %q: %v", spec.Email, err)
			continue
		}

		hash, err := cfg.Hasher.Hash(spec.Password)
		if err != nil {
			logger.Printf("auth: bootstrap default users: gerar hash de %q: %v", spec.Email, err)
			continue
		}

		user, created, err := store.UpsertPasswordUser(
			ctx,
			spec.Email,
			spec.Name,
			cfg.IDs.New(),
			hash,
			time.Now().UTC(),
		)
		if err != nil {
			logger.Printf("auth: bootstrap default users: criar usuário %q: %v", spec.Email, err)
			continue
		}
		if !created {
			logger.Printf("auth: bootstrap default users: usuário %q já existe", spec.Email)
			continue
		}

		if err := grantDefaultUserRole(ctx, cfg.Authorizer, user.ID.String(), spec.Role); err != nil {
			logger.Printf("auth: bootstrap default users: conceder role %q a %q: %v", spec.Role, spec.Email, err)
			continue
		}
		logger.Printf("auth: bootstrap default users: usuário %q criado com role %q", spec.Email, spec.Role)
	}
	return nil
}

func grantDefaultUserRole(ctx context.Context, authorizer rbac.Authorizer, subject, role string) error {
	if role == rbac.RoleTCCProfessor {
		if err := authorizer.Grant(ctx, subject, rbac.RoleProfessor); err != nil {
			return err
		}
	}
	return authorizer.Grant(ctx, subject, role)
}
