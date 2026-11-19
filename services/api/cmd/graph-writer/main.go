// Comando graph-writer consome o outbox via RabbitMQ e aplica os eventos no
// grafo do Fuseki.
//
// O consumo é sequencial com prefetch baixo e ack só após aplicar no Fuseki
// (at-least-once; o tradutor é idempotente). Falhas de decodificação/tradução
// descartam para a DLQ sem requeue; falhas do Fuseki devolvem com requeue e
// backoff. O /healthz e as métricas são operacionais.
//
// Com --backfill, o comando faz uma carga inicial única a partir das tabelas
// de domínio (sem iniciar o consumo), usando o mesmo tradutor. O alvo padrão é
// urn:bussola:test-search; urn:bussola:search só deve ser informado depois de
// validar o resultado no grafo temporário.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graphwriter"
)

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("graph-writer", flag.ContinueOnError)
	backfill := flags.Bool(
		"backfill", false,
		"hidrata um grafo a partir do Postgres e encerra (não inicia o consumo)",
	)
	backfillGraph := flags.String(
		"backfill-graph", graphwriter.BackfillTestGraph,
		"grafo alvo do backfill; use urn:bussola:search somente após validar o grafo de teste",
	)
	backfillVerify := flags.Bool(
		"backfill-verify", true,
		"após o backfill, compara contagens por tipo do Postgres com o grafo",
	)
	reconcile := flags.Bool(
		"reconcile", false,
		"compara o Postgres com o grafo em 2 níveis e encerra (ou repete a cada --reconcile-interval)",
	)
	reconcileGraph := flags.String(
		"reconcile-graph", "",
		"grafo alvo da reconciliação; vazio usa SEARCH_GRAPH (o mesmo consumido por GET /search/v1)",
	)
	reconcileRepair := flags.Bool(
		"reconcile-repair", true,
		"reemite Created/Updated para entidades ausentes/desatualizadas; órfãos nunca são apagados automaticamente",
	)
	reconcileInterval := flags.Duration(
		"reconcile-interval", 0,
		"intervalo entre execuções agendadas; 0 executa uma vez (uso típico: cron 1x/dia)",
	)
	reconcileMetrics := flags.Bool(
		"reconcile-metrics", false,
		"imprime as métricas da reconciliação no formato Prometheus em stdout",
	)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *backfill && *reconcile {
		return errors.New("graph-writer: use --backfill ou --reconcile, não os dois")
	}

	cfg, err := graphwriter.ConfigFromEnv()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// O pool serve ao backfill, ao reconcile pontual e ao scheduler embutido.
	// O consumo contínuo (AMQP) não toca no Postgres.
	var pool *pgxpool.Pool
	if *backfill || *reconcile || cfg.ReconcileEnabled {
		pool, err = pgxpool.New(ctx, cfg.DatabaseURL)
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
	}

	graphClient, err := graphwriter.NewFusekiClient(graphwriter.FusekiConfig{
		UpdateURL: cfg.FusekiUpdateURL,
		Username:  cfg.FusekiUsername,
		Password:  cfg.FusekiPassword,
		Timeout:   cfg.FusekiTimeout,
	})
	if err != nil {
		return err
	}

	if *backfill {
		return runBackfill(ctx, cfg, pool, graphClient, backfillOptions{
			Graph:  *backfillGraph,
			Verify: *backfillVerify,
		})
	}

	if *reconcile {
		return runReconcile(ctx, cfg, pool, reconcileCLIOptions{
			Graph:    *reconcileGraph,
			Repair:   *reconcileRepair,
			Interval: *reconcileInterval,
			Metrics:  *reconcileMetrics,
		})
	}

	metrics := graphwriter.NewMetrics()
	consumer := graphwriter.NewConsumer(
		graphwriter.NewSPARQLTranslator(),
		graphClient,
		metrics,
		log.Default(),
		graphwriter.ConsumerConfig{
			URL:         cfg.RabbitMQURL,
			Queues:      cfg.Queues,
			Prefetch:    cfg.Prefetch,
			MaxAttempts: cfg.MaxAttempts,
			Graph:       cfg.Graph,
		},
	)

	server := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           graphwriter.NewHandler(metrics, consumer.Connected),
		ReadHeaderTimeout: 5 * time.Second,
	}

	scheduler, err := startReconcileScheduler(ctx, cfg, pool)
	if err != nil {
		return err
	}
	if scheduler != nil {
		defer func() { _ = scheduler.Shutdown() }()
	}

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.ListenAndServe()
	}()

	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		_ = consumer.Run(ctx)
	}()

	log.Printf(
		"graph-writer: ativo (filas=%v, prefetch=%d, max_attempts=%d, grafo=%s, health=:%s, reconcile=%t)",
		cfg.Queues, cfg.Prefetch, cfg.MaxAttempts, cfg.Graph, cfg.HTTPPort, cfg.ReconcileEnabled,
	)

	select {
	case <-ctx.Done():
		log.Printf("graph-writer: sinal recebido, encerrando")
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			stop()
			return err
		}
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	_ = server.Shutdown(shutdownCtx)
	if scheduler != nil {
		_ = scheduler.Shutdown()
	}
	<-consumerDone
	return nil
}
