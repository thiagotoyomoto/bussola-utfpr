// Package provision implementa o provisionamento administrativo de contas
// locais de e-mail e senha.
//
// Não existe auto-cadastro: o comando `cmd/auth-passwd` usa este pacote para
// criar um usuário ausente ou atualizar o hash de um usuário existente. A senha
// em claro só existe em memória durante a operação e nunca é logada.
package provision

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
	"br.edu.utfpr.bussola/api/internal/auth/policy"
)

// MinPasswordLength é a complexidade mínima adotada nesta etapa. O plano
// deixou 8 vs 12 em aberto; adotamos 12 como hipótese conservadora.
const MinPasswordLength = 12

var (
	// ErrInvalidEmail indica que o e-mail não passou na política de domínios.
	ErrInvalidEmail = errors.New("provision: email not allowed")
	// ErrWeakPassword indica que a senha não atende à complexidade mínima.
	ErrWeakPassword = errors.New("provision: password does not meet complexity requirements")
)

// UserStore é a porta mínima de persistência do provisionamento. A
// implementação Postgres grava auth.users + auth.user_passwords na mesma transação.
type UserStore interface {
	UpsertPasswordUser(
		ctx context.Context,
		email string,
		name string,
		newUserID uuid.UUID,
		hash string,
		now time.Time,
	) (domain.User, bool, error)
}

// Service orquestra validação e gravação de contas locais.
type Service struct {
	store  UserStore
	hasher domain.PasswordHasher
	ids    domain.IDGenerator
	policy *policy.EmailDomains
	now    func() time.Time
}

// Result informa a conta provisionada e se ela acabou de ser criada.
type Result struct {
	User    domain.User
	Created bool
}

// New monta o serviço. allowedDomains segue a mesma política do login Google
// (`utfpr.edu.br` e subdomínios). Contas locais são consideradas verificadas
// porque são criadas por um administrador.
func New(
	store UserStore,
	hasher domain.PasswordHasher,
	ids domain.IDGenerator,
	allowedDomains []string,
) (*Service, error) {
	if store == nil {
		return nil, errors.New("provision: user store is required")
	}
	if hasher == nil {
		return nil, errors.New("provision: password hasher is required")
	}
	if ids == nil {
		return nil, errors.New("provision: id generator is required")
	}
	if len(allowedDomains) == 0 {
		return nil, errors.New("provision: at least one allowed email domain is required")
	}
	return &Service{
		store:  store,
		hasher: hasher,
		ids:    ids,
		policy: policy.NewEmailDomains(allowedDomains, true),
		now:    time.Now,
	}, nil
}

// Provision valida o e-mail e a senha, calcula o hash Argon2id e cria ou
// atualiza a conta. O parâmetro password é um buffer mutável para que o
// chamador possa zerá-lo; este pacote não o retém nem o inclui em erros.
func (s *Service) Provision(ctx context.Context, email, name string, password []byte) (Result, error) {
	email = normalizeEmail(email)
	if email == "" {
		return Result{}, ErrInvalidEmail
	}
	if err := s.policy.Validate(domain.Identity{Email: email, EmailVerified: true}); err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrInvalidEmail, err)
	}
	if err := ValidatePassword(password); err != nil {
		return Result{}, err
	}

	name = strings.TrimSpace(name)
	if name == "" {
		name = defaultName(email)
	}

	encodedHash, err := s.hasher.Hash(string(password))
	if err != nil {
		return Result{}, fmt.Errorf("provision: hash password: %w", err)
	}

	user, created, err := s.store.UpsertPasswordUser(
		ctx,
		email,
		name,
		s.ids.New(),
		encodedHash,
		s.now().UTC(),
	)
	if err != nil {
		return Result{}, err
	}
	return Result{User: user, Created: created}, nil
}

// ValidatePassword aplica a complexidade mínima de 12 caracteres (contados
// como runas, não bytes).
func ValidatePassword(password []byte) error {
	if utf8.RuneCount(password) < MinPasswordLength {
		return fmt.Errorf("%w: mínimo de %d caracteres", ErrWeakPassword, MinPasswordLength)
	}
	return nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func defaultName(email string) string {
	if local, _, found := strings.Cut(email, "@"); found && local != "" {
		return local
	}
	return email
}
