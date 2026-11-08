package domain

import "errors"

var (
	// ErrInvalidInput indica filtros ou parâmetros inválidos.
	ErrInvalidInput = errors.New("search: invalid input")
	// ErrUnavailable indica que o grafo não está acessível ou devolveu uma
	// resposta inválida.
	ErrUnavailable = errors.New("search: graph unavailable")
	// ErrTimeout indica que a consulta ao grafo excedeu o tempo limite.
	ErrTimeout = errors.New("search: graph timeout")
)
