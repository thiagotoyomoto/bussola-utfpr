package hash

import (
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"testing"
)

const testPassword = "correct horse battery staple"

// cheapConfig reduz o custo para os testes que não precisam medir os defaults.
func cheapConfig() Config {
	return Config{
		Memory:      1024,
		Iterations:  1,
		Parallelism: 1,
	}
}

func newHasher(t *testing.T, cfg Config) *Argon2id {
	t.Helper()
	h, err := NewArgon2id(cfg)
	if err != nil {
		t.Fatalf("NewArgon2id() error = %v", err)
	}
	return h
}

func TestArgon2idHashFormat(t *testing.T) {
	h := newHasher(t, Config{})

	encoded, err := h.Hash(testPassword)
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Fatalf("Hash() = %q, want prefix $argon2id$v=19$m=65536,t=3,p=4$", encoded)
	}
	if strings.Contains(encoded, testPassword) {
		t.Fatal("Hash() must not contain the password in clear")
	}

	params, err := decode(encoded)
	if err != nil {
		t.Fatalf("decode(Hash()) error = %v", err)
	}
	if params.memory != DefaultMemoryKiB {
		t.Errorf("memory = %d, want %d", params.memory, DefaultMemoryKiB)
	}
	if params.iterations != DefaultIterations {
		t.Errorf("iterations = %d, want %d", params.iterations, DefaultIterations)
	}
	if params.parallelism != DefaultParallelism {
		t.Errorf("parallelism = %d, want %d", params.parallelism, DefaultParallelism)
	}
	if len(params.salt) != int(DefaultSaltLength) {
		t.Errorf("salt length = %d, want %d", len(params.salt), DefaultSaltLength)
	}
	if len(params.key) != int(DefaultKeyLength) {
		t.Errorf("key length = %d, want %d", len(params.key), DefaultKeyLength)
	}

	if err := h.Verify(encoded, testPassword); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
}

func TestArgon2idHashUsesRandomSalt(t *testing.T) {
	h := newHasher(t, cheapConfig())

	first, err := h.Hash(testPassword)
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	second, err := h.Hash(testPassword)
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	if first == second {
		t.Fatal("Hash() must use a random salt and produce different outputs")
	}
	if err := h.Verify(first, testPassword); err != nil {
		t.Fatalf("Verify(first) error = %v", err)
	}
	if err := h.Verify(second, testPassword); err != nil {
		t.Fatalf("Verify(second) error = %v", err)
	}
}

func TestArgon2idVerify(t *testing.T) {
	h := newHasher(t, cheapConfig())
	encoded, err := h.Hash(testPassword)
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}

	t.Run("correct password", func(t *testing.T) {
		if err := h.Verify(encoded, testPassword); err != nil {
			t.Fatalf("Verify() error = %v", err)
		}
	})

	t.Run("wrong password", func(t *testing.T) {
		if err := h.Verify(encoded, "wrong password"); !errors.Is(err, ErrMismatch) {
			t.Fatalf("Verify() error = %v, want ErrMismatch", err)
		}
	})

	t.Run("empty password", func(t *testing.T) {
		if err := h.Verify(encoded, ""); !errors.Is(err, ErrMismatch) {
			t.Fatalf("Verify() error = %v, want ErrMismatch", err)
		}
	})

	t.Run("tampered key", func(t *testing.T) {
		if err := h.Verify(tamperPart(t, encoded, 5), testPassword); !errors.Is(err, ErrMismatch) {
			t.Fatalf("Verify() error = %v, want ErrMismatch", err)
		}
	})

	t.Run("tampered salt", func(t *testing.T) {
		if err := h.Verify(tamperPart(t, encoded, 4), testPassword); !errors.Is(err, ErrMismatch) {
			t.Fatalf("Verify() error = %v, want ErrMismatch", err)
		}
	})

	t.Run("tampered parameters", func(t *testing.T) {
		parts := strings.Split(encoded, "$")
		parts[3] = "m=2048,t=1,p=1"
		if err := h.Verify(strings.Join(parts, "$"), testPassword); !errors.Is(err, ErrMismatch) {
			t.Fatalf("Verify() error = %v, want ErrMismatch", err)
		}
	})

	t.Run("tampered version", func(t *testing.T) {
		parts := strings.Split(encoded, "$")
		parts[2] = "v=18"
		if err := h.Verify(strings.Join(parts, "$"), testPassword); !errors.Is(err, ErrMismatch) {
			t.Fatalf("Verify() error = %v, want ErrMismatch", err)
		}
	})

	t.Run("tampered algorithm", func(t *testing.T) {
		parts := strings.Split(encoded, "$")
		parts[1] = "argon2i"
		if err := h.Verify(strings.Join(parts, "$"), testPassword); !errors.Is(err, ErrMismatch) {
			t.Fatalf("Verify() error = %v, want ErrMismatch", err)
		}
	})
}

func TestArgon2idVerifyRejectsMalformedHash(t *testing.T) {
	h := newHasher(t, cheapConfig())
	encoded, err := h.Hash(testPassword)
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	parts := strings.Split(encoded, "$")

	tests := []struct {
		name string
		hash string
	}{
		{name: "empty", hash: ""},
		{name: "not PHC", hash: "plain-text"},
		{name: "too few parts", hash: strings.Join(parts[:5], "$")},
		{name: "too many parts", hash: encoded + "$extra"},
		{name: "missing algorithm", hash: "$" + strings.Join(parts[2:], "$")},
		{
			name: "zero iterations",
			hash: replaceParam(encoded, "t=1", "t=0"),
		},
		{
			name: "zero parallelism",
			hash: replaceParam(encoded, "p=1", "p=0"),
		},
		{
			name: "zero memory",
			hash: replaceParam(encoded, "m=1024", "m=0"),
		},
		{
			name: "non numeric parameter",
			hash: replaceParam(encoded, "m=1024", "m=abc"),
		},
		{
			name: "invalid salt base64",
			hash: replacePart(encoded, 4, "***"),
		},
		{
			name: "invalid key base64",
			hash: replacePart(encoded, 5, "***"),
		},
		{
			name: "empty salt",
			hash: replacePart(encoded, 4, ""),
		},
		{
			name: "empty key",
			hash: replacePart(encoded, 5, ""),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("Verify() panicked: %v", r)
				}
			}()
			if err := h.Verify(tt.hash, testPassword); !errors.Is(err, ErrMismatch) {
				t.Fatalf("Verify() error = %v, want ErrMismatch", err)
			}
		})
	}
}

func TestArgon2idVerifyUsesParametersFromHash(t *testing.T) {
	hashingHasher := newHasher(t, Config{
		Memory:      2048,
		Iterations:  2,
		Parallelism: 2,
		SaltLength:  24,
		KeyLength:   48,
	})
	encoded, err := hashingHasher.Hash(testPassword)
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}

	// Um hasher com outros defaults ainda deve verificar o hash existente,
	// pois os parâmetros de custo vêm do próprio PHC.
	verifyingHasher := newHasher(t, cheapConfig())
	if err := verifyingHasher.Verify(encoded, testPassword); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if err := verifyingHasher.Verify(encoded, "wrong password"); !errors.Is(err, ErrMismatch) {
		t.Fatalf("Verify(wrong) error = %v, want ErrMismatch", err)
	}
}

func TestNewArgon2idRejectsInvalidConfig(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
	}{
		{name: "memory too large", cfg: Config{Memory: maxMemoryKiB + 1}},
		{name: "iterations too large", cfg: Config{Iterations: maxIterations + 1}},
		{name: "parallelism too large", cfg: Config{Parallelism: maxParallelism + 1}},
		{name: "salt too large", cfg: Config{SaltLength: maxSaltLength + 1}},
		{name: "key too large", cfg: Config{KeyLength: maxKeyLength + 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewArgon2id(tt.cfg); err == nil {
				t.Fatal("NewArgon2id() error = nil, want error")
			}
		})
	}
}

func TestArgon2idConcurrentUse(t *testing.T) {
	h := newHasher(t, cheapConfig())
	encoded, err := h.Hash(testPassword)
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := h.Verify(encoded, testPassword); err != nil {
				t.Errorf("Verify() error = %v", err)
			}
			if _, err := h.Hash(testPassword); err != nil {
				t.Errorf("Hash() error = %v", err)
			}
		}()
	}
	wg.Wait()
}

func tamperPart(t *testing.T, encoded string, index int) string {
	t.Helper()
	parts := strings.Split(encoded, "$")
	raw, err := base64.RawStdEncoding.Strict().DecodeString(parts[index])
	if err != nil {
		t.Fatalf("decode part %d: %v", index, err)
	}
	if len(raw) == 0 {
		t.Fatalf("part %d is empty", index)
	}
	raw[0] ^= 0xff
	parts[index] = base64.RawStdEncoding.EncodeToString(raw)
	return strings.Join(parts, "$")
}

func replacePart(encoded string, index int, value string) string {
	parts := strings.Split(encoded, "$")
	parts[index] = value
	return strings.Join(parts, "$")
}

func replaceParam(encoded, from, to string) string {
	return strings.Replace(encoded, from, to, 1)
}
