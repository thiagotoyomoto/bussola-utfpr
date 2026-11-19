package domain

import "errors"

var (
	ErrNoPendingRequest = errors.New("nenhuma requisição pendente")

	ErrIdentityNotFound = errors.New("identidade Lattes não encontrada")

	ErrAmbiguousIdentity = errors.New("mais de uma identidade Lattes encontrada")

	ErrCurriculumNotFound = errors.New("currículo Lattes não encontrado")

	ErrRequestNotProcessing = errors.New("requisição não está em processamento")
)
