package queue

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"testing"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/lattes/domain"
)

func testConsumer(store Store, scraper Scraper, parser Parser) *Consumer {
	return NewConsumer(store, scraper, parser, log.Default(), Config{
		URL:             "amqp://guest:guest@localhost:5672/",
		IdentityQueue:   "q-identity",
		CurriculumQueue: "q-curriculum",
	})
}

func TestNewConsumerDefaults(t *testing.T) {
	c := NewConsumer(nil, nil, nil, nil, Config{})
	if c.config.IdentityQueue != DefaultIdentityQueue {
		t.Fatalf("IdentityQueue = %q", c.config.IdentityQueue)
	}
	if c.config.CurriculumQueue != DefaultCurriculumQueue {
		t.Fatalf("CurriculumQueue = %q", c.config.CurriculumQueue)
	}
	if c.config.Prefetch != DefaultPrefetch || c.config.MaxAttempts != DefaultMaxAttempts {
		t.Fatalf("prefetch/max = %d/%d", c.config.Prefetch, c.config.MaxAttempts)
	}
}

func TestHandleIdentitySaves(t *testing.T) {
	professorID := uuid.New()
	store := &fakeStore{}
	scraper := &fakeScraper{identity: domain.Identity{
		Name:       "João da Silva",
		LattesID10: "K1234567A8",
		LattesID16: "1234567890123456",
		LattesURL:  "http://lattes.cnpq.br/1234567890123456",
	}}
	c := testConsumer(store, scraper, &fakeParser{})

	if err := c.handleIdentity(context.Background(), domain.IdentityRequest{
		ProfessorID: professorID,
		FullName:    "João da Silva",
		Institution: "UTFPR",
	}); err != nil {
		t.Fatalf("handleIdentity: %v", err)
	}
	if store.savedIdentity == nil || store.savedIdentity.ProfessorID != professorID {
		t.Fatalf("identidade salva: %+v", store.savedIdentity)
	}
}

func TestHandleIdentityNotFoundIsPermanent(t *testing.T) {
	c := testConsumer(&fakeStore{}, &fakeScraper{err: domain.ErrIdentityNotFound}, &fakeParser{})

	err := c.handleIdentity(context.Background(), domain.IdentityRequest{
		ProfessorID: uuid.New(),
		FullName:    "Desconhecido",
		Institution: "UTFPR",
	})
	var permanent *permanentError
	if !errors.As(err, &permanent) {
		t.Fatalf("erro = %v; esperava permanentError", err)
	}
}

func TestHandleIdentityTransientError(t *testing.T) {
	c := testConsumer(&fakeStore{}, &fakeScraper{err: errors.New("cnpq fora")}, &fakeParser{})

	err := c.handleIdentity(context.Background(), domain.IdentityRequest{
		ProfessorID: uuid.New(),
		FullName:    "João",
		Institution: "UTFPR",
	})
	var permanent *permanentError
	if errors.As(err, &permanent) {
		t.Fatalf("erro transitório marcado como permanente: %v", err)
	}
	if err == nil || err.Error() != "cnpq fora" {
		t.Fatalf("erro = %v", err)
	}
}

func TestHandleCurriculumSaves(t *testing.T) {
	professorID := uuid.New()
	store := &fakeStore{}
	scraper := &fakeScraper{fetched: domain.FetchedCurriculum{HTML: "<html></html>"}}
	c := testConsumer(store, scraper, &fakeParser{content: json.RawMessage(`{"ok":true}`)})

	err := c.handleCurriculum(context.Background(), domain.CurriculumRequest{
		ProfessorID: professorID,
		LattesID10:  "K1234567A8",
	})
	if err != nil {
		t.Fatalf("handleCurriculum: %v", err)
	}
	if store.savedCurriculum == nil || store.savedCurriculum.professorID != professorID {
		t.Fatalf("currículo salvo: %+v", store.savedCurriculum)
	}
}

func TestHandleCurriculumInvalidIsPermanent(t *testing.T) {
	c := testConsumer(&fakeStore{}, &fakeScraper{}, &fakeParser{})

	err := c.handleCurriculum(context.Background(), domain.CurriculumRequest{
		ProfessorID: uuid.New(),
	})
	var permanent *permanentError
	if !errors.As(err, &permanent) {
		t.Fatalf("erro = %v; esperava permanentError", err)
	}
}

type fakeStore struct {
	savedIdentity   *domain.Identity
	savedCurriculum *struct {
		professorID uuid.UUID
		content     json.RawMessage
	}
	saveErr error
}

func (s *fakeStore) SaveIdentity(_ context.Context, identity domain.Identity) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	s.savedIdentity = &identity
	return nil
}

func (s *fakeStore) SaveCurriculum(_ context.Context, professorID uuid.UUID, content json.RawMessage) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	s.savedCurriculum = &struct {
		professorID uuid.UUID
		content     json.RawMessage
	}{professorID: professorID, content: content}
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

type fakeParser struct {
	content json.RawMessage
	err     error
}

func (p *fakeParser) Parse(string) (json.RawMessage, error) {
	return p.content, p.err
}
