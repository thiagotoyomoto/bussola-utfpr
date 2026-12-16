package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/auth"
	"br.edu.utfpr.bussola/api/internal/auth/rbac"
	"br.edu.utfpr.bussola/api/internal/auth/session"
	"br.edu.utfpr.bussola/api/internal/auth/store"
	"br.edu.utfpr.bussola/api/internal/contracts"
	"br.edu.utfpr.bussola/api/internal/graphwriter"
	"br.edu.utfpr.bussola/api/internal/httpapi"
	"br.edu.utfpr.bussola/api/internal/lattes"
	"br.edu.utfpr.bussola/api/internal/reconcile"
	"br.edu.utfpr.bussola/api/internal/registry"
	regconsumer "br.edu.utfpr.bussola/api/internal/registry/consumer"
	regstore "br.edu.utfpr.bussola/api/internal/registry/store"
	"br.edu.utfpr.bussola/api/internal/search"
	"br.edu.utfpr.bussola/api/internal/shared/id"
)

const allowedEmailDomain = "utfpr.edu.br"

var allowedEmailDomains = []string{allowedEmailDomain, auth.DefaultUsersEmailDomain}

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

// run despacha os subcomandos do binário único da API:
//
//	api serve                  sobe o HTTP + consumidores (default sem argumentos)
//	api backfill [flags]       hidrata um grafo a partir do Postgres e encerra
//	api reconcile [flags]      compara Postgres × grafo e encerra (ou repete com --reconcile-interval)
//
// Por compatibilidade com o antigo binário cmd/graph-writer, as formas
// `api --backfill ...` e `api --reconcile ...` continuam aceitas.
func run(args []string) error {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "serve":
			if len(args) > 1 {
				return errors.New("api: serve não aceita argumentos")
			}
			return runServe()
		case "backfill":
			return runBackfillCommand(args[1:])
		case "reconcile":
			return runReconcileCommand(args[1:])
		default:
			return fmt.Errorf("api: comando desconhecido %q (use: serve|backfill|reconcile)", args[0])
		}
	}
	for _, arg := range args {
		if arg == "--backfill" || arg == "-backfill" {
			return runBackfillCommand(args)
		}
		if arg == "--reconcile" || arg == "-reconcile" {
			return runReconcileCommand(args)
		}
	}
	if len(args) > 0 {
		return fmt.Errorf("api: flag desconhecida %q (use: serve|backfill|reconcile)", args[0])
	}
	return runServe()
}

func runServe() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := ConfigFromEnv()
	if err != nil {
		return err
	}

	pool, err := pgxpool.New(ctx, cfg.ResolvedDatabaseURL())
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return err
	}

	clientID := cfg.GoogleClientID
	clientSecret := cfg.GoogleClientSecret

	sessionTTL := cfg.SessionTTL
	sessionIdle := cfg.SessionIdleTimeout

	baseURL := cfg.BaseURL()

	passwordEnabled := cfg.PasswordEnabled
	passwordHasher, err := cfg.PasswordHasher()
	if err != nil {
		return err
	}

	cookieSecure := cfg.SessionCookieSecure
	sessions := session.NewSCS(pool, session.SCSConfig{
		Lifetime:     sessionTTL,
		IdleTimeout:  sessionIdle,
		CookieName:   cfg.SessionCookieName,
		CookieSecure: cookieSecure,
	})
	defer sessions.Close()

	authStore := store.NewPostgres(pool)

	rbacEnforcer, err := rbac.NewEnforcer(ctx, pool)
	if err != nil {
		return fmt.Errorf("auth: inicializar RBAC: %w", err)
	}

	if cfg.DefaultUsersCreationEnabled {
		if err := auth.BootstrapDefaultUsers(ctx, auth.DefaultUsersBootstrapConfig{
			Users:      authStore,
			Authorizer: rbacEnforcer,
			Hasher:     passwordHasher,
			IDs:        id.Generator{},
			Logger:     log.Default(),
		}); err != nil {
			log.Printf("auth: bootstrap default users: %v", err)
		}
	}

	adminEmails := auth.ParseAdminEmails(cfg.AdminEmails)
	if len(adminEmails) > 0 {
		if err := auth.BootstrapAdmins(ctx, auth.AdminBootstrapConfig{
			Users:               authStore,
			Authorizer:          rbacEnforcer,
			AllowedEmailDomains: allowedEmailDomains,
			Emails:              adminEmails,
			Logger:              log.Default(),
		}); err != nil {
			log.Printf("auth: bootstrap admin: %v", err)
		}
	}

	registryAPIURL := strings.TrimSpace(cfg.RegistryAPIURL)
	if registryAPIURL == "" {
		registryAPIURL = "http://127.0.0.1:" + strings.TrimSpace(cfg.HTTPPort)
	}
	professorLookup := contracts.NewProfessorHTTPClient(registryAPIURL, nil)

	authModule, err := auth.New(ctx, auth.Config{
		BaseURL:              baseURL,
		CookieSecure:         cookieSecure,
		PostLoginURL:         cfg.PostLoginURL,
		PostErrorURL:         cfg.PostErrorURL,
		AllowedEmailDomains:  allowedEmailDomains,
		RequireVerifiedEmail: true,
		PasswordEnabled:      passwordEnabled,
		PasswordHasher:       passwordHasher,
		ApiKeys:              authStore,
		Authorizer:           rbacEnforcer,
		ProfessorLookup:      professorLookup,
		ProfessorUserLinker:  professorLookup,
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

	r := httpapi.New(cfg.CORSAllowedOrigins...)
	httpapi.Mount(r, authModule)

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
			"lattes: consumer ativo (filas=%s,%s, prefetch=%d, max_attempts=%d)",
			lattesConfig.IdentityQueue,
			lattesConfig.CurriculumQueue,
			lattesConfig.Prefetch,
			lattesConfig.MaxAttempts,
		)
	}

	registryModule, err := registry.New(pool, authModule.Authenticate())
	if err != nil {
		return err
	}
	httpapi.Mount(r, registryModule)

	searchConfig, err := search.ConfigFromEnv()
	if err != nil {
		return err
	}
	searchModule, err := search.New(searchConfig, pool)
	if err != nil {
		return err
	}
	httpapi.Mount(r, searchModule)

	reconcileModule, err := reconcile.New(pool)
	if err != nil {
		return err
	}
	reconcileModule.Mount(r, authModule.RequireRole(rbac.RoleAdmin))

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
	gwMetrics := graphwriter.NewMetrics()
	gwConsumer := graphwriter.NewConsumer(
		graphwriter.NewSPARQLTranslator(),
		gwClient,
		gwMetrics,
		log.Default(),
		graphwriter.ConsumerConfig{
			URL:         gwCfg.RabbitMQURL,
			Queues:      gwCfg.Queues,
			Prefetch:    gwCfg.Prefetch,
			MaxAttempts: gwCfg.MaxAttempts,
			Graph:       gwCfg.Graph,
		},
	)
	r.Mount("/internal/graph-writer", graphwriter.NewHandler(gwMetrics, gwConsumer.Connected))

	scheduler, err := startReconcileScheduler(ctx, gwCfg, pool)
	if err != nil {
		return err
	}
	if scheduler != nil {
		defer func() { _ = scheduler.Shutdown() }()
	}

	if cfg.RegistryKnowledgeAreaEnabled {
		kaConsumer := regconsumer.NewConsumer(
			regstore.NewPostgres(pool, nil),
			log.Default(),
			regconsumer.Config{
				URL:   gwCfg.RabbitMQURL,
				Queue: cfg.RegistryKnowledgeAreaQueue,
			},
		)
		go func() {
			_ = kaConsumer.Run(ctx)
		}()
		log.Printf("registry: consumer knowledge_area ativo (fila=%s)", cfg.RegistryKnowledgeAreaQueue)
	}

	go func() {
		_ = gwConsumer.Run(ctx)
	}()
	log.Printf(
		"graph-writer: consumidores ativos (filas=%v, prefetch=%d, max_attempts=%d, grafo=%s)",
		gwCfg.Queues, gwCfg.Prefetch, gwCfg.MaxAttempts, gwCfg.Graph,
	)

	httpapi.Health{
		Ping: pool.Ping,
	}.Mount(r)

	server := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           sessions.LoadAndSave(r),
		ReadHeaderTimeout: 5 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Printf("auth: listening on %s (base_url=%s)", server.Addr, baseURL)
		serverErr <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		log.Printf("api: sinal recebido, encerrando")
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			stop()
			return err
		}
		return nil
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
	if scheduler != nil {
		_ = scheduler.Shutdown()
	}
	return nil
}
