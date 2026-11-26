package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PublicationBackfillStats resume o backfill das publicações dos currículos já
// persistidos. Curricula é o número de professores percorridos (a tabela
// professor_lattes_curriculum tem uma linha por professor).
type PublicationBackfillStats struct {
	Curricula    int
	Publications int
}

type backfillCurriculum struct {
	professorID  uuid.UUID
	publications []curriculumPublication
}

// BackfillPublications percorre os currículos já gravados em
// lattes.professor_lattes_curriculum, extrai as publicações com o mesmo parser
// do SaveCurriculum (parseCurriculumPublications, inclusive o fallback
// title = texto da citação) e substitui as linhas de
// lattes.professor_publication por professor (replacePublications).
//
// A rotina não publica no outbox: o cmd/graph-writer a chama antes do backfill
// do grafo e republica os eventos lendo a tabela já normalizada. Por isso uma
// re-execução é idempotente: o replace mantém a mesma contagem de linhas e o
// tradutor aplica DELETE WHERE + INSERT por professor no grafo.
func (s *Postgres) BackfillPublications(ctx context.Context) (PublicationBackfillStats, error) {
	curricula, err := s.loadBackfillCurricula(ctx)
	if err != nil {
		return PublicationBackfillStats{}, err
	}

	stats := PublicationBackfillStats{Curricula: len(curricula)}
	if len(curricula) == 0 {
		return stats, nil
	}

	newID := s.newID
	if newID == nil {
		newID = func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return PublicationBackfillStats{}, fmt.Errorf("lattes: begin publicações backfill transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, curriculum := range curricula {
		if _, err := replacePublications(ctx, tx, curriculum.professorID, curriculum.publications, newID); err != nil {
			return PublicationBackfillStats{}, fmt.Errorf(
				"lattes: backfill de publicações do professor %s: %w",
				curriculum.professorID, err,
			)
		}
		stats.Publications += len(curriculum.publications)
	}

	if err := tx.Commit(ctx); err != nil {
		return PublicationBackfillStats{}, fmt.Errorf("lattes: commit publicações backfill transaction: %w", err)
	}
	return stats, nil
}

// loadBackfillCurricula lê e normaliza todos os currículos fora da transação:
// um JSON inválido aborta o backfill antes de qualquer escrita.
func (s *Postgres) loadBackfillCurricula(ctx context.Context) ([]backfillCurriculum, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT professor_id, content
		  FROM lattes.professor_lattes_curriculum
		 ORDER BY professor_id, id`)
	if err != nil {
		return nil, fmt.Errorf("lattes: consultar currículos para backfill: %w", err)
	}
	defer rows.Close()

	curricula := make([]backfillCurriculum, 0)
	for rows.Next() {
		var (
			curriculum backfillCurriculum
			content    json.RawMessage
		)
		if err := rows.Scan(&curriculum.professorID, &content); err != nil {
			return nil, fmt.Errorf("lattes: ler currículo para backfill: %w", err)
		}
		publications, err := parseCurriculumPublications(content)
		if err != nil {
			return nil, fmt.Errorf(
				"lattes: backfill de publicações do professor %s: %w",
				curriculum.professorID, err,
			)
		}
		curriculum.publications = publications
		curricula = append(curricula, curriculum)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("lattes: iterar currículos para backfill: %w", err)
	}
	return curricula, nil
}
