package transport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/app"
	"br.edu.utfpr.bussola/api/internal/auth/domain"
	"br.edu.utfpr.bussola/api/internal/auth/rbac"
)

var (
	roleCallerID = uuid.MustParse("00000000-0000-0000-0000-0000000000c1")
	roleTargetID = uuid.MustParse("00000000-0000-0000-0000-0000000000c2")
	roleGhostID  = uuid.MustParse("00000000-0000-0000-0000-0000000000c3")
)

// fakeRoleUsers implementa domain.UserRepository para os testes de transporte.
// Apenas GetByID é exercitado pelo caso de uso de roles; as demais operações
// devolvem ErrNotFound para deixar explícito que não são usadas.
type fakeRoleUsers struct {
	users map[uuid.UUID]domain.User
}

func (f *fakeRoleUsers) UpsertFromProvider(context.Context, domain.Identity, uuid.UUID, time.Time) (domain.User, error) {
	return domain.User{}, domain.ErrNotFound
}

func (f *fakeRoleUsers) GetByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	user, ok := f.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &user, nil
}

func (f *fakeRoleUsers) GetByEmail(context.Context, string) (*domain.User, error) {
	return nil, domain.ErrNotFound
}

func (f *fakeRoleUsers) GetPasswordHash(context.Context, uuid.UUID) (string, error) {
	return "", domain.ErrNotFound
}

func (f *fakeRoleUsers) SetPasswordHash(context.Context, uuid.UUID, string, time.Time) error {
	return nil
}

// fakeRoleAuthorizer implementa rbac.Authorizer em memória. Ele é usado tanto
// pelo middleware requireAdmin (HasRole do chamador) quanto pelo caso de uso
// real (invariantes de grant/revoke).
type fakeRoleAuthorizer struct {
	roles map[string]map[string]struct{}
}

func newFakeRoleAuthorizer() *fakeRoleAuthorizer {
	return &fakeRoleAuthorizer{roles: make(map[string]map[string]struct{})}
}

func (f *fakeRoleAuthorizer) set(subject string, roles ...string) {
	set := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		set[role] = struct{}{}
	}
	f.roles[subject] = set
}

func (f *fakeRoleAuthorizer) subjectRoles(subject string) map[string]struct{} {
	set, ok := f.roles[subject]
	if !ok {
		set = make(map[string]struct{})
		f.roles[subject] = set
	}
	return set
}

func (f *fakeRoleAuthorizer) HasRole(_ context.Context, subject, role string) (bool, error) {
	_, ok := f.subjectRoles(subject)[role]
	return ok, nil
}

func (f *fakeRoleAuthorizer) Grant(_ context.Context, subject, role string) error {
	f.subjectRoles(subject)[role] = struct{}{}
	return nil
}

func (f *fakeRoleAuthorizer) Revoke(_ context.Context, subject, role string) error {
	delete(f.subjectRoles(subject), role)
	return nil
}

func (f *fakeRoleAuthorizer) RolesFor(_ context.Context, subject string) ([]string, error) {
	return f.snapshot(subject), nil
}

func (f *fakeRoleAuthorizer) EnsureBaseRole(_ context.Context, subject, baseRole string) error {
	f.subjectRoles(subject)[baseRole] = struct{}{}
	return nil
}

func (f *fakeRoleAuthorizer) snapshot(subject string) []string {
	set := f.subjectRoles(subject)
	roles := make([]string, 0, len(set))
	for role := range set {
		roles = append(roles, role)
	}
	sort.Strings(roles)
	return roles
}

func newRolesTestHandler(t *testing.T, users domain.UserRepository, authz rbac.Authorizer, caller *domain.User) *http.ServeMux {
	t.Helper()

	svc := &fakeService{user: caller}
	if caller == nil {
		svc.currentErr = domain.ErrUnauthorized
	}
	roles, err := app.NewRoleService(users, authz)
	if err != nil {
		t.Fatalf("NewRoleService: %v", err)
	}
	handler := NewHandler(svc, nil, roles, authz, Config{
		PostLoginURL:    "/app",
		PostErrorURL:    "/login",
		PasswordEnabled: true,
	})
	mux := http.NewServeMux()
	handler.Register(mux)
	return mux
}

func rolesFixture(t *testing.T, targetRoles ...string) (*fakeRoleUsers, *fakeRoleAuthorizer, *http.ServeMux) {
	t.Helper()

	users := &fakeRoleUsers{users: map[uuid.UUID]domain.User{
		roleCallerID: {ID: roleCallerID, Email: "admin@utfpr.edu.br", Name: "Admin"},
		roleTargetID: {ID: roleTargetID, Email: "alvo@utfpr.edu.br", Name: "Alvo"},
	}}
	authz := newFakeRoleAuthorizer()
	authz.set(roleCallerID.String(), rbac.RoleAdmin)
	authz.set(roleTargetID.String(), targetRoles...)
	caller := &domain.User{ID: roleCallerID, Email: "admin@utfpr.edu.br", Name: "Admin"}
	return users, authz, newRolesTestHandler(t, users, authz, caller)
}

func doRoleRequest(t *testing.T, mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, path, reader))
	return rec
}

func decodeAdminRoles(t *testing.T, rec *httptest.ResponseRecorder) adminRolesResponse {
	t.Helper()
	var payload adminRolesResponse
	if err := decodeJSON(rec, &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return payload
}

func assertRoleSet(t *testing.T, got []string, want ...string) {
	t.Helper()
	sort.Strings(want)
	if len(got) != len(want) {
		t.Fatalf("roles = %v; esperava %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("roles = %v; esperava %v", got, want)
		}
	}
}

func TestAdminRoleEndpointsRequireAuthentication(t *testing.T) {
	users := &fakeRoleUsers{users: map[uuid.UUID]domain.User{
		roleTargetID: {ID: roleTargetID, Email: "alvo@utfpr.edu.br"},
	}}
	authz := newFakeRoleAuthorizer()
	authz.set(roleTargetID.String(), rbac.RoleStudent)
	mux := newRolesTestHandler(t, users, authz, nil)

	before := authz.snapshot(roleTargetID.String())

	cases := []struct {
		method string
		path   string
		body   string
	}{
		{method: http.MethodGet, path: "/auth/v1/admin/roles?user_id=" + roleTargetID.String()},
		{method: http.MethodPost, path: "/auth/v1/admin/roles/grant", body: `{"user_id":"` + roleTargetID.String() + `","role":"admin"}`},
		{method: http.MethodPost, path: "/auth/v1/admin/roles/revoke", body: `{"user_id":"` + roleTargetID.String() + `","role":"student"}`},
	}

	for _, tc := range cases {
		rec := doRoleRequest(t, mux, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s: status = %d, want %d", tc.method, tc.path, rec.Code, http.StatusUnauthorized)
		}
	}

	assertRoleSet(t, authz.snapshot(roleTargetID.String()), before...)
}

func TestAdminRoleEndpointsRequireAdmin(t *testing.T) {
	users := &fakeRoleUsers{users: map[uuid.UUID]domain.User{
		roleCallerID: {ID: roleCallerID, Email: "professor@utfpr.edu.br"},
		roleTargetID: {ID: roleTargetID, Email: "alvo@utfpr.edu.br"},
	}}
	authz := newFakeRoleAuthorizer()
	authz.set(roleCallerID.String(), rbac.RoleProfessor)
	authz.set(roleTargetID.String(), rbac.RoleStudent)
	caller := &domain.User{ID: roleCallerID, Email: "professor@utfpr.edu.br"}
	mux := newRolesTestHandler(t, users, authz, caller)

	before := authz.snapshot(roleTargetID.String())

	cases := []struct {
		method string
		path   string
		body   string
	}{
		{method: http.MethodGet, path: "/auth/v1/admin/roles?user_id=" + roleTargetID.String()},
		{method: http.MethodPost, path: "/auth/v1/admin/roles/grant", body: `{"user_id":"` + roleTargetID.String() + `","role":"admin"}`},
		{method: http.MethodPost, path: "/auth/v1/admin/roles/revoke", body: `{"user_id":"` + roleTargetID.String() + `","role":"student"}`},
	}

	for _, tc := range cases {
		rec := doRoleRequest(t, mux, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s: status = %d, want %d", tc.method, tc.path, rec.Code, http.StatusForbidden)
		}
	}

	assertRoleSet(t, authz.snapshot(roleTargetID.String()), before...)
}

func TestAdminCanListGrantAndRevokeRoles(t *testing.T) {
	_, authz, mux := rolesFixture(t, rbac.RoleProfessor)

	rec := doRoleRequest(t, mux, http.MethodGet, "/auth/v1/admin/roles?user_id="+roleTargetID.String(), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("listar: status = %d, want %d; body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	payload := decodeAdminRoles(t, rec)
	if payload.UserID != roleTargetID.String() {
		t.Fatalf("user_id = %q", payload.UserID)
	}
	assertRoleSet(t, payload.Roles, rbac.RoleProfessor)

	// grant tcc-professor garante professor (já presente) e acumula com admin.
	for _, role := range []string{rbac.RoleTCCProfessor, rbac.RoleCoordinator, rbac.RoleAdmin} {
		rec = doRoleRequest(t, mux, http.MethodPost, "/auth/v1/admin/roles/grant",
			`{"user_id":"`+roleTargetID.String()+`","role":"`+role+`"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("grant %s: status = %d, want %d; body=%s", role, rec.Code, http.StatusOK, rec.Body.String())
		}
	}

	assertRoleSet(t, authz.snapshot(roleTargetID.String()),
		rbac.RoleAdmin, rbac.RoleCoordinator, rbac.RoleProfessor, rbac.RoleTCCProfessor)

	// Revogar professor com tcc-professor ativo retorna 400 e não altera nada.
	before := authz.snapshot(roleTargetID.String())
	rec = doRoleRequest(t, mux, http.MethodPost, "/auth/v1/admin/roles/revoke",
		`{"user_id":"`+roleTargetID.String()+`","role":"professor"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("revoke professor com tcc-professor: status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	assertRoleSet(t, authz.snapshot(roleTargetID.String()), before...)

	// Revogar tcc-professor mantém a base professor.
	rec = doRoleRequest(t, mux, http.MethodPost, "/auth/v1/admin/roles/revoke",
		`{"user_id":"`+roleTargetID.String()+`","role":"tcc-professor"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("revoke tcc-professor: status = %d; body=%s", rec.Code, rec.Body.String())
	}
	assertRoleSet(t, authz.snapshot(roleTargetID.String()),
		rbac.RoleAdmin, rbac.RoleCoordinator, rbac.RoleProfessor)

	// Sem outra base, revogar professor viola a última base.
	rec = doRoleRequest(t, mux, http.MethodPost, "/auth/v1/admin/roles/revoke",
		`{"user_id":"`+roleTargetID.String()+`","role":"professor"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("revoke última base: status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	assertRoleSet(t, authz.snapshot(roleTargetID.String()),
		rbac.RoleAdmin, rbac.RoleCoordinator, rbac.RoleProfessor)

	// Roles manuais podem ser revogadas livremente.
	rec = doRoleRequest(t, mux, http.MethodPost, "/auth/v1/admin/roles/revoke",
		`{"user_id":"`+roleTargetID.String()+`","role":"coordinator"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("revoke coordinator: status = %d; body=%s", rec.Code, rec.Body.String())
	}
	assertRoleSet(t, authz.snapshot(roleTargetID.String()), rbac.RoleAdmin, rbac.RoleProfessor)
}

func TestGrantTCCProfessorImpliesProfessor(t *testing.T) {
	// Base student de propósito: a concessão de tcc-professor precisa criar a
	// grouping policy professor sem remover a base existente.
	_, authz, mux := rolesFixture(t, rbac.RoleStudent)

	rec := doRoleRequest(t, mux, http.MethodPost, "/auth/v1/admin/roles/grant",
		`{"user_id":"`+roleTargetID.String()+`","role":"tcc-professor"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rec.Code, rec.Body.String())
	}

	assertRoleSet(t, authz.snapshot(roleTargetID.String()),
		rbac.RoleProfessor, rbac.RoleStudent, rbac.RoleTCCProfessor)

	payload := decodeAdminRoles(t, rec)
	assertRoleSet(t, payload.Roles, rbac.RoleProfessor, rbac.RoleStudent, rbac.RoleTCCProfessor)
}

func TestRevokeBaseRoleAllowedWhenOtherBaseRemains(t *testing.T) {
	_, authz, mux := rolesFixture(t, rbac.RoleStudent, rbac.RoleProfessor)

	rec := doRoleRequest(t, mux, http.MethodPost, "/auth/v1/admin/roles/revoke",
		`{"user_id":"`+roleTargetID.String()+`","role":"student"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("revoke student com professor restante: status = %d; body=%s", rec.Code, rec.Body.String())
	}
	assertRoleSet(t, authz.snapshot(roleTargetID.String()), rbac.RoleProfessor)

	rec = doRoleRequest(t, mux, http.MethodPost, "/auth/v1/admin/roles/revoke",
		`{"user_id":"`+roleTargetID.String()+`","role":"professor"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("revoke última base: status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	assertRoleSet(t, authz.snapshot(roleTargetID.String()), rbac.RoleProfessor)
}

func TestAdminRoleEndpointsValidateInput(t *testing.T) {
	_, authz, mux := rolesFixture(t, rbac.RoleStudent)
	before := authz.snapshot(roleTargetID.String())

	cases := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
	}{
		{name: "list missing user_id", method: http.MethodGet, path: "/auth/v1/admin/roles", wantStatus: http.StatusBadRequest},
		{name: "list invalid user_id", method: http.MethodGet, path: "/auth/v1/admin/roles?user_id=nao-e-uuid", wantStatus: http.StatusBadRequest},
		{name: "list unknown user", method: http.MethodGet, path: "/auth/v1/admin/roles?user_id=" + roleGhostID.String(), wantStatus: http.StatusNotFound},
		{name: "grant malformed json", method: http.MethodPost, path: "/auth/v1/admin/roles/grant", body: `{`, wantStatus: http.StatusBadRequest},
		{name: "grant trailing data", method: http.MethodPost, path: "/auth/v1/admin/roles/grant", body: `{"user_id":"` + roleTargetID.String() + `","role":"admin"}x`, wantStatus: http.StatusBadRequest},
		{name: "grant invalid user_id", method: http.MethodPost, path: "/auth/v1/admin/roles/grant", body: `{"user_id":"nao-e-uuid","role":"admin"}`, wantStatus: http.StatusBadRequest},
		{name: "grant unknown user", method: http.MethodPost, path: "/auth/v1/admin/roles/grant", body: `{"user_id":"` + roleGhostID.String() + `","role":"admin"}`, wantStatus: http.StatusNotFound},
		{name: "grant missing role", method: http.MethodPost, path: "/auth/v1/admin/roles/grant", body: `{"user_id":"` + roleTargetID.String() + `"}`, wantStatus: http.StatusBadRequest},
		{name: "grant guest", method: http.MethodPost, path: "/auth/v1/admin/roles/grant", body: `{"user_id":"` + roleTargetID.String() + `","role":"guest"}`, wantStatus: http.StatusBadRequest},
		{name: "grant unknown role", method: http.MethodPost, path: "/auth/v1/admin/roles/grant", body: `{"user_id":"` + roleTargetID.String() + `","role":"superuser"}`, wantStatus: http.StatusBadRequest},
		{name: "revoke unknown user", method: http.MethodPost, path: "/auth/v1/admin/roles/revoke", body: `{"user_id":"` + roleGhostID.String() + `","role":"student"}`, wantStatus: http.StatusNotFound},
		{name: "revoke unknown role", method: http.MethodPost, path: "/auth/v1/admin/roles/revoke", body: `{"user_id":"` + roleTargetID.String() + `","role":"superuser"}`, wantStatus: http.StatusBadRequest},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doRoleRequest(t, mux, tc.method, tc.path, tc.body)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			assertRoleSet(t, authz.snapshot(roleTargetID.String()), before...)
		})
	}
}
