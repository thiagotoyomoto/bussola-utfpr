// Package postgres dá ao módulo search o único acesso de leitura que ele tem
// ao Postgres: a resolução do filtro publication.title em professores
// ranqueados por BM25 (pg_textsearch). O restante da busca continua
// exclusivamente no grafo.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

const (
	defaultTimeout    = 3 * time.Second
	defaultMaxMatches = 200

	// O índice criado pela migração 0009 do módulo lattes. Consultas via
	// pgx são preparadas (extended protocol), por isso o índice é nomeado
	// explicitamente em to_bm25query; o nome é qualificado pelo schema
	// porque o search_path da API não inclui `lattes`.
	publicationTitleIndex = "lattes.professor_publication_title_bm25_idx"
)

// publicationTitleQuery devolve, por professor, o melhor score BM25 entre
// suas publicações. O score é negativo (menor = mais relevante), então
// ORDER BY score ASC coloca os mais relevantes primeiro. rank() sobre o score
// mantém empates no mesmo rank, deixando o desempate por nome para o grafo.
// O limite trunca pelos mais relevantes e evita um VALUES gigante no SPARQL.
const publicationTitleQuery = `
WITH matches AS (
    SELECT professor_id,
           MIN(title <@> to_bm25query($1, '` + publicationTitleIndex + `')) AS score
      FROM lattes.professor_publication
     WHERE title <@> to_bm25query($1, '` + publicationTitleIndex + `') < 0
     GROUP BY professor_id
),
ranked AS (
    SELECT professor_id,
           score,
           rank() OVER (ORDER BY score) AS relevance_rank
      FROM matches
)
SELECT professor_id, score, relevance_rank
  FROM ranked
 ORDER BY score, professor_id
 LIMIT $2
`

// Config define o timeout da consulta e o máximo de professores devolvidos.
type Config struct {
	Timeout    time.Duration
	MaxMatches int
}

// PublicationTitleStore resolve títulos de publicação em professores
// ordenados por relevância BM25.
type PublicationTitleStore struct {
	pool       *pgxpool.Pool
	timeout    time.Duration
	maxMatches int
}

var _ domain.PublicationTitleStore = (*PublicationTitleStore)(nil)

func NewPublicationTitleStore(pool *pgxpool.Pool, cfg Config) (*PublicationTitleStore, error) {
	if pool == nil {
		return nil, errors.New("search/postgres: pool obrigatório")
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	maxMatches := cfg.MaxMatches
	if maxMatches < 1 {
		maxMatches = defaultMaxMatches
	}

	return &PublicationTitleStore{
		pool:       pool,
		timeout:    timeout,
		maxMatches: maxMatches,
	}, nil
}

// MatchProfessors busca o texto no índice BM25 de
// lattes.professor_publication(title) e devolve os professores com match,
// ordenados por relevância e limitados por MaxMatches. Texto vazio (após
// trim) não filtra e devolve nil.
func (s *PublicationTitleStore) MatchProfessors(ctx context.Context, title string) ([]domain.PublicationTitleMatch, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, nil
	}

	queryCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	rows, err := s.pool.Query(queryCtx, publicationTitleQuery, title, s.maxMatches)
	if err != nil {
		return nil, storeError(queryCtx, err)
	}
	defer rows.Close()

	matches := make([]domain.PublicationTitleMatch, 0, s.maxMatches)
	for rows.Next() {
		var (
			match domain.PublicationTitleMatch
			rank  int64
		)
		if err := rows.Scan(&match.ProfessorID, &match.Score, &rank); err != nil {
			return nil, storeError(queryCtx, err)
		}
		match.Rank = int(rank)
		matches = append(matches, match)
	}
	if err := rows.Err(); err != nil {
		return nil, storeError(queryCtx, err)
	}

	return matches, nil
}

// storeError segue o padrão do módulo: timeout/cancelamento viram
// domain.ErrTimeout (504) e qualquer outra falha do Postgres vira
// domain.ErrUnavailable (503), sem expor detalhes ao cliente.
func storeError(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("%w: consulta BM25: %v", domain.ErrTimeout, ctxErr)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%w: consulta BM25: %v", domain.ErrTimeout, err)
	}
	return fmt.Errorf("%w: consulta BM25: %v", domain.ErrUnavailable, err)
}
