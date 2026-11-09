package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graphwriter"
)

// backfillOptions controla a execução pontual de hidratação do grafo. Por
// padrão o alvo é urn:bussola:test-search: o grafo de produção só é aceito
// quando informado explicitamente em --backfill-graph, depois de validar o
// resultado no grafo temporário.
type backfillOptions struct {
	Graph  string
	Verify bool
}

// runBackfill lê o Postgres, traduz cada snapshot com o mesmo tradutor do
// worker e escreve no grafo alvo via SPARQL Update. Eventos não são gravados em
// graph_events: esta é a carga inicial, anterior ao cutover do polling.
//
// Uso:
//
//	graph-writer --backfill
//	    hidrata urn:bussola:test-search e compara as contagens por tipo.
//
//	graph-writer --backfill --backfill-graph urn:bussola:search
//	    repete a hidratação no grafo de produção, somente após validar o
//	    grafo temporário com data/examples/search.ttl e o integration_test.go.
//
//	graph-writer --backfill --backfill-verify=false
//	    pula a verificação de contagens (útil quando o endpoint /query está
//	    indisponível mas /update responde).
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

// logBackfillComparison registra as contagens Postgres × grafo por tipo para
// auditoria da hidratação.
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
		{"professor_lattes_identity", comparison.LattesIdentities},
		{"professor_lattes_curriculum", comparison.LattesCurriculums},
	}
	for _, check := range checks {
		log.Printf(
			"graph-writer: backfill %s: postgres=%d grafo=%d",
			check.name, check.count.Postgres, check.count.Graph,
		)
	}
}
