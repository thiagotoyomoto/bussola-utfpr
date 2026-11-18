package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/text/unicode/norm"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

type curriculumArea struct {
	LargeArea string `json:"large_area"`
	Area      string `json:"area"`
	Subarea   string `json:"subarea"`
	Specialty string `json:"specialty"`
}

type curriculumContent struct {
	ResearchAreas []curriculumArea `json:"research_areas"`
}

// areaTerm é um termo do caminho já normalizado.
type areaTerm struct {
	Name       string
	Normalized string
}

// areaNode é um nó do caminho, com o nível já compactado e o path acumulado.
type areaNode struct {
	Name       string
	Normalized string
	Level      int
	Path       string
}

func parseCurriculumAreas(content json.RawMessage) ([]curriculumArea, error) {
	var parsed curriculumContent
	if err := json.Unmarshal(content, &parsed); err != nil {
		return nil, fmt.Errorf("interpretar áreas do currículo: %w", err)
	}
	return parsed.ResearchAreas, nil
}

// terms devolve os termos preenchidos na ordem em que o Lattes os apresenta.
// Termos vazios são ignorados, de modo que os níveis são compactados: se a
// subárea não foi informada, a especialidade passa a ser o nível seguinte.
func (a curriculumArea) terms() []areaTerm {
	raw := []string{a.LargeArea, a.Area, a.Subarea, a.Specialty}
	terms := make([]areaTerm, 0, len(raw))
	for _, value := range raw {
		name := strings.TrimSpace(value)
		if name == "" {
			continue
		}
		normalized := normalizeAreaName(name)
		if normalized == "" {
			continue
		}
		terms = append(terms, areaTerm{Name: name, Normalized: normalized})
	}
	return terms
}

// nodes devolve os nós do caminho na ordem dos termos, já com nível e path.
func (a curriculumArea) nodes() []areaNode {
	terms := a.terms()
	nodes := make([]areaNode, 0, len(terms))
	slugs := make([]string, 0, len(terms))
	for index, term := range terms {
		slugs = append(slugs, term.Normalized)
		nodes = append(nodes, areaNode{
			Name:       term.Name,
			Normalized: term.Normalized,
			Level:      index + 1,
			Path:       strings.Join(slugs, "/"),
		})
	}
	return nodes
}

// normalizeAreaName gera a chave canônica usada para comparar áreas: minúscula,
// sem acentos e com sequências de caracteres não alfanuméricos trocadas por '-'.
func normalizeAreaName(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return ""
	}

	var builder strings.Builder
	builder.Grow(len(value))
	pendingSeparator := false
	for _, r := range norm.NFD.String(value) {
		switch {
		case unicode.Is(unicode.Mn, r):
			// Sinal diacrítico: já foi considerado na letra base.
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			if pendingSeparator && builder.Len() > 0 {
				builder.WriteByte('-')
			}
			pendingSeparator = false
			builder.WriteRune(r)
		default:
			pendingSeparator = true
		}
	}
	return builder.String()
}

// replaceKnowledgeAreas grava as áreas do currículo e as vincula a todos os
// nós do caminho. A operação roda na mesma transação que grava o currículo e
// conclui a requisição. Devolve os nós persistidos (já com os valores reais de
// lattes.lattes_knowledge_areas) para o evento de currículo.
func replaceKnowledgeAreas(
	ctx context.Context,
	tx pgx.Tx,
	curriculumID uuid.UUID,
	areas []curriculumArea,
	newID func() uuid.UUID,
) ([]storedArea, error) {
	if _, err := tx.Exec(ctx, `
		DELETE FROM lattes.professor_lattes_curriculum_knowledge_areas
		 WHERE "professor_lattes_curriculum_id" = $1
	`, curriculumID); err != nil {
		return nil, fmt.Errorf("limpar áreas do currículo: %w", err)
	}

	linked := make(map[uuid.UUID]struct{}, len(areas)*2)
	stored := make([]storedArea, 0, len(areas)*2)
	for _, area := range areas {
		var parentID *uuid.UUID
		for _, node := range area.nodes() {
			persisted, err := upsertKnowledgeArea(
				ctx, tx, newID, parentID, node.Name, node.Normalized, node.Path, node.Level,
			)
			if err != nil {
				return nil, err
			}

			if _, exists := linked[persisted.ID]; !exists {
				if _, err := tx.Exec(ctx, `
					INSERT INTO lattes.professor_lattes_curriculum_knowledge_areas
						(professor_lattes_curriculum_id, lattes_knowledge_area_id)
					VALUES ($1, $2)
					ON CONFLICT DO NOTHING
				`, curriculumID, persisted.ID); err != nil {
					return nil, fmt.Errorf("vincular área %s ao currículo: %w", persisted.ID, err)
				}
				linked[persisted.ID] = struct{}{}
				stored = append(stored, persisted)
			}

			id := persisted.ID
			parentID = &id
		}
	}

	return stored, nil
}

// storedArea é um nó de lattes.lattes_knowledge_areas como persistido. O payload do
// evento de currículo espelha a linha real, e não o texto informado pelo
// Lattes, que pode divergir em caixa e acentuação.
type storedArea struct {
	ID         uuid.UUID
	Name       string
	Normalized string
	Path       string
	Level      int
	ParentID   *uuid.UUID
}

// knowledgeAreaData converte os nós persistidos no contrato desnormalizado do
// evento: path vira skos:notation e ParentID vira skos:broader no consumidor.
func knowledgeAreaData(areas []storedArea) []graph_events.KnowledgeAreaData {
	result := make([]graph_events.KnowledgeAreaData, 0, len(areas))
	for _, area := range areas {
		result = append(result, graph_events.KnowledgeAreaData{
			ID:         area.ID,
			Name:       area.Name,
			Normalized: area.Normalized,
			Path:       area.Path,
			Level:      area.Level,
			ParentID:   area.ParentID,
		})
	}
	return result
}

// upsertKnowledgeArea devolve o nó correspondente a (pai, nome normalizado),
// criando-o se ainda não existir. A comparação do pai garante que a hierarquia
// inteira coincida, não apenas o nível e o nome.
func upsertKnowledgeArea(
	ctx context.Context,
	tx pgx.Tx,
	newID func() uuid.UUID,
	parentID *uuid.UUID,
	name string,
	normalized string,
	path string,
	level int,
) (storedArea, error) {
	var parentArg any
	if parentID != nil {
		parentArg = *parentID
	}

	area, err := scanStoredArea(tx.QueryRow(ctx, `
		INSERT INTO lattes.lattes_knowledge_areas
			(id, name, name_normalized, parent_id, level, path, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, now())
		ON CONFLICT DO NOTHING
		RETURNING id, name, name_normalized, parent_id, level, path
	`, newID(), name, normalized, parentArg, level, path))
	switch {
	case err == nil:
		return area, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return storedArea{}, fmt.Errorf("gravar área %q (nível %d): %w", name, level, err)
	}

	// A área já existia (ou foi criada por outra requisição concorrente). A
	// consulta é uma instrução separada para enxergar o commit de quem venceu a
	// corrida: no READ COMMITTED, o snapshot da instrução de INSERT não vê a
	// linha que foi inserida enquanto ele esperava pelo índice único.
	area, err = scanStoredArea(tx.QueryRow(ctx, `
		SELECT id, name, name_normalized, parent_id, level, path
		  FROM lattes.lattes_knowledge_areas
		 WHERE parent_id IS NOT DISTINCT FROM $1
		   AND name_normalized = $2
	`, parentArg, normalized))
	if err != nil {
		return storedArea{}, fmt.Errorf("buscar área %q (nível %d): %w", name, level, err)
	}
	return area, nil
}

// scanStoredArea lê a linha de lattes.lattes_knowledge_areas, convertendo o parent_id
// anulável no ponteiro usado pelo contrato do evento.
func scanStoredArea(row pgx.Row) (storedArea, error) {
	var (
		area     storedArea
		parentID sql.NullString
	)
	if err := row.Scan(
		&area.ID, &area.Name, &area.Normalized, &parentID, &area.Level, &area.Path,
	); err != nil {
		return storedArea{}, err
	}
	if parentID.Valid {
		parsed, err := uuid.Parse(parentID.String)
		if err != nil {
			return storedArea{}, err
		}
		area.ParentID = &parsed
	}
	return area, nil
}
