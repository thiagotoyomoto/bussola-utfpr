package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graph_events"
	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

// Os testes abaixo precisam de um Postgres com as migrations aplicadas (até a
// 0025_create_outbox). Eles ficam desligados por padrão; para rodá-los:
//
//	TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable' \
//	    go test ./internal/registry/store -run TestPostgres -count=1
//
// O banco informado é limpo (TRUNCATE) pelas tabelas do módulo registry e pela
// tabela outbox.
func registryTestPool(t *testing.T) *pgxpool.Pool {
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

func truncateRegistryTables(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		TRUNCATE registry.outbox,
		         lattes.lattes_request,
		         registry."professor_tcc_themes",
		         registry."professor_tcc_availability",
		         registry."professors",
		         registry."academic_terms",
		         registry."organizational_unit",
		         registry."organizational_unit_type",
		         registry."organization",
		         registry."knowledge_area"
		CASCADE`)
	if err != nil {
		t.Fatalf("limpar tabelas do registry: %v", err)
	}
}

func newRegistryTestStore(pool *pgxpool.Pool) *Postgres {
	return NewPostgres(pool, func() uuid.UUID { return uuid.Must(uuid.NewV7()) })
}

// createRegistryFixtures cria a organização, o tipo raiz, a unidade e o
// período letivo usados pelos cenários de professor.
func createRegistryFixtures(t *testing.T, store *Postgres) (domain.Organization, domain.OrganizationalUnit, domain.AcademicTerm) {
	t.Helper()
	ctx := context.Background()

	organization, err := store.CreateOrganization(ctx, domain.OrganizationCreate{
		Kind:    domain.OrganizationKindUniversity,
		Name:    "Universidade Tecnológica Federal do Paraná",
		Acronym: "UTFPR",
	})
	if err != nil {
		t.Fatalf("criar organização: %v", err)
	}

	unitType, err := store.CreateOrganizationalUnitType(ctx, organization.ID, domain.OrganizationalUnitTypeCreate{
		Name: "Departamento",
	})
	if err != nil {
		t.Fatalf("criar tipo de unidade: %v", err)
	}

	unit, err := store.CreateOrganizationalUnit(ctx, organization.ID, domain.OrganizationalUnitCreate{
		TypeID:  unitType.ID,
		Name:    "Departamento de Informática",
		Acronym: "DAINF",
	})
	if err != nil {
		t.Fatalf("criar unidade organizacional: %v", err)
	}

	term, err := store.CreateAcademicTerm(ctx, organization.ID, domain.AcademicTermCreate{
		Year:     2026,
		Term:     1,
		Name:     "2026/1",
		StartsOn: time.Date(2026, time.March, 2, 0, 0, 0, 0, time.UTC),
		EndsOn:   time.Date(2026, time.July, 10, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("criar período letivo: %v", err)
	}

	return *organization, *unit, *term
}

func truncateOutbox(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `TRUNCATE registry.outbox CASCADE`); err != nil {
		t.Fatalf("limpar outbox: %v", err)
	}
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
		  FROM registry.outbox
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

func countRows(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var total int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&total); err != nil {
		t.Fatalf("consultar %q: %v", query, err)
	}
	return total
}

func TestPostgresCreateProfessorPublishesGraphEvents(t *testing.T) {
	pool := registryTestPool(t)
	truncateRegistryTables(t, pool)

	store := newRegistryTestStore(pool)
	_, unit, _ := createRegistryFixtures(t, store)
	// Isola os eventos do cenário dos writes de fixture.
	truncateOutbox(t, pool)

	professor, err := store.CreateProfessor(context.Background(), domain.ProfessorCreate{
		OrganizationalUnitID: unit.ID,
		FullName:             "Ana Beatriz Conceição",
	})
	if err != nil {
		t.Fatalf("CreateProfessor: %v", err)
	}

	events := loadOutboxEvents(t, pool)
	if len(events) != 1 {
		t.Fatalf("outbox = %d; esperava 1 (ProfessorCreated)", len(events))
	}
	if events[0].eventType != string(graph_events.ProfessorCreated) {
		t.Fatalf("primeiro evento = %q; esperava %q", events[0].eventType, graph_events.ProfessorCreated)
	}

	professorEnvelope := decodeEnvelope(t, events[0].payload)
	if professorEnvelope.EventVersion != graph_events.EventVersion {
		t.Fatalf("event_version = %q; esperava %q", professorEnvelope.EventVersion, graph_events.EventVersion)
	}
	if professorEnvelope.Producer != graph_events.Producer {
		t.Fatalf("producer = %q; esperava %q", professorEnvelope.Producer, graph_events.Producer)
	}
	if professorEnvelope.Aggregate.Type != graph_events.AggregateProfessor || professorEnvelope.Aggregate.ID != professor.ID {
		t.Fatalf("aggregate inesperado: %+v", professorEnvelope.Aggregate)
	}
	professorData := decodeData[graph_events.ProfessorData](t, professorEnvelope)
	if professorData.FullName != professor.FullName {
		t.Fatalf("full_name = %q; esperava %q", professorData.FullName, professor.FullName)
	}
	if professorData.NormalizedName != "ana beatriz conceicao" {
		t.Fatalf("normalized_name = %q", professorData.NormalizedName)
	}
	if professor.UpdatedAt == nil || !professorData.UpdatedAt.Equal(*professor.UpdatedAt) {
		t.Fatalf("updated_at do evento = %v; esperava %v", professorData.UpdatedAt, professor.UpdatedAt)
	}

	if got := countRows(t, pool, `SELECT count(*) FROM registry."professor_tcc_availability"`); got != 0 {
		t.Fatalf("disponibilidades = %d; esperava 0", got)
	}

	// O cadastro enfileira a resolução de identidade no Lattes.
	var (
		requestType string
		requestStatus string
		professorID string
		fullName string
		institution string
	)
	if err := pool.QueryRow(context.Background(), `
		SELECT type, status,
		       payload->>'professor_id', payload->>'full_name', payload->>'institution'
		  FROM lattes.lattes_request`).Scan(&requestType, &requestStatus, &professorID, &fullName, &institution); err != nil {
		t.Fatalf("consultar lattes_request: %v", err)
	}
	if requestType != "identity" {
		t.Fatalf("lattes_request.type = %q; esperava %q", requestType, "identity")
	}
	if requestStatus != "pending" {
		t.Fatalf("lattes_request.status = %q; esperava %q", requestStatus, "pending")
	}
	if professorID != professor.ID.String() {
		t.Fatalf("payload.professor_id = %q; esperava %q", professorID, professor.ID.String())
	}
	if fullName != "Ana Beatriz Conceição" {
		t.Fatalf("payload.full_name = %q", fullName)
	}
	if institution != "Universidade Tecnológica Federal do Paraná" {
		t.Fatalf("payload.institution = %q", institution)
	}
}

func TestPostgresPublishFailureRollsBackWrite(t *testing.T) {
	pool := registryTestPool(t)
	truncateRegistryTables(t, pool)

	store := newRegistryTestStore(pool)
	_, unit, _ := createRegistryFixtures(t, store)
	truncateOutbox(t, pool)

	original := store.publish
	calls := 0
	store.publish = func(ctx context.Context, tx pgx.Tx, event graph_events.Event) error {
		calls++
		if calls == 1 {
			return errors.New("falha simulada na publicação do evento")
		}
		return original(ctx, tx, event)
	}

	_, err := store.CreateProfessor(context.Background(), domain.ProfessorCreate{
		OrganizationalUnitID: unit.ID,
		FullName:             "Maria Silva",
	})
	if err == nil {
		t.Fatal("CreateProfessor deveria falhar quando a publicação do evento falha")
	}
	if calls != 1 {
		t.Fatalf("publicações = %d; esperava 1", calls)
	}

	if got := countRows(t, pool, `SELECT count(*) FROM registry."professors"`); got != 0 {
		t.Fatalf("professores após rollback = %d; esperava 0", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM registry."professor_tcc_availability"`); got != 0 {
		t.Fatalf("disponibilidades após rollback = %d; esperava 0", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM registry.outbox`); got != 0 {
		t.Fatalf("outbox após rollback = %d; esperava 0", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM lattes.lattes_request`); got != 0 {
		t.Fatalf("lattes_request após rollback = %d; esperava 0", got)
	}
}

func TestPostgresCRUDWritesPublishOutboxEvents(t *testing.T) {
	pool := registryTestPool(t)
	truncateRegistryTables(t, pool)

	store := newRegistryTestStore(pool)
	organization, unit, term := createRegistryFixtures(t, store)

	newOrganizationName := "UTFPR - Reitoria"
	if _, err := store.UpdateOrganization(context.Background(), organization.ID, domain.OrganizationPatch{
		Name: &newOrganizationName,
	}); err != nil {
		t.Fatalf("UpdateOrganization: %v", err)
	}

	newTermName := "2026/1 (atualizado)"
	if _, err := store.UpdateAcademicTerm(context.Background(), organization.ID, term.ID, domain.AcademicTermPatch{
		Name: &newTermName,
	}); err != nil {
		t.Fatalf("UpdateAcademicTerm: %v", err)
	}

	newUnitName := "Departamento de Informática - Sede"
	if _, err := store.UpdateOrganizationalUnit(context.Background(), organization.ID, unit.ID, domain.OrganizationalUnitPatch{
		Name: &newUnitName,
	}); err != nil {
		t.Fatalf("UpdateOrganizationalUnit: %v", err)
	}

	unusedType, err := store.CreateOrganizationalUnitType(context.Background(), organization.ID, domain.OrganizationalUnitTypeCreate{
		Name: "Curso",
	})
	if err != nil {
		t.Fatalf("CreateOrganizationalUnitType: %v", err)
	}
	if err := store.DeleteOrganizationalUnitType(context.Background(), organization.ID, unusedType.ID); err != nil {
		t.Fatalf("DeleteOrganizationalUnitType: %v", err)
	}

	professor, err := store.CreateProfessor(context.Background(), domain.ProfessorCreate{
		OrganizationalUnitID: unit.ID,
		FullName:             "Carlos Eduardo",
	})
	if err != nil {
		t.Fatalf("CreateProfessor: %v", err)
	}

	theme, err := store.CreateTheme(context.Background(), professor.ID, domain.ThemeCreate{
		Title:       "Computação em nuvem",
		Description: "Tema de TCC",
	})
	if err != nil {
		t.Fatalf("CreateTheme: %v", err)
	}
	newThemeTitle := "Computação em nuvem e edge"
	if _, err := store.UpdateTheme(context.Background(), professor.ID, theme.ID, domain.ThemePatch{
		Title: &newThemeTitle,
	}); err != nil {
		t.Fatalf("UpdateTheme: %v", err)
	}

	rows, err := pool.Query(context.Background(), `
		SELECT type, count(*)
		  FROM registry.outbox
		 GROUP BY type`)
	if err != nil {
		t.Fatalf("agrupar outbox: %v", err)
	}
	defer rows.Close()

	got := make(map[string]int)
	for rows.Next() {
		var eventType string
		var total int
		if err := rows.Scan(&eventType, &total); err != nil {
			t.Fatalf("scan contagem de eventos: %v", err)
		}
		got[eventType] = total
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterar contagem de eventos: %v", err)
	}

	expected := []graph_events.EventType{
		graph_events.OrganizationCreated,
		graph_events.OrganizationUpdated,
		graph_events.AcademicTermCreated,
		graph_events.AcademicTermUpdated,
		graph_events.OrganizationalUnitCreated,
		graph_events.OrganizationalUnitUpdated,
		graph_events.OrganizationalUnitTypeDeleted,
		graph_events.ProfessorCreated,
		graph_events.TccThemeCreated,
		graph_events.TccThemeUpdated,
	}
	for _, eventType := range expected {
		if got[string(eventType)] != 1 {
			t.Fatalf("eventos %q = %d; esperava 1 (todos: %v)", eventType, got[string(eventType)], got)
		}
	}

	// A remoção do tipo é catalog-only: o payload carrega deleted_at, mas o
	// agregado não pode ser confundido com uma unidade organizacional.
	var payload []byte
	if err := pool.QueryRow(context.Background(), `
		SELECT payload FROM registry.outbox WHERE type = $1`,
		string(graph_events.OrganizationalUnitTypeDeleted),
	).Scan(&payload); err != nil {
		t.Fatalf("consultar evento de tipo removido: %v", err)
	}
	envelope := decodeEnvelope(t, payload)
	if envelope.Aggregate.Type != graph_events.AggregateOrganizationalUnitType {
		t.Fatalf("aggregate do tipo removido = %q", envelope.Aggregate.Type)
	}
	typeData := decodeData[graph_events.OrganizationalUnitTypeData](t, envelope)
	if typeData.DeletedAt == nil {
		t.Fatal("evento de remoção do tipo sem deleted_at")
	}
	if typeData.Level != 1 {
		t.Fatalf("level do tipo removido = %d; esperava 1", typeData.Level)
	}
}

func TestPostgresUpdateProfessorPublishesPostWriteSnapshot(t *testing.T) {
	pool := registryTestPool(t)
	truncateRegistryTables(t, pool)

	store := newRegistryTestStore(pool)
	_, unit, _ := createRegistryFixtures(t, store)

	professor, err := store.CreateProfessor(context.Background(), domain.ProfessorCreate{
		OrganizationalUnitID: unit.ID,
		FullName:             "Ana Beatriz Conceição",
	})
	if err != nil {
		t.Fatalf("CreateProfessor: %v", err)
	}
	truncateOutbox(t, pool)

	newName := "Ana Beatriz Conceição Silva"
	updated, err := store.UpdateProfessor(context.Background(), professor.ID, domain.ProfessorPatch{
		FullName: &newName,
	})
	if err != nil {
		t.Fatalf("UpdateProfessor: %v", err)
	}

	events := loadOutboxEvents(t, pool)
	if len(events) != 1 {
		t.Fatalf("outbox após PATCH parcial = %d; esperava 1 (ProfessorUpdated)", len(events))
	}
	if events[0].eventType != string(graph_events.ProfessorUpdated) {
		t.Fatalf("evento = %q; esperava %q", events[0].eventType, graph_events.ProfessorUpdated)
	}

	envelope := decodeEnvelope(t, events[0].payload)
	data := decodeData[graph_events.ProfessorData](t, envelope)
	if data.FullName != newName {
		t.Fatalf("full_name = %q; esperava snapshot pós-write %q", data.FullName, newName)
	}
	if data.NormalizedName != "ana beatriz conceicao silva" {
		t.Fatalf("normalized_name = %q", data.NormalizedName)
	}
	if updated.UpdatedAt == nil || !data.UpdatedAt.Equal(*updated.UpdatedAt) {
		t.Fatalf("updated_at do evento = %v; esperava %v", data.UpdatedAt, updated.UpdatedAt)
	}
}
