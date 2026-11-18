package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// UserRepository é a porta de persistência do módulo auth.
// A implementação Postgres resolve auth.users + auth.user_identities atomicamente e
// mantém o segredo local em auth.user_passwords.
type UserRepository interface {
	UpsertFromProvider(ctx context.Context, identity Identity, newUserID uuid.UUID, now time.Time) (User, error)
	GetByID(ctx context.Context, id uuid.UUID) (*User, error)
	GetByEmail(ctx context.Context, email string) (*User, error)
	GetPasswordHash(ctx context.Context, userID uuid.UUID) (string, error)
	SetPasswordHash(ctx context.Context, userID uuid.UUID, hash string, now time.Time) error
}

// PasswordHasher faz o hash e a verificação de senhas locais.
// Verify deve retornar um erro genérico para qualquer falha, sem revelar se a
// senha está errada, se o hash é inválido ou qual parâmetro divergiu.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(hash, password string) error
}

// ApiKeyRepository é a porta de persistência das API Keys administrativas.
//
// Create gera o token com crypto/rand e devolve o segredo em claro uma única
// vez; o banco guarda apenas o SHA-256. ListByUser nunca inclui hash nem
// segredo. Revoke faz soft-delete via revoked_at. ResolveByHash é usado pelo
// middleware Bearer e só devolve keys ativas (não revogadas e não expiradas),
// registrando last_used_at.
type ApiKeyRepository interface {
	Create(ctx context.Context, userID uuid.UUID, input ApiKeyCreate) (*ApiKeyCreated, error)
	ListByUser(ctx context.Context, userID uuid.UUID) ([]ApiKey, error)
	Revoke(ctx context.Context, userID, apiKeyID uuid.UUID) error
	ResolveByHash(ctx context.Context, tokenHash string) (*ResolvedApiKey, error)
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
