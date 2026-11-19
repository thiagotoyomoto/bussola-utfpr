package reconcile

import (
	"errors"
	"fmt"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

var ErrNotFound = errors.New("reconcile: entidade não encontrada")

var ErrInvalidInput = errors.New("reconcile: entrada inválida")

func Aggregates() []graph_events.AggregateType {
	return []graph_events.AggregateType{
		graph_events.AggregateOrganization,
		graph_events.AggregateOrganizationalUnit,
		graph_events.AggregateAcademicTerm,
		graph_events.AggregateProfessor,
		graph_events.AggregateProfessorAvailability,
		graph_events.AggregateTccTheme,
		graph_events.AggregateProfessorLattesIdentity,
		graph_events.AggregateProfessorLattesCurriculum,
	}
}

func ParseAggregate(raw string) (graph_events.AggregateType, error) {
	aggregate := graph_events.AggregateType(raw)
	for _, allowed := range Aggregates() {
		if aggregate == allowed {
			return aggregate, nil
		}
	}
	return "", fmt.Errorf("%w: agregado %q desconhecido", ErrInvalidInput, raw)
}
