package app

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
	"br.edu.utfpr.bussola/api/internal/auth/rbac"
	"br.edu.utfpr.bussola/api/internal/contracts"
)

type stubProvider struct {
	name        string
	authRequest domain.AuthRequest
	identity    domain.Identity
	exchangeErr error
	exchanged   bool
}

func (s *stubProvider) Name() string { return s.name }

func (s *stubProvider) AuthCodeURL(req domain.AuthRequest) string {
	s.authRequest = req
	return "https://provider.test/auth?state=" + req.State
}

func (s *stubProvider) Exchange(_ context.Context, _ string, req domain.AuthRequest) (domain.Identity, error) {
	s.exchanged = true
	s.authRequest = req
	return s.identity, s.exchangeErr
}

type stubRegistry struct {
	providers map[string]domain.Provider
}

func (s stubRegistry) Get(name string) (domain.Provider, bool) {
	p, ok := s.providers[name]
	return p, ok
}

type stubUsers struct {
	identity domain.Identity
	newID    uuid.UUID
	now      time.Time
	user     domain.User
	err      error
	getErr   error

	emailUser    *domain.User
	emailErr     error
	lastEmail    string
	passwordHash string
	hashErr      error
}

func (s *stubUsers) UpsertFromProvider(_ context.Context, identity domain.Identity, newUserID uuid.UUID, now time.Time) (domain.User, error) {
	s.identity = identity
	s.newID = newUserID
	s.now = now
	if s.err != nil {
		return domain.User{}, s.err
	}
	if s.user.ID == uuid.Nil {
		s.user = domain.User{
			ID:        newUserID,
			Email:     identity.Email,
			Name:      identity.Name,
			CreatedAt: now,
		}
	}
	return s.user, nil
}

func (s *stubUsers) GetByID(_ context.Context, _ uuid.UUID) (*domain.User, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	return &s.user, nil
}

func (s *stubUsers) GetByEmail(_ context.Context, email string) (*domain.User, error) {
	s.lastEmail = email
	if s.emailErr != nil {
		return nil, s.emailErr
	}
	if s.emailUser == nil {
		return nil, domain.ErrNotFound
	}
	return s.emailUser, nil
}

func (s *stubUsers) GetPasswordHash(_ context.Context, _ uuid.UUID) (string, error) {
	if s.hashErr != nil {
		return "", s.hashErr
	}
	if s.passwordHash == "" {
		return "", domain.ErrNotFound
	}
	return s.passwordHash, nil
}

func (s *stubUsers) SetPasswordHash(_ context.Context, _ uuid.UUID, _ string, _ time.Time) error {
	return nil
}

type stubSessions struct {
	loginCalled  bool
	loginUserID  uuid.UUID
	loginErr     error
	currentID    uuid.UUID
	currentErr   error
	logoutCalled bool
	logoutErr    error
}

func (s *stubSessions) Login(_ context.Context, userID uuid.UUID) error {
	s.loginCalled = true
	s.loginUserID = userID
	return s.loginErr
}

func (s *stubSessions) UserID(_ context.Context) (uuid.UUID, error) {
	return s.currentID, s.currentErr
}

func (s *stubSessions) Logout(_ context.Context) error {
	s.logoutCalled = true
	return s.logoutErr
}

type stubPolicy struct {
	err    error
	called bool
}

func (s *stubPolicy) Validate(domain.Identity) error {
	s.called = true
	return s.err
}

type stubHasher struct {
	hashErr    error
	verifyErr  error
	verified   bool
	gotHash    string
	gotPasswd  string
	hashCalled bool
}

func (s *stubHasher) Hash(_ string) (string, error) {
	s.hashCalled = true
	return "encoded-hash", s.hashErr
}

func (s *stubHasher) Verify(hash, password string) error {
	s.verified = true
	s.gotHash = hash
	s.gotPasswd = password
	return s.verifyErr
}

type stubTokens struct {
	values []string
	index  int
}

func (s *stubTokens) NewToken() (string, error) {
	value := s.values[s.index]
	s.index++
	return value, nil
}

type stubIDs struct {
	id uuid.UUID
}

func (s stubIDs) New() uuid.UUID { return s.id }

var testUserID = uuid.MustParse("00000000-0000-0000-0000-000000000001")

func newTestService(
	provider *stubProvider,
	users *stubUsers,
	sessions *stubSessions,
	policy *stubPolicy,
	tokens *stubTokens,
	now time.Time,
	authorizers ...rbac.Authorizer,
) *Service {
	return NewService(
		users,
		sessions,
		&stubHasher{},
		stubRegistry{providers: map[string]domain.Provider{provider.name: provider}},
		policy,
		tokens,
		stubIDs{id: testUserID},
		func() time.Time { return now },
		firstAuthorizer(authorizers),
		nil,
		nil,
	)
}

func TestBeginReturnsProviderURLAndPendingLogin(t *testing.T) {
	provider := &stubProvider{name: "google"}
	tokens := &stubTokens{values: []string{"state-1", "nonce-1", "verifier-1"}}
	svc := newTestService(provider, &stubUsers{}, &stubSessions{}, &stubPolicy{}, tokens, time.Now())

	got, err := svc.Begin("google")
	if err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	if got.RedirectURL != "https://provider.test/auth?state=state-1" {
		t.Fatalf("RedirectURL = %q", got.RedirectURL)
	}
	if got.Pending.Provider != "google" || got.Pending.State != "state-1" ||
		got.Pending.Nonce != "nonce-1" || got.Pending.PKCEVerifier != "verifier-1" {
		t.Fatalf("unexpected pending login: %+v", got.Pending)
	}
	if provider.authRequest.Nonce != "nonce-1" || provider.authRequest.PKCEVerifier != "verifier-1" {
		t.Fatalf("provider did not receive nonce/PKCE: %+v", provider.authRequest)
	}
}

func TestBeginRejectsUnknownProvider(t *testing.T) {
	svc := newTestService(&stubProvider{name: "google"}, &stubUsers{}, &stubSessions{}, &stubPolicy{}, &stubTokens{}, time.Now())

	_, err := svc.Begin("github")
	if !errors.Is(err, domain.ErrUnknownProvider) {
		t.Fatalf("Begin() error = %v, want ErrUnknownProvider", err)
	}
}

func TestCompleteRejectsStateMismatchBeforeCallingProvider(t *testing.T) {
	provider := &stubProvider{name: "google", identity: validIdentity()}
	sessions := &stubSessions{}
	users := &stubUsers{}
	svc := newTestService(provider, users, sessions, &stubPolicy{}, &stubTokens{}, time.Now())

	_, err := svc.Complete(context.Background(), CompleteInput{
		Provider: "google",
		Code:     "code",
		State:    "tampered",
		Pending: domain.PendingLogin{
			Provider: "google",
			State:    "state-1",
			Nonce:    "nonce-1",
		},
	})
	if !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("Complete() error = %v, want ErrInvalidState", err)
	}
	if provider.exchanged {
		t.Fatal("provider must not be called when state does not match")
	}
	if sessions.loginCalled {
		t.Fatal("session must not be created when state does not match")
	}
}

func TestCompleteRejectsProviderMismatch(t *testing.T) {
	svc := newTestService(&stubProvider{name: "google"}, &stubUsers{}, &stubSessions{}, &stubPolicy{}, &stubTokens{}, time.Now())

	_, err := svc.Complete(context.Background(), CompleteInput{
		Provider: "google",
		Code:     "code",
		State:    "state-1",
		Pending: domain.PendingLogin{
			Provider: "github",
			State:    "state-1",
		},
	})
	if !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("Complete() error = %v, want ErrInvalidState", err)
	}
}

func TestCompleteRejectsEmailOutsidePolicy(t *testing.T) {
	provider := &stubProvider{name: "google", identity: validIdentity()}
	users := &stubUsers{}
	sessions := &stubSessions{}
	policy := &stubPolicy{err: domain.ErrEmailNotAllowed}
	svc := newTestService(provider, users, sessions, policy, &stubTokens{}, time.Now())

	_, err := svc.Complete(context.Background(), validCompleteInput())
	if !errors.Is(err, domain.ErrEmailNotAllowed) {
		t.Fatalf("Complete() error = %v, want ErrEmailNotAllowed", err)
	}
	if !policy.called {
		t.Fatal("policy must be called")
	}
	if users.newID != uuid.Nil {
		t.Fatal("user must not be upserted when policy rejects")
	}
	if sessions.loginCalled {
		t.Fatal("session must not be created when policy rejects")
	}
}

func TestCompleteNormalizesIdentityAndCreatesSession(t *testing.T) {
	provider := &stubProvider{name: "google", identity: domain.Identity{
		ProviderUserID: " sub-1 ",
		Email:          " Aluno@UTFPR.edu.br ",
		EmailVerified:  true,
		Name:           "  Aluno  ",
	}}
	users := &stubUsers{}
	sessions := &stubSessions{}
	now := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	svc := newTestService(provider, users, sessions, &stubPolicy{}, &stubTokens{}, now)

	got, err := svc.Complete(context.Background(), validCompleteInput())
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}

	if users.identity.Provider != "google" {
		t.Fatalf("identity provider = %q", users.identity.Provider)
	}
	if users.identity.ProviderUserID != "sub-1" {
		t.Fatalf("identity sub = %q", users.identity.ProviderUserID)
	}
	if users.identity.Email != "aluno@utfpr.edu.br" {
		t.Fatalf("identity email = %q", users.identity.Email)
	}
	if users.identity.Name != "Aluno" {
		t.Fatalf("identity name = %q", users.identity.Name)
	}
	if users.newID != testUserID {
		t.Fatalf("new user id = %s, want %s", users.newID, testUserID)
	}
	if !users.now.Equal(now) {
		t.Fatalf("now = %s, want %s", users.now, now)
	}
	if !sessions.loginCalled || sessions.loginUserID != testUserID {
		t.Fatalf("session not created for user %s", testUserID)
	}
	if got.User.ID != testUserID {
		t.Fatalf("user id = %s", got.User.ID)
	}
	if provider.authRequest.Nonce != "nonce-1" || provider.authRequest.PKCEVerifier != "verifier-1" {
		t.Fatalf("provider did not receive pending values: %+v", provider.authRequest)
	}
}

func TestCompletePropagatesProviderError(t *testing.T) {
	provider := &stubProvider{name: "google", exchangeErr: errors.New("boom")}
	svc := newTestService(provider, &stubUsers{}, &stubSessions{}, &stubPolicy{}, &stubTokens{}, time.Now())

	if _, err := svc.Complete(context.Background(), validCompleteInput()); err == nil {
		t.Fatal("Complete() error = nil, want provider error")
	}
}

func newPasswordService(
	users *stubUsers,
	sessions *stubSessions,
	policy *stubPolicy,
	hasher *stubHasher,
	authorizers ...rbac.Authorizer,
) *Service {
	return NewService(
		users,
		sessions,
		hasher,
		stubRegistry{},
		policy,
		&stubTokens{},
		stubIDs{id: testUserID},
		time.Now,
		firstAuthorizer(authorizers),
		nil,
		nil,
	)
}

func firstAuthorizer(authorizers []rbac.Authorizer) rbac.Authorizer {
	if len(authorizers) == 0 {
		return nil
	}
	return authorizers[0]
}

func passwordUser() *domain.User {
	return &domain.User{ID: testUserID, Email: "aluno@utfpr.edu.br", Name: "Aluno"}
}

func TestLoginWithPasswordNormalizesEmailAndCreatesSession(t *testing.T) {
	users := &stubUsers{emailUser: passwordUser(), passwordHash: "encoded-hash"}
	sessions := &stubSessions{}
	policy := &stubPolicy{}
	hasher := &stubHasher{}
	svc := newPasswordService(users, sessions, policy, hasher)

	got, err := svc.LoginWithPassword(context.Background(), " Aluno@UTFPR.edu.br ", "senha-correta")
	if err != nil {
		t.Fatalf("LoginWithPassword() error = %v", err)
	}
	if got.ID != testUserID {
		t.Fatalf("user id = %s, want %s", got.ID, testUserID)
	}
	if users.lastEmail != "aluno@utfpr.edu.br" {
		t.Fatalf("lookup email = %q, want normalized", users.lastEmail)
	}
	if !hasher.verified || hasher.gotHash != "encoded-hash" || hasher.gotPasswd != "senha-correta" {
		t.Fatalf("hasher did not verify stored hash: %+v", hasher)
	}
	if !policy.called {
		t.Fatal("email policy must be applied before creating the session")
	}
	if !sessions.loginCalled || sessions.loginUserID != testUserID {
		t.Fatalf("session not created for user %s", testUserID)
	}
}

func TestLoginWithPasswordRejectsWrongPasswordGenerically(t *testing.T) {
	users := &stubUsers{emailUser: passwordUser(), passwordHash: "encoded-hash"}
	sessions := &stubSessions{}
	hasher := &stubHasher{verifyErr: errors.New("hash mismatch")}
	svc := newPasswordService(users, sessions, &stubPolicy{}, hasher)

	_, err := svc.LoginWithPassword(context.Background(), "aluno@utfpr.edu.br", "senha-errada")
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("error = %v, want ErrInvalidCredentials", err)
	}
	if sessions.loginCalled {
		t.Fatal("session must not be created when the password is wrong")
	}
}

func TestLoginWithPasswordRejectsUnknownEmailGenerically(t *testing.T) {
	users := &stubUsers{}
	sessions := &stubSessions{}
	hasher := &stubHasher{}
	svc := newPasswordService(users, sessions, &stubPolicy{}, hasher)

	_, err := svc.LoginWithPassword(context.Background(), "fantasma@utfpr.edu.br", "qualquer-senha")
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("error = %v, want ErrInvalidCredentials", err)
	}
	if hasher.verified {
		t.Fatal("hasher must not be called for an unknown email")
	}
	if sessions.loginCalled {
		t.Fatal("session must not be created when the user does not exist")
	}
}

func TestLoginWithPasswordRejectsAccountWithoutPasswordGenerically(t *testing.T) {
	users := &stubUsers{emailUser: passwordUser()}
	sessions := &stubSessions{}
	hasher := &stubHasher{}
	svc := newPasswordService(users, sessions, &stubPolicy{}, hasher)

	_, err := svc.LoginWithPassword(context.Background(), "aluno@utfpr.edu.br", "qualquer-senha")
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("error = %v, want ErrInvalidCredentials", err)
	}
	if hasher.verified {
		t.Fatal("hasher must not be called when the account has no password")
	}
	if sessions.loginCalled {
		t.Fatal("session must not be created when the account has no password")
	}
}

func TestLoginWithPasswordRejectsEmailOutsidePolicyGenerically(t *testing.T) {
	users := &stubUsers{
		emailUser:    &domain.User{ID: testUserID, Email: "aluno@gmail.com"},
		passwordHash: "encoded-hash",
	}
	sessions := &stubSessions{}
	policy := &stubPolicy{err: domain.ErrEmailNotAllowed}
	svc := newPasswordService(users, sessions, policy, &stubHasher{})

	_, err := svc.LoginWithPassword(context.Background(), "aluno@gmail.com", "senha-correta")
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("error = %v, want ErrInvalidCredentials", err)
	}
	if errors.Is(err, domain.ErrEmailNotAllowed) {
		t.Fatal("domain error must not leak to the caller")
	}
	if !policy.called {
		t.Fatal("email policy must be called")
	}
	if sessions.loginCalled {
		t.Fatal("session must not be created when the email is outside the policy")
	}
}

func TestLoginWithPasswordRejectsEmptyEmailGenerically(t *testing.T) {
	users := &stubUsers{}
	sessions := &stubSessions{}
	svc := newPasswordService(users, sessions, &stubPolicy{}, &stubHasher{})

	_, err := svc.LoginWithPassword(context.Background(), "   ", "senha-correta")
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("error = %v, want ErrInvalidCredentials", err)
	}
	if users.lastEmail != "" {
		t.Fatal("repository must not be queried for an empty email")
	}
	if sessions.loginCalled {
		t.Fatal("session must not be created for an empty email")
	}
}

func TestCurrentUserReturnsUserForValidSession(t *testing.T) {
	users := &stubUsers{user: domain.User{ID: testUserID, Email: "aluno@utfpr.edu.br"}}
	sessions := &stubSessions{currentID: testUserID}
	svc := newTestService(&stubProvider{name: "google"}, users, sessions, &stubPolicy{}, &stubTokens{}, time.Now())

	got, err := svc.CurrentUser(context.Background())
	if err != nil {
		t.Fatalf("CurrentUser() error = %v", err)
	}
	if got.ID != testUserID {
		t.Fatalf("user id = %s", got.ID)
	}
}

func TestCurrentUserRejectsInvalidSession(t *testing.T) {
	sessions := &stubSessions{currentErr: domain.ErrUnauthorized}
	svc := newTestService(&stubProvider{name: "google"}, &stubUsers{}, sessions, &stubPolicy{}, &stubTokens{}, time.Now())

	if _, err := svc.CurrentUser(context.Background()); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("CurrentUser() error = %v, want ErrUnauthorized", err)
	}
}

func TestCurrentUserPrefersContextUser(t *testing.T) {

	sessions := &stubSessions{currentErr: domain.ErrUnauthorized}
	svc := newTestService(&stubProvider{name: "google"}, &stubUsers{}, sessions, &stubPolicy{}, &stubTokens{}, time.Now())

	apiUser := &domain.User{ID: testUserID, Email: "admin-api@utfpr.edu.br"}
	got, err := svc.CurrentUser(domain.WithUser(context.Background(), apiUser))
	if err != nil {
		t.Fatalf("CurrentUser() error = %v", err)
	}
	if got.ID != testUserID || got.Email != apiUser.Email {
		t.Fatalf("user inesperado: %+v", got)
	}
}

func TestCurrentUserMapsDeletedUserToUnauthorized(t *testing.T) {
	users := &stubUsers{getErr: domain.ErrNotFound}
	sessions := &stubSessions{currentID: testUserID}
	svc := newTestService(&stubProvider{name: "google"}, users, sessions, &stubPolicy{}, &stubTokens{}, time.Now())

	if _, err := svc.CurrentUser(context.Background()); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("CurrentUser() error = %v, want ErrUnauthorized", err)
	}
}

func TestLogoutDestroysSession(t *testing.T) {
	sessions := &stubSessions{}
	svc := newTestService(&stubProvider{name: "google"}, &stubUsers{}, sessions, &stubPolicy{}, &stubTokens{}, time.Now())

	if err := svc.Logout(context.Background()); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	if !sessions.logoutCalled {
		t.Fatal("session was not destroyed")
	}
}

type fakeAuthorizer struct {
	roles    map[string]map[string]struct{}
	rolesErr error
	grantErr error
}

func newFakeAuthorizer() *fakeAuthorizer {
	return &fakeAuthorizer{roles: make(map[string]map[string]struct{})}
}

func (f *fakeAuthorizer) subjectRoles(subject string) map[string]struct{} {
	set, ok := f.roles[subject]
	if !ok {
		set = make(map[string]struct{})
		f.roles[subject] = set
	}
	return set
}

func (f *fakeAuthorizer) HasRole(_ context.Context, subject, role string) (bool, error) {
	_, ok := f.subjectRoles(subject)[role]
	return ok, nil
}

func (f *fakeAuthorizer) Grant(_ context.Context, subject, role string) error {
	if f.grantErr != nil {
		return f.grantErr
	}
	f.subjectRoles(subject)[role] = struct{}{}
	return nil
}

func (f *fakeAuthorizer) Revoke(_ context.Context, subject, role string) error {
	delete(f.subjectRoles(subject), role)
	return nil
}

func (f *fakeAuthorizer) RolesFor(_ context.Context, subject string) ([]string, error) {
	if f.rolesErr != nil {
		return nil, f.rolesErr
	}
	set := f.subjectRoles(subject)
	roles := make([]string, 0, len(set))
	for role := range set {
		roles = append(roles, role)
	}
	sort.Strings(roles)
	return roles, nil
}

func TestCurrentRolesReturnsGuestWithoutUser(t *testing.T) {
	authorizer := newFakeAuthorizer()
	sessions := &stubSessions{currentErr: domain.ErrUnauthorized}
	svc := newTestService(&stubProvider{name: "google"}, &stubUsers{}, sessions, &stubPolicy{}, &stubTokens{}, time.Now(), authorizer)

	roles, err := svc.CurrentRoles(context.Background())
	if err != nil {
		t.Fatalf("CurrentRoles() error = %v", err)
	}
	if len(roles) != 1 || roles[0] != rbac.RoleGuest {
		t.Fatalf("roles = %v; esperava [%s]", roles, rbac.RoleGuest)
	}
	if len(authorizer.roles) != 0 {
		t.Fatalf("guest não deve ser persistido: %+v", authorizer.roles)
	}
}

func TestCurrentRolesReturnsSortedRolesForAuthenticatedUser(t *testing.T) {
	authorizer := newFakeAuthorizer()
	if err := authorizer.Grant(context.Background(), testUserID.String(), rbac.RoleTCCProfessor); err != nil {
		t.Fatalf("Grant tcc-professor: %v", err)
	}
	if err := authorizer.Grant(context.Background(), testUserID.String(), rbac.RoleProfessor); err != nil {
		t.Fatalf("Grant professor: %v", err)
	}
	users := &stubUsers{user: domain.User{ID: testUserID, Email: "professor@utfpr.edu.br"}}
	sessions := &stubSessions{currentID: testUserID}
	svc := newTestService(&stubProvider{name: "google"}, users, sessions, &stubPolicy{}, &stubTokens{}, time.Now(), authorizer)

	roles, err := svc.CurrentRoles(context.Background())
	if err != nil {
		t.Fatalf("CurrentRoles() error = %v", err)
	}
	want := []string{rbac.RoleProfessor, rbac.RoleTCCProfessor}
	if len(roles) != len(want) || roles[0] != want[0] || roles[1] != want[1] {
		t.Fatalf("roles = %v; esperava %v", roles, want)
	}
}

func TestLoginAssignsBaseRoleOnlyWhenMissing(t *testing.T) {
	users := &stubUsers{
		emailUser:    &domain.User{ID: testUserID, Email: "aluno@alunos.utfpr.edu.br", Name: "Aluno"},
		passwordHash: "encoded-hash",
	}
	sessions := &stubSessions{}
	authorizer := newFakeAuthorizer()
	svc := newPasswordService(users, sessions, &stubPolicy{}, &stubHasher{}, authorizer)

	if _, err := svc.LoginWithPassword(context.Background(), "aluno@alunos.utfpr.edu.br", "senha-correta"); err != nil {
		t.Fatalf("primeiro login: %v", err)
	}
	roles, _ := authorizer.RolesFor(context.Background(), testUserID.String())
	if len(roles) != 1 || roles[0] != rbac.RoleStudent {
		t.Fatalf("roles após primeiro login = %v; esperava [student]", roles)
	}

	// Edição manual para professor deve persistir: segundo login não reverte.
	authorizer.roles[testUserID.String()] = map[string]struct{}{rbac.RoleProfessor: {}}
	if _, err := svc.LoginWithPassword(context.Background(), "aluno@alunos.utfpr.edu.br", "senha-correta"); err != nil {
		t.Fatalf("segundo login: %v", err)
	}
	roles, _ = authorizer.RolesFor(context.Background(), testUserID.String())
	if len(roles) != 1 || roles[0] != rbac.RoleProfessor {
		t.Fatalf("roles após edição manual = %v; esperava [professor] preservado", roles)
	}
}

func TestCompleteAssignsBaseRoleOnlyWhenMissing(t *testing.T) {
	provider := &stubProvider{name: "google", identity: domain.Identity{
		ProviderUserID: "sub-1",
		Email:          "professor@utfpr.edu.br",
		EmailVerified:  true,
		Name:           "Professor",
	}}
	authorizer := newFakeAuthorizer()
	svc := newTestService(provider, &stubUsers{}, &stubSessions{}, &stubPolicy{}, &stubTokens{}, time.Now(), authorizer)

	if _, err := svc.Complete(context.Background(), validCompleteInput()); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	roles, _ := authorizer.RolesFor(context.Background(), testUserID.String())
	if len(roles) != 1 || roles[0] != rbac.RoleProfessor {
		t.Fatalf("roles após primeiro login = %v; esperava [professor]", roles)
	}

	// Segundo login com o mesmo usuário já com role não deve alterar.
	if _, err := svc.Complete(context.Background(), validCompleteInput()); err != nil {
		t.Fatalf("segundo Complete() error = %v", err)
	}
	roles, _ = authorizer.RolesFor(context.Background(), testUserID.String())
	if len(roles) != 1 || roles[0] != rbac.RoleProfessor {
		t.Fatalf("roles após segundo login = %v; esperava [professor] inalterado", roles)
	}
}

func TestLoginFailsWhenBaseRoleGrantFails(t *testing.T) {
	users := &stubUsers{emailUser: passwordUser(), passwordHash: "encoded-hash"}
	sessions := &stubSessions{}
	authorizer := newFakeAuthorizer()
	authorizer.rolesErr = errors.New("casbin indisponível")
	svc := newPasswordService(users, sessions, &stubPolicy{}, &stubHasher{}, authorizer)

	if _, err := svc.LoginWithPassword(context.Background(), "aluno@utfpr.edu.br", "senha-correta"); err == nil {
		t.Fatal("login deveria falhar quando RolesFor falha")
	}
	if sessions.loginCalled {
		t.Fatal("sessão não deve ser criada quando a role base não pode ser verificada")
	}
}

func validIdentity() domain.Identity {
	return domain.Identity{
		Provider:       "google",
		ProviderUserID: "sub-1",
		Email:          "aluno@utfpr.edu.br",
		EmailVerified:  true,
		Name:           "Aluno",
	}
}

func validCompleteInput() CompleteInput {
	return CompleteInput{
		Provider: "google",
		Code:     "code",
		State:    "state-1",
		Pending: domain.PendingLogin{
			Provider:     "google",
			State:        "state-1",
			Nonce:        "nonce-1",
			PKCEVerifier: "verifier-1",
		},
	}
}

type stubProfessorLookup struct {
	professor *contracts.Professor
	err       error
	calls     int
	lastEmail string
}

func (s *stubProfessorLookup) FindProfessorByEmail(_ context.Context, email string) (*contracts.Professor, error) {
	s.calls++
	s.lastEmail = email
	if s.err != nil {
		return nil, s.err
	}
	return s.professor, nil
}

type stubProfessorUserLinker struct {
	calls       int
	professorID uuid.UUID
	userID      uuid.UUID
	err         error
}

func (s *stubProfessorUserLinker) LinkProfessorUser(_ context.Context, professorID, userID uuid.UUID) error {
	s.calls++
	s.professorID = professorID
	s.userID = userID
	return s.err
}

func TestCompleteProfessorLoginLinksProfessorByEmail(t *testing.T) {
	professorID := uuid.MustParse("00000000-0000-0000-0000-0000000000f1")
	provider := &stubProvider{name: "google", identity: domain.Identity{
		ProviderUserID: "sub-1",
		Email:          "docente@professor.utfpr.edu.br",
		EmailVerified:  true,
		Name:           "Docente",
	}}
	users := &stubUsers{}
	sessions := &stubSessions{}
	authorizer := newFakeAuthorizer()
	lookup := &stubProfessorLookup{professor: &contracts.Professor{
		ID:    professorID,
		Email: "docente@professor.utfpr.edu.br",
	}}
	linker := &stubProfessorUserLinker{}
	svc := newTestService(provider, users, sessions, &stubPolicy{}, &stubTokens{}, time.Now(), authorizer)
	svc.professors = lookup
	svc.professorLinks = linker

	if _, err := svc.Complete(context.Background(), validCompleteInput()); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if lookup.calls != 1 || lookup.lastEmail != "docente@professor.utfpr.edu.br" {
		t.Fatalf("lookup calls/email = %d/%q", lookup.calls, lookup.lastEmail)
	}
	if linker.calls != 1 || linker.professorID != professorID || linker.userID != testUserID {
		t.Fatalf("LinkProfessorUser = %d/%s/%s", linker.calls, linker.professorID, linker.userID)
	}
	if !sessions.loginCalled {
		t.Fatal("session must be created after linking")
	}
}

func TestLoginWithPasswordProfessorLinksProfessorByEmail(t *testing.T) {
	professorID := uuid.MustParse("00000000-0000-0000-0000-0000000000f2")
	users := &stubUsers{
		emailUser:    &domain.User{ID: testUserID, Email: "docente@professor.utfpr.edu.br", Name: "Docente"},
		passwordHash: "encoded-hash",
	}
	sessions := &stubSessions{}
	authorizer := newFakeAuthorizer()
	lookup := &stubProfessorLookup{professor: &contracts.Professor{
		ID:    professorID,
		Email: "docente@professor.utfpr.edu.br",
	}}
	linker := &stubProfessorUserLinker{}
	svc := newPasswordService(users, sessions, &stubPolicy{}, &stubHasher{}, authorizer)
	svc.professors = lookup
	svc.professorLinks = linker

	if _, err := svc.LoginWithPassword(context.Background(), "docente@professor.utfpr.edu.br", "senha-correta"); err != nil {
		t.Fatalf("LoginWithPassword() error = %v", err)
	}
	if lookup.calls != 1 || lookup.lastEmail != "docente@professor.utfpr.edu.br" {
		t.Fatalf("lookup calls/email = %d/%q", lookup.calls, lookup.lastEmail)
	}
	if linker.calls != 1 || linker.professorID != professorID || linker.userID != testUserID {
		t.Fatalf("LinkProfessorUser = %d/%s/%s", linker.calls, linker.professorID, linker.userID)
	}
}

func TestStudentLoginDoesNotLookupProfessor(t *testing.T) {
	users := &stubUsers{
		emailUser:    &domain.User{ID: testUserID, Email: "aluno@alunos.utfpr.edu.br", Name: "Aluno"},
		passwordHash: "encoded-hash",
	}
	authorizer := newFakeAuthorizer()
	lookup := &stubProfessorLookup{professor: &contracts.Professor{ID: uuid.New()}}
	linker := &stubProfessorUserLinker{}
	svc := newPasswordService(users, &stubSessions{}, &stubPolicy{}, &stubHasher{}, authorizer)
	svc.professors = lookup
	svc.professorLinks = linker

	if _, err := svc.LoginWithPassword(context.Background(), "aluno@alunos.utfpr.edu.br", "senha-correta"); err != nil {
		t.Fatalf("LoginWithPassword() error = %v", err)
	}
	if lookup.calls != 0 {
		t.Fatalf("lookup calls = %d; esperava 0 para student", lookup.calls)
	}
	if linker.calls != 0 {
		t.Fatalf("LinkProfessorUser calls = %d; esperava 0", linker.calls)
	}
}

func TestProfessorLoginContinuesWhenProfessorNotFound(t *testing.T) {
	users := &stubUsers{
		emailUser:    &domain.User{ID: testUserID, Email: "docente@utfpr.edu.br", Name: "Docente"},
		passwordHash: "encoded-hash",
	}
	sessions := &stubSessions{}
	authorizer := newFakeAuthorizer()
	lookup := &stubProfessorLookup{err: contracts.ErrProfessorNotFound}
	linker := &stubProfessorUserLinker{}
	svc := newPasswordService(users, sessions, &stubPolicy{}, &stubHasher{}, authorizer)
	svc.professors = lookup
	svc.professorLinks = linker

	if _, err := svc.LoginWithPassword(context.Background(), "docente@utfpr.edu.br", "senha-correta"); err != nil {
		t.Fatalf("LoginWithPassword() error = %v", err)
	}
	if lookup.calls != 1 {
		t.Fatalf("lookup calls = %d; esperava 1", lookup.calls)
	}
	if linker.calls != 0 {
		t.Fatalf("LinkProfessorUser calls = %d; esperava 0", linker.calls)
	}
	if !sessions.loginCalled {
		t.Fatal("login deve continuar quando o docente não é encontrado")
	}
}

func TestProfessorLookupSkipsNonInstitutionalEmail(t *testing.T) {
	users := &stubUsers{
		emailUser:    &domain.User{ID: testUserID, Email: "professor@bussolautfpr.com.br", Name: "Professor"},
		passwordHash: "encoded-hash",
	}
	sessions := &stubSessions{}
	authorizer := newFakeAuthorizer()
	if err := authorizer.Grant(context.Background(), testUserID.String(), rbac.RoleProfessor); err != nil {
		t.Fatalf("Grant professor: %v", err)
	}
	lookup := &stubProfessorLookup{professor: &contracts.Professor{ID: uuid.New()}}
	linker := &stubProfessorUserLinker{}
	svc := newPasswordService(users, sessions, &stubPolicy{}, &stubHasher{}, authorizer)
	svc.professors = lookup
	svc.professorLinks = linker

	if _, err := svc.LoginWithPassword(context.Background(), "professor@bussolautfpr.com.br", "senha-correta"); err != nil {
		t.Fatalf("LoginWithPassword() error = %v", err)
	}
	if lookup.calls != 0 || linker.calls != 0 {
		t.Fatalf("lookup/linker calls = %d/%d; esperava 0/0 fora de utfpr.edu.br", lookup.calls, linker.calls)
	}
	if !sessions.loginCalled {
		t.Fatal("login deve continuar para e-mail fora do domínio institucional")
	}
}

func TestProfessorLookupErrorAbortsLogin(t *testing.T) {
	users := &stubUsers{
		emailUser:    &domain.User{ID: testUserID, Email: "docente@utfpr.edu.br", Name: "Docente"},
		passwordHash: "encoded-hash",
	}
	sessions := &stubSessions{}
	authorizer := newFakeAuthorizer()
	lookup := &stubProfessorLookup{err: errors.New("registry indisponível")}
	svc := newPasswordService(users, sessions, &stubPolicy{}, &stubHasher{}, authorizer)
	svc.professors = lookup

	if _, err := svc.LoginWithPassword(context.Background(), "docente@utfpr.edu.br", "senha-correta"); err == nil {
		t.Fatal("login deveria falhar quando a busca no registry falha")
	}
	if sessions.loginCalled {
		t.Fatal("sessão não deve ser criada quando a busca no registry falha")
	}
}

func TestProfessorLinkErrorAbortsLogin(t *testing.T) {
	users := &stubUsers{
		emailUser:    &domain.User{ID: testUserID, Email: "docente@utfpr.edu.br", Name: "Docente"},
		passwordHash: "encoded-hash",
	}
	sessions := &stubSessions{}
	authorizer := newFakeAuthorizer()
	lookup := &stubProfessorLookup{professor: &contracts.Professor{ID: uuid.New()}}
	linker := &stubProfessorUserLinker{err: contracts.ErrProfessorUserConflict}
	svc := newPasswordService(users, sessions, &stubPolicy{}, &stubHasher{}, authorizer)
	svc.professors = lookup
	svc.professorLinks = linker

	if _, err := svc.LoginWithPassword(context.Background(), "docente@utfpr.edu.br", "senha-correta"); err == nil {
		t.Fatal("login deveria falhar quando o vínculo no registry falha")
	}
	if sessions.loginCalled {
		t.Fatal("sessão não deve ser criada quando o vínculo não pode ser salvo")
	}
}
