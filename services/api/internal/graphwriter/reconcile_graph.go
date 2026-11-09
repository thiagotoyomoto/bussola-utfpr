package graphwriter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

const maxReconcileResponseBytes = 8 << 20

// FusekiGraphSource lê os sujeitos de um tipo no grafo via SPARQL SELECT. Ele
// consulta o mesmo dataset configurado para o worker, mas usa o endpoint
// /query (somente leitura).
type FusekiGraphSource struct {
	queryURL string
	username string
	password string
	client   *http.Client
}

// NewFusekiGraphSource valida a URL e as credenciais. O Fuseki não é
// contactado na construção.
func NewFusekiGraphSource(queryURL, username, password string, timeout time.Duration) (*FusekiGraphSource, error) {
	if err := validateHTTPURL(queryURL); err != nil {
		return nil, fmt.Errorf("graph-writer: URL de consulta da reconciliação inválida: %w", err)
	}
	if timeout <= 0 {
		timeout = DefaultFusekiTimeout
	}
	if username != "" && password == "" {
		return nil, fmt.Errorf("graph-writer: senha obrigatória quando o usuário do Fuseki está definido")
	}
	return &FusekiGraphSource{
		queryURL: queryURL,
		username: username,
		password: password,
		client:   &http.Client{Timeout: timeout},
	}, nil
}

// Subjects devolve o dcterms:modified de cada sujeito do tipo. Sujeitos sem
// dcterms:modified aparecem com time.Time zero, o que a comparação trata como
// desatualizado.
func (s *FusekiGraphSource) Subjects(
	ctx context.Context,
	graph string,
	entity string,
	pattern string,
) (map[uuid.UUID]time.Time, error) {
	if err := validateGraphIRI(graph); err != nil {
		return nil, fmt.Errorf("graph-writer: grafo inválido: %w", err)
	}
	if strings.TrimSpace(entity) == "" {
		return nil, fmt.Errorf("graph-writer: reconciliação sem entidade para interpretar os IRIs")
	}
	if strings.TrimSpace(pattern) == "" {
		return nil, fmt.Errorf("graph-writer: reconciliação sem padrão SPARQL")
	}

	query := "SELECT DISTINCT ?s ?modified WHERE {\n" +
		"  GRAPH <" + graph + "> {\n" +
		"    " + pattern + "\n" +
		"    OPTIONAL { ?s " + dctermsModified + " ?modified }\n" +
		"  }\n" +
		"}"

	form := url.Values{"query": {query}}.Encode()
	request, err := http.NewRequestWithContext(
		ctx, http.MethodPost, s.queryURL, strings.NewReader(form),
	)
	if err != nil {
		return nil, fmt.Errorf("montar consulta: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/sparql-results+json")
	if s.username != "" {
		request.SetBasicAuth(s.username, s.password)
	}

	response, err := s.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("consultar Fuseki: %w", err)
	}
	defer response.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(response.Body, maxReconcileResponseBytes))
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"Fuseki respondeu status %d à consulta: %s",
			response.StatusCode, strings.TrimSpace(string(body)),
		)
	}
	if contentType := response.Header.Get("Content-Type"); contentType != "" {
		mediaType, _, err := mime.ParseMediaType(contentType)
		if err != nil || (mediaType != "application/sparql-results+json" && mediaType != "application/json") {
			return nil, fmt.Errorf("Content-Type inesperado %q", contentType)
		}
	}

	var results struct {
		Results struct {
			Bindings []struct {
				Subject struct {
					Type  string `json:"type"`
					Value string `json:"value"`
				} `json:"s"`
				Modified struct {
					Type  string `json:"type"`
					Value string `json:"value"`
				} `json:"modified"`
			} `json:"bindings"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &results); err != nil {
		return nil, fmt.Errorf("decodificar resposta do Fuseki: %w", err)
	}

	subjects := make(map[uuid.UUID]time.Time, len(results.Results.Bindings))
	for _, binding := range results.Results.Bindings {
		id, err := reconcileSubjectID(entity, binding.Subject.Value)
		if err != nil {
			return nil, err
		}

		var modified time.Time
		if binding.Modified.Value != "" {
			modified, err = parseGraphDateTime(binding.Modified.Value)
			if err != nil {
				return nil, fmt.Errorf("dcterms:modified inválido do sujeito %s: %w", binding.Subject.Value, err)
			}
		}

		current, exists := subjects[id]
		if !exists || modified.After(current) {
			subjects[id] = modified
		}
	}
	return subjects, nil
}

// reconcileSubjectID extrai o UUID do IRI canônico do tipo (por exemplo,
// urn:bussola:professor:<uuid>).
func reconcileSubjectID(entity, raw string) (uuid.UUID, error) {
	prefix := graphIRIPrefix + entity + ":"
	if !strings.HasPrefix(raw, prefix) {
		return uuid.Nil, fmt.Errorf(
			"sujeito %q não é um IRI de %s", raw, entity,
		)
	}
	id, err := uuid.Parse(strings.TrimPrefix(raw, prefix))
	if err != nil {
		return uuid.Nil, fmt.Errorf("UUID inválido no sujeito %q: %w", raw, err)
	}
	return id, nil
}

// parseGraphDateTime aceita o xsd:dateTime serializado pelo Fuseki. O escritor
// grava RFC3339 com precisão de nanossegundos, mas o Fuseki pode devolver a
// forma canônica sem frações (ex.: 2026-11-08T12:34:56Z).
func parseGraphDateTime(value string) (time.Time, error) {
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed.UTC(), nil
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("formato de data/hora não reconhecido: %q", value)
}
