package transport

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

// ApiKeyService é o contrato mínimo de resolução/gestão usado pelo transporte.
// A implementação padrão é *app.ApiKeyService.
type ApiKeyService interface {
	Resolve(ctx context.Context, token string) (*domain.User, error)
	Create(ctx context.Context, user *domain.User, input domain.ApiKeyCreate) (*domain.ApiKeyCreated, error)
	List(ctx context.Context, user *domain.User) ([]domain.ApiKey, error)
	Revoke(ctx context.Context, user *domain.User, keyID uuid.UUID) error
}

// authenticate protege rotas que exigem usuário autenticado. A precedência é
// Bearer (API Key), tentado antes da sessão `scs`: se o cabeçalho
// Authorization estiver presente, ele precisa ser um Bearer válido e não há
// fallback para o cookie. Sem Authorization, a sessão existente é usada como
// antes (Google/senha), preservando a regressão do fluxo atual.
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

			next.ServeHTTP(w, r.WithContext(domain.WithUser(r.Context(), user)))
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

		next.ServeHTTP(w, r.WithContext(domain.WithUser(r.Context(), user)))
	})
}

// RequireRole devolve um middleware que autentica a requisição (cookie de
// sessão ou Bearer) e exige a role indicada como grouping policy direta.
// Sem usuário autenticado devolve 401; com usuário sem a role devolve 403 sem
// alterar policies. Erros do Authorizer viram 500 genérico.
//
// O middleware reutiliza authenticate, preservando a precedência Bearer antes
// de sessão. Nesta etapa ele é usado somente pelos endpoints
// /auth/v1/admin/roles/*; nenhuma rota de negócio chama Enforce(obj, act).
func (h *Handler) RequireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return h.authenticate(h.requireRole(role, next))
	}
}

// requireRole assume que authenticate já injetou o usuário no contexto.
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

// bearerToken extrai o token de um Authorization: Bearer. O esquema é
// comparado sem diferenciar caixa; token vazio é inválido.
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
