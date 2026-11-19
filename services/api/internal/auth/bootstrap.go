package auth

import (
	"context"
	"errors"
	"log"
	"strings"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
	"br.edu.utfpr.bussola/api/internal/auth/policy"
	"br.edu.utfpr.bussola/api/internal/auth/rbac"
)

func ParseAdminEmails(raw string) []string {
	seen := make(map[string]struct{})
	emails := make([]string, 0)
	for _, item := range strings.Split(raw, ",") {
		email := strings.ToLower(strings.TrimSpace(item))
		if email == "" {
			continue
		}
		if _, ok := seen[email]; ok {
			continue
		}
		seen[email] = struct{}{}
		emails = append(emails, email)
	}
	return emails
}

type AdminBootstrapConfig struct {
	Users domain.UserRepository

	Authorizer rbac.Authorizer

	AllowedEmailDomains []string

	Emails []string

	Logger *log.Logger
}

func BootstrapAdmins(ctx context.Context, cfg AdminBootstrapConfig) error {
	if cfg.Users == nil {
		return errors.New("auth: bootstrap admin: user repository is required")
	}
	if cfg.Authorizer == nil {
		return errors.New("auth: bootstrap admin: authorizer is required")
	}
	logger := cfg.Logger
	if logger == nil {
		logger = log.Default()
	}

	emailPolicy := policy.NewEmailDomains(cfg.AllowedEmailDomains, false)
	for _, rawEmail := range cfg.Emails {
		if err := ctx.Err(); err != nil {
			return err
		}

		email := strings.ToLower(strings.TrimSpace(rawEmail))
		if email == "" {
			continue
		}
		if err := emailPolicy.Validate(domain.Identity{Email: email}); err != nil {
			logger.Printf("auth: bootstrap admin: e-mail %q recusado: fora dos domínios permitidos", email)
			continue
		}

		user, err := cfg.Users.GetByEmail(ctx, email)
		if errors.Is(err, domain.ErrNotFound) {
			logger.Printf("auth: bootstrap admin: usuário %q não encontrado; nenhum usuário será criado", email)
			continue
		}
		if err != nil {
			logger.Printf("auth: bootstrap admin: buscar usuário %q: %v", email, err)
			continue
		}
		if user == nil || user.ID == uuid.Nil {
			logger.Printf("auth: bootstrap admin: usuário %q inválido; grant ignorado", email)
			continue
		}

		subject := user.ID.String()
		has, err := cfg.Authorizer.HasRole(ctx, subject, rbac.RoleAdmin)
		if err != nil {
			logger.Printf("auth: bootstrap admin: verificar admin de %q: %v", email, err)
			continue
		}
		if has {
			logger.Printf("auth: bootstrap admin: %q já possui a role admin", email)
			continue
		}
		if err := cfg.Authorizer.Grant(ctx, subject, rbac.RoleAdmin); err != nil {
			logger.Printf("auth: bootstrap admin: conceder admin a %q: %v", email, err)
			continue
		}
		logger.Printf("auth: bootstrap admin: role admin concedida para %q", email)
	}
	return nil
}
