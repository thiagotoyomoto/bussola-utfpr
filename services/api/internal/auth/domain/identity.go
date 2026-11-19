package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound         = errors.New("auth: not found")
	ErrConflict         = errors.New("auth: conflict")
	ErrUnauthorized     = errors.New("auth: unauthorized")
	ErrUnknownProvider  = errors.New("auth: unknown provider")
	ErrInvalidState     = errors.New("auth: invalid oauth state")
	ErrInvalidCode      = errors.New("auth: invalid authorization code")
	ErrInvalidIdentity  = errors.New("auth: invalid provider identity")
	ErrEmailNotAllowed  = errors.New("auth: email domain not allowed")
	ErrEmailNotVerified = errors.New("auth: email not verified")
	ErrIdentityConflict = errors.New("auth: identity already linked to another user")
	ErrInvalidInput     = errors.New("auth: invalid input")

	ErrForbidden = errors.New("auth: forbidden")

	ErrInvalidCredentials = errors.New("auth: invalid credentials")

	ErrRoleInvariant = errors.New("auth: role invariant violated")
)

type User struct {
	ID         uuid.UUID
	Email      string
	Name       string
	PictureURL string
	CreatedAt  time.Time
	UpdatedAt  *time.Time
}

type Identity struct {
	Provider       string
	ProviderUserID string
	Email          string
	EmailVerified  bool
	Name           string
	PictureURL     string
	HostedDomain   string
}

type AuthRequest struct {
	State        string
	Nonce        string
	PKCEVerifier string
}

type PendingLogin struct {
	Provider     string
	State        string
	Nonce        string
	PKCEVerifier string
}
