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
// 0024_create_graph_events). Eles ficam desligados por padrão; para rodá-los:
//
//	TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable' \
//	    go test ./internal/registry/store -run TestPostgres -count=1
//
// O banco informado é limpo (TRUNCATE) pelas tabelas do módulo registry e pela
// tabela graph_events.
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
		TRUNCATE "graph_event_errors",
		         "graph_events",
		         "professor_tcc_themes",
		         "professor_tcc_availability",
		         "professors",
		         "academic_terms",
		         "organizational_unit",
		         "organizational_unit_type",
		         "organization"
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

func truncateGraphEvents(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `TRUNCATE "graph_event_errors", "graph_events" CASCADE`); err != nil {
		t.Fatalf("limpar graph_events: %v", err)
	}
}

type storedGraphEvent struct {
	eventType string
	payload   []byte
}

func loadGraphEvents(t *testing.T, pool *pgxpool.Pool) []storedGraphEvent {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT event_type, payload
		  FROM graph_events
		 ORDER BY occurred_at, id`)
	if err != nil {
		t.Fatalf("listar graph_events: %v", err)
	}
	defer rows.Close()

	events := make([]storedGraphEvent, 0)
	for rows.Next() {
		var event storedGraphEvent
		if err := rows.Scan(&event.eventType, &event.payload); err != nil {
			t.Fatalf("scan graph_event: %v", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterar graph_events: %v", err)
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
	_, unit, term := createRegistryFixtures(t, store)
	// Isola os eventos do cenário dos writes de fixture.
	truncateGraphEvents(t, pool)

	available := true
	maxStudents := 3
	notes := "Preferência por TCC 1"
	professor, err := store.CreateProfessor(context.Background(), domain.ProfessorCreate{
		OrganizationalUnitID: unit.ID,
		FullName:             "Ana Beatriz Conceição",
		Availability: &domain.AvailabilityPatch{
			AcademicTermID: &term.ID,
			Available:      &available,
			MaxStudents:    &maxStudents,
			Notes:          &notes,
		},
	})
	if err != nil {
		t.Fatalf("CreateProfessor: %v", err)
	}

	events := loadGraphEvents(t, pool)
	if len(events) != 2 {
		t.Fatalf("graph_events = %d; esperava 2 (ProfessorCreated + ProfessorAvailabilityUpdated)", len(events))
	}
	if events[0].eventType != string(graph_events.ProfessorCreated) {
		t.Fatalf("primeiro evento = %q; esperava %q", events[0].eventType, graph_events.ProfessorCreated)
	}
	if events[1].eventType != string(graph_events.ProfessorAvailabilityUpdated) {
		t.Fatalf("segundo evento = %q; esperava %q", events[1].eventType, graph_events.ProfessorAvailabilityUpdated)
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

	availabilityEnvelope := decodeEnvelope(t, events[1].payload)
	if availabilityEnvelope.Aggregate.Type != graph_events.AggregateProfessorAvailability {
		t.Fatalf("aggregate da disponibilidade = %q", availabilityEnvelope.Aggregate.Type)
	}
	availabilityData := decodeData[graph_events.ProfessorAvailabilityData](t, availabilityEnvelope)
	if availabilityData.ProfessorID != professor.ID {
		t.Fatalf("professor_id = %s; esperava %s", availabilityData.ProfessorID, professor.ID)
	}
	if availabilityData.AcademicTermID == nil || *availabilityData.AcademicTermID != term.ID {
		t.Fatalf("academic_term_id = %v; esperava %s", availabilityData.AcademicTermID, term.ID)
	}
	if !availabilityData.Available || availabilityData.MaxStudents != maxStudents {
		t.Fatalf("disponibilidade inesperada: %+v", availabilityData)
	}

	var availabilityID uuid.UUID
	if err := pool.QueryRow(context.Background(), `
		SELECT id FROM "professor_tcc_availability" WHERE professor_id = $1`, professor.ID).Scan(&availabilityID); err != nil {
		t.Fatalf("consultar disponibilidade persistida: %v", err)
	}
	if availabilityData.ID != availabilityID {
		t.Fatalf("id da disponibilidade no evento = %s; persistido = %s", availabilityData.ID, availabilityID)
	}

	if !professorEnvelope.OccurredAt.Equal(availabilityEnvelope.OccurredAt) {
		t.Fatalf(
			"eventos deveriam compartilhar occurred_at da mesma transação: %s != %s",
			professorEnvelope.OccurredAt,
			availabilityEnvelope.OccurredAt,
		)
	}
}

func TestPostgresPublishFailureRollsBackWrite(t *testing.T) {
	pool := registryTestPool(t)
	truncateRegistryTables(t, pool)

	store := newRegistryTestStore(pool)
	_, unit, term := createRegistryFixtures(t, store)
	truncateGraphEvents(t, pool)

	original := store.publish
	calls := 0
	store.publish = func(ctx context.Context, tx pgx.Tx, event graph_events.Event) error {
		calls++
		if calls == 2 {
			return errors.New("falha simulada na publicação do segundo evento")
		}
		return original(ctx, tx, event)
	}

	available := true
	_, err := store.CreateProfessor(context.Background(), domain.ProfessorCreate{
		OrganizationalUnitID: unit.ID,
		FullName:             "Maria Silva",
		Availability: &domain.AvailabilityPatch{
			AcademicTermID: &term.ID,
			Available:      &available,
		},
	})
	if err == nil {
		t.Fatal("CreateProfessor deveria falhar quando a publicação do evento falha")
	}
	if calls != 2 {
		t.Fatalf("publicações = %d; esperava 2 (o primeiro evento deve ser inserido e depois revertido)", calls)
	}

	if got := countRows(t, pool, `SELECT count(*) FROM "professors"`); got != 0 {
		t.Fatalf("professores após rollback = %d; esperava 0", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM "professor_tcc_availability"`); got != 0 {
		t.Fatalf("disponibilidades após rollback = %d; esperava 0", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM "graph_events"`); got != 0 {
		t.Fatalf("graph_events após rollback = %d; esperava 0", got)
	}
}

func TestPostgresCRUDWritesPublishGraphEvents(t *testing.T) {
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
		SELECT event_type, count(*)
		  FROM graph_events
		 GROUP BY event_type`)
	if err != nil {
		t.Fatalf("agrupar graph_events: %v", err)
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
		SELECT payload FROM graph_events WHERE event_type = $1`,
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
	_, unit, term := createRegistryFixtures(t, store)

	available := true
	professor, err := store.CreateProfessor(context.Background(), domain.ProfessorCreate{
		OrganizationalUnitID: unit.ID,
		FullName:             "Ana Beatriz Conceição",
		Availability: &domain.AvailabilityPatch{
			AcademicTermID: &term.ID,
			Available:      &available,
		},
	})
	if err != nil {
		t.Fatalf("CreateProfessor: %v", err)
	}
	truncateGraphEvents(t, pool)

	newName := "Ana Beatriz Conceição Silva"
	updated, err := store.UpdateProfessor(context.Background(), professor.ID, domain.ProfessorPatch{
		FullName: &newName,
	})
	if err != nil {
		t.Fatalf("UpdateProfessor: %v", err)
	}

	events := loadGraphEvents(t, pool)
	if len(events) != 1 {
		t.Fatalf("graph_events após PATCH parcial = %d; esperava 1 (ProfessorUpdated)", len(events))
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
