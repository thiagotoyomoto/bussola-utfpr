package store

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestParseCurriculumOrientationsMapsPTToEN(t *testing.T) {
	content := json.RawMessage(`{
		"orientations": [
			{"status": "Orientações e supervisões em andamento", "category": "Dissertação de mestrado", "text": "Aluno A. Título A. Início: 2026. Dissertação - UTFPR. (Orientador)."},
			{"status": "Orientações e supervisões concluídas", "category": "Tese de doutorado", "text": "Aluno B. Título B. 2024. Tese - UFPR. Orientador: Prof."},
			{"status": "Orientações e supervisões concluídas", "category": "Monografia de conclusão de curso de aperfeiçoamento/especialização", "text": "Aluno C. Título C. 2023. Monografia - UTFPR."},
			{"status": "Orientações e supervisões concluídas", "category": "Trabalho de conclusão de curso de graduação", "text": "Aluno D. Título D. 2008. TCC - UP."},
			{"status": "Orientações e supervisões concluídas", "category": "Iniciação científica", "text": "Aluno E. Título E. 2022. IC - UTFPR."},
			{"status": "Orientações e supervisões em andamento", "category": "Supervisão de pós-doutorado", "text": "Aluno F. Título F. Início: 2025. Pós-doc - UTFPR."},
			{"status": "Orientações e supervisões concluídas", "category": "Orientações de outra natureza", "text": "Aluno G. Título G. 2021. Outra - UTFPR."}
		]
	}`)

	orientations, err := parseCurriculumOrientations(content)
	if err != nil {
		t.Fatalf("parseCurriculumOrientations() erro: %v", err)
	}
	want := []curriculumOrientation{
		{Type: "MASTER", Status: "IN_PROGRESS", Details: "Aluno A. Título A. Início: 2026. Dissertação - UTFPR. (Orientador)."},
		{Type: "PHD", Status: "COMPLETED", Details: "Aluno B. Título B. 2024. Tese - UFPR. Orientador: Prof."},
		{Type: "SPECIALIZATION", Status: "COMPLETED", Details: "Aluno C. Título C. 2023. Monografia - UTFPR."},
		{Type: "UNDERGRAD", Status: "COMPLETED", Details: "Aluno D. Título D. 2008. TCC - UP."},
		{Type: "RESEARCH", Status: "COMPLETED", Details: "Aluno E. Título E. 2022. IC - UTFPR."},
		{Type: "POSTDOC", Status: "IN_PROGRESS", Details: "Aluno F. Título F. Início: 2025. Pós-doc - UTFPR."},
		{Type: "OTHER", Status: "COMPLETED", Details: "Aluno G. Título G. 2021. Outra - UTFPR."},
	}
	if len(orientations) != len(want) {
		t.Fatalf("orientações = %d; esperava %d", len(orientations), len(want))
	}
	for i := range want {
		if orientations[i] != want[i] {
			t.Fatalf("orientação %d = %+v; esperava %+v", i, orientations[i], want[i])
		}
	}
}

func TestParseCurriculumOrientationsSkipsUnknownAndEmpty(t *testing.T) {
	content := json.RawMessage(`{
		"orientations": [
			{"status": "Orientações e supervisões concluídas", "category": "Categoria inexistente", "text": "Texto com categoria desconhecida."},
			{"status": "Status inexistente", "category": "Dissertação de mestrado", "text": "Texto com status desconhecido."},
			{"status": "Orientações e supervisões concluídas", "category": "Dissertação de mestrado", "text": "   "},
			{"status": "", "category": "", "text": ""}
		]
	}`)
	orientations, err := parseCurriculumOrientations(content)
	if err != nil {
		t.Fatalf("parseCurriculumOrientations() erro: %v", err)
	}
	if len(orientations) != 0 {
		t.Fatalf("orientações = %v; esperava vazio", orientations)
	}
}

func TestParseCurriculumOrientationsWithoutSection(t *testing.T) {
	orientations, err := parseCurriculumOrientations(json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("parseCurriculumOrientations() erro: %v", err)
	}
	if len(orientations) != 0 {
		t.Fatalf("orientações = %d; esperava 0", len(orientations))
	}
}

func TestParseCurriculumOrientationsRejectsInvalidJSON(t *testing.T) {
	if _, err := parseCurriculumOrientations(json.RawMessage(`{"orientations":`)); err == nil {
		t.Fatal("parseCurriculumOrientations() aceitou JSON inválido")
	}
}

func TestPostgresSaveCurriculumReplacesOrientations(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := newLattesTestStore(pool)
	professorID := uuid.Must(uuid.NewV7())

	firstContent := json.RawMessage(`{
		"research_areas": [],
		"orientations": [
			{"status": "Orientações e supervisões em andamento", "category": "Dissertação de mestrado", "text": "Paulo Cardoso Pinto Neto. Evolução e enriquecimento de Grafos de Conhecimento. Início: 2026. Dissertação - UTFPR. (Orientador)."},
			{"status": "Orientações e supervisões concluídas", "category": "Trabalho de conclusão de curso de graduação", "text": "Marcelo Augusto Cardoso Coelho. SISTEMA DE CONTINGÊNCIA. 2008. TCC - UP. Orientador: Prof."}
		]
	}`)
	if err := store.SaveCurriculum(context.Background(), professorID, firstContent); err != nil {
		t.Fatalf("SaveCurriculum: %v", err)
	}

	rows := loadPersistedOrientations(t, pool, professorID)
	if len(rows) != 2 {
		t.Fatalf("orientações persistidas = %d; esperava 2", len(rows))
	}
	if rows[0].Position != 0 || rows[0].Type != "MASTER" || rows[0].Status != "IN_PROGRESS" {
		t.Fatalf("primeira orientação inesperada: %+v", rows[0])
	}
	if rows[1].Position != 1 || rows[1].Type != "UNDERGRAD" || rows[1].Status != "COMPLETED" {
		t.Fatalf("segunda orientação inesperada: %+v", rows[1])
	}

	secondContent := json.RawMessage(`{
		"research_areas": [],
		"orientations": [
			{"status": "Orientações e supervisões concluídas", "category": "Tese de doutorado", "text": "Aluno B. Título B. 2024. Tese - UFPR."}
		]
	}`)
	if err := store.SaveCurriculum(context.Background(), professorID, secondContent); err != nil {
		t.Fatalf("SaveCurriculum (re-scrape): %v", err)
	}
	rows = loadPersistedOrientations(t, pool, professorID)
	if len(rows) != 1 {
		t.Fatalf("orientações após re-scrape = %d; esperava 1", len(rows))
	}
	if rows[0].Type != "PHD" || rows[0].Status != "COMPLETED" {
		t.Fatalf("orientação após re-scrape inesperada: %+v", rows[0])
	}

	if err := store.SaveCurriculum(context.Background(), professorID, json.RawMessage(`{"research_areas":[]}`)); err != nil {
		t.Fatalf("SaveCurriculum (sem orientações): %v", err)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM lattes.professor_orientation WHERE professor_id = $1`, professorID); got != 0 {
		t.Fatalf("orientações após currículo vazio = %d; esperava 0", got)
	}
}

type storedOrientation struct {
	ID       uuid.UUID
	Position int
	Type     string
	Status   string
	Details  string
}

func loadPersistedOrientations(t *testing.T, pool *pgxpool.Pool, professorID uuid.UUID) []storedOrientation {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT id, position, type, status, details
		  FROM lattes.professor_orientation
		 WHERE professor_id = $1
		 ORDER BY position`, professorID)
	if err != nil {
		t.Fatalf("listar orientações persistidas: %v", err)
	}
	defer rows.Close()

	orientations := make([]storedOrientation, 0)
	for rows.Next() {
		var orientation storedOrientation
		if err := rows.Scan(
			&orientation.ID, &orientation.Position, &orientation.Type,
			&orientation.Status, &orientation.Details,
		); err != nil {
			t.Fatalf("scan orientação persistida: %v", err)
		}
		orientations = append(orientations, orientation)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterar orientações persistidas: %v", err)
	}
	return orientations
}
