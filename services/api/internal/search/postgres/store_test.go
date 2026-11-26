package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TEST_DB_DSN não definido")
	}

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("conectar ao banco de teste: %v", err)
	}
	t.Cleanup(pool.Close)

	var installed bool
	if err := pool.QueryRow(context.Background(), `
		SELECT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'pg_textsearch')
	`).Scan(&installed); err != nil {
		t.Fatalf("consultar pg_textsearch: %v", err)
	}
	if !installed {
		t.Skip("pg_textsearch não instalada no banco de teste")
	}

	return pool
}

func insertPublication(t *testing.T, pool *pgxpool.Pool, professorID uuid.UUID, position int, title string) {
	t.Helper()

	if _, err := pool.Exec(context.Background(), `
		INSERT INTO lattes.professor_publication
			(id, professor_id, position, category, title, details, year, doi)
		VALUES ($1, $2, $3, 'Artigo em periódico', $4, $4, 2026, NULL)
	`, uuid.Must(uuid.NewV7()), professorID, position, title); err != nil {
		t.Fatalf("inserir publicação %q: %v", title, err)
	}
}

func cleanupProfessors(t *testing.T, pool *pgxpool.Pool, professors ...uuid.UUID) {
	t.Helper()
	for _, professorID := range professors {
		if _, err := pool.Exec(context.Background(), `
			DELETE FROM lattes.professor_publication WHERE professor_id = $1
		`, professorID); err != nil {
			t.Fatalf("limpar publicações do professor %s: %v", professorID, err)
		}
	}
}

// TestPublicationTitleStoreMatchesAndRanks cobre match, agrupamento por
// professor, ordenação por relevância e ausência de match com termos
// exclusivos do teste (não colidem com dados reais).
func TestPublicationTitleStoreMatchesAndRanks(t *testing.T) {
	pool := testPool(t)

	professorA := uuid.Must(uuid.NewV7())
	professorB := uuid.Must(uuid.NewV7())
	professorC := uuid.Must(uuid.NewV7())
	t.Cleanup(func() { cleanupProfessors(t, pool, professorA, professorB, professorC) })

	insertPublication(t, pool, professorA, 0, "xyzzy plugh frobnicate")
	insertPublication(t, pool, professorA, 1, "xyzzy plugh frobnicate extra")
	insertPublication(t, pool, professorB, 0, "xyzzy apenas")
	insertPublication(t, pool, professorC, 0, "engenharia de software")

	store, err := NewPublicationTitleStore(pool, Config{Timeout: 5 * time.Second, MaxMatches: 100})
	if err != nil {
		t.Fatalf("NewPublicationTitleStore: %v", err)
	}

	matches, err := store.MatchProfessors(context.Background(), "  xyzzy plugh frobnicate  ")
	if err != nil {
		t.Fatalf("MatchProfessors: %v", err)
	}

	if len(matches) != 2 {
		t.Fatalf("len(matches) = %d, esperado 2: %+v", len(matches), matches)
	}
	if matches[0].ProfessorID != professorA {
		t.Errorf("matches[0] = %s, esperado professorA %s", matches[0].ProfessorID, professorA)
	}
	if matches[1].ProfessorID != professorB {
		t.Errorf("matches[1] = %s, esperado professorB %s", matches[1].ProfessorID, professorB)
	}
	for index, match := range matches {
		if match.Score >= 0 {
			t.Errorf("matches[%d].Score = %f, esperado negativo", index, match.Score)
		}
		if match.Rank != index+1 {
			t.Errorf("matches[%d].Rank = %d, esperado %d", index, match.Rank, index+1)
		}
	}
	if matches[0].Score >= matches[1].Score {
		t.Errorf("scores fora de ordem de relevância: %f >= %f", matches[0].Score, matches[1].Score)
	}
	if len(matches[0].PublicationIDs) != 2 {
		t.Errorf("len(matches[0].PublicationIDs) = %d, esperado 2", len(matches[0].PublicationIDs))
	}
	if len(matches[1].PublicationIDs) != 1 {
		t.Errorf("len(matches[1].PublicationIDs) = %d, esperado 1", len(matches[1].PublicationIDs))
	}
	seen := make(map[uuid.UUID]struct{}, 3)
	for _, match := range matches {
		for _, id := range match.PublicationIDs {
			if id == uuid.Nil {
				t.Errorf("PublicationID nulo em %+v", match)
			}
			if _, dup := seen[id]; dup {
				t.Errorf("PublicationID duplicado %s", id)
			}
			seen[id] = struct{}{}
		}
	}
}

func TestPublicationTitleStoreAppliesLimit(t *testing.T) {
	pool := testPool(t)

	professorA := uuid.Must(uuid.NewV7())
	professorB := uuid.Must(uuid.NewV7())
	t.Cleanup(func() { cleanupProfessors(t, pool, professorA, professorB) })

	insertPublication(t, pool, professorA, 0, "xyzzy plugh frobnicate")
	insertPublication(t, pool, professorB, 0, "xyzzy")

	store, err := NewPublicationTitleStore(pool, Config{Timeout: 5 * time.Second, MaxMatches: 1})
	if err != nil {
		t.Fatalf("NewPublicationTitleStore: %v", err)
	}

	matches, err := store.MatchProfessors(context.Background(), "xyzzy plugh frobnicate")
	if err != nil {
		t.Fatalf("MatchProfessors: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("len(matches) = %d, esperado 1 (limite): %+v", len(matches), matches)
	}
	if matches[0].ProfessorID != professorA {
		t.Errorf("match truncado = %s, esperado professorA %s", matches[0].ProfessorID, professorA)
	}
}

func TestPublicationTitleStoreEmptyTextDoesNotFilter(t *testing.T) {
	pool := testPool(t)

	store, err := NewPublicationTitleStore(pool, Config{})
	if err != nil {
		t.Fatalf("NewPublicationTitleStore: %v", err)
	}

	matches, err := store.MatchProfessors(context.Background(), "   ")
	if err != nil {
		t.Fatalf("MatchProfessors: %v", err)
	}
	if matches != nil {
		t.Fatalf("matches = %+v, esperado nil", matches)
	}
}

func TestPublicationTitleStoreQuotesAndInjectionDoNotBreakQuery(t *testing.T) {
	pool := testPool(t)

	store, err := NewPublicationTitleStore(pool, Config{Timeout: 5 * time.Second, MaxMatches: 10})
	if err != nil {
		t.Fatalf("NewPublicationTitleStore: %v", err)
	}

	titles := []string{
		"xyzzy 'plugh' frobnicate",
		"'; DROP TABLE lattes.professor_publication; --",
		`" OR 1=1 --`,
	}
	for _, title := range titles {
		matches, err := store.MatchProfessors(context.Background(), title)
		if err != nil {
			t.Fatalf("MatchProfessors(%q): %v", title, err)
		}
		if len(matches) != 0 {
			t.Errorf("MatchProfessors(%q) = %+v, esperado vazio", title, matches)
		}
	}

	var total int
	if err := pool.QueryRow(context.Background(), `
		SELECT count(*) FROM lattes.professor_publication
	`).Scan(&total); err != nil {
		t.Fatalf("tabela de publicações não sobreviveu à consulta: %v", err)
	}
}

func TestPublicationTitleStoreMapsCanceledContextToTimeout(t *testing.T) {
	pool := testPool(t)

	store, err := NewPublicationTitleStore(pool, Config{Timeout: 5 * time.Second, MaxMatches: 10})
	if err != nil {
		t.Fatalf("NewPublicationTitleStore: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := store.MatchProfessors(ctx, "xyzzy"); !errors.Is(err, domain.ErrTimeout) {
		t.Fatalf("erro = %v, esperado domain.ErrTimeout", err)
	}
}
