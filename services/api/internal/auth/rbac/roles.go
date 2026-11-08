package rbac

import (
	"errors"
	"fmt"
	"strings"
)

// Domínios institucionais usados pela heurística de role base. A regra espelha
// a política de e-mail (policy.EmailDomains): o domínio raiz e seus subdomínios
// são aceitos, mas um sufixo que apenas termina com o texto (ex.:
// fakeutfpr.edu.br) não é.
const (
	emailDomain        = "utfpr.edu.br"
	studentEmailDomain = "alunos.utfpr.edu.br"
)

var (
	// ErrInvalidEmail indica um e-mail sintaticamente inválido (sem @, sem
	// parte local, domínio vazio ou com rótulos vazios).
	ErrInvalidEmail = errors.New("rbac: invalid email")
	// ErrEmailDomainNotAllowed indica um e-mail bem formado cujo domínio está
	// fora dos domínios institucionais aceitos pela política.
	ErrEmailDomainNotAllowed = errors.New("rbac: email domain not allowed")
)

// BaseRoleForEmail resolve a role base (student ou professor) a partir do
// e-mail institucional. É uma função pura: não consulta banco nem persiste
// nada no Casbin.
//
// A normalização é lower(trim) e o domínio é extraído após o último @. Domínios
// iguais a alunos.utfpr.edu.br ou subdomínios dele (ex.:
// foo.alunos.utfpr.edu.br) resultam em RoleStudent; os demais domínios
// institucionais válidos (utfpr.edu.br e subdomínios fora de alunos.*)
// resultam em RoleProfessor.
//
// E-mails fora da política de domínio retornam ErrEmailDomainNotAllowed;
// e-mails malformados retornam ErrInvalidEmail.
func BaseRoleForEmail(email string) (string, error) {
	domain, err := institutionalEmailDomain(email)
	if err != nil {
		return "", err
	}

	if domain == studentEmailDomain || strings.HasSuffix(domain, "."+studentEmailDomain) {
		return RoleStudent, nil
	}
	return RoleProfessor, nil
}

// institutionalEmailDomain valida o formato mínimo do e-mail e devolve o
// domínio normalizado (lowercase, sem espaços nas pontas). A validação é
// deliberadamente simples: o objetivo é classificar, não substituir a política
// completa de e-mail aplicada no login.
func institutionalEmailDomain(email string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(email))
	if normalized == "" {
		return "", fmt.Errorf("%w: empty", ErrInvalidEmail)
	}
	if strings.ContainsAny(normalized, " \t\r\n") {
		return "", fmt.Errorf("%w: contains whitespace", ErrInvalidEmail)
	}

	at := strings.LastIndexByte(normalized, '@')
	if at <= 0 || at == len(normalized)-1 {
		return "", fmt.Errorf("%w: missing local part or domain", ErrInvalidEmail)
	}

	local := normalized[:at]
	if strings.Contains(local, "@") {
		return "", fmt.Errorf("%w: multiple @", ErrInvalidEmail)
	}

	domain := normalized[at+1:]
	if domain == "" {
		return "", fmt.Errorf("%w: empty domain", ErrInvalidEmail)
	}
	if !validDomainLabels(domain) {
		return "", fmt.Errorf("%w: malformed domain %q", ErrInvalidEmail, domain)
	}

	allowed := domain == emailDomain || strings.HasSuffix(domain, "."+emailDomain)
	if !allowed {
		return "", fmt.Errorf("%w: %q", ErrEmailDomainNotAllowed, domain)
	}
	return domain, nil
}

// validDomainLabels rejeita domínios com rótulos vazios (ex.: ".utfpr.edu.br",
// "utfpr..edu.br" ou "utfpr.edu.br."), que passariam por um simples HasSuffix.
func validDomainLabels(domain string) bool {
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if label == "" {
			return false
		}
	}
	return true
}
