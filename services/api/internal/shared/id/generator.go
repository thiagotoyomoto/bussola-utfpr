// Package id centraliza a geração de identificadores compartilhados entre os
// módulos do Bússola.
package id

import "github.com/google/uuid"

// Generator gera IDs no formato UUIDv7, que é ordenável por tempo.
// É stateless e seguro para uso concorrente.
type Generator struct{}

// New retorna um novo UUIDv7.
func (Generator) New() uuid.UUID {
	return uuid.Must(uuid.NewV7())
}
