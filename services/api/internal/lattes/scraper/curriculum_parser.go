package scraper

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	stdhtml "html"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

type CurriculumParser struct{}

func NewCurriculumParser() *CurriculumParser {
	return &CurriculumParser{}
}

func (p *CurriculumParser) Parse(html string) (json.RawMessage, error) {
	if strings.TrimSpace(html) == "" {
		return nil, errors.New("lattes: HTML do currículo vazio")
	}
	document, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, fmt.Errorf("lattes: interpretar HTML do currículo: %w", err)
	}

	content := extractCurriculum(document)

	raw, err := json.Marshal(content)
	if err != nil {
		return nil, fmt.Errorf("lattes: serializar currículo: %w", err)
	}
	return raw, nil
}

var (
	technicalCategories = map[string]struct{}{
		"Programas de computador sem registro": {},
		"Produtos tecnológicos":                {},
		"Processos ou técnicas":                {},
		"Trabalhos técnicos":                   {},
		"Demais tipos de produção técnica":     {},
	}
	projectSections = []struct {
		name     string
		category string
	}{
		{"ProjetosPesquisa", "research"},
		{"ProjetosExtensao", "extension"},
		{"ProjetosDesenvolvimento", "development"},
		{"OutrosProjetos", "other"},
	}
	yearPattern            = regexp.MustCompile(`\b(?:19|20)\d{2}\b`)
	productionCountPattern = regexp.MustCompile(`\d+`)
	orcidPattern           = regexp.MustCompile(`https?://orcid\.org/\S+`)
	orcidIDPattern         = regexp.MustCompile(`[0-9Xx]{4}-[0-9Xx]{4}-[0-9Xx]{4}-[0-9Xx]{4}`)
	// O Lattes separa a lista de autores do título da publicação com " . " e o
	// título do veículo com ". ". A hipótese do plano (título dentro de <b>) não
	// se confirmou: o <b> marca o nome do próprio docente na lista de autores.
	authorSeparatorPattern = regexp.MustCompile(`\s+\.\s+`)
	titleEndPattern        = regexp.MustCompile(`\.\s`)
)

func extractCurriculum(document *goquery.Document) map[string]any {
	identificationSection := sectionByName(document, "Identificacao")
	educationSection := sectionByName(document, "FormacaoAcademicaTitulacao")
	linesSection := sectionByName(document, "LinhaPesquisa")
	areasSection := sectionByName(document, "AreasAtuacao")
	productionSection := sectionByName(document, "ProducoesCientificas")
	orientationsSection := sectionByName(document, "Orientacoes")

	productionRecords := parseTransformRecords(productionSection, false, false)
	publications := make([]map[string]any, 0, len(productionRecords))
	for _, record := range productionRecords {
		category, _ := record["category"].(string)
		if _, technical := technicalCategories[category]; technical {
			continue
		}
		publications = append(publications, record)
	}

	return map[string]any{
		"identification": parseIdentification(identificationSection),
		"education":      parseLayoutRecords(educationSection, false),
		"research_lines": parseResearchLines(linesSection),
		"research_areas": parseAreas(areasSection),
		"projects":       parseProjects(document),
		"publications":   publications,
		"orientations":   parseOrientations(orientationsSection),
	}
}

func sectionByName(document *goquery.Document, name string) *goquery.Selection {
	var result *goquery.Selection
	document.Find("div.title-wrapper").EachWithBreak(func(_ int, section *goquery.Selection) bool {
		if section.ChildrenFiltered(fmt.Sprintf("a[name='%s']", name)).Length() > 0 {
			result = section
			return false
		}
		return true
	})
	return result
}

func dataCell(section *goquery.Selection) *goquery.Selection {
	if section == nil || section.Length() == 0 {
		return nil
	}
	cell := section.ChildrenFiltered("div.data-cell").First()
	if cell.Length() == 0 {
		return nil
	}
	return cell
}

func parseLayoutRecords(section *goquery.Selection, includeInstitution bool) []map[string]any {
	cell := dataCell(section)
	if cell == nil {
		return []map[string]any{}
	}

	children := cell.Children()
	records := make([]map[string]any, 0)
	currentPeriod := ""
	children.Each(func(index int, tag *goquery.Selection) {
		if !tag.HasClass("layout-cell-3") {
			return
		}
		detail := children.Eq(index + 1)
		if detail.Length() == 0 || !detail.HasClass("layout-cell-9") {
			return
		}

		if period := cleanText(tag); period != "" {
			currentPeriod = period
		}
		details := cleanText(detail)
		if details == "" {
			return
		}

		record := map[string]any{
			"period":  currentPeriod,
			"details": details,
		}
		if includeInstitution {
			if institution := previousMatching(section, detail, "div.inst_back"); institution != nil {
				record["institution"] = cleanText(institution)
			}
		}
		records = append(records, record)
	})
	return records
}

func parseResearchLines(section *goquery.Selection) []map[string]any {
	cell := dataCell(section)
	if cell == nil {
		return []map[string]any{}
	}

	children := cell.Children()
	records := make([]map[string]any, 0)
	children.Each(func(index int, tag *goquery.Selection) {
		if !tag.HasClass("layout-cell-3") || cleanText(tag) == "" {
			return
		}
		title := children.Eq(index + 1)
		if title.Length() == 0 || !title.HasClass("layout-cell-9") {
			return
		}

		details := ""
		nextPeriod := children.Eq(index + 2)
		nextDetails := children.Eq(index + 3)
		if nextPeriod.Length() > 0 &&
			nextPeriod.HasClass("layout-cell-3") &&
			cleanText(nextPeriod) == "" &&
			nextDetails.Length() > 0 &&
			nextDetails.HasClass("layout-cell-9") {
			details = cleanText(nextDetails)
		}

		record := map[string]any{
			"title":   cleanText(title),
			"details": details,
		}
		if objective := extractField(
			details,
			"Objetivo",
			[]string{"Grande área", "Grande Área", "Palavras-chave"},
		); objective != "" {
			record["objective"] = objective
		}
		if keywords := extractField(details, "Palavras-chave", nil); keywords != "" {
			record["keywords"] = keywords
		}
		records = append(records, record)
	})
	return records
}

func parseAreas(section *goquery.Selection) []map[string]any {
	cell := dataCell(section)
	if cell == nil {
		return []map[string]any{}
	}

	children := cell.Children()
	areas := make([]map[string]any, 0)
	children.Each(func(index int, tag *goquery.Selection) {
		if !tag.HasClass("layout-cell-3") || cleanText(tag) == "" {
			return
		}
		detail := children.Eq(index + 1)
		if detail.Length() == 0 || !detail.HasClass("layout-cell-9") {
			return
		}

		text := cleanText(detail)
		area := map[string]any{"details": text}
		for _, field := range []struct {
			label string
			key   string
		}{
			{"Grande área", "large_area"},
			{"Grande Área", "large_area"},
			{"Área", "area"},
			{"Subárea", "subarea"},
			{"Especialidade", "specialty"},
		} {
			value := extractField(text, field.label, []string{"Área", "Subárea", "Especialidade"})
			if value != "" {
				area[field.key] = value
			}
		}
		areas = append(areas, area)
	})
	return areas
}

func parseProjects(document *goquery.Document) []map[string]any {
	projects := make([]map[string]any, 0)
	for _, projectSection := range projectSections {
		section := sectionByName(document, projectSection.name)
		if section == nil {
			continue
		}
		section.Find("a[name^='PP_']").Each(func(_ int, anchor *goquery.Selection) {
			var siblings []*goquery.Selection
			anchor.NextAll().EachWithBreak(func(_ int, sibling *goquery.Selection) bool {
				if sibling.Is("a") {
					name, _ := sibling.Attr("name")
					if strings.HasPrefix(name, "PP_") {
						return false
					}
				}
				siblings = append(siblings, sibling)
				return true
			})

			var periods, texts []*goquery.Selection
			for _, sibling := range siblings {
				if sibling.HasClass("layout-cell-3") {
					periods = append(periods, sibling)
				}
				if sibling.HasClass("layout-cell-9") {
					texts = append(texts, sibling)
				}
			}
			if len(periods) == 0 || len(texts) == 0 {
				return
			}

			details := make([]string, 0, len(texts)-1)
			for _, text := range texts[1:] {
				if value := cleanText(text); value != "" {
					details = append(details, value)
				}
			}
			project := map[string]any{
				"category": projectSection.category,
				"period":   cleanText(periods[0]),
				"title":    cleanText(texts[0]),
				"details":  strings.Join(details, " "),
			}
			for key, value := range projectFields(project["details"].(string)) {
				project[key] = value
			}
			projects = append(projects, project)
		})
	}
	return projects
}

func projectFields(details string) map[string]any {
	labels := []string{
		"Descrição",
		"Situação",
		"Natureza",
		"Alunos envolvidos",
		"Integrantes",
		"Financiador(es)",
		"Número de produções C, T & A",
	}
	keyNames := map[string]string{
		"Descrição":                    "description",
		"Situação":                     "status",
		"Natureza":                     "nature",
		"Alunos envolvidos":            "students_involved",
		"Integrantes":                  "members",
		"Financiador(es)":              "funders",
		"Número de produções C, T & A": "production_count",
	}

	result := make(map[string]any)
	for index, label := range labels {
		value := extractField(details, label, labels[index+1:])
		if value == "" {
			continue
		}
		result[keyNames[label]] = value
	}

	if members, ok := result["members"].(string); ok {
		result["members"] = parseMembers(members)
	}
	if productionCount, ok := result["production_count"].(string); ok {
		if match := productionCountPattern.FindString(productionCount); match != "" {
			if count, err := strconv.Atoi(match); err == nil {
				result["production_count"] = count
			} else {
				result["production_count"] = nil
			}
		} else {
			result["production_count"] = nil
		}
	}
	return result
}

func parseMembers(text string) []map[string]string {
	members := make([]map[string]string, 0)
	for _, member := range regexp.MustCompile(`\s*/\s*`).Split(text, -1) {
		member = strings.TrimSpace(member)
		if member == "" {
			continue
		}
		if index := strings.LastIndex(member, " - "); index >= 0 {
			members = append(members, map[string]string{
				"name": strings.TrimSpace(member[:index]),
				"role": strings.TrimSpace(member[index+3:]),
			})
			continue
		}
		members = append(members, map[string]string{"name": member})
	}
	return members
}

func parseTransformRecords(section *goquery.Selection, statusFromInstitution, categoryFromInstitution bool) []map[string]any {
	if section == nil || section.Length() == 0 {
		return []map[string]any{}
	}

	records := make([]map[string]any, 0)
	section.Find("span.transform").Each(func(_ int, transform *goquery.Selection) {
		text := cleanText(transform)
		title, details := publicationTitleAndDetails(transform, text)
		record := map[string]any{
			"category": "",
			"title":    title,
			"details":  details,
			"text":     text,
		}
		if categoryFromInstitution {
			record["category"] = cleanText(previousMatching(section, transform, "div.inst_back"))
		} else {
			record["category"] = cleanText(previousMatching(section, transform, "div.cita-artigos"))
		}
		if statusFromInstitution {
			record["status"] = cleanText(previousMatching(section, transform, "div.inst_back"))
		}

		year := transform.Find("[data-tipo-ordenacao='ano']").First()
		if year.Length() > 0 {
			record["year"] = cleanText(year)
		} else if years := yearPattern.FindAllString(text, -1); len(years) > 0 {
			record["year"] = years[len(years)-1]
		}

		article := closestByClass(transform, "artigo-completo")
		if article != nil {
			doi := article.Find("a.icone-doi").First()
			if href, ok := doi.Attr("href"); ok && href != "" {
				record["doi"] = href
			}
		}
		records = append(records, record)
	})
	return records
}

// parseOrientations extrai a versão raw das orientações e supervisões do
// docente (seção Orientacoes do HTML público). Cada registro preserva o
// texto integral da citação (text), o status (em andamento / concluídas,
// vindo do div.inst_back mais próximo) e a categoria (tipo de orientação,
// vindo do div.cita-artigos mais próximo). Nenhuma normalização é feita
// nesta etapa; a separação em tabela própria é uma task futura.
func parseOrientations(section *goquery.Selection) []map[string]any {
	if section == nil || section.Length() == 0 {
		return []map[string]any{}
	}

	records := make([]map[string]any, 0)
	section.Find("span.transform").Each(func(_ int, transform *goquery.Selection) {
		text := cleanText(transform)
		if text == "" {
			return
		}
		records = append(records, map[string]any{
			"status":   cleanText(previousMatching(section, transform, "div.inst_back")),
			"category": cleanText(previousMatching(section, transform, "div.cita-artigos")),
			"text":     text,
		})
	})
	return records
}

// publicationTitleAndDetails separa a citação do Lattes em título e restante.
// O formato observado no HTML público é "AUTORES . TÍTULO. VEÍCULO ..."; o
// segmento em negrito (<b>) marca o nome do próprio docente entre os autores,
// não o título. Quando o separador de autores não é localizado, mantém-se o
// fallback combinado com as tasks seguintes: title = texto completo, details = "".
func publicationTitleAndDetails(transform *goquery.Selection, fallback string) (string, string) {
	citation := publicationCitation(transform)
	if citation == "" {
		citation = fallback
	}

	authors := authorSeparatorPattern.FindStringIndex(citation)
	if authors == nil {
		return fallback, ""
	}

	remainder := citation[authors[1]:]
	titleEnd := len(remainder)
	if end := titleEndPattern.FindStringIndex(remainder); end != nil {
		titleEnd = end[1]
	}

	title := strings.TrimSpace(remainder[:titleEnd])
	title = strings.TrimSpace(strings.TrimSuffix(title, "."))
	if title == "" {
		return fallback, ""
	}

	details := joinCitationParts(citation[:authors[0]], remainder[titleEnd:])
	return title, details
}

func joinCitationParts(authors, rest string) string {
	authors = strings.TrimSpace(authors)
	rest = strings.TrimSpace(rest)
	var details string
	switch {
	case authors == "":
		details = rest
	case rest == "":
		details = authors
	case strings.HasSuffix(authors, "."):
		details = authors + " " + rest
	default:
		details = authors + ". " + rest
	}
	details = strings.Join(strings.Fields(details), " ")
	return strings.TrimSuffix(details, " .")
}

func publicationCitation(transform *goquery.Selection) string {
	clone := transform.Clone()
	clone.Find("span.informacao-artigo, span.citado, img").Remove()
	return cleanText(clone)
}

func parseIdentification(section *goquery.Selection) map[string]any {
	cell := dataCell(section)
	if cell == nil {
		return map[string]any{}
	}

	result := make(map[string]any)
	children := cell.Children()
	children.Each(func(index int, tag *goquery.Selection) {
		if !tag.HasClass("layout-cell-3") {
			return
		}
		label := cleanText(tag)
		if label == "" {
			return
		}
		value := children.Eq(index + 1)
		if value.Length() == 0 || !value.HasClass("layout-cell-9") {
			return
		}
		result[strings.ToLower(label)] = cleanText(value)
	})

	if citationNames, ok := result["nome em citações bibliográficas"].(string); ok {
		delete(result, "nome em citações bibliográficas")
		names := make([]string, 0)
		for _, name := range strings.Split(citationNames, ";") {
			if trimmed := strings.TrimSpace(name); trimmed != "" {
				names = append(names, trimmed)
			}
		}
		result["citation_names"] = names
	}
	delete(result, "lattes id")
	if orcidValue, ok := result["orcid id"].(string); ok {
		delete(result, "orcid id")
		orcidURL := orcidPattern.FindString(orcidValue)
		if orcidURL == "" {
			orcidURL = strings.TrimLeft(orcidValue, "? ")
		}
		result["orcid_url"] = orcidURL
		if orcidID := orcidIDPattern.FindString(orcidURL); orcidID != "" {
			result["orcid_id"] = orcidID
		}
	}
	if nationality, ok := result["país de nacionalidade"].(string); ok {
		delete(result, "país de nacionalidade")
		result["nationality"] = nationality
	}
	delete(result, "nome")
	return result
}

func extractField(text, label string, followingLabels []string) string {
	labelPattern := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(label) + `:`)
	for _, location := range labelPattern.FindAllStringIndex(text, -1) {
		if !labelBoundary(text, location[0], label) {
			continue
		}

		start := location[1]
		end := len(text)
		for _, following := range followingLabels {
			followingPattern := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(following) + `:`)
			for _, next := range followingPattern.FindAllStringIndex(text[start:], -1) {
				absolute := start + next[0]
				if !labelBoundary(text, absolute, following) {
					continue
				}
				if absolute < end {
					end = absolute
				}
				break
			}
		}
		return strings.Trim(text[start:end], " ;./")
	}
	return ""
}

func labelBoundary(text string, index int, label string) bool {
	if index > 0 {
		previous, _ := utf8.DecodeLastRuneInString(text[:index])
		if unicode.IsLetter(previous) || unicode.IsDigit(previous) {
			return false
		}
		if label == "Área" || label == "Grande Área" {
			if strings.HasSuffix(strings.ToLower(text[:index]), "grande ") {
				return false
			}
		}
	}
	return true
}

func previousMatching(section, target *goquery.Selection, selector string) *goquery.Selection {
	if section == nil || target == nil || target.Length() == 0 {
		return nil
	}
	var found *goquery.Selection
	section.Find("*").EachWithBreak(func(_ int, candidate *goquery.Selection) bool {
		if candidate.Get(0) == target.Get(0) {
			return false
		}
		if candidate.Is(selector) {
			found = candidate
		}
		return true
	})
	return found
}

func closestByClass(selection *goquery.Selection, className string) *goquery.Selection {
	for current := selection; current != nil && current.Length() > 0; current = current.Parent() {
		if current.HasClass(className) {
			return current
		}
	}
	return nil
}

func cleanText(selection *goquery.Selection) string {
	if selection == nil || selection.Length() == 0 {
		return ""
	}

	var builder strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			builder.WriteString(node.Data)
			builder.WriteByte(' ')
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	selection.Each(func(_ int, current *goquery.Selection) {
		if len(current.Nodes) > 0 {
			walk(current.Nodes[0])
		}
	})

	text := stdhtml.UnescapeString(builder.String())
	return strings.Join(strings.Fields(text), " ")
}
