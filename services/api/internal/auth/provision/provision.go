package provision

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
	"br.edu.utfpr.bussola/api/internal/auth/policy"
)

const MinPasswordLength = 12

var (
	ErrInvalidEmail = errors.New("provision: email not allowed")

	ErrWeakPassword = errors.New("provision: password does not meet complexity requirements")
)

type UserStore interface {
	UpsertPasswordUser(
		ctx context.Context,
		email string,
		name string,
		newUserID uuid.UUID,
		hash string,
		now time.Time,
	) (domain.User, bool, error)
}

type Service struct {
	store  UserStore
	hasher domain.PasswordHasher
	ids    domain.IDGenerator
	policy *policy.EmailDomains
	now    func() time.Time
}

type Result struct {
	User    domain.User
	Created bool
}

func New(
	store UserStore,
	hasher domain.PasswordHasher,
	ids domain.IDGenerator,
	allowedDomains []string,
) (*Service, error) {
	if store == nil {
		return nil, errors.New("provision: user store is required")
	}
	if hasher == nil {
		return nil, errors.New("provision: password hasher is required")
	}
	if ids == nil {
		return nil, errors.New("provision: id generator is required")
	}
	if len(allowedDomains) == 0 {
		return nil, errors.New("provision: at least one allowed email domain is required")
	}
	return &Service{
		store:  store,
		hasher: hasher,
		ids:    ids,
		policy: policy.NewEmailDomains(allowedDomains, true),
		now:    time.Now,
	}, nil
}

func (s *Service) Provision(ctx context.Context, email, name string, password []byte) (Result, error) {
	email = normalizeEmail(email)
	if email == "" {
		return Result{}, ErrInvalidEmail
	}
	if err := s.policy.Validate(domain.Identity{Email: email, EmailVerified: true}); err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrInvalidEmail, err)
	}
	if err := ValidatePassword(password); err != nil {
		return Result{}, err
	}

	name = strings.TrimSpace(name)
	if name == "" {
		name = defaultName(email)
	}

	encodedHash, err := s.hasher.Hash(string(password))
	if err != nil {
		return Result{}, fmt.Errorf("provision: hash password: %w", err)
	}

	user, created, err := s.store.UpsertPasswordUser(
		ctx,
		email,
		name,
		s.ids.New(),
		encodedHash,
		s.now().UTC(),
	)
	if err != nil {
		return Result{}, err
	}
	return Result{User: user, Created: created}, nil
}

func ValidatePassword(password []byte) error {
	if utf8.RuneCount(password) < MinPasswordLength {
		return fmt.Errorf("%w: mínimo de %d caracteres", ErrWeakPassword, MinPasswordLength)
	}
	return nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func defaultName(email string) string {
	if local, _, found := strings.Cut(email, "@"); found && local != "" {
		return local
	}
	return email
}
