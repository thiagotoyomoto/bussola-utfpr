package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graphwriter"
	lattesstore "br.edu.utfpr.bussola/api/internal/lattes/store"
)

type backfillOptions struct {
	Graph  string
	Verify bool
}

func runBackfillCommand(args []string) error {
	flags := flag.NewFlagSet("api backfill", flag.ContinueOnError)
	// Compat com a forma antiga (`graph-writer --backfill ...`): ignorada,
	// o subcomando já seleciona o modo.
	flags.Bool("backfill", false, "compat: selecionado pelo subcomando backfill")
	graph := flags.String(
		"backfill-graph", graphwriter.BackfillTestGraph,
		"grafo alvo do backfill; use urn:bussola:search somente após validar o grafo de teste",
	)
	verify := flags.Bool(
		"backfill-verify", true,
		"após o backfill, compara contagens por tipo do Postgres com o grafo",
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

	graphClient, err := graphwriter.NewFusekiClient(graphwriter.FusekiConfig{
		UpdateURL: cfg.FusekiUpdateURL,
		Username:  cfg.FusekiUsername,
		Password:  cfg.FusekiPassword,
		Timeout:   cfg.FusekiTimeout,
	})
	if err != nil {
		return err
	}

	return runBackfill(ctx, cfg, pool, graphClient, backfillOptions{
		Graph:  *graph,
		Verify: *verify,
	})
}

func runBackfill(
	ctx context.Context,
	cfg graphwriter.Config,
	pool *pgxpool.Pool,
	graph *graphwriter.FusekiClient,
	opts backfillOptions,
) error {
	if strings.TrimSpace(opts.Graph) == "" {
		opts.Graph = graphwriter.BackfillTestGraph
	}
	if opts.Graph == graphwriter.BackfillProductionGraph {
		log.Printf(
			"graph-writer: ATENÇÃO backfill apontado para o grafo de produção %s; "+
				"confirme que a validação em %s foi concluída",
			opts.Graph, graphwriter.BackfillTestGraph,
		)
	}

	// Currículos gravados antes da normalização das publicações: reextrai as
	// publicações do JSONB `content` com o mesmo parser do SaveCurriculum e
	// substitui as linhas por professor. É idempotente (replace), então rodar
	// o backfill mais de uma vez mantém a contagem estável.
	persisted, err := lattesstore.NewPostgres(pool, nil).BackfillPublications(ctx)
	if err != nil {
		return err
	}
	log.Printf(
		"graph-writer: backfill professor_publication: %d currículo(s), %d publicação(ões) normalizada(s)",
		persisted.Curricula, persisted.Publications,
	)

	oriented, err := lattesstore.NewPostgres(pool, nil).BackfillOrientations(ctx)
	if err != nil {
		return err
	}
	log.Printf(
		"graph-writer: backfill professor_orientation: %d currículo(s), %d orientação(ões) normalizada(s)",
		oriented.Curricula, oriented.Orientations,
	)

	source := graphwriter.NewBackfillStore(pool)
	runner, err := graphwriter.NewBackfill(
		source,
		graphwriter.NewSPARQLTranslator(),
		graph,
		log.Default(),
		opts.Graph,
	)
	if err != nil {
		return err
	}

	stats, err := runner.Run(ctx)
	if err != nil {
		return err
	}
	log.Printf(
		"graph-writer: backfill finalizado em %s: %d evento(s), %d update(s)",
		opts.Graph, stats.Events, stats.Updates,
	)
	if opts.Graph == graphwriter.BackfillTestGraph {
		log.Printf(
			"graph-writer: confira o grafo temporário com data/examples/search.ttl e rode " +
				"TEST_FUSEKI_URL=<dataset> go test ./internal/search/graph -run TestFusekiIntegration -count=1 antes do cutover",
		)
	}

	if !opts.Verify {
		return nil
	}

	queryURL, err := graphwriter.DeriveQueryURL(cfg.FusekiUpdateURL)
	if err != nil {
		return err
	}
	verifier, err := graphwriter.NewBackfillVerifier(
		queryURL, cfg.FusekiUsername, cfg.FusekiPassword, cfg.FusekiTimeout,
	)
	if err != nil {
		return err
	}

	comparison, err := verifier.Verify(ctx, opts.Graph, source)
	if err != nil {
		return err
	}
	logBackfillComparison(comparison)
	if !comparison.OK() {
		return fmt.Errorf(
			"graph-writer: backfill divergente no grafo %s: %s",
			opts.Graph, strings.Join(comparison.Differences(), "; "),
		)
	}
	log.Printf("graph-writer: verificação do backfill concluída sem divergências")
	return nil
}

func logBackfillComparison(comparison graphwriter.BackfillComparison) {
	checks := []struct {
		name  string
		count graphwriter.BackfillCount
	}{
		{"organization", comparison.Organizations},
		{"organizational_unit", comparison.OrganizationalUnits},
		{"academic_term", comparison.AcademicTerms},
		{"professor", comparison.Professors},
		{"professor_availability", comparison.Availabilities},
		{"tcc_theme", comparison.Themes},
		{"knowledge_area", comparison.KnowledgeAreas},
		{"professor_lattes_curriculum", comparison.LattesCurriculums},
		{"professor_publication", comparison.Publications},
	}
	for _, check := range checks {
		log.Printf(
			"graph-writer: backfill %s: postgres=%d grafo=%d",
			check.name, check.count.Postgres, check.count.Graph,
		)
	}
}
