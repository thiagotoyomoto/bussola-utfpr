package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
	"br.edu.utfpr.bussola/api/internal/auth/rbac"
)

type defaultUsersRepo struct {
	byEmail  map[string]domain.User
	hashes   map[uuid.UUID]string
	upserts  int
	nextID   uuid.UUID
	getErr   error
	upsertEr error
}

func newDefaultUsersRepo() *defaultUsersRepo {
	return &defaultUsersRepo{
		byEmail: make(map[string]domain.User),
		hashes:  make(map[uuid.UUID]string),
		nextID:  uuid.Must(uuid.NewV7()),
	}
}

func (r *defaultUsersRepo) UpsertFromProvider(context.Context, domain.Identity, uuid.UUID, time.Time) (domain.User, error) {
	return domain.User{}, errors.New("não esperado")
}

func (r *defaultUsersRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	for _, user := range r.byEmail {
		if user.ID == id {
			u := user
			return &u, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *defaultUsersRepo) GetByEmail(_ context.Context, email string) (*domain.User, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	user, ok := r.byEmail[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &user, nil
}

func (r *defaultUsersRepo) GetPasswordHash(_ context.Context, id uuid.UUID) (string, error) {
	hash, ok := r.hashes[id]
	if !ok {
		return "", domain.ErrNotFound
	}
	return hash, nil
}

func (r *defaultUsersRepo) SetPasswordHash(_ context.Context, id uuid.UUID, hash string, _ time.Time) error {
	r.hashes[id] = hash
	return nil
}

func (r *defaultUsersRepo) UpsertPasswordUser(_ context.Context, email, name string, newUserID uuid.UUID, hash string, now time.Time) (domain.User, bool, error) {
	if r.upsertEr != nil {
		return domain.User{}, false, r.upsertEr
	}
	r.upserts++
	email = strings.ToLower(strings.TrimSpace(email))
	if existing, ok := r.byEmail[email]; ok {
		r.hashes[existing.ID] = hash
		return existing, false, nil
	}
	user := domain.User{ID: newUserID, Email: email, Name: name, CreatedAt: now}
	r.byEmail[email] = user
	r.hashes[user.ID] = hash
	return user, true, nil
}

type defaultUsersHasher struct{}

func (defaultUsersHasher) Hash(password string) (string, error) { return "hash:" + password, nil }
func (defaultUsersHasher) Verify(hash, password string) error {
	if hash != "hash:"+password {
		return errors.New("senha inválida")
	}
	return nil
}

type defaultUsersIDs struct{ next uuid.UUID }

func (g *defaultUsersIDs) New() uuid.UUID {
	id := g.next
	g.next = uuid.Must(uuid.NewV7())
	return id
}

func TestBootstrapDefaultUsersCreatesOneUserPerAssignableRole(t *testing.T) {
	ctx := context.Background()
	repo := newDefaultUsersRepo()
	authz := newBootstrapAuthorizer()
	ids := &defaultUsersIDs{next: uuid.Must(uuid.NewV7())}

	cfg := DefaultUsersBootstrapConfig{
		Users:      repo,
		Authorizer: authz,
		Hasher:     defaultUsersHasher{},
		IDs:        ids,
	}

	if err := BootstrapDefaultUsers(ctx, cfg); err != nil {
		t.Fatalf("BootstrapDefaultUsers() error = %v", err)
	}

	specs := DefaultUsers()
	wantRoles := []string{
		rbac.RoleStudent,
		rbac.RoleProfessor,
		rbac.RoleTCCProfessor,
		rbac.RoleCoordinator,
		rbac.RoleAdmin,
	}
	if len(specs) != len(wantRoles) {
		t.Fatalf("DefaultUsers() = %d usuários; esperava %d", len(specs), len(wantRoles))
	}
	if len(repo.byEmail) != len(wantRoles) {
		t.Fatalf("usuários criados = %d; esperava %d", len(repo.byEmail), len(wantRoles))
	}

	for _, spec := range specs {
		if spec.Email != spec.Role+"@bussolautfpr.com.br" {
			t.Fatalf("email de %q = %q", spec.Role, spec.Email)
		}
		if spec.Password != spec.Role {
			t.Fatalf("senha de %q = %q", spec.Role, spec.Password)
		}
		user, err := repo.GetByEmail(ctx, spec.Email)
		if err != nil {
			t.Fatalf("usuário %q não foi criado: %v", spec.Email, err)
		}
		if got := repo.hashes[user.ID]; got != "hash:"+spec.Role {
			t.Fatalf("hash de %q = %q", spec.Email, got)
		}
		if _, ok := authz.roles[user.ID.String()][spec.Role]; !ok {
			t.Fatalf("usuário %q não recebeu a role %q: %v", spec.Email, spec.Role, authz.roles)
		}
		if spec.Role == rbac.RoleTCCProfessor {
			if _, ok := authz.roles[user.ID.String()][rbac.RoleProfessor]; !ok {
				t.Fatalf("usuário tcc-professor não recebeu professor: %v", authz.roles)
			}
		}
	}
	if _, err := repo.GetByEmail(ctx, "guest@bussolautfpr.com.br"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("guest não deveria ser criado: %v", err)
	}

	firstUpserts := repo.upserts
	firstUsers := len(repo.byEmail)
	if err := BootstrapDefaultUsers(ctx, cfg); err != nil {
		t.Fatalf("BootstrapDefaultUsers() no segundo boot: %v", err)
	}
	if repo.upserts != firstUpserts || len(repo.byEmail) != firstUsers {
		t.Fatalf("segundo boot criou/atualizou usuários: upserts=%d usuários=%d", repo.upserts, len(repo.byEmail))
	}
}

func TestBootstrapDefaultUsersSkipsExistingUsersWithoutChanges(t *testing.T) {
	ctx := context.Background()
	repo := newDefaultUsersRepo()
	existingID := uuid.Must(uuid.NewV7())
	repo.byEmail["admin@bussolautfpr.com.br"] = domain.User{
		ID:    existingID,
		Email: "admin@bussolautfpr.com.br",
		Name:  "Admin Existente",
	}
	repo.hashes[existingID] = "hash:senha-atual"
	authz := newBootstrapAuthorizer()

	cfg := DefaultUsersBootstrapConfig{
		Users:      repo,
		Authorizer: authz,
		Hasher:     defaultUsersHasher{},
		IDs:        &defaultUsersIDs{next: uuid.Must(uuid.NewV7())},
	}
	if err := BootstrapDefaultUsers(ctx, cfg); err != nil {
		t.Fatalf("BootstrapDefaultUsers() error = %v", err)
	}

	if got := repo.hashes[existingID]; got != "hash:senha-atual" {
		t.Fatalf("senha do usuário existente foi alterada: %q", got)
	}
	if _, ok := authz.roles[existingID.String()][rbac.RoleAdmin]; ok {
		t.Fatalf("role do usuário existente foi alterada: %v", authz.roles[existingID.String()])
	}
	if len(repo.byEmail) != len(DefaultUsers()) {
		t.Fatalf("usuários totais = %d; esperava %d", len(repo.byEmail), len(DefaultUsers()))
	}
}

func TestBootstrapDefaultUsersDoesNotAbortOnLookupFailure(t *testing.T) {
	repo := newDefaultUsersRepo()
	repo.getErr = errors.New("db indisponível")
	authz := newBootstrapAuthorizer()

	if err := BootstrapDefaultUsers(context.Background(), DefaultUsersBootstrapConfig{
		Users:      repo,
		Authorizer: authz,
		Hasher:     defaultUsersHasher{},
		IDs:        &defaultUsersIDs{next: uuid.Must(uuid.NewV7())},
	}); err != nil {
		t.Fatalf("BootstrapDefaultUsers() não deveria falhar: %v", err)
	}
	if repo.upserts != 0 || len(authz.roles) != 0 {
		t.Fatalf("não deveria criar nada em falha de busca: upserts=%d roles=%v", repo.upserts, authz.roles)
	}
}

func TestBootstrapDefaultUsersRequiresDependencies(t *testing.T) {
	ctx := context.Background()
	repo := newDefaultUsersRepo()
	authz := newBootstrapAuthorizer()
	ids := &defaultUsersIDs{next: uuid.Must(uuid.NewV7())}

	cases := []struct {
		name string
		cfg  DefaultUsersBootstrapConfig
	}{
		{name: "sem usuários", cfg: DefaultUsersBootstrapConfig{Authorizer: authz, Hasher: defaultUsersHasher{}, IDs: ids}},
		{name: "sem authorizer", cfg: DefaultUsersBootstrapConfig{Users: repo, Hasher: defaultUsersHasher{}, IDs: ids}},
		{name: "sem hasher", cfg: DefaultUsersBootstrapConfig{Users: repo, Authorizer: authz, IDs: ids}},
		{name: "sem ids", cfg: DefaultUsersBootstrapConfig{Users: repo, Authorizer: authz, Hasher: defaultUsersHasher{}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := BootstrapDefaultUsers(ctx, tc.cfg); err == nil {
				t.Fatal("esperava erro")
			}
		})
	}
}
