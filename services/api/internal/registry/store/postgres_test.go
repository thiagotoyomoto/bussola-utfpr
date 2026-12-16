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
		         registry."professor_tcc_themes",
		         registry."professor_tcc_availability",
		         registry."professors",
		         registry."academic_term",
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
		Name:     "2026.1",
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

	truncateOutbox(t, pool)

	professor, err := store.CreateProfessor(context.Background(), domain.ProfessorCreate{
		OrganizationalUnitID: unit.ID,
		FullName:             "Ana Beatriz Conceição",
		Email:                "ana@utfpr.edu.br",
	})
	if err != nil {
		t.Fatalf("CreateProfessor: %v", err)
	}
	if professor.Email != "ana@utfpr.edu.br" {
		t.Fatalf("email = %q", professor.Email)
	}

	events := loadOutboxEvents(t, pool)
	if len(events) != 2 {
		t.Fatalf("outbox = %d; esperava 2 (ProfessorCreated + LattesIdentityRequested)", len(events))
	}

	byType := make(map[string]storedOutboxEvent, len(events))
	for _, e := range events {
		byType[e.eventType] = e
	}
	professorEvent, ok := byType[string(graph_events.ProfessorCreated)]
	if !ok {
		t.Fatalf("ProfessorCreated ausente no outbox; tipos: %v", byType)
	}
	if professorEvent.aggregateType != string(graph_events.AggregateProfessor) {
		t.Fatalf("aggregate type = %q; esperava %q", professorEvent.aggregateType, graph_events.AggregateProfessor)
	}

	professorEnvelope := decodeEnvelope(t, professorEvent.payload)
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

	// O pedido de busca no Lattes vai para o outbox na mesma transação;
	// o Conduit publica no exchange `cdc` e o consumer do Lattes consome.
	searchEvent, ok := byType["LattesIdentityRequested"]
	if !ok {
		t.Fatalf("LattesIdentityRequested ausente no outbox")
	}
	if searchEvent.aggregateType != "lattes_identity_request" {
		t.Fatalf("aggregate type = %q; esperava %q", searchEvent.aggregateType, "lattes_identity_request")
	}
	if searchEvent.aggregateID != professor.ID.String() {
		t.Fatalf("aggregate id = %q; esperava %q", searchEvent.aggregateID, professor.ID.String())
	}
	var searchPayload struct {
		ProfessorID string `json:"professor_id"`
		FullName    string `json:"full_name"`
		Institution string `json:"institution"`
	}
	if err := json.Unmarshal(searchEvent.payload, &searchPayload); err != nil {
		t.Fatalf("decodificar pedido de identidade: %v", err)
	}
	if searchPayload.ProfessorID != professor.ID.String() {
		t.Fatalf("payload.professor_id = %q; esperava %q", searchPayload.ProfessorID, professor.ID.String())
	}
	if searchPayload.FullName != "Ana Beatriz Conceição" {
		t.Fatalf("payload.full_name = %q", searchPayload.FullName)
	}
	if searchPayload.Institution != "Universidade Tecnológica Federal do Paraná" {
		t.Fatalf("payload.institution = %q", searchPayload.Institution)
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

	newTermName := "2026.1 (atualizado)"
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
	newEmail := "ana.silva@utfpr.edu.br"
	updated, err := store.UpdateProfessor(context.Background(), professor.ID, domain.ProfessorPatch{
		FullName: &newName,
		Email:    &newEmail,
	})
	if err != nil {
		t.Fatalf("UpdateProfessor: %v", err)
	}
	if updated.Email != newEmail {
		t.Fatalf("email = %q; esperava %q", updated.Email, newEmail)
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

func TestPostgresLinkProfessorUser(t *testing.T) {
	pool := registryTestPool(t)
	truncateRegistryTables(t, pool)

	store := newRegistryTestStore(pool)
	_, unit, _ := createRegistryFixtures(t, store)
	professor, err := store.CreateProfessor(context.Background(), domain.ProfessorCreate{
		OrganizationalUnitID: unit.ID,
		FullName:             "Ana Beatriz Conceição",
		Email:                "ana@utfpr.edu.br",
	})
	if err != nil {
		t.Fatalf("CreateProfessor: %v", err)
	}

	ctx := context.Background()
	userID := uuid.MustParse("00000000-0000-0000-0000-0000000000a1")
	otherUserID := uuid.MustParse("00000000-0000-0000-0000-0000000000a2")
	if err := store.LinkProfessorUser(ctx, professor.ID, userID); err != nil {
		t.Fatalf("LinkProfessorUser: %v", err)
	}
	if err := store.LinkProfessorUser(ctx, professor.ID, userID); err != nil {
		t.Fatalf("LinkProfessorUser idempotente: %v", err)
	}
	if err := store.LinkProfessorUser(ctx, professor.ID, otherUserID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("conflito de professor error = %v", err)
	}
	otherProfessor, err := store.CreateProfessor(ctx, domain.ProfessorCreate{
		OrganizationalUnitID: unit.ID,
		FullName:             "Outro Docente",
		Email:                "outro@utfpr.edu.br",
	})
	if err != nil {
		t.Fatalf("CreateProfessor outro: %v", err)
	}
	if err := store.LinkProfessorUser(ctx, otherProfessor.ID, userID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("conflito de usuário error = %v", err)
	}
	if err := store.LinkProfessorUser(ctx, uuid.New(), uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("professor inexistente error = %v", err)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM registry."professor_user"`); got != 1 {
		t.Fatalf("professor_user = %d; esperava 1", got)
	}
	found, err := store.GetProfessorByUserID(ctx, userID)
	if err != nil {
		t.Fatalf("GetProfessorByUserID: %v", err)
	}
	if found.ID != professor.ID || found.Email != "ana@utfpr.edu.br" {
		t.Fatalf("professor por usuário = %+v", found)
	}
	if _, err := store.GetProfessorByUserID(ctx, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("usuário sem vínculo error = %v", err)
	}
}
