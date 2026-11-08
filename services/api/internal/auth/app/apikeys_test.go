package app

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

type stubApiKeys struct {
	resolveHash string
	resolved    *domain.ResolvedApiKey
	resolveErr  error

	createUserID uuid.UUID
	createInput  domain.ApiKeyCreate
	created      *domain.ApiKeyCreated
	createErr    error

	listUserID uuid.UUID
	list       []domain.ApiKey
	listErr    error

	revokeUserID uuid.UUID
	revokeID     uuid.UUID
	revokeErr    error
}

func (s *stubApiKeys) Create(_ context.Context, userID uuid.UUID, input domain.ApiKeyCreate) (*domain.ApiKeyCreated, error) {
	s.createUserID = userID
	s.createInput = input
	return s.created, s.createErr
}

func (s *stubApiKeys) ListByUser(_ context.Context, userID uuid.UUID) ([]domain.ApiKey, error) {
	s.listUserID = userID
	return s.list, s.listErr
}

func (s *stubApiKeys) Revoke(_ context.Context, userID, apiKeyID uuid.UUID) error {
	s.revokeUserID = userID
	s.revokeID = apiKeyID
	return s.revokeErr
}

func (s *stubApiKeys) ResolveByHash(_ context.Context, tokenHash string) (*domain.ResolvedApiKey, error) {
	s.resolveHash = tokenHash
	return s.resolved, s.resolveErr
}

func newTestApiKeyService(t *testing.T, users *stubUsers, keys *stubApiKeys) *ApiKeyService {
	t.Helper()
	svc, err := NewApiKeyService(users, keys)
	if err != nil {
		t.Fatalf("NewApiKeyService() error = %v", err)
	}
	return svc
}

func TestResolveHashesTokenBeforeLookup(t *testing.T) {
	user := domain.User{ID: testUserID, Email: "admin@utfpr.edu.br"}
	keys := &stubApiKeys{resolved: &domain.ResolvedApiKey{User: user}}
	svc := newTestApiKeyService(t, &stubUsers{}, keys)

	got, err := svc.Resolve(context.Background(), "  bussola_segredo  ")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if got.ID != testUserID {
		t.Fatalf("user id = %s", got.ID)
	}
	if keys.resolveHash != domain.HashToken("bussola_segredo") {
		t.Fatalf("hash = %q; esperava o SHA-256 do token", keys.resolveHash)
	}
	if keys.resolveHash == "bussola_segredo" {
		t.Fatal("o segredo em claro não pode chegar ao repositório")
	}
}

func TestResolveRejectsEmptyAndInvalidTokensGenerically(t *testing.T) {
	keys := &stubApiKeys{resolveErr: domain.ErrUnauthorized}
	svc := newTestApiKeyService(t, &stubUsers{}, keys)

	if _, err := svc.Resolve(context.Background(), "   "); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("token vazio = %v; esperava ErrUnauthorized", err)
	}
	if keys.resolveHash != "" {
		t.Fatal("repositório não pode ser consultado para token vazio")
	}

	if _, err := svc.Resolve(context.Background(), "bussola_desconhecida"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("token desconhecido = %v; esperava ErrUnauthorized", err)
	}
}

func TestResolveRejectsNilUser(t *testing.T) {
	keys := &stubApiKeys{resolved: &domain.ResolvedApiKey{}}
	svc := newTestApiKeyService(t, &stubUsers{}, keys)

	if _, err := svc.Resolve(context.Background(), "bussola_x"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("error = %v; esperava ErrUnauthorized", err)
	}
}

func TestCreateRequiresLocalPasswordAccount(t *testing.T) {
	user := &domain.User{ID: testUserID, Email: "admin@utfpr.edu.br"}
	keys := &stubApiKeys{created: &domain.ApiKeyCreated{Token: "bussola_segredo"}}

	// Conta local (tem hash em user_passwords) pode emitir.
	users := &stubUsers{passwordHash: "encoded-hash"}
	svc := newTestApiKeyService(t, users, keys)
	input := domain.ApiKeyCreate{Name: "deploy"}
	created, err := svc.Create(context.Background(), user, input)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.Token != "bussola_segredo" {
		t.Fatalf("token = %q", created.Token)
	}
	if keys.createUserID != testUserID || keys.createInput.Name != "deploy" {
		t.Fatalf("Create não recebeu usuário/input esperados: %s %+v", keys.createUserID, keys.createInput)
	}

	// Conta sem senha (ex. Google) não pode emitir.
	keys = &stubApiKeys{created: &domain.ApiKeyCreated{Token: "nao-deveria"}}
	svc = newTestApiKeyService(t, &stubUsers{}, keys)
	if _, err := svc.Create(context.Background(), user, input); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("Create sem senha = %v; esperava ErrForbidden", err)
	}
	if keys.createUserID != uuid.Nil {
		t.Fatal("repositório de keys não pode ser chamado sem conta local")
	}
}

func TestCreatePropagatesRepositoryErrors(t *testing.T) {
	user := &domain.User{ID: testUserID}
	users := &stubUsers{passwordHash: "encoded-hash", hashErr: nil}

	t.Run("password lookup", func(t *testing.T) {
		svc := newTestApiKeyService(t, &stubUsers{hashErr: errors.New("db down")}, &stubApiKeys{})
		if _, err := svc.Create(context.Background(), user, domain.ApiKeyCreate{Name: "x"}); err == nil {
			t.Fatal("Create() error = nil, want repository error")
		}
	})

	t.Run("key creation", func(t *testing.T) {
		keys := &stubApiKeys{createErr: domain.ErrInvalidInput}
		svc := newTestApiKeyService(t, users, keys)
		if _, err := svc.Create(context.Background(), user, domain.ApiKeyCreate{Name: " "}); !errors.Is(err, domain.ErrInvalidInput) {
			t.Fatalf("Create() error = %v; esperava ErrInvalidInput", err)
		}
	})
}

func TestListAndRevokeUseAuthenticatedUser(t *testing.T) {
	user := &domain.User{ID: testUserID}
	keyID := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	keys := &stubApiKeys{list: []domain.ApiKey{{ID: keyID, UserID: testUserID}}}
	svc := newTestApiKeyService(t, &stubUsers{}, keys)

	list, err := svc.List(context.Background(), user)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(list) != 1 || keys.listUserID != testUserID {
		t.Fatalf("List inesperada: %+v (userID=%s)", list, keys.listUserID)
	}

	if err := svc.Revoke(context.Background(), user, keyID); err != nil {
		t.Fatalf("Revoke() error = %v", err)
	}
	if keys.revokeUserID != testUserID || keys.revokeID != keyID {
		t.Fatalf("Revoke inesperada: user=%s key=%s", keys.revokeUserID, keys.revokeID)
	}
}

func TestApiKeyServiceRejectsMissingUser(t *testing.T) {
	svc := newTestApiKeyService(t, &stubUsers{}, &stubApiKeys{})

	if _, err := svc.Create(context.Background(), nil, domain.ApiKeyCreate{Name: "x"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("Create(nil) = %v; esperava ErrUnauthorized", err)
	}
	if _, err := svc.List(context.Background(), nil); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("List(nil) = %v; esperava ErrUnauthorized", err)
	}
	if err := svc.Revoke(context.Background(), nil, uuid.Nil); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("Revoke(nil) = %v; esperava ErrUnauthorized", err)
	}
}

func TestNewApiKeyServiceRequiresDependencies(t *testing.T) {
	if _, err := NewApiKeyService(nil, &stubApiKeys{}); err == nil {
		t.Fatal("NewApiKeyService(nil, keys) error = nil")
	}
	if _, err := NewApiKeyService(&stubUsers{}, nil); err == nil {
		t.Fatal("NewApiKeyService(users, nil) error = nil")
	}
}
