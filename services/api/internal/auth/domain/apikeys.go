package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/google/uuid"
)

// HashToken devolve o SHA-256 em hexadecimal usado em token_hash. O store
// persiste esse valor e o middleware Bearer usa a mesma função para hashear o
// segredo apresentado antes do lookup, sem nunca guardar o token em claro.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// ApiKey é uma API Key administrativa vinculada a um usuário. O hash do token
// e o segredo em claro nunca aparecem nesta estrutura: o valor só é devolvido
// no resultado da criação (ApiKeyCreated.Token).
type ApiKey struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	Name        string
	Description *string
	TokenPrefix string
	ExpiresAt   *time.Time
	RevokedAt   *time.Time
	CreatedAt   time.Time
	LastUsedAt  *time.Time
}

// ApiKeyCreate são os dados aceitos na emissão de uma key. Name é obrigatório;
// Description e ExpiresAt aceitam nil (sem descrição e sem expiração).
type ApiKeyCreate struct {
	Name        string
	Description *string
	ExpiresAt   *time.Time
}

// ApiKeyCreated é o resultado da criação. Token carrega o segredo em claro e
// é a única oportunidade de exibi-lo; o banco guarda apenas o SHA-256.
type ApiKeyCreated struct {
	ApiKey
	Token string
}

// ResolvedApiKey é a resolução de um token apresentado no middleware Bearer:
// a key ativa e o usuário dono, que herda o acesso.
type ResolvedApiKey struct {
	Key  ApiKey
	User User
}
