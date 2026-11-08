package app

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

// ApiKeyService orquestra a resolução Bearer e a gestão das API Keys
// administrativas. Keys são emitidas apenas para contas locais de e-mail/senha
// (que por convenção de uso são `admin`); o vínculo com privilégio não existe
// no banco nem em escopos granulares — a key herda o acesso do usuário dono.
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

// Resolve autentica um token Bearer apresentado. O token em claro é hasheado
// antes do lookup; keys desconhecidas, revogadas ou expiradas devolvem
// ErrUnauthorized, sem distinguir o motivo.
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

// Create emite uma key para o usuário autenticado, desde que ele seja uma
// conta local de e-mail/senha. O segredo em claro aparece uma única vez no
// resultado; listagens nunca o incluem.
func (s *ApiKeyService) Create(ctx context.Context, user *domain.User, input domain.ApiKeyCreate) (*domain.ApiKeyCreated, error) {
	if user == nil || user.ID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	// A emissão é restrita a contas locais: presença de senha é a marca de
	// usuário de e-mail/senha. Sem constraint equivalente no banco.
	if _, err := s.users.GetPasswordHash(ctx, user.ID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrForbidden
		}
		return nil, err
	}
	return s.keys.Create(ctx, user.ID, input)
}

// List devolve as keys do usuário autenticado, sem hash nem segredo.
func (s *ApiKeyService) List(ctx context.Context, user *domain.User) ([]domain.ApiKey, error) {
	if user == nil || user.ID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	return s.keys.ListByUser(ctx, user.ID)
}

// Revoke faz o soft-delete de uma key do próprio usuário. Key inexistente ou
// de outro dono devolve ErrNotFound, sem revelar a existência.
func (s *ApiKeyService) Revoke(ctx context.Context, user *domain.User, keyID uuid.UUID) error {
	if user == nil || user.ID == uuid.Nil {
		return domain.ErrUnauthorized
	}
	return s.keys.Revoke(ctx, user.ID, keyID)
}
