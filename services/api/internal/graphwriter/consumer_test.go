package graphwriter

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

var (
	testAggregateID = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-555555555555")
	testEventID     = uuid.MustParse("0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b")
)

func testEnvelope(t *testing.T, eventType graph_events.EventType) []byte {
	t.Helper()
	event, err := graph_events.NewProfessorEvent(graph_events.EventType(eventType), graph_events.ProfessorData{
		ID:                   testAggregateID,
		OrganizationalUnitID: uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-aaaaaaaaaaaa"),
		FullName:             "Ana Beatriz Conceição",
		UpdatedAt:            time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC),
	}, time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("construir evento: %v", err)
	}
	// ID determinístico para asserções estáveis.
	event.ID = testEventID
	envelope, err := event.Envelope()
	if err != nil {
		t.Fatalf("envelope: %v", err)
	}
	envelope.EventID = testEventID
	body, err := json.Marshal(envelope)
	if err != nil {
		t.Fatalf("serializar envelope: %v", err)
	}
	return body
}

func TestDecodeDeliveryOK(t *testing.T) {
	body := testEnvelope(t, graph_events.ProfessorUpdated)

	event, err := decodeDelivery(body, nil)
	if err != nil {
		t.Fatalf("decodeDelivery: %v", err)
	}
	if event.ID != testEventID {
		t.Fatalf("id = %s", event.ID)
	}
	if event.EventType != graph_events.ProfessorUpdated {
		t.Fatalf("type = %q", event.EventType)
	}
	if event.AggregateType != graph_events.AggregateProfessor || event.AggregateID != testAggregateID {
		t.Fatalf("agregado = %s/%s", event.AggregateType, event.AggregateID)
	}
	if string(event.Payload) != string(body) {
		t.Fatal("payload não preserva o corpo original")
	}
}

func TestDecodeDeliveryTipoViaHeader(t *testing.T) {
	body := testEnvelope(t, graph_events.ProfessorUpdated)

	// Remove o event_type do envelope: o fallback usa o header `type`
	// (legado do sink antigo).
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatalf("decodificar: %v", err)
	}
	delete(raw, "event_type")
	stripped, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("serializar: %v", err)
	}

	event, err := decodeDelivery(stripped, map[string]any{"type": "ProfessorUpdated"})
	if err != nil {
		t.Fatalf("decodeDelivery com header: %v", err)
	}
	if event.EventType != graph_events.ProfessorUpdated {
		t.Fatalf("type = %q", event.EventType)
	}
}

func TestDecodeDeliveryRejeitaRuim(t *testing.T) {
	cases := map[string]struct {
		body    []byte
		headers map[string]any
	}{
		"json inválido":             {[]byte("{invalid"), nil},
		"sem event_type nem header": {[]byte(`{"event_id":"0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b","event_version":"v1","occurred_at":"2026-11-09T12:00:00Z","producer":"bussola-api","aggregate":{"type":"professor","id":"018f4f2a-3c1b-7d2e-9a4f-555555555555"},"data":{"id":"x","full_name":"y","normalized_name":"y","updated_at":"2026-11-09T12:00:00Z"}}`), nil},
	}
	for name, tc := range cases {
		if _, err := decodeDelivery(tc.body, tc.headers); err == nil {
			t.Fatalf("%s: decode aceitou mensagem inválida", name)
		}
	}

	// Header `type` com valor inválido também falha (na validação).
	var raw map[string]any
	if err := json.Unmarshal(testEnvelope(t, graph_events.ProfessorCreated), &raw); err != nil {
		t.Fatalf("decodificar: %v", err)
	}
	delete(raw, "event_type")
	stripped, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("serializar: %v", err)
	}
	if _, err := decodeDelivery(stripped, map[string]any{"type": "Bogus"}); err == nil {
		t.Fatal("header type inválido deveria falhar na validação")
	}
}

// fakeTranslator responde update fixo ou erro.
type fakeTranslator struct {
	update string
	err    error
	calls  int
}

func (f *fakeTranslator) Translate(_ graph_events.Event, _ string) (string, error) {
	f.calls++
	return f.update, f.err
}

// fakeGraph responde ok ou erro no Update.
type fakeGraphUpdater struct {
	err     error
	calls   int
	updates []string
}

func (f *fakeGraphUpdater) Update(_ context.Context, update string) error {
	f.calls++
	f.updates = append(f.updates, update)
	return f.err
}

// recordingDelivery registra ack/nack para asserção.
type recordingDelivery struct {
	body        []byte
	headers     map[string]any
	redelivered bool
	acked       *atomic.Int64
	nacked      *atomic.Int64
	requeued    []bool
}

func (r *recordingDelivery) toDelivery() delivery {
	return delivery{
		body:        r.body,
		routingKey:  "bussola.registry.professor",
		headers:     r.headers,
		redelivered: r.redelivered,
		ack: func() error {
			r.acked.Add(1)
			return nil
		},
		nack: func(requeue bool) error {
			r.nacked.Add(1)
			r.requeued = append(r.requeued, requeue)
			return nil
		},
	}
}

func testConsumer(translator *fakeTranslator, graph *fakeGraphUpdater) (*Consumer, *Metrics) {
	metrics := NewMetrics()
	consumer := NewConsumer(translator, graph, metrics, log.Default(), ConsumerConfig{
		URL:         "amqp://test/",
		Queues:      []string{"bussola.graph-writer.registry.professor"},
		Prefetch:    1,
		MaxAttempts: 3,
		Graph:       "urn:bussola:search",
	})
	return consumer, metrics
}

func TestProcessAplicaEAck(t *testing.T) {
	translator := &fakeTranslator{update: "INSERT DATA {}"}
	graph := &fakeGraphUpdater{}
	consumer, metrics := testConsumer(translator, graph)

	var acked, nacked atomic.Int64
	rec := &recordingDelivery{body: testEnvelope(t, graph_events.ProfessorCreated), acked: &acked, nacked: &nacked}
	consumer.process(context.Background(), rec.toDelivery())

	if acked.Load() != 1 {
		t.Fatalf("acks = %d; esperava 1", acked.Load())
	}
	if nacked.Load() != 0 {
		t.Fatalf("nacks = %d; esperava 0", nacked.Load())
	}
	if translator.calls != 1 || graph.calls != 1 {
		t.Fatalf("tradutor=%d grafo=%d; esperava 1/1", translator.calls, graph.calls)
	}
	if metrics.Snapshot().Applied != 1 {
		t.Fatal("applied não contabilizado")
	}
}

func TestProcessUpdateVazioSoAck(t *testing.T) {
	translator := &fakeTranslator{update: "  \n "}
	graph := &fakeGraphUpdater{}
	consumer, _ := testConsumer(translator, graph)

	var acked, nacked atomic.Int64
	rec := &recordingDelivery{body: testEnvelope(t, graph_events.ProfessorCreated), acked: &acked, nacked: &nacked}
	consumer.process(context.Background(), rec.toDelivery())

	if acked.Load() != 1 || graph.calls != 0 {
		t.Fatalf("ack=%d grafo=%d; esperava ack sem escrita", acked.Load(), graph.calls)
	}
}

func TestProcessFalhaDeterministicaRejeita(t *testing.T) {
	translator := &fakeTranslator{err: errors.New("sem tradutor")}
	graph := &fakeGraphUpdater{}
	consumer, metrics := testConsumer(translator, graph)

	var acked, nacked atomic.Int64
	rec := &recordingDelivery{body: testEnvelope(t, graph_events.ProfessorCreated), acked: &acked, nacked: &nacked}
	consumer.process(context.Background(), rec.toDelivery())

	if acked.Load() != 0 {
		t.Fatal("ack indevido em falha determinística")
	}
	if nacked.Load() != 1 || len(rec.requeued) != 1 || rec.requeued[0] {
		t.Fatalf("esperava 1 nack sem requeue; obtido %v", rec.requeued)
	}
	if metrics.Snapshot().Failed != 1 || metrics.Snapshot().Rejected != 1 {
		t.Fatal("métricas de falha/DLQ não contabilizadas")
	}
}

func TestProcessEnvelopeInvalidoRejeita(t *testing.T) {
	translator := &fakeTranslator{update: "INSERT DATA {}"}
	graph := &fakeGraphUpdater{}
	consumer, _ := testConsumer(translator, graph)

	var acked, nacked atomic.Int64
	rec := &recordingDelivery{body: []byte("{invalid"), acked: &acked, nacked: &nacked}
	consumer.process(context.Background(), rec.toDelivery())

	if acked.Load() != 0 || nacked.Load() != 1 || rec.requeued[0] {
		t.Fatal("envelope inválido deve rejeitar sem requeue")
	}
	if translator.calls != 0 || graph.calls != 0 {
		t.Fatal("tradutor/grafo não devem ser chamados com envelope inválido")
	}
}

func TestProcessTransitoriaReenfileiraComBackoff(t *testing.T) {
	translator := &fakeTranslator{update: "INSERT DATA {}"}
	graph := &fakeGraphUpdater{err: errors.New("fuseki fora")}
	consumer, _ := testConsumer(translator, graph)
	consumer.retryBase = time.Millisecond

	var acked, nacked atomic.Int64
	rec := &recordingDelivery{body: testEnvelope(t, graph_events.ProfessorCreated), acked: &acked, nacked: &nacked}
	consumer.process(context.Background(), rec.toDelivery())

	if acked.Load() != 0 || nacked.Load() != 1 || !rec.requeued[0] {
		t.Fatal("falha transitória deve nack com requeue")
	}
}

func TestProcessDisjuntorDescartaParaDLQ(t *testing.T) {
	translator := &fakeTranslator{update: "INSERT DATA {}"}
	graph := &fakeGraphUpdater{err: errors.New("fuseki fora")}
	consumer, metrics := testConsumer(translator, graph)
	consumer.retryBase = time.Millisecond
	consumer.config.MaxAttempts = 2

	process := func() (acked, nacked int64, requeue *bool) {
		var a, n atomic.Int64
		rec := &recordingDelivery{body: testEnvelope(t, graph_events.ProfessorCreated), acked: &a, nacked: &n}
		consumer.process(context.Background(), rec.toDelivery())
		var r *bool
		if len(rec.requeued) > 0 {
			r = &rec.requeued[0]
		}
		return a.Load(), n.Load(), r
	}

	// 1ª falha transitória: requeue.
	_, _, r := process()
	if r == nil || !*r {
		t.Fatal("1ª falha deveria reenfileirar")
	}
	// 2ª falha consecutiva atinge MaxAttempts=2: descarta sem requeue.
	_, _, r = process()
	if r == nil || *r {
		t.Fatal("2ª falha consecutiva deveria descartar para DLQ")
	}
	if metrics.Snapshot().Rejected != 1 {
		t.Fatal("rejeição para DLQ não contabilizada")
	}
	// Sucesso zera o contador: próxima falha volta a reenfileirar.
	graph.err = nil
	var a, n atomic.Int64
	rec := &recordingDelivery{body: testEnvelope(t, graph_events.ProfessorCreated), acked: &a, nacked: &n}
	consumer.process(context.Background(), rec.toDelivery())
	if a.Load() != 1 {
		t.Fatal("sucesso após disjuntor deveria dar ack")
	}
	graph.err = errors.New("fuseki fora")
	_, _, r = process()
	if r == nil || !*r {
		t.Fatal("contador deveria ter zerado após sucesso")
	}
}
