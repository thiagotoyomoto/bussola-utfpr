package search

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode"

	z "github.com/Oudwins/zog"
	"github.com/Oudwins/zog/zenv"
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

	defaultPublicationTitleTimeout    = 3 * time.Second
	defaultPublicationTitleMaxMatches = 200

	defaultThemeNameTimeout    = 3 * time.Second
	defaultThemeNameMaxMatches = 200
)

type Config struct {
	FusekiQueryURL  string        `env:"SEARCH_FUSEKI_QUERY_URL"`
	FusekiUsername  string        `env:"SEARCH_FUSEKI_USERNAME"`
	FusekiPassword  string        `env:"FUSEKI_SERVICE_PASSWORD"`
	Graph           string        `env:"SEARCH_GRAPH"`
	Timeout         time.Duration `env:"SEARCH_TIMEOUT"`
	PageSizeDefault int           `env:"SEARCH_PAGE_SIZE_DEFAULT"`
	PageSizeMax     int           `env:"SEARCH_PAGE_SIZE_MAX"`

	// PublicationTitleTimeout limita a consulta BM25 no Postgres e
	// PublicationTitleMaxMatches limita quantos professores entram no VALUES
	// do SPARQL (excesso de matches trunca pelos mais relevantes).
	PublicationTitleTimeout    time.Duration `env:"SEARCH_PUBLICATION_TITLE_TIMEOUT"`
	PublicationTitleMaxMatches int           `env:"SEARCH_PUBLICATION_TITLE_MAX_MATCHES"`

	// ThemeNameTimeout limita a consulta BM25 de theme.name no Postgres e
	// ThemeNameMaxMatches limita quantos professores entram no VALUES do
	// SPARQL (mesma semântica do filtro de publicação).
	ThemeNameTimeout    time.Duration `env:"SEARCH_THEME_NAME_TIMEOUT"`
	ThemeNameMaxMatches int           `env:"SEARCH_THEME_NAME_MAX_MATCHES"`

	AcademicTerm *uuid.UUID
}

func DefaultConfig() Config {
	return Config{
		FusekiQueryURL:             defaultFusekiQueryURL,
		FusekiUsername:             defaultFusekiUsername,
		Graph:                      defaultGraphIRI,
		Timeout:                    defaultTimeout,
		PageSizeDefault:            defaultPageSize,
		PageSizeMax:                defaultPageSizeMax,
		PublicationTitleTimeout:    defaultPublicationTitleTimeout,
		PublicationTitleMaxMatches: defaultPublicationTitleMaxMatches,
		ThemeNameTimeout:           defaultThemeNameTimeout,
		ThemeNameMaxMatches:        defaultThemeNameMaxMatches,
	}
}

var envSchema = z.Struct(z.Shape{
	"FusekiQueryURL":  z.String().Trim().Min(1).URL().TestFunc(isHTTPScheme, z.Message("SEARCH_FUSEKI_QUERY_URL deve usar http ou https")),
	"FusekiUsername":  z.String().Trim(),
	"FusekiPassword":  z.String().Trim(),
	"Graph":           z.String().Trim().Min(1).TestFunc(isGraphIRI, z.Message("SEARCH_GRAPH deve ser um IRI iniciado por \"urn:bussola:\"")),
	"Timeout":         z.IntLike[time.Duration](z.WithCoercer(durationCoercer)).GTE(time.Duration(1), z.Message("SEARCH_TIMEOUT deve ser maior que zero")),
	"PageSizeDefault": z.Int().GTE(1, z.Message("SEARCH_PAGE_SIZE_DEFAULT deve ser maior ou igual a 1")),
	"PageSizeMax":     z.Int().GTE(1, z.Message("SEARCH_PAGE_SIZE_MAX deve ser maior ou igual a 1")),
	"PublicationTitleTimeout": z.IntLike[time.Duration](z.WithCoercer(durationCoercer)).
		GTE(time.Duration(1), z.Message("SEARCH_PUBLICATION_TITLE_TIMEOUT deve ser maior que zero")),
	"PublicationTitleMaxMatches": z.Int().GTE(1, z.Message("SEARCH_PUBLICATION_TITLE_MAX_MATCHES deve ser maior ou igual a 1")),
	"ThemeNameTimeout": z.IntLike[time.Duration](z.WithCoercer(durationCoercer)).
		GTE(time.Duration(1), z.Message("SEARCH_THEME_NAME_TIMEOUT deve ser maior que zero")),
	"ThemeNameMaxMatches": z.Int().GTE(1, z.Message("SEARCH_THEME_NAME_MAX_MATCHES deve ser maior ou igual a 1")),
})

func ConfigFromEnv() (Config, error) {
	cfg := DefaultConfig()

	if errs := envSchema.Parse(zenv.NewDataProvider(), &cfg); len(errs) > 0 {
		return Config{}, issuesError(errs)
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
	if c.PublicationTitleTimeout <= 0 {
		return errors.New("SEARCH_PUBLICATION_TITLE_TIMEOUT deve ser maior que zero")
	}
	if c.PublicationTitleMaxMatches < 1 {
		return errors.New("SEARCH_PUBLICATION_TITLE_MAX_MATCHES deve ser maior ou igual a 1")
	}
	if c.ThemeNameTimeout <= 0 {
		return errors.New("SEARCH_THEME_NAME_TIMEOUT deve ser maior que zero")
	}
	if c.ThemeNameMaxMatches < 1 {
		return errors.New("SEARCH_THEME_NAME_MAX_MATCHES deve ser maior ou igual a 1")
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

func issuesError(issues z.ZogIssueList) error {
	parts := make([]string, 0, len(issues))
	for _, issue := range issues {
		if issue == nil {
			continue
		}
		parts = append(parts, strings.Join(issue.Path, ".")+": "+issue.Message)
	}
	return errors.New("search: variáveis de ambiente inválidas: " + strings.Join(parts, "; "))
}

func durationCoercer(data any) (any, error) {
	raw, ok := data.(string)
	if !ok {
		return nil, fmt.Errorf("duração esperava string, recebeu %T", data)
	}
	duration, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return nil, err
	}
	return duration, nil
}

func isHTTPScheme(val *string, _ z.Ctx) bool {
	parsed, err := url.Parse(strings.TrimSpace(*val))
	if err != nil {
		return false
	}
	return (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

func isGraphIRI(val *string, _ z.Ctx) bool {
	return validateGraphIRI(strings.TrimSpace(*val)) == nil
}
