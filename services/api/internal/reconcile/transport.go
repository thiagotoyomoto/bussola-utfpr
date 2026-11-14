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

// Service é o contrato consumido pelos handlers. *Store o implementa; os
// testes usam um fake em memória.
type Service interface {
	Snapshot(ctx context.Context, aggregate graph_events.AggregateType) ([]graph_events.Event, error)
	Repair(ctx context.Context, aggregate graph_events.AggregateType, key uuid.UUID, eventType graph_events.EventType) (graph_events.Event, error)
}

// Handler adapta o serviço para HTTP.
type Handler struct {
	svc Service
}

// NewHandler cria o handler.
func NewHandler(svc Service) *Handler {
	return &Handler{svc: svc}
}

// Register registra as rotas sob /internal/reconcile. admin é o middleware de
// autenticação+autorização (RequireRole(admin) em produção); os testes passam
// um passthrough.
func (h *Handler) Register(mux *http.ServeMux, admin func(http.Handler) http.Handler) {
	mux.Handle("GET /internal/reconcile/snapshot", admin(http.HandlerFunc(h.snapshot)))
	mux.Handle("POST /internal/reconcile/repair", admin(http.HandlerFunc(h.repair)))
}

// eventResponse é o envelope serializado no fio. Payload vai inline, sem o
// envelope externo de CDC.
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

// snapshot devolve todos os eventos do agregado (?aggregate=, obrigatório).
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

// repair reconstrói um evento (novo id, occurred_at novo) e o enfileira em
// graph_events. O chamador decide o event_type (Created para ausentes,
// Updated para desatualizados); a pertinência ao agregado é validada na
// construção do evento.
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

// Module é a raiz de composição do módulo.
type Module struct {
	handler *Handler
}

// New monta o módulo com o pool Postgres informado.
func New(pool *pgxpool.Pool) (*Module, error) {
	if pool == nil {
		return nil, errors.New("reconcile: pool Postgres é obrigatório")
	}
	return &Module{handler: NewHandler(NewStore(pool))}, nil
}

// Register registra as rotas do módulo no mux informado.
func (m *Module) Register(mux *http.ServeMux, admin func(http.Handler) http.Handler) {
	m.handler.Register(mux, admin)
}

// Routes devolve um mux apenas com as rotas do módulo (útil em testes).
func (m *Module) Routes(admin func(http.Handler) http.Handler) http.Handler {
	mux := http.NewServeMux()
	m.Register(mux, admin)
	return mux
}
