package app

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"time"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
	"br.edu.utfpr.bussola/api/internal/auth/rbac"
)

type Service struct {
	users      domain.UserRepository
	sessions   domain.SessionManager
	hasher     domain.PasswordHasher
	providers  domain.ProviderRegistry
	policy     domain.EmailPolicy
	tokens     domain.TokenGenerator
	ids        domain.IDGenerator
	now        func() time.Time
	authorizer rbac.Authorizer
}

type BeginResult struct {
	RedirectURL string
	Pending     domain.PendingLogin
}

type CompleteInput struct {
	Provider string
	Code     string
	State    string
	Pending  domain.PendingLogin
}

type CompleteResult struct {
	User domain.User
}

func NewService(
	users domain.UserRepository,
	sessions domain.SessionManager,
	hasher domain.PasswordHasher,
	providers domain.ProviderRegistry,
	policy domain.EmailPolicy,
	tokens domain.TokenGenerator,
	ids domain.IDGenerator,
	now func() time.Time,
	authorizer rbac.Authorizer,
) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{
		users:      users,
		sessions:   sessions,
		hasher:     hasher,
		providers:  providers,
		policy:     policy,
		tokens:     tokens,
		ids:        ids,
		now:        now,
		authorizer: authorizer,
	}
}

func (s *Service) Begin(providerName string) (BeginResult, error) {
	provider, ok := s.providers.Get(providerName)
	if !ok {
		return BeginResult{}, fmt.Errorf("%w: %s", domain.ErrUnknownProvider, providerName)
	}

	state, err := s.tokens.NewToken()
	if err != nil {
		return BeginResult{}, fmt.Errorf("auth: generate state: %w", err)
	}
	nonce, err := s.tokens.NewToken()
	if err != nil {
		return BeginResult{}, fmt.Errorf("auth: generate nonce: %w", err)
	}
	verifier, err := s.tokens.NewToken()
	if err != nil {
		return BeginResult{}, fmt.Errorf("auth: generate pkce verifier: %w", err)
	}

	req := domain.AuthRequest{
		State:        state,
		Nonce:        nonce,
		PKCEVerifier: verifier,
	}
	return BeginResult{
		RedirectURL: provider.AuthCodeURL(req),
		Pending: domain.PendingLogin{
			Provider:     providerName,
			State:        state,
			Nonce:        nonce,
			PKCEVerifier: verifier,
		},
	}, nil
}

func (s *Service) Complete(ctx context.Context, in CompleteInput) (CompleteResult, error) {
	provider, ok := s.providers.Get(in.Provider)
	if !ok {
		return CompleteResult{}, fmt.Errorf("%w: %s", domain.ErrUnknownProvider, in.Provider)
	}
	if in.Pending.Provider == "" || in.Pending.Provider != in.Provider {
		return CompleteResult{}, domain.ErrInvalidState
	}
	if subtle.ConstantTimeCompare([]byte(in.State), []byte(in.Pending.State)) != 1 {
		return CompleteResult{}, domain.ErrInvalidState
	}
	if strings.TrimSpace(in.Code) == "" {
		return CompleteResult{}, domain.ErrInvalidCode
	}

	identity, err := provider.Exchange(ctx, in.Code, domain.AuthRequest{
		State:        in.Pending.State,
		Nonce:        in.Pending.Nonce,
		PKCEVerifier: in.Pending.PKCEVerifier,
	})
	if err != nil {
		return CompleteResult{}, err
	}

	identity.Provider = in.Provider
	identity.ProviderUserID = strings.TrimSpace(identity.ProviderUserID)
	identity.Email = strings.ToLower(strings.TrimSpace(identity.Email))
	identity.Name = strings.TrimSpace(identity.Name)

	if identity.ProviderUserID == "" {
		return CompleteResult{}, domain.ErrInvalidIdentity
	}
	if err := s.policy.Validate(identity); err != nil {
		return CompleteResult{}, err
	}

	now := s.now().UTC()
	user, err := s.users.UpsertFromProvider(ctx, identity, s.ids.New(), now)
	if err != nil {
		return CompleteResult{}, err
	}

	if err := s.ensureBaseRoleIfMissing(ctx, user); err != nil {
		return CompleteResult{}, err
	}

	if err := s.sessions.Login(ctx, user.ID); err != nil {
		return CompleteResult{}, fmt.Errorf("auth: create session: %w", err)
	}

	return CompleteResult{User: user}, nil
}

func (s *Service) LoginWithPassword(ctx context.Context, email, password string) (domain.User, error) {
	if s.hasher == nil {
		return domain.User{}, errors.New("auth: password hasher is not configured")
	}

	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return domain.User{}, domain.ErrInvalidCredentials
	}

	user, err := s.users.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.User{}, domain.ErrInvalidCredentials
		}
		return domain.User{}, err
	}

	hash, err := s.users.GetPasswordHash(ctx, user.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.User{}, domain.ErrInvalidCredentials
		}
		return domain.User{}, err
	}

	if err := s.hasher.Verify(hash, password); err != nil {
		return domain.User{}, domain.ErrInvalidCredentials
	}

	if err := s.policy.Validate(domain.Identity{Email: user.Email, EmailVerified: true}); err != nil {
		return domain.User{}, domain.ErrInvalidCredentials
	}

	if err := s.ensureBaseRoleIfMissing(ctx, *user); err != nil {
		return domain.User{}, err
	}

	if err := s.sessions.Login(ctx, user.ID); err != nil {
		return domain.User{}, fmt.Errorf("auth: create session: %w", err)
	}

	return *user, nil
}

func (s *Service) ensureBaseRoleIfMissing(ctx context.Context, user domain.User) error {
	if s.authorizer == nil {
		return nil
	}
	roles, err := s.authorizer.RolesFor(ctx, user.ID.String())
	if err != nil {
		return fmt.Errorf("auth: list roles: %w", err)
	}
	if len(roles) > 0 {
		return nil
	}
	baseRole, err := rbac.BaseRoleForEmail(user.Email)
	if err != nil {
		return fmt.Errorf("auth: resolve base role: %w", err)
	}
	if err := s.authorizer.Grant(ctx, user.ID.String(), baseRole); err != nil {
		return fmt.Errorf("auth: grant base role: %w", err)
	}
	return nil
}

func (s *Service) CurrentRoles(ctx context.Context) ([]string, error) {
	user, err := s.CurrentUser(ctx)
	if err != nil {
		if errors.Is(err, domain.ErrUnauthorized) {
			return rbac.CurrentRoles(ctx, s.authorizer)
		}
		return nil, err
	}
	return rbac.CurrentRoles(domain.WithUser(ctx, user), s.authorizer)
}

func (s *Service) CurrentUser(ctx context.Context) (*domain.User, error) {
	if user, ok := domain.UserFromContext(ctx); ok {
		return user, nil
	}

	userID, err := s.sessions.UserID(ctx)
	if err != nil {
		if errors.Is(err, domain.ErrUnauthorized) {
			return nil, domain.ErrUnauthorized
		}
		return nil, err
	}

	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, err
	}
	return user, nil
}

func (s *Service) Logout(ctx context.Context) error {
	return s.sessions.Logout(ctx)
}
