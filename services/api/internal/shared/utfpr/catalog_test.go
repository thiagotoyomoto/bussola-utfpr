package utfpr

import (
	"strings"
	"testing"
)

func TestLoadEmbedded(t *testing.T) {
	staff, err := Load()
	if err != nil {
		t.Fatalf("Load() erro: %v", err)
	}

	if staff.Organization != DefaultOrganizationName {
		t.Errorf("organização = %q; esperava %q", staff.Organization, DefaultOrganizationName)
	}
	if staff.OrganizationalUnit != DefaultOrganizationalUnitName {
		t.Errorf("unidade organizacional = %q; esperava %q", staff.OrganizationalUnit, DefaultOrganizationalUnitName)
	}
	if len(staff.Professors) != 45 {
		t.Fatalf("Load() retornou %d professores; esperava 45", len(staff.Professors))
	}

	seen := make(map[string]struct{}, len(staff.Professors))
	for _, professor := range staff.Professors {
		if strings.TrimSpace(professor.FullName) == "" {
			t.Error("professor sem nome")
		}
		if strings.Contains(professor.FullName, " - ") {
			t.Errorf("nome %q ainda contém o prefixo do formulário", professor.FullName)
		}
		if _, ok := seen[professor.FullName]; ok {
			t.Errorf("nome duplicado %q", professor.FullName)
		}
		seen[professor.FullName] = struct{}{}
	}

	want := []string{
		"Adolfo Gustavo Serra Seca Neto",
		"Rita Cristina Galarraga Berardi",
		"Leandro Miranda Zatesko",
	}
	for _, name := range want {
		if _, ok := seen[name]; !ok {
			t.Errorf("professor %q não encontrado", name)
		}
	}
}

func TestParse(t *testing.T) {
	professors, err := Parse(strings.NewReader("\ufeffname\nRita Cristina Galarraga Berardi\n\nMaria Claudia Figueiredo Pereira Emer\n"))
	if err != nil {
		t.Fatalf("Parse() erro: %v", err)
	}
	if len(professors) != 2 {
		t.Fatalf("Parse() retornou %d professores; esperava 2", len(professors))
	}
	if professors[0].FullName != "Rita Cristina Galarraga Berardi" {
		t.Errorf("primeiro professor = %q", professors[0].FullName)
	}
	if professors[1].FullName != "Maria Claudia Figueiredo Pereira Emer" {
		t.Errorf("segundo professor = %q", professors[1].FullName)
	}
}

func TestParseRejectsDuplicate(t *testing.T) {
	_, err := Parse(strings.NewReader("name\nRita Cristina Galarraga Berardi\nRita Cristina Galarraga Berardi\n"))
	if err == nil {
		t.Fatal("Parse() aceitou nomes duplicados")
	}
}

func TestParseRejectsUnexpectedHeader(t *testing.T) {
	if _, err := Parse(strings.NewReader("full_name\nRita Cristina Galarraga Berardi\n")); err == nil {
		t.Fatal("Parse() aceitou cabeçalho inesperado")
	}
}

func TestParseRejectsEmptyCatalog(t *testing.T) {
	if _, err := Parse(strings.NewReader("name\n\n")); err == nil {
		t.Fatal("Parse() aceitou catálogo vazio")
	}
}

func TestLoadFileRejectsEmptyOrganizationOrUnit(t *testing.T) {
	if _, err := LoadFile("", "", DefaultOrganizationalUnitName); err == nil {
		t.Fatal("LoadFile() aceitou organização vazia")
	}
	if _, err := LoadFile("", DefaultOrganizationName, ""); err == nil {
		t.Fatal("LoadFile() aceitou unidade organizacional vazia")
	}
}
