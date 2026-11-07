package domain

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// NormalizeName remove acentos, pontuação, colapsa espaços e converte para
// minúsculas. É usada para comparar nomes do CNPq com o nome consultado.
func NormalizeName(value string) string {
	decomposed := norm.NFD.String(value)
	withoutMarks := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, decomposed)

	var builder strings.Builder
	for _, r := range strings.ToLower(withoutMarks) {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsSpace(r):
			builder.WriteRune(r)
		default:
			builder.WriteRune(' ')
		}
	}
	return strings.Join(strings.Fields(builder.String()), " ")
}

// Similarity calcula a aderência entre a consulta (nome + instituição) e um
// candidato. O nome pesa 0.7 e a instituição 0.3, como no módulo Java antigo.
func Similarity(expectedName, expectedInstitution, candidateName, candidateInstitution string) float64 {
	nameScore := tokenScore(NormalizeName(expectedName), NormalizeName(candidateName))
	institutionScore := tokenScore(NormalizeName(expectedInstitution), NormalizeName(candidateInstitution))
	score := 0.7*nameScore + 0.3*institutionScore
	if score < 0 {
		return 0
	}
	if score > 1 {
		return 1
	}
	return score
}

func tokenScore(left, right string) float64 {
	if left == "" && right == "" {
		return 1
	}
	if left == "" || right == "" {
		return 0
	}
	if left == right {
		return 1
	}

	leftTokens := uniqueTokens(left)
	rightTokens := uniqueTokens(right)
	intersection := 0
	for token := range leftTokens {
		if _, ok := rightTokens[token]; ok {
			intersection++
		}
	}
	return (2 * float64(intersection)) / float64(len(leftTokens)+len(rightTokens))
}

func uniqueTokens(value string) map[string]struct{} {
	tokens := make(map[string]struct{})
	for _, token := range strings.Fields(value) {
		tokens[token] = struct{}{}
	}
	return tokens
}
