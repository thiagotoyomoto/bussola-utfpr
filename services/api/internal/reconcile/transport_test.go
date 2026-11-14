package reconcile

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

// fakeStore implementa Store sem banco, com falhas programáveis.
type fakeStore struct {
	events  []graph_events.Event
	snapErr error
	repair  graph_events.Event
	repErr  error

	gotAggregate graph_events.AggregateType
	gotKey       uuid.UUID
	gotEventType graph_events.EventType
}

func (f *fakeStore) Snapshot(_ context.Context, aggregate graph_events.AggregateType) ([]graph_events.Event, error) {
	f.gotAggregate = aggregate
	if f.snapErr != nil {
		return nil, f.snapErr
	}
	return f.events, nil
}

func (f *fakeStore) Repair(_ context.Context, aggregate graph_events.AggregateType, key uuid.UUID, eventType graph_events.EventType) (graph_events.Event, error) {
	f.gotAggregate = aggregate
	f.gotKey = key
	f.gotEventType = eventType
	if f.repErr != nil {
		return graph_events.Event{}, f.repErr
	}
	return f.repair, nil
}

func passthrough(next http.Handler) http.Handler { return next }

func testEvent() graph_events.Event {
	event, err := graph_events.NewOrganizationEvent(
		graph_events.OrganizationCreated,
		graph_events.OrganizationData{
			ID:        uuid.MustParse("018f4f2a-3c1b-7e2d-9a4f-000000000001"),
			Kind:      "university",
			Name:      "UTFPR",
			UpdatedAt: time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC),
		},
		time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC),
	)
	if err != nil {
		panic(err)
	}
	return event
}

func TestSnapshotOK(t *testing.T) {
	event := testEvent()
	store := &fakeStore{events: []graph_events.Event{event}}
	mux := http.NewServeMux()
	NewHandler(store).Register(mux, passthrough)

	req := httptest.NewRequest(http.MethodGet, "/internal/reconcile/snapshot?aggregate=organization", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, corpo: %s", rec.Code, rec.Body.String())
	}
	var response snapshotResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decodificar resposta: %v", err)
	}
	if response.Aggregate != "organization" {
		t.Fatalf("aggregate = %q", response.Aggregate)
	}
	if len(response.Events) != 1 {
		t.Fatalf("events = %d, esperava 1", len(response.Events))
	}
	got := response.Events[0]
	if got.ID != event.ID.String() || got.EventType != "OrganizationCreated" {
		t.Fatalf("evento inesperado: %+v", got)
	}
	var payload map[string]any
	if err := json.Unmarshal(got.Payload, &payload); err != nil {
		t.Fatalf("payload não é JSON: %v", err)
	}
	if store.gotAggregate != graph_events.AggregateOrganization {
		t.Fatalf("aggregate repassado = %q", store.gotAggregate)
	}
}

func TestSnapshotAggregateDesconhecido(t *testing.T) {
	mux := http.NewServeMux()
	NewHandler(&fakeStore{}).Register(mux, passthrough)

	for _, target := range []string{
		"/internal/reconcile/snapshot",
		"/internal/reconcile/snapshot?aggregate=bogus",
	} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, esperava 400", target, rec.Code)
		}
	}
}

func TestSnapshotErroInterno(t *testing.T) {
	store := &fakeStore{snapErr: errBoom}
	mux := http.NewServeMux()
	NewHandler(store).Register(mux, passthrough)

	req := httptest.NewRequest(http.MethodGet, "/internal/reconcile/snapshot?aggregate=professor", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, esperava 500", rec.Code)
	}
}

func TestRepairOK(t *testing.T) {
	event := testEvent()
	key := uuid.MustParse("018f4f2a-3c1b-7e2d-9a4f-000000000001")
	store := &fakeStore{repair: event}
	mux := http.NewServeMux()
	NewHandler(store).Register(mux, passthrough)

	body := `{"aggregate":"organization","key":"` + key.String() + `","event_type":"OrganizationUpdated"}`
	req := httptest.NewRequest(http.MethodPost, "/internal/reconcile/repair", strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, corpo: %s", rec.Code, rec.Body.String())
	}
	var response eventResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decodificar resposta: %v", err)
	}
	if response.ID != event.ID.String() {
		t.Fatalf("id = %q", response.ID)
	}
	if store.gotAggregate != graph_events.AggregateOrganization ||
		store.gotKey != key ||
		store.gotEventType != graph_events.OrganizationUpdated {
		t.Fatalf("reparo repassado: %q %s %q", store.gotAggregate, store.gotKey, store.gotEventType)
	}
}

func TestRepairEntradasInvalidas(t *testing.T) {
	mux := http.NewServeMux()
	NewHandler(&fakeStore{}).Register(mux, passthrough)

	cases := map[string]string{
		"json inválido":     `{`,
		"agregado vazio":    `{"aggregate":"","key":"018f4f2a-3c1b-7e2d-9a4f-000000000001","event_type":"OrganizationUpdated"}`,
		"agregado inválido": `{"aggregate":"bogus","key":"018f4f2a-3c1b-7e2d-9a4f-000000000001","event_type":"OrganizationUpdated"}`,
		"chave inválida":    `{"aggregate":"organization","key":"x","event_type":"OrganizationUpdated"}`,
		"event_type vazio":  `{"aggregate":"organization","key":"018f4f2a-3c1b-7e2d-9a4f-000000000001","event_type":""}`,
	}
	for name, body := range cases {
		req := httptest.NewRequest(http.MethodPost, "/internal/reconcile/repair", strings.NewReader(body))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, esperava 400 (corpo: %s)", name, rec.Code, rec.Body.String())
		}
	}
}

func TestRepairNaoEncontrado(t *testing.T) {
	store := &fakeStore{repErr: ErrNotFound}
	mux := http.NewServeMux()
	NewHandler(store).Register(mux, passthrough)

	body := `{"aggregate":"professor","key":"018f4f2a-3c1b-7e2d-9a4f-555555555555","event_type":"ProfessorUpdated"}`
	req := httptest.NewRequest(http.MethodPost, "/internal/reconcile/repair", strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, esperava 404", rec.Code)
	}
}

func TestRepairErroInterno(t *testing.T) {
	store := &fakeStore{repErr: errBoom}
	mux := http.NewServeMux()
	NewHandler(store).Register(mux, passthrough)

	body := `{"aggregate":"professor","key":"018f4f2a-3c1b-7e2d-9a4f-555555555555","event_type":"ProfessorUpdated"}`
	req := httptest.NewRequest(http.MethodPost, "/internal/reconcile/repair", strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, esperava 500", rec.Code)
	}
}

func TestParseAggregate(t *testing.T) {
	for _, aggregate := range Aggregates() {
		if _, err := ParseAggregate(string(aggregate)); err != nil {
			t.Fatalf("ParseAggregate(%q): %v", aggregate, err)
		}
	}
	if _, err := ParseAggregate("bogus"); err == nil {
		t.Fatal("ParseAggregate aceitou agregado inválido")
	}
	if _, err := ParseAggregate(""); err == nil {
		t.Fatal("ParseAggregate aceitou vazio")
	}
}

var errBoom = errors.New("boom")
