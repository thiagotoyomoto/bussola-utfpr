package consumer

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

func knowledgeAreaEnvelope(t *testing.T, aggregateType graph_events.AggregateType) []byte {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	now := time.Now().UTC().Truncate(time.Second)
	data := graph_events.KnowledgeAreaData{
		ID:         id,
		Name:       "Ciências Exatas e da Terra",
		Normalized: "ciencias-exatas-e-da-terra",
		Path:       "ciencias-exatas-e-da-terra",
		Level:      1,
		UpdatedAt:  &now,
	}
	dataJSON, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	envelope := graph_events.Envelope{
		EventID:      uuid.Must(uuid.NewV7()),
		EventVersion: graph_events.EventVersion,
		EventType:    graph_events.KnowledgeAreaUpserted,
		OccurredAt:   *data.UpdatedAt,
		Producer:     graph_events.Producer,
		Aggregate:    graph_events.Aggregate{Type: aggregateType, ID: id},
		Data:         dataJSON,
	}
	payload, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestDecodeKnowledgeAreaValid(t *testing.T) {
	body := knowledgeAreaEnvelope(t, graph_events.AggregateKnowledgeArea)
	area, err := decodeKnowledgeArea(body, "bussola.lattes.knowledge_area")
	if err != nil {
		t.Fatalf("decodeKnowledgeArea: %v", err)
	}
	if area.Name != "Ciências Exatas e da Terra" || area.Level != 1 {
		t.Fatalf("área decodificada inesperada: %+v", area)
	}
	if area.ParentID != nil {
		t.Fatalf("parent_id deveria ser nulo para o payload de teste")
	}
}

func TestDecodeKnowledgeAreaRejectsOtherAggregate(t *testing.T) {
	body := knowledgeAreaEnvelope(t, graph_events.AggregateProfessor)
	if _, err := decodeKnowledgeArea(body, "bussola.registry.professor"); err == nil {
		t.Fatal("esperava erro para aggregate diverso de knowledge_area")
	}
}

func TestDecodeKnowledgeAreaRejectsInvalidBody(t *testing.T) {
	if _, err := decodeKnowledgeArea([]byte("{invalido"), "bussola.lattes.knowledge_area"); err == nil {
		t.Fatal("esperava erro para corpo inválido")
	}
}
