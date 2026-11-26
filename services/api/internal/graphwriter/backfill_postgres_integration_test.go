package graphwriter

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

func backfillIntegrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("TEST_DB_DSN"))
	if dsn == "" {
		t.Skip("TEST_DB_DSN não definido; pulando teste de integração")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("conectar no Postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(context.Background()); err != nil {
		t.Fatalf("ping Postgres: %v", err)
	}
	if _, err := pool.Exec(context.Background(), `
		TRUNCATE lattes.professor_publication,
		         lattes.professor_lattes_curriculum_knowledge_areas,
		         lattes.lattes_knowledge_areas,
		         lattes.professor_lattes_curriculum,
		         lattes.professor_lattes_identity,
		         registry."professor_tcc_themes",
		         registry."professor_availability",
		         registry."professors",
		         registry."academic_term",
		         registry."organizational_unit",
		         registry."organizational_unit_type",
		         registry."organization"
		CASCADE`); err != nil {
		t.Fatalf("limpar tabelas: %v", err)
	}
	return pool
}

type backfillFixture struct {
	organization uuid.UUID
	unitType     uuid.UUID
	unit         uuid.UUID
	term         uuid.UUID
	professor    uuid.UUID
	availability uuid.UUID
	theme        uuid.UUID
	curriculum   uuid.UUID
	parentArea   uuid.UUID
	childArea    uuid.UUID
	publication  uuid.UUID
	// publicationDenied persiste no banco mas nunca vai para o grafo.
	publicationDenied uuid.UUID
}

func insertBackfillFixture(t *testing.T, pool *pgxpool.Pool) backfillFixture {
	t.Helper()

	fixture := backfillFixture{
		organization: uuid.Must(uuid.NewV7()),
		unitType:     uuid.Must(uuid.NewV7()),
		unit:         uuid.Must(uuid.NewV7()),
		term:         uuid.Must(uuid.NewV7()),
		professor:    uuid.Must(uuid.NewV7()),
		availability: uuid.Must(uuid.NewV7()),
		theme:        uuid.Must(uuid.NewV7()),
		curriculum:   uuid.Must(uuid.NewV7()),
		parentArea:   uuid.Must(uuid.NewV7()),
		childArea:    uuid.Must(uuid.NewV7()),
		publication:  uuid.Must(uuid.NewV7()),
		// Categoria fora do allowlist do grafo: fica no banco, fora do evento.
		publicationDenied: uuid.Must(uuid.NewV7()),
	}

	ctx := context.Background()
	statements := []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO registry."organization" (id, kind, name, acronym, description, created_at, updated_at)
		  VALUES ($1, 'university', 'Universidade Tecnológica Federal do Paraná', 'UTFPR', '', now(), now())`,
			[]any{fixture.organization}},
		{`INSERT INTO registry."organizational_unit_type" (id, organization_id, name)
		  VALUES ($1, $2, 'Departamento')`,
			[]any{fixture.unitType, fixture.organization}},
		{`INSERT INTO registry."organizational_unit" (id, organization_id, type_id, name, acronym, description)
		  VALUES ($1, $2, $3, 'Departamento de Informática', 'DAINF', '')`,
			[]any{fixture.unit, fixture.organization, fixture.unitType}},
		{`INSERT INTO registry."academic_term" (id, organization_id, name, starts_on, ends_on)
		  VALUES ($1, $2, '2026.2', '2026-08-03', '2026-12-12')`,
			[]any{fixture.term, fixture.organization}},
		{`INSERT INTO registry."professors" (id, organizational_unit_id, full_name)
		  VALUES ($1, $2, 'Ana Beatriz Conceição')`,
			[]any{fixture.professor, fixture.unit}},
		{`INSERT INTO registry."professor_availability"
		    (id, professor_id, academic_term_id, status, theme_ids)
		  VALUES ($1, $2, $3, 'available', '{}')`,
			[]any{fixture.availability, fixture.professor, fixture.term}},
		{`INSERT INTO registry."professor_tcc_themes" (id, professor_id, title, description, active)
		  VALUES ($1, $2, 'Busca semântica', 'descrição', true)`,
			[]any{fixture.theme, fixture.professor}},
		{`INSERT INTO lattes.professor_lattes_curriculum (id, professor_id, content)
		  VALUES ($1, $2, '{"research_areas":[]}'::jsonb)`,
			[]any{fixture.curriculum, fixture.professor}},
		{`INSERT INTO lattes.professor_publication
		    (id, professor_id, position, category, title, details, year, doi)
		  VALUES ($1, $2, 0, 'Artigos completos publicados em periódicos',
		          'Subclasses of Circular-Arc Bigraphs', 'ENTCS, 2019.', 2019,
		          'http://dx.doi.org/10.1016/j.entcs.2019.08.044')`,
			[]any{fixture.publication, fixture.professor}},
		{`INSERT INTO lattes.professor_publication
		    (id, professor_id, position, category, title, details)
		  VALUES ($1, $2, 1, 'Resumos expandidos publicados em anais de congressos',
		          'Resumo inelegível ao grafo', 'Anais, 2024.')`,
			[]any{fixture.publicationDenied, fixture.professor}},
		{`INSERT INTO lattes.lattes_knowledge_areas (id, name, name_normalized, level, path)
		  VALUES ($1, 'Ciência da Computação', 'ciencia-da-computacao', 1, 'ciencia-da-computacao')`,
			[]any{fixture.parentArea}},
		{`INSERT INTO lattes.lattes_knowledge_areas (id, name, name_normalized, parent_id, level, path)
		  VALUES ($1, 'Engenharia de Software', 'engenharia-de-software', $2, 2,
		          'ciencia-da-computacao/engenharia-de-software')`,
			[]any{fixture.childArea, fixture.parentArea}},
		{`INSERT INTO lattes.professor_lattes_curriculum_knowledge_areas
		    (professor_lattes_curriculum_id, lattes_knowledge_area_id)
		  VALUES ($1, $2), ($1, $3)`,
			[]any{fixture.curriculum, fixture.parentArea, fixture.childArea}},
	}
	for _, statement := range statements {
		if _, err := pool.Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Fatalf("preparar fixture (%s): %v", statement.sql, err)
		}
	}
	return fixture
}

func decodeBackfillData[T any](t *testing.T, event graph_events.Event) T {
	t.Helper()
	envelope, err := event.Envelope()
	if err != nil {
		t.Fatalf("Envelope: %v", err)
	}
	var data T
	if err := json.Unmarshal(envelope.Data, &data); err != nil {
		t.Fatalf("decodificar data: %v", err)
	}
	return data
}

func TestBackfillPostgresLoadsSourcesInOrder(t *testing.T) {
	pool := backfillIntegrationPool(t)
	fixture := insertBackfillFixture(t, pool)
	source := NewBackfillStore(pool)
	ctx := context.Background()

	organizations, err := source.OrganizationEvents(ctx)
	if err != nil {
		t.Fatalf("OrganizationEvents: %v", err)
	}
	if len(organizations) != 1 || organizations[0].AggregateType != graph_events.AggregateOrganization {
		t.Fatalf("organizations = %+v", organizations)
	}

	units, err := source.OrganizationalUnitEvents(ctx)
	if err != nil {
		t.Fatalf("OrganizationalUnitEvents: %v", err)
	}
	if len(units) != 1 {
		t.Fatalf("units = %d", len(units))
	}
	unitData := decodeBackfillData[graph_events.OrganizationalUnitData](t, units[0])
	if unitData.TypeName != "Departamento" || unitData.TypeLevel != 1 {
		t.Fatalf("tipo da unidade = %q/%d", unitData.TypeName, unitData.TypeLevel)
	}
	if unitData.OrganizationID != fixture.organization {
		t.Fatalf("organization_id = %s", unitData.OrganizationID)
	}

	terms, err := source.AcademicTermEvents(ctx)
	if err != nil {
		t.Fatalf("AcademicTermEvents: %v", err)
	}
	if len(terms) != 1 {
		t.Fatalf("terms = %d", len(terms))
	}
	termData := decodeBackfillData[graph_events.AcademicTermData](t, terms[0])
	if termData.Name != "2026.2" {
		t.Fatalf("período = %+v", termData)
	}

	professors, err := source.ProfessorEvents(ctx)
	if err != nil {
		t.Fatalf("ProfessorEvents: %v", err)
	}
	if len(professors) != 1 {
		t.Fatalf("professors = %d", len(professors))
	}
	professorData := decodeBackfillData[graph_events.ProfessorData](t, professors[0])
	if professorData.NormalizedName != "ana beatriz conceicao" {
		t.Fatalf("normalized_name = %q", professorData.NormalizedName)
	}

	availabilities, err := source.AvailabilityEvents(ctx)
	if err != nil {
		t.Fatalf("AvailabilityEvents: %v", err)
	}
	if len(availabilities) != 1 {
		t.Fatalf("availabilities = %d", len(availabilities))
	}
	availabilityData := decodeBackfillData[graph_events.ProfessorAvailabilityData](t, availabilities[0])
	if availabilityData.AcademicTermID != fixture.term {
		t.Fatalf("academic_term_id = %v", availabilityData.AcademicTermID)
	}
	if availabilityData.Status != "available" {
		t.Fatalf("status = %q; esperava available", availabilityData.Status)
	}

	themes, err := source.ThemeEvents(ctx)
	if err != nil {
		t.Fatalf("ThemeEvents: %v", err)
	}
	if len(themes) != 1 {
		t.Fatalf("themes = %d", len(themes))
	}

	curriculums, err := source.LattesCurriculumEvents(ctx)
	if err != nil {
		t.Fatalf("LattesCurriculumEvents: %v", err)
	}
	if len(curriculums) != 1 {
		t.Fatalf("curriculums = %d", len(curriculums))
	}
	curriculumData := decodeBackfillData[graph_events.ProfessorLattesCurriculumData](t, curriculums[0])
	if curriculumData.CurriculumID != fixture.curriculum || len(curriculumData.Areas) != 2 {
		t.Fatalf("currículo = %+v", curriculumData)
	}
	if curriculumData.Areas[0].ID != fixture.parentArea ||
		curriculumData.Areas[1].ParentID == nil ||
		*curriculumData.Areas[1].ParentID != fixture.parentArea {
		t.Fatalf("áreas = %+v", curriculumData.Areas)
	}

	publications, err := source.PublicationEvents(ctx)
	if err != nil {
		t.Fatalf("PublicationEvents: %v", err)
	}
	if len(publications) != 1 {
		t.Fatalf("publications = %d", len(publications))
	}
	publicationsData := decodeBackfillData[graph_events.ProfessorPublicationsData](t, publications[0])
	if publicationsData.ProfessorID != fixture.professor ||
		len(publicationsData.Publications) != 1 ||
		publicationsData.Publications[0].ID != fixture.publication {
		t.Fatalf("publicações = %+v", publicationsData)
	}
	for _, pub := range publicationsData.Publications {
		if pub.ID == fixture.publicationDenied {
			t.Fatalf("publicação inelegível %s não deveria ir para o grafo", pub.ID)
		}
	}
	var storedTotal int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM lattes.professor_publication WHERE professor_id = $1`, fixture.professor).Scan(&storedTotal); err != nil {
		t.Fatalf("contar professor_publication: %v", err)
	}
	if storedTotal != 2 {
		t.Fatalf("professor_publication no banco = %d; esperava 2 (elegível + inelegível)", storedTotal)
	}

	counts, err := source.Counts(ctx)
	if err != nil {
		t.Fatalf("Counts: %v", err)
	}
	want := BackfillCounts{
		Organizations:       1,
		OrganizationalUnits: 1,
		AcademicTerms:       1,
		Professors:          1,
		Availabilities:      1,
		Themes:              1,
		KnowledgeAreas:      2,
		LattesCurriculums:   1,
		Publications:        1,
	}
	if counts != want {
		t.Fatalf("counts = %+v; esperava %+v", counts, want)
	}
}

func TestBackfillPostgresIgnoresSoftDeletedRows(t *testing.T) {
	pool := backfillIntegrationPool(t)
	fixture := insertBackfillFixture(t, pool)

	ctx := context.Background()
	if _, err := pool.Exec(ctx, `
		UPDATE registry."professors"
		   SET deleted_at = now()
		 WHERE id = $1`, fixture.professor); err != nil {
		t.Fatalf("soft-delete professor: %v", err)
	}

	source := NewBackfillStore(pool)
	professors, err := source.ProfessorEvents(ctx)
	if err != nil {
		t.Fatalf("ProfessorEvents: %v", err)
	}
	if len(professors) != 0 {
		t.Fatalf("professors = %d; esperava 0", len(professors))
	}

	availabilities, err := source.AvailabilityEvents(ctx)
	if err != nil {
		t.Fatalf("AvailabilityEvents: %v", err)
	}
	if len(availabilities) != 1 {
		t.Fatalf("availabilities = %d", len(availabilities))
	}

	counts, err := source.Counts(ctx)
	if err != nil {
		t.Fatalf("Counts: %v", err)
	}
	if counts.Professors != 0 {
		t.Fatalf("counts.Professors = %d", counts.Professors)
	}
}
