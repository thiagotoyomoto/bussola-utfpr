// Package app contém o caso de uso do worker que consome a fila Lattes.
package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"br.edu.utfpr.bussola/api/internal/lattes/domain"
)

// Worker dispara um claim a cada intervalo fixo e processa a requisição em uma
// goroutine própria, sem esperar a conclusão para o próximo disparo. O
// intervalo fixo é o throttle global contra o CNPq.
type Worker struct {
	store    domain.Store
	scraper  domain.Scraper
	parser   domain.CurriculumParser
	interval time.Duration
	logger   *log.Logger

	processing sync.WaitGroup
}

// NewWorker monta o worker.
func NewWorker(
	store domain.Store,
	scraper domain.Scraper,
	parser domain.CurriculumParser,
	interval time.Duration,
	logger *log.Logger,
) *Worker {
	if logger == nil {
		logger = log.Default()
	}
	return &Worker{
		store:    store,
		scraper:  scraper,
		parser:   parser,
		interval: interval,
		logger:   logger,
	}
}

// Run dispara o processamento da fila a cada intervalo fixo até o contexto ser
// cancelado. O processamento não bloqueia o loop: cada tick reserva e processa
// a requisição em uma goroutine separada.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			// Espera o processamento em andamento terminar antes de sair, para
			// que o browser só seja fechado depois do último uso.
			w.processing.Wait()
			return
		case <-ticker.C:
			if ctx.Err() != nil {
				continue
			}

			w.processing.Add(1)
			go func() {
				defer w.processing.Done()
				w.processOne(ctx)
			}()
		}
	}
}

// ProcessOne é exposto para testes e para um disparo manual.
func (w *Worker) ProcessOne(ctx context.Context) {
	w.processOne(ctx)
}

func (w *Worker) processOne(ctx context.Context) {
	defer func() {
		if recovered := recover(); recovered != nil {
			w.logger.Printf("lattes: panic ao processar requisição: %v", recovered)
		}
	}()

	request, err := w.store.Claim(ctx)
	if errors.Is(err, domain.ErrNoPendingRequest) {
		return
	}
	if err != nil {
		if ctx.Err() == nil {
			w.logger.Printf("lattes: falha ao reservar requisição: %v", err)
		}
		return
	}

	if err := w.process(ctx, request); err != nil {
		if ctx.Err() != nil {
			// O lease expira e a requisição volta para outro worker.
			return
		}
		w.logger.Printf("lattes: requisição %s (%s) falhou: %v", request.ID, request.Type, err)
		if failErr := w.store.Fail(ctx, request.ID, err.Error()); failErr != nil {
			w.logger.Printf("lattes: falha ao marcar requisição %s como failed: %v", request.ID, failErr)
		}
		return
	}
	w.logger.Printf("lattes: requisição %s (%s) concluída", request.ID, request.Type)
}

func (w *Worker) process(ctx context.Context, request *domain.Request) error {
	switch request.Type {
	case domain.RequestIdentity:
		return w.processIdentity(ctx, request)
	case domain.RequestCurriculum:
		return w.processCurriculum(ctx, request)
	default:
		return fmt.Errorf("tipo de requisição desconhecido: %q", request.Type)
	}
}

func (w *Worker) processIdentity(ctx context.Context, request *domain.Request) error {
	payload, err := domain.DecodePayload[domain.IdentityRequest](request.Payload)
	if err != nil {
		return err
	}
	if err := payload.Validate(); err != nil {
		return fmt.Errorf("payload de identidade inválido: %w", err)
	}

	identity, err := w.scraper.FindIdentity(ctx, payload.FullName, payload.Institution)
	if err != nil {
		return err
	}
	identity.ProfessorID = payload.ProfessorID
	if err := identity.Validate(); err != nil {
		return fmt.Errorf("identidade resolvida inválida: %w", err)
	}

	curriculumRequestID, err := w.store.CompleteIdentityAndEnqueueCurriculum(ctx, request.ID, identity)
	if err != nil {
		return err
	}
	w.logger.Printf(
		"lattes: requisição %s: currículo do professor %s enfileirado como %s",
		request.ID, payload.ProfessorID, curriculumRequestID,
	)
	return nil
}

func (w *Worker) processCurriculum(ctx context.Context, request *domain.Request) error {
	payload, err := domain.DecodePayload[domain.CurriculumRequest](request.Payload)
	if err != nil {
		return err
	}
	if err := payload.Validate(); err != nil {
		return fmt.Errorf("payload de currículo inválido: %w", err)
	}

	ids, err := payload.IDs()
	if err != nil {
		return fmt.Errorf("payload de currículo inválido: %w", err)
	}

	fetched, err := w.scraper.FetchCurriculum(ctx, ids)
	if err != nil {
		return err
	}

	content, err := w.parser.Parse(fetched.HTML)
	if err != nil {
		return err
	}

	return w.store.CompleteCurriculum(ctx, request.ID, payload.ProfessorID, content)
}
