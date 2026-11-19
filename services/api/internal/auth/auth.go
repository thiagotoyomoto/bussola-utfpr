package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"br.edu.utfpr.bussola/api/internal/auth/app"
	"br.edu.utfpr.bussola/api/internal/auth/domain"
	"br.edu.utfpr.bussola/api/internal/auth/policy"
	"br.edu.utfpr.bussola/api/internal/auth/provider"
	"br.edu.utfpr.bussola/api/internal/auth/rbac"
	"br.edu.utfpr.bussola/api/internal/auth/transport"
	"br.edu.utfpr.bussola/api/internal/shared/id"
)

type Config struct {
	BaseURL              string
	CookieSecure         bool
	PostLoginURL         string
	PostErrorURL         string
	AllowedEmailDomains  []string
	RequireVerifiedEmail bool
	Providers            []ProviderConfig

	PasswordEnabled bool
	PasswordHasher  domain.PasswordHasher

	ApiKeys domain.ApiKeyRepository

	Authorizer rbac.Authorizer
}

type ProviderConfig struct {
	Name         string
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURL  string
	Scopes       []string
}

type Module struct {
	handler    *transport.Handler
	authorizer rbac.Authorizer
}

func New(
	ctx context.Context,
	cfg Config,
	users domain.UserRepository,
	sessions domain.SessionManager,
	extra ...domain.Provider,
) (*Module, error) {
	if users == nil {
		return nil, errors.New("auth: user repository is required")
	}
	if sessions == nil {
		return nil, errors.New("auth: session manager is required")
	}
	if len(cfg.Providers) == 0 && len(extra) == 0 {
		return nil, errors.New("auth: at least one provider is required")
	}
	if len(cfg.AllowedEmailDomains) == 0 {
		return nil, errors.New("auth: at least one allowed email domain is required")
	}
	if cfg.PasswordEnabled && cfg.PasswordHasher == nil {
		return nil, errors.New("auth: password hasher is required when password login is enabled")
	}

	registry := provider.NewRegistry()
	for _, pc := range cfg.Providers {
		redirect := pc.RedirectURL
		if redirect == "" {
			if cfg.BaseURL == "" {
				return nil, fmt.Errorf("auth: base URL is required for provider %q", pc.Name)
			}
			redirect = strings.TrimRight(cfg.BaseURL, "/") + "/auth/v1/" + pc.Name + "/callback"
		}

		p, err := provider.NewOIDC(ctx, provider.OIDCConfig{
			Name:         pc.Name,
			Issuer:       pc.Issuer,
			ClientID:     pc.ClientID,
			ClientSecret: pc.ClientSecret,
			RedirectURL:  redirect,
			Scopes:       pc.Scopes,
		})
		if err != nil {
			return nil, err
		}
		registry.Register(p)
	}
	for _, p := range extra {
		registry.Register(p)
	}

	emailPolicy := policy.NewEmailDomains(cfg.AllowedEmailDomains, cfg.RequireVerifiedEmail)
	svc := app.NewService(
		users,
		sessions,
		cfg.PasswordHasher,
		registry,
		emailPolicy,
		CryptoTokenGenerator{},
		id.Generator{},
		time.Now,
		cfg.Authorizer,
	)

	var apiKeys transport.ApiKeyService
	if cfg.ApiKeys != nil {
		keyService, err := app.NewApiKeyService(users, cfg.ApiKeys)
		if err != nil {
			return nil, err
		}
		apiKeys = keyService
	}

	var roles transport.RoleService
	if cfg.Authorizer != nil {
		roleService, err := app.NewRoleService(users, cfg.Authorizer)
		if err != nil {
			return nil, err
		}
		roles = roleService
	}

	return &Module{
		handler: transport.NewHandler(svc, apiKeys, roles, cfg.Authorizer, transport.Config{
			CookieSecure:    cfg.CookieSecure,
			PostLoginURL:    cfg.PostLoginURL,
			PostErrorURL:    cfg.PostErrorURL,
			PasswordEnabled: cfg.PasswordEnabled,
		}),
		authorizer: cfg.Authorizer,
	}, nil
}

// Mount registra as rotas do módulo auth (/auth/v1/...) no roteador
// compartilhado. É o ponto de integração do monolito.
func (m *Module) Mount(r chi.Router) {
	m.handler.Register(r)
}

// Register é um alias de Mount para conveniência.
func (m *Module) Register(r chi.Router) {
	m.Mount(r)
}

func (m *Module) Authorizer() rbac.Authorizer {
	return m.authorizer
}

func (m *Module) RequireRole(role string) func(http.Handler) http.Handler {
	return m.handler.RequireRole(role)
}

// Routes devolve um roteador standalone do módulo auth, para rodar como
// microsserviço sem mudar código.
func (m *Module) Routes() chi.Router {
	return m.handler.Routes()
}

type CryptoTokenGenerator struct{}

func (CryptoTokenGenerator) NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
