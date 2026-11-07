package policy

import (
	"strings"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

// EmailDomains aceita o domínio raiz e seus subdomínios.
// Ex.: "utfpr.edu.br" aceita "utfpr.edu.br" e "alunos.utfpr.edu.br",
// mas não "fakeutfpr.edu.br".
type EmailDomains struct {
	domains         []string
	requireVerified bool
}

func NewEmailDomains(domains []string, requireVerified bool) *EmailDomains {
	normalized := make([]string, 0, len(domains))
	for _, d := range domains {
		d = normalizeDomain(d)
		if d != "" {
			normalized = append(normalized, d)
		}
	}
	return &EmailDomains{domains: normalized, requireVerified: requireVerified}
}

func (p *EmailDomains) Validate(identity domain.Identity) error {
	if p.requireVerified && !identity.EmailVerified {
		return domain.ErrEmailNotVerified
	}

	email := strings.ToLower(strings.TrimSpace(identity.Email))
	at := strings.LastIndexByte(email, '@')
	if at <= 0 || at == len(email)-1 {
		return domain.ErrEmailNotAllowed
	}
	if !p.allowed(email[at+1:]) {
		return domain.ErrEmailNotAllowed
	}

	// `hd` é opcional, mas quando presente precisa bater com um domínio permitido.
	if hd := strings.TrimSpace(identity.HostedDomain); hd != "" && !p.allowed(normalizeDomain(hd)) {
		return domain.ErrEmailNotAllowed
	}
	return nil
}

func (p *EmailDomains) allowed(domainPart string) bool {
	domainPart = normalizeDomain(domainPart)
	for _, allowed := range p.domains {
		if domainPart == allowed || strings.HasSuffix(domainPart, "."+allowed) {
			return true
		}
	}
	return false
}

func normalizeDomain(d string) string {
	d = strings.ToLower(strings.TrimSpace(d))
	d = strings.TrimPrefix(d, "@")
	return strings.Trim(d, ".")
}
