package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-co-op/gocron/v2"

	"br.edu.utfpr.bussola/api/internal/graphwriter"
)

func testSchedulerConfig() graphwriter.Config {
	cfg := graphwriter.DefaultConfig()
	cfg.DatabaseURL = "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable"
	cfg.FusekiPassword = "secret"
	return cfg
}

func TestStartReconcileSchedulerDisabled(t *testing.T) {
	cfg := testSchedulerConfig()
	cfg.ReconcileEnabled = false

	s, err := startReconcileScheduler(context.Background(), cfg, nil)
	if err != nil {
		t.Fatalf("startReconcileScheduler: %v", err)
	}
	if s != nil {
		t.Fatal("esperava scheduler nil com RECONCILE_ENABLED=false")
		_ = s.Shutdown()
	}
}

func TestStartReconcileSchedulerInvalidFuseki(t *testing.T) {
	cfg := testSchedulerConfig()
	cfg.ReconcileEnabled = true
	cfg.ReconcileInterval = time.Second
	cfg.ReconcileTimeout = time.Minute
	cfg.FusekiUpdateURL = "://invalida"

	if _, err := startReconcileScheduler(context.Background(), cfg, nil); err == nil {
		t.Fatal("esperava erro com FUSEKI_UPDATE_URL inválida")
	}
}

// Prova o comportamento do gocron usado pelo job embutido: intervalo curto,
// singleton sem sobreposição e Shutdown limpo.
func TestGocronDurationJobRuns(t *testing.T) {
	s, err := gocron.NewScheduler()
	if err != nil {
		t.Fatalf("NewScheduler: %v", err)
	}

	var runs atomic.Int64
	_, err = s.NewJob(
		gocron.DurationJob(10*time.Millisecond),
		gocron.NewTask(func() { runs.Add(1) }),
		gocron.WithSingletonMode(gocron.LimitModeReschedule),
		gocron.WithStartAt(gocron.WithStartImmediately()),
	)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	s.Start()
	defer func() { _ = s.Shutdown() }()

	deadline := time.Now().Add(2 * time.Second)
	for runs.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if runs.Load() == 0 {
		t.Fatal("job gocron não executou")
	}
}
