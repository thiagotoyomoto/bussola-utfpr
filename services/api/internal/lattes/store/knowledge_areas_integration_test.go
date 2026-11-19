package store

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Os testes abaixo precisam de um Postgres com as migrations aplicadas. Eles
// ficam desligados por padrão; para rodá-los:
//
//	TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable' \
//	    go test ./internal/lattes/store -run TestPostgres
//
// O banco informado é limpo (TRUNCATE) pelas tabelas do módulo Lattes
// (schema `lattes`).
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
	return pool
}

func truncateLattes(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		TRUNCATE lattes.outbox,
		         lattes.lattes_request,
		         lattes.professor_lattes_identity,
		         lattes.professor_lattes_curriculum,
		         lattes.professor_lattes_curriculum_knowledge_areas,
		         lattes.lattes_knowledge_areas
		CASCADE`)
	if err != nil {
		t.Fatalf("limpar tabelas: %v", err)
	}
}

func insertProcessingCurriculumRequest(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	_, err := pool.Exec(context.Background(), `
		INSERT INTO lattes.lattes_request (id, type, payload, status, created_at)
		VALUES ($1, 'curriculum', '{}', 'processing', now())`, id)
	if err != nil {
		t.Fatalf("inserir requisição: %v", err)
	}
	return id
}

func countRows(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var total int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&total); err != nil {
		t.Fatalf("consultar %q: %v", query, err)
	}
	return total
}

func TestPostgresCompleteCurriculumPersistsKnowledgeAreas(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := NewPostgres(pool, func() uuid.UUID { return uuid.Must(uuid.NewV7()) }, time.Minute)
	professorID := uuid.Must(uuid.NewV7())

	firstContent := json.RawMessage(`{"research_areas":[
		{"large_area":"Ciências Exatas e da Terra","area":"Ciência da Computação","subarea":"Metodologia e Técnicas da Computação","specialty":"Banco de Dados"},
		{"large_area":"Engenharias","area":"Engenharia Elétrica"}
	]}`)
	requestID := insertProcessingCurriculumRequest(t, pool)
	if err := store.CompleteCurriculum(context.Background(), requestID, professorID, firstContent); err != nil {
		t.Fatalf("CompleteCurriculum: %v", err)
	}

	if got := countRows(t, pool, `SELECT count(*) FROM lattes.lattes_knowledge_areas`); got != 6 {
		t.Fatalf("áreas no catálogo = %d; esperava 6", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM lattes.professor_lattes_curriculum_knowledge_areas`); got != 6 {
		t.Fatalf("vínculos do currículo = %d; esperava 6", got)
	}

	// Outro professor reutiliza as áreas existentes mesmo com diferenças de
	// caixa/acentuação e cria somente a área nova.
	secondContent := json.RawMessage(`{"research_areas":[
		{"large_area":"CIENCIAS EXATAS E DA TERRA","area":"Ciencia da Computacao","subarea":"Metodologia e Tecnicas da Computacao","specialty":"Banco de Dados"},
		{"large_area":"Ciências Agrárias","area":"Agronomia"}
	]}`)
	secondProfessorID := uuid.Must(uuid.NewV7())
	requestID = insertProcessingCurriculumRequest(t, pool)
	if err := store.CompleteCurriculum(context.Background(), requestID, secondProfessorID, secondContent); err != nil {
		t.Fatalf("CompleteCurriculum (segundo professor): %v", err)
	}

	if got := countRows(t, pool, `SELECT count(*) FROM lattes.lattes_knowledge_areas`); got != 8 {
		t.Fatalf("áreas no catálogo após reutilização = %d; esperava 8", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM lattes.professor_lattes_curriculum_knowledge_areas`); got != 12 {
		t.Fatalf("vínculos após segundo currículo = %d; esperava 12", got)
	}

	// Atualizar o currículo do primeiro professor remove apenas os vínculos
	// antigos; o catálogo é compartilhado e permanece intacto.
	updatedContent := json.RawMessage(`{"research_areas":[
		{"large_area":"Engenharias","area":"Engenharia Elétrica"}
	]}`)
	requestID = insertProcessingCurriculumRequest(t, pool)
	if err := store.CompleteCurriculum(context.Background(), requestID, professorID, updatedContent); err != nil {
		t.Fatalf("CompleteCurriculum (atualização): %v", err)
	}

	if got := countRows(t, pool, `SELECT count(*) FROM lattes.lattes_knowledge_areas`); got != 8 {
		t.Fatalf("áreas no catálogo após atualização = %d; esperava 8", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM lattes.professor_lattes_curriculum_knowledge_areas`); got != 8 {
		t.Fatalf("vínculos após atualização = %d; esperava 8", got)
	}
	if got := countRows(t, pool, `
		SELECT count(*) FROM (
			SELECT parent_id, name_normalized
			  FROM lattes.lattes_knowledge_areas
			 GROUP BY parent_id, name_normalized
			HAVING count(*) > 1
		) duplicadas`); got != 0 {
		t.Fatalf("áreas duplicadas no catálogo = %d; esperava 0", got)
	}
}

func TestPostgresCompleteCurriculumConcurrentKnowledgeAreas(t *testing.T) {
	pool := testPool(t)
	store := NewPostgres(pool, func() uuid.UUID { return uuid.Must(uuid.NewV7()) }, time.Minute)
	content := json.RawMessage(`{"research_areas":[
		{"large_area":"Ciências Exatas e da Terra","area":"Ciência da Computação","subarea":"Metodologia e Técnicas da Computação","specialty":"Banco de Dados"}
	]}`)

	const workers = 8
	for round := 0; round < 10; round++ {
		truncateLattes(t, pool)

		requests := make([]uuid.UUID, workers)
		professors := make([]uuid.UUID, workers)
		for index := range requests {
			requests[index] = insertProcessingCurriculumRequest(t, pool)
			professors[index] = uuid.Must(uuid.NewV7())
		}

		start := make(chan struct{})
		errs := make(chan error, workers)
		var group sync.WaitGroup
		for index := range requests {
			group.Add(1)
			go func(requestID, professorID uuid.UUID) {
				defer group.Done()
				<-start
				errs <- store.CompleteCurriculum(context.Background(), requestID, professorID, content)
			}(requests[index], professors[index])
		}
		close(start)
		group.Wait()
		close(errs)

		for err := range errs {
			if err != nil {
				t.Fatalf("rodada %d: CompleteCurriculum concorrente: %v", round, err)
			}
		}

		if got := countRows(t, pool, `SELECT count(*) FROM lattes.lattes_knowledge_areas`); got != 4 {
			t.Fatalf("rodada %d: áreas no catálogo = %d; esperava 4", round, got)
		}
		if got := countRows(t, pool, `SELECT count(*) FROM lattes.professor_lattes_curriculum_knowledge_areas`); got != 4*workers {
			t.Fatalf("rodada %d: vínculos = %d; esperava %d", round, got, 4*workers)
		}
	}
}
