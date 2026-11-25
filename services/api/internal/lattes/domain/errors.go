package domain

import "errors"

var (
	ErrIdentityNotFound = errors.New("identidade Lattes não encontrada")

	ErrAmbiguousIdentity = errors.New("mais de uma identidade Lattes encontrada")

	ErrCurriculumNotFound = errors.New("currículo Lattes não encontrado")
)
