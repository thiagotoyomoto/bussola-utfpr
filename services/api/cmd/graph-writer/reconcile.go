package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graphwriter"
)

type reconcileCLIOptions struct {
	Graph    string
	Repair   bool
	Interval time.Duration
	Metrics  bool
}

func runReconcile(
	ctx context.Context,
	cfg graphwriter.Config,
	pool *pgxpool.Pool,
	opts reconcileCLIOptions,
) error {
	if opts.Graph == "" {
		opts.Graph = cfg.Graph
	}
	if opts.Graph == graphwriter.BackfillProductionGraph {
		log.Printf(
			"graph-writer: reconcile apontado para o grafo de produção %s; "+
				"reparos só afetam entidades ausentes/desatualizadas e órfãos não são apagados",
			opts.Graph,
		)
	}

	queryURL, err := graphwriter.DeriveQueryURL(cfg.FusekiUpdateURL)
	if err != nil {
		return err
	}
	graphSource, err := graphwriter.NewFusekiGraphSource(
		queryURL, cfg.FusekiUsername, cfg.FusekiPassword, cfg.FusekiTimeout,
	)
	if err != nil {
		return err
	}

	reconciler, err := graphwriter.NewReconciler(
		graphwriter.NewBackfillStore(pool),
		graphSource,
		graphwriter.NewReconcileStore(pool),
		log.Default(),
	)
	if err != nil {
		return err
	}

	runOnce := func() error {
		report, err := reconciler.Run(ctx, graphwriter.ReconcileOptions{
			Graph:  opts.Graph,
			Repair: opts.Repair,
		})
		if opts.Metrics {
			if metricErr := report.WriteMetrics(os.Stdout); metricErr != nil {
				return metricErr
			}
		}
		if err != nil {
			return err
		}

		if report.OK() {
			log.Printf(
				"graph-writer: reconcile sem divergências no grafo %s (reparados=%d)",
				report.Graph, report.Repaired,
			)
			return nil
		}

		for _, difference := range report.Differences() {
			log.Printf("graph-writer: reconcile divergência: %s", difference)
		}
		if report.Repaired > 0 {
			log.Printf(
				"graph-writer: reconcile reemitiu %d evento(s) no outbox; "+
					"aguarde o consumidor AMQP aplicar no grafo",
				report.Repaired,
			)
		}
		log.Printf(
			"graph-writer: reconcile encontrou divergências no grafo %s; "+
				"órfãos do grafo são apenas reportados e exigem intervenção manual (ver README)",
			report.Graph,
		)
		return nil
	}

	if opts.Interval <= 0 {
		return runOnce()
	}

	log.Printf(
		"graph-writer: reconcile agendado a cada %s no grafo %s (repair=%t)",
		opts.Interval, opts.Graph, opts.Repair,
	)
	ticker := time.NewTicker(opts.Interval)
	defer ticker.Stop()

	for {
		if err := runOnce(); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			log.Printf("graph-writer: reconcile falhou: %v", err)
		}
		select {
		case <-ctx.Done():
			log.Printf("graph-writer: reconcile encerrado por sinal")
			return nil
		case <-ticker.C:
		}
	}
}
