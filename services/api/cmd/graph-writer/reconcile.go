package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graphwriter"
)

// reconcileCLIOptions controla a execução do reconciliador em 2 níveis.
//
// O comando é de uso manual e agendado (cron/systemd 1x/dia). A reparação
// reemite eventos em graph_events e depende do Worker para aplicar; órfãos do
// grafo são reportados, nunca apagados automaticamente.
type reconcileCLIOptions struct {
	Graph    string
	Repair   bool
	Interval time.Duration
	Metrics  bool
}

// runReconcile monta a reconciliação contra o grafo configurado. Com Interval
// zero executa uma vez e encerra; com Interval positivo repete até receber
// sinal, permitindo agendamento dentro do próprio processo.
//
// Uso:
//
//	graph-writer --reconcile
//	    uma execução com reparo não destrutivo (Created/Updated) e log por tipo.
//
//	graph-writer --reconcile --reconcile-repair=false
//	    somente leitura: reporta divergências sem gravar em graph_events.
//
//	graph-writer --reconcile --reconcile-graph urn:bussola:test-search
//	    valida o reconciliador no grafo temporário antes do cutover.
//
//	graph-writer --reconcile --reconcile-interval 24h --reconcile-metrics
//	    execução agendada diária com métricas Prometheus em stdout.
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
				"graph-writer: reconcile reemitiu %d evento(s) em graph_events; "+
					"aguarde o polling (GRAPH_EVENTS_POLL_INTERVAL) aplicar no grafo",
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
