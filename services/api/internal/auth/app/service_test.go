package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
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
) *Service {
	return NewService(
		users,
		sessions,
		stubRegistry{providers: map[string]domain.Provider{provider.name: provider}},
		policy,
		tokens,
		stubIDs{id: testUserID},
		func() time.Time { return now },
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
