package domain

import (
	"time"

	"github.com/google/uuid"
)

type AvailabilityStatus string

const (
	AvailabilityStatusAvailable   AvailabilityStatus = "available"
	AvailabilityStatusUnavailable AvailabilityStatus = "unavailable"
	AvailabilityStatusNotInformed AvailabilityStatus = "not_informed"
)

func IsValidAvailabilityStatus(status AvailabilityStatus) bool {
	switch status {
	case AvailabilityStatusAvailable,
		AvailabilityStatusUnavailable,
		AvailabilityStatusNotInformed:
		return true
	default:
		return false
	}
}

type Availability struct {
	ID             uuid.UUID
	ProfessorID    uuid.UUID
	AcademicTermID uuid.UUID
	AcademicTerm   AcademicTerm
	Status         AvailabilityStatus
	ThemeIDs       []uuid.UUID
	CreatedAt      time.Time
	UpdatedAt      *time.Time
}

type AvailabilityCreate struct {
	AcademicTermID uuid.UUID
	Status         AvailabilityStatus
	ThemeIDs       []uuid.UUID
}

type AvailabilityPatch struct {
	Status   *AvailabilityStatus
	ThemeIDs *[]uuid.UUID
}
