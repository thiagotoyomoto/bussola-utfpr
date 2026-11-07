package policy

import (
	"errors"
	"testing"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

func TestEmailDomainsValidate(t *testing.T) {
	policy := NewEmailDomains([]string{"@utfpr.edu.br"}, true)

	tests := []struct {
		name     string
		identity domain.Identity
		wantErr  error
	}{
		{
			name:     "root domain",
			identity: domain.Identity{Email: "professor@utfpr.edu.br", EmailVerified: true},
		},
		{
			name:     "student subdomain",
			identity: domain.Identity{Email: "aluno@alunos.utfpr.edu.br", EmailVerified: true},
		},
		{
			name:     "case insensitive",
			identity: domain.Identity{Email: "ALUNO@ALUNOS.UTFPR.EDU.BR", EmailVerified: true},
		},
		{
			name:     "gmail rejected",
			identity: domain.Identity{Email: "aluno@gmail.com", EmailVerified: true},
			wantErr:  domain.ErrEmailNotAllowed,
		},
		{
			name:     "suffix spoof rejected",
			identity: domain.Identity{Email: "aluno@fakeutfpr.edu.br", EmailVerified: true},
			wantErr:  domain.ErrEmailNotAllowed,
		},
		{
			name:     "unverified rejected",
			identity: domain.Identity{Email: "aluno@utfpr.edu.br", EmailVerified: false},
			wantErr:  domain.ErrEmailNotVerified,
		},
		{
			name:     "empty email rejected",
			identity: domain.Identity{Email: "", EmailVerified: true},
			wantErr:  domain.ErrEmailNotAllowed,
		},
		{
			name: "hosted domain mismatch rejected",
			identity: domain.Identity{
				Email:         "aluno@utfpr.edu.br",
				EmailVerified: true,
				HostedDomain:  "evil.example",
			},
			wantErr: domain.ErrEmailNotAllowed,
		},
		{
			name: "hosted domain matching accepted",
			identity: domain.Identity{
				Email:         "aluno@utfpr.edu.br",
				EmailVerified: true,
				HostedDomain:  "utfpr.edu.br",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := policy.Validate(tt.identity)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Validate() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestEmailDomainsCanDisableVerifiedRequirement(t *testing.T) {
	policy := NewEmailDomains([]string{"utfpr.edu.br"}, false)

	if err := policy.Validate(domain.Identity{Email: "aluno@utfpr.edu.br"}); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestEmailDomainsEmptyAllowListDeniesEveryone(t *testing.T) {
	policy := NewEmailDomains(nil, true)

	err := policy.Validate(domain.Identity{Email: "aluno@utfpr.edu.br", EmailVerified: true})
	if !errors.Is(err, domain.ErrEmailNotAllowed) {
		t.Fatalf("Validate() error = %v, want ErrEmailNotAllowed", err)
	}
}
