package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

func TestPostgresBackfillPublications(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := NewPostgres(pool, func() uuid.UUID { return uuid.Must(uuid.NewV7()) })
	professorID := uuid.Must(uuid.NewV7())
	curriculumID := uuid.Must(uuid.NewV7())

	// Currículo histórico: o primeiro registro tem a forma nova do parser; o
	// segundo é legado (sem title/details) e depende do fallback
	// title = texto da citação, details = texto da citação.
	content := json.RawMessage(`{
		"publications": [
			{
				"category": "Artigos completos publicados em periódicos",
				"title": "Subclasses of Circular-Arc Bigraphs",
				"details": "GROSHAUS, MARINA ; KOLBERG, FABRICIO SCHIAVON. ENTCS, 2019.",
				"text": "GROSHAUS, MARINA ; KOLBERG, FABRICIO SCHIAVON. Subclasses of Circular-Arc Bigraphs. ENTCS, 2019.",
				"year": "2019",
				"doi": "http://dx.doi.org/10.1016/j.entcs.2019.08.044"
			},
			{
				"category": "Capítulos de livros publicados",
				"text": "SILVA, A. Um capítulo sem título estruturado. Editora, 2018.",
				"year": "1800"
			}
		]
	}`)
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO lattes.professor_lattes_curriculum (id, professor_id, content)
		VALUES ($1, $2, $3)`, curriculumID, professorID, content); err != nil {
		t.Fatalf("inserir currículo: %v", err)
	}

	ctx := context.Background()
	stats, err := store.BackfillPublications(ctx)
	if err != nil {
		t.Fatalf("BackfillPublications: %v", err)
	}
	if stats.Curricula != 1 || stats.Publications != 2 {
		t.Fatalf("stats = %+v; esperava 1 currículo e 2 publicações", stats)
	}

	type row struct {
		position int
		category string
		title    string
		details  string
		year     sql.NullInt64
		doi      sql.NullString
	}
	rows, err := pool.Query(ctx, `
		SELECT position, category, title, details, year::int, doi
		  FROM lattes.professor_publication
		 WHERE professor_id = $1
		 ORDER BY position`, professorID)
	if err != nil {
		t.Fatalf("consultar publicações: %v", err)
	}
	defer rows.Close()

	stored := make([]row, 0, 2)
	for rows.Next() {
		var value row
		if err := rows.Scan(
			&value.position, &value.category, &value.title,
			&value.details, &value.year, &value.doi,
		); err != nil {
			t.Fatalf("ler publicação: %v", err)
		}
		stored = append(stored, value)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterar publicações: %v", err)
	}
	if len(stored) != 2 {
		t.Fatalf("publicações persistidas = %d; esperava 2", len(stored))
	}

	first := stored[0]
	if first.position != 0 ||
		first.title != "Subclasses of Circular-Arc Bigraphs" ||
		!first.year.Valid || first.year.Int64 != 2019 ||
		!first.doi.Valid || first.doi.String != "http://dx.doi.org/10.1016/j.entcs.2019.08.044" {
		t.Fatalf("primeira publicação = %+v", first)
	}

	second := stored[1]
	citation := "SILVA, A. Um capítulo sem título estruturado. Editora, 2018."
	if second.position != 1 || second.title != citation || second.details != citation {
		t.Fatalf("segunda publicação (fallback) = %+v", second)
	}
	if second.year.Valid {
		t.Fatalf("ano fora da faixa deveria virar nulo: %v", second.year.Int64)
	}

	// Re-execução: replace mantém a contagem estável (sem duplicação) mesmo
	// gerando novos IDs.
	secondStats, err := store.BackfillPublications(ctx)
	if err != nil {
		t.Fatalf("BackfillPublications (segunda execução): %v", err)
	}
	if secondStats != stats {
		t.Fatalf("stats na re-execução = %+v; esperava %+v", secondStats, stats)
	}
	if got := countRows(t, pool, `
		SELECT count(*) FROM lattes.professor_publication WHERE professor_id = $1`,
		professorID); got != 2 {
		t.Fatalf("publicações após re-execução = %d; esperava 2", got)
	}
}

func TestPostgresBackfillPublicationsClearsProfessorWithoutPublications(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := NewPostgres(pool, func() uuid.UUID { return uuid.Must(uuid.NewV7()) })
	professorID := uuid.Must(uuid.NewV7())
	curriculumID := uuid.Must(uuid.NewV7())

	if _, err := pool.Exec(context.Background(), `
		INSERT INTO lattes.professor_lattes_curriculum (id, professor_id, content)
		VALUES ($1, $2, '{"publications":[]}'::jsonb)`, curriculumID, professorID); err != nil {
		t.Fatalf("inserir currículo: %v", err)
	}
	// Linha remanescente de um scrape antigo que não existe mais no JSONB.
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO lattes.professor_publication
		    (id, professor_id, position, category, title, details)
		VALUES ($1, $2, 0, 'Artigos completos publicados em periódicos', 'Antiga', 'Antiga')`,
		uuid.Must(uuid.NewV7()), professorID); err != nil {
		t.Fatalf("inserir publicação antiga: %v", err)
	}

	stats, err := store.BackfillPublications(context.Background())
	if err != nil {
		t.Fatalf("BackfillPublications: %v", err)
	}
	if stats.Curricula != 1 || stats.Publications != 0 {
		t.Fatalf("stats = %+v; esperava 1 currículo e 0 publicações", stats)
	}
	if got := countRows(t, pool, `
		SELECT count(*) FROM lattes.professor_publication WHERE professor_id = $1`,
		professorID); got != 0 {
		t.Fatalf("publicações remanescentes = %d; esperava 0", got)
	}
}
