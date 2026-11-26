package graph_events

import (
	"testing"

	"github.com/google/uuid"
)

func TestIsGraphPublicationCategory(t *testing.T) {
	allowed := []string{
		"Trabalhos completos publicados em anais de congressos",
		"Artigos completos publicados em periódicos",
		"Artigos aceitos para publicação",
		"Capítulos de livros publicados",
		"Livros publicados/organizados ou edições",
	}
	for _, category := range allowed {
		if !IsGraphPublicationCategory(category) {
			t.Fatalf("categoria elegível rejeitada: %q", category)
		}
	}

	denied := []string{
		"",
		"Resumos expandidos publicados em anais de congressos",
		"Resumos publicados em anais de congressos",
		"Apresentação de trabalho",
		"Programas de computador sem registro",
		"artigos completos publicados em periódicos",
	}
	for _, category := range denied {
		if IsGraphPublicationCategory(category) {
			t.Fatalf("categoria inelegível aceita: %q", category)
		}
	}
}

func TestFilterGraphPublicationsKeepsOrderAndPositions(t *testing.T) {
	pubs := []ProfessorPublicationData{
		{ID: uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000001"), Position: 0, Category: "Artigos completos publicados em periódicos", Title: "A", Details: "d"},
		{ID: uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000002"), Position: 1, Category: "Resumos expandidos publicados em anais de congressos", Title: "R", Details: "d"},
		{ID: uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000003"), Position: 2, Category: "Livros publicados/organizados ou edições", Title: "L", Details: "d"},
	}

	filtered := FilterGraphPublications(pubs)
	if len(filtered) != 2 {
		t.Fatalf("filtradas = %d, esperado 2", len(filtered))
	}
	if filtered[0].Position != 0 || filtered[1].Position != 2 {
		t.Fatalf("ordem/posições não preservadas: %+v", filtered)
	}

	if got := FilterGraphPublications(nil); got == nil || len(got) != 0 {
		t.Fatalf("filtro de nil deveria devolver slice vazio não-nulo")
	}
}
