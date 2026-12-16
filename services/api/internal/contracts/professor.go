package contracts

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// ProfessorByEmailPath é a rota pública do registry para localizar um docente
// pelo e-mail institucional. Auth e registry compartilham este contrato sem
// acoplar seus schemas ou stores.
const ProfessorByEmailPath = "/registry/v1/professor/by-email"

// ErrProfessorNotFound indica que não há docente ativo com o e-mail buscado.
var ErrProfessorNotFound = errors.New("contracts: professor not found")

// ErrProfessorUserConflict indica que o docente ou o usuário já está vinculado
// a outro registro em registry.professor_user.
var ErrProfessorUserConflict = errors.New("contracts: professor user conflict")

// Professor é o subconjunto do cadastro docente exposto pelo contrato de busca.
type Professor struct {
	ID                   uuid.UUID `json:"id"`
	OrganizationalUnitID uuid.UUID `json:"organizational_unit_id"`
	FullName             string    `json:"full_name"`
	Email                string    `json:"email"`
}

// ProfessorLookup é o contrato usado pelo auth para buscar um professor pelo
// e-mail do usuário autenticado, sem acessar diretamente as tabelas do registry.
type ProfessorLookup interface {
	FindProfessorByEmail(ctx context.Context, email string) (*Professor, error)
}

// ProfessorUserLinker associa, no registry, um docente a um usuário do auth.
// O user_id é tratado como identificador opaco (sem FK cross-schema).
type ProfessorUserLinker interface {
	LinkProfessorUser(ctx context.Context, professorID, userID uuid.UUID) error
}
