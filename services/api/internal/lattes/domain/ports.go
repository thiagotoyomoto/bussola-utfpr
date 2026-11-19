package domain

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
)

type Store interface {
	Enqueue(ctx context.Context, requestType RequestType, payload any) (uuid.UUID, error)
	Claim(ctx context.Context) (*Request, error)

	CompleteIdentityAndEnqueueCurriculum(ctx context.Context, requestID uuid.UUID, identity Identity) (uuid.UUID, error)
	CompleteCurriculum(ctx context.Context, requestID uuid.UUID, professorID uuid.UUID, content json.RawMessage) error
	Fail(ctx context.Context, requestID uuid.UUID, cause string) error
}

type Scraper interface {
	FindIdentity(ctx context.Context, fullName, institution string) (Identity, error)
	FetchCurriculum(ctx context.Context, ids CurriculumIDs) (FetchedCurriculum, error)
}

type CurriculumParser interface {
	Parse(html string) (json.RawMessage, error)
}
