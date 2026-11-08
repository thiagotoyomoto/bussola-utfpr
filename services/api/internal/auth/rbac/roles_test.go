package rbac

import (
	"errors"
	"testing"
)

func TestBaseRoleForEmail(t *testing.T) {
	tests := []struct {
		name     string
		email    string
		wantRole string
		wantErr  error
	}{
		{
			name:     "student root domain",
			email:    "aluno@alunos.utfpr.edu.br",
			wantRole: RoleStudent,
		},
		{
			name:     "student uppercase",
			email:    "ALUNO@ALUNOS.UTFPR.EDU.BR",
			wantRole: RoleStudent,
		},
		{
			name:     "student with surrounding spaces",
			email:    "  aluno@alunos.utfpr.edu.br  ",
			wantRole: RoleStudent,
		},
		{
			name:     "student subdomain",
			email:    "aluno@foo.alunos.utfpr.edu.br",
			wantRole: RoleStudent,
		},
		{
			name:     "student deep subdomain uppercase with spaces",
			email:    " Aluno@FOO.BAR.ALUNOS.UTFPR.EDU.BR ",
			wantRole: RoleStudent,
		},
		{
			name:     "professor root domain",
			email:    "professor@utfpr.edu.br",
			wantRole: RoleProfessor,
		},
		{
			name:     "professor uppercase",
			email:    "PROFESSOR@UTFPR.EDU.BR",
			wantRole: RoleProfessor,
		},
		{
			name:     "professor with surrounding spaces",
			email:    "  professor@utfpr.edu.br  ",
			wantRole: RoleProfessor,
		},
		{
			name:     "professor subdomain",
			email:    "professor@foo.utfpr.edu.br",
			wantRole: RoleProfessor,
		},
		{
			name:     "domain ending in alunos but not its subdomain is professor",
			email:    "professor@notalunos.utfpr.edu.br",
			wantRole: RoleProfessor,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := BaseRoleForEmail(tt.email)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("BaseRoleForEmail(%q) error = %v, want %v", tt.email, err, tt.wantErr)
			}
			if got != tt.wantRole {
				t.Fatalf("BaseRoleForEmail(%q) = %q, want %q", tt.email, got, tt.wantRole)
			}
		})
	}
}

func TestBaseRoleForEmailInvalid(t *testing.T) {
	tests := []struct {
		name    string
		email   string
		wantErr error
	}{
		{name: "empty", email: "", wantErr: ErrInvalidEmail},
		{name: "only spaces", email: "   ", wantErr: ErrInvalidEmail},
		{name: "missing at", email: "aluno.utfpr.edu.br", wantErr: ErrInvalidEmail},
		{name: "missing domain", email: "aluno@", wantErr: ErrInvalidEmail},
		{name: "missing local part", email: "@utfpr.edu.br", wantErr: ErrInvalidEmail},
		{name: "multiple at signs", email: "aluno@utfpr.edu.br@alunos.utfpr.edu.br", wantErr: ErrInvalidEmail},
		{name: "empty label in domain", email: "aluno@.utfpr.edu.br", wantErr: ErrInvalidEmail},
		{name: "double dot in domain", email: "aluno@alunos..utfpr.edu.br", wantErr: ErrInvalidEmail},
		{name: "trailing dot in domain", email: "aluno@utfpr.edu.br.", wantErr: ErrInvalidEmail},
		{name: "inner whitespace", email: "alu no@utfpr.edu.br", wantErr: ErrInvalidEmail},
		{name: "non institutional domain", email: "aluno@gmail.com", wantErr: ErrEmailDomainNotAllowed},
		{name: "spoofed domain suffix", email: "aluno@fakeutfpr.edu.br", wantErr: ErrEmailDomainNotAllowed},
		{name: "institutional domain as prefix", email: "aluno@utfpr.edu.br.evil.com", wantErr: ErrEmailDomainNotAllowed},
		{name: "student domain lookalike", email: "aluno@alunos.utfpr.edu.br.evil.com", wantErr: ErrEmailDomainNotAllowed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			role, err := BaseRoleForEmail(tt.email)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("BaseRoleForEmail(%q) error = %v, want %v", tt.email, err, tt.wantErr)
			}
			if role != "" {
				t.Fatalf("BaseRoleForEmail(%q) = %q, want empty role on error", tt.email, role)
			}
		})
	}
}
