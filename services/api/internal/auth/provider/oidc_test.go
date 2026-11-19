package provider

import (
	"net/url"
	"testing"

	"golang.org/x/oauth2"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

func TestOIDCAuthCodeURL(t *testing.T) {
	provider := &OIDC{
		name: "google",
		oauth2: &oauth2.Config{
			ClientID:     "client-id",
			ClientSecret: "client-secret",
			RedirectURL:  "http://localhost:8080/auth/v1/google/callback",
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://accounts.google.com/o/oauth2/auth",
				TokenURL: "https://oauth2.googleapis.com/token",
			},
			Scopes: []string{"openid", "email", "profile"},
		},
	}

	raw := provider.AuthCodeURL(domain.AuthRequest{
		State:        "state-1",
		Nonce:        "nonce-1",
		PKCEVerifier: "verifier-1",
	})

	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	query := parsed.Query()

	assertQuery(t, query, "client_id", "client-id")
	assertQuery(t, query, "redirect_uri", "http://localhost:8080/auth/v1/google/callback")
	assertQuery(t, query, "response_type", "code")
	assertQuery(t, query, "scope", "openid email profile")
	assertQuery(t, query, "state", "state-1")
	assertQuery(t, query, "nonce", "nonce-1")
	assertQuery(t, query, "code_challenge_method", "S256")
	assertQuery(t, query, "code_challenge", oauth2.S256ChallengeFromVerifier("verifier-1"))
}

func TestOIDCName(t *testing.T) {
	provider := &OIDC{name: "google"}
	if got := provider.Name(); got != "google" {
		t.Fatalf("Name() = %q", got)
	}
}

func assertQuery(t *testing.T, query url.Values, key, want string) {
	t.Helper()
	if got := query.Get(key); got != want {
		t.Fatalf("query %q = %q, want %q", key, got, want)
	}
}
