// Package utfpr carrega o cadastro inicial da UTFPR — instituição,
// departamento e professores — e o persiste nas tabelas institutions,
// departments e professors.
package utfpr

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

//go:embed professors.csv
var professorsCSV []byte

const (
	// DefaultInstitutionName é o nome oficial da instituição.
	DefaultInstitutionName = "Universidade Tecnológica Federal do Paraná"
	// DefaultDepartmentName é o nome do departamento usado por padrão.
	DefaultDepartmentName = "Departamento de Informática"
)

// Professor é um docente do departamento.
type Professor struct {
	FullName string
}

// Staff é o cadastro completo: instituição, departamento e professores.
type Staff struct {
	Institution string
	Department  string
	Professors  []Professor
}

// Load lê o cadastro embutido no binário com os valores padrão de instituição
// e departamento.
func Load() (Staff, error) {
	return LoadFile("", DefaultInstitutionName, DefaultDepartmentName)
}

// LoadFile lê os professores de um CSV no formato "name". Um caminho vazio usa
// o CSV embutido no binário.
func LoadFile(path, institution, department string) (Staff, error) {
	professors, err := loadProfessors(path)
	if err != nil {
		return Staff{}, err
	}

	staff := Staff{
		Institution: strings.TrimSpace(institution),
		Department:  strings.TrimSpace(department),
		Professors:  professors,
	}
	if err := validateStaff(staff); err != nil {
		return Staff{}, err
	}
	return staff, nil
}

func loadProfessors(path string) ([]Professor, error) {
	if strings.TrimSpace(path) == "" {
		return Parse(bytes.NewReader(professorsCSV))
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("abrir CSV %q: %w", path, err)
	}
	defer file.Close()

	return Parse(file)
}

// Parse lê um CSV com a coluna name e valida que os nomes não são vazios nem
// repetidos.
func Parse(r io.Reader) ([]Professor, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = 1
	reader.TrimLeadingSpace = true
	reader.Comment = '#'

	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("ler cabeçalho do CSV: %w", err)
	}
	header[0] = strings.TrimPrefix(header[0], "\ufeff")
	if strings.ToLower(strings.TrimSpace(header[0])) != "name" {
		return nil, fmt.Errorf("cabeçalho inesperado: esperado \"name\", recebido %q", strings.Join(header, ","))
	}

	professors := make([]Professor, 0, 64)
	seen := make(map[string]struct{}, 64)
	for line := 2; ; line++ {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("linha %d: %w", line, err)
		}

		name := strings.TrimSpace(record[0])
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			return nil, fmt.Errorf("linha %d: nome duplicado %q", line, name)
		}
		seen[name] = struct{}{}

		professors = append(professors, Professor{FullName: name})
	}

	if len(professors) == 0 {
		return nil, errors.New("cadastro de professores vazio")
	}
	return professors, nil
}

func validateStaff(staff Staff) error {
	if staff.Institution == "" {
		return errors.New("nome da instituição vazio")
	}
	if staff.Department == "" {
		return errors.New("nome do departamento vazio")
	}
	if len(staff.Professors) == 0 {
		return errors.New("cadastro de professores vazio")
	}
	return nil
}
