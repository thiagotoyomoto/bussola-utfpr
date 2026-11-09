package graphwriter

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// maxFusekiErrorBytes limita quanto do corpo de erro do Fuseki é lido para
// montar a mensagem gravada em graph_event_errors.
const maxFusekiErrorBytes = 4096

// FusekiConfig reúne os parâmetros do cliente de SPARQL Update.
type FusekiConfig struct {
	UpdateURL string
	Username  string
	Password  string
	Timeout   time.Duration
}

// FusekiClient envia SPARQL Update ao endpoint /update do Fuseki com Basic
// Auth. O cliente não faz retry: a repetição fica a cargo do lease/failed em
// graph_events.
type FusekiClient struct {
	updateURL string
	username  string
	password  string
	client    *http.Client
}

var _ graphUpdater = (*FusekiClient)(nil)

// NewFusekiClient valida a configuração e cria o cliente HTTP.
func NewFusekiClient(cfg FusekiConfig) (*FusekiClient, error) {
	if err := validateHTTPURL(cfg.UpdateURL); err != nil {
		return nil, fmt.Errorf("graph-writer: FUSEKI_UPDATE_URL inválida: %w", err)
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultFusekiTimeout
	}
	if cfg.Username != "" && cfg.Password == "" {
		return nil, fmt.Errorf("graph-writer: senha obrigatória quando o usuário do Fuseki está definido")
	}
	return &FusekiClient{
		updateURL: cfg.UpdateURL,
		username:  cfg.Username,
		password:  cfg.Password,
		client:    &http.Client{Timeout: cfg.Timeout},
	}, nil
}

// Update aplica uma operação SPARQL Update. Uma operação vazia é ignorada.
func (f *FusekiClient) Update(ctx context.Context, update string) error {
	update = strings.TrimSpace(update)
	if update == "" {
		return nil
	}

	request, err := http.NewRequestWithContext(
		ctx, http.MethodPost, f.updateURL, strings.NewReader(update),
	)
	if err != nil {
		return fmt.Errorf("graph-writer: montar SPARQL Update: %w", err)
	}
	request.Header.Set("Content-Type", "application/sparql-update")
	request.Header.Set("Accept", "*/*")
	if f.username != "" {
		request.SetBasicAuth(f.username, f.password)
	}

	response, err := f.client.Do(request)
	if err != nil {
		return fmt.Errorf("graph-writer: enviar SPARQL Update: %w", err)
	}
	defer response.Body.Close()

	// Consome um trecho limitado para permitir reutilização da conexão sem
	// carregar respostas grandes.
	body, _ := io.ReadAll(io.LimitReader(response.Body, maxFusekiErrorBytes))
	if response.StatusCode < 200 || response.StatusCode > 299 {
		detail := strings.TrimSpace(string(body))
		if detail != "" {
			return fmt.Errorf(
				"graph-writer: Fuseki rejeitou SPARQL Update (status %d): %s",
				response.StatusCode, detail,
			)
		}
		return fmt.Errorf(
			"graph-writer: Fuseki rejeitou SPARQL Update (status %d)",
			response.StatusCode,
		)
	}
	return nil
}
