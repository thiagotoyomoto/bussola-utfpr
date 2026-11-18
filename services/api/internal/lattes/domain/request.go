// Package domain contém os tipos e portas do módulo de busca no Lattes.
package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

// RequestType identifica o tipo de busca enfileirada.
type RequestType string

const (
	// RequestIdentity resolve nome + instituição para os IDs Lattes.
	RequestIdentity RequestType = "identity"
	// RequestCurriculum baixa e extrai o currículo completo.
	RequestCurriculum RequestType = "curriculum"
)

// RequestStatus é o estado de uma requisição na fila.
type RequestStatus string

const (
	StatusPending    RequestStatus = "pending"
	StatusProcessing RequestStatus = "processing"
	StatusDone       RequestStatus = "done"
	StatusFailed     RequestStatus = "failed"
)

// Request é uma linha da fila "lattes.lattes_request".
type Request struct {
	ID         uuid.UUID
	Type       RequestType
	Payload    json.RawMessage
	Status     RequestStatus
	LeaseUntil *time.Time
	CreatedAt  time.Time
	UpdatedAt  *time.Time
}

// IdentityRequest é o payload de uma requisição do tipo "identity".
type IdentityRequest struct {
	ProfessorID uuid.UUID `json:"professor_id"`
	FullName    string    `json:"full_name"`
	Institution string    `json:"institution"`
}

// Validate confere os campos obrigatórios da busca de identidade.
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

// CurriculumRequest é o payload de uma requisição do tipo "curriculum".
//
// Informe pelo menos um dos IDs ou a URL do perfil/preview. O ID de 10
// caracteres é usado diretamente no preview do CNPq; quando só o ID de 16
// dígitos (ou a URL canônica) existe, ele é resolvido para o ID de 10 pelo
// redirect do perfil público.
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

// Validate confere os campos obrigatórios e o formato dos IDs. A URL pode
// substituir os IDs quando o chamador só tem o link do perfil.
func (r CurriculumRequest) Validate() error {
	if r.ProfessorID == uuid.Nil {
		return errors.New("professor_id é obrigatório")
	}
	if _, err := r.IDs(); err != nil {
		return err
	}
	return nil
}

// IDs devolve os IDs Lattes do pedido, derivando-os da URL quando necessário.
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

// Identity é o resultado canônico de uma busca de identidade.
type Identity struct {
	ProfessorID uuid.UUID
	Name        string
	LattesID10  string
	LattesID16  string
	LattesURL   string
}

// CurriculumRequest converte a identidade resolvida no payload usado para
// enfileirar o download do currículo.
func (i Identity) CurriculumRequest() CurriculumRequest {
	return CurriculumRequest{
		ProfessorID: i.ProfessorID,
		FullName:    strings.TrimSpace(i.Name),
		LattesID10:  i.LattesID10,
		LattesID16:  i.LattesID16,
		LattesURL:   i.LattesURL,
	}
}

// Validate confere se a identidade está completa para persistência.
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

// CurriculumIDs identifica um currículo a ser baixado.
type CurriculumIDs struct {
	LattesID10 string
	LattesID16 string
}

// Validate confere se pelo menos um ID foi informado e se o formato é válido.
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

// FetchedCurriculum é o HTML bruto obtido do CNPq.
type FetchedCurriculum struct {
	HTML       string
	SourceURL  string
	LattesID10 string
	LattesID16 string
}

// DecodePayload decodifica um payload JSONB no tipo pedido.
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
