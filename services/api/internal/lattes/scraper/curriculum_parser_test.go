package scraper

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCurriculumParserMatchesPythonFixtures(t *testing.T) {
	for _, fixture := range []string{"577", "32795"} {
		t.Run(fixture, func(t *testing.T) {
			html, err := os.ReadFile(filepath.Join("testdata", fixture+".html"))
			if err != nil {
				t.Fatalf("ler fixture HTML: %v", err)
			}
			expectedRaw, err := os.ReadFile(filepath.Join("testdata", fixture+".json"))
			if err != nil {
				t.Fatalf("ler fixture JSON: %v", err)
			}

			content, err := NewCurriculumParser().Parse(string(html))
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}

			var expected any
			if err := json.Unmarshal(expectedRaw, &expected); err != nil {
				t.Fatalf("decodificar esperado: %v", err)
			}
			var actual any
			if err := json.Unmarshal(content, &actual); err != nil {
				t.Fatalf("decodificar extraído: %v", err)
			}

			if !reflect.DeepEqual(actual, expected) {
				t.Fatalf(
					"currículo extraído difere do esperado\nactual:   %s\nexpected: %s",
					pretty(t, actual), pretty(t, expected),
				)
			}
		})
	}
}

func TestCurriculumParserRejectsEmptyHTML(t *testing.T) {
	if _, err := NewCurriculumParser().Parse("  "); err == nil {
		t.Fatal("Parse() error = nil, quer erro para HTML vazio")
	}
}

func TestCurriculumParserAcceptsHTMLWithoutName(t *testing.T) {
	if _, err := NewCurriculumParser().Parse("<html><body>sem nome</body></html>"); err != nil {
		t.Fatalf("Parse() error = %v, quer sucesso mesmo sem nome", err)
	}
}

func pretty(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(raw)
}
