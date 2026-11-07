package scraper

import (
	"errors"
	"testing"

	"br.edu.utfpr.bussola/api/internal/lattes/domain"
)

func TestParseHitsExtractsNameAndID10(t *testing.T) {
	html := `
		<a href="javascript:abreDetalhe('K1234567A8')"><b>João da Silva</b></a>
		<a href="javascript:abreDetalhe('A987654321','Maria_Souza',124682,)">  Maria &amp; Souza </a>
	`

	hits := parseHits(html, 10)
	if len(hits) != 2 {
		t.Fatalf("parseHits() = %d hits, quer 2", len(hits))
	}
	if hits[0].LattesID10 != "K1234567A8" || hits[0].Name != "João da Silva" {
		t.Fatalf("primeiro hit = %+v", hits[0])
	}
	if hits[1].LattesID10 != "A987654321" || hits[1].Name != "Maria & Souza" {
		t.Fatalf("segundo hit = %+v", hits[1])
	}
}

func TestParseHitsHonorsMaxHits(t *testing.T) {
	html := `
		<a href="javascript:abreDetalhe('AAAAAAAAAA')">A</a>
		<a href="javascript:abreDetalhe('BBBBBBBBBB')">B</a>
	`

	if hits := parseHits(html, 1); len(hits) != 1 {
		t.Fatalf("parseHits() = %d hits, quer 1", len(hits))
	}
	if hits := parseHits(html, 0); len(hits) != 0 {
		t.Fatalf("parseHits() = %d hits, quer 0", len(hits))
	}
}

func TestExtractLattesID16(t *testing.T) {
	tests := map[string]string{
		"url":       `<a href="http://lattes.cnpq.br/1234567890123456">perfil</a>`,
		"id lattes": `<li>ID Lattes: 1234567890123456</li>`,
		"none":      `<p>sem identificador</p>`,
	}
	for name, html := range tests {
		t.Run(name, func(t *testing.T) {
			want := ""
			if name != "none" {
				want = "1234567890123456"
			}
			if got := extractLattesID16(html); got != want {
				t.Fatalf("extractLattesID16() = %q, quer %q", got, want)
			}
		})
	}
}

func TestExtractLattesID16PrefersAuthorHeader(t *testing.T) {
	html := `
		<ul class="informacoes-autor">ID Lattes: 1111111111111111</ul>
		<p>Coautor: http://lattes.cnpq.br/2222222222222222</p>
	`
	if got := extractLattesID16(html); got != "1111111111111111" {
		t.Fatalf("extractLattesID16() = %q, quer o ID do cabeçalho", got)
	}
}

func TestExtractAuthoritativeName(t *testing.T) {
	html := `<h2 class="nome destaque">  Maria   da Silva </h2>`
	if got := extractAuthoritativeName(html); got != "Maria da Silva" {
		t.Fatalf("extractAuthoritativeName() = %q", got)
	}
}

func TestPickHitUsesNormalizedName(t *testing.T) {
	hits := []Hit{
		{Name: "João da Silva", LattesID10: "AAAAAAAAAA"},
		{Name: "Maria Souza", LattesID10: "BBBBBBBBBB"},
	}

	hit, err := pickHit(hits, "JOAO DA SILVA", "UTFPR")
	if err != nil {
		t.Fatalf("pickHit() error = %v", err)
	}
	if hit.LattesID10 != "AAAAAAAAAA" {
		t.Fatalf("pickHit() = %+v", hit)
	}
}

func TestPickHitFallsBackToSimilarity(t *testing.T) {
	hits := []Hit{
		{Name: "João da Silva", LattesID10: "AAAAAAAAAA"},
		{Name: "Maria Souza", LattesID10: "BBBBBBBBBB"},
	}

	hit, err := pickHit(hits, "Joao Silva", "UTFPR")
	if err != nil {
		t.Fatalf("pickHit() error = %v", err)
	}
	if hit.LattesID10 != "AAAAAAAAAA" {
		t.Fatalf("pickHit() = %+v", hit)
	}
}

func TestPickHitRejectsMissingAndAmbiguous(t *testing.T) {
	if _, err := pickHit([]Hit{{Name: "Maria", LattesID10: "AAAAAAAAAA"}}, "João", "UTFPR"); !errors.Is(err, domain.ErrIdentityNotFound) {
		t.Fatalf("pickHit() error = %v, quer ErrIdentityNotFound", err)
	}

	ambiguous := []Hit{
		{Name: "João da Silva", LattesID10: "AAAAAAAAAA"},
		{Name: "João da Silva", LattesID10: "BBBBBBBBBB"},
	}
	if _, err := pickHit(ambiguous, "João da Silva", "UTFPR"); !errors.Is(err, domain.ErrAmbiguousIdentity) {
		t.Fatalf("pickHit() error = %v, quer ErrAmbiguousIdentity", err)
	}
}
