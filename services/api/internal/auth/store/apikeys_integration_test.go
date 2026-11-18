package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

// Os testes abaixo precisam de um Postgres com as migrations aplicadas. Eles
// ficam desligados por padrão; para rodá-los:
//
//	TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable' \
//	    go test ./internal/auth/store -run TestPostgres
//
// O banco informado é limpo (TRUNCATE) pelas tabelas do módulo auth.
func apiKeyTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TEST_DB_DSN não definido")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("conectar ao banco de teste: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func truncateAuthTables(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		TRUNCATE auth."admin_api_keys", auth.user_passwords, auth.user_identities, auth."users" CASCADE`)
	if err != nil {
		t.Fatalf("limpar tabelas do auth: %v", err)
	}
}

func insertAuthUser(t *testing.T, pool *pgxpool.Pool, email string) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	_, err := pool.Exec(context.Background(), `
		INSERT INTO auth."users" (id, email, name, created_at, updated_at)
		VALUES ($1, $2, $3, now(), now())`, id, email, "Admin de Teste")
	if err != nil {
		t.Fatalf("inserir usuário: %v", err)
	}
	return id
}

func TestPostgresApiKeyLifecycle(t *testing.T) {
	pool := apiKeyTestPool(t)
	truncateAuthTables(t, pool)

	ctx := context.Background()
	repo := NewPostgres(pool)
	userID := insertAuthUser(t, pool, "admin@utfpr.edu.br")

	description := "  pipeline de deploy  "
	expiresAt := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Microsecond)

	created, err := repo.Create(ctx, userID, domain.ApiKeyCreate{
		Name:        "  CI deploy  ",
		Description: &description,
		ExpiresAt:   &expiresAt,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Token == "" {
		t.Fatal("Create não devolveu o token em claro")
	}
	if !isAPIToken(created.Token) {
		t.Fatalf("token inesperado: %q", created.Token)
	}
	if created.TokenPrefix != created.Token[:len(apiKeyNamespace)+apiKeyVisiblePrefixChars] {
		t.Fatalf("prefixo = %q; token = %q", created.TokenPrefix, created.Token)
	}
	if created.Name != "CI deploy" {
		t.Fatalf("nome = %q; esperava %q", created.Name, "CI deploy")
	}
	if created.Description == nil || *created.Description != "pipeline de deploy" {
		t.Fatalf("descrição inesperada: %v", created.Description)
	}
	if created.ExpiresAt == nil || !created.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("expiração = %v; esperava %v", created.ExpiresAt, expiresAt)
	}
	if created.RevokedAt != nil || created.LastUsedAt != nil {
		t.Fatalf("key recém-criada não deveria ter revogação/uso: %+v", created.ApiKey)
	}

	// O banco guarda só o SHA-256, nunca o token em claro.
	var storedHash, storedPrefix string
	if err := pool.QueryRow(ctx, `
		SELECT token_hash, token_prefix
		  FROM auth."admin_api_keys"
		 WHERE id = $1`, created.ID).Scan(&storedHash, &storedPrefix); err != nil {
		t.Fatalf("consultar key persistida: %v", err)
	}
	if storedHash != HashToken(created.Token) {
		t.Fatal("token_hash persistido não é o SHA-256 do token emitido")
	}
	if storedHash == created.Token {
		t.Fatal("token_hash persistiu o segredo em claro")
	}
	if storedPrefix != created.TokenPrefix {
		t.Fatalf("token_prefix persistido = %q; esperava %q", storedPrefix, created.TokenPrefix)
	}

	keys, err := repo.ListByUser(ctx, userID)
	if err != nil {
		t.Fatalf("ListByUser: %v", err)
	}
	if len(keys) != 1 {
		t.Fatalf("ListByUser devolveu %d keys; esperava 1", len(keys))
	}
	if keys[0].ID != created.ID || keys[0].TokenPrefix != created.TokenPrefix {
		t.Fatalf("key listada inesperada: %+v", keys[0])
	}
	// ApiKey não tem campo de hash/segredo; esta checagem documenta a intenção
	// de que a listagem jamais carregue o valor sensível.
	if len(keys[0].TokenPrefix) >= len(created.Token) {
		t.Fatal("listagem expôs o segredo completo em TokenPrefix")
	}

	resolved, err := repo.ResolveByHash(ctx, HashToken(created.Token))
	if err != nil {
		t.Fatalf("ResolveByHash: %v", err)
	}
	if resolved.Key.ID != created.ID || resolved.Key.UserID != userID {
		t.Fatalf("key resolvida inesperada: %+v", resolved.Key)
	}
	if resolved.User.ID != userID || resolved.User.Email != "admin@utfpr.edu.br" {
		t.Fatalf("usuário resolvido inesperado: %+v", resolved.User)
	}
	if resolved.Key.LastUsedAt == nil {
		t.Fatal("ResolveByHash deveria preencher last_used_at")
	}
	var storedLastUsed *time.Time
	if err := pool.QueryRow(ctx, `
		SELECT last_used_at FROM auth."admin_api_keys" WHERE id = $1`, created.ID,
	).Scan(&storedLastUsed); err != nil {
		t.Fatalf("consultar last_used_at: %v", err)
	}
	if storedLastUsed == nil {
		t.Fatal("last_used_at não foi persistido")
	}

	if err := repo.Revoke(ctx, userID, created.ID); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	keys, err = repo.ListByUser(ctx, userID)
	if err != nil {
		t.Fatalf("ListByUser após revogação: %v", err)
	}
	if len(keys) != 1 || keys[0].RevokedAt == nil {
		t.Fatalf("key revogada deveria aparecer com revoked_at: %+v", keys)
	}
	if _, err := repo.ResolveByHash(ctx, HashToken(created.Token)); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("ResolveByHash de key revogada = %v; esperava ErrUnauthorized", err)
	}

	// Revogar de novo é idempotente e preserva o primeiro revoked_at.
	firstRevokedAt := *keys[0].RevokedAt
	if err := repo.Revoke(ctx, userID, created.ID); err != nil {
		t.Fatalf("Revoke idempotente: %v", err)
	}
	keys, err = repo.ListByUser(ctx, userID)
	if err != nil {
		t.Fatalf("ListByUser após segunda revogação: %v", err)
	}
	if keys[0].RevokedAt == nil || !keys[0].RevokedAt.Equal(firstRevokedAt) {
		t.Fatalf("revoked_at mudou na segunda revogação: %v -> %v", firstRevokedAt, keys[0].RevokedAt)
	}

	// Key de outro usuário não pode ser revogada.
	otherUserID := insertAuthUser(t, pool, "outro@utfpr.edu.br")
	other, err := repo.Create(ctx, otherUserID, domain.ApiKeyCreate{Name: "outra"})
	if err != nil {
		t.Fatalf("Create (outro usuário): %v", err)
	}
	if err := repo.Revoke(ctx, userID, other.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Revoke de key de outro usuário = %v; esperava ErrNotFound", err)
	}
	if err := repo.Revoke(ctx, userID, uuid.Must(uuid.NewV7())); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Revoke de key inexistente = %v; esperava ErrNotFound", err)
	}
}

func TestPostgresApiKeyNullableFieldsAndRequiredName(t *testing.T) {
	pool := apiKeyTestPool(t)
	truncateAuthTables(t, pool)

	ctx := context.Background()
	repo := NewPostgres(pool)
	userID := insertAuthUser(t, pool, "sem-opcionais@utfpr.edu.br")

	created, err := repo.Create(ctx, userID, domain.ApiKeyCreate{Name: "sem opcionais"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Description != nil {
		t.Fatalf("descrição deveria ser nil; veio %q", *created.Description)
	}
	if created.ExpiresAt != nil {
		t.Fatalf("expiração deveria ser nil; veio %v", created.ExpiresAt)
	}

	var descriptionIsNull, expiresIsNull bool
	if err := pool.QueryRow(ctx, `
		SELECT description IS NULL, expires_at IS NULL
		  FROM auth."admin_api_keys"
		 WHERE id = $1`, created.ID).Scan(&descriptionIsNull, &expiresIsNull); err != nil {
		t.Fatalf("consultar campos opcionais: %v", err)
	}
	if !descriptionIsNull || !expiresIsNull {
		t.Fatalf("esperava NULL em description/expires_at; description=%v expires=%v",
			descriptionIsNull, expiresIsNull)
	}
	if created.RevokedAt != nil || created.LastUsedAt != nil {
		t.Fatal("key nova não deveria ter revoked_at/last_used_at")
	}

	if _, err := repo.Create(ctx, userID, domain.ApiKeyCreate{Name: "   "}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("Create com nome em branco = %v; esperava ErrInvalidInput", err)
	}

	// A CHECK do banco também rejeita nome em branco, mesmo fora do repositório.
	_, tokenHash, tokenPrefix, err := newAPIToken()
	if err != nil {
		t.Fatalf("newAPIToken: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO auth."admin_api_keys"
			(id, user_id, name, token_hash, token_prefix, created_at)
		VALUES ($1, $2, '   ', $3, $4, now())`,
		uuid.Must(uuid.NewV7()), userID, tokenHash, tokenPrefix,
	)
	if err == nil {
		t.Fatal("banco aceitou name em branco; CHECK não foi aplicada")
	}
}

func TestPostgresApiKeyMultipleActiveAndExpired(t *testing.T) {
	pool := apiKeyTestPool(t)
	truncateAuthTables(t, pool)

	ctx := context.Background()
	repo := NewPostgres(pool)
	userID := insertAuthUser(t, pool, "multi@utfpr.edu.br")

	for _, name := range []string{"primeira", "segunda", "terceira"} {
		if _, err := repo.Create(ctx, userID, domain.ApiKeyCreate{Name: name}); err != nil {
			t.Fatalf("Create(%q): %v", name, err)
		}
	}

	keys, err := repo.ListByUser(ctx, userID)
	if err != nil {
		t.Fatalf("ListByUser: %v", err)
	}
	if len(keys) != 3 {
		t.Fatalf("ListByUser devolveu %d keys; esperava 3", len(keys))
	}
	for _, key := range keys {
		if key.RevokedAt != nil {
			t.Fatalf("key %q deveria estar ativa: %+v", key.Name, key)
		}
	}

	expiredAt := time.Now().Add(-time.Minute).UTC()
	expired, err := repo.Create(ctx, userID, domain.ApiKeyCreate{
		Name:      "expirada",
		ExpiresAt: &expiredAt,
	})
	if err != nil {
		t.Fatalf("Create (expirada): %v", err)
	}
	if _, err := repo.ResolveByHash(ctx, HashToken(expired.Token)); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("ResolveByHash de key expirada = %v; esperava ErrUnauthorized", err)
	}

	if _, err := repo.ResolveByHash(ctx, HashToken("token-que-nao-existe")); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("ResolveByHash desconhecido = %v; esperava ErrUnauthorized", err)
	}
	if _, err := repo.ResolveByHash(ctx, ""); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("ResolveByHash vazio = %v; esperava ErrUnauthorized", err)
	}
}

func isAPIToken(token string) bool {
	const suffixLength = 43
	return len(token) == len(apiKeyNamespace)+suffixLength && token[:len(apiKeyNamespace)] == apiKeyNamespace
}
