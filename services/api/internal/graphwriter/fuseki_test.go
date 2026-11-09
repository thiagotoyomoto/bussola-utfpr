package graphwriter

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFusekiClientUpdate(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodPost {
			t.Errorf("método = %s; esperava POST", r.Method)
		}
		if got := r.Header.Get("Content-Type"); got != "application/sparql-update" {
			t.Errorf("content-type = %q", got)
		}
		username, password, ok := r.BasicAuth()
		if !ok || username != "service" || password != "secret" {
			t.Errorf("basic auth = %q/%q/%v", username, password, ok)
		}
		body := make([]byte, 64)
		n, _ := r.Body.Read(body)
		if !strings.Contains(string(body[:n]), "INSERT DATA") {
			t.Errorf("corpo = %q", body[:n])
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client, err := NewFusekiClient(FusekiConfig{
		UpdateURL: server.URL + "/bussola/update",
		Username:  "service",
		Password:  "secret",
		Timeout:   time.Second,
	})
	if err != nil {
		t.Fatalf("NewFusekiClient: %v", err)
	}

	if err := client.Update(context.Background(), "INSERT DATA { <urn:a> <urn:b> <urn:c> }"); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("chamadas = %d; esperava 1", calls.Load())
	}
}

func TestFusekiClientUpdateError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "consulta inválida", http.StatusBadRequest)
	}))
	defer server.Close()

	client, err := NewFusekiClient(FusekiConfig{
		UpdateURL: server.URL + "/bussola/update",
		Timeout:   time.Second,
	})
	if err != nil {
		t.Fatalf("NewFusekiClient: %v", err)
	}

	err = client.Update(context.Background(), "BROKEN")
	if err == nil {
		t.Fatal("esperava erro")
	}
	if !strings.Contains(err.Error(), "400") || !strings.Contains(err.Error(), "consulta inválida") {
		t.Fatalf("erro = %v", err)
	}
}

func TestFusekiClientEmptyUpdateDoesNotRequest(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
	}))
	defer server.Close()

	client, err := NewFusekiClient(FusekiConfig{
		UpdateURL: server.URL + "/bussola/update",
		Timeout:   time.Second,
	})
	if err != nil {
		t.Fatalf("NewFusekiClient: %v", err)
	}

	if err := client.Update(context.Background(), "   "); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("chamadas = %d; esperava 0", calls.Load())
	}
}

func TestNewFusekiClientValidation(t *testing.T) {
	tests := []struct {
		name string
		cfg  FusekiConfig
	}{
		{name: "url vazia", cfg: FusekiConfig{Timeout: time.Second}},
		{name: "url invalida", cfg: FusekiConfig{UpdateURL: "ftp://fuseki/update", Timeout: time.Second}},
		{name: "senha ausente", cfg: FusekiConfig{UpdateURL: "http://fuseki/update", Username: "service", Timeout: time.Second}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewFusekiClient(test.cfg); err == nil {
				t.Fatal("esperava erro")
			}
		})
	}
}
