package auth

import (
	"bytes"
	"context"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/auth/rbac"
	"br.edu.utfpr.bussola/api/internal/auth/store"
)

// TestPostgresBootstrapAdmins valida o cenário da task 05 em um Postgres real
// com as migrations aplicadas. Fica desligado sem TEST_DB_DSN:
//
//	TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable' \
//	    go test ./internal/auth -run TestPostgresBootstrapAdmins
//
// O teste cria usuários com e-mails únicos e remove apenas as linhas que criou.
func TestPostgresBootstrapAdmins(t *testing.T) {
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TEST_DB_DSN não definido")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("conectar ao banco de teste: %v", err)
	}
	t.Cleanup(pool.Close)

	usersRepo := store.NewPostgres(pool)
	enforcer, err := rbac.NewEnforcer(ctx, pool)
	if err != nil {
		t.Fatalf("NewEnforcer: %v", err)
	}

	suffix := strings.ReplaceAll(uuid.Must(uuid.NewV7()).String(), "-", "")[:8]
	adminEmail := "bootstrap-admin-" + suffix + "@utfpr.edu.br"
	otherEmail := "bootstrap-other-" + suffix + "@utfpr.edu.br"
	missingEmail := "bootstrap-missing-" + suffix + "@utfpr.edu.br"

	adminID := insertBootstrapUser(t, pool, adminEmail)
	otherID := insertBootstrapUser(t, pool, otherEmail)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`DELETE FROM auth.casbin_rule WHERE v0 = ANY($1)`,
			[]string{adminID.String(), otherID.String()},
		)
		_, _ = pool.Exec(context.Background(),
			`DELETE FROM auth."users" WHERE id = ANY($1)`,
			[]uuid.UUID{adminID, otherID},
		)
	})

	var logs bytes.Buffer
	cfg := AdminBootstrapConfig{
		Users:               usersRepo,
		Authorizer:          enforcer,
		AllowedEmailDomains: []string{"utfpr.edu.br"},
		Emails:              ParseAdminEmails(adminEmail + ", " + missingEmail),
		Logger:              log.New(&logs, "", 0),
	}

	for boot := 1; boot <= 2; boot++ {
		if err := BootstrapAdmins(ctx, cfg); err != nil {
			t.Fatalf("BootstrapAdmins boot #%d: %v", boot, err)
		}
	}

	if count := countBootstrapAdminRows(t, pool, adminID.String()); count != 1 {
		t.Fatalf("linhas admin para usuário existente = %d; esperava 1", count)
	}
	if count := countBootstrapAdminRows(t, pool, otherID.String()); count != 0 {
		t.Fatalf("usuário não listado recebeu admin: %d linha(s)", count)
	}

	// Um Enforcer novo recarrega a policy persistida, provando o AutoSave.
	reloaded, err := rbac.NewEnforcer(ctx, pool)
	if err != nil {
		t.Fatalf("NewEnforcer após bootstrap: %v", err)
	}
	has, err := reloaded.HasRole(ctx, adminID.String(), rbac.RoleAdmin)
	if err != nil {
		t.Fatalf("HasRole após reload: %v", err)
	}
	if !has {
		t.Fatal("admin persistido não foi recarregado pelo novo Enforcer")
	}

	if !strings.Contains(logs.String(), `"`+missingEmail+`" não encontrado`) {
		t.Fatalf("log não registrou o e-mail inexistente:\n%s", logs.String())
	}
	if !strings.Contains(logs.String(), `"`+adminEmail+`" já possui a role admin`) {
		t.Fatalf("log não comprovou a idempotência do segundo boot:\n%s", logs.String())
	}
}

func insertBootstrapUser(t *testing.T, pool *pgxpool.Pool, email string) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO auth."users" (id, email, name, created_at, updated_at)
		VALUES ($1, $2, $3, now(), now())`, id, email, "Bootstrap de Teste"); err != nil {
		t.Fatalf("inserir usuário %q: %v", email, err)
	}
	return id
}

func countBootstrapAdminRows(t *testing.T, pool *pgxpool.Pool, subject string) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), `
		SELECT count(*) FROM auth.casbin_rule
		 WHERE ptype = 'g' AND v0 = $1 AND v1 = $2`,
		subject, rbac.RoleAdmin,
	).Scan(&count); err != nil {
		t.Fatalf("contar grouping policies: %v", err)
	}
	return count
}
