package graphwriter

import (
	"context"
	"errors"
	"io"
	"log"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

type failedCall struct {
	id    uuid.UUID
	cause error
}

type fakeStore struct {
	batches       [][]graph_events.Event
	claimErr      error
	done          []uuid.UUID
	failed        []failedCall
	markDoneErr   error
	markFailedErr error
}

func (f *fakeStore) Claim(context.Context, int, time.Duration, int) ([]graph_events.Event, error) {
	if f.claimErr != nil {
		return nil, f.claimErr
	}
	if len(f.batches) == 0 {
		return nil, nil
	}
	batch := f.batches[0]
	f.batches = f.batches[1:]
	return batch, nil
}

func (f *fakeStore) MarkDone(_ context.Context, id uuid.UUID) error {
	if f.markDoneErr != nil {
		return f.markDoneErr
	}
	f.done = append(f.done, id)
	return nil
}

func (f *fakeStore) MarkFailed(_ context.Context, id uuid.UUID, cause error, _ int) (int, error) {
	if f.markFailedErr != nil {
		return 0, f.markFailedErr
	}
	f.failed = append(f.failed, failedCall{id: id, cause: cause})
	return len(f.failed), nil
}

type fakeTranslator struct {
	update string
	err    error
}

func (f fakeTranslator) Translate(graph_events.Event, string) (string, error) {
	return f.update, f.err
}

type fakeGraph struct {
	updates []string
	err     error
}

func (f *fakeGraph) Update(_ context.Context, update string) error {
	if f.err != nil {
		return f.err
	}
	f.updates = append(f.updates, update)
	return nil
}

func testEvent(t *testing.T) graph_events.Event {
	t.Helper()
	event, err := graph_events.NewOrganizationEvent(
		graph_events.OrganizationCreated,
		graph_events.OrganizationData{
			ID:        uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000001"),
			Kind:      "university",
			Name:      "UTFPR",
			UpdatedAt: time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC),
		},
		time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("criar evento: %v", err)
	}
	return event
}

func testWorker(store eventStore, translator Translator, graph graphUpdater) (*Worker, *Metrics) {
	metrics := NewMetrics()
	worker := NewWorker(
		store,
		translator,
		graph,
		metrics,
		log.New(io.Discard, "", 0),
		WorkerConfig{
			PollInterval: time.Millisecond,
			BatchSize:    10,
			Lease:        time.Minute,
			MaxAttempts:  3,
			Graph:        "urn:bussola:test-search",
		},
	)
	return worker, metrics
}

func TestWorkerRunOnceAppliesEvent(t *testing.T) {
	event := testEvent(t)
	store := &fakeStore{batches: [][]graph_events.Event{{event}}}
	graph := &fakeGraph{}
	worker, metrics := testWorker(store, fakeTranslator{update: "INSERT DATA { ... }"}, graph)

	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if len(store.done) != 1 || store.done[0] != event.ID {
		t.Fatalf("done = %v; esperava %s", store.done, event.ID)
	}
	if len(graph.updates) != 1 {
		t.Fatalf("updates = %d; esperava 1", len(graph.updates))
	}
	snapshot := metrics.Snapshot()
	if snapshot.Claimed != 1 || snapshot.Applied != 1 || snapshot.Failed != 0 {
		t.Fatalf("metrics = %+v", snapshot)
	}
}

func TestWorkerTranslatorFailureMarksFailed(t *testing.T) {
	event := testEvent(t)
	store := &fakeStore{batches: [][]graph_events.Event{{event}}}
	graph := &fakeGraph{}
	translateErr := errors.New("sem mapeamento")
	worker, metrics := testWorker(store, fakeTranslator{err: translateErr}, graph)

	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if len(store.done) != 0 {
		t.Fatalf("done = %v; esperava vazio", store.done)
	}
	if len(store.failed) != 1 || !errors.Is(store.failed[0].cause, translateErr) {
		t.Fatalf("failed = %+v", store.failed)
	}
	if len(graph.updates) != 0 {
		t.Fatalf("updates = %d; esperava 0", len(graph.updates))
	}
	if snapshot := metrics.Snapshot(); snapshot.Failed != 1 {
		t.Fatalf("failed metric = %d", snapshot.Failed)
	}
}

func TestWorkerGraphFailureMarksFailed(t *testing.T) {
	event := testEvent(t)
	store := &fakeStore{batches: [][]graph_events.Event{{event}}}
	graphErr := errors.New("fuseki indisponível")
	graph := &fakeGraph{err: graphErr}
	worker, _ := testWorker(store, fakeTranslator{update: "INSERT DATA { ... }"}, graph)

	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if len(store.failed) != 1 || !errors.Is(store.failed[0].cause, graphErr) {
		t.Fatalf("failed = %+v", store.failed)
	}
	if len(store.done) != 0 {
		t.Fatalf("done = %v; esperava vazio", store.done)
	}
}

func TestWorkerEmptyUpdateSkipsFuseki(t *testing.T) {
	event := testEvent(t)
	store := &fakeStore{batches: [][]graph_events.Event{{event}}}
	graph := &fakeGraph{err: errors.New("não deveria ser chamado")}
	worker, _ := testWorker(store, fakeTranslator{update: "   "}, graph)

	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if len(graph.updates) != 0 {
		t.Fatalf("updates = %d; esperava 0", len(graph.updates))
	}
	if len(store.done) != 1 {
		t.Fatalf("done = %v; esperava 1", store.done)
	}
}

func TestWorkerInvalidEnvelopeMarksFailed(t *testing.T) {
	event := graph_events.Event{
		ID:         uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000002"),
		EventType:  graph_events.OrganizationCreated,
		Payload:    []byte(`{"event_version":"v2"}`),
		OccurredAt: time.Now().UTC(),
	}
	store := &fakeStore{batches: [][]graph_events.Event{{event}}}
	worker, _ := testWorker(store, fakeTranslator{}, &fakeGraph{})

	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if len(store.failed) != 1 {
		t.Fatalf("failed = %+v; esperava 1", store.failed)
	}
	if len(store.done) != 0 {
		t.Fatalf("done = %v; esperava vazio", store.done)
	}
}

func TestWorkerMarkDoneErrorDoesNotMarkFailed(t *testing.T) {
	event := testEvent(t)
	store := &fakeStore{
		batches:     [][]graph_events.Event{{event}},
		markDoneErr: ErrEventNotClaimed,
	}
	worker, metrics := testWorker(store, fakeTranslator{}, &fakeGraph{})

	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if len(store.failed) != 0 {
		t.Fatalf("failed = %+v; esperava vazio", store.failed)
	}
	if snapshot := metrics.Snapshot(); snapshot.PollErrors != 1 {
		t.Fatalf("poll errors = %d; esperava 1", snapshot.PollErrors)
	}
}

func TestWorkerRunOnceClaimError(t *testing.T) {
	claimErr := errors.New("postgres fora")
	worker, _ := testWorker(&fakeStore{claimErr: claimErr}, fakeTranslator{}, &fakeGraph{})

	if err := worker.RunOnce(context.Background()); !errors.Is(err, claimErr) {
		t.Fatalf("erro = %v; esperava %v", err, claimErr)
	}
}

func TestWorkerRunStopsOnContextCancel(t *testing.T) {
	worker, _ := testWorker(&fakeStore{}, fakeTranslator{}, &fakeGraph{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx) }()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run não encerrou com contexto cancelado")
	}
}
