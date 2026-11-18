package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound         = errors.New("auth: not found")
	ErrConflict         = errors.New("auth: conflict")
	ErrUnauthorized     = errors.New("auth: unauthorized")
	ErrUnknownProvider  = errors.New("auth: unknown provider")
	ErrInvalidState     = errors.New("auth: invalid oauth state")
	ErrInvalidCode      = errors.New("auth: invalid authorization code")
	ErrInvalidIdentity  = errors.New("auth: invalid provider identity")
	ErrEmailNotAllowed  = errors.New("auth: email domain not allowed")
	ErrEmailNotVerified = errors.New("auth: email not verified")
	ErrIdentityConflict = errors.New("auth: identity already linked to another user")
	ErrInvalidInput     = errors.New("auth: invalid input")
	// ErrForbidden indica que o usuário autenticado não pode executar a ação.
	// O middleware Bearer usa ErrUnauthorized; ações administrativas que
	// existem mas são restritas a contas locais usam ErrForbidden.
	ErrForbidden = errors.New("auth: forbidden")

	// ErrInvalidCredentials é o erro genérico do login local. Ele não distingue
	// e-mail inexistente, conta sem senha, senha incorreta ou e-mail fora da
	// política, evitando enumerar contas.
	ErrInvalidCredentials = errors.New("auth: invalid credentials")

	// ErrRoleInvariant indica que a operação de gestão de roles violaria uma
	// invariante do modelo (ex.: revogar professor com tcc-professor ativo ou
	// remover a última role base). O transporte mapeia para 400.
	ErrRoleInvariant = errors.New("auth: role invariant violated")
)

// User é a identidade local do Bússola. O vínculo com qualquer provedor
// externo fica em auth.user_identities, atrás de UserRepository.
type User struct {
	ID         uuid.UUID
	Email      string
	Name       string
	PictureURL string
	CreatedAt  time.Time
	UpdatedAt  *time.Time
}

// Identity é o resultado normalizado de um login em um provedor externo.
// ProviderUserID é o identificador estável do provedor (no Google, o claim `sub`).
type Identity struct {
	Provider       string
	ProviderUserID string
	Email          string
	EmailVerified  bool
	Name           string
	PictureURL     string
	HostedDomain   string
}

// AuthRequest carrega os valores efêmeros do fluxo OAuth/OIDC.
type AuthRequest struct {
	State        string
	Nonce        string
	PKCEVerifier string
}

// PendingLogin é o que o handler persiste no cookie curto entre /login e /callback.
type PendingLogin struct {
	Provider     string
	State        string
	Nonce        string
	PKCEVerifier string
}
