package provider

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

var (
	ErrMissingIDToken = errors.New("auth: id_token missing from token response")
	ErrMissingSubject = errors.New("auth: id_token missing sub")
	ErrNonceMismatch  = errors.New("auth: oidc nonce mismatch")
)

type OIDCConfig struct {
	Name         string
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURL  string
	Scopes       []string
}

// OIDC é um Provider genérico. Google é apenas:
//
//	OIDCConfig{Name: "google", Issuer: "https://accounts.google.com", ...}
//
// Qualquer outro provedor OIDC usa a mesma implementação.
type OIDC struct {
	name     string
	oauth2   *oauth2.Config
	verifier *oidc.IDTokenVerifier
}

func NewOIDC(ctx context.Context, cfg OIDCConfig) (*OIDC, error) {
	if cfg.Name == "" {
		return nil, errors.New("auth: oidc provider name is required")
	}
	if cfg.Issuer == "" {
		return nil, fmt.Errorf("auth: oidc issuer is required for %q", cfg.Name)
	}
	if cfg.ClientID == "" {
		return nil, fmt.Errorf("auth: oidc client id is required for %q", cfg.Name)
	}
	if cfg.ClientSecret == "" {
		return nil, fmt.Errorf("auth: oidc client secret is required for %q", cfg.Name)
	}
	if cfg.RedirectURL == "" {
		return nil, fmt.Errorf("auth: oidc redirect url is required for %q", cfg.Name)
	}

	discovered, err := oidc.NewProvider(ctx, cfg.Issuer)
	if err != nil {
		return nil, fmt.Errorf("auth: oidc discovery for %q: %w", cfg.Name, err)
	}

	scopes := cfg.Scopes
	if len(scopes) == 0 {
		scopes = []string{oidc.ScopeOpenID, "email", "profile"}
	}

	return &OIDC{
		name: cfg.Name,
		oauth2: &oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURL:  cfg.RedirectURL,
			Endpoint:     discovered.Endpoint(),
			Scopes:       scopes,
		},
		verifier: discovered.Verifier(&oidc.Config{ClientID: cfg.ClientID}),
	}, nil
}

func (o *OIDC) Name() string { return o.name }

func (o *OIDC) AuthCodeURL(req domain.AuthRequest) string {
	opts := []oauth2.AuthCodeOption{oidc.Nonce(req.Nonce)}
	if req.PKCEVerifier != "" {
		opts = append(opts, oauth2.S256ChallengeOption(req.PKCEVerifier))
	}
	return o.oauth2.AuthCodeURL(req.State, opts...)
}

func (o *OIDC) Exchange(ctx context.Context, code string, req domain.AuthRequest) (domain.Identity, error) {
	var opts []oauth2.AuthCodeOption
	if req.PKCEVerifier != "" {
		opts = append(opts, oauth2.VerifierOption(req.PKCEVerifier))
	}

	token, err := o.oauth2.Exchange(ctx, code, opts...)
	if err != nil {
		return domain.Identity{}, fmt.Errorf("auth: exchange authorization code: %w", err)
	}

	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return domain.Identity{}, ErrMissingIDToken
	}

	idToken, err := o.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return domain.Identity{}, fmt.Errorf("auth: verify id_token: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(req.Nonce)) != 1 {
		return domain.Identity{}, ErrNonceMismatch
	}

	var claims struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
		HostedDomain  string `json:"hd"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return domain.Identity{}, fmt.Errorf("auth: parse id_token claims: %w", err)
	}
	if claims.Sub == "" {
		return domain.Identity{}, ErrMissingSubject
	}

	return domain.Identity{
		Provider:       o.name,
		ProviderUserID: claims.Sub,
		Email:          claims.Email,
		EmailVerified:  claims.EmailVerified,
		Name:           claims.Name,
		PictureURL:     claims.Picture,
		HostedDomain:   claims.HostedDomain,
	}, nil
}
