package session

import (
	"context"
	"net/http"
	"time"

	"github.com/alexedwards/scs/pgxstore"
	"github.com/alexedwards/scs/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

const sessionUserIDKey = "auth.user_id"

type SCSConfig struct {
	Lifetime       time.Duration
	IdleTimeout    time.Duration
	CookieName     string
	CookieSecure   bool
	CookieSameSite http.SameSite
}

// SCS implementa domain.SessionManager com scs + pgxstore.
// Os dados da sessão ficam na tabela `auth.sessions` no Postgres; o cookie carrega
// apenas o token (hasheado antes de ir para o banco).
type SCS struct {
	manager *scs.SessionManager
	store   *pgxstore.PostgresStore
}

func NewSCS(pool *pgxpool.Pool, cfg SCSConfig) *SCS {
	if cfg.Lifetime <= 0 {
		cfg.Lifetime = 8 * time.Hour
	}
	if cfg.IdleTimeout <= 0 {
		cfg.IdleTimeout = cfg.Lifetime
	}
	if cfg.CookieName == "" {
		cfg.CookieName = "bussola_session"
	}
	if cfg.CookieSameSite == 0 {
		cfg.CookieSameSite = http.SameSiteLaxMode
	}

	store := pgxstore.NewWithConfig(pool, pgxstore.Config{
		TableName:       "auth.sessions",
		CleanUpInterval: 5 * time.Minute,
	})

	manager := scs.New()
	manager.Store = store
	manager.Lifetime = cfg.Lifetime
	manager.IdleTimeout = cfg.IdleTimeout
	manager.HashTokenInStore = true
	manager.Cookie.Name = cfg.CookieName
	manager.Cookie.HttpOnly = true
	manager.Cookie.Secure = cfg.CookieSecure
	manager.Cookie.SameSite = cfg.CookieSameSite
	manager.Cookie.Path = "/"
	// Sessão de navegador (sem Expires/Max-Age). "Lembrar de mim" fica para
	// a fase de remember-me, com opt-in explícito.
	manager.Cookie.Persist = false

	return &SCS{manager: manager, store: store}
}

// LoadAndSave é o middleware que carrega a sessão no context da requisição e
// persiste/renova o cookie na resposta. Deve envolver o mux inteiro.
func (s *SCS) LoadAndSave(next http.Handler) http.Handler {
	return s.manager.LoadAndSave(next)
}

func (s *SCS) Login(ctx context.Context, userID uuid.UUID) error {
	// Anti-fixation: troca o token ao autenticar.
	if err := s.manager.RenewToken(ctx); err != nil {
		return err
	}
	s.manager.Put(ctx, sessionUserIDKey, userID.String())
	return nil
}

func (s *SCS) UserID(ctx context.Context) (uuid.UUID, error) {
	raw := s.manager.GetString(ctx, sessionUserIDKey)
	if raw == "" {
		return uuid.Nil, domain.ErrUnauthorized
	}

	userID, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, domain.ErrUnauthorized
	}
	return userID, nil
}

func (s *SCS) Logout(ctx context.Context) error {
	return s.manager.Destroy(ctx)
}

// Close para o goroutine de limpeza de sessões expiradas do pgxstore.
func (s *SCS) Close() {
	if s.store != nil {
		s.store.StopCleanup()
	}
}
