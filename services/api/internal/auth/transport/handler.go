package transport

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"br.edu.utfpr.bussola/api/internal/auth/app"
	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

const (
	defaultPendingCookie = "bussola_oauth"
	defaultPendingTTL    = 5 * time.Minute
)

type Service interface {
	Begin(provider string) (app.BeginResult, error)
	Complete(ctx context.Context, in app.CompleteInput) (app.CompleteResult, error)
	CurrentUser(ctx context.Context) (*domain.User, error)
	Logout(ctx context.Context) error
}

type Config struct {
	PendingCookieName string
	CookieSecure      bool
	CookieSameSite    http.SameSite
	PendingTTL        time.Duration
	PostLoginURL      string
	PostErrorURL      string
}

func (c Config) withDefaults() Config {
	if c.PendingCookieName == "" {
		c.PendingCookieName = defaultPendingCookie
	}
	if c.PendingTTL <= 0 {
		c.PendingTTL = defaultPendingTTL
	}
	if c.PostLoginURL == "" {
		c.PostLoginURL = "/"
	}
	if c.PostErrorURL == "" {
		c.PostErrorURL = "/login"
	}
	if c.CookieSameSite == 0 {
		c.CookieSameSite = http.SameSiteLaxMode
	}
	return c
}

type Handler struct {
	svc Service
	cfg Config
}

func NewHandler(svc Service, cfg Config) *Handler {
	return &Handler{svc: svc, cfg: cfg.withDefaults()}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /auth/{provider}/login", h.login)
	mux.HandleFunc("GET /auth/{provider}/callback", h.callback)
	mux.HandleFunc("GET /auth/me", h.me)
	mux.HandleFunc("POST /auth/logout", h.logout)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	h.noStore(w)

	result, err := h.svc.Begin(r.PathValue("provider"))
	if err != nil {
		if errors.Is(err, domain.ErrUnknownProvider) {
			http.NotFound(w, r)
			return
		}
		h.redirectError(w, r, err)
		return
	}

	h.setPendingCookie(w, result.Pending)
	http.Redirect(w, r, result.RedirectURL, http.StatusFound)
}

func (h *Handler) callback(w http.ResponseWriter, r *http.Request) {
	h.noStore(w)

	pending, err := h.pendingFromRequest(r)
	if err != nil {
		h.redirectError(w, r, domain.ErrInvalidState)
		return
	}
	h.clearPendingCookie(w)

	query := r.URL.Query()
	if query.Get("error") != "" {
		h.redirectError(w, r, domain.ErrInvalidState)
		return
	}

	if _, err := h.svc.Complete(r.Context(), app.CompleteInput{
		Provider: r.PathValue("provider"),
		Code:     query.Get("code"),
		State:    query.Get("state"),
		Pending:  pending,
	}); err != nil {
		h.redirectError(w, r, err)
		return
	}

	// O cookie de sessão é escrito pelo middleware scs.LoadAndSave.
	http.Redirect(w, r, h.cfg.PostLoginURL, http.StatusFound)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	h.noStore(w)

	user, err := h.svc.CurrentUser(r.Context())
	if err != nil {
		if errors.Is(err, domain.ErrUnauthorized) {
			h.writeError(w, http.StatusUnauthorized)
			return
		}
		h.writeError(w, http.StatusInternalServerError)
		return
	}

	h.writeJSON(w, http.StatusOK, meResponse{
		ID:         user.ID.String(),
		Email:      user.Email,
		Name:       user.Name,
		PictureURL: user.PictureURL,
	})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	h.noStore(w)

	// scs.Destroy invalida a sessão no Postgres e o middleware expira o cookie.
	_ = h.svc.Logout(r.Context())
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) pendingFromRequest(r *http.Request) (domain.PendingLogin, error) {
	cookie, err := r.Cookie(h.cfg.PendingCookieName)
	if err != nil {
		return domain.PendingLogin{}, err
	}
	return decodePending(cookie.Value)
}

func (h *Handler) setPendingCookie(w http.ResponseWriter, pending domain.PendingLogin) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.cfg.PendingCookieName,
		Value:    encodePending(pending),
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cfg.CookieSecure,
		SameSite: h.cfg.CookieSameSite,
		MaxAge:   int(h.cfg.PendingTTL.Seconds()),
	})
}

func (h *Handler) clearPendingCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.cfg.PendingCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cfg.CookieSecure,
		SameSite: h.cfg.CookieSameSite,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
	})
}

func (h *Handler) redirectError(w http.ResponseWriter, r *http.Request, err error) {
	code := "auth"
	if errors.Is(err, domain.ErrEmailNotAllowed) || errors.Is(err, domain.ErrEmailNotVerified) {
		code = "dominio"
	}

	target := h.cfg.PostErrorURL
	if parsed, parseErr := url.Parse(target); parseErr == nil {
		query := parsed.Query()
		query.Set("error", code)
		parsed.RawQuery = query.Encode()
		target = parsed.String()
	}
	http.Redirect(w, r, target, http.StatusFound)
}

func (h *Handler) noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (h *Handler) writeError(w http.ResponseWriter, status int) {
	h.writeJSON(w, status, map[string]string{"error": http.StatusText(status)})
}

func encodePending(p domain.PendingLogin) string {
	raw := strings.Join([]string{p.Provider, p.State, p.Nonce, p.PKCEVerifier}, "|")
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodePending(value string) (domain.PendingLogin, error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return domain.PendingLogin{}, err
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 4 || parts[0] == "" || parts[1] == "" {
		return domain.PendingLogin{}, domain.ErrInvalidState
	}
	return domain.PendingLogin{
		Provider:     parts[0],
		State:        parts[1],
		Nonce:        parts[2],
		PKCEVerifier: parts[3],
	}, nil
}

type meResponse struct {
	ID         string `json:"id"`
	Email      string `json:"email"`
	Name       string `json:"name"`
	PictureURL string `json:"picture_url,omitempty"`
}
