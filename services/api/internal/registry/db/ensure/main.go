// Command ensure prepara o banco para o chain de migrations do módulo registry.
//
// É idempotente e executa, em uma única transação:
//  1. CREATE SCHEMA IF NOT EXISTS registry (o driver do golang-migrate não cria
//     schema — sem isso, ele falha com `schema "registry" does not exist`);
//  2. CREATE TABLE IF NOT EXISTS registry.schema_migrations, com a DDL idêntica
//     à do driver, para a tabela de versão viver dentro do schema do módulo
//     e não ser compartilhada com o chain shared;
//
// Uso (CWD = internal/registry): go run ./db/ensure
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

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	versionTable   = "registry.schema_migrations"
	versionTableDD = `CREATE TABLE IF NOT EXISTS registry.schema_migrations (version bigint not null primary key, dirty boolean not null)`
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
		return fmt.Errorf("registry: conectar ao banco: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("registry: verificar conexão com o banco: %w", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("registry: iniciar transação de bootstrap: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `CREATE SCHEMA IF NOT EXISTS registry`); err != nil {
		return fmt.Errorf("registry: criar schema: %w", err)
	}
	if _, err := tx.Exec(ctx, versionTableDD); err != nil {
		return fmt.Errorf("registry: criar tabela de versão: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("registry: confirmar bootstrap: %w", err)
	}
	return nil
}

// dsn monta a URL de conexão com as mesmas variáveis do scripts/migrate.sh
// (DATABASE_DEFAULT_*), para o bootstrap falar com o mesmo banco das migrations.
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
