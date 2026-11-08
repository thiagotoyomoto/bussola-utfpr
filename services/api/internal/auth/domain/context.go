package domain

import "context"

// userContextKey é a chave privada usada para carregar o usuário autenticado.
// Nenhum outro pacote consegue produzir esta chave, então o contexto só é
// preenchido pelo middleware de autenticação.
type userContextKey struct{}

// WithUser devolve um contexto com o usuário autenticado pelo middleware.
func WithUser(ctx context.Context, user *User) context.Context {
	if user == nil {
		return ctx
	}
	return context.WithValue(ctx, userContextKey{}, user)
}

// UserFromContext devolve o usuário autenticado, quando o middleware já o
// resolveu. Casos de uso chamam CurrentUser, que prioriza este valor para
// aceitar tanto Bearer (API Key) quanto cookie de sessão.
func UserFromContext(ctx context.Context) (*User, bool) {
	user, ok := ctx.Value(userContextKey{}).(*User)
	if !ok || user == nil {
		return nil, false
	}
	return user, true
}
