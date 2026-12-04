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

func newLattesTestStore(pool *pgxpool.Pool) *Postgres {
	return NewPostgres(pool, func() uuid.UUID { return uuid.Must(uuid.NewV7()) })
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

func TestPostgresSaveIdentityEnqueuesCurriculumViaOutbox(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := newLattesTestStore(pool)
	professorID := uuid.Must(uuid.NewV7())

	identity := domain.Identity{
		ProfessorID: professorID,
		Name:        "Ana Beatriz Conceição",
		LattesID10:  "1234567890",
		LattesID16:  "1234567890123456",
		LattesURL:   "http://lattes.cnpq.br/1234567890123456",
	}
	if err := store.SaveIdentity(context.Background(), identity); err != nil {
		t.Fatalf("SaveIdentity: %v", err)
	}

	// A identidade não gera evento de grafo, mas enfileira o currículo no
	// outbox (Conduit → cdc → fila curriculum), tudo na mesma transação.
	events := loadOutboxEvents(t, pool)
	if len(events) != 1 {
		t.Fatalf("outbox = %d; esperava 1 (LattesCurriculumRequested)", len(events))
	}
	if events[0].eventType != domain.OutboxTypeCurriculumRequested {
		t.Fatalf("event_type = %q; esperava %q", events[0].eventType, domain.OutboxTypeCurriculumRequested)
	}
	if events[0].aggregateType != domain.OutboxAggregateCurriculumRequest {
		t.Fatalf("aggregate type = %q; esperava %q", events[0].aggregateType, domain.OutboxAggregateCurriculumRequest)
	}
	if events[0].aggregateID != professorID.String() {
		t.Fatalf("aggregate id = %q; esperava %q", events[0].aggregateID, professorID.String())
	}
	var curriculumPayload domain.CurriculumRequest
	if err := json.Unmarshal(events[0].payload, &curriculumPayload); err != nil {
		t.Fatalf("decodificar pedido de currículo: %v", err)
	}
	if curriculumPayload.ProfessorID != professorID ||
		curriculumPayload.LattesID10 != identity.LattesID10 ||
		curriculumPayload.LattesID16 != identity.LattesID16 ||
		curriculumPayload.LattesURL != identity.LattesURL {
		t.Fatalf("pedido de currículo diverge da identidade: %+v", curriculumPayload)
	}

	var (
		lattesID10 string
		lattesID16 string
		lattesURL  string
	)
	if err := pool.QueryRow(context.Background(), `
		SELECT lattes_10_id, lattes_16_id, lattes_url
		  FROM lattes.professor_lattes_identity
		 WHERE professor_id = $1`, professorID).Scan(&lattesID10, &lattesID16, &lattesURL); err != nil {
		t.Fatalf("consultar identidade persistida: %v", err)
	}
	if lattesID10 != identity.LattesID10 || lattesID16 != identity.LattesID16 || lattesURL != identity.LattesURL {
		t.Fatalf("identidade persistida diverge: %q/%q/%q", lattesID10, lattesID16, lattesURL)
	}

	// Upsert idempotente: segunda chamada com outros IDs atualiza a linha e
	// republica o pedido (o consumer tolera duplicatas).
	identity.LattesID10 = "ABCDEFGHIJ"
	identity.LattesID16 = "9876543210987654"
	identity.LattesURL = "http://lattes.cnpq.br/9876543210987654"
	if err := store.SaveIdentity(context.Background(), identity); err != nil {
		t.Fatalf("SaveIdentity (upsert): %v", err)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM lattes.professor_lattes_identity WHERE professor_id = $1`, professorID); got != 1 {
		t.Fatalf("identidades = %d; esperava 1", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM lattes.outbox`); got != 2 {
		t.Fatalf("outbox = %d; esperava 2 (um pedido por SaveIdentity)", got)
	}
}

func TestPostgresEnqueueRequestsWriteOutbox(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := newLattesTestStore(pool)
	professorID := uuid.Must(uuid.NewV7())

	if _, err := store.EnqueueIdentityRequest(context.Background(), domain.IdentityRequest{}); err == nil {
		t.Fatal("EnqueueIdentityRequest inválido deveria falhar")
	}
	id, err := store.EnqueueIdentityRequest(context.Background(), domain.IdentityRequest{
		ProfessorID: professorID,
		FullName:    "Rita Cristina Galarraga Berardi",
		Institution: "UTFPR",
	})
	if err != nil {
		t.Fatalf("EnqueueIdentityRequest: %v", err)
	}
	if id == uuid.Nil {
		t.Fatal("EnqueueIdentityRequest retornou id nulo")
	}

	if _, err := store.EnqueueCurriculumRequest(context.Background(), domain.CurriculumRequest{}); err == nil {
		t.Fatal("EnqueueCurriculumRequest inválido deveria falhar")
	}
	if _, err := store.EnqueueCurriculumRequest(context.Background(), domain.CurriculumRequest{
		ProfessorID: professorID,
		LattesID10:  "K1234567A8",
	}); err != nil {
		t.Fatalf("EnqueueCurriculumRequest: %v", err)
	}

	// Pedidos manuais caem no outbox do módulo dono da fila de destino:
	// identidade no registry.outbox, currículo no lattes.outbox.
	// (Filtra pelo professor recém-criado: registry.outbox é compartilhado
	// com os testes do módulo registry no mesmo banco.)
	if got := countRows(t, pool, `SELECT count(*) FROM registry.outbox WHERE type = 'LattesIdentityRequested' AND aggregate_id = $1`, professorID.String()); got != 1 {
		t.Fatalf("registry.outbox = %d; esperava 1", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM lattes.outbox WHERE type = 'LattesCurriculumRequested' AND aggregate_id = $1`, professorID.String()); got != 1 {
		t.Fatalf("lattes.outbox = %d; esperava 1", got)
	}
}

func TestPostgresSaveIdentityRejectsInvalid(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := newLattesTestStore(pool)
	if err := store.SaveIdentity(context.Background(), domain.Identity{}); err == nil {
		t.Fatal("SaveIdentity sem professor_id deveria falhar")
	}
}

func TestPostgresSaveCurriculumPublishesGraphEvent(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := newLattesTestStore(pool)
	professorID := uuid.Must(uuid.NewV7())
	content := json.RawMessage(`{"research_areas":[
		{"large_area":"Ciências Exatas e da Terra","area":"Ciência da Computação","subarea":"Metodologia e Técnicas da Computação","specialty":"Banco de Dados"},
		{"large_area":"Engenharias","area":"Engenharia Elétrica"}
	]}`)
	if err := store.SaveCurriculum(context.Background(), professorID, content); err != nil {
		t.Fatalf("SaveCurriculum: %v", err)
	}

	events := loadOutboxEvents(t, pool)
	if len(events) != 8 {
		t.Fatalf("outbox = %d; esperava 8 (6 KnowledgeAreaUpserted + 1 ProfessorLattesCurriculumUpserted + 1 ProfessorPublicationsUpserted)", len(events))
	}

	var curriculumEvents, areaEvents, publicationEvents []storedOutboxEvent
	for _, e := range events {
		switch e.eventType {
		case string(graph_events.ProfessorLattesCurriculumUpserted):
			curriculumEvents = append(curriculumEvents, e)
		case string(graph_events.KnowledgeAreaUpserted):
			areaEvents = append(areaEvents, e)
		case string(graph_events.ProfessorPublicationsUpserted):
			publicationEvents = append(publicationEvents, e)
		default:
			t.Fatalf("event_type inesperado no outbox: %q", e.eventType)
		}
	}
	if len(curriculumEvents) != 1 {
		t.Fatalf("eventos de currículo = %d; esperava 1", len(curriculumEvents))
	}
	if len(publicationEvents) != 1 {
		t.Fatalf("eventos de publicações = %d; esperava 1 (lista vazia)", len(publicationEvents))
	}
	if publicationEvents[0].aggregateType != string(graph_events.AggregateProfessorPublication) {
		t.Fatalf("aggregate type do evento de publicações = %q; esperava %q",
			publicationEvents[0].aggregateType, graph_events.AggregateProfessorPublication)
	}
	publicationsEnvelope := decodeEnvelope(t, publicationEvents[0].payload)
	if publicationsEnvelope.Aggregate.Type != graph_events.AggregateProfessorPublication ||
		publicationsEnvelope.Aggregate.ID != professorID {
		t.Fatalf("aggregate do evento de publicações = %+v; esperava professor_publication/%s",
			publicationsEnvelope.Aggregate, professorID)
	}
	publicationsData := decodeData[graph_events.ProfessorPublicationsData](t, publicationsEnvelope)
	if publicationsData.ProfessorID != professorID {
		t.Fatalf("professor_id do evento de publicações = %s; esperava %s",
			publicationsData.ProfessorID, professorID)
	}
	if len(publicationsData.Publications) != 0 {
		t.Fatalf("publicações no evento = %d; esperava 0", len(publicationsData.Publications))
	}
	if len(areaEvents) != 6 {
		t.Fatalf("eventos de área = %d; esperava 6 (4 + 2 nós)", len(areaEvents))
	}
	curriculumPayload := curriculumEvents[0].payload
	if curriculumEvents[0].aggregateType != string(graph_events.AggregateProfessorLattesCurriculum) {
		t.Fatalf("aggregate type = %q; esperava %q", curriculumEvents[0].aggregateType, graph_events.AggregateProfessorLattesCurriculum)
	}

	envelope := decodeEnvelope(t, curriculumPayload)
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

	// Cada nó gera um KnowledgeAreaUpserted para a réplica no registry.
	seenAreas := make(map[uuid.UUID]struct{}, len(areaEvents))
	for index, stored := range areaEvents {
		if stored.aggregateType != string(graph_events.AggregateKnowledgeArea) {
			t.Fatalf("aggregate type do evento de área %d = %q; esperava %q",
				index, stored.aggregateType, graph_events.AggregateKnowledgeArea)
		}
		areaEnvelope := decodeEnvelope(t, stored.payload)
		if areaEnvelope.Aggregate.Type != graph_events.AggregateKnowledgeArea {
			t.Fatalf("aggregate do envelope %d = %q; esperava %q",
				index, areaEnvelope.Aggregate.Type, graph_events.AggregateKnowledgeArea)
		}
		if areaEnvelope.EventType != graph_events.KnowledgeAreaUpserted {
			t.Fatalf("event_type do envelope %d = %q; esperava %q",
				index, areaEnvelope.EventType, graph_events.KnowledgeAreaUpserted)
		}
		areaData := decodeData[graph_events.KnowledgeAreaData](t, areaEnvelope)
		if areaData.UpdatedAt == nil {
			t.Fatalf("evento de área %d (%s) sem updated_at", index, areaData.ID)
		}
		if !areaData.UpdatedAt.Equal(areaEnvelope.OccurredAt) {
			t.Fatalf("updated_at do evento de área %d = %s; esperava %s",
				index, areaData.UpdatedAt, areaEnvelope.OccurredAt)
		}
		storedArea, ok := byID[areaData.ID]
		if !ok {
			t.Fatalf("evento de área %d (%s) não existe em lattes_knowledge_areas", index, areaData.ID)
		}
		if areaEnvelope.Aggregate.ID != areaData.ID {
			t.Fatalf("aggregate id do evento de área %d = %s; data id = %s",
				index, areaEnvelope.Aggregate.ID, areaData.ID)
		}
		if areaData.Name != storedArea.Name || areaData.Normalized != storedArea.Normalized ||
			areaData.Path != storedArea.Path || areaData.Level != storedArea.Level {
			t.Fatalf("evento de área %d diverge do persistido: evento=%+v persistido=%+v",
				index, areaData, storedArea)
		}
		if !sameUUIDPointer(areaData.ParentID, storedArea.ParentID) {
			t.Fatalf("parent_id do evento de área %d difere: evento=%v persistido=%v",
				index, areaData.ParentID, storedArea.ParentID)
		}
		if _, dup := seenAreas[areaData.ID]; dup {
			t.Fatalf("evento de área duplicado para %s", areaData.ID)
		}
		seenAreas[areaData.ID] = struct{}{}
	}
	if len(seenAreas) != len(persisted) {
		t.Fatalf("eventos de área cobrem %d nós; persistidos = %d", len(seenAreas), len(persisted))
	}
}

func TestPostgresSaveCurriculumPublishFailureRollsBackWrite(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := newLattesTestStore(pool)
	original := store.publish
	store.publish = func(ctx context.Context, tx pgx.Tx, event graph_events.Event) error {
		return errors.New("falha simulada na publicação")
	}
	defer func() { store.publish = original }()

	professorID := uuid.Must(uuid.NewV7())
	content := json.RawMessage(`{"research_areas":[
		{"large_area":"Engenharias","area":"Engenharia Elétrica"}
	]}`)
	if err := store.SaveCurriculum(context.Background(), professorID, content); err == nil {
		t.Fatal("SaveCurriculum deveria falhar quando a publicação do evento falha")
	}

	if got := countRows(t, pool, `SELECT count(*) FROM lattes.professor_lattes_curriculum`); got != 0 {
		t.Fatalf("currículos após rollback = %d; esperava 0", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM lattes.lattes_knowledge_areas`); got != 0 {
		t.Fatalf("áreas após rollback = %d; esperava 0", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM lattes.professor_publication`); got != 0 {
		t.Fatalf("publicações após rollback = %d; esperava 0", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM lattes.professor_orientation`); got != 0 {
		t.Fatalf("orientações após rollback = %d; esperava 0", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM lattes.outbox`); got != 0 {
		t.Fatalf("outbox após rollback = %d; esperava 0", got)
	}
}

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
