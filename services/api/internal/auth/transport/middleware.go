package transport

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
	"br.edu.utfpr.bussola/api/internal/contracts"
)

type ApiKeyService interface {
	Resolve(ctx context.Context, token string) (*domain.User, error)
	Create(ctx context.Context, user *domain.User, input domain.ApiKeyCreate) (*domain.ApiKeyCreated, error)
	List(ctx context.Context, user *domain.User) ([]domain.ApiKey, error)
	Revoke(ctx context.Context, user *domain.User, keyID uuid.UUID) error
}

func (h *Handler) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.noStore(w)

		if header := r.Header.Get("Authorization"); header != "" {
			token, ok := bearerToken(header)
			if !ok || h.keys == nil {
				h.writeError(w, http.StatusUnauthorized)
				return
			}

			user, err := h.keys.Resolve(r.Context(), token)
			if err != nil {
				if errors.Is(err, domain.ErrUnauthorized) {
					h.writeError(w, http.StatusUnauthorized)
					return
				}
				h.writeError(w, http.StatusInternalServerError)
				return
			}
			if user == nil {
				h.writeError(w, http.StatusUnauthorized)
				return
			}

			ctx := domain.WithUser(r.Context(), user)
			ctx = contracts.WithAuthenticatedUser(ctx, contracts.AuthenticatedUser{
				ID:    user.ID,
				Email: user.Email,
				Name:  user.Name,
			})
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		user, err := h.svc.CurrentUser(r.Context())
		if err != nil {
			if errors.Is(err, domain.ErrUnauthorized) {
				h.writeError(w, http.StatusUnauthorized)
				return
			}
			h.writeError(w, http.StatusInternalServerError)
			return
		}
		if user == nil {
			h.writeError(w, http.StatusUnauthorized)
			return
		}

		ctx := domain.WithUser(r.Context(), user)
		ctx = contracts.WithAuthenticatedUser(ctx, contracts.AuthenticatedUser{
			ID:    user.ID,
			Email: user.Email,
			Name:  user.Name,
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Authenticate expõe o middleware de sessão/Bearer para rotas autenticadas de
// outros módulos (ex.: GET /registry/v1/professor/by-user).
func (h *Handler) Authenticate(next http.Handler) http.Handler {
	return h.authenticate(next)
}

func (h *Handler) RequireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return h.authenticate(h.requireRole(role, next))
	}
}

func (h *Handler) requireRole(role string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.noStore(w)

		user, ok := domain.UserFromContext(r.Context())
		if !ok || user == nil {
			h.writeError(w, http.StatusUnauthorized)
			return
		}
		if h.authorizer == nil {
			h.writeError(w, http.StatusInternalServerError)
			return
		}

		hasRole, err := h.authorizer.HasRole(r.Context(), user.ID.String(), role)
		if err != nil {
			h.writeError(w, http.StatusInternalServerError)
			return
		}
		if !hasRole {
			h.writeError(w, http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func bearerToken(header string) (string, bool) {
	scheme, token, found := strings.Cut(strings.TrimSpace(header), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return "", false
	}
	return token, true
}
