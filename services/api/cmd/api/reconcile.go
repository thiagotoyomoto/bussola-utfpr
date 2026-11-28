package main

import (
	"context"
	"flag"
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

func runReconcileCommand(args []string) error {
	flags := flag.NewFlagSet("api reconcile", flag.ContinueOnError)
	// Compat com a forma antiga (`graph-writer --reconcile ...`): ignorada,
	// o subcomando já seleciona o modo.
	flags.Bool("reconcile", false, "compat: selecionado pelo subcomando reconcile")
	graph := flags.String(
		"reconcile-graph", "",
		"grafo alvo da reconciliação; vazio usa SEARCH_GRAPH (o mesmo consumido por GET /search/v1)",
	)
	repair := flags.Bool(
		"reconcile-repair", true,
		"reemite Created/Updated para entidades ausentes/desatualizadas; órfãos nunca são apagados automaticamente",
	)
	interval := flags.Duration(
		"reconcile-interval", 0,
		"intervalo entre execuções agendadas; 0 executa uma vez (uso típico: cron 1x/dia)",
	)
	metrics := flags.Bool(
		"reconcile-metrics", false,
		"imprime as métricas da reconciliação no formato Prometheus em stdout",
	)
	if err := flags.Parse(args); err != nil {
		return err
	}

	cfg, err := graphwriter.ConfigFromEnv()
	if err != nil {
		return err
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	pingCtx, cancelPing := context.WithTimeout(ctx, 10*time.Second)
	err = pool.Ping(pingCtx)
	cancelPing()
	if err != nil {
		return err
	}

	return runReconcile(ctx, cfg, pool, reconcileCLIOptions{
		Graph:    *graph,
		Repair:   *repair,
		Interval: *interval,
		Metrics:  *metrics,
	})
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
			opts.Graph,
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
