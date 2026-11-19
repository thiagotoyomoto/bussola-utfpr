package rbac

import (
	"errors"
	"fmt"
	"strings"
)

const (
	emailDomain        = "utfpr.edu.br"
	studentEmailDomain = "alunos.utfpr.edu.br"
)

var (
	ErrInvalidEmail = errors.New("rbac: invalid email")

	ErrEmailDomainNotAllowed = errors.New("rbac: email domain not allowed")
)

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
