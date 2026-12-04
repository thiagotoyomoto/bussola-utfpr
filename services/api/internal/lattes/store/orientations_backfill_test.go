package store

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

func TestPostgresBackfillOrientations(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := NewPostgres(pool, func() uuid.UUID { return uuid.Must(uuid.NewV7()) })
	professorID := uuid.Must(uuid.NewV7())
	curriculumID := uuid.Must(uuid.NewV7())

	content := json.RawMessage(`{
		"orientations": [
			{"status": "Orientações e supervisões em andamento", "category": "Dissertação de mestrado", "text": "Aluno A. Título A. Início: 2026. Dissertação - UTFPR. (Orientador)."},
			{"status": "Orientações e supervisões concluídas", "category": "Iniciação científica", "text": "Aluno B. Título B. 2022. IC - UTFPR."}
		]
	}`)
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO lattes.professor_lattes_curriculum (id, professor_id, content)
		VALUES ($1, $2, $3)`, curriculumID, professorID, content); err != nil {
		t.Fatalf("inserir currículo: %v", err)
	}

	stats, err := store.BackfillOrientations(context.Background())
	if err != nil {
		t.Fatalf("BackfillOrientations: %v", err)
	}
	if stats.Curricula != 1 || stats.Orientations != 2 {
		t.Fatalf("stats = %+v; esperava 1 currículo e 2 orientações", stats)
	}

	rows := loadPersistedOrientations(t, pool, professorID)
	if len(rows) != 2 {
		t.Fatalf("orientações persistidas = %d; esperava 2", len(rows))
	}
	if rows[0].Type != "MASTER" || rows[0].Status != "IN_PROGRESS" {
		t.Fatalf("primeira orientação inesperada: %+v", rows[0])
	}
	if rows[1].Type != "RESEARCH" || rows[1].Status != "COMPLETED" {
		t.Fatalf("segunda orientação inesperada: %+v", rows[1])
	}

	secondStats, err := store.BackfillOrientations(context.Background())
	if err != nil {
		t.Fatalf("BackfillOrientations (segunda execução): %v", err)
	}
	if secondStats != stats {
		t.Fatalf("stats na re-execução = %+v; esperava %+v", secondStats, stats)
	}
}

func TestPostgresBackfillOrientationsClearsProfessorWithoutOrientations(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := NewPostgres(pool, func() uuid.UUID { return uuid.Must(uuid.NewV7()) })
	professorID := uuid.Must(uuid.NewV7())
	curriculumID := uuid.Must(uuid.NewV7())

	if _, err := pool.Exec(context.Background(), `
		INSERT INTO lattes.professor_lattes_curriculum (id, professor_id, content)
		VALUES ($1, $2, '{"orientations":[]}'::jsonb)`, curriculumID, professorID); err != nil {
		t.Fatalf("inserir currículo: %v", err)
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO lattes.professor_orientation
		    (id, professor_id, position, type, status, details)
		VALUES ($1, $2, 0, 'MASTER', 'IN_PROGRESS', 'Antiga')`,
		uuid.Must(uuid.NewV7()), professorID); err != nil {
		t.Fatalf("inserir orientação antiga: %v", err)
	}

	stats, err := store.BackfillOrientations(context.Background())
	if err != nil {
		t.Fatalf("BackfillOrientations: %v", err)
	}
	if stats.Curricula != 1 || stats.Orientations != 0 {
		t.Fatalf("stats = %+v; esperava 1 currículo e 0 orientações", stats)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM lattes.professor_orientation WHERE professor_id = $1`, professorID); got != 0 {
		t.Fatalf("orientações remanescentes = %d; esperava 0", got)
	}
}
