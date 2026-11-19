package graphwriter

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

const (
	// BackfillTestGraph é o grafo temporário usado na primeira execução do
	// backfill. Ele é isolado de urn:bussola:search e pode ser apagado e
	// recriado à vontade durante a validação.
	BackfillTestGraph = "urn:bussola:test-search"

	// BackfillProductionGraph é o grafo consumido por GET /search/v1. O backfill
	// só deve apontar para ele depois de validar o resultado no grafo de teste
	// (fixture data/examples/search.ttl + integration_test.go).
	BackfillProductionGraph = "urn:bussola:search"
)

// BackfillSource carrega os snapshots ativos do Postgres em ordem de
// dependência. Cada método devolve eventos já validados, construídos com os
// mesmos construtores usados pelos writes transacionais — a única diferença é
// que o backfill usa <Aggregate>Created (ou <Aggregate>Upserted, nos agregados
// Lattes) em vez de reproduzir o histórico de updates.
//
// A interface existe para que o passo de escrita no grafo seja testável sem
// Postgres. O adapter real é BackfillStore (backfill_postgres.go).
type BackfillSource interface {
	OrganizationEvents(ctx context.Context) ([]graph_events.Event, error)
	OrganizationalUnitEvents(ctx context.Context) ([]graph_events.Event, error)
	AcademicTermEvents(ctx context.Context) ([]graph_events.Event, error)
	ProfessorEvents(ctx context.Context) ([]graph_events.Event, error)
	AvailabilityEvents(ctx context.Context) ([]graph_events.Event, error)
	ThemeEvents(ctx context.Context) ([]graph_events.Event, error)
	LattesIdentityEvents(ctx context.Context) ([]graph_events.Event, error)
	LattesCurriculumEvents(ctx context.Context) ([]graph_events.Event, error)
}

// BackfillStats resume o que foi aplicado. Events é o total de eventos
// processados; Updates é quantas operações SPARQL não vazias foram enviadas ao
// Fuseki. ByAggregate permite comparar a contagem por tipo com as tabelas do
// Postgres durante a validação manual.
type BackfillStats struct {
	Events      int
	Updates     int
	ByAggregate map[graph_events.AggregateType]int
}

// Backfill hidrata um grafo vazio a partir do Postgres. Ele reutiliza o mesmo
// SPARQLTranslator do worker (task 06) e escreve exclusivamente por
// Translator + graphUpdater: nunca monta triplas ou acessa o Fuseki por fora do
// tradutor.
//
// O backfill é idempotente para o estado ativo. Todos os upserts do tradutor
// começam removendo as triplas controladas pelo agregado antes do INSERT DATA,
// portanto repetir a operação sobre um grafo já hidratado converge para o mesmo
// estado enquanto as linhas continuarem existindo. Remoções lógicas não são
// propagadas por esta carga inicial: depois do cutover elas são tratadas pelos
// eventos Deleted e pelo reconciliador.
//
// Os eventos não são gravados em graph_events: o backfill é uma operação
// pontual de carga inicial. Depois do cutover, a sincronização contínua usa a
// tabela de eventos e o Worker.
type Backfill struct {
	source     BackfillSource
	translator Translator
	graph      graphUpdater
	logger     *log.Logger
	graphIRI   string
}

// NewBackfill monta a operação. logger nil usa log.Default.
func NewBackfill(
	source BackfillSource,
	translator Translator,
	graph graphUpdater,
	logger *log.Logger,
	graphIRI string,
) (*Backfill, error) {
	if source == nil {
		return nil, errors.New("graph-writer: backfill sem fonte de dados")
	}
	if translator == nil {
		return nil, errors.New("graph-writer: backfill sem tradutor")
	}
	if graph == nil {
		return nil, errors.New("graph-writer: backfill sem cliente do Fuseki")
	}
	if err := validateGraphIRI(graphIRI); err != nil {
		return nil, fmt.Errorf("graph-writer: grafo do backfill inválido: %w", err)
	}
	if logger == nil {
		logger = log.Default()
	}
	return &Backfill{
		source:     source,
		translator: translator,
		graph:      graph,
		logger:     logger,
		graphIRI:   graphIRI,
	}, nil
}

// Run percorre os agregados na ordem de dependência:
//
//	organização → unidades organizacionais → períodos letivos → professores →
//	disponibilidades → temas → identidade Lattes → currículo/áreas Lattes.
//
// A ordem garante que os IRIs referenciados (organização, unidade, período,
// professor, áreas) já existam quando os agregados dependentes são escritos.
// Uma falha interrompe a execução; como cada update é idempotente, a operação
// pode ser repetida do início após corrigir a causa.
func (b *Backfill) Run(ctx context.Context) (BackfillStats, error) {
	stats := BackfillStats{ByAggregate: make(map[graph_events.AggregateType]int)}

	steps := []struct {
		name string
		load func(context.Context) ([]graph_events.Event, error)
	}{
		{"organization", b.source.OrganizationEvents},
		{"organizational_unit", b.source.OrganizationalUnitEvents},
		{"academic_term", b.source.AcademicTermEvents},
		{"professor", b.source.ProfessorEvents},
		{"professor_availability", b.source.AvailabilityEvents},
		{"tcc_theme", b.source.ThemeEvents},
		{"professor_lattes_identity", b.source.LattesIdentityEvents},
		{"professor_lattes_curriculum", b.source.LattesCurriculumEvents},
	}

	for _, step := range steps {
		if err := ctx.Err(); err != nil {
			return stats, err
		}

		events, err := step.load(ctx)
		if err != nil {
			return stats, fmt.Errorf("graph-writer: backfill %s: carregar Postgres: %w", step.name, err)
		}

		b.logger.Printf("graph-writer: backfill %s: %d registro(s)", step.name, len(events))
		for index, event := range events {
			if err := ctx.Err(); err != nil {
				return stats, err
			}
			applied, err := b.apply(ctx, event)
			if err != nil {
				return stats, fmt.Errorf("graph-writer: backfill %s evento %d/%d: %w", step.name, index+1, len(events), err)
			}
			if applied {
				stats.Updates++
			}
			stats.Events++
			stats.ByAggregate[event.AggregateType]++
		}
		b.logger.Printf("graph-writer: backfill %s: concluído", step.name)
	}

	b.logger.Printf(
		"graph-writer: backfill concluído no grafo %s: %d evento(s), %d update(s)",
		b.graphIRI, stats.Events, stats.Updates,
	)
	return stats, nil
}

// apply traduz um evento e escreve o resultado no grafo alvo. Eventos sem
// triplas (por exemplo, um catálogo interno) são aceitos e não geram request.
// O booleano informa se houve update efetivamente enviado.
func (b *Backfill) apply(ctx context.Context, event graph_events.Event) (bool, error) {
	update, err := b.translator.Translate(event, b.graphIRI)
	if err != nil {
		return false, fmt.Errorf("traduzir %s: %w", event.EventType, err)
	}
	if strings.TrimSpace(update) == "" {
		return false, nil
	}
	if err := b.graph.Update(ctx, update); err != nil {
		return false, fmt.Errorf("aplicar %s: %w", event.EventType, err)
	}
	return true, nil
}
