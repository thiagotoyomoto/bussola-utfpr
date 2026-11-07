package domain

import "errors"

var (
	// ErrNoPendingRequest é retornado quando não há requisição para processar.
	ErrNoPendingRequest = errors.New("nenhuma requisição pendente")
	// ErrIdentityNotFound indica que nenhum currículo com o nome exato foi achado.
	ErrIdentityNotFound = errors.New("identidade Lattes não encontrada")
	// ErrAmbiguousIdentity indica mais de um currículo com o mesmo nome.
	ErrAmbiguousIdentity = errors.New("mais de uma identidade Lattes encontrada")
	// ErrCurriculumNotFound indica que o HTML do currículo não foi obtido.
	ErrCurriculumNotFound = errors.New("currículo Lattes não encontrado")
	// ErrRequestNotProcessing indica que a requisição perdeu o lease ou já foi
	// concluída por outro worker.
	ErrRequestNotProcessing = errors.New("requisição não está em processamento")
)
