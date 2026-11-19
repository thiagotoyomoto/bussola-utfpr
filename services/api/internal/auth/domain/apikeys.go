package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/google/uuid"
)

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

type ApiKey struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	Name        string
	Description *string
	TokenPrefix string
	ExpiresAt   *time.Time
	RevokedAt   *time.Time
	CreatedAt   time.Time
	LastUsedAt  *time.Time
}

type ApiKeyCreate struct {
	Name        string
	Description *string
	ExpiresAt   *time.Time
}

type ApiKeyCreated struct {
	ApiKey
	Token string
}

type ResolvedApiKey struct {
	Key  ApiKey
	User User
}
