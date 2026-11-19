package domain

import "errors"

var (
	ErrInvalidInput = errors.New("search: invalid input")

	ErrUnavailable = errors.New("search: graph unavailable")

	ErrTimeout = errors.New("search: graph timeout")
)
