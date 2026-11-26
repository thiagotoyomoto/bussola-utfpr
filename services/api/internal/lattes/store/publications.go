package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

// publicationRecord reflete a forma emitida pelo parser do currículo na chave
// `publications` do JSONB (`category`, `title`, `details`, `text`, `year`,
// `doi`). O ano chega como texto e pode estar ausente.
type publicationRecord struct {
	Category string `json:"category"`
	Title    string `json:"title"`
	Details  string `json:"details"`
	Text     string `json:"text"`
	Year     string `json:"year"`
	DOI      string `json:"doi"`
}

type publicationsContent struct {
	Publications []publicationRecord `json:"publications"`
}

// curriculumPublication é a publicação já normalizada para persistência.
type curriculumPublication struct {
	Category string
	Title    string
	Details  string
	Year     *int
	DOI      *string
}

// parseCurriculumPublications lê as publicações do JSONB do currículo e as
// normaliza para a tabela lattes.professor_publication.
//
// O parser usa o fallback title = texto completo da citação, details = "".
// Como a coluna details tem CHECK (details <> ”), o fallback repete a citação
// em details: assim a publicação não é descartada nem viola a constraint.
// Registros sem categoria ou sem título/citação não são persistidos, pois as
// duas colunas são obrigatórias e não há valor semântico seguro para preencher.
func parseCurriculumPublications(content json.RawMessage) ([]curriculumPublication, error) {
	var parsed publicationsContent
	if err := json.Unmarshal(content, &parsed); err != nil {
		return nil, fmt.Errorf("interpretar publicações do currículo: %w", err)
	}

	publications := make([]curriculumPublication, 0, len(parsed.Publications))
	for _, record := range parsed.Publications {
		publication, ok := normalizePublication(record)
		if !ok {
			continue
		}
		publications = append(publications, publication)
	}
	return publications, nil
}

func normalizePublication(record publicationRecord) (curriculumPublication, bool) {
	category := strings.TrimSpace(record.Category)
	citation := strings.TrimSpace(record.Text)

	title := strings.TrimSpace(record.Title)
	if title == "" {
		title = citation
	}
	if category == "" || title == "" {
		return curriculumPublication{}, false
	}

	details := strings.TrimSpace(record.Details)
	if details == "" {
		// Fallback do parser (título não separável da citação): o texto
		// completo vira title e details, mantendo a citação e respeitando
		// CHECK (details <> '').
		details = citation
		if details == "" {
			details = title
		}
	}

	return curriculumPublication{
		Category: category,
		Title:    title,
		Details:  details,
		Year:     parsePublicationYear(record.Year),
		DOI:      optionalPublicationDOI(record.DOI),
	}, true
}

// parsePublicationYear aceita apenas anos dentro da faixa da constraint da
// tabela; valores ausentes ou fora da faixa viram NULL.
func parsePublicationYear(value string) *int {
	year, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || year < 1900 || year > 2100 {
		return nil
	}
	return &year
}

func optionalPublicationDOI(value string) *string {
	doi := strings.TrimSpace(value)
	if doi == "" {
		return nil
	}
	return &doi
}

// replacePublications espelha replaceKnowledgeAreas: apaga as publicações do
// professor e reinsere na ordem do scrape (position 0..n-1), na mesma
// transação. Retorna as linhas persistidas (com os IDs gerados) para o evento
// de grafo carregar a lista completa.
func replacePublications(
	ctx context.Context,
	tx pgx.Tx,
	professorID uuid.UUID,
	publications []curriculumPublication,
	newID func() uuid.UUID,
) ([]graph_events.ProfessorPublicationData, error) {
	if _, err := tx.Exec(ctx, `
		DELETE FROM lattes.professor_publication
		 WHERE professor_id = $1
	`, professorID); err != nil {
		return nil, fmt.Errorf("limpar publicações do professor: %w", err)
	}

	stored := make([]graph_events.ProfessorPublicationData, 0, len(publications))
	for position, publication := range publications {
		id := newID()
		if _, err := tx.Exec(ctx, `
			INSERT INTO lattes.professor_publication
				(id, professor_id, position, category, title, details, year, doi, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
		`, id, professorID, position, publication.Category, publication.Title,
			publication.Details, publication.Year, publication.DOI); err != nil {
			return nil, fmt.Errorf("gravar publicação %q (posição %d): %w",
				publication.Title, position, err)
		}

		stored = append(stored, graph_events.ProfessorPublicationData{
			ID:       id,
			Position: position,
			Category: publication.Category,
			Title:    publication.Title,
			Details:  publication.Details,
			Year:     publication.Year,
			DOI:      publication.DOI,
		})
	}
	return stored, nil
}
