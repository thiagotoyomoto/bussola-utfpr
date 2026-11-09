package graphwriter

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeBackfillCounter struct {
	counts BackfillCounts
	err    error
}

func (f fakeBackfillCounter) Counts(context.Context) (BackfillCounts, error) {
	if f.err != nil {
		return BackfillCounts{}, f.err
	}
	return f.counts, nil
}

func allOneCounts() BackfillCounts {
	return BackfillCounts{
		Organizations:       1,
		OrganizationalUnits: 1,
		AcademicTerms:       1,
		Professors:          1,
		Availabilities:      1,
		Themes:              1,
		KnowledgeAreas:      1,
		LattesIdentities:    1,
		LattesCurriculums:   1,
	}
}

func TestDeriveQueryURL(t *testing.T) {
	tests := []struct {
		name    string
		update  string
		want    string
		wantErr bool
	}{
		{
			name:   "dataset padrão",
			update: "http://fuseki:3030/bussola/update",
			want:   "http://fuseki:3030/bussola/query",
		},
		{
			name:   "query string preservada",
			update: "http://fuseki:3030/bussola/update?x=1",
			want:   "http://fuseki:3030/bussola/query?x=1",
		},
		{
			name:    "sem /update",
			update:  "http://fuseki:3030/bussola",
			wantErr: true,
		},
		{
			name:    "esquema inválido",
			update:  "ftp://fuseki/bussola/update",
			wantErr: true,
		},
		{
			name:    "vazia",
			update:  "",
			wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := DeriveQueryURL(test.update)
			if test.wantErr {
				if err == nil {
					t.Fatalf("esperava erro; got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("DeriveQueryURL: %v", err)
			}
			if got != test.want {
				t.Fatalf("url = %q; esperava %q", got, test.want)
			}
		})
	}
}

func TestBackfillVerifierVerify(t *testing.T) {
	values := []int64{1, 1, 1, 1, 1, 1, 1, 1, 1}
	var queries []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("método = %s", r.Method)
		}
		username, password, ok := r.BasicAuth()
		if !ok || username != "service" || password != "secret" {
			t.Errorf("basic auth = %q/%q/%v", username, password, ok)
		}
		if got := r.Header.Get("Accept"); got != "application/sparql-results+json" {
			t.Errorf("accept = %q", got)
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		query := r.Form.Get("query")
		queries = append(queries, query)
		if !strings.Contains(query, "GRAPH <"+BackfillTestGraph+">") {
			t.Errorf("query não aponta para o grafo de teste: %s", query)
		}

		index := len(queries) - 1
		value := values[index%len(values)]
		w.Header().Set("Content-Type", "application/sparql-results+json")
		fmt.Fprintf(w, `{"results":{"bindings":[{"count":{"type":"literal","value":"%d"}}]}}`, value)
	}))
	defer server.Close()

	verifier, err := NewBackfillVerifier(
		server.URL+"/bussola/query", "service", "secret", time.Second,
	)
	if err != nil {
		t.Fatalf("NewBackfillVerifier: %v", err)
	}

	comparison, err := verifier.Verify(
		context.Background(), BackfillTestGraph, fakeBackfillCounter{counts: allOneCounts()},
	)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if !comparison.OK() {
		t.Fatalf("comparação deveria ser OK: %+v", comparison.Differences())
	}
	if len(queries) != 9 {
		t.Fatalf("consultas = %d; esperava 9", len(queries))
	}
}

func TestBackfillVerifierReportsDifferences(t *testing.T) {
	values := []int64{1, 1, 1, 2, 1, 1, 1, 1, 1}
	index := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		value := values[index]
		index++
		w.Header().Set("Content-Type", "application/sparql-results+json")
		fmt.Fprintf(w, `{"results":{"bindings":[{"count":{"type":"literal","value":"%d"}}]}}`, value)
	}))
	defer server.Close()

	verifier, err := NewBackfillVerifier(server.URL, "", "", time.Second)
	if err != nil {
		t.Fatalf("NewBackfillVerifier: %v", err)
	}
	comparison, err := verifier.Verify(
		context.Background(), BackfillTestGraph, fakeBackfillCounter{counts: allOneCounts()},
	)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if comparison.OK() {
		t.Fatal("esperava divergência em professor")
	}
	differences := comparison.Differences()
	if len(differences) != 1 || !strings.Contains(differences[0], "professor") {
		t.Fatalf("diferenças = %v", differences)
	}
	if !strings.Contains(differences[0], "postgres=1 grafo=2") {
		t.Fatalf("diferença = %q", differences[0])
	}
}

func TestBackfillVerifierPropagatesErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "sem permissão", http.StatusForbidden)
	}))
	defer server.Close()

	verifier, err := NewBackfillVerifier(server.URL, "", "", time.Second)
	if err != nil {
		t.Fatalf("NewBackfillVerifier: %v", err)
	}
	if _, err := verifier.Verify(
		context.Background(), BackfillTestGraph, fakeBackfillCounter{counts: allOneCounts()},
	); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("erro = %v", err)
	}

	counterErr := fmt.Errorf("postgres fora")
	if _, err := verifier.Verify(
		context.Background(), BackfillTestGraph, fakeBackfillCounter{err: counterErr},
	); err == nil || !strings.Contains(err.Error(), "postgres fora") {
		t.Fatalf("erro do contador = %v", err)
	}
}

func TestNewBackfillVerifierValidation(t *testing.T) {
	tests := []struct {
		name     string
		queryURL string
		username string
		password string
	}{
		{name: "url vazia"},
		{name: "url inválida", queryURL: "ftp://fuseki/query"},
		{name: "senha ausente", queryURL: "http://fuseki/query", username: "service"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewBackfillVerifier(
				test.queryURL, test.username, test.password, time.Second,
			); err == nil {
				t.Fatal("esperava erro")
			}
		})
	}
}
