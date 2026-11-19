package store

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

// TestPostgresUpsertKnowledgeAreaIsIdempotent grava a réplica de um nó do
// catálogo do `lattes` e repete a gravação: o segundo upsert deve atualizar a
// linha sem duplicar (redelivery do consumer é seguro).
func TestPostgresUpsertKnowledgeAreaIsIdempotent(t *testing.T) {
	pool := registryTestPool(t)
	truncateRegistryTables(t, pool)
	store := newRegistryTestStore(pool)
	ctx := context.Background()

	id := uuid.Must(uuid.NewV7())
	first, err := store.UpsertKnowledgeArea(ctx, domain.KnowledgeArea{
		ID:         id,
		Name:       "Ciências Exatas e da Terra",
		Normalized: "ciencias-exatas-e-da-terra",
		Level:      1,
		Path:       "ciencias-exatas-e-da-terra",
	})
	if err != nil {
		t.Fatalf("upsert inicial: %v", err)
	}
	if first.ID != id || first.ParentID != nil {
		t.Fatalf("réplica inicial inesperada: %+v", first)
	}

	childID := uuid.Must(uuid.NewV7())
	if _, err := store.UpsertKnowledgeArea(ctx, domain.KnowledgeArea{
		ID:         childID,
		Name:       "Ciência da Computação",
		Normalized: "ciencia-da-computacao",
		ParentID:   &id,
		Level:      2,
		Path:       "ciencias-exatas-e-da-terra/ciencia-da-computacao",
	}); err != nil {
		t.Fatalf("upsert do filho (pai ainda sem constraint cruzada): %v", err)
	}

	second, err := store.UpsertKnowledgeArea(ctx, domain.KnowledgeArea{
		ID:         id,
		Name:       "Ciências Exatas e da Terra (atualizado)",
		Normalized: "ciencias-exatas-e-da-terra",
		Level:      1,
		Path:       "ciencias-exatas-e-da-terra",
	})
	if err != nil {
		t.Fatalf("segundo upsert: %v", err)
	}
	if second.Name != "Ciências Exatas e da Terra (atualizado)" {
		t.Fatalf("upsert não atualizou: %+v", second)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM registry."knowledge_area"`); got != 2 {
		t.Fatalf("linhas em knowledge_area = %d; esperava 2", got)
	}
}
