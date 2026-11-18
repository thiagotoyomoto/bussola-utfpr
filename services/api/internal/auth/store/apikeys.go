package store

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

const (
	// apiKeyNamespace identifica visualmente um token emitido pelo Bússola.
	apiKeyNamespace = "bussola_"
	// apiKeyRandomBytes é a entropia do segredo (256 bits).
	apiKeyRandomBytes = 32
	// apiKeyVisiblePrefixChars é o trecho do token guardado em token_prefix
	// para o admin reconhecer a key sem jamais ver o segredo completo.
	apiKeyVisiblePrefixChars = 8
)

// HashToken devolve o SHA-256 em hexadecimal usado em token_hash. O middleware
// Bearer usa a mesma função para hashear o segredo apresentado antes do lookup.
// A implementação canônica fica em domain para não acoplar o transporte ao
// store.
func HashToken(token string) string {
	return domain.HashToken(token)
}

var _ domain.ApiKeyRepository = (*Postgres)(nil)

// Create emite uma nova key para o usuário. O nome é obrigatório e é gravado
// sem espaços nas pontas; descrição vazia vira NULL. O token em claro só é
// devolvido neste retorno.
func (r *Postgres) Create(ctx context.Context, userID uuid.UUID, input domain.ApiKeyCreate) (*domain.ApiKeyCreated, error) {
	input, err := normalizeApiKeyCreate(input)
	if err != nil {
		return nil, err
	}

	token, tokenHash, tokenPrefix, err := newAPIToken()
	if err != nil {
		return nil, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("auth: generate api key id: %w", err)
	}

	key, err := scanApiKey(r.pool.QueryRow(ctx, `
		INSERT INTO auth."admin_api_keys"
			(id, user_id, name, description, token_hash, token_prefix, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, now())
		RETURNING id, user_id, name, description, token_prefix,
		          expires_at, revoked_at, created_at, last_used_at`,
		id, userID, input.Name, input.Description, tokenHash, tokenPrefix, input.ExpiresAt,
	))
	if err != nil {
		return nil, fmt.Errorf("auth: create api key: %w", mapPGError(err))
	}

	return &domain.ApiKeyCreated{ApiKey: *key, Token: token}, nil
}

// ListByUser lista as keys do usuário, inclusive as revogadas (para o admin
// enxergar o histórico). O SELECT não carrega token_hash, então hash e
// segredo nunca chegam ao chamador.
func (r *Postgres) ListByUser(ctx context.Context, userID uuid.UUID) ([]domain.ApiKey, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, name, description, token_prefix,
		       expires_at, revoked_at, created_at, last_used_at
		  FROM auth."admin_api_keys"
		 WHERE user_id = $1
		 ORDER BY created_at DESC, id DESC`, userID,
	)
	if err != nil {
		return nil, fmt.Errorf("auth: list api keys: %w", err)
	}
	defer rows.Close()

	keys := make([]domain.ApiKey, 0)
	for rows.Next() {
		key, err := scanApiKey(rows)
		if err != nil {
			return nil, fmt.Errorf("auth: scan api key: %w", err)
		}
		keys = append(keys, *key)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("auth: iterate api keys: %w", err)
	}
	return keys, nil
}

// Revoke faz soft-delete via revoked_at. A operação é idempotente e só atinge
// keys do próprio usuário; key inexistente (ou de outro dono) retorna
// ErrNotFound.
func (r *Postgres) Revoke(ctx context.Context, userID, apiKeyID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE auth."admin_api_keys"
		   SET revoked_at = COALESCE(revoked_at, now())
		 WHERE id = $1
		   AND user_id = $2`, apiKeyID, userID,
	)
	if err != nil {
		return fmt.Errorf("auth: revoke api key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ResolveByHash resolve um token já hasheado para o middleware Bearer. A
// consulta faz JOIN com auth.users, ignora keys revogadas e expiradas e atualiza
// last_used_at atomicamente no mesmo UPDATE. Qualquer falha retorna
// ErrUnauthorized, sem distinguir o motivo (evita enumeração de tokens).
func (r *Postgres) ResolveByHash(ctx context.Context, tokenHash string) (*domain.ResolvedApiKey, error) {
	tokenHash = strings.ToLower(strings.TrimSpace(tokenHash))
	if tokenHash == "" {
		return nil, domain.ErrUnauthorized
	}

	var (
		key       domain.ApiKey
		user      domain.User
		updatedAt *time.Time
	)
	err := r.pool.QueryRow(ctx, `
		UPDATE auth."admin_api_keys" AS k
		   SET last_used_at = now()
		  FROM auth."users" AS u
		 WHERE k.token_hash = $1
		   AND u.id = k.user_id
		   AND k.revoked_at IS NULL
		   AND (k.expires_at IS NULL OR k.expires_at > now())
		 RETURNING k.id, k.user_id, k.name, k.description, k.token_prefix,
		           k.expires_at, k.revoked_at, k.created_at, k.last_used_at,
		           u.id, u.email, u.name, COALESCE(u.picture_url, ''),
		           u.created_at, u.updated_at`, tokenHash,
	).Scan(
		&key.ID, &key.UserID, &key.Name, &key.Description, &key.TokenPrefix,
		&key.ExpiresAt, &key.RevokedAt, &key.CreatedAt, &key.LastUsedAt,
		&user.ID, &user.Email, &user.Name, &user.PictureURL,
		&user.CreatedAt, &updatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrUnauthorized
	}
	if err != nil {
		return nil, fmt.Errorf("auth: resolve api key: %w", err)
	}
	user.UpdatedAt = updatedAt

	return &domain.ResolvedApiKey{Key: key, User: user}, nil
}

// normalizeApiKeyCreate valida e normaliza o nome (obrigatório) e trata
// descrição vazia/espaços como NULL.
func normalizeApiKeyCreate(input domain.ApiKeyCreate) (domain.ApiKeyCreate, error) {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		return domain.ApiKeyCreate{}, fmt.Errorf("%w: name is required", domain.ErrInvalidInput)
	}

	if input.Description != nil {
		description := strings.TrimSpace(*input.Description)
		if description == "" {
			input.Description = nil
		} else {
			input.Description = &description
		}
	}
	return input, nil
}

// newAPIToken gera o segredo com crypto/rand e devolve o token em claro, o
// SHA-256 persistido e o prefixo curto de identificação.
func newAPIToken() (token, tokenHash, tokenPrefix string, err error) {
	raw := make([]byte, apiKeyRandomBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", "", "", fmt.Errorf("auth: generate api key token: %w", err)
	}

	token = apiKeyNamespace + base64.RawURLEncoding.EncodeToString(raw)
	tokenHash = HashToken(token)

	prefixLength := len(apiKeyNamespace) + apiKeyVisiblePrefixChars
	if prefixLength > len(token) {
		prefixLength = len(token)
	}
	tokenPrefix = token[:prefixLength]
	return token, tokenHash, tokenPrefix, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanApiKey(row rowScanner) (*domain.ApiKey, error) {
	var key domain.ApiKey
	if err := row.Scan(
		&key.ID, &key.UserID, &key.Name, &key.Description, &key.TokenPrefix,
		&key.ExpiresAt, &key.RevokedAt, &key.CreatedAt, &key.LastUsedAt,
	); err != nil {
		return nil, err
	}
	return &key, nil
}
