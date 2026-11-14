package graph_events

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNormalizePersonName(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "converte para minúsculas",
			input: "MARIA SILVA",
			want:  "maria silva",
		},
		{
			name:  "remove acentos",
			input: "João da Conceição",
			want:  "joao da conceicao",
		},
		{
			name:  "remove acentos já decompostos em NFD",
			input: "Joa\u0303o Jose\u0301",
			want:  "joao jose",
		},
		{
			name:  "colapsa espaços, tabs e quebras de linha",
			input: "  João \t da\n\nSilva  ",
			want:  "joao da silva",
		},
		{
			name:  "preserva espaços em vez de gerar slug com hífens",
			input: "João da Silva",
			want:  "joao da silva",
		},
		{
			name:  "preserva hífen interno",
			input: "Ana-Maria de Souza",
			want:  "ana-maria de souza",
		},
		{
			name:  "entrada vazia",
			input: "",
			want:  "",
		},
		{
			name:  "entrada só com espaços",
			input: " \t\n ",
			want:  "",
		},
		{
			name:  "só pontuação não vira vazio",
			input: "!!!",
			want:  "!!!",
		},
		{
			name:  "remove caracteres de controle",
			input: "Ma\x00ria\x07 Silva",
			want:  "maria silva",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := normalizePersonName(test.input); got != test.want {
				t.Fatalf("normalizePersonName(%q) = %q, esperado %q", test.input, got, test.want)
			}
		})
	}
}

func TestNormalizePersonNameLimit(t *testing.T) {
	t.Run("trunca em 200 caracteres normalizados", func(t *testing.T) {
		got := normalizePersonName(strings.Repeat("Á", 250))

		want := strings.Repeat("a", maxPersonNameLength)
		if got != want {
			t.Fatalf("resultado com %d caracteres, esperado %d", utf8.RuneCountInString(got), len(want))
		}
		if count := utf8.RuneCountInString(got); count != maxPersonNameLength {
			t.Fatalf("quantidade de caracteres = %d, esperado %d", count, maxPersonNameLength)
		}
	})

	t.Run("não deixa espaço no fim após truncar", func(t *testing.T) {
		input := strings.Repeat("a", maxPersonNameLength-1) + " b"
		got := normalizePersonName(input)

		want := strings.Repeat("a", maxPersonNameLength-1)
		if got != want {
			t.Fatalf("resultado termina em espaço ou tem tamanho inesperado: %q", got)
		}
	})
}

func TestTruncateRunes(t *testing.T) {
	tests := []struct {
		name  string
		value string
		limit int
		want  string
	}{
		{name: "menor que o limite", value: "maria", limit: 10, want: "maria"},
		{name: "exatamente no limite", value: "maria", limit: 5, want: "maria"},
		{name: "corta multibyte", value: "ação", limit: 2, want: "aç"},
		{name: "limite zero", value: "maria", limit: 0, want: ""},
		{name: "limite negativo", value: "maria", limit: -1, want: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := truncateRunes(test.value, test.limit); got != test.want {
				t.Fatalf("truncateRunes(%q, %d) = %q, esperado %q", test.value, test.limit, got, test.want)
			}
		})
	}
}
