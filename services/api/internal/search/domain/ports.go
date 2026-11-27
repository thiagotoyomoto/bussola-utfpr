package domain

import "context"

type Graph interface {
	SearchProfessors(ctx context.Context, filters Filters, page Page) (Result, error)

	ResolveFilterGraph(ctx context.Context, filters Filters, professors []Professor) (FilterGraph, error)
}

// PublicationTitleStore resolve o filtro textual publication.title nos
// professores ranqueados por relevância BM25 sobre o título das publicações.
type PublicationTitleStore interface {
	MatchProfessors(ctx context.Context, title string) ([]PublicationTitleMatch, error)
}

// ThemeNameStore resolve o filtro textual theme.name nos professores
// ranqueados por relevância BM25 sobre o título dos temas de TCC.
type ThemeNameStore interface {
	MatchProfessors(ctx context.Context, name string) ([]ThemeNameMatch, error)
}
