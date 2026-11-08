package provision

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

const testPassword = "senha-suficientemente-longa"

var fixedID = uuid.MustParse("0190f6b0-0000-7000-8000-000000000001")

type fakeStore struct {
	user     domain.User
	created  bool
	err      error
	called   bool
	gotEmail string
	gotName  string
	gotHash  string
	gotID    uuid.UUID
}

func (s *fakeStore) UpsertPasswordUser(
	_ context.Context,
	email string,
	name string,
	newUserID uuid.UUID,
	hash string,
	_ time.Time,
) (domain.User, bool, error) {
	s.called = true
	s.gotEmail = email
	s.gotName = name
	s.gotHash = hash
	s.gotID = newUserID
	if s.err != nil {
		return domain.User{}, false, s.err
	}
	user := s.user
	if user.ID == uuid.Nil {
		user = domain.User{ID: newUserID, Email: email, Name: name}
	}
	return user, s.created, nil
}

type fakeHasher struct {
	got      string
	encoded  string
	err      error
	verified bool
}

func (h *fakeHasher) Hash(password string) (string, error) {
	h.got = password
	if h.err != nil {
		return "", h.err
	}
	if h.encoded != "" {
		return h.encoded, nil
	}
	return "encoded-hash", nil
}

func (h *fakeHasher) Verify(_, _ string) error {
	h.verified = true
	return nil
}

type fakeIDs struct{ id uuid.UUID }

func (f fakeIDs) New() uuid.UUID { return f.id }

func newService(t *testing.T, store UserStore, hasher domain.PasswordHasher) *Service {
	t.Helper()
	svc, err := New(store, hasher, fakeIDs{id: fixedID}, []string{"utfpr.edu.br"})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return svc
}

func TestProvisionCreatesNormalizedUser(t *testing.T) {
	store := &fakeStore{created: true}
	hasher := &fakeHasher{}
	svc := newService(t, store, hasher)

	result, err := svc.Provision(context.Background(), "  Admin@UTFPR.EDU.BR ", "", []byte(testPassword))
	if err != nil {
		t.Fatalf("Provision() error = %v", err)
	}
	if !result.Created {
		t.Fatal("Provision() Created = false, want true")
	}
	if store.gotEmail != "admin@utfpr.edu.br" {
		t.Errorf("email = %q, want admin@utfpr.edu.br", store.gotEmail)
	}
	if store.gotName != "admin" {
		t.Errorf("name = %q, want admin", store.gotName)
	}
	if store.gotID != fixedID {
		t.Errorf("id = %s, want %s", store.gotID, fixedID)
	}
	if store.gotHash != "encoded-hash" {
		t.Errorf("hash = %q, want encoded-hash", store.gotHash)
	}
	if hasher.got != testPassword {
		t.Errorf("hasher received %q, want the provided password", hasher.got)
	}
	if strings.Contains(store.gotHash, testPassword) {
		t.Fatal("stored hash must not contain the clear password")
	}
}

func TestProvisionUpdatesExistingUser(t *testing.T) {
	store := &fakeStore{
		created: false,
		user: domain.User{
			ID:    fixedID,
			Email: "admin@utfpr.edu.br",
			Name:  "Admin",
		},
	}
	svc := newService(t, store, &fakeHasher{})

	result, err := svc.Provision(context.Background(), "admin@utfpr.edu.br", "Outro Nome", []byte(testPassword))
	if err != nil {
		t.Fatalf("Provision() error = %v", err)
	}
	if result.Created {
		t.Fatal("Provision() Created = true, want false")
	}
	if store.gotName != "Outro Nome" {
		t.Errorf("name = %q, want Outro Nome", store.gotName)
	}
}

func TestProvisionRejectsEmailOutsidePolicy(t *testing.T) {
	store := &fakeStore{}
	svc := newService(t, store, &fakeHasher{})

	_, err := svc.Provision(context.Background(), "admin@gmail.com", "", []byte(testPassword))
	if !errors.Is(err, ErrInvalidEmail) {
		t.Fatalf("Provision() error = %v, want ErrInvalidEmail", err)
	}
	if store.called {
		t.Fatal("store must not be called for an invalid email")
	}
}

func TestProvisionRejectsShortPassword(t *testing.T) {
	store := &fakeStore{}
	hasher := &fakeHasher{}
	svc := newService(t, store, hasher)

	_, err := svc.Provision(context.Background(), "admin@utfpr.edu.br", "", []byte("curta"))
	if !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("Provision() error = %v, want ErrWeakPassword", err)
	}
	if hasher.got != "" {
		t.Fatal("hasher must not be called for a weak password")
	}
	if store.called {
		t.Fatal("store must not be called for a weak password")
	}
}

func TestValidatePasswordCountsRunes(t *testing.T) {
	if err := ValidatePassword([]byte(strings.Repeat("á", MinPasswordLength))); err != nil {
		t.Fatalf("ValidatePassword() error = %v, want nil", err)
	}
	if err := ValidatePassword([]byte(strings.Repeat("á", MinPasswordLength-1))); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("ValidatePassword() error = %v, want ErrWeakPassword", err)
	}
}

func TestProvisionDoesNotLeakPasswordFromHasherError(t *testing.T) {
	hasher := &fakeHasher{err: errors.New("boom")}
	svc := newService(t, &fakeStore{}, hasher)

	_, err := svc.Provision(context.Background(), "admin@utfpr.edu.br", "", []byte(testPassword))
	if err == nil {
		t.Fatal("Provision() error = nil, want error")
	}
	if strings.Contains(err.Error(), testPassword) {
		t.Fatalf("error must not contain the clear password: %v", err)
	}
}
