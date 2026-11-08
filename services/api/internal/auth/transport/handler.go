package transport

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/app"
	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

const (
	defaultPendingCookie = "bussola_oauth"
	defaultPendingTTL    = 5 * time.Minute

	// maxPasswordLoginBody limita o corpo do login local. E-mail e senha são
	// pequenos; o limite evita consumir memória com payloads arbitrários.
	maxPasswordLoginBody = 1 << 20

	// maxApiKeyBody limita o corpo da criação de API Key (nome, descrição e
	// expiração), que é ainda menor que o do login.
	maxApiKeyBody = 1 << 16
)

type Service interface {
	Begin(provider string) (app.BeginResult, error)
	Complete(ctx context.Context, in app.CompleteInput) (app.CompleteResult, error)
	CurrentUser(ctx context.Context) (*domain.User, error)
	LoginWithPassword(ctx context.Context, email, password string) (domain.User, error)
	Logout(ctx context.Context) error
}

type Config struct {
	PendingCookieName string
	CookieSecure      bool
	CookieSameSite    http.SameSite
	PendingTTL        time.Duration
	PostLoginURL      string
	PostErrorURL      string
	PasswordEnabled   bool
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
	svc  Service
	keys ApiKeyService
	cfg  Config
}

func NewHandler(svc Service, keys ApiKeyService, cfg Config) *Handler {
	return &Handler{svc: svc, keys: keys, cfg: cfg.withDefaults()}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /auth/{provider}/login", h.login)
	mux.HandleFunc("GET /auth/{provider}/callback", h.callback)
	mux.Handle("GET /auth/me", h.authenticate(http.HandlerFunc(h.me)))
	mux.HandleFunc("POST /auth/logout", h.logout)
	if h.cfg.PasswordEnabled {
		mux.HandleFunc("POST /auth/password/login", h.passwordLogin)
	}
	if h.keys != nil {
		mux.Handle("POST /auth/admin/api-key", h.authenticate(http.HandlerFunc(h.createApiKey)))
		mux.Handle("GET /auth/admin/api-key", h.authenticate(http.HandlerFunc(h.listApiKeys)))
		mux.Handle("DELETE /auth/admin/api-key/{id}", h.authenticate(http.HandlerFunc(h.revokeApiKey)))
	}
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

	h.writeJSON(w, http.StatusOK, newMeResponse(user))
}

// passwordLogin autentica contas locais provisionadas por administrador. O
// sucesso devolve 200 com o mesmo corpo mínimo de /auth/me, evitando uma
// segunda requisição para descobrir quem entrou. Qualquer falha de credencial
// vira 401 genérico, sem distinguir e-mail inexistente de senha incorreta.
func (h *Handler) passwordLogin(w http.ResponseWriter, r *http.Request) {
	h.noStore(w)

	var in passwordLoginRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPasswordLoginBody))
	if err := dec.Decode(&in); err != nil {
		h.writeError(w, http.StatusBadRequest)
		return
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		h.writeError(w, http.StatusBadRequest)
		return
	}

	email := strings.TrimSpace(in.Email)
	if email == "" || in.Password == "" {
		h.writeError(w, http.StatusBadRequest)
		return
	}

	user, err := h.svc.LoginWithPassword(r.Context(), email, in.Password)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidCredentials) {
			h.writeError(w, http.StatusUnauthorized)
			return
		}
		h.writeError(w, http.StatusInternalServerError)
		return
	}

	h.writeJSON(w, http.StatusOK, newMeResponse(&user))
}

// createApiKey emite uma key para o usuário autenticado (somente contas locais
// de e-mail/senha). O segredo em claro aparece apenas nesta resposta; o banco
// guarda somente o hash.
func (h *Handler) createApiKey(w http.ResponseWriter, r *http.Request) {
	h.noStore(w)

	if h.keys == nil {
		http.NotFound(w, r)
		return
	}
	user, ok := domain.UserFromContext(r.Context())
	if !ok {
		h.writeError(w, http.StatusUnauthorized)
		return
	}

	var in apiKeyCreateRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxApiKeyBody))
	if err := dec.Decode(&in); err != nil {
		h.writeError(w, http.StatusBadRequest)
		return
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		h.writeError(w, http.StatusBadRequest)
		return
	}

	created, err := h.keys.Create(r.Context(), user, domain.ApiKeyCreate{
		Name:        in.Name,
		Description: in.Description,
		ExpiresAt:   in.ExpiresAt,
	})
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrForbidden):
			h.writeError(w, http.StatusForbidden)
		case errors.Is(err, domain.ErrUnauthorized):
			h.writeError(w, http.StatusUnauthorized)
		case errors.Is(err, domain.ErrInvalidInput):
			h.writeError(w, http.StatusBadRequest)
		default:
			h.writeError(w, http.StatusInternalServerError)
		}
		return
	}

	h.writeJSON(w, http.StatusCreated, newApiKeyCreatedResponse(created))
}

// listApiKeys lista as keys do usuário autenticado. Hash e segredo nunca são
// serializados: a resposta usa domain.ApiKey, que não os carrega.
func (h *Handler) listApiKeys(w http.ResponseWriter, r *http.Request) {
	h.noStore(w)

	if h.keys == nil {
		http.NotFound(w, r)
		return
	}
	user, ok := domain.UserFromContext(r.Context())
	if !ok {
		h.writeError(w, http.StatusUnauthorized)
		return
	}

	keys, err := h.keys.List(r.Context(), user)
	if err != nil {
		if errors.Is(err, domain.ErrUnauthorized) {
			h.writeError(w, http.StatusUnauthorized)
			return
		}
		h.writeError(w, http.StatusInternalServerError)
		return
	}

	h.writeJSON(w, http.StatusOK, apiKeyListResponse{ApiKeys: newApiKeyResponses(keys)})
}

// revokeApiKey faz o soft-delete (revoked_at) de uma key do próprio usuário.
// Key inexistente ou de outro dono retorna 404 genérico.
func (h *Handler) revokeApiKey(w http.ResponseWriter, r *http.Request) {
	h.noStore(w)

	if h.keys == nil {
		http.NotFound(w, r)
		return
	}
	user, ok := domain.UserFromContext(r.Context())
	if !ok {
		h.writeError(w, http.StatusUnauthorized)
		return
	}

	keyID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		h.writeError(w, http.StatusBadRequest)
		return
	}

	if err := h.keys.Revoke(r.Context(), user, keyID); err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			h.writeError(w, http.StatusNotFound)
		case errors.Is(err, domain.ErrUnauthorized):
			h.writeError(w, http.StatusUnauthorized)
		default:
			h.writeError(w, http.StatusInternalServerError)
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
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

type passwordLoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type meResponse struct {
	ID         string `json:"id"`
	Email      string `json:"email"`
	Name       string `json:"name"`
	PictureURL string `json:"picture_url,omitempty"`
}

func newMeResponse(user *domain.User) meResponse {
	return meResponse{
		ID:         user.ID.String(),
		Email:      user.Email,
		Name:       user.Name,
		PictureURL: user.PictureURL,
	}
}

type apiKeyCreateRequest struct {
	Name        string     `json:"name"`
	Description *string    `json:"description"`
	ExpiresAt   *time.Time `json:"expires_at"`
}

type apiKeyResponse struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description *string    `json:"description"`
	TokenPrefix string     `json:"token_prefix"`
	ExpiresAt   *time.Time `json:"expires_at"`
	RevokedAt   *time.Time `json:"revoked_at"`
	CreatedAt   time.Time  `json:"created_at"`
	LastUsedAt  *time.Time `json:"last_used_at"`
}

// apiKeyCreatedResponse é a única resposta que carrega o segredo (Token). Ele
// não é reapresentado em listagens.
type apiKeyCreatedResponse struct {
	apiKeyResponse
	Token string `json:"token"`
}

type apiKeyListResponse struct {
	ApiKeys []apiKeyResponse `json:"api_keys"`
}

func newApiKeyResponse(key *domain.ApiKey) apiKeyResponse {
	return apiKeyResponse{
		ID:          key.ID.String(),
		Name:        key.Name,
		Description: key.Description,
		TokenPrefix: key.TokenPrefix,
		ExpiresAt:   key.ExpiresAt,
		RevokedAt:   key.RevokedAt,
		CreatedAt:   key.CreatedAt,
		LastUsedAt:  key.LastUsedAt,
	}
}

func newApiKeyResponses(keys []domain.ApiKey) []apiKeyResponse {
	responses := make([]apiKeyResponse, 0, len(keys))
	for i := range keys {
		responses = append(responses, newApiKeyResponse(&keys[i]))
	}
	return responses
}

func newApiKeyCreatedResponse(created *domain.ApiKeyCreated) apiKeyCreatedResponse {
	return apiKeyCreatedResponse{
		apiKeyResponse: newApiKeyResponse(&created.ApiKey),
		Token:          created.Token,
	}
}
