package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

type IdentityRequest struct {
	ProfessorID uuid.UUID `json:"professor_id"`
	FullName    string    `json:"full_name"`
	Institution string    `json:"institution"`
}

func (r IdentityRequest) Validate() error {
	if r.ProfessorID == uuid.Nil {
		return errors.New("professor_id é obrigatório")
	}
	if strings.TrimSpace(r.FullName) == "" {
		return errors.New("full_name é obrigatório")
	}
	if strings.TrimSpace(r.Institution) == "" {
		return errors.New("institution é obrigatório")
	}
	return nil
}

type CurriculumRequest struct {
	ProfessorID uuid.UUID `json:"professor_id"`
	FullName    string    `json:"full_name,omitempty"`
	LattesID10  string    `json:"lattes_id_10,omitempty"`
	LattesID16  string    `json:"lattes_id_16,omitempty"`
	LattesURL   string    `json:"lattes_url,omitempty"`
}

var (
	lattesID10Pattern = regexp.MustCompile(`^[A-Za-z0-9]{10}$`)
	lattesID16Pattern = regexp.MustCompile(`^[0-9]{16}$`)
	lattesURLID16     = regexp.MustCompile(`lattes\.cnpq\.br/(\d{16})`)
	lattesURLID10     = regexp.MustCompile(`(?:[?&]id=)([A-Za-z0-9]{10})(?:$|[&#])`)
)

func (r CurriculumRequest) Validate() error {
	if r.ProfessorID == uuid.Nil {
		return errors.New("professor_id é obrigatório")
	}
	if _, err := r.IDs(); err != nil {
		return err
	}
	return nil
}

func (r CurriculumRequest) IDs() (CurriculumIDs, error) {
	ids := CurriculumIDs{
		LattesID10: strings.TrimSpace(r.LattesID10),
		LattesID16: strings.TrimSpace(r.LattesID16),
	}
	if ids.LattesID10 == "" && ids.LattesID16 == "" && strings.TrimSpace(r.LattesURL) != "" {
		ids = idsFromURL(r.LattesURL)
	}
	if err := ids.Validate(); err != nil {
		return CurriculumIDs{}, err
	}
	return ids, nil
}

func idsFromURL(rawURL string) CurriculumIDs {
	var ids CurriculumIDs
	if match := lattesURLID16.FindStringSubmatch(rawURL); len(match) == 2 {
		ids.LattesID16 = match[1]
	}
	if match := lattesURLID10.FindStringSubmatch(rawURL); len(match) == 2 {
		ids.LattesID10 = match[1]
	}
	return ids
}

type Identity struct {
	ProfessorID uuid.UUID
	Name        string
	LattesID10  string
	LattesID16  string
	LattesURL   string
}

func (i Identity) CurriculumRequest() CurriculumRequest {
	return CurriculumRequest{
		ProfessorID: i.ProfessorID,
		FullName:    strings.TrimSpace(i.Name),
		LattesID10:  i.LattesID10,
		LattesID16:  i.LattesID16,
		LattesURL:   i.LattesURL,
	}
}

func (i Identity) Validate() error {
	if i.ProfessorID == uuid.Nil {
		return errors.New("professor_id é obrigatório")
	}
	if !lattesID10Pattern.MatchString(i.LattesID10) {
		return fmt.Errorf("lattes_id_10 inválido: %q", i.LattesID10)
	}
	if !lattesID16Pattern.MatchString(i.LattesID16) {
		return fmt.Errorf("lattes_id_16 inválido: %q", i.LattesID16)
	}
	if strings.TrimSpace(i.LattesURL) == "" {
		return errors.New("lattes_url é obrigatória")
	}
	return nil
}

type CurriculumIDs struct {
	LattesID10 string
	LattesID16 string
}

func (ids CurriculumIDs) Validate() error {
	if ids.LattesID10 == "" && ids.LattesID16 == "" {
		return errors.New("informe lattes_id_10 ou lattes_id_16")
	}
	if ids.LattesID10 != "" && !lattesID10Pattern.MatchString(ids.LattesID10) {
		return errors.New("lattes_id_10 deve ter 10 caracteres alfanuméricos")
	}
	if ids.LattesID16 != "" && !lattesID16Pattern.MatchString(ids.LattesID16) {
		return errors.New("lattes_id_16 deve ter 16 dígitos")
	}
	return nil
}

type FetchedCurriculum struct {
	HTML       string
	SourceURL  string
	LattesID10 string
	LattesID16 string
}

// Pedidos de busca trafegam na fila do RabbitMQ via outbox transacional
// (Conduit publica no exchange `cdc`):
//   - registry.outbox, aggregate_type lattes_identity_request, gera a routing
//     key bussola.registry.lattes_identity_request (fila identity);
//   - lattes.outbox, aggregate_type lattes_curriculum_request, gera a routing
//     key bussola.lattes.lattes_curriculum_request (fila curriculum).
// O payload da linha é o JSON do pedido (IdentityRequest/CurriculumRequest).
const (
	OutboxAggregateIdentityRequest   = "lattes_identity_request"
	OutboxTypeIdentityRequested      = "LattesIdentityRequested"
	OutboxAggregateCurriculumRequest = "lattes_curriculum_request"
	OutboxTypeCurriculumRequested    = "LattesCurriculumRequested"
)

func DecodePayload[T any](payload json.RawMessage) (T, error) {
	var value T
	if len(bytes.TrimSpace(payload)) == 0 {
		return value, errors.New("payload vazio")
	}
	if err := json.Unmarshal(payload, &value); err != nil {
		return value, fmt.Errorf("payload inválido: %w", err)
	}
	return value, nil
}
