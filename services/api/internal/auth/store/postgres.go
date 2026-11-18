package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

// Postgres implementa domain.UserRepository sobre as tabelas auth.users,
// auth.user_identities e auth.user_passwords. O upsert OIDC inteiro roda em uma
// transação; o segredo local fica isolado em auth.user_passwords e nunca é logado.
type Postgres struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) *Postgres {
	return &Postgres{pool: pool}
}

func (r *Postgres) UpsertFromProvider(ctx context.Context, identity domain.Identity, newUserID uuid.UUID, now time.Time) (domain.User, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return domain.User{}, fmt.Errorf("auth: begin upsert transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Serializa first-logins concorrentes. A ordem fixa evita deadlock.
	for _, key := range []string{
		"email:" + strings.ToLower(strings.TrimSpace(identity.Email)),
		identity.Provider + ":" + identity.ProviderUserID,
	} {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, key); err != nil {
			return domain.User{}, fmt.Errorf("auth: acquire upsert lock: %w", err)
		}
	}

	user, err := findByProvider(ctx, tx, identity.Provider, identity.ProviderUserID)
	if err == nil {
		if err := touchIdentity(ctx, tx, identity, now); err != nil {
			return domain.User{}, err
		}
		if err := touchUserProfile(ctx, tx, user.ID, identity, now); err != nil {
			return domain.User{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return domain.User{}, fmt.Errorf("auth: commit upsert transaction: %w", err)
		}
		return user, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, err
	}

	user, err = findByEmailForUpdate(ctx, tx, identity.Email)
	if err == nil {
		if err := linkIdentity(ctx, tx, user.ID, identity, now); err != nil {
			return domain.User{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return domain.User{}, fmt.Errorf("auth: commit upsert transaction: %w", err)
		}
		return user, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, err
	}

	user = domain.User{
		ID:         newUserID,
		Email:      strings.ToLower(strings.TrimSpace(identity.Email)),
		Name:       identity.Name,
		PictureURL: identity.PictureURL,
		CreatedAt:  now,
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO auth."users" (id, email, name, picture_url, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $5)`,
		user.ID, user.Email, user.Name, user.PictureURL, now,
	); err != nil {
		return domain.User{}, mapPGError(err)
	}

	if err := linkIdentity(ctx, tx, user.ID, identity, now); err != nil {
		return domain.User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.User{}, fmt.Errorf("auth: commit upsert transaction: %w", err)
	}
	return user, nil
}

func (r *Postgres) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	var (
		user      domain.User
		updatedAt *time.Time
	)
	err := r.pool.QueryRow(ctx, `
		SELECT id, email, name, COALESCE(picture_url, ''), created_at, updated_at
		  FROM auth."users"
		 WHERE id = $1`, id,
	).Scan(&user.ID, &user.Email, &user.Name, &user.PictureURL, &user.CreatedAt, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("auth: get user by id: %w", err)
	}
	user.UpdatedAt = updatedAt
	return &user, nil
}

// GetByEmail resolve o usuário pela identidade canônica local. A normalização
// lower(trim(email)) acompanha o índice auth.users_email_lower_uidx, aceitando
// e-mails em caixa alta e com espaços nas pontas.
func (r *Postgres) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	var (
		user      domain.User
		updatedAt *time.Time
	)
	err := r.pool.QueryRow(ctx, `
		SELECT id, email, name, COALESCE(picture_url, ''), created_at, updated_at
		  FROM auth."users"
		 WHERE lower(email) = lower(btrim($1))`, email,
	).Scan(&user.ID, &user.Email, &user.Name, &user.PictureURL, &user.CreatedAt, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("auth: get user by email: %w", err)
	}
	user.UpdatedAt = updatedAt
	return &user, nil
}

// GetPasswordHash lê o hash Argon2id persistido. Usuário inexistente e senha
// ausente produzem o mesmo ErrNotFound, para que o caso de uso não exponha
// qual parte falhou.
func (r *Postgres) GetPasswordHash(ctx context.Context, userID uuid.UUID) (string, error) {
	var hash string
	err := r.pool.QueryRow(ctx, `
		SELECT password_hash
		  FROM auth.user_passwords
		 WHERE user_id = $1`, userID,
	).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("auth: get password hash: %w", err)
	}
	return hash, nil
}

// SetPasswordHash faz upsert do hash em auth.user_passwords. O hash é apenas
// persistido: nunca entra em mensagens de erro ou logs.
func (r *Postgres) SetPasswordHash(ctx context.Context, userID uuid.UUID, hash string, now time.Time) error {
	return setPasswordHash(ctx, r.pool, userID, hash, now)
}

// UpsertPasswordUser cria a conta local quando o e-mail ainda não existe ou
// atualiza apenas o hash quando ela já existe. auth.users e auth.user_passwords são
// gravados na mesma transação; o segundo retorno indica criação.
func (r *Postgres) UpsertPasswordUser(
	ctx context.Context,
	email string,
	name string,
	newUserID uuid.UUID,
	hash string,
	now time.Time,
) (domain.User, bool, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)
	if name == "" {
		name = email
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return domain.User{}, false, fmt.Errorf("auth: begin password user transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "email:"+email); err != nil {
		return domain.User{}, false, fmt.Errorf("auth: acquire password user lock: %w", err)
	}

	user, err := findByEmailForUpdate(ctx, tx, email)
	created := false
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		user = domain.User{
			ID:        newUserID,
			Email:     email,
			Name:      name,
			CreatedAt: now,
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO auth."users" (id, email, name, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $4)`,
			user.ID, user.Email, user.Name, now,
		); err != nil {
			return domain.User{}, false, mapPGError(err)
		}
		created = true
	case err != nil:
		return domain.User{}, false, fmt.Errorf("auth: find password user by email: %w", err)
	}

	if err := setPasswordHash(ctx, tx, user.ID, hash, now); err != nil {
		return domain.User{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.User{}, false, fmt.Errorf("auth: commit password user transaction: %w", err)
	}
	return user, created, nil
}

type commandExecutor interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

func setPasswordHash(ctx context.Context, db commandExecutor, userID uuid.UUID, hash string, now time.Time) error {
	_, err := db.Exec(ctx, `
		INSERT INTO auth.user_passwords (user_id, password_hash, created_at, updated_at)
		VALUES ($1, $2, $3, $3)
		ON CONFLICT (user_id) DO UPDATE
		   SET password_hash = EXCLUDED.password_hash,
		       updated_at = EXCLUDED.updated_at`,
		userID, hash, now,
	)
	if err != nil {
		return mapPGError(err)
	}
	return nil
}

func findByProvider(ctx context.Context, tx pgx.Tx, provider, providerUserID string) (domain.User, error) {
	var (
		user      domain.User
		updatedAt *time.Time
	)
	err := tx.QueryRow(ctx, `
		SELECT u.id, u.email, u.name, COALESCE(u.picture_url, ''), u.created_at, u.updated_at
		  FROM auth."users" u
		  JOIN auth.user_identities i ON i.user_id = u.id
		 WHERE i.provider = $1 AND i.provider_user_id = $2`,
		provider, providerUserID,
	).Scan(&user.ID, &user.Email, &user.Name, &user.PictureURL, &user.CreatedAt, &updatedAt)
	if err != nil {
		return domain.User{}, err
	}
	user.UpdatedAt = updatedAt
	return user, nil
}

func findByEmailForUpdate(ctx context.Context, tx pgx.Tx, email string) (domain.User, error) {
	var (
		user      domain.User
		updatedAt *time.Time
	)
	err := tx.QueryRow(ctx, `
		SELECT id, email, name, COALESCE(picture_url, ''), created_at, updated_at
		  FROM auth."users"
		 WHERE lower(email) = lower($1)
		 FOR UPDATE`, email,
	).Scan(&user.ID, &user.Email, &user.Name, &user.PictureURL, &user.CreatedAt, &updatedAt)
	if err != nil {
		return domain.User{}, err
	}
	user.UpdatedAt = updatedAt
	return user, nil
}

func linkIdentity(ctx context.Context, tx pgx.Tx, userID uuid.UUID, identity domain.Identity, now time.Time) error {
	identityID, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("auth: generate identity id: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO auth.user_identities
			(id, user_id, provider, provider_user_id, provider_email, email_verified, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7)`,
		identityID, userID, identity.Provider, identity.ProviderUserID,
		strings.ToLower(strings.TrimSpace(identity.Email)), identity.EmailVerified, now,
	)
	if err != nil {
		return mapPGError(err)
	}
	return nil
}

func touchIdentity(ctx context.Context, tx pgx.Tx, identity domain.Identity, now time.Time) error {
	_, err := tx.Exec(ctx, `
		UPDATE auth.user_identities
		   SET provider_email = $3, email_verified = $4, updated_at = $5
		 WHERE provider = $1 AND provider_user_id = $2`,
		identity.Provider, identity.ProviderUserID,
		strings.ToLower(strings.TrimSpace(identity.Email)), identity.EmailVerified, now,
	)
	if err != nil {
		return fmt.Errorf("auth: update provider identity: %w", err)
	}
	return nil
}

func touchUserProfile(ctx context.Context, tx pgx.Tx, userID uuid.UUID, identity domain.Identity, now time.Time) error {
	_, err := tx.Exec(ctx, `
		UPDATE auth."users"
		   SET name = CASE WHEN $2 <> '' THEN $2 ELSE name END,
		       picture_url = CASE WHEN $3 <> '' THEN $3 ELSE picture_url END,
		       updated_at = $4
		 WHERE id = $1`,
		userID, identity.Name, identity.PictureURL, now,
	)
	if err != nil {
		return fmt.Errorf("auth: update user profile: %w", err)
	}
	return nil
}

func mapPGError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}

	switch pgErr.Code {
	case "23514":
		return fmt.Errorf("%w: %s", domain.ErrInvalidInput, pgErr.ConstraintName)
	case "23505":
		switch pgErr.ConstraintName {
		case "user_identities_user_provider_uk", "user_identities_provider_user_uk":
			return fmt.Errorf("%w: %s", domain.ErrIdentityConflict, pgErr.ConstraintName)
		default:
			return fmt.Errorf("%w: %s", domain.ErrConflict, pgErr.ConstraintName)
		}
	default:
		return err
	}
}
