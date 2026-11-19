package reconcile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

type Service interface {
	Snapshot(ctx context.Context, aggregate graph_events.AggregateType) ([]graph_events.Event, error)
	Repair(ctx context.Context, aggregate graph_events.AggregateType, key uuid.UUID, eventType graph_events.EventType) (graph_events.Event, error)
}

type Handler struct {
	svc Service
}

func NewHandler(svc Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Register(mux *http.ServeMux, admin func(http.Handler) http.Handler) {
	mux.Handle("GET /reconcile/v1/snapshot", admin(http.HandlerFunc(h.snapshot)))
	mux.Handle("POST /reconcile/v1/repair", admin(http.HandlerFunc(h.repair)))
}

type eventResponse struct {
	ID            string          `json:"id"`
	AggregateType string          `json:"aggregate_type"`
	AggregateID   string          `json:"aggregate_id"`
	EventType     string          `json:"event_type"`
	Payload       json.RawMessage `json:"payload"`
	OccurredAt    time.Time       `json:"occurred_at"`
}

func newEventResponse(event graph_events.Event) eventResponse {
	return eventResponse{
		ID:            event.ID.String(),
		AggregateType: string(event.AggregateType),
		AggregateID:   event.AggregateID.String(),
		EventType:     string(event.EventType),
		Payload:       event.Payload,
		OccurredAt:    event.OccurredAt,
	}
}

type snapshotResponse struct {
	Aggregate string          `json:"aggregate"`
	Events    []eventResponse `json:"events"`
}

func (h *Handler) snapshot(w http.ResponseWriter, r *http.Request) {
	aggregate, err := ParseAggregate(r.URL.Query().Get("aggregate"))
	if err != nil {
		h.writeError(w, err)
		return
	}

	events, err := h.svc.Snapshot(r.Context(), aggregate)
	if err != nil {
		h.writeError(w, err)
		return
	}

	response := snapshotResponse{Aggregate: string(aggregate), Events: make([]eventResponse, 0, len(events))}
	for _, event := range events {
		response.Events = append(response.Events, newEventResponse(event))
	}
	h.writeJSON(w, http.StatusOK, response)
}

type repairRequest struct {
	Aggregate string `json:"aggregate"`
	Key       string `json:"key"`
	EventType string `json:"event_type"`
}

func (h *Handler) repair(w http.ResponseWriter, r *http.Request) {
	var input repairRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		h.writeError(w, fmt.Errorf("%w: JSON inválido", ErrInvalidInput))
		return
	}

	aggregate, err := ParseAggregate(input.Aggregate)
	if err != nil {
		h.writeError(w, err)
		return
	}
	key, err := uuid.Parse(input.Key)
	if err != nil {
		h.writeError(w, fmt.Errorf("%w: chave inválida: %s", ErrInvalidInput, input.Key))
		return
	}
	if input.EventType == "" {
		h.writeError(w, fmt.Errorf("%w: event_type vazio", ErrInvalidInput))
		return
	}

	event, err := h.svc.Repair(r.Context(), aggregate, key, graph_events.EventType(input.EventType))
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusCreated, newEventResponse(event))
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (h *Handler) writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	message := http.StatusText(status)

	switch {
	case errors.Is(err, ErrNotFound):
		status = http.StatusNotFound
		message = http.StatusText(status)
	case errors.Is(err, ErrInvalidInput):
		status = http.StatusBadRequest
		message = http.StatusText(status)
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

type Module struct {
	handler *Handler
}

func New(pool *pgxpool.Pool) (*Module, error) {
	if pool == nil {
		return nil, errors.New("reconcile: pool Postgres é obrigatório")
	}
	return &Module{handler: NewHandler(NewStore(pool))}, nil
}

func (m *Module) Register(mux *http.ServeMux, admin func(http.Handler) http.Handler) {
	m.handler.Register(mux, admin)
}

func (m *Module) Routes(admin func(http.Handler) http.Handler) http.Handler {
	mux := http.NewServeMux()
	m.Register(mux, admin)
	return mux
}
