package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

func TestParseCurriculumPublications(t *testing.T) {
	content := json.RawMessage(`{
		"publications": [
			{
				"category": "Artigos completos publicados em periódicos",
				"title": "Subclasses of Circular-Arc Bigraphs",
				"details": "GROSHAUS, MARINA ; KOLBERG, FABRICIO SCHIAVON. ENTCS , v. 346, p. 497-509, 2019.",
				"text": "GROSHAUS, MARINA ; KOLBERG, FABRICIO SCHIAVON . Subclasses of Circular-Arc Bigraphs. ENTCS , v. 346, p. 497-509, 2019.",
				"year": "2019",
				"doi": "http://dx.doi.org/10.1016/j.entcs.2019.08.044"
			},
			{
				"category": "Capítulos de livros publicados",
				"title": "Texto sem separador de autores",
				"details": "",
				"text": "Texto sem separador de autores",
				"year": "1800"
			},
			{
				"category": "   ",
				"title": "Sem categoria",
				"details": "restante",
				"text": "Sem categoria"
			},
			{
				"category": "Artigos completos publicados em periódicos",
				"title": "",
				"details": "",
				"text": ""
			}
		]
	}`)

	publications, err := parseCurriculumPublications(content)
	if err != nil {
		t.Fatalf("parseCurriculumPublications() erro: %v", err)
	}
	if len(publications) != 2 {
		t.Fatalf("parseCurriculumPublications() retornou %d publicações; esperava 2", len(publications))
	}

	first := publications[0]
	if first.Category != "Artigos completos publicados em periódicos" ||
		first.Title != "Subclasses of Circular-Arc Bigraphs" ||
		first.Details != "GROSHAUS, MARINA ; KOLBERG, FABRICIO SCHIAVON. ENTCS , v. 346, p. 497-509, 2019." {
		t.Fatalf("primeira publicação inesperada: %+v", first)
	}
	if first.Year == nil || *first.Year != 2019 {
		t.Fatalf("ano da primeira publicação = %v; esperava 2019", first.Year)
	}
	if first.DOI == nil || *first.DOI != "http://dx.doi.org/10.1016/j.entcs.2019.08.044" {
		t.Fatalf("doi da primeira publicação = %v", first.DOI)
	}

	// Fallback do parser: details vazio vira o texto completo da citação para
	// não violar CHECK (details <> ''); ano fora da faixa vira nulo.
	second := publications[1]
	if second.Title != "Texto sem separador de autores" ||
		second.Details != "Texto sem separador de autores" {
		t.Fatalf("segunda publicação inesperada: %+v", second)
	}
	if second.Year != nil {
		t.Fatalf("ano da segunda publicação = %v; esperava nulo", *second.Year)
	}
	if second.DOI != nil {
		t.Fatalf("doi da segunda publicação = %v; esperava nulo", *second.DOI)
	}
}

func TestParseCurriculumPublicationsWithoutSection(t *testing.T) {
	publications, err := parseCurriculumPublications(json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("parseCurriculumPublications() erro: %v", err)
	}
	if len(publications) != 0 {
		t.Fatalf("parseCurriculumPublications() retornou %d publicações; esperava 0", len(publications))
	}
}

func TestParseCurriculumPublicationsRejectsInvalidJSON(t *testing.T) {
	if _, err := parseCurriculumPublications(json.RawMessage(`{"publications":`)); err == nil {
		t.Fatal("parseCurriculumPublications() aceitou JSON inválido")
	}
}

func TestPostgresSaveCurriculumReplacesPublications(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := newLattesTestStore(pool)
	professorID := uuid.Must(uuid.NewV7())

	firstContent := json.RawMessage(`{
		"research_areas": [],
		"publications": [
			{
				"category": "Artigos completos publicados em periódicos",
				"title": "Artigo A",
				"details": "AUTORA, ANA. Revista A, v. 1, p. 1-10, 2019.",
				"text": "AUTORA, ANA . Artigo A. Revista A, v. 1, p. 1-10, 2019.",
				"year": "2019",
				"doi": "https://doi.org/10.1000/artigo-a"
			},
			{
				"category": "Capítulos de livros publicados",
				"title": "Texto sem separador",
				"details": "",
				"text": "Texto sem separador",
				"year": "2020"
			}
		]
	}`)
	if err := store.SaveCurriculum(context.Background(), professorID, firstContent); err != nil {
		t.Fatalf("SaveCurriculum: %v", err)
	}

	rows := loadPersistedPublications(t, pool, professorID)
	if len(rows) != 2 {
		t.Fatalf("publicações persistidas = %d; esperava 2", len(rows))
	}
	if rows[0].Position != 0 || rows[0].Title != "Artigo A" ||
		rows[0].Year == nil || *rows[0].Year != 2019 ||
		rows[0].DOI == nil || *rows[0].DOI != "https://doi.org/10.1000/artigo-a" {
		t.Fatalf("primeira publicação persistida inesperada: %+v", rows[0])
	}
	if rows[1].Position != 1 || rows[1].Title != "Texto sem separador" ||
		rows[1].Details != "Texto sem separador" ||
		rows[1].Year == nil || *rows[1].Year != 2020 || rows[1].DOI != nil {
		t.Fatalf("segunda publicação persistida inesperada: %+v", rows[1])
	}

	// O evento carrega exatamente os IDs e a ordem das linhas persistidas.
	firstEvent := latestPublicationsEvent(t, pool)
	if firstEvent.aggregateID != professorID.String() {
		t.Fatalf("aggregate id do evento = %q; esperava %q", firstEvent.aggregateID, professorID)
	}
	firstData := decodePublicationsData(t, firstEvent)
	assertPublicationsMatchEvent(t, firstData.Publications, rows)

	firstIDs := make(map[uuid.UUID]struct{}, len(rows))
	for _, row := range rows {
		firstIDs[row.ID] = struct{}{}
	}

	// Re-scrape com uma lista menor substitui tudo: sem duplicatas e sem
	// manter as linhas antigas.
	secondContent := json.RawMessage(`{
		"research_areas": [],
		"publications": [
			{
				"category": "Livros publicados/organizados ou edições",
				"title": "Livro B",
				"details": "BIM, SÍLVIA (Org.). 1. ed. Curitiba: , 2022. 64p",
				"text": "BIM, SÍLVIA (Org.) . Livro B. 1. ed. Curitiba: , 2022. 64p",
				"year": "2022"
			}
		]
	}`)
	if err := store.SaveCurriculum(context.Background(), professorID, secondContent); err != nil {
		t.Fatalf("SaveCurriculum (re-scrape): %v", err)
	}

	rows = loadPersistedPublications(t, pool, professorID)
	if len(rows) != 1 {
		t.Fatalf("publicações após re-scrape = %d; esperava 1 (replace sem duplicatas)", len(rows))
	}
	if _, old := firstIDs[rows[0].ID]; old {
		t.Fatalf("publicação reutilizou o ID antigo %s; replace deveria gerar novos IDs", rows[0].ID)
	}
	secondData := decodePublicationsData(t, latestPublicationsEvent(t, pool))
	assertPublicationsMatchEvent(t, secondData.Publications, rows)

	// Currículo sem publicações zera as linhas do professor (e publica a
	// lista vazia para o tradutor do grafo apagar os nós antigos).
	if err := store.SaveCurriculum(context.Background(), professorID, json.RawMessage(`{"research_areas":[]}`)); err != nil {
		t.Fatalf("SaveCurriculum (sem publicações): %v", err)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM lattes.professor_publication WHERE professor_id = $1`, professorID); got != 0 {
		t.Fatalf("publicações após currículo vazio = %d; esperava 0", got)
	}
	emptyData := decodePublicationsData(t, latestPublicationsEvent(t, pool))
	if len(emptyData.Publications) != 0 {
		t.Fatalf("publicações no evento vazio = %d; esperava 0", len(emptyData.Publications))
	}
}

func TestPostgresSaveCurriculumFiltersNonGraphPublicationsFromOutbox(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := newLattesTestStore(pool)
	professorID := uuid.Must(uuid.NewV7())

	content := json.RawMessage(`{
		"research_areas": [],
		"publications": [
			{
				"category": "Artigos completos publicados em periódicos",
				"title": "Artigo elegível",
				"details": "AUTORA, ANA. Revista A, v. 1, p. 1-10, 2019.",
				"text": "AUTORA, ANA . Artigo elegível. Revista A, v. 1, p. 1-10, 2019.",
				"year": "2019"
			},
			{
				"category": "Resumos expandidos publicados em anais de congressos",
				"title": "Resumo inelegível",
				"details": "AUTORA, ANA. Anais, 2020.",
				"text": "AUTORA, ANA . Resumo inelegível. Anais, 2020.",
				"year": "2020"
			}
		]
	}`)
	if err := store.SaveCurriculum(context.Background(), professorID, content); err != nil {
		t.Fatalf("SaveCurriculum: %v", err)
	}

	// O banco mantém todas as categorias; o outbox só carrega as elegíveis.
	rows := loadPersistedPublications(t, pool, professorID)
	if len(rows) != 2 {
		t.Fatalf("publicações persistidas = %d; esperava 2", len(rows))
	}
	data := decodePublicationsData(t, latestPublicationsEvent(t, pool))
	if len(data.Publications) != 1 {
		t.Fatalf("publicações no evento = %d; esperava 1 (só a elegível)", len(data.Publications))
	}
	if data.Publications[0].Category != "Artigos completos publicados em periódicos" ||
		data.Publications[0].Title != "Artigo elegível" {
		t.Fatalf("publicação do evento inesperada: %+v", data.Publications[0])
	}
}

func TestPostgresSaveCurriculumPublicationsFailureRollsBack(t *testing.T) {
	pool := testPool(t)
	truncateLattes(t, pool)

	store := newLattesTestStore(pool)
	store.publish = func(ctx context.Context, tx pgx.Tx, event graph_events.Event) error {
		if event.EventType == graph_events.ProfessorPublicationsUpserted {
			return errors.New("falha simulada na publicação das publicações")
		}
		return insertOutboxEvent(ctx, tx, event)
	}

	professorID := uuid.Must(uuid.NewV7())
	content := json.RawMessage(`{
		"research_areas": [
			{"large_area": "Engenharias", "area": "Engenharia Elétrica"}
		],
		"publications": [
			{
				"category": "Artigos completos publicados em periódicos",
				"title": "Artigo A",
				"details": "AUTORA, ANA. Revista A, 2019.",
				"text": "AUTORA, ANA . Artigo A. Revista A, 2019.",
				"year": "2019"
			}
		]
	}`)
	if err := store.SaveCurriculum(context.Background(), professorID, content); err == nil {
		t.Fatal("SaveCurriculum deveria falhar quando a publicação do evento de publicações falha")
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

type storedPublication struct {
	ID       uuid.UUID
	Position int
	Category string
	Title    string
	Details  string
	Year     *int
	DOI      *string
}

func loadPersistedPublications(t *testing.T, pool *pgxpool.Pool, professorID uuid.UUID) []storedPublication {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT id, position, category, title, details, year, doi
		  FROM lattes.professor_publication
		 WHERE professor_id = $1
		 ORDER BY position`, professorID)
	if err != nil {
		t.Fatalf("listar publicações persistidas: %v", err)
	}
	defer rows.Close()

	publications := make([]storedPublication, 0)
	for rows.Next() {
		var (
			publication storedPublication
			year        sql.NullInt64
			doi         sql.NullString
		)
		if err := rows.Scan(
			&publication.ID, &publication.Position, &publication.Category,
			&publication.Title, &publication.Details, &year, &doi,
		); err != nil {
			t.Fatalf("scan publicação persistida: %v", err)
		}
		if year.Valid {
			value := int(year.Int64)
			publication.Year = &value
		}
		if doi.Valid {
			value := doi.String
			publication.DOI = &value
		}
		publications = append(publications, publication)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterar publicações persistidas: %v", err)
	}
	return publications
}

func latestPublicationsEvent(t *testing.T, pool *pgxpool.Pool) storedOutboxEvent {
	t.Helper()
	events := loadOutboxEvents(t, pool)
	for index := len(events) - 1; index >= 0; index-- {
		if events[index].eventType == string(graph_events.ProfessorPublicationsUpserted) {
			return events[index]
		}
	}
	t.Fatal("nenhum ProfessorPublicationsUpserted no outbox")
	return storedOutboxEvent{}
}

func decodePublicationsData(t *testing.T, event storedOutboxEvent) graph_events.ProfessorPublicationsData {
	t.Helper()
	if event.aggregateType != string(graph_events.AggregateProfessorPublication) {
		t.Fatalf("aggregate type do evento = %q; esperava %q",
			event.aggregateType, graph_events.AggregateProfessorPublication)
	}
	envelope := decodeEnvelope(t, event.payload)
	if envelope.Aggregate.Type != graph_events.AggregateProfessorPublication {
		t.Fatalf("aggregate do envelope = %q; esperava %q",
			envelope.Aggregate.Type, graph_events.AggregateProfessorPublication)
	}
	return decodeData[graph_events.ProfessorPublicationsData](t, envelope)
}

func assertPublicationsMatchEvent(
	t *testing.T,
	actual []graph_events.ProfessorPublicationData,
	persisted []storedPublication,
) {
	t.Helper()
	if len(actual) != len(persisted) {
		t.Fatalf("publicações no evento = %d; persistidas = %d", len(actual), len(persisted))
	}
	for index, publication := range actual {
		row := persisted[index]
		if publication.ID != row.ID || publication.Position != row.Position ||
			publication.Category != row.Category || publication.Title != row.Title ||
			publication.Details != row.Details {
			t.Fatalf("publicação %d do evento diverge da persistida: evento=%+v persistida=%+v",
				index, publication, row)
		}
		if !sameOptionalInt(publication.Year, row.Year) || !sameOptionalString(publication.DOI, row.DOI) {
			t.Fatalf("ano/doi da publicação %d divergem: evento=%v/%v persistida=%v/%v",
				index, publication.Year, publication.DOI, row.Year, row.DOI)
		}
	}
}

func sameOptionalInt(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func sameOptionalString(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
