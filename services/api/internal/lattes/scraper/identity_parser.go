package scraper

import (
	stdhtml "html"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"br.edu.utfpr.bussola/api/internal/lattes/domain"
)

// Hit é um resultado da busca textual do CNPq.
type Hit struct {
	Name       string
	LattesID10 string
}

var (
	resultLinkPattern = regexp.MustCompile(
		`(?is)<a\b[^>]*?abreDetalhe\(\s*['"]([A-Za-z0-9]{10})['"][^>]*>(.*?)</a>`,
	)
	lattesID16Pattern = regexp.MustCompile(
		`(?i)lattes\.cnpq\.br/(\d{16})|ID Lattes:\s*(\d{16})`,
	)
	authoritativeNamePattern = regexp.MustCompile(
		`(?is)<h2[^>]*class\s*=\s*"[^"]*\bnome\b[^"]*"[^>]*>(.*?)</h2>`,
	)
	htmlTagPattern = regexp.MustCompile(`<[^>]+>`)
)

// parseHits extrai os links javascript:abreDetalhe('ID10') do HTML de busca.
func parseHits(html string, maxHits int) []Hit {
	if strings.TrimSpace(html) == "" || maxHits <= 0 {
		return nil
	}

	matches := resultLinkPattern.FindAllStringSubmatch(html, maxHits)
	hits := make([]Hit, 0, len(matches))
	for _, match := range matches {
		hits = append(hits, Hit{
			Name:       plainText(match[2]),
			LattesID10: match[1],
		})
	}
	return hits
}

// extractLattesID16 procura o ID numérico de 16 dígitos no HTML. Dá
// preferência ao cabeçalho `ul.informacoes-autor` para não capturar o ID de
// outra pessoa citada no corpo do currículo.
func extractLattesID16(rawHTML string) string {
	if document, err := goquery.NewDocumentFromReader(strings.NewReader(rawHTML)); err == nil {
		authorInfo := cleanText(document.Find("ul.informacoes-autor").First())
		if match := lattesID16Pattern.FindStringSubmatch(authorInfo); len(match) > 1 {
			for i := 1; i < len(match); i++ {
				if match[i] != "" {
					return match[i]
				}
			}
		}
	}
	for _, match := range lattesID16Pattern.FindAllStringSubmatch(rawHTML, -1) {
		for i := 1; i < len(match); i++ {
			if match[i] != "" {
				return match[i]
			}
		}
	}
	return ""
}

// extractAuthoritativeName lê o nome do cabeçalho h2.nome do currículo.
func extractAuthoritativeName(html string) string {
	match := authoritativeNamePattern.FindStringSubmatch(html)
	if len(match) != 2 {
		return ""
	}
	return plainText(match[1])
}

func plainText(fragment string) string {
	withoutTags := htmlTagPattern.ReplaceAllString(fragment, " ")
	return strings.Join(strings.Fields(stdhtml.UnescapeString(withoutTags)), " ")
}

// pickHit escolhe o resultado com nome exato (sem acentos/caixa/pontuação).
// Se não houver exato, aceita o melhor candidato com similaridade alta e
// rejeita empates.
func pickHit(hits []Hit, fullName, institution string) (Hit, error) {
	wanted := domain.NormalizeName(fullName)
	var (
		found     Hit
		foundID   string
		hasMatch  bool
		ambiguous bool
	)
	for _, hit := range hits {
		if domain.NormalizeName(hit.Name) != wanted {
			continue
		}
		if hasMatch && foundID != hit.LattesID10 {
			ambiguous = true
			continue
		}
		found = hit
		foundID = hit.LattesID10
		hasMatch = true
	}
	if ambiguous {
		return Hit{}, domain.ErrAmbiguousIdentity
	}
	if hasMatch {
		return found, nil
	}

	const minimumSimilarity = 0.85
	bestScore := -1.0
	best := Hit{}
	bestAmbiguous := false
	for _, hit := range hits {
		score := domain.Similarity(fullName, institution, hit.Name, institution)
		switch {
		case score > bestScore+0.0001:
			bestScore = score
			best = hit
			bestAmbiguous = false
		case score > bestScore-0.0001 && hit.LattesID10 != best.LattesID10:
			bestAmbiguous = true
		}
	}
	if bestScore < minimumSimilarity || bestAmbiguous {
		if bestScore >= minimumSimilarity {
			return Hit{}, domain.ErrAmbiguousIdentity
		}
		return Hit{}, domain.ErrIdentityNotFound
	}
	return best, nil
}
