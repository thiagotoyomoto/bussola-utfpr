package domain

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
)

// Store é a porta de persistência do módulo. Os métodos de conclusão devem
// gravar o resultado e mudar o status da requisição na mesma transação.
type Store interface {
	Enqueue(ctx context.Context, requestType RequestType, payload any) (uuid.UUID, error)
	Claim(ctx context.Context) (*Request, error)
	// CompleteIdentityAndEnqueueCurriculum grava a identidade, conclui a
	// requisição de identidade e enfileira o currículo na mesma transação,
	// devolvendo o ID da requisição de currículo criada.
	CompleteIdentityAndEnqueueCurriculum(ctx context.Context, requestID uuid.UUID, identity Identity) (uuid.UUID, error)
	CompleteCurriculum(ctx context.Context, requestID uuid.UUID, professorID uuid.UUID, content json.RawMessage) error
	Fail(ctx context.Context, requestID uuid.UUID, cause string) error
}

// Scraper é a porta de acesso ao CNPq via Playwright.
type Scraper interface {
	FindIdentity(ctx context.Context, fullName, institution string) (Identity, error)
	FetchCurriculum(ctx context.Context, ids CurriculumIDs) (FetchedCurriculum, error)
}

// CurriculumParser transforma o HTML do Lattes no JSON estruturado.
type CurriculumParser interface {
	Parse(html string) (json.RawMessage, error)
}
