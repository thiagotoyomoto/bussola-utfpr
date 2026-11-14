package graphwriter

import (
	"sync/atomic"
	"time"
)

// Metrics mantém os contadores do processo. São incrementados apenas pelo
// consumidor; /metrics os expõe em texto Prometheus. Não há consulta ao
// banco: o estado da fila vive no broker (profundidade das filas e DLQs no
// RabbitMQ + reconcile periódica).
type Metrics struct {
	delivered    atomic.Uint64
	redelivered  atomic.Uint64
	applied      atomic.Uint64
	failed       atomic.Uint64
	requeued     atomic.Uint64
	rejected     atomic.Uint64
	brokerErrors atomic.Uint64

	lastDeliveryUnix atomic.Int64
	lastAppliedUnix  atomic.Int64
}

// MetricsSnapshot é uma leitura consistente dos contadores em memória.
type MetricsSnapshot struct {
	Delivered    uint64
	Redelivered  uint64
	Applied      uint64
	Failed       uint64
	Requeued     uint64
	Rejected     uint64
	BrokerErrors uint64

	LastDelivery time.Time
	LastApplied  time.Time
}

// NewMetrics cria o conjunto de contadores.
func NewMetrics() *Metrics {
	return &Metrics{}
}

func (m *Metrics) recordDelivery(redelivered bool) {
	m.delivered.Add(1)
	if redelivered {
		m.redelivered.Add(1)
	}
	m.lastDeliveryUnix.Store(time.Now().Unix())
}

func (m *Metrics) recordApplied() {
	m.applied.Add(1)
	m.lastAppliedUnix.Store(time.Now().Unix())
}

// recordFailure conta eventos descartados para a DLQ (falha determinística
// ou disjuntor de transitórias).
func (m *Metrics) recordFailure() {
	m.failed.Add(1)
}

func (m *Metrics) recordRequeue() {
	m.requeued.Add(1)
}

func (m *Metrics) recordRejected() {
	m.rejected.Add(1)
}

func (m *Metrics) recordBrokerError() {
	m.brokerErrors.Add(1)
}

// Snapshot devolve os contadores e os instantes da última entrega/aplicação.
func (m *Metrics) Snapshot() MetricsSnapshot {
	return MetricsSnapshot{
		Delivered:    m.delivered.Load(),
		Redelivered:  m.redelivered.Load(),
		Applied:      m.applied.Load(),
		Failed:       m.failed.Load(),
		Requeued:     m.requeued.Load(),
		Rejected:     m.rejected.Load(),
		BrokerErrors: m.brokerErrors.Load(),
		LastDelivery: unixTime(m.lastDeliveryUnix.Load()),
		LastApplied:  unixTime(m.lastAppliedUnix.Load()),
	}
}

func unixTime(seconds int64) time.Time {
	if seconds == 0 {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}
