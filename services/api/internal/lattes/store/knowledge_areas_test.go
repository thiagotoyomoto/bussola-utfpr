package store

import (
	"encoding/json"
	"testing"
)

func TestParseCurriculumAreas(t *testing.T) {
	content := json.RawMessage(`{
		"research_areas": [
			{
				"large_area": "Ciências Exatas e da Terra",
				"area": "Ciência da Computação",
				"subarea": "Metodologia e Técnicas da Computação",
				"specialty": "Banco de Dados"
			},
			{
				"large_area": "Engenharias",
				"area": "Engenharia Elétrica"
			}
		]
	}`)

	areas, err := parseCurriculumAreas(content)
	if err != nil {
		t.Fatalf("parseCurriculumAreas() erro: %v", err)
	}
	if len(areas) != 2 {
		t.Fatalf("parseCurriculumAreas() retornou %d áreas; esperava 2", len(areas))
	}

	first := areas[0]
	if first.LargeArea != "Ciências Exatas e da Terra" ||
		first.Area != "Ciência da Computação" ||
		first.Subarea != "Metodologia e Técnicas da Computação" ||
		first.Specialty != "Banco de Dados" {
		t.Fatalf("primeira área inesperada: %+v", first)
	}
	if areas[1].Specialty != "" {
		t.Fatalf("segunda área deveria ter especialidade vazia: %+v", areas[1])
	}
}

func TestParseCurriculumAreasWithoutSection(t *testing.T) {
	areas, err := parseCurriculumAreas(json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("parseCurriculumAreas() erro: %v", err)
	}
	if len(areas) != 0 {
		t.Fatalf("parseCurriculumAreas() retornou %d áreas; esperava 0", len(areas))
	}
}

func TestParseCurriculumAreasRejectsInvalidJSON(t *testing.T) {
	_, err := parseCurriculumAreas(json.RawMessage(`{"research_areas":`))
	if err == nil {
		t.Fatal("parseCurriculumAreas() aceitou JSON inválido")
	}
}

func TestNormalizeAreaName(t *testing.T) {
	tests := map[string]string{
		"Ciências Exatas e da Terra":               "ciencias-exatas-e-da-terra",
		"Mecânica dos Fluídos":                     "mecanica-dos-fluidos",
		"ALGORITMOS":                               "algoritmos",
		"  Redes   de Computadores  ":              "redes-de-computadores",
		"Sistemas de Computação/Especialidade":     "sistemas-de-computacao-especialidade",
		"Interações Químico-Biológicas/Geológicas": "interacoes-quimico-biologicas-geologicas",
		"": "",
	}

	for input, want := range tests {
		if got := normalizeAreaName(input); got != want {
			t.Errorf("normalizeAreaName(%q) = %q; esperava %q", input, got, want)
		}
	}
}

func TestCurriculumAreaTermsCompactsGaps(t *testing.T) {
	area := curriculumArea{
		LargeArea: "Ciências Exatas e da Terra",
		Area:      "Ciência da Computação",
		Specialty: "Banco de Dados",
	}

	terms := area.terms()
	if len(terms) != 3 {
		t.Fatalf("terms() retornou %d termos; esperava 3", len(terms))
	}
	if terms[2].Name != "Banco de Dados" || terms[2].Normalized != "banco-de-dados" {
		t.Fatalf("terceiro termo inesperado: %+v", terms[2])
	}
}

func TestCurriculumAreaTermsIgnoresEmptyValues(t *testing.T) {
	area := curriculumArea{
		LargeArea: "  ",
		Area:      "Engenharia Elétrica",
		Subarea:   "",
	}

	terms := area.terms()
	if len(terms) != 1 {
		t.Fatalf("terms() retornou %d termos; esperava 1", len(terms))
	}
	if terms[0].Normalized != "engenharia-eletrica" {
		t.Fatalf("termo inesperado: %+v", terms[0])
	}
}

func TestCurriculumAreaNodesBuildsCompactPath(t *testing.T) {
	area := curriculumArea{
		LargeArea: "Ciências Exatas e da Terra",
		Area:      "Ciência da Computação",
		Specialty: "Banco de Dados",
	}

	nodes := area.nodes()
	if len(nodes) != 3 {
		t.Fatalf("nodes() retornou %d nós; esperava 3", len(nodes))
	}
	if nodes[2].Level != 3 {
		t.Fatalf("último nível = %d; esperava 3", nodes[2].Level)
	}
	wantPath := "ciencias-exatas-e-da-terra/ciencia-da-computacao/banco-de-dados"
	if nodes[2].Path != wantPath {
		t.Fatalf("path = %q; esperava %q", nodes[2].Path, wantPath)
	}
}
