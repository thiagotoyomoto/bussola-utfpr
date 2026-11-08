package rbac

import (
	"context"
	"errors"
	"testing"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	"github.com/google/uuid"
)

// newMemoryEnforcer constrói um Enforcer sem adapter (somente memória) para
// testar a semântica das grouping policies sem Postgres.
func newMemoryEnforcer(t *testing.T) *Enforcer {
	t.Helper()
	m, err := model.NewModelFromString(modelText)
	if err != nil {
		t.Fatalf("parse model: %v", err)
	}
	enforcer, err := casbin.NewSyncedEnforcer(m)
	if err != nil {
		t.Fatalf("novo enforcer: %v", err)
	}
	return &Enforcer{enforcer: enforcer}
}

func TestEnsureBaseRoleIsIdempotent(t *testing.T) {
	ctx := context.Background()
	enforcer := newMemoryEnforcer(t)
	subject := uuid.Must(uuid.NewV7()).String()

	for i := 0; i < 3; i++ {
		if err := enforcer.EnsureBaseRole(ctx, subject, RoleStudent); err != nil {
			t.Fatalf("EnsureBaseRole(student) #%d: %v", i+1, err)
		}
	}

	roles, err := enforcer.RolesFor(ctx, subject)
	if err != nil {
		t.Fatalf("RolesFor: %v", err)
	}
	if len(roles) != 1 || roles[0] != RoleStudent {
		t.Fatalf("roles = %v; esperava exatamente [%s]", roles, RoleStudent)
	}
}

func TestEnsureBaseRoleSwitchesBetweenStudentAndProfessor(t *testing.T) {
	ctx := context.Background()
	enforcer := newMemoryEnforcer(t)
	subject := uuid.Must(uuid.NewV7()).String()

	if err := enforcer.EnsureBaseRole(ctx, subject, RoleStudent); err != nil {
		t.Fatalf("EnsureBaseRole(student): %v", err)
	}
	if err := enforcer.EnsureBaseRole(ctx, subject, RoleProfessor); err != nil {
		t.Fatalf("EnsureBaseRole(professor): %v", err)
	}

	roles, err := enforcer.RolesFor(ctx, subject)
	if err != nil {
		t.Fatalf("RolesFor: %v", err)
	}
	if len(roles) != 1 || roles[0] != RoleProfessor {
		t.Fatalf("roles = %v; esperava [%s] e sem %s", roles, RoleProfessor, RoleStudent)
	}

	// Voltar para student também remove professor.
	if err := enforcer.EnsureBaseRole(ctx, subject, RoleStudent); err != nil {
		t.Fatalf("EnsureBaseRole(student) novamente: %v", err)
	}
	roles, err = enforcer.RolesFor(ctx, subject)
	if err != nil {
		t.Fatalf("RolesFor: %v", err)
	}
	if len(roles) != 1 || roles[0] != RoleStudent {
		t.Fatalf("roles = %v; esperava [%s] e sem %s", roles, RoleStudent, RoleProfessor)
	}
}

func TestEnsureBaseRolePreservesManualRoles(t *testing.T) {
	ctx := context.Background()
	enforcer := newMemoryEnforcer(t)
	subject := uuid.Must(uuid.NewV7()).String()

	for _, role := range []string{RoleTCCProfessor, RoleCoordinator, RoleAdmin} {
		if err := enforcer.Grant(ctx, subject, role); err != nil {
			t.Fatalf("Grant(%s): %v", role, err)
		}
	}
	if err := enforcer.EnsureBaseRole(ctx, subject, RoleStudent); err != nil {
		t.Fatalf("EnsureBaseRole(student): %v", err)
	}
	if err := enforcer.EnsureBaseRole(ctx, subject, RoleProfessor); err != nil {
		t.Fatalf("EnsureBaseRole(professor): %v", err)
	}

	roles, err := enforcer.RolesFor(ctx, subject)
	if err != nil {
		t.Fatalf("RolesFor: %v", err)
	}
	want := []string{RoleAdmin, RoleCoordinator, RoleProfessor, RoleTCCProfessor}
	if len(roles) != len(want) {
		t.Fatalf("roles = %v; esperava %v", roles, want)
	}
	for i := range want {
		if roles[i] != want[i] {
			t.Fatalf("roles = %v; esperava %v", roles, want)
		}
	}
}

func TestEnsureBaseRoleRejectsInvalidBaseRole(t *testing.T) {
	ctx := context.Background()
	enforcer := newMemoryEnforcer(t)
	subject := uuid.Must(uuid.NewV7()).String()

	for _, role := range []string{RoleAdmin, RoleGuest, RoleTCCProfessor, "  "} {
		if err := enforcer.EnsureBaseRole(ctx, subject, role); err == nil {
			t.Fatalf("EnsureBaseRole(%q) = nil; esperava erro", role)
		}
	}

	roles, err := enforcer.RolesFor(ctx, subject)
	if err != nil {
		t.Fatalf("RolesFor: %v", err)
	}
	if len(roles) != 0 {
		t.Fatalf("roles = %v; nenhuma role inválida deveria ser persistida", roles)
	}
}

func TestEnsureBaseRoleValidatesSubjectAndContext(t *testing.T) {
	ctx := context.Background()
	enforcer := newMemoryEnforcer(t)

	if err := enforcer.EnsureBaseRole(ctx, "  ", RoleStudent); !errors.Is(err, ErrSubjectRequired) {
		t.Fatalf("subject vazio = %v; esperava ErrSubjectRequired", err)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := enforcer.EnsureBaseRole(cancelled, uuid.Must(uuid.NewV7()).String(), RoleStudent); !errors.Is(err, context.Canceled) {
		t.Fatalf("ctx cancelado = %v; esperava context.Canceled", err)
	}
}

func TestCurrentRolesGuestDoesNotPersist(t *testing.T) {
	ctx := context.Background()
	enforcer := newMemoryEnforcer(t)

	roles, err := CurrentRoles(ctx, enforcer)
	if err != nil {
		t.Fatalf("CurrentRoles: %v", err)
	}
	if len(roles) != 1 || roles[0] != RoleGuest {
		t.Fatalf("roles = %v; esperava [%s]", roles, RoleGuest)
	}

	all, err := enforcer.enforcer.GetGroupingPolicy()
	if err != nil {
		t.Fatalf("GetGroupingPolicy: %v", err)
	}
	if len(all) != 0 {
		t.Fatalf("guest não deve ser persistido: %v", all)
	}
}
