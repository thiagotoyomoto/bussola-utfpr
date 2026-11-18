package rbac

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Os testes abaixo precisam de um Postgres com as migrations aplicadas. Eles
// ficam desligados por padrão; para rodá-los:
//
//	TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable' \
//	    go test ./internal/auth/rbac -run TestPostgres
//
// O teste trunca apenas a tabela auth.casbin_rule.
func rbacTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TEST_DB_DSN não definido")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("conectar ao banco de teste: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func truncateCasbinRules(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `TRUNCATE auth.casbin_rule RESTART IDENTITY`); err != nil {
		t.Fatalf("limpar auth.casbin_rule: %v", err)
	}
}

func countGroupingRules(t *testing.T, pool *pgxpool.Pool, subject, role string) int {
	t.Helper()
	var count int
	err := pool.QueryRow(context.Background(), `
		SELECT count(*) FROM auth.casbin_rule
		WHERE ptype = 'g' AND v0 = $1 AND v1 = $2`, subject, role).Scan(&count)
	if err != nil {
		t.Fatalf("contar grouping policies: %v", err)
	}
	return count
}

func TestPostgresEnforcerLoadsEmptyPolicy(t *testing.T) {
	pool := rbacTestPool(t)
	truncateCasbinRules(t, pool)
	ctx := context.Background()

	enforcer, err := NewEnforcer(ctx, pool)
	if err != nil {
		t.Fatalf("NewEnforcer: %v", err)
	}

	subject := uuid.Must(uuid.NewV7()).String()
	roles, err := enforcer.RolesFor(ctx, subject)
	if err != nil {
		t.Fatalf("RolesFor: %v", err)
	}
	if len(roles) != 0 {
		t.Fatalf("RolesFor = %v; esperava lista vazia", roles)
	}

	has, err := enforcer.HasRole(ctx, subject, RoleStudent)
	if err != nil {
		t.Fatalf("HasRole: %v", err)
	}
	if has {
		t.Fatal("HasRole = true em tabela vazia")
	}
}

func TestPostgresEnforcerAutoSaveAndReload(t *testing.T) {
	pool := rbacTestPool(t)
	truncateCasbinRules(t, pool)
	ctx := context.Background()
	subject := uuid.Must(uuid.NewV7()).String()

	first, err := NewEnforcer(ctx, pool)
	if err != nil {
		t.Fatalf("NewEnforcer inicial: %v", err)
	}
	if err := first.Grant(ctx, subject, RoleStudent); err != nil {
		t.Fatalf("Grant: %v", err)
	}
	if count := countGroupingRules(t, pool, subject, RoleStudent); count != 1 {
		t.Fatalf("linhas persistidas após Grant = %d; esperava 1", count)
	}

	// Grant repetido é idempotente e não duplica a policy.
	if err := first.Grant(ctx, subject, RoleStudent); err != nil {
		t.Fatalf("Grant repetido: %v", err)
	}
	if count := countGroupingRules(t, pool, subject, RoleStudent); count != 1 {
		t.Fatalf("linhas após Grant repetido = %d; esperava 1", count)
	}

	// Um novo Enforcer recarrega a policy persistida via LoadPolicy.
	second, err := NewEnforcer(ctx, pool)
	if err != nil {
		t.Fatalf("NewEnforcer após Grant: %v", err)
	}
	has, err := second.HasRole(ctx, subject, RoleStudent)
	if err != nil {
		t.Fatalf("HasRole no segundo Enforcer: %v", err)
	}
	if !has {
		t.Fatal("novo Enforcer não recarregou a grouping policy persistida")
	}
	roles, err := second.RolesFor(ctx, subject)
	if err != nil {
		t.Fatalf("RolesFor no segundo Enforcer: %v", err)
	}
	if len(roles) != 1 || roles[0] != RoleStudent {
		t.Fatalf("RolesFor = %v; esperava [%s]", roles, RoleStudent)
	}

	// Revoke também persiste e é visível a um novo Enforcer.
	if err := second.Revoke(ctx, subject, RoleStudent); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	third, err := NewEnforcer(ctx, pool)
	if err != nil {
		t.Fatalf("NewEnforcer após Revoke: %v", err)
	}
	has, err = third.HasRole(ctx, subject, RoleStudent)
	if err != nil {
		t.Fatalf("HasRole após Revoke: %v", err)
	}
	if has {
		t.Fatal("role continuou presente após Revoke")
	}
	if count := countGroupingRules(t, pool, subject, RoleStudent); count != 0 {
		t.Fatalf("linhas após Revoke = %d; esperava 0", count)
	}
}

// TestPostgresManualRoleGrantSurvivesRestart garante que as roles manuais
// concedidas via AutoSave (incluindo o par tcc-professor + professor) são
// recarregadas por um novo Enforcer, simulando um restart da API.
func TestPostgresManualRoleGrantSurvivesRestart(t *testing.T) {
	pool := rbacTestPool(t)
	truncateCasbinRules(t, pool)
	ctx := context.Background()
	subject := uuid.Must(uuid.NewV7()).String()

	first, err := NewEnforcer(ctx, pool)
	if err != nil {
		t.Fatalf("NewEnforcer inicial: %v", err)
	}
	for _, role := range []string{RoleProfessor, RoleTCCProfessor, RoleCoordinator} {
		if err := first.Grant(ctx, subject, role); err != nil {
			t.Fatalf("Grant(%s): %v", role, err)
		}
	}

	// "Restart": um Enforcer novo chama LoadPolicy e lê o que o AutoSave gravou.
	restarted, err := NewEnforcer(ctx, pool)
	if err != nil {
		t.Fatalf("NewEnforcer após grant: %v", err)
	}
	roles, err := restarted.RolesFor(ctx, subject)
	if err != nil {
		t.Fatalf("RolesFor: %v", err)
	}
	want := []string{RoleCoordinator, RoleProfessor, RoleTCCProfessor}
	if len(roles) != len(want) || roles[0] != want[0] || roles[1] != want[1] || roles[2] != want[2] {
		t.Fatalf("roles após restart = %v; esperava %v", roles, want)
	}
	for _, role := range want {
		if count := countGroupingRules(t, pool, subject, role); count != 1 {
			t.Fatalf("linhas de %s após restart = %d; esperava 1", role, count)
		}
	}
}

func TestPostgresEnforcerConcurrentGrantIsIdempotent(t *testing.T) {
	pool := rbacTestPool(t)
	truncateCasbinRules(t, pool)
	ctx := context.Background()
	subject := uuid.Must(uuid.NewV7()).String()

	enforcer, err := NewEnforcer(ctx, pool)
	if err != nil {
		t.Fatalf("NewEnforcer: %v", err)
	}

	const workers = 16
	var (
		wg    sync.WaitGroup
		errs  = make(chan error, workers)
		start = make(chan struct{})
	)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if err := enforcer.Grant(ctx, subject, RoleProfessor); err != nil {
				errs <- err
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Errorf("Grant concorrente: %v", err)
		}
	}

	if count := countGroupingRules(t, pool, subject, RoleProfessor); count != 1 {
		t.Fatalf("linhas após %d Grants concorrentes = %d; esperava 1", workers, count)
	}
	roles, err := enforcer.RolesFor(ctx, subject)
	if err != nil {
		t.Fatalf("RolesFor: %v", err)
	}
	if len(roles) != 1 || roles[0] != RoleProfessor {
		t.Fatalf("RolesFor = %v; esperava [%s]", roles, RoleProfessor)
	}
}

func TestPostgresEnsureBaseRoleIsIdempotentAndSwitchesClass(t *testing.T) {
	pool := rbacTestPool(t)
	truncateCasbinRules(t, pool)
	ctx := context.Background()
	subject := uuid.Must(uuid.NewV7()).String()

	enforcer, err := NewEnforcer(ctx, pool)
	if err != nil {
		t.Fatalf("NewEnforcer: %v", err)
	}
	if err := enforcer.Grant(ctx, subject, RoleAdmin); err != nil {
		t.Fatalf("Grant(admin): %v", err)
	}

	for i := 0; i < 2; i++ {
		if err := enforcer.EnsureBaseRole(ctx, subject, RoleStudent); err != nil {
			t.Fatalf("EnsureBaseRole(student) #%d: %v", i+1, err)
		}
	}
	if count := countGroupingRules(t, pool, subject, RoleStudent); count != 1 {
		t.Fatalf("linhas de student = %d; esperava 1", count)
	}

	if err := enforcer.EnsureBaseRole(ctx, subject, RoleProfessor); err != nil {
		t.Fatalf("EnsureBaseRole(professor): %v", err)
	}
	if count := countGroupingRules(t, pool, subject, RoleStudent); count != 0 {
		t.Fatalf("linhas de student após troca = %d; esperava 0", count)
	}
	if count := countGroupingRules(t, pool, subject, RoleProfessor); count != 1 {
		t.Fatalf("linhas de professor = %d; esperava 1", count)
	}
	if count := countGroupingRules(t, pool, subject, RoleAdmin); count != 1 {
		t.Fatalf("role manual admin foi removida: %d linha(s)", count)
	}

	// O estado sobrevive a um novo Enforcer (LoadPolicy).
	reloaded, err := NewEnforcer(ctx, pool)
	if err != nil {
		t.Fatalf("NewEnforcer após troca: %v", err)
	}
	roles, err := reloaded.RolesFor(ctx, subject)
	if err != nil {
		t.Fatalf("RolesFor: %v", err)
	}
	want := []string{RoleAdmin, RoleProfessor}
	if len(roles) != len(want) || roles[0] != want[0] || roles[1] != want[1] {
		t.Fatalf("roles = %v; esperava %v", roles, want)
	}
}

// TestAuthorizerValidation cobre as validações que acontecem antes de tocar no
// Enforcer do Casbin, por isso não precisa de Postgres.
func TestAuthorizerValidation(t *testing.T) {
	enforcer := &Enforcer{}
	ctx := context.Background()

	if _, err := enforcer.HasRole(ctx, "  ", RoleStudent); !errors.Is(err, ErrSubjectRequired) {
		t.Fatalf("HasRole com subject vazio = %v; esperava ErrSubjectRequired", err)
	}
	if err := enforcer.Grant(ctx, "user", "  "); !errors.Is(err, ErrRoleRequired) {
		t.Fatalf("Grant com role vazia = %v; esperava ErrRoleRequired", err)
	}
	if _, err := enforcer.RolesFor(ctx, "  "); !errors.Is(err, ErrSubjectRequired) {
		t.Fatalf("RolesFor com subject vazio = %v; esperava ErrSubjectRequired", err)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := enforcer.Grant(cancelled, "user", RoleStudent); !errors.Is(err, context.Canceled) {
		t.Fatalf("Grant com ctx cancelado = %v; esperava context.Canceled", err)
	}
}
