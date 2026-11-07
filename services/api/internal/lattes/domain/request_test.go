package domain

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestIdentityRequestValidate(t *testing.T) {
	valid := IdentityRequest{
		ProfessorID: uuid.New(),
		FullName:    "João da Silva",
		Institution: "UTFPR",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}

	tests := map[string]IdentityRequest{
		"sem professor":   {FullName: "João", Institution: "UTFPR"},
		"sem nome":        {ProfessorID: uuid.New(), Institution: "UTFPR"},
		"sem instituicao": {ProfessorID: uuid.New(), FullName: "João"},
	}
	for name, request := range tests {
		t.Run(name, func(t *testing.T) {
			if err := request.Validate(); err == nil {
				t.Fatal("Validate() error = nil, quer erro")
			}
		})
	}
}

func TestCurriculumRequestValidate(t *testing.T) {
	base := CurriculumRequest{ProfessorID: uuid.New()}

	withID10 := base
	withID10.LattesID10 = "K1234567A8"
	if err := withID10.Validate(); err != nil {
		t.Fatalf("Validate() com id10 error = %v", err)
	}

	withID16 := base
	withID16.LattesID16 = "1234567890123456"
	if err := withID16.Validate(); err != nil {
		t.Fatalf("Validate() com id16 error = %v", err)
	}

	fromProfileURL := base
	fromProfileURL.LattesURL = "http://lattes.cnpq.br/1234567890123456"
	ids, err := fromProfileURL.IDs()
	if err != nil {
		t.Fatalf("IDs() com URL de perfil error = %v", err)
	}
	if ids.LattesID16 != "1234567890123456" {
		t.Fatalf("IDs() = %+v", ids)
	}

	fromPreviewURL := base
	fromPreviewURL.LattesURL = "http://buscatextual.cnpq.br/buscatextual/preview.do?metodo=apresentar&id=K1234567A8"
	ids, err = fromPreviewURL.IDs()
	if err != nil {
		t.Fatalf("IDs() com URL de preview error = %v", err)
	}
	if ids.LattesID10 != "K1234567A8" {
		t.Fatalf("IDs() = %+v", ids)
	}

	tests := map[string]CurriculumRequest{
		"sem ids":        base,
		"id10 curto":     {ProfessorID: uuid.New(), LattesID10: "123"},
		"id16 com letra": {ProfessorID: uuid.New(), LattesID16: "123456789012345A"},
		"url invalida":   {ProfessorID: uuid.New(), LattesURL: "http://example.com/perfil"},
	}
	for name, request := range tests {
		t.Run(name, func(t *testing.T) {
			if err := request.Validate(); err == nil {
				t.Fatal("Validate() error = nil, quer erro")
			}
		})
	}
}

func TestIdentityCurriculumRequest(t *testing.T) {
	professorID := uuid.New()
	identity := Identity{
		ProfessorID: professorID,
		Name:        "  João da Silva  ",
		LattesID10:  "K1234567A8",
		LattesID16:  "1234567890123456",
		LattesURL:   "http://lattes.cnpq.br/1234567890123456",
	}

	request := identity.CurriculumRequest()
	if request.ProfessorID != professorID {
		t.Fatalf("ProfessorID = %s, quer %s", request.ProfessorID, professorID)
	}
	if request.FullName != "João da Silva" {
		t.Fatalf("FullName = %q", request.FullName)
	}
	if request.LattesID10 != identity.LattesID10 ||
		request.LattesID16 != identity.LattesID16 ||
		request.LattesURL != identity.LattesURL {
		t.Fatalf("ids/URL não foram copiados: %+v", request)
	}
	if err := request.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestIdentityValidate(t *testing.T) {
	valid := Identity{
		ProfessorID: uuid.New(),
		LattesID10:  "K1234567A8",
		LattesID16:  "1234567890123456",
		LattesURL:   "http://lattes.cnpq.br/1234567890123456",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}

	invalid := valid
	invalid.LattesID16 = "123"
	if err := invalid.Validate(); err == nil {
		t.Fatal("Validate() error = nil, quer erro para id16 inválido")
	}
}

func TestDecodePayload(t *testing.T) {
	request, err := DecodePayload[IdentityRequest]([]byte(`{
		"professor_id": "018f4d2e-1c3a-7b2d-8e9f-0123456789ab",
		"full_name": "João",
		"institution": "UTFPR"
	}`))
	if err != nil {
		t.Fatalf("DecodePayload() error = %v", err)
	}
	if request.FullName != "João" {
		t.Fatalf("DecodePayload() = %+v", request)
	}

	if _, err := DecodePayload[IdentityRequest](nil); err == nil {
		t.Fatal("DecodePayload() error = nil, quer erro para payload vazio")
	}
	if _, err := DecodePayload[IdentityRequest]([]byte(`{`)); err == nil {
		t.Fatal("DecodePayload() error = nil, quer erro para JSON inválido")
	}
}

func TestSimilarity(t *testing.T) {
	same := Similarity("João da Silva", "UTFPR", "Joao da Silva", "UTFPR")
	if same < 0.99 {
		t.Fatalf("Similarity() = %f, quer ~1", same)
	}

	different := Similarity("João da Silva", "UTFPR", "Maria Souza", "USP")
	if different > 0.1 {
		t.Fatalf("Similarity() = %f, quer próximo de 0", different)
	}
}

func TestNormalizeName(t *testing.T) {
	if got := NormalizeName("  JOÃO   da  Silva "); got != "joao da silva" {
		t.Fatalf("NormalizeName() = %q", got)
	}
}

func TestErrRequestNotProcessingIsDistinct(t *testing.T) {
	if errors.Is(ErrRequestNotProcessing, ErrNoPendingRequest) {
		t.Fatal("erros distintos não deveriam ser iguais")
	}
}
