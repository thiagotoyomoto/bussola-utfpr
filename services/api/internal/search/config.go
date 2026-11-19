// Package search é a raiz de composição do módulo de busca de docentes.
//
// O módulo consulta a visão materializada urn:bussola:search no Fuseki e expõe
// GET /search/v1. As camadas seguem o padrão dos demais módulos:
//
//	domain/      entidades, erros e portas (interfaces)
//	app/         casos de uso, validação e normalização
//	graph/       adapter de consulta ao Fuseki
//	transport/   handlers HTTP
//
// O módulo não importa registry/lattes nem acessa o Postgres.
package search

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

const (
	defaultFusekiQueryURL = "http://localhost:3030/bussola/query"
	defaultFusekiUsername = "service"
	defaultGraphIRI       = "urn:bussola:search"
	defaultTimeout        = 5 * time.Second
	defaultPageSize       = 20
	defaultPageSizeMax    = 100
	graphIRIPrefix        = "urn:bussola:"
)

// Config reúne os parâmetros do módulo de busca.
type Config struct {
	FusekiQueryURL  string
	FusekiUsername  string
	FusekiPassword  string
	Graph           string
	Timeout         time.Duration
	PageSizeDefault int
	PageSizeMax     int
	// AcademicTerm sobrepõe a resolução automática do período letivo.
	AcademicTerm *uuid.UUID
}

// DefaultConfig devolve os defaults usados quando a variável não existe.
func DefaultConfig() Config {
	return Config{
		FusekiQueryURL:  defaultFusekiQueryURL,
		FusekiUsername:  defaultFusekiUsername,
		Graph:           defaultGraphIRI,
		Timeout:         defaultTimeout,
		PageSizeDefault: defaultPageSize,
		PageSizeMax:     defaultPageSizeMax,
	}
}

// ConfigFromEnv lê a configuração das variáveis de ambiente e a valida.
func ConfigFromEnv() (Config, error) {
	cfg := DefaultConfig()

	cfg.FusekiQueryURL = env("SEARCH_FUSEKI_QUERY_URL", cfg.FusekiQueryURL)
	cfg.FusekiUsername = env("SEARCH_FUSEKI_USERNAME", cfg.FusekiUsername)
	cfg.FusekiPassword = strings.TrimSpace(os.Getenv("FUSEKI_SERVICE_PASSWORD"))
	cfg.Graph = env("SEARCH_GRAPH", cfg.Graph)

	var err error
	if cfg.Timeout, err = envDuration("SEARCH_TIMEOUT", cfg.Timeout); err != nil {
		return Config{}, err
	}
	if cfg.PageSizeDefault, err = envInt("SEARCH_PAGE_SIZE_DEFAULT", cfg.PageSizeDefault); err != nil {
		return Config{}, err
	}
	if cfg.PageSizeMax, err = envInt("SEARCH_PAGE_SIZE_MAX", cfg.PageSizeMax); err != nil {
		return Config{}, err
	}

	if rawTerm := strings.TrimSpace(os.Getenv("SEARCH_ACADEMIC_TERM")); rawTerm != "" {
		term, err := uuid.Parse(rawTerm)
		if err != nil {
			return Config{}, fmt.Errorf("SEARCH_ACADEMIC_TERM inválido: %w", err)
		}
		cfg.AcademicTerm = &term
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate confere a configuração estrutural do módulo. O Fuseki não é
// contactado: uma indisponibilidade do grafo não impede a API de subir.
func (c Config) Validate() error {
	if err := validateFusekiURL(c.FusekiQueryURL); err != nil {
		return fmt.Errorf("SEARCH_FUSEKI_QUERY_URL inválida: %w", err)
	}
	if c.Timeout <= 0 {
		return errors.New("SEARCH_TIMEOUT deve ser maior que zero")
	}
	if c.PageSizeMax < 1 {
		return errors.New("SEARCH_PAGE_SIZE_MAX deve ser maior ou igual a 1")
	}
	if c.PageSizeDefault < 1 || c.PageSizeDefault > c.PageSizeMax {
		return fmt.Errorf("SEARCH_PAGE_SIZE_DEFAULT deve estar entre 1 e %d", c.PageSizeMax)
	}
	if err := validateGraphIRI(c.Graph); err != nil {
		return fmt.Errorf("SEARCH_GRAPH inválido: %w", err)
	}
	if c.AcademicTerm != nil && *c.AcademicTerm == uuid.Nil {
		return errors.New("SEARCH_ACADEMIC_TERM inválido")
	}
	if c.FusekiUsername != "" && c.FusekiPassword == "" {
		return errors.New("FUSEKI_SERVICE_PASSWORD é obrigatória quando SEARCH_FUSEKI_USERNAME está definido")
	}
	return nil
}

func validateFusekiURL(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return errors.New("é obrigatória")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("deve usar http ou https")
	}
	if parsed.Host == "" {
		return errors.New("deve conter host")
	}
	return nil
}

func validateGraphIRI(value string) error {
	if !strings.HasPrefix(value, graphIRIPrefix) || len(value) == len(graphIRIPrefix) {
		return fmt.Errorf("deve ser um IRI iniciado por %q", graphIRIPrefix)
	}
	for _, r := range value {
		if r == '<' || r == '>' || unicode.IsSpace(r) || unicode.IsControl(r) {
			return errors.New("não pode conter espaços, caracteres de controle ou '<'/'>'")
		}
	}
	return nil
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s inválido: %w", key, err)
	}
	if value < 1 {
		return 0, fmt.Errorf("%s deve ser maior ou igual a 1", key)
	}
	return value, nil
}

func envDuration(key string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s inválido: %w", key, err)
	}
	if value < 0 {
		return 0, fmt.Errorf("%s deve ser maior ou igual a zero", key)
	}
	return value, nil
}
