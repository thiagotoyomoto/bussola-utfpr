// Package auth é a raiz de composição do módulo de autenticação.
//
// Camadas:
//
//	domain/      entidades, erros e portas (interfaces)
//	app/         caso de uso de login (depende só de domain)
//	provider/    adapters de provedores (OIDC genérico; Google = configuração)
//	policy/      regra de domínio de e-mail
//	session/     adapter de sessão em memória
//	store/       adapter Postgres (auth.users + auth.user_identities)
//	transport/   handlers HTTP e cookies
//
// Para adicionar outro provedor OIDC, basta incluir outro ProviderConfig.
// Para um provedor não-OIDC, implemente domain.Provider e passe em extra.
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

	// PasswordEnabled habilita o login com e-mail e senha. O hasher é
	// obrigatório quando habilitado; Google continua obrigatório nesta etapa.
	PasswordEnabled bool
	PasswordHasher  domain.PasswordHasher

	// ApiKeys habilita a autenticação Bearer e as rotas de gestão de API Keys.
	// Quando nil, as rotas /auth/v1/admin/api-key* não são registradas e um
	// Authorization: Bearer é recusado com 401.
	ApiKeys domain.ApiKeyRepository

	// Authorizer expõe as roles RBAC do usuário (subject = auth.users.id.String()).
	// É opcional nesta etapa: quando nil, as rotas existentes continuam
	// funcionando exatamente como antes, sem avaliação de roles.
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

// New monta o módulo. As dependências de persistência e sessão entram por
// interface; o Google entra por configuração. Providers customizados podem ser
// passados em extra.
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

	// A gestão manual de roles depende do Authorizer. Sem ele as rotas
	// /auth/v1/admin/roles* não são registradas, preservando a configuração
	// opcional da fundação RBAC.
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

func (m *Module) Register(mux *http.ServeMux) {
	m.handler.Register(mux)
}

// Authorizer devolve o Authorizer RBAC recebido em Config. Pode ser nil quando
// a fundação não foi injetada (as rotas atuais não dependem dele).
func (m *Module) Authorizer() rbac.Authorizer {
	return m.authorizer
}

// RequireRole expõe o middleware de autenticação+autorização para que outros
// módulos protejam rotas internas (ex.: /internal/*) com a mesma política
// Bearer-antes-de-sessão e 401/403 do módulo auth.
func (m *Module) RequireRole(role string) func(http.Handler) http.Handler {
	return m.handler.RequireRole(role)
}

func (m *Module) Routes() http.Handler {
	mux := http.NewServeMux()
	m.Register(mux)
	return mux
}

// CryptoTokenGenerator gera state/nonce/PKCE com crypto/rand.
type CryptoTokenGenerator struct{}

func (CryptoTokenGenerator) NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
