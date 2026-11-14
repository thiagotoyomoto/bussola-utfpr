// Package reconcile expõe o lado "esperado" da reconciliação Postgres × grafo.
//
// O reconciliador (módulo graph desta API) compara o que deveria existir — lido aqui,
// no dono do banco — com o que existe no Fuseki, e pede reparo pelos mesmos
// endpoints. Nenhum outro serviço conecta neste banco: o snapshot sai por
// GET e o reparo entra por POST, ambos sob RequireRole(admin).
//
// O SQL de snapshot espelha o BackfillStore do graph-writer
// (services/api/internal/graphwriter/backfill_postgres.go): mesmas tabelas, mesmos
// filtros de remoção lógica e mesma desnormalização (tipo da unidade,
// áreas do currículo). Os dois precisam evoluir juntos; a diferença
// intencional é que aqui cada agregado tem também a variante por chave,
// usada pelo reparo.
package reconcile

import (
	"errors"
	"fmt"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

// ErrNotFound indica chave ausente ou inativa (equivale a 404).
var ErrNotFound = errors.New("reconcile: entidade não encontrada")

// ErrInvalidInput indica agregado, chave ou event_type inválidos (equivale a 400).
var ErrInvalidInput = errors.New("reconcile: entrada inválida")

// Aggregates lista os agregados com snapshot, na ordem de dependência do
// grafo (pais antes dos filhos), igual ao reconcileSteps do graph-writer.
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

// ParseAggregate valida o parâmetro ?aggregate= / campo "aggregate".
func ParseAggregate(raw string) (graph_events.AggregateType, error) {
	aggregate := graph_events.AggregateType(raw)
	for _, allowed := range Aggregates() {
		if aggregate == allowed {
			return aggregate, nil
		}
	}
	return "", fmt.Errorf("%w: agregado %q desconhecido", ErrInvalidInput, raw)
}
