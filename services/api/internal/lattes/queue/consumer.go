package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/rabbitmq/amqp091-go"

	"br.edu.utfpr.bussola/api/internal/lattes/domain"
)

const (
	DefaultIdentityQueue   = "bussola.lattes.search.identity"
	DefaultCurriculumQueue = "bussola.lattes.search.curriculum"

	DefaultPrefetch    = 1
	DefaultMaxAttempts = 10
)

// Store persiste o resultado do scraping. O consumer chama SaveIdentity
// após resolver o ID e SaveCurriculum após extrair o conteúdo; ambos são
// idempotentes (upsert), então o reprocessamento após Nack é seguro.
type Store interface {
	SaveIdentity(ctx context.Context, identity domain.Identity) error
	SaveCurriculum(ctx context.Context, professorID uuid.UUID, content json.RawMessage) error
}

type Scraper interface {
	FindIdentity(ctx context.Context, fullName, institution string) (domain.Identity, error)
	FetchCurriculum(ctx context.Context, ids domain.CurriculumIDs) (domain.FetchedCurriculum, error)
}

type Parser interface {
	Parse(html string) (json.RawMessage, error)
}

type Config struct {
	URL             string
	IdentityQueue   string
	CurriculumQueue string
	Prefetch        int
	MaxAttempts     int
}

type Consumer struct {
	store   Store
	scraper Scraper
	parser  Parser
	logger  *log.Logger
	config  Config

	dial      func(url string) (*amqp091.Connection, error)
	retryBase time.Duration

	consecFails uint64
}

func NewConsumer(
	store Store,
	scraper Scraper,
	parser Parser,
	logger *log.Logger,
	cfg Config,
) *Consumer {
	if cfg.IdentityQueue == "" {
		cfg.IdentityQueue = DefaultIdentityQueue
	}
	if cfg.CurriculumQueue == "" {
		cfg.CurriculumQueue = DefaultCurriculumQueue
	}
	if cfg.Prefetch < 1 {
		cfg.Prefetch = DefaultPrefetch
	}
	if cfg.MaxAttempts < 1 {
		cfg.MaxAttempts = DefaultMaxAttempts
	}
	if logger == nil {
		logger = log.Default()
	}
	return &Consumer{
		store:     store,
		scraper:   scraper,
		parser:    parser,
		logger:    logger,
		config:    cfg,
		dial:      amqp091.Dial,
		retryBase: 5 * time.Second,
	}
}

func (c *Consumer) Run(ctx context.Context) error {
	backoff := c.retryBase
	for {
		if err := ctx.Err(); err != nil {
			return nil
		}
		if err := c.runOnce(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			c.logger.Printf("lattes: consumo interrompido (%v); reconectando em %s", err, backoff)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(backoff):
			}
			backoff *= 2
			if backoff > time.Minute {
				backoff = time.Minute
			}
			continue
		}
		backoff = c.retryBase
	}
}

func (c *Consumer) runOnce(ctx context.Context) error {
	conn, err := c.dial(c.config.URL)
	if err != nil {
		return fmt.Errorf("conectar no RabbitMQ: %w", err)
	}
	defer func() { _ = conn.Close() }()

	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("abrir canal AMQP: %w", err)
	}
	defer func() { _ = ch.Close() }()

	if err := ch.Qos(c.config.Prefetch, 0, false); err != nil {
		return fmt.Errorf("configurar prefetch: %w", err)
	}
	identityDeliveries, err := ch.Consume(c.config.IdentityQueue, "lattes-identity", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consumir fila %q: %w", c.config.IdentityQueue, err)
	}
	curriculumDeliveries, err := ch.Consume(c.config.CurriculumQueue, "lattes-curriculum", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consumir fila %q: %w", c.config.CurriculumQueue, err)
	}
	c.logger.Printf(
		"lattes: consumindo filas %s e %s (prefetch=%d)",
		c.config.IdentityQueue, c.config.CurriculumQueue, c.config.Prefetch,
	)

	closed := ch.NotifyClose(make(chan *amqp091.Error, 1))
	for {
		select {
		case <-ctx.Done():
			return nil
		case err, ok := <-closed:
			if ok && err != nil {
				return err
			}
			return fmt.Errorf("canal AMQP encerrado")
		case d, ok := <-identityDeliveries:
			if !ok {
				return fmt.Errorf("canal de entregas (identity) encerrado")
			}
			c.processIdentity(ctx, ch, d)
		case d, ok := <-curriculumDeliveries:
			if !ok {
				return fmt.Errorf("canal de entregas (curriculum) encerrado")
			}
			c.processCurriculum(ctx, ch, d)
		}
	}
}

func (c *Consumer) processIdentity(ctx context.Context, ch *amqp091.Channel, d amqp091.Delivery) {
	var request domain.IdentityRequest
	if err := json.Unmarshal(d.Body, &request); err != nil {
		c.reject(ch, d, fmt.Errorf("decodificar pedido de identidade: %w", err))
		return
	}
	if err := request.Validate(); err != nil {
		c.reject(ch, d, fmt.Errorf("pedido de identidade inválido: %w", err))
		return
	}

	if err := c.handleIdentity(ctx, request); err != nil {
		if ctx.Err() != nil {
			_ = d.Nack(false, true)
			return
		}
		var permanent *permanentError
		if errors.As(err, &permanent) {
			c.reject(ch, d, err)
			return
		}
		c.requeue(ctx, ch, d, err)
		return
	}

	if err := d.Ack(false); err != nil {
		c.logger.Printf("lattes: identidade do professor %s salva mas ack falhou: %v", request.ProfessorID, err)
		return
	}
	c.consecFails = 0
	c.logger.Printf("lattes: identidade do professor %s resolvida", request.ProfessorID)
}

// handleIdentity executa o scraping e a persistência sem tocar no AMQP,
// para facilitar os testes. O SaveIdentity persiste a identidade e enfileira
// o currículo via lattes.outbox, na mesma transação. Erros permanentes
// (identidade não encontrada/ambígua) voltam como *permanentError.
func (c *Consumer) handleIdentity(ctx context.Context, request domain.IdentityRequest) error {
	identity, err := c.scraper.FindIdentity(ctx, request.FullName, request.Institution)
	if err != nil {
		if errors.Is(err, domain.ErrIdentityNotFound) || errors.Is(err, domain.ErrAmbiguousIdentity) {
			return &permanentError{err: err}
		}
		return err
	}
	identity.ProfessorID = request.ProfessorID
	if err := identity.Validate(); err != nil {
		return &permanentError{err: fmt.Errorf("identidade resolvida inválida: %w", err)}
	}

	return c.store.SaveIdentity(ctx, identity)
}

func (c *Consumer) processCurriculum(ctx context.Context, ch *amqp091.Channel, d amqp091.Delivery) {
	var request domain.CurriculumRequest
	if err := json.Unmarshal(d.Body, &request); err != nil {
		c.reject(ch, d, fmt.Errorf("decodificar pedido de currículo: %w", err))
		return
	}
	if err := request.Validate(); err != nil {
		c.reject(ch, d, fmt.Errorf("pedido de currículo inválido: %w", err))
		return
	}

	if err := c.handleCurriculum(ctx, request); err != nil {
		if ctx.Err() != nil {
			_ = d.Nack(false, true)
			return
		}
		var permanent *permanentError
		if errors.As(err, &permanent) {
			c.reject(ch, d, err)
			return
		}
		c.requeue(ctx, ch, d, err)
		return
	}

	if err := d.Ack(false); err != nil {
		c.logger.Printf("lattes: currículo do professor %s salvo mas ack falhou: %v", request.ProfessorID, err)
		return
	}
	c.consecFails = 0
	c.logger.Printf("lattes: currículo do professor %s concluído", request.ProfessorID)
}

// handleCurriculum executa scraping, parsing e persistência sem tocar no
// AMQP. Erros permanentes voltam como *permanentError.
func (c *Consumer) handleCurriculum(ctx context.Context, request domain.CurriculumRequest) error {
	ids, err := request.IDs()
	if err != nil {
		return &permanentError{err: fmt.Errorf("pedido de currículo inválido: %w", err)}
	}

	fetched, err := c.scraper.FetchCurriculum(ctx, ids)
	if err != nil {
		if errors.Is(err, domain.ErrCurriculumNotFound) {
			return &permanentError{err: err}
		}
		return err
	}

	content, err := c.parser.Parse(fetched.HTML)
	if err != nil {
		return &permanentError{err: fmt.Errorf("extrair currículo: %w", err)}
	}

	return c.store.SaveCurriculum(ctx, request.ProfessorID, content)
}

// permanentError marca falhas que não adianta repetir (payload inválido,
// identidade não encontrada): o consumer descarta para a DLQ.
type permanentError struct {
	err error
}

func (e *permanentError) Error() string { return e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

func (c *Consumer) reject(ch *amqp091.Channel, d amqp091.Delivery, cause error) {
	preview := string(d.Body)
	if len(preview) > 200 {
		preview = preview[:200] + "…"
	}
	c.logger.Printf("lattes: pedido descartado para DLQ: %v (body=%q)", cause, preview)
	if err := d.Nack(false, false); err != nil {
		c.logger.Printf("lattes: reject falhou: %v", err)
	}
}

func (c *Consumer) requeue(ctx context.Context, ch *amqp091.Channel, d amqp091.Delivery, cause error) {
	c.consecFails++
	if c.consecFails >= uint64(c.config.MaxAttempts) {
		c.logger.Printf("lattes: pedido falhou %d vezes (%v); descartando para DLQ", c.consecFails, cause)
		c.consecFails = 0
		if err := d.Nack(false, false); err != nil {
			c.logger.Printf("lattes: reject falhou: %v", err)
		}
		return
	}
	backoff := c.retryBase * (1 << (c.consecFails - 1))
	if backoff > time.Minute {
		backoff = time.Minute
	}
	c.logger.Printf("lattes: falha transitória (%v); nova tentativa em %s (%d/%d)", cause, backoff, c.consecFails, c.config.MaxAttempts)
	select {
	case <-ctx.Done():
		_ = d.Nack(false, true)
	case <-time.After(backoff):
	}
	if err := d.Nack(false, true); err != nil {
		c.logger.Printf("lattes: nack falhou: %v", err)
	}
}
