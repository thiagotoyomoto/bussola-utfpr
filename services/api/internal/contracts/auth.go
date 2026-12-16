package contracts

import (
	"context"

	"github.com/google/uuid"
)

// AuthenticatedUser é a identidade mínima propagada pelo middleware do auth
// para os demais módulos, sem acoplá-los ao domínio interno do auth.
type AuthenticatedUser struct {
	ID    uuid.UUID
	Email string
	Name  string
}

type authenticatedUserContextKey struct{}

func WithAuthenticatedUser(ctx context.Context, user AuthenticatedUser) context.Context {
	if user.ID == uuid.Nil {
		return ctx
	}
	return context.WithValue(ctx, authenticatedUserContextKey{}, user)
}

func AuthenticatedUserFromContext(ctx context.Context) (AuthenticatedUser, bool) {
	user, ok := ctx.Value(authenticatedUserContextKey{}).(AuthenticatedUser)
	if !ok || user.ID == uuid.Nil {
		return AuthenticatedUser{}, false
	}
	return user, true
}
