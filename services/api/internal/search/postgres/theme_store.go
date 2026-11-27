package postgres

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

const (
	// Índice criado pela migração 0018 do módulo registry. Consultas via
	// pgx são preparadas (extended protocol), por isso o índice é nomeado
	// explicitamente em to_bm25query; o nome é qualificado pelo schema
	// porque o search_path da API não inclui `registry`.
	themeNameIndex = "registry.professor_tcc_themes_title_bm25_idx"
)

// themeNameQuery devolve, por professor, o melhor score BM25 entre seus
// temas e os IDs dos temas com match. Mesma semântica de
// publicationTitleQuery: score negativo (menor = mais relevante),
// rank() sobre o score para desempate por nome no grafo, limite pelos
// professores mais relevantes e IDs dos temas com match para filtrar o
// `themes[]` da resposta.
const themeNameQuery = `
WITH matches AS (
    SELECT professor_id,
           id AS theme_id,
           title <@> to_bm25query($1, '` + themeNameIndex + `') AS score
      FROM registry.professor_tcc_themes
     WHERE deleted_at IS NULL
       AND title <@> to_bm25query($1, '` + themeNameIndex + `') < 0
),
prof_scores AS (
    SELECT professor_id,
           MIN(score) AS professor_score
      FROM matches
     GROUP BY professor_id
),
ranked AS (
    SELECT professor_id,
           professor_score,
           rank() OVER (ORDER BY professor_score) AS relevance_rank
      FROM prof_scores
     ORDER BY professor_score, professor_id
     LIMIT $2
)
SELECT m.professor_id, m.theme_id, r.professor_score, r.relevance_rank
  FROM matches m
  JOIN ranked r ON r.professor_id = m.professor_id
 ORDER BY r.professor_score, r.professor_id, m.score, m.theme_id
`

// ThemeNameStore resolve nomes de temas de TCC em professores ordenados
// por relevância BM25.
type ThemeNameStore struct {
	pool       *pgxpool.Pool
	timeout    time.Duration
	maxMatches int
}

var _ domain.ThemeNameStore = (*ThemeNameStore)(nil)

// NewThemeNameStore usa o mesmo Config de PublicationTitleStore (Timeout e
// MaxMatches com os mesmos defaults).
func NewThemeNameStore(pool *pgxpool.Pool, cfg Config) (*ThemeNameStore, error) {
	// Reaproveita a validação do store de publicações para não duplicar
	// regras de pool/timeout/limite.
	publication, err := NewPublicationTitleStore(pool, cfg)
	if err != nil {
		return nil, err
	}
	return &ThemeNameStore{
		pool:       publication.pool,
		timeout:    publication.timeout,
		maxMatches: publication.maxMatches,
	}, nil
}

// MatchProfessors busca o texto no índice BM25 de
// registry.professor_tcc_themes(title) e devolve os professores com match,
// ordenados por relevância e limitados por MaxMatches. Texto vazio (após
// trim) não filtra e devolve nil.
func (s *ThemeNameStore) MatchProfessors(ctx context.Context, name string) ([]domain.ThemeNameMatch, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, nil
	}

	queryCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	rows, err := s.pool.Query(queryCtx, themeNameQuery, name, s.maxMatches)
	if err != nil {
		return nil, storeError(queryCtx, err)
	}
	defer rows.Close()

	byProfessor := make(map[uuid.UUID]int, s.maxMatches)
	matches := make([]domain.ThemeNameMatch, 0, s.maxMatches)
	for rows.Next() {
		var (
			professorID uuid.UUID
			themeID     uuid.UUID
			score       float64
			rank        int64
		)
		if err := rows.Scan(&professorID, &themeID, &score, &rank); err != nil {
			return nil, storeError(queryCtx, err)
		}
		index, ok := byProfessor[professorID]
		if !ok {
			matches = append(matches, domain.ThemeNameMatch{
				ProfessorID: professorID,
				Score:       score,
				Rank:        int(rank),
				ThemeIDs:    []uuid.UUID{themeID},
			})
			byProfessor[professorID] = len(matches) - 1
			continue
		}
		matches[index].ThemeIDs = append(matches[index].ThemeIDs, themeID)
	}
	if err := rows.Err(); err != nil {
		return nil, storeError(queryCtx, err)
	}

	return matches, nil
}
