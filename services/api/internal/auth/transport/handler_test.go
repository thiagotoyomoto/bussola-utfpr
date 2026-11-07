package transport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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
}

func (f *fakeService) Begin(string) (app.BeginResult, error) {
	return f.beginResult, f.beginErr
}

func (f *fakeService) Complete(_ context.Context, in app.CompleteInput) (app.CompleteResult, error) {
	f.completeInput = in
	return f.completeResult, f.completeErr
}

func (f *fakeService) CurrentUser(_ context.Context) (*domain.User, error) {
	return f.user, f.currentErr
}

func (f *fakeService) Logout(_ context.Context) error {
	f.logoutCalled = true
	return f.logoutErr
}

func newTestHandler(svc Service) (*http.ServeMux, *Handler) {
	handler := NewHandler(svc, Config{
		PostLoginURL: "/app",
		PostErrorURL: "/login",
	})
	mux := http.NewServeMux()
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
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/google/login", nil))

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
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/github/login", nil))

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

	req := httptest.NewRequest(http.MethodGet, "/auth/google/callback?code=code-1&state=state-1", nil)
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

	req := httptest.NewRequest(http.MethodGet, "/auth/google/callback?code=code-1&state=state-1", nil)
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
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/google/callback?code=code-1&state=state-1", nil))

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
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/me", nil))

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
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/me", nil))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestLogoutCallsService(t *testing.T) {
	svc := &fakeService{}
	mux, _ := newTestHandler(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/auth/logout", nil))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if !svc.logoutCalled {
		t.Fatal("Logout must be called")
	}
}

func TestCallbackRejectsProviderErrorQuery(t *testing.T) {
	svc := &fakeService{}
	mux, handler := newTestHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/auth/google/callback?error=access_denied&state=state-1", nil)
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

	req := httptest.NewRequest(http.MethodGet, "/auth/google/callback?code=code-1&state=state-1", nil)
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
	handler := NewHandler(svc, Config{
		CookieSecure:   true,
		CookieSameSite: http.SameSiteStrictMode,
		PendingTTL:     time.Hour,
		PostLoginURL:   "/app",
		PostErrorURL:   "/login",
	})

	rec := httptest.NewRecorder()
	handler.login(rec, httptest.NewRequest(http.MethodGet, "/auth/google/login", nil))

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
