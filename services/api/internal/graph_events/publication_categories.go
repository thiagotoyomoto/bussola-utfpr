package graph_events

import "strings"

// GraphPublicationCategories lista as únicas categorias de produção
// bibliográfica do Lattes materializadas no grafo (bibo:Document via
// brcris:hasPublication). As demais categorias continuam persistidas em
// lattes.professor_publication, mas não geram eventos para o outbox.
var GraphPublicationCategories = map[string]struct{}{
	"Trabalhos completos publicados em anais de congressos": {},
	"Artigos completos publicados em periódicos":             {},
	"Artigos aceitos para publicação":                         {},
	"Capítulos de livros publicados":                          {},
	"Livros publicados/organizados ou edições":                {},
}

// IsGraphPublicationCategory informa se a categoria deve ir para o grafo.
func IsGraphPublicationCategory(category string) bool {
	_, ok := GraphPublicationCategories[strings.TrimSpace(category)]
	return ok
}

// FilterGraphPublications mantém apenas as publicações elegíveis ao grafo,
// preservando ordem e posições originais. Sempre devolve slice não-nulo para
// manter a semântica "lista completa (inclusive vazia)" do evento.
func FilterGraphPublications(publications []ProfessorPublicationData) []ProfessorPublicationData {
	filtered := make([]ProfessorPublicationData, 0, len(publications))
	for _, publication := range publications {
		if !IsGraphPublicationCategory(publication.Category) {
			continue
		}
		filtered = append(filtered, publication)
	}
	return filtered
}
