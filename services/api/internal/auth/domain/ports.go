package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// UserRepository é a porta de persistência do módulo auth.
// A implementação Postgres resolve users + user_identities atomicamente.
type UserRepository interface {
	UpsertFromProvider(ctx context.Context, identity Identity, newUserID uuid.UUID, now time.Time) (User, error)
	GetByID(ctx context.Context, id uuid.UUID) (*User, error)
}

// SessionManager é a porta de sessão. O adapter padrão usa scs + pgxstore
// (Postgres); os testes podem usar um fake.
type SessionManager interface {
	Login(ctx context.Context, userID uuid.UUID) error
	UserID(ctx context.Context) (uuid.UUID, error)
	Logout(ctx context.Context) error
}

// Provider é o contrato de qualquer provedor de login.
// Google é implementado pelo OIDC genérico em provider/oidc.go.
type Provider interface {
	Name() string
	AuthCodeURL(req AuthRequest) string
	Exchange(ctx context.Context, code string, req AuthRequest) (Identity, error)
}

// ProviderRegistry resolve um provedor pelo nome usado na rota.
type ProviderRegistry interface {
	Get(name string) (Provider, bool)
}

// EmailPolicy decide se a identidade retornada pelo provedor pode entrar.
type EmailPolicy interface {
	Validate(identity Identity) error
}

// TokenGenerator gera state/nonce/PKCE. Injetável para testes determinísticos.
type TokenGenerator interface {
	NewToken() (string, error)
}

// IDGenerator gera IDs locais (UUIDv7).
type IDGenerator interface {
	New() uuid.UUID
}
