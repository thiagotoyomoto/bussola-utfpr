package auth

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
	"br.edu.utfpr.bussola/api/internal/auth/rbac"
)

type bootstrapUsers struct {
	byEmail     map[string]domain.User
	upsertCalls int
	getErr      error
}

func (s *bootstrapUsers) UpsertFromProvider(context.Context, domain.Identity, uuid.UUID, time.Time) (domain.User, error) {
	s.upsertCalls++
	return domain.User{}, errors.New("bootstrap não deve criar usuários")
}

func (s *bootstrapUsers) GetByID(context.Context, uuid.UUID) (*domain.User, error) {
	return nil, domain.ErrNotFound
}

func (s *bootstrapUsers) GetByEmail(_ context.Context, email string) (*domain.User, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	user, ok := s.byEmail[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &user, nil
}

func (s *bootstrapUsers) GetPasswordHash(context.Context, uuid.UUID) (string, error) {
	return "", domain.ErrNotFound
}

func (s *bootstrapUsers) SetPasswordHash(context.Context, uuid.UUID, string, time.Time) error {
	return errors.New("não esperado")
}

type bootstrapAuthorizer struct {
	roles      map[string]map[string]struct{}
	grantCalls int
}

func newBootstrapAuthorizer() *bootstrapAuthorizer {
	return &bootstrapAuthorizer{roles: make(map[string]map[string]struct{})}
}

func (a *bootstrapAuthorizer) HasRole(_ context.Context, subject, role string) (bool, error) {
	_, ok := a.roles[subject][role]
	return ok, nil
}

func (a *bootstrapAuthorizer) Grant(_ context.Context, subject, role string) error {
	a.grantCalls++
	if a.roles[subject] == nil {
		a.roles[subject] = make(map[string]struct{})
	}
	a.roles[subject][role] = struct{}{}
	return nil
}

func (a *bootstrapAuthorizer) Revoke(_ context.Context, subject, role string) error {
	delete(a.roles[subject], role)
	return nil
}

func (a *bootstrapAuthorizer) RolesFor(context.Context, string) ([]string, error) {
	return nil, nil
}

func (a *bootstrapAuthorizer) EnsureBaseRole(context.Context, string, string) error {
	return nil
}

func TestParseAdminEmailsNormalizesAndIgnoresEmpty(t *testing.T) {
	got := ParseAdminEmails(" Admin@UTFPR.edu.br , faltante@utfpr.edu.br, fora@gmail.com, ,ADMIN@utfpr.edu.br,")
	want := []string{
		"admin@utfpr.edu.br",
		"faltante@utfpr.edu.br",
		"fora@gmail.com",
	}
	if len(got) != len(want) {
		t.Fatalf("ParseAdminEmails() = %v; esperava %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ParseAdminEmails()[%d] = %q; esperava %q", i, got[i], want[i])
		}
	}
}

func TestBootstrapAdminsGrantsOnlyExistingAllowedEmailsIdempotently(t *testing.T) {
	ctx := context.Background()
	existingID := uuid.Must(uuid.NewV7())
	users := &bootstrapUsers{byEmail: map[string]domain.User{
		"admin@utfpr.edu.br": {
			ID:    existingID,
			Email: "Admin@UTFPR.edu.br",
		},
	}}
	authz := newBootstrapAuthorizer()

	var logs bytes.Buffer
	cfg := AdminBootstrapConfig{
		Users:               users,
		Authorizer:          authz,
		AllowedEmailDomains: []string{"utfpr.edu.br"},
		Emails: ParseAdminEmails(
			" Admin@UTFPR.edu.br , faltante@utfpr.edu.br, fora@gmail.com, ",
		),
		Logger: log.New(&logs, "", 0),
	}

	if err := BootstrapAdmins(ctx, cfg); err != nil {
		t.Fatalf("BootstrapAdmins() error = %v", err)
	}

	if users.upsertCalls != 0 {
		t.Fatalf("bootstrap criou/atualizou %d usuários; não deveria criar nenhum", users.upsertCalls)
	}
	if _, ok := authz.roles[existingID.String()][rbac.RoleAdmin]; !ok {
		t.Fatalf("usuário existente não recebeu admin: %v", authz.roles)
	}
	if len(authz.roles) != 1 {
		t.Fatalf("bootstrap concedeu roles a subjects inesperados: %v", authz.roles)
	}
	if authz.grantCalls != 1 {
		t.Fatalf("grantCalls = %d; esperava 1", authz.grantCalls)
	}

	logText := logs.String()
	for _, fragment := range []string{
		"role admin concedida",
		`"faltante@utfpr.edu.br" não encontrado`,
		`"fora@gmail.com" recusado`,
	} {
		if !strings.Contains(logText, fragment) {
			t.Fatalf("log não contém %q:\n%s", fragment, logText)
		}
	}

	// Um segundo boot não deve adicionar nova grouping policy.
	if err := BootstrapAdmins(ctx, cfg); err != nil {
		t.Fatalf("BootstrapAdmins() no segundo boot: %v", err)
	}
	if authz.grantCalls != 1 {
		t.Fatalf("grantCalls após segundo boot = %d; esperava 1 (idempotência)", authz.grantCalls)
	}
	if !strings.Contains(logs.String(), `"admin@utfpr.edu.br" já possui a role admin`) {
		t.Fatalf("segundo boot não registrou role já existente:\n%s", logs.String())
	}
}

func TestBootstrapAdminsDoesNotAbortBootOnLookupFailure(t *testing.T) {
	users := &bootstrapUsers{
		byEmail: map[string]domain.User{},
		getErr:  errors.New("db indisponível"),
	}
	authz := newBootstrapAuthorizer()

	var logs bytes.Buffer
	err := BootstrapAdmins(context.Background(), AdminBootstrapConfig{
		Users:               users,
		Authorizer:          authz,
		AllowedEmailDomains: []string{"utfpr.edu.br"},
		Emails:              []string{"admin@utfpr.edu.br"},
		Logger:              log.New(&logs, "", 0),
	})
	if err != nil {
		t.Fatalf("BootstrapAdmins() não deveria derrubar o boot: %v", err)
	}
	if authz.grantCalls != 0 {
		t.Fatalf("grantCalls = %d; esperava 0", authz.grantCalls)
	}
	if !strings.Contains(logs.String(), "db indisponível") {
		t.Fatalf("falha não ficou visível no log:\n%s", logs.String())
	}
}

func TestBootstrapAdminsRequiresDependencies(t *testing.T) {
	if err := BootstrapAdmins(context.Background(), AdminBootstrapConfig{}); err == nil {
		t.Fatal("BootstrapAdmins() sem dependências = nil; esperava erro")
	}
}
