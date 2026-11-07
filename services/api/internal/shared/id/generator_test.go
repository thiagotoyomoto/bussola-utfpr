package id

import (
	"testing"

	"github.com/google/uuid"
)

func TestGeneratorNew(t *testing.T) {
	got := Generator{}.New()

	if got == uuid.Nil {
		t.Fatal("New() retornou UUID nulo")
	}
	if version := got.Version(); version != 7 {
		t.Fatalf("New() retornou UUID versão %d, esperava 7", version)
	}
}

func TestGeneratorNewUnique(t *testing.T) {
	gen := Generator{}
	seen := make(map[uuid.UUID]struct{}, 100)

	for range 100 {
		id := gen.New()
		if _, ok := seen[id]; ok {
			t.Fatalf("New() retornou UUID duplicado: %s", id)
		}
		seen[id] = struct{}{}
	}
}
