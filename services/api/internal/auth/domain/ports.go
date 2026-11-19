package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type UserRepository interface {
	UpsertFromProvider(ctx context.Context, identity Identity, newUserID uuid.UUID, now time.Time) (User, error)
	GetByID(ctx context.Context, id uuid.UUID) (*User, error)
	GetByEmail(ctx context.Context, email string) (*User, error)
	GetPasswordHash(ctx context.Context, userID uuid.UUID) (string, error)
	SetPasswordHash(ctx context.Context, userID uuid.UUID, hash string, now time.Time) error
}

type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(hash, password string) error
}

type ApiKeyRepository interface {
	Create(ctx context.Context, userID uuid.UUID, input ApiKeyCreate) (*ApiKeyCreated, error)
	ListByUser(ctx context.Context, userID uuid.UUID) ([]ApiKey, error)
	Revoke(ctx context.Context, userID, apiKeyID uuid.UUID) error
	ResolveByHash(ctx context.Context, tokenHash string) (*ResolvedApiKey, error)
}

type SessionManager interface {
	Login(ctx context.Context, userID uuid.UUID) error
	UserID(ctx context.Context) (uuid.UUID, error)
	Logout(ctx context.Context) error
}

type Provider interface {
	Name() string
	AuthCodeURL(req AuthRequest) string
	Exchange(ctx context.Context, code string, req AuthRequest) (Identity, error)
}

type ProviderRegistry interface {
	Get(name string) (Provider, bool)
}

type EmailPolicy interface {
	Validate(identity Identity) error
}

type TokenGenerator interface {
	NewToken() (string, error)
}

type IDGenerator interface {
	New() uuid.UUID
}
