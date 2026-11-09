package graphwriter

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

const (
	// retryBaseBackoff é o intervalo antes da segunda tentativa. A cada falha
	// o intervalo dobra até retryMaxBackoff.
	retryBaseBackoff = 30 * time.Second
	retryMaxBackoff  = time.Hour

	// maxErrorMessage limita o texto gravado em graph_event_errors.
	maxErrorMessage = 4000
)

// ErrEventNotClaimed indica que o evento saiu do estado reservado (outra
// instância fez claim após o lease expirar ou ele já foi concluído).
var ErrEventNotClaimed = errors.New("graph-writer: evento não está mais reservado")

// Store é o adapter Postgres da tabela graph_events. Todas as operações de
// claim/marcação usam transações curtas para não manter locks durante a
// escrita no Fuseki.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore cria o adapter.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Claim reserva até batchSize eventos em uma transação curta.
//
// São elegíveis:
//   - status pending;
//   - status processing com lease expirado (instância anterior morreu);
//   - status failed com retry_count abaixo de maxAttempts e backoff vencido.
//
// O SELECT usa FOR UPDATE SKIP LOCKED, portanto instâncias concorrentes nunca
// reservam a mesma linha. O UPDATE e a leitura do lote acontecem na mesma
// transação, e o lock só é liberado no commit.
//
// A ordenação por occurred_at, id preserva a ordem dos eventos de um mesmo
// aggregate_id: como o worker processa o lote sequencialmente, um evento mais
// novo do mesmo agregado nunca é aplicado antes do mais antigo. A partição
// explícita por aggregate_id (um worker por partição) fica como evolução
// opcional para múltiplas instâncias do serviço.
func (s *Store) Claim(
	ctx context.Context,
	batchSize int,
	lease time.Duration,
	maxAttempts int,
) ([]graph_events.Event, error) {
	if batchSize < 1 {
		return nil, errors.New("graph-writer: batch size deve ser maior ou igual a 1")
	}
	leaseSeconds := leaseSeconds(lease)

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("graph-writer: iniciar claim: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		WITH claimed AS (
			SELECT id
			  FROM graph_events
			 WHERE status = 'pending'
			    OR (status = 'processing' AND (lease_until IS NULL OR lease_until < now()))
			    OR (status = 'failed' AND retry_count < $3 AND (lease_until IS NULL OR lease_until < now()))
			 ORDER BY occurred_at, id
			 LIMIT $1
			 FOR UPDATE SKIP LOCKED
		)
		UPDATE graph_events AS e
		   SET status = 'processing',
		       lease_until = now() + ($2 * interval '1 second'),
		       updated_at = now()
		  FROM claimed
		 WHERE e.id = claimed.id
		RETURNING e.id, e.event_type, e.payload, e.occurred_at`,
		batchSize, leaseSeconds, maxAttempts,
	)
	if err != nil {
		return nil, fmt.Errorf("graph-writer: claim graph_events: %w", err)
	}
	defer rows.Close()

	events := make([]graph_events.Event, 0, batchSize)
	for rows.Next() {
		var (
			event      graph_events.Event
			eventType  string
			payload    []byte
			occurredAt time.Time
		)
		if err := rows.Scan(&event.ID, &eventType, &payload, &occurredAt); err != nil {
			return nil, fmt.Errorf("graph-writer: ler graph_event: %w", err)
		}
		event.EventType = graph_events.EventType(eventType)
		event.Payload = payload
		event.OccurredAt = occurredAt
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("graph-writer: iterar graph_events: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("graph-writer: commit claim: %w", err)
	}

	// O UPDATE não garante a ordem do RETURNING; reordena para os logs e para
	// o processamento seguirem occurred_at, id.
	sort.Slice(events, func(i, j int) bool {
		if events[i].OccurredAt.Equal(events[j].OccurredAt) {
			return bytes.Compare(events[i].ID[:], events[j].ID[:]) < 0
		}
		return events[i].OccurredAt.Before(events[j].OccurredAt)
	})
	return events, nil
}

// MarkDone conclui um evento reservado. Se a linha já não estiver em
// processing, devolve ErrEventNotClaimed em vez de sobrescrever outro worker.
func (s *Store) MarkDone(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE graph_events
		   SET status = 'done',
		       lease_until = NULL,
		       updated_at = now()
		 WHERE id = $1
		   AND status = 'processing'`, id)
	if err != nil {
		return fmt.Errorf("graph-writer: marcar evento %s como done: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrEventNotClaimed
	}
	return nil
}

// MarkFailed incrementa retry_count, grava o erro em graph_event_errors e
// agenda a próxima tentativa com backoff exponencial.
//
// Quando retry_count atinge maxAttempts, o evento permanece failed com
// lease_until nulo: o Claim não o seleciona mais e ele fica retido para DLQ
// manual. O update do evento e o registro do erro são atômicos.
func (s *Store) MarkFailed(
	ctx context.Context,
	id uuid.UUID,
	cause error,
	maxAttempts int,
) (int, error) {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	message := errorMessage(cause)

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, fmt.Errorf("graph-writer: iniciar falha do evento %s: %w", id, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var retryCount int
	err = tx.QueryRow(ctx, `
		UPDATE graph_events
		   SET status = 'failed',
		       retry_count = retry_count + 1,
		       updated_at = now()
		 WHERE id = $1
		   AND status = 'processing'
		RETURNING retry_count`, id).Scan(&retryCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrEventNotClaimed
	}
	if err != nil {
		return 0, fmt.Errorf("graph-writer: marcar evento %s como failed: %w", id, err)
	}

	if retryCount >= maxAttempts {
		_, err = tx.Exec(ctx, `
			UPDATE graph_events
			   SET lease_until = NULL,
			       updated_at = now()
			 WHERE id = $1`, id)
	} else {
		backoff := retryBackoff(retryCount)
		_, err = tx.Exec(ctx, `
			UPDATE graph_events
			   SET lease_until = now() + ($2 * interval '1 second'),
			       updated_at = now()
			 WHERE id = $1`, id, leaseSeconds(backoff))
	}
	if err != nil {
		return 0, fmt.Errorf("graph-writer: agendar retry do evento %s: %w", id, err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO graph_event_errors (graph_event_id, error)
		VALUES ($1, $2)`, id, message); err != nil {
		return 0, fmt.Errorf("graph-writer: registrar erro do evento %s: %w", id, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("graph-writer: commit falha do evento %s: %w", id, err)
	}
	return retryCount, nil
}

// Stats devolve contadores operacionais e o lag do evento mais antigo ainda
// não concluído (now() - occurred_at).
type Stats struct {
	Pending    int64
	Processing int64
	Failed     int64
	Lag        time.Duration
}

// Stats consulta o estado atual da tabela. É usado pelo /healthz e /metrics.
func (s *Store) Stats(ctx context.Context) (Stats, error) {
	var (
		stats   Stats
		lagSecs float64
	)
	err := s.pool.QueryRow(ctx, `
		SELECT
		    count(*) FILTER (WHERE status = 'pending'),
		    count(*) FILTER (WHERE status = 'processing'),
		    count(*) FILTER (WHERE status = 'failed'),
		    COALESCE(
		        EXTRACT(EPOCH FROM (
		            now() - min(occurred_at) FILTER (
		                WHERE status IN ('pending', 'processing', 'failed')
		            )
		        )),
		        0
		    )::float8
		  FROM graph_events`).Scan(
		&stats.Pending, &stats.Processing, &stats.Failed, &lagSecs,
	)
	if err != nil {
		return Stats{}, fmt.Errorf("graph-writer: consultar estatísticas: %w", err)
	}
	if lagSecs > 0 {
		stats.Lag = time.Duration(lagSecs * float64(time.Second))
	}
	return stats, nil
}

// Ping confirma que o Postgres responde.
func (s *Store) Ping(ctx context.Context) error {
	if err := s.pool.Ping(ctx); err != nil {
		return fmt.Errorf("graph-writer: ping postgres: %w", err)
	}
	return nil
}

// retryBackoff calcula o intervalo antes da tentativa seguinte. attempt é o
// retry_count já incrementado (1 na primeira falha).
func retryBackoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	shift := attempt - 1
	if shift > 20 {
		shift = 20
	}
	backoff := retryBaseBackoff * time.Duration(1<<shift)
	if backoff <= 0 || backoff > retryMaxBackoff {
		return retryMaxBackoff
	}
	return backoff
}

// leaseSeconds converte uma duração para o número inteiro de segundos usado
// nas expressões interval do Postgres.
func leaseSeconds(d time.Duration) int {
	seconds := int(math.Ceil(d.Seconds()))
	if seconds < 1 {
		return 1
	}
	return seconds
}

func errorMessage(cause error) string {
	if cause == nil {
		return "erro desconhecido"
	}
	message := strings.TrimSpace(cause.Error())
	if message == "" {
		message = "erro desconhecido"
	}
	if len(message) > maxErrorMessage {
		message = message[:maxErrorMessage]
	}
	return message
}
