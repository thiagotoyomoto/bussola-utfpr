package domain

import "context"

type Graph interface {
	SearchProfessors(ctx context.Context, filters Filters, page Page) (Result, error)

	ResolveFilterGraph(ctx context.Context, filters Filters, professors []Professor) (FilterGraph, error)
}
