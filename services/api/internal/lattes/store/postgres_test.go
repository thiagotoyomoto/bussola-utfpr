package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graph_events"
	"br.edu.utfpr.bussola/api/internal/lattes/domain"
)

// Os testes abaixo precisam de um Postgres com as migrations aplicadas
// (shared até a 0029 + chains auth/lattes, incluindo a outbox própria do
// módulo em lattes.0006_create_outbox). Eles ficam desligados por padrão;
// para rodá-los:
//
//	TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable' \
//	    go test ./internal/lattes/store -run TestPostgres -count=1
//
// O banco informado é limpo (TRUNCATE) pelas tabelas do módulo Lattes
// (schema `lattes`), incluindo lattes.outbox. O módulo nunca escreve em
// public.outbox.
func newLattesTestStore(pool *pgxpool.Pool) *Postgres {
	return NewPostgres(pool, func() uuid.UUID { return uuid.Must(uuid.NewV7()) }, time.Minute)
}

func insertProcessingRequest(t *testing.T, pool *pgxpool.Pool, requestType domain.RequestType) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	_, err := pool.Exec(context.Background(), `
		INSERT INTO lattes.lattes_request (id, type, payload, status, created_at)
		VALUES ($1, $2, '{}', 'processing', now())`, id, requestType)
	if err != nil {
		t.Fatalf("inserir requisição %q: %v", requestType, err)
	}
	return id
}

type storedOutboxEvent struct {
	aggregateType string
	aggregateID   string
	eventType     string
	payload       []byte
}

func loadOutboxEvents(t *testing.T, pool *pgxpool.Pool) []storedOutboxEvent {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT aggregate_type, aggregate_id, type, payload
		  FROM lattes.outbox
		 ORDER BY created_at, id`)
	if err != nil {
		t.Fatalf("listar outbox: %v", err)
	}
	defer rows.Close()

	events := make([]storedOutboxEvent, 0)
	for rows.Next() {
		var event storedOutboxEvent
		if err := rows.Scan(&event.aggregateType, &event.aggregateID, &event.eventType, &event.payload); err != nil {
			t.Fatalf("scan outbox event: %v", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterar outbox: %v", err)
	}
	return events
}

func decodeEnvelope(t *testing.T, payload []byte) graph_events.Envelope {
	t.Helper()
	var envelope graph_events.Envelope
	if err := json.Unmarshal(payload, &envelope); err != nil {
		t.Fatalf("decodificar envelope: %v", err)
	}
	return envelope
}

func decodeData[T any](t *testing.T, envelope graph_events.Envelope) T {
	t.Helper()
	var data T
	if err := json.Unmarshal(envelope.Data, &data); err != nil {
		t.Fatalf("decodificar data: %v", err)
	}
	return data
}

func TestPostgresCompleteIdentityPublishesGraphEvent(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := newLattesTestStore(pool)
	professorID := uuid.Must(uuid.NewV7())
	requestID := insertProcessingRequest(t, pool, domain.RequestIdentity)

	identity := domain.Identity{
		ProfessorID: professorID,
		Name:        "Ana Beatriz Conceição",
		LattesID10:  "1234567890",
		LattesID16:  "1234567890123456",
		LattesURL:   "http://lattes.cnpq.br/1234567890123456",
	}
	if _, err := store.CompleteIdentityAndEnqueueCurriculum(context.Background(), requestID, identity); err != nil {
		t.Fatalf("CompleteIdentityAndEnqueueCurriculum: %v", err)
	}

	events := loadOutboxEvents(t, pool)
	if len(events) != 1 {
		t.Fatalf("outbox = %d; esperava 1 (ProfessorLattesIdentityUpserted)", len(events))
	}
	if events[0].eventType != string(graph_events.ProfessorLattesIdentityUpserted) {
		t.Fatalf("event_type = %q; esperava %q", events[0].eventType, graph_events.ProfessorLattesIdentityUpserted)
	}

	envelope := decodeEnvelope(t, events[0].payload)
	if envelope.EventVersion != graph_events.EventVersion {
		t.Fatalf("event_version = %q; esperava %q", envelope.EventVersion, graph_events.EventVersion)
	}
	if envelope.Aggregate.Type != graph_events.AggregateProfessorLattesIdentity || envelope.Aggregate.ID != professorID {
		t.Fatalf("aggregate inesperado: %+v", envelope.Aggregate)
	}

	data := decodeData[graph_events.ProfessorLattesIdentityData](t, envelope)
	if data.ProfessorID != professorID || data.LattesID10 != identity.LattesID10 ||
		data.LattesID16 != identity.LattesID16 || data.LattesURL != identity.LattesURL {
		t.Fatalf("data inesperado: %+v", data)
	}

	var (
		createdAt time.Time
		updatedAt *time.Time
	)
	if err := pool.QueryRow(context.Background(), `
		SELECT created_at, updated_at
		  FROM lattes.professor_lattes_identity
		 WHERE professor_id = $1`, professorID).Scan(&createdAt, &updatedAt); err != nil {
		t.Fatalf("consultar identidade persistida: %v", err)
	}
	if expected := eventTime(createdAt, updatedAt); !data.UpdatedAt.Equal(expected) {
		t.Fatalf("updated_at do evento = %s; esperava %s", data.UpdatedAt, expected)
	}
	if !envelope.OccurredAt.Equal(data.UpdatedAt) {
		t.Fatalf("occurred_at = %s; esperava updated_at %s", envelope.OccurredAt, data.UpdatedAt)
	}

	// A transação de identidade ainda enfileira o currículo.
	if got := countRows(t, pool, `
		SELECT count(*) FROM lattes.lattes_request WHERE type = 'curriculum' AND status = 'pending'`); got != 1 {
		t.Fatalf("requisições de currículo pendentes = %d; esperava 1", got)
	}
}

func TestPostgresCompleteCurriculumPublishesGraphEvent(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := newLattesTestStore(pool)
	professorID := uuid.Must(uuid.NewV7())
	content := json.RawMessage(`{"research_areas":[
		{"large_area":"Ciências Exatas e da Terra","area":"Ciência da Computação","subarea":"Metodologia e Técnicas da Computação","specialty":"Banco de Dados"},
		{"large_area":"Engenharias","area":"Engenharia Elétrica"}
	]}`)
	requestID := insertProcessingRequest(t, pool, domain.RequestCurriculum)
	if err := store.CompleteCurriculum(context.Background(), requestID, professorID, content); err != nil {
		t.Fatalf("CompleteCurriculum: %v", err)
	}

	events := loadOutboxEvents(t, pool)
	if len(events) != 1 {
		t.Fatalf("outbox = %d; esperava 1 (ProfessorLattesCurriculumUpserted)", len(events))
	}
	if events[0].eventType != string(graph_events.ProfessorLattesCurriculumUpserted) {
		t.Fatalf("event_type = %q; esperava %q", events[0].eventType, graph_events.ProfessorLattesCurriculumUpserted)
	}

	envelope := decodeEnvelope(t, events[0].payload)
	if envelope.Aggregate.Type != graph_events.AggregateProfessorLattesCurriculum {
		t.Fatalf("aggregate type = %q; esperava %q", envelope.Aggregate.Type, graph_events.AggregateProfessorLattesCurriculum)
	}

	var (
		curriculumID uuid.UUID
		createdAt    time.Time
		updatedAt    *time.Time
	)
	if err := pool.QueryRow(context.Background(), `
		SELECT id, created_at, updated_at
		  FROM lattes.professor_lattes_curriculum
		 WHERE professor_id = $1`, professorID).Scan(&curriculumID, &createdAt, &updatedAt); err != nil {
		t.Fatalf("consultar currículo persistido: %v", err)
	}
	if envelope.Aggregate.ID != curriculumID {
		t.Fatalf("aggregate id do evento = %s; currículo persistido = %s", envelope.Aggregate.ID, curriculumID)
	}

	data := decodeData[graph_events.ProfessorLattesCurriculumData](t, envelope)
	if data.ProfessorID != professorID {
		t.Fatalf("professor_id = %s; esperava %s", data.ProfessorID, professorID)
	}
	if data.CurriculumID != curriculumID {
		t.Fatalf("curriculum_id = %s; esperava %s", data.CurriculumID, curriculumID)
	}
	if expected := eventTime(createdAt, updatedAt); !data.UpdatedAt.Equal(expected) {
		t.Fatalf("updated_at do evento = %s; esperava %s", data.UpdatedAt, expected)
	}

	persisted := loadPersistedAreas(t, pool, curriculumID)
	if len(data.Areas) != len(persisted) {
		t.Fatalf("áreas no evento = %d; persistidas = %d", len(data.Areas), len(persisted))
	}
	if len(data.Areas) != 6 {
		t.Fatalf("áreas no evento = %d; esperava 6 (4 + 2 nós)", len(data.Areas))
	}

	byID := make(map[uuid.UUID]graph_events.KnowledgeAreaData, len(persisted))
	for _, area := range persisted {
		byID[area.ID] = area
	}
	for index, area := range data.Areas {
		stored, ok := byID[area.ID]
		if !ok {
			t.Fatalf("área %d (%s) do evento não existe em lattes_knowledge_areas", index, area.ID)
		}
		if area.Name != stored.Name || area.Normalized != stored.Normalized ||
			area.Path != stored.Path || area.Level != stored.Level {
			t.Fatalf("área %d do evento diverge da persistida: evento=%+v persistida=%+v", index, area, stored)
		}
		if !sameUUIDPointer(area.ParentID, stored.ParentID) {
			t.Fatalf("parent_id da área %d difere: evento=%v persistido=%v", index, area.ParentID, stored.ParentID)
		}
	}

	// A hierarquia do payload é encadeada: cada nível aponta para o path do
	// nível anterior.
	byPath := make(map[string]graph_events.KnowledgeAreaData, len(persisted))
	for _, area := range persisted {
		byPath[area.Path] = area
	}
	for _, area := range data.Areas {
		if area.Level == 1 {
			if area.ParentID != nil {
				t.Fatalf("área raiz %q não deveria ter parent_id", area.Path)
			}
			continue
		}
		segments := strings.Split(area.Path, "/")
		parent, ok := byPath[strings.Join(segments[:len(segments)-1], "/")]
		if !ok {
			t.Fatalf("área %q sem pai persistido", area.Path)
		}
		if !sameUUIDPointer(area.ParentID, &parent.ID) {
			t.Fatalf("parent_id da área %q = %v; esperava %s", area.Path, area.ParentID, parent.ID)
		}
	}
}

func TestPostgresFailDoesNotPublishGraphEvent(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := newLattesTestStore(pool)
	requestID := insertProcessingRequest(t, pool, domain.RequestCurriculum)

	if err := store.Fail(context.Background(), requestID, "erro simulado no scraping"); err != nil {
		t.Fatalf("Fail: %v", err)
	}

	if got := countRows(t, pool, `SELECT count(*) FROM lattes.outbox`); got != 0 {
		t.Fatalf("outbox após Fail = %d; esperava 0", got)
	}
	if got := countRows(t, pool, `
		SELECT count(*) FROM lattes.lattes_request WHERE id = $1 AND status = 'failed'`, requestID); got != 1 {
		t.Fatalf("requisição failed = %d; esperava 1", got)
	}
}

func TestPostgresCurriculumPublishFailureRollsBackWrite(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := newLattesTestStore(pool)
	original := store.publish
	store.publish = func(ctx context.Context, tx pgx.Tx, event graph_events.Event) error {
		return errors.New("falha simulada na publicação")
	}

	professorID := uuid.Must(uuid.NewV7())
	content := json.RawMessage(`{"research_areas":[
		{"large_area":"Engenharias","area":"Engenharia Elétrica"}
	]}`)
	requestID := insertProcessingRequest(t, pool, domain.RequestCurriculum)
	if err := store.CompleteCurriculum(context.Background(), requestID, professorID, content); err == nil {
		t.Fatal("CompleteCurriculum deveria falhar quando a publicação do evento falha")
	}

	if got := countRows(t, pool, `SELECT count(*) FROM lattes.professor_lattes_curriculum`); got != 0 {
		t.Fatalf("currículos após rollback = %d; esperava 0", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM lattes.lattes_knowledge_areas`); got != 0 {
		t.Fatalf("áreas após rollback = %d; esperava 0", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM lattes.outbox`); got != 0 {
		t.Fatalf("outbox após rollback = %d; esperava 0", got)
	}

	store.publish = original
}

// loadPersistedAreas devolve as áreas vinculadas ao currículo já com os valores
// reais de lattes_knowledge_areas, usados como oráculo do payload do evento.
func loadPersistedAreas(t *testing.T, pool *pgxpool.Pool, curriculumID uuid.UUID) []graph_events.KnowledgeAreaData {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT a.id, a.name, a.name_normalized, a.parent_id::text, a.level, a.path
		  FROM lattes.professor_lattes_curriculum_knowledge_areas link
		  JOIN lattes.lattes_knowledge_areas a ON a.id = link.lattes_knowledge_area_id
		 WHERE link.professor_lattes_curriculum_id = $1
		 ORDER BY a.path`, curriculumID)
	if err != nil {
		t.Fatalf("listar áreas persistidas: %v", err)
	}
	defer rows.Close()

	areas := make([]graph_events.KnowledgeAreaData, 0)
	for rows.Next() {
		var (
			area     graph_events.KnowledgeAreaData
			parentID sql.NullString
		)
		if err := rows.Scan(
			&area.ID, &area.Name, &area.Normalized, &parentID, &area.Level, &area.Path,
		); err != nil {
			t.Fatalf("scan área persistida: %v", err)
		}
		if parentID.Valid {
			parsed, err := uuid.Parse(parentID.String)
			if err != nil {
				t.Fatalf("interpretar parent_id %q: %v", parentID.String, err)
			}
			area.ParentID = &parsed
		}
		areas = append(areas, area)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterar áreas persistidas: %v", err)
	}
	return areas
}

func sameUUIDPointer(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
