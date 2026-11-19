package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	versionTable   = "auth.schema_migrations"
	legacyTable    = "public.auth_schema_migrations"
	versionTableDD = `CREATE TABLE IF NOT EXISTS auth.schema_migrations (version bigint not null primary key, dirty boolean not null)`
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn())
	if err != nil {
		return fmt.Errorf("auth: conectar ao banco: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("auth: verificar conexão com o banco: %w", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("auth: iniciar transação de bootstrap: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `CREATE SCHEMA IF NOT EXISTS auth`); err != nil {
		return fmt.Errorf("auth: criar schema: %w", err)
	}
	if _, err := tx.Exec(ctx, versionTableDD); err != nil {
		return fmt.Errorf("auth: criar tabela de versão: %w", err)
	}

	if err := moveLegacyState(ctx, tx); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("auth: confirmar bootstrap: %w", err)
	}
	return nil
}

func moveLegacyState(ctx context.Context, tx pgx.Tx) error {
	var oldExists bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, legacyTable).Scan(&oldExists); err != nil {
		return fmt.Errorf("auth: verificar tabela legada: %w", err)
	}
	if !oldExists {
		return nil
	}

	var oldCount, newCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.auth_schema_migrations`).Scan(&oldCount); err != nil {
		return fmt.Errorf("auth: contar estado legado: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM auth.schema_migrations`).Scan(&newCount); err != nil {
		return fmt.Errorf("auth: contar estado atual: %w", err)
	}

	switch {
	case newCount == 0 && oldCount == 0:
		if _, err := tx.Exec(ctx, `DROP TABLE public.auth_schema_migrations`); err != nil {
			return fmt.Errorf("auth: remover tabela legada vazia: %w", err)
		}
		fmt.Println("auth: removida tabela legada vazia public.auth_schema_migrations")
	case newCount == 0:
		if oldCount > 1 {
			return fmt.Errorf("auth: tabela legada tem %d linhas; migração manual necessária", oldCount)
		}
		var version int64
		var dirty bool
		if err := tx.QueryRow(ctx, `SELECT version, dirty FROM public.auth_schema_migrations LIMIT 1`).Scan(&version, &dirty); err != nil {
			return fmt.Errorf("auth: ler estado legado: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO auth.schema_migrations (version, dirty) VALUES ($1, $2)`, version, dirty); err != nil {
			return fmt.Errorf("auth: copiar estado legado: %w", err)
		}
		if _, err := tx.Exec(ctx, `DROP TABLE public.auth_schema_migrations`); err != nil {
			return fmt.Errorf("auth: remover tabela legada: %w", err)
		}
		fmt.Printf("auth: estado de migration movido para %s (version=%d dirty=%v)\n", versionTable, version, dirty)
	default:
		if oldCount == 0 {
			if _, err := tx.Exec(ctx, `DROP TABLE public.auth_schema_migrations`); err != nil {
				return fmt.Errorf("auth: remover tabela legada vazia: %w", err)
			}
			fmt.Println("auth: removida tabela legada vazia public.auth_schema_migrations")
			return nil
		}
		var oldVersion, newVersion int64
		var oldDirty, newDirty bool
		if err := tx.QueryRow(ctx, `SELECT version, dirty FROM public.auth_schema_migrations LIMIT 1`).Scan(&oldVersion, &oldDirty); err != nil {
			return fmt.Errorf("auth: ler estado legado: %w", err)
		}
		if err := tx.QueryRow(ctx, `SELECT version, dirty FROM auth.schema_migrations LIMIT 1`).Scan(&newVersion, &newDirty); err != nil {
			return fmt.Errorf("auth: ler estado atual: %w", err)
		}
		if oldVersion == newVersion && oldDirty == newDirty {
			if _, err := tx.Exec(ctx, `DROP TABLE public.auth_schema_migrations`); err != nil {
				return fmt.Errorf("auth: remover tabela legada: %w", err)
			}
			fmt.Println("auth: removida tabela legada public.auth_schema_migrations (estado idêntico)")
			return nil
		}
		fmt.Fprintf(os.Stderr, "auth: atenção: %s (version=%d dirty=%v) diverge de %s (version=%d dirty=%v); mantendo ambas\n",
			legacyTable, oldVersion, oldDirty, versionTable, newVersion, newDirty)
	}
	return nil
}

func dsn() string {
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
