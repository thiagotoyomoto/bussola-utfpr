// Package hash implementa domain.PasswordHasher com Argon2id e codificação
// PHC (`$argon2id$v=19$m=...,t=...,p=...$salt$key`).
//
// O adapter não guarda a senha em claro e nunca a inclui em erros. A
// verificação compara as chaves derivadas em tempo constante e devolve um
// único erro genérico para qualquer falha.
package hash

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

// Defaults OWASP para Argon2id.
const (
	DefaultMemoryKiB   uint32 = 64 * 1024 // 64 MiB
	DefaultIterations  uint32 = 3
	DefaultParallelism uint8  = 4
	DefaultSaltLength  uint32 = 16
	DefaultKeyLength   uint32 = 32
)

// Limites aplicados ao ler hashes para evitar parâmetros absurdos (por
// exemplo, um hash corrompido que peça memória excessiva) e panics do Argon2.
const (
	maxMemoryKiB   uint32 = 2 * 1024 * 1024 // 2 GiB
	maxIterations  uint32 = 64
	maxParallelism uint8  = 64
	maxSaltLength  uint32 = 64
	maxKeyLength   uint32 = 64
)

const algorithm = "argon2id"

// ErrMismatch é o erro genérico de Verify: não distingue senha incorreta,
// hash malformado, parâmetros inválidos ou versão/ algoritmo desconhecidos.
var ErrMismatch = errors.New("auth: password verification failed")

// Config define os parâmetros de custo do Argon2id. Campos zero assumem os
// defaults OWASP. Memory está em KiB.
type Config struct {
	Memory      uint32
	Iterations  uint32
	Parallelism uint8
	SaltLength  uint32
	KeyLength   uint32
}

// Argon2id implementa domain.PasswordHasher com Argon2id.
type Argon2id struct {
	cfg Config
}

var _ domain.PasswordHasher = (*Argon2id)(nil)

// NewArgon2id cria o hasher aplicando os defaults OWASP aos campos zero.
func NewArgon2id(cfg Config) (*Argon2id, error) {
	cfg = cfg.withDefaults()
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &Argon2id{cfg: cfg}, nil
}

func (c Config) withDefaults() Config {
	if c.Memory == 0 {
		c.Memory = DefaultMemoryKiB
	}
	if c.Iterations == 0 {
		c.Iterations = DefaultIterations
	}
	if c.Parallelism == 0 {
		c.Parallelism = DefaultParallelism
	}
	if c.SaltLength == 0 {
		c.SaltLength = DefaultSaltLength
	}
	if c.KeyLength == 0 {
		c.KeyLength = DefaultKeyLength
	}
	return c
}

func (c Config) validate() error {
	switch {
	case c.Memory > maxMemoryKiB:
		return fmt.Errorf("auth: argon2 memory must be at most %d KiB", maxMemoryKiB)
	case c.Iterations > maxIterations:
		return fmt.Errorf("auth: argon2 iterations must be at most %d", maxIterations)
	case c.Parallelism > maxParallelism:
		return fmt.Errorf("auth: argon2 parallelism must be at most %d", maxParallelism)
	case c.SaltLength > maxSaltLength:
		return fmt.Errorf("auth: argon2 salt length must be at most %d bytes", maxSaltLength)
	case c.KeyLength > maxKeyLength:
		return fmt.Errorf("auth: argon2 key length must be at most %d bytes", maxKeyLength)
	}
	return nil
}

// Hash deriva uma chave com sal aleatório e devolve o hash em formato PHC.
// O retorno não contém a senha em claro.
func (h *Argon2id) Hash(password string) (string, error) {
	salt := make([]byte, h.cfg.SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("auth: generate password salt: %w", err)
	}

	key := argon2.IDKey(
		[]byte(password),
		salt,
		h.cfg.Iterations,
		h.cfg.Memory,
		h.cfg.Parallelism,
		h.cfg.KeyLength,
	)

	return fmt.Sprintf(
		"$%s$v=%d$m=%d,t=%d,p=%d$%s$%s",
		algorithm,
		argon2.Version,
		h.cfg.Memory,
		h.cfg.Iterations,
		h.cfg.Parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// Verify recalcula a chave usando os parâmetros gravados no próprio hash PHC
// e a compara em tempo constante com a chave esperada. Qualquer falha retorna
// ErrMismatch, sem detalhar o motivo.
func (h *Argon2id) Verify(encodedHash, password string) error {
	params, err := decode(encodedHash)
	if err != nil {
		return ErrMismatch
	}

	key := argon2.IDKey(
		[]byte(password),
		params.salt,
		params.iterations,
		params.memory,
		params.parallelism,
		uint32(len(params.key)),
	)
	if subtle.ConstantTimeCompare(key, params.key) != 1 {
		return ErrMismatch
	}
	return nil
}

type parameters struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
	salt        []byte
	key         []byte
}

func decode(encodedHash string) (parameters, error) {
	var params parameters

	// Formato: $argon2id$v=19$m=...,t=...,p=...$salt$key
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 || parts[0] != "" {
		return params, ErrMismatch
	}
	if parts[1] != algorithm {
		return params, ErrMismatch
	}

	version, err := parseParam(parts[2], "v", 32)
	if err != nil || version != argon2.Version {
		return params, ErrMismatch
	}

	fields := strings.Split(parts[3], ",")
	if len(fields) != 3 {
		return params, ErrMismatch
	}
	memory, err := parseParam(fields[0], "m", 32)
	if err != nil {
		return params, ErrMismatch
	}
	iterations, err := parseParam(fields[1], "t", 32)
	if err != nil {
		return params, ErrMismatch
	}
	parallelism, err := parseParam(fields[2], "p", 8)
	if err != nil {
		return params, ErrMismatch
	}

	salt, err := base64.RawStdEncoding.Strict().DecodeString(parts[4])
	if err != nil {
		return params, ErrMismatch
	}
	key, err := base64.RawStdEncoding.Strict().DecodeString(parts[5])
	if err != nil {
		return params, ErrMismatch
	}

	params = parameters{
		memory:      uint32(memory),
		iterations:  uint32(iterations),
		parallelism: uint8(parallelism),
		salt:        salt,
		key:         key,
	}
	if err := params.validate(); err != nil {
		return parameters{}, ErrMismatch
	}
	return params, nil
}

func (p parameters) validate() error {
	switch {
	case p.memory == 0 || p.memory > maxMemoryKiB:
		return ErrMismatch
	case p.iterations == 0 || p.iterations > maxIterations:
		return ErrMismatch
	case p.parallelism == 0 || p.parallelism > maxParallelism:
		return ErrMismatch
	case len(p.salt) == 0 || uint32(len(p.salt)) > maxSaltLength:
		return ErrMismatch
	case len(p.key) == 0 || uint32(len(p.key)) > maxKeyLength:
		return ErrMismatch
	}
	return nil
}

func parseParam(field, name string, bits int) (uint64, error) {
	raw, ok := strings.CutPrefix(field, name+"=")
	if !ok || raw == "" {
		return 0, ErrMismatch
	}
	value, err := strconv.ParseUint(raw, 10, bits)
	if err != nil {
		return 0, ErrMismatch
	}
	return value, nil
}
