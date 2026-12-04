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

func TestCurriculumParserExtractsPublicationTitleAndDetails(t *testing.T) {
	publications := parseFixturePublications(t, "32795")
	if len(publications) != 6 {
		t.Fatalf("publications = %d, quer 6", len(publications))
	}

	// Categorias exatas observadas no HTML público do Lattes; alimentam o
	// mapeamento categoria -> subclasse BIBO das próximas tasks.
	article := publications[0]
	assertPublicationField(t, article, "category", "Artigos completos publicados em periódicos")
	assertPublicationField(t, article, "title", "Subclasses of Circular-Arc Bigraphs: Helly, Normal and Proper")
	assertPublicationField(t, article, "details", "GROSHAUS, MARINA ; GUEDES, ANDRÉ L.P. ; KOLBERG, FABRICIO SCHIAVON. ELECTRONIC NOTES IN THEORETICAL COMPUTER SCIENCE , v. 346, p. 497-509, 2019.")
	assertPublicationField(t, article, "year", "2019")
	assertPublicationField(t, article, "doi", "http://dx.doi.org/10.1016/j.entcs.2019.08.044")

	chapter := publications[1]
	assertPublicationField(t, chapter, "category", "Capítulos de livros publicados")
	assertPublicationField(t, chapter, "title", "On the Helly Subclasses of Interval Bigraphs and Circular Arc Bigraphs")
	assertPublicationField(t, chapter, "details", "Groshaus, M. ; Guedes, A. L. P. ; KOLBERG, F. S. Lecture Notes in Computer Science. 1ed.: Springer International Publishing, 2020, v. 12118, p. 637-648.")
	assertPublicationField(t, chapter, "year", "2020")
	if doi, ok := chapter["doi"]; ok {
		t.Fatalf("publicação sem DOI no HTML veio com doi = %v", doi)
	}
}

func TestCurriculumParserExtractsBookAndFiltersTechnicalPublications(t *testing.T) {
	publications := parseFixturePublications(t, "publications")
	if len(publications) != 3 {
		t.Fatalf("publications = %d, quer 3 (a produção técnica deve ser filtrada)", len(publications))
	}

	wantCategories := []string{
		"Artigos completos publicados em periódicos",
		"Livros publicados/organizados ou edições",
		"Capítulos de livros publicados",
	}
	for index, want := range wantCategories {
		assertPublicationField(t, publications[index], "category", want)
	}

	article := publications[0]
	assertPublicationField(t, article, "title", "Um título de artigo com dois pontos: estudo de caso")
	assertPublicationField(t, article, "details", "SILVA, ANA ; SOUZA, BRUNO. REVISTA BRASILEIRA DE TESTES , v. 10, p. 1-10, 2023.")
	assertPublicationField(t, article, "year", "2023")
	assertPublicationField(t, article, "doi", "https://doi.org/10.1000/xyz123")

	book := publications[1]
	assertPublicationField(t, book, "title", "O ensino de criptografia na Educação Básica: articulações entre a matemática e a computação.")
	assertPublicationField(t, book, "details", "BIM, SÍLVIA AMÉLIA (Org.) ; BERARDI, Rita Cristina Galarraga (Org.). 1. ed. Curitiba: , 2022. 64p")
	assertPublicationField(t, book, "year", "2022")
	if doi, ok := book["doi"]; ok {
		t.Fatalf("livro sem DOI no HTML veio com doi = %v", doi)
	}

	chapter := publications[2]
	assertPublicationField(t, chapter, "title", "Dados: o mais valioso recurso no mundo atual?")
	assertPublicationField(t, chapter, "details", "Berardi, R. C. G. In: FLORES, A. J. (Org.). Perspectivas do discurso jurídico. 1ed.: SBC, 2025, v. , p. 239-268.")

	for _, publication := range publications {
		if category, _ := publication["category"].(string); category == "Programas de computador sem registro" {
			t.Fatalf("categoria técnica %q não deveria estar em publications", category)
		}
	}
}

func TestCurriculumParserReturnsEmptyPublicationsWithoutSection(t *testing.T) {
	publications := parsePublicationsHTML(t, "<html><body><div>sem produções científicas</div></body></html>")
	if publications == nil {
		t.Fatal("publications = nil, quer lista vazia")
	}
	if len(publications) != 0 {
		t.Fatalf("publications = %v, quer lista vazia", publications)
	}
}

func TestCurriculumParserExtractsOrientationsRaw(t *testing.T) {
	orientations := parseOrientationsHTML(t, "577")
	if len(orientations) != 12 {
		t.Fatalf("orientations = %d, quer 12", len(orientations))
	}
	first := orientations[0]
	assertOrientationField(t, first, "status", "Orientações e supervisões concluídas")
	assertOrientationField(t, first, "category", "Trabalho de conclusão de curso de graduação")
	got, _ := first["text"].(string)
	wantPrefix := "Marcelo Augusto Cardoso Coelho. SISTEMA DE CONTINGÊNCIA"
	if len(got) < len(wantPrefix) || got[:len(wantPrefix)] != wantPrefix {
		t.Fatalf("text = %q, quer prefixo %q", got, wantPrefix)
	}
}

func TestCurriculumParserReturnsEmptyOrientationsWithoutSection(t *testing.T) {
	orientations := parseOrientationsHTMLText(t, "<html><body><div>sem orientações</div></body></html>")
	if orientations == nil {
		t.Fatal("orientations = nil, quer lista vazia")
	}
	if len(orientations) != 0 {
		t.Fatalf("orientations = %v, quer lista vazia", orientations)
	}
}

func TestCurriculumParserExtractsOngoingAndConcludedOrientations(t *testing.T) {
	orientations := parseOrientationsHTMLText(t, `<html><body>
		<div class="title-wrapper"><a name="Orientacoes"></a>
			<div class="layout-cell layout-cell-12 data-cell">
				<a name="Orientacoesemandamento"></a><br class="clear">
				<div class="inst_back"><b>Orientações e supervisões em andamento</b></div>
				<div class="cita-artigos"><b>Dissertação de mestrado</b></div><br class="clear">
				<div class="layout-cell layout-cell-1"><div class="layout-cell-pad-6"><b>1. </b></div></div>
				<div class="layout-cell layout-cell-11"><span class="transform">Paulo Cardoso Pinto Neto. Evolução e enriquecimento de Grafos de Conhecimento. Início: 2026. Dissertação (Mestrado Profissional em Computação Aplicada) - Universidade Tecnológica Federal do Paraná. (Orientador).</span></div>
				<a name="Orientacoesconcluidas"></a><br class="clear">
				<div class="inst_back"><b>Orientações e supervisões concluídas</b></div>
				<div class="cita-artigos"><b>Dissertação de mestrado</b></div><br class="clear">
				<div class="layout-cell layout-cell-1"><div class="layout-cell-pad-6"><b>1. </b></div></div>
				<div class="layout-cell layout-cell-11"><span class="transform">Rodgers Fritoli. INFRAESTRUTURA PARA A GOVERNANÇA DE GRAFOS DE CONHECIMENTO. 2026. Dissertação (Mestrado Profissional em Computação Aplicada) - Universidade Tecnológica Federal do Paraná. Orientador: Rita Cristina Galarraga Berardi.</span></div>
			</div>
		</div>
	</body></html>`)
	if len(orientations) != 2 {
		t.Fatalf("orientations = %v, quer 2 registros", orientations)
	}
	assertOrientationField(t, orientations[0], "status", "Orientações e supervisões em andamento")
	assertOrientationField(t, orientations[0], "category", "Dissertação de mestrado")
	assertOrientationField(t, orientations[1], "status", "Orientações e supervisões concluídas")
	assertOrientationField(t, orientations[1], "category", "Dissertação de mestrado")
}

func TestCurriculumParserPublicationTitleFallback(t *testing.T) {
	publications := parsePublicationsHTML(t, `<html><body>
		<div class="title-wrapper"><a name="ProducoesCientificas"></a>
			<div class="data-cell">
				<div class="cita-artigos"><b>Artigos completos publicados em periódicos</b></div>
				<div class="layout-cell layout-cell-11"><span class="transform">Texto sem separador de autores</span></div>
			</div>
		</div>
	</body></html>`)
	if len(publications) != 1 {
		t.Fatalf("publications = %v, quer 1 registro", publications)
	}
	assertPublicationField(t, publications[0], "title", "Texto sem separador de autores")
	assertPublicationField(t, publications[0], "details", "")
}

func parseFixturePublications(t *testing.T, fixture string) []map[string]any {
	t.Helper()
	html, err := os.ReadFile(filepath.Join("testdata", fixture+".html"))
	if err != nil {
		t.Fatalf("ler fixture HTML: %v", err)
	}
	return parsePublicationsHTML(t, string(html))
}

func parsePublicationsHTML(t *testing.T, html string) []map[string]any {
	t.Helper()
	raw, err := NewCurriculumParser().Parse(html)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	var parsed struct {
		Publications []map[string]any `json:"publications"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("decodificar publications: %v", err)
	}
	return parsed.Publications
}

func assertPublicationField(t *testing.T, publication map[string]any, key, want string) {
	t.Helper()
	got, ok := publication[key].(string)
	if !ok {
		t.Fatalf("campo %q ausente ou não textual em %v", key, publication)
	}
	if got != want {
		t.Fatalf("campo %q = %q, quer %q", key, got, want)
	}
}

func parseOrientationsHTML(t *testing.T, fixture string) []map[string]any {
	t.Helper()
	html, err := os.ReadFile(filepath.Join("testdata", fixture+".html"))
	if err != nil {
		t.Fatalf("ler fixture HTML: %v", err)
	}
	return parseOrientationsHTMLText(t, string(html))
}

func parseOrientationsHTMLText(t *testing.T, html string) []map[string]any {
	t.Helper()
	raw, err := NewCurriculumParser().Parse(html)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	var parsed struct {
		Orientations []map[string]any `json:"orientations"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("decodificar orientations: %v", err)
	}
	if parsed.Orientations == nil {
		t.Fatal("orientations = nil, quer lista (mesmo que vazia)")
	}
	return parsed.Orientations
}

func assertOrientationField(t *testing.T, orientation map[string]any, key, want string) {
	t.Helper()
	got, ok := orientation[key].(string)
	if !ok {
		t.Fatalf("campo %q ausente ou não textual em %v", key, orientation)
	}
	if got != want {
		t.Fatalf("campo %q = %q, quer %q", key, got, want)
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
