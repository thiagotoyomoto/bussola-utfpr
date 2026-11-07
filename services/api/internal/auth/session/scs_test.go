package session

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

func TestSCSLoginUserIDLogout(t *testing.T) {
	sessions := &SCS{manager: scs.New()}
	sessions.manager.Lifetime = time.Hour
	sessions.manager.IdleTimeout = time.Hour
	sessions.manager.Cookie.Name = "test_session"

	userID := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	var (
		loginErr   error
		currentID  uuid.UUID
		currentErr error
		logoutErr  error
	)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		loginErr = sessions.Login(r.Context(), userID)
	})
	mux.HandleFunc("GET /me", func(w http.ResponseWriter, r *http.Request) {
		currentID, currentErr = sessions.UserID(r.Context())
	})
	mux.HandleFunc("POST /logout", func(w http.ResponseWriter, r *http.Request) {
		logoutErr = sessions.Logout(r.Context())
	})
	handler := sessions.LoadAndSave(mux)

	// Login cria a sessão e o middleware escreve o cookie.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/login", nil))
	if loginErr != nil {
		t.Fatalf("Login() error = %v", loginErr)
	}
	cookie := sessionCookie(t, rec, sessions.manager.Cookie.Name)

	// A requisição seguinte com o cookie resolve o usuário.
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.AddCookie(cookie)
	handler.ServeHTTP(rec, req)
	if currentErr != nil {
		t.Fatalf("UserID() error = %v", currentErr)
	}
	if currentID != userID {
		t.Fatalf("UserID() = %s, want %s", currentID, userID)
	}

	// Logout invalida a sessão no store.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/logout", nil)
	req.AddCookie(cookie)
	handler.ServeHTTP(rec, req)
	if logoutErr != nil {
		t.Fatalf("Logout() error = %v", logoutErr)
	}

	// O cookie antigo não autentica mais.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/me", nil)
	req.AddCookie(cookie)
	handler.ServeHTTP(rec, req)
	if !errors.Is(currentErr, domain.ErrUnauthorized) {
		t.Fatalf("UserID() after logout error = %v, want ErrUnauthorized", currentErr)
	}
}

func TestSCSUserIDWithoutSessionIsUnauthorized(t *testing.T) {
	sessions := &SCS{manager: scs.New()}
	sessions.manager.Cookie.Name = "test_session"

	var currentErr error
	handler := sessions.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, currentErr = sessions.UserID(r.Context())
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if !errors.Is(currentErr, domain.ErrUnauthorized) {
		t.Fatalf("UserID() error = %v, want ErrUnauthorized", currentErr)
	}
}

func TestSCSLoginRenewsToken(t *testing.T) {
	sessions := &SCS{manager: scs.New()}
	sessions.manager.Cookie.Name = "test_session"
	userID := uuid.New()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /init", func(w http.ResponseWriter, r *http.Request) {
		sessions.manager.Put(r.Context(), "initialized", true)
	})
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		if err := sessions.Login(r.Context(), userID); err != nil {
			t.Fatalf("Login() error = %v", err)
		}
	})
	handler := sessions.LoadAndSave(mux)

	// Primeira requisição cria a sessão e devolve o token original.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/init", nil))
	first := sessionCookie(t, rec, sessions.manager.Cookie.Name)

	// Login em cima de uma sessão existente troca o token (anti-fixation).
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	req.AddCookie(first)
	handler.ServeHTTP(rec, req)
	second := sessionCookie(t, rec, sessions.manager.Cookie.Name)

	if first.Value == second.Value {
		t.Fatal("Login must renew the session token to prevent fixation")
	}
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == name && cookie.Value != "" {
			return cookie
		}
	}
	t.Fatalf("cookie %q not found", name)
	return nil
}
