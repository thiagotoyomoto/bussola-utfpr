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

// Postgres implementa domain.UserRepository sobre as tabelas users e
// user_identities. O upsert inteiro roda em uma transação.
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
		INSERT INTO "users" (id, email, name, picture_url, created_at, updated_at)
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
		  FROM "users"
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

func findByProvider(ctx context.Context, tx pgx.Tx, provider, providerUserID string) (domain.User, error) {
	var (
		user      domain.User
		updatedAt *time.Time
	)
	err := tx.QueryRow(ctx, `
		SELECT u.id, u.email, u.name, COALESCE(u.picture_url, ''), u.created_at, u.updated_at
		  FROM "users" u
		  JOIN user_identities i ON i.user_id = u.id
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
		  FROM "users"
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
		INSERT INTO user_identities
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
		UPDATE user_identities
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
		UPDATE "users"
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
	if pgErr.Code != "23505" {
		return err
	}

	switch pgErr.ConstraintName {
	case "user_identities_user_provider_uk", "user_identities_provider_user_uk":
		return fmt.Errorf("%w: %s", domain.ErrIdentityConflict, pgErr.ConstraintName)
	default:
		return fmt.Errorf("%w: %s", domain.ErrConflict, pgErr.ConstraintName)
	}
}
