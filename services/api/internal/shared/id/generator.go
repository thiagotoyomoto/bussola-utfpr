package id

import "github.com/google/uuid"

type Generator struct{}

func (Generator) New() uuid.UUID {
	return uuid.Must(uuid.NewV7())
}
