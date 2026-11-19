package transport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
	"br.edu.utfpr.bussola/api/internal/auth/rbac"
)

// fakeApiKeyService simula a resolução Bearer e a gestão de keys. Em especial,
// Resolve devolve ErrUnauthorized para qualquer token desconhecido/expirado/
// revogado, que é o contrato observável pelo middleware.
type fakeApiKeyService struct {
	resolvedToken string
	resolveUser   *domain.User
	resolveErr    error
	resolveCalled bool

	createUser   *domain.User
	createInput  domain.ApiKeyCreate
	createResult *domain.ApiKeyCreated
	createErr    error
	createCalled bool

	listUser   *domain.User
	listKeys   []domain.ApiKey
	listErr    error
	listCalled bool

	revokeUser   *domain.User
	revokeID     uuid.UUID
	revokeErr    error
	revokeCalled bool
}

func (f *fakeApiKeyService) Resolve(_ context.Context, token string) (*domain.User, error) {
	f.resolveCalled = true
	f.resolvedToken = token
	return f.resolveUser, f.resolveErr
}

func (f *fakeApiKeyService) Create(_ context.Context, user *domain.User, input domain.ApiKeyCreate) (*domain.ApiKeyCreated, error) {
	f.createCalled = true
	f.createUser = user
	f.createInput = input
	return f.createResult, f.createErr
}

func (f *fakeApiKeyService) List(_ context.Context, user *domain.User) ([]domain.ApiKey, error) {
	f.listCalled = true
	f.listUser = user
	return f.listKeys, f.listErr
}

func (f *fakeApiKeyService) Revoke(_ context.Context, user *domain.User, keyID uuid.UUID) error {
	f.revokeCalled = true
	f.revokeUser = user
	f.revokeID = keyID
	return f.revokeErr
}

func newTestHandlerWithKeys(svc Service, keys ApiKeyService) *http.ServeMux {
	handler := NewHandler(svc, keys, nil, nil, Config{
		PostLoginURL:    "/app",
		PostErrorURL:    "/login",
		PasswordEnabled: true,
	})
	mux := http.NewServeMux()
	handler.Register(mux)
	return mux
}

func TestBearerValidWithoutCookieAccessesMe(t *testing.T) {
	apiUser := &domain.User{
		ID:    uuid.MustParse("00000000-0000-0000-0000-0000000000aa"),
		Email: "admin-api@utfpr.edu.br",
		Name:  "Admin API",
	}
	// Sem sessão scs: só o Bearer pode autenticar.
	svc := &fakeService{currentErr: domain.ErrUnauthorized}
	keys := &fakeApiKeyService{resolveUser: apiUser}
	mux := newTestHandlerWithKeys(svc, keys)

	req := httptest.NewRequest(http.MethodGet, "/auth/v1/me", nil)
	req.Header.Set("Authorization", "Bearer bussola_segredo")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if keys.resolvedToken != "bussola_segredo" {
		t.Fatalf("token resolvido = %q", keys.resolvedToken)
	}
	var payload meResponse
	if err := decodeJSON(rec, &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.ID != apiUser.ID.String() || payload.Email != apiUser.Email {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}

func TestBearerTakesPrecedenceOverSession(t *testing.T) {
	sessionUser := &domain.User{ID: uuid.MustParse("00000000-0000-0000-0000-000000000001"), Email: "sessao@utfpr.edu.br"}
	bearerUser := &domain.User{ID: uuid.MustParse("00000000-0000-0000-0000-000000000002"), Email: "bearer@utfpr.edu.br"}
	keys := &fakeApiKeyService{resolveUser: bearerUser}
	mux := newTestHandlerWithKeys(&fakeService{user: sessionUser}, keys)

	req := httptest.NewRequest(http.MethodGet, "/auth/v1/me", nil)
	req.Header.Set("Authorization", "Bearer bussola_segredo")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var payload meResponse
	if err := decodeJSON(rec, &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Email != bearerUser.Email {
		t.Fatalf("email = %q; esperava o usuário do Bearer %q", payload.Email, bearerUser.Email)
	}
}

func TestInvalidBearerReturnsGenericUnauthorizedWithoutSessionFallback(t *testing.T) {
	sessionUser := &domain.User{ID: uuid.MustParse("00000000-0000-0000-0000-000000000001"), Email: "sessao@utfpr.edu.br"}

	cases := []struct {
		name        string
		header      string
		resolveErr  error
		wantResolve bool
	}{
		{name: "unknown", header: "Bearer bussola_desconhecida", resolveErr: domain.ErrUnauthorized, wantResolve: true},
		{name: "expired", header: "Bearer bussola_expirada", resolveErr: domain.ErrUnauthorized, wantResolve: true},
		{name: "revoked", header: "Bearer bussola_revogada", resolveErr: domain.ErrUnauthorized, wantResolve: true},
		{name: "wrong scheme", header: "Basic abc"},
		{name: "empty token", header: "Bearer "},
		{name: "token with spaces", header: "Bearer a b"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Sessão válida de propósito: Bearer inválido não pode cair para o cookie.
			svc := &fakeService{user: sessionUser}
			keys := &fakeApiKeyService{resolveErr: tc.resolveErr}
			mux := newTestHandlerWithKeys(svc, keys)

			req := httptest.NewRequest(http.MethodGet, "/auth/v1/me", nil)
			req.Header.Set("Authorization", tc.header)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			body := rec.Body.String()
			if body != "{\"error\":\"Unauthorized\"}\n" {
				t.Fatalf("corpo = %q; esperava 401 genérico", body)
			}
			if keys.resolveCalled != tc.wantResolve {
				t.Fatalf("resolveCalled = %v; esperava %v", keys.resolveCalled, tc.wantResolve)
			}
		})
	}
}

func TestMissingBearerFallsBackToSession(t *testing.T) {
	sessionUser := &domain.User{ID: uuid.MustParse("00000000-0000-0000-0000-000000000001"), Email: "sessao@utfpr.edu.br"}
	mux := newTestHandlerWithKeys(&fakeService{user: sessionUser}, &fakeApiKeyService{})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/v1/me", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var payload meResponse
	if err := decodeJSON(rec, &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Email != sessionUser.Email {
		t.Fatalf("email = %q; esperava %q", payload.Email, sessionUser.Email)
	}
}

func TestSessionAuthenticationHidesInternalErrors(t *testing.T) {
	mux := newTestHandlerWithKeys(&fakeService{currentErr: errors.New("database exploded")}, &fakeApiKeyService{})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/v1/me", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if body := rec.Body.String(); body == "" || contains(body, "database") {
		t.Fatalf("resposta vazou erro interno: %q", body)
	}
}

func TestRequireRole(t *testing.T) {
	user := &domain.User{
		ID:    uuid.MustParse("00000000-0000-0000-0000-0000000000b1"),
		Email: "alguem@utfpr.edu.br",
	}

	cases := []struct {
		name       string
		svc        *fakeService
		roles      []string
		wantStatus int
		wantNext   bool
	}{
		{
			name:       "admin passa",
			svc:        &fakeService{user: user},
			roles:      []string{rbac.RoleAdmin},
			wantStatus: http.StatusNoContent,
			wantNext:   true,
		},
		{
			name:       "usuário autenticado sem a role recebe 403",
			svc:        &fakeService{user: user},
			roles:      []string{rbac.RoleProfessor},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "sem autenticação recebe 401",
			svc:        &fakeService{currentErr: domain.ErrUnauthorized},
			roles:      []string{rbac.RoleAdmin},
			wantStatus: http.StatusUnauthorized,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			authz := newFakeRoleAuthorizer()
			authz.set(user.ID.String(), tc.roles...)
			handler := NewHandler(tc.svc, nil, nil, authz, Config{})
			nextCalled := false
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				nextCalled = true
				w.WriteHeader(http.StatusNoContent)
			})

			rec := httptest.NewRecorder()
			handler.RequireRole(rbac.RoleAdmin)(next).
				ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/protegido", nil))

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if nextCalled != tc.wantNext {
				t.Fatalf("nextCalled = %v; esperava %v", nextCalled, tc.wantNext)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
		})
	}
}

func TestBearerTokenParsing(t *testing.T) {
	for _, tc := range []struct {
		header string
		token  string
		ok     bool
	}{
		{header: "Bearer bussola_abc", token: "bussola_abc", ok: true},
		{header: "bearer bussola_abc", token: "bussola_abc", ok: true},
		{header: "BEARER bussola_abc", token: "bussola_abc", ok: true},
		{header: "Basic abc"},
		{header: "Bearer"},
		{header: "Bearer "},
		{header: "Bearer a b"},
	} {
		token, ok := bearerToken(tc.header)
		if ok != tc.ok || token != tc.token {
			t.Fatalf("bearerToken(%q) = (%q, %v); esperava (%q, %v)", tc.header, token, ok, tc.token, tc.ok)
		}
	}
}

func decodeJSON(rec *httptest.ResponseRecorder, dst any) error {
	return json.NewDecoder(rec.Body).Decode(dst)
}

func contains(s, sub string) bool {
	return strings.Contains(s, sub)
}
