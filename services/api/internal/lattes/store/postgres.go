package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graph_events"
	"br.edu.utfpr.bussola/api/internal/lattes/domain"
)

type Postgres struct {
	pool    *pgxpool.Pool
	newID   func() uuid.UUID
	publish eventPublisher
}

func NewPostgres(pool *pgxpool.Pool, newID func() uuid.UUID) *Postgres {
	if newID == nil {
		newID = func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	}
	return &Postgres{pool: pool, newID: newID, publish: insertOutboxEvent}
}

// SaveIdentity persiste a identidade resolvida (upsert por professor) e
// enfileira o currículo na mesma transação, via lattes.outbox. Chamado pelo
// consumer da fila após o scraping; idempotente.
func (s *Postgres) SaveIdentity(ctx context.Context, identity domain.Identity) error {
	if err := identity.Validate(); err != nil {
		return fmt.Errorf("lattes: identidade inválida: %w", err)
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("lattes: begin identity transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO lattes.professor_lattes_identity
			(id, professor_id, lattes_10_id, lattes_16_id, lattes_url, created_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (professor_id) DO UPDATE
		   SET lattes_10_id = EXCLUDED.lattes_10_id,
		       lattes_16_id = EXCLUDED.lattes_16_id,
		       lattes_url = EXCLUDED.lattes_url,
		       updated_at = now()`,
		s.newID(), identity.ProfessorID, identity.LattesID10, identity.LattesID16, identity.LattesURL,
	)
	if err != nil {
		return fmt.Errorf("lattes: save identity: %w", err)
	}

	// O Conduit publica a linha no exchange `cdc` (routing key
	// bussola.lattes.lattes_curriculum_request) e o consumer busca o currículo.
	if err := insertSearchRequest(
		ctx, tx, lattesOutboxTable,
		s.newID(),
		domain.OutboxAggregateCurriculumRequest,
		identity.ProfessorID.String(),
		domain.OutboxTypeCurriculumRequested,
		identity.CurriculumRequest(),
	); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("lattes: commit identity transaction: %w", err)
	}
	return nil
}

// EnqueueIdentityRequest registra um pedido manual de identidade no
// registry.outbox (mesmo caminho do fluxo automático do CreateProfessor).
func (s *Postgres) EnqueueIdentityRequest(ctx context.Context, request domain.IdentityRequest) (uuid.UUID, error) {
	if err := request.Validate(); err != nil {
		return uuid.Nil, err
	}
	id := s.newID()
	if err := insertSearchRequest(
		ctx, s.pool, registryOutboxTable,
		id,
		domain.OutboxAggregateIdentityRequest,
		request.ProfessorID.String(),
		domain.OutboxTypeIdentityRequested,
		request,
	); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// EnqueueCurriculumRequest registra um pedido manual de currículo no
// lattes.outbox (mesmo caminho do fluxo automático do SaveIdentity).
func (s *Postgres) EnqueueCurriculumRequest(ctx context.Context, request domain.CurriculumRequest) (uuid.UUID, error) {
	if err := request.Validate(); err != nil {
		return uuid.Nil, err
	}
	id := s.newID()
	if err := insertSearchRequest(
		ctx, s.pool, lattesOutboxTable,
		id,
		domain.OutboxAggregateCurriculumRequest,
		request.ProfessorID.String(),
		domain.OutboxTypeCurriculumRequested,
		request,
	); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

const (
	lattesOutboxTable   = "lattes.outbox"
	registryOutboxTable = "registry.outbox"
)

type commander interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// insertSearchRequest grava um pedido de busca (comando, não evento de grafo)
// no outbox indicado. O payload é o JSON do pedido; o Conduit publica a linha
// no RabbitMQ e o consumer do Lattes a consome.
func insertSearchRequest(
	ctx context.Context,
	db commander,
	table string,
	id uuid.UUID,
	aggregateType, aggregateID, eventType string,
	payload any,
) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("lattes: marshal search request: %w", err)
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO `+table+` (id, aggregate_type, aggregate_id, type, payload)
		VALUES ($1, $2, $3, $4, $5)`,
		id, aggregateType, aggregateID, eventType, raw,
	); err != nil {
		return fmt.Errorf("lattes: enqueue search request: %w", err)
	}
	return nil
}

// SaveCurriculum persiste o currículo completo e publica os eventos de
// grafo na mesma transação. Chamado pelo consumer da fila; idempotente.
func (s *Postgres) SaveCurriculum(ctx context.Context, professorID uuid.UUID, content json.RawMessage) error {
	areas, err := parseCurriculumAreas(content)
	if err != nil {
		return fmt.Errorf("lattes: %w", err)
	}
	publications, err := parseCurriculumPublications(content)
	if err != nil {
		return fmt.Errorf("lattes: %w", err)
	}
	orientations, err := parseCurriculumOrientations(content)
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

	persistedPublications, err := replacePublications(ctx, tx, professorID, publications, s.newID)
	if err != nil {
		return fmt.Errorf("lattes: atualizar publicações do professor: %w", err)
	}

	if err := replaceOrientations(ctx, tx, professorID, orientations, s.newID); err != nil {
		return fmt.Errorf("lattes: atualizar orientações do professor: %w", err)
	}

	occurredAt := eventTime(curriculumCreatedAt, curriculumUpdatedAt)
	areasData := knowledgeAreaData(persistedAreas)

	// Réplica no registry (fila bussola.registry.lattes.knowledge_area): um
	// KnowledgeAreaUpserted por nó, na mesma transação. O consumer faz upsert
	// por id e tolera pais fora de ordem, então republicar nós já existentes
	// é seguro e ainda cura réplicas que perderam eventos anteriores.
	for _, area := range areasData {
		area.UpdatedAt = &occurredAt
		kaEvent, err := graph_events.NewKnowledgeAreaEvent(
			graph_events.KnowledgeAreaUpserted, area, occurredAt,
		)
		if err != nil {
			return fmt.Errorf("lattes: create knowledge area event: %w", err)
		}
		if err := s.publishEvent(ctx, tx, kaEvent); err != nil {
			return err
		}
	}

	event, err := graph_events.NewProfessorLattesCurriculumEvent(
		graph_events.ProfessorLattesCurriculumUpserted,
		graph_events.ProfessorLattesCurriculumData{
			ProfessorID:  professorID,
			CurriculumID: curriculumID,
			Areas:        areasData,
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

	// Um único evento por professor com a lista completa (inclusive vazia):
	// o tradutor do grafo precisa da lista para apagar os nós antigos no
	// replace. Só as categorias bibliográficas elegíveis vão para o grafo;
	// o restante continua persistido em lattes.professor_publication.
	publicationsEvent, err := graph_events.NewProfessorPublicationsEvent(
		graph_events.ProfessorPublicationsUpserted,
		graph_events.ProfessorPublicationsData{
			ProfessorID:  professorID,
			Publications: graph_events.FilterGraphPublications(persistedPublications),
			UpdatedAt:    occurredAt,
		},
		occurredAt,
	)
	if err != nil {
		return fmt.Errorf("lattes: create publications event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, publicationsEvent); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("lattes: commit curriculum transaction: %w", err)
	}
	return nil
}
