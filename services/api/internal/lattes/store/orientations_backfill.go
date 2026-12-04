package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// OrientationBackfillStats resume o backfill das orientações dos currículos já
// persistidos. Curricula é o número de professores percorridos (a tabela
// professor_lattes_curriculum tem uma linha por professor).
type OrientationBackfillStats struct {
	Curricula    int
	Orientations int
}

// BackfillOrientations percorre os currículos já gravados em
// lattes.professor_lattes_curriculum, extrai as orientações com o mesmo parser
// do SaveCurriculum (parseCurriculumOrientations, com type/status em EN) e
// substitui as linhas de lattes.professor_orientation por professor
// (replaceOrientations).
//
// A rotina não publica no outbox: orientações ainda não têm evento de grafo.
// Por isso a re-execução é idempotente: o replace mantém a mesma contagem.
func (s *Postgres) BackfillOrientations(ctx context.Context) (OrientationBackfillStats, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT professor_id, content
		  FROM lattes.professor_lattes_curriculum
		 ORDER BY professor_id, id`)
	if err != nil {
		return OrientationBackfillStats{}, fmt.Errorf("lattes: consultar currículos para backfill de orientações: %w", err)
	}
	defer rows.Close()

	type backfillOrientationCurriculum struct {
		professorID  uuid.UUID
		orientations []curriculumOrientation
	}
	curricula := make([]backfillOrientationCurriculum, 0)
	for rows.Next() {
		var (
			curriculum backfillOrientationCurriculum
			content    json.RawMessage
		)
		if err := rows.Scan(&curriculum.professorID, &content); err != nil {
			return OrientationBackfillStats{}, fmt.Errorf("lattes: ler currículo para backfill de orientações: %w", err)
		}
		orientations, err := parseCurriculumOrientations(content)
		if err != nil {
			return OrientationBackfillStats{}, fmt.Errorf(
				"lattes: backfill de orientações do professor %s: %w",
				curriculum.professorID, err,
			)
		}
		curriculum.orientations = orientations
		curricula = append(curricula, curriculum)
	}
	if err := rows.Err(); err != nil {
		return OrientationBackfillStats{}, fmt.Errorf("lattes: iterar currículos para backfill de orientações: %w", err)
	}

	stats := OrientationBackfillStats{Curricula: len(curricula)}
	if len(curricula) == 0 {
		return stats, nil
	}

	newID := s.newID
	if newID == nil {
		newID = func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return OrientationBackfillStats{}, fmt.Errorf("lattes: begin orientações backfill transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, curriculum := range curricula {
		if err := replaceOrientations(ctx, tx, curriculum.professorID, curriculum.orientations, newID); err != nil {
			return OrientationBackfillStats{}, fmt.Errorf(
				"lattes: backfill de orientações do professor %s: %w",
				curriculum.professorID, err,
			)
		}
		stats.Orientations += len(curriculum.orientations)
	}

	if err := tx.Commit(ctx); err != nil {
		return OrientationBackfillStats{}, fmt.Errorf("lattes: commit orientações backfill transaction: %w", err)
	}
	return stats, nil
}
