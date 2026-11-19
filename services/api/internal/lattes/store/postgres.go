// Package store implementa a persistência do módulo Lattes em Postgres.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graph_events"
	"br.edu.utfpr.bussola/api/internal/lattes/domain"
)

// Postgres implementa domain.Store sobre as tabelas lattes.lattes_request,
// lattes.professor_lattes_identity, lattes.professor_lattes_curriculum,
// lattes.lattes_knowledge_areas,
// lattes.professor_lattes_curriculum_knowledge_areas e lattes.outbox. Sem FKs
// para fora do schema `lattes`; professor_id é referência lógica, sem
// constraint. Eventos de domínio publicam somente em lattes.outbox.
type Postgres struct {
	pool      *pgxpool.Pool
	newID     func() uuid.UUID
	leaseTime time.Duration
	publish   eventPublisher
}

// NewPostgres cria o adapter. newID é injetável para testes determinísticos.
func NewPostgres(pool *pgxpool.Pool, newID func() uuid.UUID, leaseTime time.Duration) *Postgres {
	if newID == nil {
		newID = func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	}
	return &Postgres{pool: pool, newID: newID, leaseTime: leaseTime, publish: insertOutboxEvent}
}

// Enqueue grava uma requisição pendente e devolve o ID gerado.
func (s *Postgres) Enqueue(ctx context.Context, requestType domain.RequestType, payload any) (uuid.UUID, error) {
	requestID := s.newID()
	if err := insertRequest(ctx, s.pool, requestID, requestType, payload); err != nil {
		return uuid.Nil, err
	}
	return requestID, nil
}

// execer é implementado por *pgxpool.Pool e pgx.Tx.
type execer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// insertRequest grava uma requisição pendente. Aceita pool ou transação para
// que o enfileiramento do currículo possa acontecer na mesma transação da
// conclusão da identidade.
func insertRequest(
	ctx context.Context,
	db execer,
	requestID uuid.UUID,
	requestType domain.RequestType,
	payload any,
) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("lattes: marshal payload: %w", err)
	}

	_, err = db.Exec(ctx, `
		INSERT INTO lattes.lattes_request (id, type, payload, status, lease_until, created_at)
		VALUES ($1, $2, $3, $4, NULL, now())`,
		requestID, requestType, raw, domain.StatusPending,
	)
	if err != nil {
		return fmt.Errorf("lattes: enqueue request: %w", err)
	}
	return nil
}

// Claim reserva uma requisição pendente ou com lease expirado. A transação é
// curta: o lock é liberado antes do scraping.
func (s *Postgres) Claim(ctx context.Context) (*domain.Request, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("lattes: begin claim: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var request domain.Request
	err = tx.QueryRow(ctx, `
		SELECT id, type, payload, status, lease_until, created_at, updated_at
		  FROM lattes.lattes_request
		 WHERE status = $1
		    OR (status = $2 AND (lease_until IS NULL OR lease_until < now()))
		 ORDER BY created_at
		 LIMIT 1
		 FOR UPDATE SKIP LOCKED`,
		domain.StatusPending, domain.StatusProcessing,
	).Scan(
		&request.ID, &request.Type, &request.Payload, &request.Status,
		&request.LeaseUntil, &request.CreatedAt, &request.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNoPendingRequest
	}
	if err != nil {
		return nil, fmt.Errorf("lattes: claim request: %w", err)
	}

	leaseSeconds := int(math.Ceil(s.leaseTime.Seconds()))
	if leaseSeconds < 1 {
		leaseSeconds = 1
	}
	_, err = tx.Exec(ctx, `
		UPDATE lattes.lattes_request
		   SET status = $1,
		       lease_until = now() + ($2 * interval '1 second'),
		       updated_at = now()
		 WHERE id = $3`,
		domain.StatusProcessing, leaseSeconds, request.ID,
	)
	if err != nil {
		return nil, fmt.Errorf("lattes: mark request processing: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("lattes: commit claim: %w", err)
	}
	request.Status = domain.StatusProcessing
	return &request, nil
}

// CompleteIdentityAndEnqueueCurriculum grava a identidade, enfileira o
// currículo e conclui a requisição de identidade atomicamente. Se qualquer
// etapa falhar, nada é gravado: a identidade não fica sem o currículo
// correspondente na fila.
func (s *Postgres) CompleteIdentityAndEnqueueCurriculum(
	ctx context.Context,
	requestID uuid.UUID,
	identity domain.Identity,
) (uuid.UUID, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return uuid.Nil, fmt.Errorf("lattes: begin identity transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		identityCreatedAt time.Time
		identityUpdatedAt *time.Time
	)
	err = tx.QueryRow(ctx, `
		INSERT INTO lattes.professor_lattes_identity
			(id, professor_id, lattes_10_id, lattes_16_id, lattes_url, created_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (professor_id) DO UPDATE
		   SET lattes_10_id = EXCLUDED.lattes_10_id,
		       lattes_16_id = EXCLUDED.lattes_16_id,
		       lattes_url = EXCLUDED.lattes_url,
		       updated_at = now()
		RETURNING created_at, updated_at`,
		s.newID(), identity.ProfessorID, identity.LattesID10, identity.LattesID16, identity.LattesURL,
	).Scan(&identityCreatedAt, &identityUpdatedAt)
	if err != nil {
		return uuid.Nil, fmt.Errorf("lattes: save identity: %w", err)
	}

	occurredAt := eventTime(identityCreatedAt, identityUpdatedAt)
	event, err := graph_events.NewProfessorLattesIdentityEvent(
		graph_events.ProfessorLattesIdentityUpserted,
		graph_events.ProfessorLattesIdentityData{
			ProfessorID: identity.ProfessorID,
			LattesID10:  identity.LattesID10,
			LattesID16:  identity.LattesID16,
			LattesURL:   identity.LattesURL,
			UpdatedAt:   occurredAt,
		},
		occurredAt,
	)
	if err != nil {
		return uuid.Nil, fmt.Errorf("lattes: create identity event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return uuid.Nil, err
	}

	curriculumRequestID := s.newID()
	if err := insertRequest(
		ctx, tx, curriculumRequestID, domain.RequestCurriculum, identity.CurriculumRequest(),
	); err != nil {
		return uuid.Nil, err
	}

	if err := completeRequest(ctx, tx, requestID); err != nil {
		return uuid.Nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, fmt.Errorf("lattes: commit identity transaction: %w", err)
	}
	return curriculumRequestID, nil
}

// CompleteCurriculum grava o currículo extraído e conclui a requisição
// atomicamente.
func (s *Postgres) CompleteCurriculum(ctx context.Context, requestID uuid.UUID, professorID uuid.UUID, content json.RawMessage) error {
	areas, err := parseCurriculumAreas(content)
	if err != nil {
		return fmt.Errorf("lattes: %w", err)
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("lattes: begin curriculum transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		curriculumID        uuid.UUID
		curriculumCreatedAt time.Time
		curriculumUpdatedAt *time.Time
	)
	err = tx.QueryRow(ctx, `
		INSERT INTO lattes.professor_lattes_curriculum (id, professor_id, content, created_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (professor_id) DO UPDATE
		   SET content = EXCLUDED.content,
		       updated_at = now()
		RETURNING id, created_at, updated_at`,
		s.newID(), professorID, content,
	).Scan(&curriculumID, &curriculumCreatedAt, &curriculumUpdatedAt)
	if err != nil {
		return fmt.Errorf("lattes: save curriculum: %w", err)
	}

	persistedAreas, err := replaceKnowledgeAreas(ctx, tx, curriculumID, areas, s.newID)
	if err != nil {
		return fmt.Errorf("lattes: atualizar áreas do currículo: %w", err)
	}

	occurredAt := eventTime(curriculumCreatedAt, curriculumUpdatedAt)
	event, err := graph_events.NewProfessorLattesCurriculumEvent(
		graph_events.ProfessorLattesCurriculumUpserted,
		graph_events.ProfessorLattesCurriculumData{
			ProfessorID:  professorID,
			CurriculumID: curriculumID,
			Areas:        knowledgeAreaData(persistedAreas),
			UpdatedAt:    occurredAt,
		},
		occurredAt,
	)
	if err != nil {
		return fmt.Errorf("lattes: create curriculum event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return err
	}

	if err := completeRequest(ctx, tx, requestID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("lattes: commit curriculum transaction: %w", err)
	}
	return nil
}

// Fail marca a requisição como failed e anexa o erro ao payload.
func (s *Postgres) Fail(ctx context.Context, requestID uuid.UUID, cause string) error {
	if len(cause) > 2000 {
		cause = cause[:2000]
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE lattes.lattes_request
		   SET status = $1,
		       lease_until = NULL,
		       payload = payload || jsonb_build_object('error', $2::text, 'failed_at', now()),
		       updated_at = now()
		 WHERE id = $3`,
		domain.StatusFailed, cause, requestID,
	)
	if err != nil {
		return fmt.Errorf("lattes: fail request: %w", err)
	}
	return nil
}

func completeRequest(ctx context.Context, tx pgx.Tx, requestID uuid.UUID) error {
	tag, err := tx.Exec(ctx, `
		UPDATE lattes.lattes_request
		   SET status = $1,
		       lease_until = NULL,
		       updated_at = now()
		 WHERE id = $2
		   AND status = $3`,
		domain.StatusDone, requestID, domain.StatusProcessing,
	)
	if err != nil {
		return fmt.Errorf("lattes: complete request: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrRequestNotProcessing
	}
	return nil
}
