package main

import (
	"context"
	"fmt"
	"log"

	"github.com/go-co-op/gocron/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graphwriter"
)

func newScheduledReconciler(
	cfg graphwriter.Config,
	pool *pgxpool.Pool,
) (*graphwriter.Reconciler, error) {
	queryURL, err := graphwriter.DeriveQueryURL(cfg.FusekiUpdateURL)
	if err != nil {
		return nil, err
	}
	graphSource, err := graphwriter.NewFusekiGraphSource(
		queryURL, cfg.FusekiUsername, cfg.FusekiPassword, cfg.FusekiTimeout,
	)
	if err != nil {
		return nil, err
	}
	return graphwriter.NewReconciler(
		graphwriter.NewBackfillStore(pool),
		graphSource,
		graphwriter.NewReconcileStore(pool),
		log.Default(),
	)
}

func logScheduledReport(report graphwriter.ReconcileReport) {
	if report.OK() {
		log.Printf(
			"graph-writer: reconcile agendado sem divergências no grafo %s (reparados=%d)",
			report.Graph, report.Repaired,
		)
		return
	}
	for _, difference := range report.Differences() {
		log.Printf("graph-writer: reconcile agendado divergência: %s", difference)
	}
	if report.Repaired > 0 {
		log.Printf(
			"graph-writer: reconcile agendado reemitiu %d evento(s) no outbox",
			report.Repaired,
		)
	}
}

func startReconcileScheduler(
	parent context.Context,
	cfg graphwriter.Config,
	pool *pgxpool.Pool,
) (gocron.Scheduler, error) {
	if !cfg.ReconcileEnabled {
		return nil, nil
	}
	graph := cfg.ReconcileGraphResolved()

	reconciler, err := newScheduledReconciler(cfg, pool)
	if err != nil {
		return nil, fmt.Errorf("graph-writer: montar reconciliador agendado: %w", err)
	}

	scheduler, err := gocron.NewScheduler()
	if err != nil {
		return nil, fmt.Errorf("graph-writer: criar scheduler: %w", err)
	}

	_, err = scheduler.NewJob(
		gocron.DurationJob(cfg.ReconcileInterval),
		gocron.NewTask(
			func(ctx context.Context) {
				runCtx, cancel := context.WithTimeout(ctx, cfg.ReconcileTimeout)
				defer cancel()
				report, runErr := reconciler.Run(runCtx, graphwriter.ReconcileOptions{
					Graph:  graph,
					Repair: cfg.ReconcileRepair,
				})
				if runErr != nil {
					if parent.Err() != nil || runCtx.Err() == context.Canceled {
						return
					}
					log.Printf("graph-writer: reconcile agendado falhou: %v", runErr)
					return
				}
				logScheduledReport(report)
			},
		),
		gocron.WithSingletonMode(gocron.LimitModeReschedule),
		gocron.WithStartAt(gocron.WithStartImmediately()),
		gocron.WithName("graph-writer-reconcile"),
	)
	if err != nil {
		_ = scheduler.Shutdown()
		return nil, fmt.Errorf("graph-writer: registrar job de reconciliação: %w", err)
	}

	scheduler.Start()
	log.Printf(
		"graph-writer: reconcile agendado a cada %s no grafo %s (repair=%t, timeout=%s)",
		cfg.ReconcileInterval, graph, cfg.ReconcileRepair, cfg.ReconcileTimeout,
	)
	return scheduler, nil
}
