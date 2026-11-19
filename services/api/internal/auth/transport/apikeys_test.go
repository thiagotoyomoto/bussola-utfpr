package transport

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

var (
	apiKeyUser = &domain.User{
		ID:    uuid.MustParse("00000000-0000-0000-0000-0000000000aa"),
		Email: "admin-api@utfpr.edu.br",
		Name:  "Admin API",
	}
	errInternal = errors.New("database exploded")
)

func TestCreateApiKeyReturnsSecretOnlyOnce(t *testing.T) {
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	keyID := uuid.MustParse("00000000-0000-0000-0000-0000000000bb")
	keys := &fakeApiKeyService{createResult: &domain.ApiKeyCreated{
		ApiKey: domain.ApiKey{
			ID:          keyID,
			UserID:      apiKeyUser.ID,
			Name:        "deploy",
			TokenPrefix: "bussola_abcd",
			CreatedAt:   now,
		},
		Token: "bussola_segredo_unico",
	}}
	mux := newTestHandlerWithKeys(&fakeService{user: apiKeyUser}, keys)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/v1/admin/api-key", strings.NewReader(`{"name":"deploy"}`))
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if !keys.createCalled || keys.createUser == nil || keys.createUser.ID != apiKeyUser.ID {
		t.Fatalf("Create não recebeu o usuário autenticado: %+v", keys.createUser)
	}
	if keys.createInput.Name != "deploy" {
		t.Fatalf("name = %q", keys.createInput.Name)
	}

	var payload apiKeyCreatedResponse
	if err := decodeJSON(rec, &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Token != "bussola_segredo_unico" {
		t.Fatalf("token = %q; o segredo deve aparecer na criação", payload.Token)
	}
	if payload.ID != keyID.String() || payload.TokenPrefix != "bussola_abcd" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
	if payload.Description != nil {
		t.Fatalf("description deveria ser null/nil; veio %q", *payload.Description)
	}
	if payload.ExpiresAt != nil {
		t.Fatalf("expires_at deveria ser null/nil; veio %v", payload.ExpiresAt)
	}
}

func TestCreateApiKeyAcceptsOptionalFields(t *testing.T) {
	description := "pipeline"
	expiresAt := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	keys := &fakeApiKeyService{createResult: &domain.ApiKeyCreated{
		ApiKey: domain.ApiKey{ID: uuid.MustParse("00000000-0000-0000-0000-0000000000bb")},
		Token:  "bussola_segredo",
	}}
	mux := newTestHandlerWithKeys(&fakeService{user: apiKeyUser}, keys)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/v1/admin/api-key", strings.NewReader(
		`{"name":"deploy","description":"pipeline","expires_at":"2026-12-01T00:00:00Z"}`,
	))
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	if keys.createInput.Description == nil || *keys.createInput.Description != description {
		t.Fatalf("description = %v", keys.createInput.Description)
	}
	if keys.createInput.ExpiresAt == nil || !keys.createInput.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("expires_at = %v; esperava %v", keys.createInput.ExpiresAt, expiresAt)
	}
}

func TestCreateApiKeyValidatesInputAndAuthorization(t *testing.T) {
	cases := []struct {
		name       string
		body       string
		createErr  error
		wantStatus int
	}{
		{name: "blank name", body: `{"name":"  "}`, createErr: domain.ErrInvalidInput, wantStatus: http.StatusBadRequest},
		{name: "malformed json", body: `{`, wantStatus: http.StatusBadRequest},
		{name: "missing name", body: `{}`, createErr: domain.ErrInvalidInput, wantStatus: http.StatusBadRequest},
		{name: "trailing data", body: `{"name":"a"}x`, wantStatus: http.StatusBadRequest},
		{name: "non local user", body: `{"name":"a"}`, createErr: domain.ErrForbidden, wantStatus: http.StatusForbidden},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			keys := &fakeApiKeyService{createErr: tc.createErr}
			mux := newTestHandlerWithKeys(&fakeService{user: apiKeyUser}, keys)

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/auth/v1/admin/api-key", strings.NewReader(tc.body))
			mux.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestCreateApiKeyRequiresAuthentication(t *testing.T) {
	keys := &fakeApiKeyService{}
	mux := newTestHandlerWithKeys(&fakeService{currentErr: domain.ErrUnauthorized}, keys)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/v1/admin/api-key", strings.NewReader(`{"name":"deploy"}`))
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if keys.createCalled {
		t.Fatal("Create não pode ser chamado sem autenticação")
	}
}

func TestListApiKeysNeverExposesSecret(t *testing.T) {
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	description := "CI"
	keys := &fakeApiKeyService{listKeys: []domain.ApiKey{
		{
			ID:          uuid.MustParse("00000000-0000-0000-0000-0000000000bb"),
			UserID:      apiKeyUser.ID,
			Name:        "deploy",
			Description: &description,
			TokenPrefix: "bussola_abcd",
			CreatedAt:   now,
			LastUsedAt:  &now,
		},
	}}
	mux := newTestHandlerWithKeys(&fakeService{user: apiKeyUser}, keys)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/v1/admin/api-key", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var payload apiKeyListResponse
	if err := decodeJSON(rec, &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(payload.ApiKeys) != 1 {
		t.Fatalf("lista veio com %d keys", len(payload.ApiKeys))
	}
	if payload.ApiKeys[0].TokenPrefix != "bussola_abcd" {
		t.Fatalf("prefixo = %q", payload.ApiKeys[0].TokenPrefix)
	}
	body := rec.Body.String()
	if strings.Contains(body, `"token":`) || strings.Contains(body, "token_hash") {
		t.Fatalf("listagem expôs segredo/hash: %s", body)
	}
}

func TestListApiKeysReturnsEmptyArray(t *testing.T) {
	keys := &fakeApiKeyService{listKeys: nil}
	mux := newTestHandlerWithKeys(&fakeService{user: apiKeyUser}, keys)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/v1/admin/api-key", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if body := strings.TrimSpace(rec.Body.String()); body != `{"api_keys":[]}` {
		t.Fatalf("corpo = %q; esperava lista vazia como []", body)
	}
}

func TestRevokeApiKeyUsesSoftDeleteAndScopesToUser(t *testing.T) {
	keyID := uuid.MustParse("00000000-0000-0000-0000-0000000000bb")
	keys := &fakeApiKeyService{}
	mux := newTestHandlerWithKeys(&fakeService{user: apiKeyUser}, keys)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/auth/v1/admin/api-key/"+keyID.String(), nil))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusNoContent, rec.Body.String())
	}
	if !keys.revokeCalled || keys.revokeID != keyID {
		t.Fatalf("Revoke não recebeu a key correta: %s", keys.revokeID)
	}
	if keys.revokeUser == nil || keys.revokeUser.ID != apiKeyUser.ID {
		t.Fatalf("Revoke não recebeu o usuário autenticado: %+v", keys.revokeUser)
	}
}

func TestRevokeApiKeyErrors(t *testing.T) {
	keyID := uuid.MustParse("00000000-0000-0000-0000-0000000000bb")

	cases := []struct {
		name       string
		path       string
		revokeErr  error
		wantStatus int
	}{
		{name: "invalid id", path: "/auth/v1/admin/api-key/nao-e-uuid", wantStatus: http.StatusBadRequest},
		{name: "not found", path: "/auth/v1/admin/api-key/" + keyID.String(), revokeErr: domain.ErrNotFound, wantStatus: http.StatusNotFound},
		{name: "internal error", path: "/auth/v1/admin/api-key/" + keyID.String(), revokeErr: errInternal, wantStatus: http.StatusInternalServerError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			keys := &fakeApiKeyService{revokeErr: tc.revokeErr}
			mux := newTestHandlerWithKeys(&fakeService{user: apiKeyUser}, keys)

			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, tc.path, nil))

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestAdminApiKeyRoutesRequireApiKeyService(t *testing.T) {
	mux := newTestHandlerWithKeys(&fakeService{user: apiKeyUser}, nil)

	for _, method := range []string{http.MethodPost, http.MethodGet, http.MethodDelete} {
		rec := httptest.NewRecorder()
		path := "/auth/v1/admin/api-key"
		if method == http.MethodDelete {
			path += "/" + uuid.MustParse("00000000-0000-0000-0000-0000000000bb").String()
		}
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(`{"name":"x"}`)))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s: status = %d, want %d", method, path, rec.Code, http.StatusNotFound)
		}
	}
}
