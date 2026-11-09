package graphwriter

import (
	"sync/atomic"
	"time"
)

// Metrics mantém os contadores do processo. Eles são incrementados apenas pelo
// worker; o /metrics também consulta o Postgres para o lag e os contadores de
// estado atuais.
type Metrics struct {
	claimed    atomic.Uint64
	applied    atomic.Uint64
	failed     atomic.Uint64
	pollErrors atomic.Uint64

	lastPollUnix    atomic.Int64
	lastAppliedUnix atomic.Int64
}

// MetricsSnapshot é uma leitura consistente dos contadores em memória.
type MetricsSnapshot struct {
	Claimed     uint64
	Applied     uint64
	Failed      uint64
	PollErrors  uint64
	LastPoll    time.Time
	LastApplied time.Time
}

// NewMetrics cria o conjunto de contadores.
func NewMetrics() *Metrics {
	return &Metrics{}
}

func (m *Metrics) recordClaim(count int) {
	if count <= 0 {
		return
	}
	m.claimed.Add(uint64(count))
}

func (m *Metrics) recordApplied() {
	m.applied.Add(1)
	m.lastAppliedUnix.Store(time.Now().Unix())
}

func (m *Metrics) recordFailure() {
	m.failed.Add(1)
}

func (m *Metrics) recordPollError() {
	m.pollErrors.Add(1)
}

func (m *Metrics) recordPoll() {
	m.lastPollUnix.Store(time.Now().Unix())
}

// Snapshot devolve os contadores e os instantes da última rodada/aplicação.
func (m *Metrics) Snapshot() MetricsSnapshot {
	return MetricsSnapshot{
		Claimed:     m.claimed.Load(),
		Applied:     m.applied.Load(),
		Failed:      m.failed.Load(),
		PollErrors:  m.pollErrors.Load(),
		LastPoll:    unixTime(m.lastPollUnix.Load()),
		LastApplied: unixTime(m.lastAppliedUnix.Load()),
	}
}

func unixTime(seconds int64) time.Time {
	if seconds == 0 {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}
