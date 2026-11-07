package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/lattes/domain"
)

func TestProcessOneCompletesIdentityRequest(t *testing.T) {
	professorID := uuid.New()
	store := &fakeStore{request: &domain.Request{
		ID:   uuid.New(),
		Type: domain.RequestIdentity,
		Payload: mustJSON(t, domain.IdentityRequest{
			ProfessorID: professorID,
			FullName:    "João da Silva",
			Institution: "UTFPR",
		}),
	}}
	scraper := &fakeScraper{identity: domain.Identity{
		Name:       "João da Silva",
		LattesID10: "K1234567A8",
		LattesID16: "1234567890123456",
		LattesURL:  "http://lattes.cnpq.br/1234567890123456",
	}}
	worker := newTestWorker(store, scraper, &fakeParser{})

	worker.ProcessOne(context.Background())

	if store.completedIdentity == nil {
		t.Fatal("CompleteIdentityAndEnqueueCurriculum não foi chamado")
	}
	if store.completedIdentity.ProfessorID != professorID {
		t.Fatalf("ProfessorID = %s, quer %s", store.completedIdentity.ProfessorID, professorID)
	}
	if store.enqueuedCurriculumID == uuid.Nil {
		t.Fatal("currículo não foi enfileirado")
	}
	if store.failCause != "" {
		t.Fatalf("Fail() chamado: %s", store.failCause)
	}
}

func TestProcessOneCompletesCurriculumRequest(t *testing.T) {
	professorID := uuid.New()
	store := &fakeStore{request: &domain.Request{
		ID:   uuid.New(),
		Type: domain.RequestCurriculum,
		Payload: mustJSON(t, domain.CurriculumRequest{
			ProfessorID: professorID,
			FullName:    "João da Silva",
			LattesID10:  "K1234567A8",
		}),
	}}
	scraper := &fakeScraper{fetched: domain.FetchedCurriculum{
		HTML:       "<html><h2 class=\"nome\">João da Silva</h2></html>",
		LattesID10: "K1234567A8",
		LattesID16: "1234567890123456",
	}}
	parser := &fakeParser{content: json.RawMessage(`{}`)}
	worker := newTestWorker(store, scraper, parser)

	worker.ProcessOne(context.Background())

	if store.completedCurriculum == nil {
		t.Fatal("CompleteCurriculum não foi chamado")
	}
	if store.completedCurriculum.professorID != professorID {
		t.Fatalf("professorID = %s, quer %s", store.completedCurriculum.professorID, professorID)
	}
	if string(store.completedCurriculum.content) != string(parser.content) {
		t.Fatalf("content = %s", store.completedCurriculum.content)
	}
}

func TestProcessOneFailsWhenScraperFails(t *testing.T) {
	store := &fakeStore{request: &domain.Request{
		ID:   uuid.New(),
		Type: domain.RequestIdentity,
		Payload: mustJSON(t, domain.IdentityRequest{
			ProfessorID: uuid.New(),
			FullName:    "João",
			Institution: "UTFPR",
		}),
	}}
	scraper := &fakeScraper{err: errors.New("cnpq indisponível")}
	worker := newTestWorker(store, scraper, &fakeParser{})

	worker.ProcessOne(context.Background())

	if store.failCause != "cnpq indisponível" {
		t.Fatalf("Fail() = %q", store.failCause)
	}
}

func TestProcessOneFailsInvalidPayload(t *testing.T) {
	store := &fakeStore{request: &domain.Request{
		ID:      uuid.New(),
		Type:    domain.RequestCurriculum,
		Payload: json.RawMessage(`{"professor_id":"00000000-0000-0000-0000-000000000000"}`),
	}}
	worker := newTestWorker(store, &fakeScraper{}, &fakeParser{})

	worker.ProcessOne(context.Background())

	if !strings.Contains(store.failCause, "payload de currículo inválido") {
		t.Fatalf("Fail() = %q", store.failCause)
	}
}

func TestProcessOneFailsUnknownType(t *testing.T) {
	store := &fakeStore{request: &domain.Request{
		ID:      uuid.New(),
		Type:    "unknown",
		Payload: json.RawMessage(`{}`),
	}}
	worker := newTestWorker(store, &fakeScraper{}, &fakeParser{})

	worker.ProcessOne(context.Background())

	if !strings.Contains(store.failCause, "tipo de requisição desconhecido") {
		t.Fatalf("Fail() = %q", store.failCause)
	}
}

func TestProcessOneDoesNothingWithoutPendingRequest(t *testing.T) {
	store := &fakeStore{claimErr: domain.ErrNoPendingRequest}
	worker := newTestWorker(store, &fakeScraper{}, &fakeParser{})

	worker.ProcessOne(context.Background())

	if store.failCause != "" || store.completedIdentity != nil || store.completedCurriculum != nil {
		t.Fatal("worker deveria ser no-op sem requisição pendente")
	}
}

func TestRunKeepsPollingWhileRequestIsProcessed(t *testing.T) {
	store := &fakeStore{request: &domain.Request{
		ID:   uuid.New(),
		Type: domain.RequestIdentity,
		Payload: mustJSON(t, domain.IdentityRequest{
			ProfessorID: uuid.New(),
			FullName:    "João da Silva",
			Institution: "UTFPR",
		}),
	}}
	scraper := &blockingScraper{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	worker := NewWorker(store, scraper, &fakeParser{}, 5*time.Millisecond, log.New(io.Discard, "", 0))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()

	select {
	case <-scraper.started:
	case <-time.After(time.Second):
		t.Fatal("processamento não começou")
	}

	deadline := time.After(time.Second)
	for store.claimCount.Load() < 2 {
		select {
		case <-deadline:
			t.Fatal("loop de polling ficou bloqueado esperando o processamento")
		case <-time.After(time.Millisecond):
		}
	}

	cancel()
	close(scraper.release)

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run não retornou após o cancelamento")
	}
}

func newTestWorker(store domain.Store, scraper domain.Scraper, parser domain.CurriculumParser) *Worker {
	return NewWorker(store, scraper, parser, time.Second, log.New(io.Discard, "", 0))
}

type fakeStore struct {
	request              *domain.Request
	claimErr             error
	claimCount           atomic.Int64
	completedIdentity    *domain.Identity
	enqueuedCurriculumID uuid.UUID
	completedCurriculum  *struct {
		professorID uuid.UUID
		content     json.RawMessage
	}
	failCause string
}

func (s *fakeStore) Enqueue(context.Context, domain.RequestType, any) (uuid.UUID, error) {
	return uuid.New(), nil
}

func (s *fakeStore) Claim(context.Context) (*domain.Request, error) {
	s.claimCount.Add(1)
	if s.claimErr != nil {
		return nil, s.claimErr
	}
	if s.request == nil {
		return nil, domain.ErrNoPendingRequest
	}
	return s.request, nil
}

func (s *fakeStore) CompleteIdentityAndEnqueueCurriculum(
	_ context.Context,
	_ uuid.UUID,
	identity domain.Identity,
) (uuid.UUID, error) {
	s.completedIdentity = &identity
	s.enqueuedCurriculumID = uuid.New()
	return s.enqueuedCurriculumID, nil
}

func (s *fakeStore) CompleteCurriculum(
	_ context.Context,
	_ uuid.UUID,
	professorID uuid.UUID,
	content json.RawMessage,
) error {
	s.completedCurriculum = &struct {
		professorID uuid.UUID
		content     json.RawMessage
	}{professorID: professorID, content: content}
	return nil
}

func (s *fakeStore) Fail(_ context.Context, _ uuid.UUID, cause string) error {
	s.failCause = cause
	return nil
}

type fakeScraper struct {
	identity domain.Identity
	fetched  domain.FetchedCurriculum
	err      error
}

func (s *fakeScraper) FindIdentity(context.Context, string, string) (domain.Identity, error) {
	return s.identity, s.err
}

func (s *fakeScraper) FetchCurriculum(context.Context, domain.CurriculumIDs) (domain.FetchedCurriculum, error) {
	return s.fetched, s.err
}

type blockingScraper struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (s *blockingScraper) FindIdentity(ctx context.Context, _, _ string) (domain.Identity, error) {
	s.once.Do(func() { close(s.started) })
	select {
	case <-ctx.Done():
		return domain.Identity{}, ctx.Err()
	case <-s.release:
		return domain.Identity{}, context.Canceled
	}
}

func (s *blockingScraper) FetchCurriculum(ctx context.Context, _ domain.CurriculumIDs) (domain.FetchedCurriculum, error) {
	return domain.FetchedCurriculum{}, ctx.Err()
}

type fakeParser struct {
	content json.RawMessage
	err     error
}

func (p *fakeParser) Parse(string) (json.RawMessage, error) {
	return p.content, p.err
}

func mustJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}
