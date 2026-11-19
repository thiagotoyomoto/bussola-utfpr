package app

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

type ApiKeyService struct {
	users domain.UserRepository
	keys  domain.ApiKeyRepository
}

func NewApiKeyService(users domain.UserRepository, keys domain.ApiKeyRepository) (*ApiKeyService, error) {
	if users == nil {
		return nil, errors.New("auth: user repository is required for api keys")
	}
	if keys == nil {
		return nil, errors.New("auth: api key repository is required")
	}
	return &ApiKeyService{users: users, keys: keys}, nil
}

func (s *ApiKeyService) Resolve(ctx context.Context, token string) (*domain.User, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, domain.ErrUnauthorized
	}

	resolved, err := s.keys.ResolveByHash(ctx, domain.HashToken(token))
	if err != nil {
		if errors.Is(err, domain.ErrUnauthorized) {
			return nil, domain.ErrUnauthorized
		}
		return nil, err
	}
	if resolved == nil || resolved.User.ID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	return &resolved.User, nil
}

func (s *ApiKeyService) Create(ctx context.Context, user *domain.User, input domain.ApiKeyCreate) (*domain.ApiKeyCreated, error) {
	if user == nil || user.ID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}

	if _, err := s.users.GetPasswordHash(ctx, user.ID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrForbidden
		}
		return nil, err
	}
	return s.keys.Create(ctx, user.ID, input)
}

func (s *ApiKeyService) List(ctx context.Context, user *domain.User) ([]domain.ApiKey, error) {
	if user == nil || user.ID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	return s.keys.ListByUser(ctx, user.ID)
}

func (s *ApiKeyService) Revoke(ctx context.Context, user *domain.User, keyID uuid.UUID) error {
	if user == nil || user.ID == uuid.Nil {
		return domain.ErrUnauthorized
	}
	return s.keys.Revoke(ctx, user.ID, keyID)
}
