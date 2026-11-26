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
	BackfillTestGraph = "urn:bussola:test-search"

	BackfillProductionGraph = "urn:bussola:search"
)

type BackfillSource interface {
	OrganizationEvents(ctx context.Context) ([]graph_events.Event, error)
	OrganizationalUnitEvents(ctx context.Context) ([]graph_events.Event, error)
	AcademicTermEvents(ctx context.Context) ([]graph_events.Event, error)
	ProfessorEvents(ctx context.Context) ([]graph_events.Event, error)
	AvailabilityEvents(ctx context.Context) ([]graph_events.Event, error)
	ThemeEvents(ctx context.Context) ([]graph_events.Event, error)
	CourseEvents(ctx context.Context) ([]graph_events.Event, error)
	LattesCurriculumEvents(ctx context.Context) ([]graph_events.Event, error)
	PublicationEvents(ctx context.Context) ([]graph_events.Event, error)
}

type BackfillStats struct {
	Events      int
	Updates     int
	ByAggregate map[graph_events.AggregateType]int
}

type Backfill struct {
	source     BackfillSource
	translator Translator
	graph      graphUpdater
	logger     *log.Logger
	graphIRI   string
}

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
		{"course", b.source.CourseEvents},
		{"professor_lattes_curriculum", b.source.LattesCurriculumEvents},
		{"professor_publication", b.source.PublicationEvents},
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
