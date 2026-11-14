package graph_events

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// maxPersonNameLength limita o nome usado na busca. O limite é aplicado ao
// valor já normalizado, em runas, para não cortar caracteres multibyte.
const maxPersonNameLength = 200

// NormalizePersonName e a normalizacao canonica de nomes de pessoa do grafo
// (minusculas, sem acentos, espacos colapsados). Vive neste pacote para que
// produtores (API) e consumidor (graph-writer) gerem a mesma chave
// bussola:normalizedName a partir de uma unica implementacao.
func NormalizePersonName(value string) string {
	return normalizePersonName(value)
}

// normalizePersonName prepara um nome de pessoa para comparação com
// bussola:normalizedName: minúsculas, sem acentos, espaços colapsados e sem
// caracteres de controle.
//
// Diferente de normalizeAreaName do módulo lattes, a função preserva os
// espaços entre as palavras em vez de gerar um slug com hífens. A entrada é
// decomposta em NFD para que as marcas diacríticas possam ser removidas sem
// alterar a letra base.
func normalizePersonName(value string) string {
	var builder strings.Builder
	builder.Grow(len(value))

	// NFD separa a letra base das marcas combinantes (por exemplo, "ã" vira
	// "a" + combining tilde), que são descartadas no laço abaixo.
	decomposed := norm.NFD.String(value)
	pendingSpace := false

	for _, r := range decomposed {
		switch {
		case unicode.Is(unicode.Mn, r):
			// Marca diacrítica: a letra base já foi escrita.
		case unicode.IsSpace(r):
			// Espaços, tabs e quebras de linha viram um único espaço.
			pendingSpace = true
		case unicode.IsControl(r):
			// Demais caracteres de controle são removidos.
		default:
			if pendingSpace && builder.Len() > 0 {
				builder.WriteByte(' ')
			}
			pendingSpace = false
			builder.WriteRune(unicode.ToLower(r))
		}
	}

	return truncateRunes(builder.String(), maxPersonNameLength)
}

// truncateRunes devolve os primeiros limit caracteres de value. O resultado é
// aparado porque o corte pode terminar em um espaço.
func truncateRunes(value string, limit int) string {
	if limit < 0 {
		return ""
	}

	count := 0
	for index := range value {
		if count == limit {
			return strings.TrimSpace(value[:index])
		}
		count++
	}
	return strings.TrimSpace(value)
}
