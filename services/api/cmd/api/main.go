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
	"br.edu.utfpr.bussola/api/internal/auth/hash"
	"br.edu.utfpr.bussola/api/internal/auth/rbac"
	"br.edu.utfpr.bussola/api/internal/auth/session"
	"br.edu.utfpr.bussola/api/internal/auth/store"
	"br.edu.utfpr.bussola/api/internal/graphwriter"
	"br.edu.utfpr.bussola/api/internal/lattes"
	"br.edu.utfpr.bussola/api/internal/reconcile"
	"br.edu.utfpr.bussola/api/internal/registry"
	regconsumer "br.edu.utfpr.bussola/api/internal/registry/consumer"
	regstore "br.edu.utfpr.bussola/api/internal/registry/store"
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

	passwordEnabled := envBool("AUTH_PASSWORD_ENABLED", true)
	passwordHasher, err := passwordHasherFromEnv()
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

	authStore := store.NewPostgres(pool)

	// A fundação RBAC reutiliza o pool existente. NewEnforcer carrega as
	// policies do Postgres e falha o boot se a tabela/modelo não estiverem
	// utilizáveis.
	rbacEnforcer, err := rbac.NewEnforcer(ctx, pool)
	if err != nil {
		return fmt.Errorf("auth: inicializar RBAC: %w", err)
	}

	// Bootstrap do primeiro admin. A variável só concede `admin` para e-mails
	// já presentes em `users`; usuários ausentes são registrados no log e não
	// criados. Falhas aqui não derrubam o boot.
	adminEmails := auth.ParseAdminEmails(env("AUTH_ADMIN_EMAILS", ""))
	if len(adminEmails) > 0 {
		if err := auth.BootstrapAdmins(ctx, auth.AdminBootstrapConfig{
			Users:               authStore,
			Authorizer:          rbacEnforcer,
			AllowedEmailDomains: []string{allowedEmailDomain},
			Emails:              adminEmails,
			Logger:              log.Default(),
		}); err != nil {
			log.Printf("auth: bootstrap admin: %v", err)
		}
	}

	authModule, err := auth.New(ctx, auth.Config{
		BaseURL:              baseURL,
		CookieSecure:         cookieSecure,
		PostLoginURL:         "/",
		PostErrorURL:         "/login",
		AllowedEmailDomains:  []string{allowedEmailDomain},
		RequireVerifiedEmail: true,
		PasswordEnabled:      passwordEnabled,
		PasswordHasher:       passwordHasher,
		ApiKeys:              authStore,
		Authorizer:           rbacEnforcer,
		Providers: []auth.ProviderConfig{{
			Name:         "google",
			Issuer:       "https://accounts.google.com",
			ClientID:     clientID,
			ClientSecret: clientSecret,
		}},
	}, authStore, sessions)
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

	reconcileModule, err := reconcile.New(pool)
	if err != nil {
		return err
	}
	reconcileModule.Register(mux, authModule.RequireRole(rbac.RoleAdmin))

	// Consumidores do graph-writer: consomem as filas
	// bussola.<module>.<aggregate_type> via RabbitMQ e aplicam os eventos no
	// grafo do Fuseki. O consumo é sequencial com reconexão automática; falhas
	// de boot aqui derrubam o processo como nos demais módulos.
	gwCfg, err := graphwriter.ConfigFromEnv()
	if err != nil {
		return err
	}
	gwClient, err := graphwriter.NewFusekiClient(graphwriter.FusekiConfig{
		UpdateURL: gwCfg.FusekiUpdateURL,
		Username:  gwCfg.FusekiUsername,
		Password:  gwCfg.FusekiPassword,
		Timeout:   gwCfg.FusekiTimeout,
	})
	if err != nil {
		return err
	}
	gwConsumer := graphwriter.NewConsumer(
		graphwriter.NewSPARQLTranslator(),
		gwClient,
		nil,
		log.Default(),
		graphwriter.ConsumerConfig{
			URL:         gwCfg.RabbitMQURL,
			Queues:      gwCfg.Queues,
			Prefetch:    gwCfg.Prefetch,
			MaxAttempts: gwCfg.MaxAttempts,
			Graph:       gwCfg.Graph,
		},
	)
	gwCtx, gwCancel := context.WithCancel(ctx)
	defer gwCancel()
	go func() {
		_ = gwConsumer.Run(gwCtx)
	}()
	log.Printf(
		"graph-writer: consumidores ativos (filas=%v, prefetch=%d, max_attempts=%d, grafo=%s)",
		gwCfg.Queues, gwCfg.Prefetch, gwCfg.MaxAttempts, gwCfg.Graph,
	)

	// Réplica local do catálogo do `lattes`: consome a fila
	// bussola.registry.lattes.knowledge_area e grava em `knowledge_area`.
	// Usa o mesmo RABBITMQ_URL do graph-writer (guest no dev tem acesso total;
	// em prod use credencial com leitura na fila). Desligável via
	// REGISTRY_KNOWLEDGE_AREA_ENABLED=false.
	if envBool("REGISTRY_KNOWLEDGE_AREA_ENABLED", true) {
		kaConsumer := regconsumer.NewConsumer(
			regstore.NewPostgres(pool, nil),
			log.Default(),
			regconsumer.Config{
				URL:   gwCfg.RabbitMQURL,
				Queue: env("REGISTRY_KNOWLEDGE_AREA_QUEUE", regconsumer.DefaultQueue),
			},
		)
		kaCtx, kaCancel := context.WithCancel(ctx)
		defer kaCancel()
		go func() {
			_ = kaConsumer.Run(kaCtx)
		}()
		log.Printf("registry: consumer knowledge_area ativo (fila=%s)", env("REGISTRY_KNOWLEDGE_AREA_QUEUE", regconsumer.DefaultQueue))
	}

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

// passwordHasherFromEnv monta o Argon2id com os parâmetros de custo
// configuráveis. Os defaults são os recomendados pela OWASP e batem com o
// provisionamento administrativo (`cmd/auth-passwd`).
func passwordHasherFromEnv() (*hash.Argon2id, error) {
	memory, err := uint32Env("AUTH_PASSWORD_ARGON2_MEMORY", hash.DefaultMemoryKiB)
	if err != nil {
		return nil, err
	}
	iterations, err := uint32Env("AUTH_PASSWORD_ARGON2_TIME", hash.DefaultIterations)
	if err != nil {
		return nil, err
	}
	parallelism, err := uint8Env("AUTH_PASSWORD_ARGON2_THREADS", hash.DefaultParallelism)
	if err != nil {
		return nil, err
	}
	return hash.NewArgon2id(hash.Config{
		Memory:      memory,
		Iterations:  iterations,
		Parallelism: parallelism,
	})
}

func uint32Env(key string, fallback uint32) (uint32, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.ParseUint(raw, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%s inválido: %w", key, err)
	}
	if value == 0 {
		return 0, fmt.Errorf("%s deve ser maior que zero", key)
	}
	return uint32(value), nil
}

func uint8Env(key string, fallback uint8) (uint8, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.ParseUint(raw, 10, 8)
	if err != nil {
		return 0, fmt.Errorf("%s inválido: %w", key, err)
	}
	if value == 0 {
		return 0, fmt.Errorf("%s deve ser maior que zero", key)
	}
	return uint8(value), nil
}
