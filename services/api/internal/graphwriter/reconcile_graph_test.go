package graphwriter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFusekiGraphSourceSubjects(t *testing.T) {
	id := translatorProfessorID
	modified := translatorTestTime

	var receivedQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("método = %s; esperava POST", r.Method)
		}
		if user, password, ok := r.BasicAuth(); !ok || user != "service" || password != "secret" {
			t.Errorf("credenciais inválidas: %q/%q", user, password)
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		receivedQuery = r.PostForm.Get("query")

		w.Header().Set("Content-Type", "application/sparql-results+json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results": map[string]any{
				"bindings": []any{
					map[string]any{
						"s":        map[string]string{"type": "uri", "value": "urn:bussola:professor:" + id.String()},
						"modified": map[string]string{"type": "literal", "value": modified.Format(time.RFC3339Nano)},
					},
					map[string]any{
						"s": map[string]string{"type": "uri", "value": "urn:bussola:professor:" + translatorOrgID.String()},
					},
				},
			},
		})
	}))
	defer server.Close()

	source, err := NewFusekiGraphSource(server.URL+"/query", "service", "secret", 5*time.Second)
	if err != nil {
		t.Fatalf("NewFusekiGraphSource: %v", err)
	}

	subjects, err := source.Subjects(
		context.Background(),
		BackfillTestGraph,
		entityProfessor,
		"?s a <http://vivoweb.org/ontology/core#FacultyMember> .",
	)
	if err != nil {
		t.Fatalf("Subjects: %v", err)
	}
	if len(subjects) != 2 {
		t.Fatalf("sujeitos = %d; esperava 2", len(subjects))
	}
	if got := subjects[id]; !got.Equal(modified) {
		t.Fatalf("modified = %s; esperava %s", got, modified)
	}
	if got, ok := subjects[translatorOrgID]; !ok || !got.IsZero() {
		t.Fatalf("sujeito sem modified = %s/%t", got, ok)
	}
	if !strings.Contains(receivedQuery, "GRAPH <"+BackfillTestGraph+">") {
		t.Fatalf("query não contém o grafo: %s", receivedQuery)
	}
	if !strings.Contains(receivedQuery, "OPTIONAL { ?s <http://purl.org/dc/terms/modified> ?modified }") {
		t.Fatalf("query não contém o OPTIONAL de dcterms:modified: %s", receivedQuery)
	}
}

func TestFusekiGraphSourceRejectsInvalidSubject(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/sparql-results+json")
		_, _ = w.Write([]byte(`{"results":{"bindings":[{"s":{"type":"uri","value":"urn:bussola:organization:018f4f2a-3c1b-7d2e-9a4f-000000000001"}}]}}`))
	}))
	defer server.Close()

	source, err := NewFusekiGraphSource(server.URL+"/query", "", "", time.Second)
	if err != nil {
		t.Fatalf("NewFusekiGraphSource: %v", err)
	}
	_, err = source.Subjects(context.Background(), BackfillTestGraph, entityProfessor, "?s a ?type .")
	if err == nil || !strings.Contains(err.Error(), "não é um IRI de professor") {
		t.Fatalf("erro = %v", err)
	}
}

func TestFusekiGraphSourceHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer server.Close()

	source, err := NewFusekiGraphSource(server.URL+"/query", "", "", time.Second)
	if err != nil {
		t.Fatalf("NewFusekiGraphSource: %v", err)
	}
	_, err = source.Subjects(context.Background(), BackfillTestGraph, entityProfessor, "?s a ?type .")
	if err == nil || !strings.Contains(err.Error(), "status 500") {
		t.Fatalf("erro = %v", err)
	}
}

func TestParseGraphDateTimeAcceptsFusekiFormats(t *testing.T) {
	tests := []struct {
		value string
		want  time.Time
	}{
		{"2026-11-08T12:34:56Z", time.Date(2026, time.November, 8, 12, 34, 56, 0, time.UTC)},
		{"2026-11-08T12:34:56.123456Z", time.Date(2026, time.November, 8, 12, 34, 56, 123456000, time.UTC)},
		{"2026-11-08T09:34:56-03:00", time.Date(2026, time.November, 8, 12, 34, 56, 0, time.UTC)},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			got, err := parseGraphDateTime(test.value)
			if err != nil {
				t.Fatalf("parseGraphDateTime: %v", err)
			}
			if !got.Equal(test.want) {
				t.Fatalf("got = %s; esperava %s", got, test.want)
			}
		})
	}

	if _, err := parseGraphDateTime("ontem"); err == nil {
		t.Fatal("esperava erro para data inválida")
	}
}

func TestReconcileSubjectID(t *testing.T) {
	id := translatorProfessorID
	got, err := reconcileSubjectID(entityProfessor, "urn:bussola:professor:"+id.String())
	if err != nil {
		t.Fatalf("reconcileSubjectID: %v", err)
	}
	if got != id {
		t.Fatalf("id = %s; esperava %s", got, id)
	}

	if _, err := reconcileSubjectID(entityProfessor, "urn:bussola:organization:"+id.String()); err == nil {
		t.Fatal("esperava erro para entidade divergente")
	}
	if _, err := reconcileSubjectID(entityProfessor, "urn:bussola:professor:nao-e-uuid"); err == nil {
		t.Fatal("esperava erro para UUID inválido")
	}
}

func TestNewFusekiGraphSourceValidation(t *testing.T) {
	if _, err := NewFusekiGraphSource("ftp://fuseki/query", "", "", time.Second); err == nil {
		t.Fatal("esperava erro para URL inválida")
	}
	if _, err := NewFusekiGraphSource("http://fuseki/query", "service", "", time.Second); err == nil {
		t.Fatal("esperava erro para senha ausente")
	}
}
