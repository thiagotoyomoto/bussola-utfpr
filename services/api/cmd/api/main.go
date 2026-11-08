package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/auth"
	"br.edu.utfpr.bussola/api/internal/auth/session"
	"br.edu.utfpr.bussola/api/internal/auth/store"
	"br.edu.utfpr.bussola/api/internal/lattes"
	"br.edu.utfpr.bussola/api/internal/registry"
	"br.edu.utfpr.bussola/api/internal/search"
)

const allowedEmailDomain = "utfpr.edu.br"

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx := context.Background()

	dsn := databaseURL()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return err
	}

	clientID := strings.TrimSpace(os.Getenv("AUTH_PROVIDER_GOOGLE_CLIENT_ID"))
	clientSecret := strings.TrimSpace(os.Getenv("AUTH_PROVIDER_GOOGLE_CLIENT_SECRET"))
	if clientID == "" || clientSecret == "" {
		return errors.New("AUTH_PROVIDER_GOOGLE_CLIENT_ID e AUTH_PROVIDER_GOOGLE_CLIENT_SECRET são obrigatórios")
	}

	sessionTTL, err := durationEnv("AUTH_SESSION_TTL", 8*time.Hour)
	if err != nil {
		return err
	}
	sessionIdle, err := durationEnv("AUTH_SESSION_IDLE_TIMEOUT", sessionTTL)
	if err != nil {
		return err
	}

	baseURL, err := appBaseURL()
	if err != nil {
		return err
	}

	cookieSecure := envBool("AUTH_SESSION_COOKIE_SECURE", false)
	sessions := session.NewSCS(pool, session.SCSConfig{
		Lifetime:     sessionTTL,
		IdleTimeout:  sessionIdle,
		CookieName:   env("AUTH_SESSION_COOKIE_NAME", "bussola_session"),
		CookieSecure: cookieSecure,
	})
	defer sessions.Close()

	authModule, err := auth.New(ctx, auth.Config{
		BaseURL:              baseURL,
		CookieSecure:         cookieSecure,
		PostLoginURL:         "/",
		PostErrorURL:         "/login",
		AllowedEmailDomains:  []string{allowedEmailDomain},
		RequireVerifiedEmail: true,
		Providers: []auth.ProviderConfig{{
			Name:         "google",
			Issuer:       "https://accounts.google.com",
			ClientID:     clientID,
			ClientSecret: clientSecret,
		}},
	}, store.NewPostgres(pool), sessions)
	if err != nil {
		return err
	}

	mux := http.NewServeMux()
	authModule.Register(mux)

	registryModule, err := registry.New(pool)
	if err != nil {
		return err
	}
	registryModule.Register(mux)

	lattesConfig, err := lattes.ConfigFromEnv()
	if err != nil {
		return err
	}
	lattesModule, err := lattes.New(pool, lattesConfig)
	if err != nil {
		return err
	}
	if lattesConfig.Enabled {
		if err := lattesModule.Start(ctx); err != nil {
			return err
		}
		defer func() {
			stopCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			_ = lattesModule.Stop(stopCtx)
		}()
		log.Printf(
			"lattes: worker ativo (intervalo=%s, lease=%s)",
			lattesConfig.PollInterval,
			lattesConfig.LeaseDuration,
		)
	}

	searchConfig, err := search.ConfigFromEnv()
	if err != nil {
		return err
	}
	searchModule, err := search.New(searchConfig)
	if err != nil {
		return err
	}
	searchModule.Register(mux)

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	addr := ":" + env("HTTP_PORT", "8080")
	log.Printf("auth: listening on %s (base_url=%s)", addr, baseURL)
	return http.ListenAndServe(addr, sessions.LoadAndSave(mux))
}

func appBaseURL() (string, error) {
	schema := strings.ToLower(env("HTTP_SCHEMA", "http"))
	if schema != "http" && schema != "https" {
		return "", fmt.Errorf("HTTP_SCHEMA deve ser http ou https")
	}

	prefix := env("HTTP_PREFIX", "")
	if prefix != "" && !strings.HasPrefix(prefix, "/") {
		return "", errors.New("HTTP_PREFIX deve começar com '/'")
	}

	return schema + "://" + env("HTTP_DOMAIN", "localhost") + ":" + env("HTTP_PORT", "8080") + prefix, nil
}

func databaseURL() string {
	u := &url.URL{
		Scheme: "postgres",
		User: url.UserPassword(
			env("DATABASE_DEFAULT_USERNAME", "postgres"),
			env("DATABASE_DEFAULT_PASSWORD", "postgres"),
		),
		Host: net.JoinHostPort(
			env("DATABASE_DEFAULT_HOST", "localhost"),
			env("DATABASE_DEFAULT_PORT", "5432"),
		),
		Path: "/" + env("DATABASE_DEFAULT_DATABASE", "postgres"),
	}

	query := u.Query()
	query.Set("sslmode", "disable")
	u.RawQuery = query.Encode()
	return u.String()
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return value
}

func durationEnv(key string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s inválido: %w", key, err)
	}
	if value <= 0 {
		return 0, fmt.Errorf("%s deve ser maior que zero", key)
	}
	return value, nil
}
