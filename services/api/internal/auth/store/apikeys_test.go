package store

import (
	"encoding/hex"
	"errors"
	"reflect"
	"strings"
	"testing"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

const sha256ABC = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

func TestHashToken(t *testing.T) {
	if got := HashToken("abc"); got != sha256ABC {
		t.Fatalf("HashToken(abc) = %q; esperava %q", got, sha256ABC)
	}
	if got := HashToken("abc"); got != HashToken("abc") {
		t.Fatal("HashToken não é determinístico")
	}
	if HashToken("abc") == HashToken("abd") {
		t.Fatal("HashToken devolveu o mesmo hash para entradas diferentes")
	}

	decoded, err := hex.DecodeString(HashToken("abc"))
	if err != nil {
		t.Fatalf("HashToken não devolveu hexadecimal válido: %v", err)
	}
	if len(decoded) != 32 {
		t.Fatalf("HashToken devolveu %d bytes; esperava 32", len(decoded))
	}
}

func TestNewAPIToken(t *testing.T) {
	token, tokenHash, tokenPrefix, err := newAPIToken()
	if err != nil {
		t.Fatalf("newAPIToken() erro: %v", err)
	}

	if !strings.HasPrefix(token, apiKeyNamespace) {
		t.Fatalf("token %q não começa com %q", token, apiKeyNamespace)
	}
	// 32 bytes em base64url sem padding viram 43 caracteres.
	if got, want := len(token), len(apiKeyNamespace)+43; got != want {
		t.Fatalf("comprimento do token = %d; esperava %d", got, want)
	}
	if tokenHash != HashToken(token) {
		t.Fatal("hash retornado não corresponde ao SHA-256 do token")
	}
	if tokenHash == token {
		t.Fatal("hash não pode ser igual ao token em claro")
	}
	if got, want := tokenPrefix, token[:len(apiKeyNamespace)+apiKeyVisiblePrefixChars]; got != want {
		t.Fatalf("prefixo = %q; esperava %q", got, want)
	}
	if strings.Contains(tokenHash, tokenPrefix) || strings.Contains(token, tokenHash) {
		t.Fatal("hash e prefixo não devem se sobrepor ao segredo completo")
	}

	secondToken, _, _, err := newAPIToken()
	if err != nil {
		t.Fatalf("segundo newAPIToken() erro: %v", err)
	}
	if secondToken == token {
		t.Fatal("dois tokens gerados não deveriam coincidir")
	}
}

func TestNormalizeApiKeyCreateNameRequired(t *testing.T) {
	for _, name := range []string{"", "   ", "\t\n"} {
		if _, err := normalizeApiKeyCreate(domain.ApiKeyCreate{Name: name}); !errors.Is(err, domain.ErrInvalidInput) {
			t.Fatalf("nome %q: erro = %v; esperava ErrInvalidInput", name, err)
		}
	}
}

func TestNormalizeApiKeyCreateOptionalFields(t *testing.T) {
	input, err := normalizeApiKeyCreate(domain.ApiKeyCreate{Name: "  deploy  "})
	if err != nil {
		t.Fatalf("normalizeApiKeyCreate() erro: %v", err)
	}
	if input.Name != "deploy" {
		t.Fatalf("nome = %q; esperava %q", input.Name, "deploy")
	}
	if input.Description != nil {
		t.Fatalf("descrição nil deveria permanecer nil; veio %q", *input.Description)
	}
	if input.ExpiresAt != nil {
		t.Fatal("expiração nil deveria permanecer nil")
	}

	blank := "   "
	input, err = normalizeApiKeyCreate(domain.ApiKeyCreate{Name: "key", Description: &blank})
	if err != nil {
		t.Fatalf("normalizeApiKeyCreate() erro: %v", err)
	}
	if input.Description != nil {
		t.Fatal("descrição só com espaços deveria virar nil")
	}

	description := "  pipeline de deploy  "
	input, err = normalizeApiKeyCreate(domain.ApiKeyCreate{Name: "key", Description: &description})
	if err != nil {
		t.Fatalf("normalizeApiKeyCreate() erro: %v", err)
	}
	if input.Description == nil || *input.Description != "pipeline de deploy" {
		t.Fatalf("descrição inesperada: %v", input.Description)
	}
}

// TestApiKeyDoesNotExposeSecret garante, no nível de tipo, que a entidade
// usada em listagens não carrega hash nem segredo. O valor em claro só existe
// em ApiKeyCreated.Token.
func TestApiKeyDoesNotExposeSecret(t *testing.T) {
	typ := reflect.TypeOf(domain.ApiKey{})
	for _, forbidden := range []string{"Token", "TokenHash", "Hash", "Secret"} {
		if _, found := typ.FieldByName(forbidden); found {
			t.Fatalf("domain.ApiKey não deveria expor o campo %q", forbidden)
		}
	}

	created := reflect.TypeOf(domain.ApiKeyCreated{})
	if _, found := created.FieldByName("Token"); !found {
		t.Fatal("domain.ApiKeyCreated deveria carregar o token em claro na criação")
	}
}
