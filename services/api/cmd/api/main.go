package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/auth"
	"br.edu.utfpr.bussola/api/internal/auth/rbac"
	"br.edu.utfpr.bussola/api/internal/auth/session"
	"br.edu.utfpr.bussola/api/internal/auth/store"
	"br.edu.utfpr.bussola/api/internal/graphwriter"
	"br.edu.utfpr.bussola/api/internal/httpapi"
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

	adminEmails := auth.ParseAdminEmails(cfg.AdminEmails)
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

	registryModule, err := registry.New(pool)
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

	if cfg.RegistryKnowledgeAreaEnabled {
		kaConsumer := regconsumer.NewConsumer(
			regstore.NewPostgres(pool, nil),
			log.Default(),
			regconsumer.Config{
				URL:   gwCfg.RabbitMQURL,
				Queue: cfg.RegistryKnowledgeAreaQueue,
			},
		)
		kaCtx, kaCancel := context.WithCancel(ctx)
		defer kaCancel()
		go func() {
			_ = kaConsumer.Run(kaCtx)
		}()
		log.Printf("registry: consumer knowledge_area ativo (fila=%s)", cfg.RegistryKnowledgeAreaQueue)
	}

	httpapi.Health{
		Ping: pool.Ping,
	}.Mount(r)

	addr := ":" + cfg.HTTPPort
	log.Printf("auth: listening on %s (base_url=%s)", addr, baseURL)
	return http.ListenAndServe(addr, sessions.LoadAndSave(r))
}
