package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/text/unicode/norm"
)

// Tipos curtos em EN para a coluna type (sem CHECK, por decisão de produto).
const (
	OrientationTypeMaster         = "MASTER"
	OrientationTypePhD            = "PHD"
	OrientationTypeSpecialization = "SPECIALIZATION"
	OrientationTypeUndergrad      = "UNDERGRAD"
	OrientationTypeResearch       = "RESEARCH"
	OrientationTypePostdoc        = "POSTDOC"
	OrientationTypeOther          = "OTHER"
	OrientationStatusInProgress   = "IN_PROGRESS"
	OrientationStatusCompleted    = "COMPLETED"
)

// orientationRecord reflete a forma raw emitida pelo parser do currículo na
// chave `orientations` do JSONB (`status`, `category`, `text` em PT-BR,
// exatamente como aparecem no HTML público do Lattes).
type orientationRecord struct {
	Status   string `json:"status"`
	Category string `json:"category"`
	Text     string `json:"text"`
}

type orientationsContent struct {
	Orientations []orientationRecord `json:"orientations"`
}

// curriculumOrientation é a orientação já normalizada para persistência, com
// type/status em EN. Details preserva o texto integral da citação.
type curriculumOrientation struct {
	Type    string
	Status  string
	Details string
}

var orientationTypeByPT = map[string]string{
	"dissertacao de mestrado": "MASTER",
	"tese de doutorado":       "PHD",
	"monografia de conclusao de curso de aperfeicoamento/especializacao": "SPECIALIZATION",
	"trabalho de conclusao de curso de graduacao":                        "UNDERGRAD",
	"iniciacao cientifica":          "RESEARCH",
	"supervisao de pos-doutorado":   "POSTDOC",
	"orientacoes de outra natureza": "OTHER",
}

var orientationStatusByPT = map[string]string{
	"orientacoes e supervisoes em andamento": "IN_PROGRESS",
	"orientacoes e supervisoes concluidas":   "COMPLETED",
}

// parseCurriculumOrientations lê as orientações raw do JSONB do currículo e as
// normaliza para a tabela lattes.professor_orientation, com type/status em EN.
//
// Registros sem texto, com categoria (type) ou status desconhecidos são
// descartados, pois as colunas são obrigatórias e não há valor EN seguro para
// preencher. A comparação é case/acento-insensível.
func parseCurriculumOrientations(content json.RawMessage) ([]curriculumOrientation, error) {
	var parsed orientationsContent
	if err := json.Unmarshal(content, &parsed); err != nil {
		return nil, fmt.Errorf("interpretar orientações do currículo: %w", err)
	}

	orientations := make([]curriculumOrientation, 0, len(parsed.Orientations))
	for _, record := range parsed.Orientations {
		orientation, ok := normalizeOrientation(record)
		if !ok {
			continue
		}
		orientations = append(orientations, orientation)
	}
	return orientations, nil
}

func normalizeOrientation(record orientationRecord) (curriculumOrientation, bool) {
	details := strings.TrimSpace(record.Text)
	if details == "" {
		return curriculumOrientation{}, false
	}
	orientationType, ok := orientationTypeByPT[normalizeOrientationLabel(record.Category)]
	if !ok || orientationType == "" {
		return curriculumOrientation{}, false
	}
	status, ok := orientationStatusByPT[normalizeOrientationLabel(record.Status)]
	if !ok || status == "" {
		return curriculumOrientation{}, false
	}
	return curriculumOrientation{
		Type:    orientationType,
		Status:  status,
		Details: details,
	}, true
}

// normalizeOrientationLabel minifica o rótulo PT-BR para chave de mapa:
// minúsculas, sem acentos, espaços colapsados.
func normalizeOrientationLabel(value string) string {
	lowered := strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	builder.Grow(len(lowered))
	for _, r := range norm.NFD.String(lowered) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		builder.WriteRune(r)
	}
	return strings.Join(strings.Fields(builder.String()), " ")
}

// replaceOrientations espelha replacePublications: apaga as orientações do
// professor e reinsere na ordem do scrape (position 0..n-1), na mesma
// transação.
func replaceOrientations(
	ctx context.Context,
	tx pgx.Tx,
	professorID uuid.UUID,
	orientations []curriculumOrientation,
	newID func() uuid.UUID,
) error {
	if _, err := tx.Exec(ctx, `
		DELETE FROM lattes.professor_orientation
		 WHERE professor_id = $1
	`, professorID); err != nil {
		return fmt.Errorf("limpar orientações do professor: %w", err)
	}

	for position, orientation := range orientations {
		if _, err := tx.Exec(ctx, `
			INSERT INTO lattes.professor_orientation
				(id, professor_id, position, type, status, details, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, now())
		`, newID(), professorID, position, orientation.Type,
			orientation.Status, orientation.Details); err != nil {
			return fmt.Errorf("gravar orientação %q (posição %d): %w",
				orientation.Details, position, err)
		}
	}
	return nil
}
