package domain

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
)

type Store interface {
	SaveIdentity(ctx context.Context, identity Identity) error
	SaveCurriculum(ctx context.Context, professorID uuid.UUID, content json.RawMessage) error

	// EnqueueIdentityRequest registra um pedido manual de identidade no
	// registry.outbox (mesmo caminho do fluxo automático via CreateProfessor).
	EnqueueIdentityRequest(ctx context.Context, request IdentityRequest) (uuid.UUID, error)
	// EnqueueCurriculumRequest registra um pedido manual de currículo no
	// lattes.outbox (mesmo caminho do fluxo automático via SaveIdentity).
	EnqueueCurriculumRequest(ctx context.Context, request CurriculumRequest) (uuid.UUID, error)
}

type Scraper interface {
	FindIdentity(ctx context.Context, fullName, institution string) (Identity, error)
	FetchCurriculum(ctx context.Context, ids CurriculumIDs) (FetchedCurriculum, error)
}

type CurriculumParser interface {
	Parse(html string) (json.RawMessage, error)
}
