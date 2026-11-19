package transport

import (
	"github.com/go-chi/chi/v5"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/app"
	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

type fakeService struct {
	beginResult    app.BeginResult
	beginErr       error
	completeResult app.CompleteResult
	completeErr    error
	completeInput  app.CompleteInput
	user           *domain.User
	currentErr     error
	logoutCalled   bool
	logoutErr      error

	passwordCalled   bool
	passwordEmail    string
	passwordPassword string
	passwordUser     *domain.User
	passwordErr      error

	roles       []string
	rolesErr    error
	rolesCalled bool
}

func (f *fakeService) Begin(string) (app.BeginResult, error) {
	return f.beginResult, f.beginErr
}

func (f *fakeService) Complete(_ context.Context, in app.CompleteInput) (app.CompleteResult, error) {
	f.completeInput = in
	return f.completeResult, f.completeErr
}

func (f *fakeService) CurrentUser(ctx context.Context) (*domain.User, error) {
	if user, ok := domain.UserFromContext(ctx); ok {
		return user, nil
	}
	return f.user, f.currentErr
}

func (f *fakeService) CurrentRoles(ctx context.Context) ([]string, error) {
	f.rolesCalled = true
	if f.rolesErr != nil {
		return nil, f.rolesErr
	}
	if f.roles != nil {
		return f.roles, nil
	}
	if _, ok := domain.UserFromContext(ctx); !ok {
		return []string{"guest"}, nil
	}
	return nil, nil
}

func (f *fakeService) LoginWithPassword(_ context.Context, email, password string) (domain.User, error) {
	f.passwordCalled = true
	f.passwordEmail = email
	f.passwordPassword = password
	if f.passwordUser == nil {
		return domain.User{}, f.passwordErr
	}
	return *f.passwordUser, f.passwordErr
}

func (f *fakeService) Logout(_ context.Context) error {
	f.logoutCalled = true
	return f.logoutErr
}

func newTestHandler(svc Service) (http.Handler, *Handler) {
	handler := NewHandler(svc, nil, nil, nil, Config{
		PostLoginURL:    "/app",
		PostErrorURL:    "/login",
		PasswordEnabled: true,
	})
	mux := chi.NewRouter()
	handler.Register(mux)
	return mux, handler
}

func TestLoginRedirectsAndSetsPendingCookie(t *testing.T) {
	pending := domain.PendingLogin{
		Provider:     "google",
		State:        "state-1",
		Nonce:        "nonce-1",
		PKCEVerifier: "verifier-1",
	}
	svc := &fakeService{beginResult: app.BeginResult{
		RedirectURL: "https://accounts.google.com/o/oauth2/auth?state=state-1",
		Pending:     pending,
	}}
	mux, handler := newTestHandler(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/v1/google/login", nil))

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	if got := rec.Header().Get("Location"); got != svc.beginResult.RedirectURL {
		t.Fatalf("Location = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}

	cookie := findCookie(t, rec, handler.cfg.PendingCookieName)
	decoded, err := decodePending(cookie.Value)
	if err != nil {
		t.Fatalf("decodePending() error = %v", err)
	}
	if decoded != pending {
		t.Fatalf("pending = %+v, want %+v", decoded, pending)
	}
	if !cookie.HttpOnly {
		t.Fatal("pending cookie must be HttpOnly")
	}
}

func TestLoginReturnsNotFoundForUnknownProvider(t *testing.T) {
	svc := &fakeService{beginErr: domain.ErrUnknownProvider}
	mux, _ := newTestHandler(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/v1/github/login", nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestCallbackExchangesCodeAndRedirects(t *testing.T) {
	userID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	svc := &fakeService{completeResult: app.CompleteResult{
		User: domain.User{ID: userID, Email: "aluno@utfpr.edu.br"},
	}}
	mux, handler := newTestHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/auth/v1/google/callback?code=code-1&state=state-1", nil)
	req.AddCookie(&http.Cookie{
		Name:  handler.cfg.PendingCookieName,
		Value: encodePending(domain.PendingLogin{Provider: "google", State: "state-1", Nonce: "nonce-1", PKCEVerifier: "verifier-1"}),
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	if got := rec.Header().Get("Location"); got != "/app" {
		t.Fatalf("Location = %q, want /app", got)
	}
	if svc.completeInput.Provider != "google" || svc.completeInput.Code != "code-1" || svc.completeInput.State != "state-1" {
		t.Fatalf("unexpected Complete input: %+v", svc.completeInput)
	}

	cleared := findCookie(t, rec, handler.cfg.PendingCookieName)
	if cleared.MaxAge >= 0 {
		t.Fatalf("pending cookie MaxAge = %d, want negative", cleared.MaxAge)
	}
}

func TestCallbackRedirectsWithDomainError(t *testing.T) {
	svc := &fakeService{completeErr: domain.ErrEmailNotAllowed}
	mux, handler := newTestHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/auth/v1/google/callback?code=code-1&state=state-1", nil)
	req.AddCookie(&http.Cookie{
		Name:  handler.cfg.PendingCookieName,
		Value: encodePending(domain.PendingLogin{Provider: "google", State: "state-1", Nonce: "nonce-1", PKCEVerifier: "verifier-1"}),
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	if got := rec.Header().Get("Location"); got != "/login?error=dominio" {
		t.Fatalf("Location = %q, want /login?error=dominio", got)
	}
}

func TestCallbackRejectsMissingPendingCookie(t *testing.T) {
	svc := &fakeService{}
	mux, _ := newTestHandler(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/v1/google/callback?code=code-1&state=state-1", nil))

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	if got := rec.Header().Get("Location"); got != "/login?error=auth" {
		t.Fatalf("Location = %q, want /login?error=auth", got)
	}
}

func TestMeReturnsAuthenticatedUser(t *testing.T) {
	userID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	svc := &fakeService{user: &domain.User{
		ID:         userID,
		Email:      "aluno@utfpr.edu.br",
		Name:       "Aluno",
		PictureURL: "https://example.test/picture.png",
	}}
	mux, _ := newTestHandler(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/v1/me", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var payload meResponse
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.ID != userID.String() || payload.Email != "aluno@utfpr.edu.br" || payload.Name != "Aluno" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}

func TestMeWithoutSessionReturnsUnauthorized(t *testing.T) {
	svc := &fakeService{currentErr: domain.ErrUnauthorized}
	mux, _ := newTestHandler(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/v1/me", nil))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestMeIncludesSortedRoles(t *testing.T) {
	userID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	svc := &fakeService{
		user:  &domain.User{ID: userID, Email: "professor@utfpr.edu.br", Name: "Professor"},
		roles: []string{"tcc-professor", "professor"},
	}
	mux, _ := newTestHandler(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/v1/me", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var payload meResponse
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.ID != userID.String() || payload.Email != "professor@utfpr.edu.br" || payload.Name != "Professor" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
	want := []string{"professor", "tcc-professor"}
	if len(payload.Roles) != len(want) || payload.Roles[0] != want[0] || payload.Roles[1] != want[1] {
		t.Fatalf("roles = %v; esperava %v", payload.Roles, want)
	}
}

func TestRolesMeReturnsGuestWithoutAuthentication(t *testing.T) {
	svc := &fakeService{}
	mux, _ := newTestHandler(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/v1/roles/me", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var payload rolesResponse
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(payload.Roles) != 1 || payload.Roles[0] != "guest" {
		t.Fatalf("roles = %v; esperava [guest]", payload.Roles)
	}
}

func TestRolesMeReturnsSortedRoles(t *testing.T) {
	svc := &fakeService{roles: []string{"student", "admin"}}
	mux, _ := newTestHandler(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/v1/roles/me", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var payload rolesResponse
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	want := []string{"admin", "student"}
	if len(payload.Roles) != len(want) || payload.Roles[0] != want[0] || payload.Roles[1] != want[1] {
		t.Fatalf("roles = %v; esperava %v", payload.Roles, want)
	}
}

func TestLogoutCallsService(t *testing.T) {
	svc := &fakeService{}
	mux, _ := newTestHandler(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/auth/v1/logout", nil))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if !svc.logoutCalled {
		t.Fatal("Logout must be called")
	}
}

func TestPasswordLoginReturnsAuthenticatedUser(t *testing.T) {
	userID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	svc := &fakeService{passwordUser: &domain.User{
		ID:         userID,
		Email:      "aluno@utfpr.edu.br",
		Name:       "Aluno",
		PictureURL: "https://example.test/picture.png",
	}}
	mux, _ := newTestHandler(svc)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/v1/password/login",
		strings.NewReader(`{"email":" aluno@utfpr.edu.br ","password":"senha-correta"}`))
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	if !svc.passwordCalled {
		t.Fatal("LoginWithPassword must be called")
	}
	if svc.passwordEmail != "aluno@utfpr.edu.br" {
		t.Fatalf("email = %q, want trimmed email", svc.passwordEmail)
	}
	if svc.passwordPassword != "senha-correta" {
		t.Fatalf("password = %q, want original value", svc.passwordPassword)
	}

	var payload meResponse
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.ID != userID.String() || payload.Email != "aluno@utfpr.edu.br" || payload.Name != "Aluno" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}

func TestPasswordLoginRejectsInvalidCredentialsGenerically(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "wrong password", err: domain.ErrInvalidCredentials},
		{name: "unknown email", err: domain.ErrInvalidCredentials},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeService{passwordErr: tc.err}
			mux, _ := newTestHandler(svc)

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/auth/v1/password/login",
				strings.NewReader(`{"email":"fantasma@utfpr.edu.br","password":"errada"}`))
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}

			var payload map[string]string
			if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if payload["error"] != http.StatusText(http.StatusUnauthorized) {
				t.Fatalf("unexpected error body: %+v", payload)
			}
			if strings.Contains(strings.ToLower(payload["error"]), "credential") {
				t.Fatalf("response must not reveal the failure reason: %+v", payload)
			}
		})
	}
}

func TestPasswordLoginRejectsInvalidBody(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "empty body", body: ""},
		{name: "malformed json", body: "{"},
		{name: "missing fields", body: `{}`},
		{name: "blank email", body: `{"email":"   ","password":"senha"}`},
		{name: "blank password", body: `{"email":"aluno@utfpr.edu.br","password":""}`},
		{name: "trailing data", body: `{"email":"aluno@utfpr.edu.br","password":"senha"}extra`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeService{}
			mux, _ := newTestHandler(svc)

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/auth/v1/password/login", strings.NewReader(tc.body))
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			if svc.passwordCalled {
				t.Fatal("LoginWithPassword must not be called for an invalid body")
			}
		})
	}
}

func TestPasswordLoginDoesNotLeakInternalErrors(t *testing.T) {
	svc := &fakeService{passwordErr: errors.New("database exploded")}
	mux, _ := newTestHandler(svc)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/v1/password/login",
		strings.NewReader(`{"email":"aluno@utfpr.edu.br","password":"senha"}`))
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if strings.Contains(rec.Body.String(), "database") {
		t.Fatalf("response leaked internal error: %s", rec.Body.String())
	}
}

func TestPasswordLoginRouteHonorsPasswordEnabled(t *testing.T) {
	handler := NewHandler(&fakeService{}, nil, nil, nil, Config{
		PostLoginURL:    "/app",
		PostErrorURL:    "/login",
		PasswordEnabled: false,
	})
	mux := chi.NewRouter()
	handler.Register(mux)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/v1/password/login",
		strings.NewReader(`{"email":"aluno@utfpr.edu.br","password":"senha"}`))
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestCallbackRejectsProviderErrorQuery(t *testing.T) {
	svc := &fakeService{}
	mux, handler := newTestHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/auth/v1/google/callback?error=access_denied&state=state-1", nil)
	req.AddCookie(&http.Cookie{
		Name:  handler.cfg.PendingCookieName,
		Value: encodePending(domain.PendingLogin{Provider: "google", State: "state-1"}),
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if got := rec.Header().Get("Location"); got != "/login?error=auth" {
		t.Fatalf("Location = %q, want /login?error=auth", got)
	}
	if svc.completeInput.Provider != "" {
		t.Fatal("Complete must not be called when provider returns error")
	}
}

func TestCompleteErrorIsNotLeakedToClient(t *testing.T) {
	svc := &fakeService{completeErr: errors.New("database exploded")}
	mux, handler := newTestHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/auth/v1/google/callback?code=code-1&state=state-1", nil)
	req.AddCookie(&http.Cookie{
		Name:  handler.cfg.PendingCookieName,
		Value: encodePending(domain.PendingLogin{Provider: "google", State: "state-1"}),
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if got := rec.Header().Get("Location"); got != "/login?error=auth" {
		t.Fatalf("Location = %q, want /login?error=auth", got)
	}
}

func TestPendingCookieHonorsConfig(t *testing.T) {
	svc := &fakeService{beginResult: app.BeginResult{
		RedirectURL: "https://accounts.google.com/o/oauth2/auth",
		Pending:     domain.PendingLogin{Provider: "google", State: "state-1"},
	}}
	handler := NewHandler(svc, nil, nil, nil, Config{
		CookieSecure:   true,
		CookieSameSite: http.SameSiteStrictMode,
		PendingTTL:     time.Hour,
		PostLoginURL:   "/app",
		PostErrorURL:   "/login",
	})

	rec := httptest.NewRecorder()
	handler.login(rec, httptest.NewRequest(http.MethodGet, "/auth/v1/google/login", nil))

	cookie := findCookie(t, rec, handler.cfg.PendingCookieName)
	if !cookie.Secure {
		t.Fatal("pending cookie must be Secure when configured")
	}
	if cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("SameSite = %v, want Strict", cookie.SameSite)
	}
	if cookie.MaxAge != 3600 {
		t.Fatalf("MaxAge = %d, want 3600", cookie.MaxAge)
	}
}

func findCookie(t *testing.T, rec *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("cookie %q not found", name)
	return nil
}
