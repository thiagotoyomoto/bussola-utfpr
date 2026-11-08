package domain

import "context"

// Graph é a porta de consulta ao grafo de conhecimento.
//
// A implementação concreta (graph.Fuseki) é injetada no caso de uso; o módulo
// de busca não acessa o Postgres nem os módulos registry/lattes.
type Graph interface {
	SearchProfessors(ctx context.Context, filters Filters, page Page) (Result, error)
}
