package graph_events

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

var (
	testEventID = uuid.MustParse("0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b")

	testOrganizationID = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-000000000001")
	testUnitID         = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-aaaaaaaaaaaa")
	testParentUnitID   = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb")
	testTypeID         = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-cccccccccccc")
	testTermID         = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-444444444444")
	testProfessorID    = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-555555555555")
	testAvailabilityID = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-dddddddddddd")
	testThemeID        = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-666666666666")
	testCurriculumID   = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-777777777777")
	testAreaID         = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-111111111111")
	testParentAreaID   = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-222222222222")
	testPublicationID  = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-333333333333")

	testOccurredAt = time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
	testUpdatedAt  = time.Date(2026, time.November, 8, 11, 30, 0, 0, time.UTC)
	testStartsOn   = time.Date(2026, time.March, 2, 0, 0, 0, 0, time.UTC)
	testEndsOn     = time.Date(2026, time.July, 10, 0, 0, 0, 0, time.UTC)
)

func fixedEventIDs(t *testing.T) {
	t.Helper()
	previous := newEventID
	newEventID = func() uuid.UUID { return testEventID }
	t.Cleanup(func() { newEventID = previous })
}

func eventBuilder(t *testing.T) func(Event, error) Event {
	t.Helper()
	return func(event Event, err error) Event {
		t.Helper()
		if err != nil {
			t.Fatalf("criar evento: %v", err)
		}
		return event
	}
}

func assertGolden(t *testing.T, event Event, want string) {
	t.Helper()

	var envelope Envelope
	if err := json.Unmarshal(event.Payload, &envelope); err != nil {
		t.Fatalf("decodificar payload: %v", err)
	}
	got, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		t.Fatalf("formatar envelope: %v", err)
	}
	if string(got) != strings.TrimSpace(want) {
		t.Fatalf("golden divergente\n--- obtido ---\n%s\n--- esperado ---\n%s", got, strings.TrimSpace(want))
	}
}

func TestGoldenEnvelopePerAggregate(t *testing.T) {
	fixedEventIDs(t)
	must := eventBuilder(t)

	tests := []struct {
		name  string
		event Event
		want  string
	}{
		{
			name: "organization",
			event: must(NewOrganizationEvent(OrganizationUpdated, OrganizationData{
				ID:          testOrganizationID,
				Kind:        "university",
				Name:        "Universidade Tecnológica Federal do Paraná",
				Acronym:     "UTFPR",
				Description: "Universidade pública federal",
				UpdatedAt:   testUpdatedAt,
			}, testOccurredAt)),
			want: `
{
  "event_id": "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b",
  "event_version": "v1",
  "event_type": "OrganizationUpdated",
  "occurred_at": "2026-11-08T12:00:00Z",
  "producer": "bussola-api",
  "aggregate": {
    "type": "organization",
    "id": "018f4f2a-3c1b-7d2e-9a4f-000000000001"
  },
  "data": {
    "id": "018f4f2a-3c1b-7d2e-9a4f-000000000001",
    "kind": "university",
    "name": "Universidade Tecnológica Federal do Paraná",
    "acronym": "UTFPR",
    "description": "Universidade pública federal",
    "updated_at": "2026-11-08T11:30:00Z"
  }
}`,
		},
		{
			name: "organizational_unit",
			event: must(NewOrganizationalUnitEvent(OrganizationalUnitUpdated, OrganizationalUnitData{
				ID:             testUnitID,
				OrganizationID: testOrganizationID,
				ParentID:       &testParentUnitID,
				TypeID:         testTypeID,
				TypeName:       "Departamento",
				TypeLevel:      2,
				Name:           "Departamento de Informática",
				Acronym:        "DAINF",
				Description:    "Departamento de Informática",
				UpdatedAt:      testUpdatedAt,
			}, testOccurredAt)),
			want: `
{
  "event_id": "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b",
  "event_version": "v1",
  "event_type": "OrganizationalUnitUpdated",
  "occurred_at": "2026-11-08T12:00:00Z",
  "producer": "bussola-api",
  "aggregate": {
    "type": "organizational_unit",
    "id": "018f4f2a-3c1b-7d2e-9a4f-aaaaaaaaaaaa"
  },
  "data": {
    "id": "018f4f2a-3c1b-7d2e-9a4f-aaaaaaaaaaaa",
    "organization_id": "018f4f2a-3c1b-7d2e-9a4f-000000000001",
    "parent_id": "018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb",
    "type_id": "018f4f2a-3c1b-7d2e-9a4f-cccccccccccc",
    "type_name": "Departamento",
    "type_level": 2,
    "name": "Departamento de Informática",
    "acronym": "DAINF",
    "description": "Departamento de Informática",
    "updated_at": "2026-11-08T11:30:00Z"
  }
}`,
		},
		{
			name: "academic_term",
			event: must(NewAcademicTermEvent(AcademicTermCreated, AcademicTermData{
				ID:             testTermID,
				OrganizationID: testOrganizationID,
				Name:           "2026.1",
				StartsOn:       testStartsOn,
				EndsOn:         testEndsOn,
				UpdatedAt:      testUpdatedAt,
			}, testOccurredAt)),
			want: `
{
  "event_id": "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b",
  "event_version": "v1",
  "event_type": "AcademicTermCreated",
  "occurred_at": "2026-11-08T12:00:00Z",
  "producer": "bussola-api",
  "aggregate": {
    "type": "academic_term",
    "id": "018f4f2a-3c1b-7d2e-9a4f-444444444444"
  },
  "data": {
    "id": "018f4f2a-3c1b-7d2e-9a4f-444444444444",
    "organization_id": "018f4f2a-3c1b-7d2e-9a4f-000000000001",
    "name": "2026.1",
    "starts_on": "2026-03-02T00:00:00Z",
    "ends_on": "2026-07-10T00:00:00Z",
    "updated_at": "2026-11-08T11:30:00Z"
  }
}`,
		},
		{
			name: "professor",
			event: must(NewProfessorEvent(ProfessorUpdated, ProfessorData{
				ID:                   testProfessorID,
				OrganizationalUnitID: testUnitID,
				FullName:             "Ana Beatriz Conceição",
				UpdatedAt:            testUpdatedAt,
			}, testOccurredAt)),
			want: `
{
  "event_id": "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b",
  "event_version": "v1",
  "event_type": "ProfessorUpdated",
  "occurred_at": "2026-11-08T12:00:00Z",
  "producer": "bussola-api",
  "aggregate": {
    "type": "professor",
    "id": "018f4f2a-3c1b-7d2e-9a4f-555555555555"
  },
  "data": {
    "id": "018f4f2a-3c1b-7d2e-9a4f-555555555555",
    "organizational_unit_id": "018f4f2a-3c1b-7d2e-9a4f-aaaaaaaaaaaa",
    "full_name": "Ana Beatriz Conceição",
    "normalized_name": "ana beatriz conceicao",
    "updated_at": "2026-11-08T11:30:00Z"
  }
}`,
		},
		{
			name: "professor_availability",
			event: must(NewProfessorAvailabilityEvent(ProfessorAvailabilityUpdated, ProfessorAvailabilityData{
				ID:             testAvailabilityID,
				ProfessorID:    testProfessorID,
				AcademicTermID: testTermID,
				Status:         "available",
				ThemeIDs:       []uuid.UUID{testThemeID},
				UpdatedAt:      testUpdatedAt,
			}, testOccurredAt)),
			want: `
{
  "event_id": "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b",
  "event_version": "v1",
  "event_type": "ProfessorAvailabilityUpdated",
  "occurred_at": "2026-11-08T12:00:00Z",
  "producer": "bussola-api",
  "aggregate": {
    "type": "professor_availability",
    "id": "018f4f2a-3c1b-7d2e-9a4f-dddddddddddd"
  },
  "data": {
    "id": "018f4f2a-3c1b-7d2e-9a4f-dddddddddddd",
    "professor_id": "018f4f2a-3c1b-7d2e-9a4f-555555555555",
    "academic_term_id": "018f4f2a-3c1b-7d2e-9a4f-444444444444",
    "status": "available",
    "theme_ids": [
      "018f4f2a-3c1b-7d2e-9a4f-666666666666"
    ],
    "updated_at": "2026-11-08T11:30:00Z"
  }
}`,
		},
		{
			name: "tcc_theme",
			event: must(NewTccThemeEvent(TccThemeCreated, TccThemeData{
				ID:          testThemeID,
				ProfessorID: testProfessorID,
				Title:       "Aprendizado de máquina aplicado à educação",
				Description: "Tema de TCC",
				Active:      true,
				UpdatedAt:   testUpdatedAt,
			}, testOccurredAt)),
			want: `
{
  "event_id": "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b",
  "event_version": "v1",
  "event_type": "TccThemeCreated",
  "occurred_at": "2026-11-08T12:00:00Z",
  "producer": "bussola-api",
  "aggregate": {
    "type": "tcc_theme",
    "id": "018f4f2a-3c1b-7d2e-9a4f-666666666666"
  },
  "data": {
    "id": "018f4f2a-3c1b-7d2e-9a4f-666666666666",
    "professor_id": "018f4f2a-3c1b-7d2e-9a4f-555555555555",
    "title": "Aprendizado de máquina aplicado à educação",
    "description": "Tema de TCC",
    "active": true,
    "updated_at": "2026-11-08T11:30:00Z"
  }
}`,
		},
		{
			name: "professor_lattes_identity",
			event: must(NewProfessorLattesIdentityEvent(ProfessorLattesIdentityUpserted, ProfessorLattesIdentityData{
				ProfessorID: testProfessorID,
				LattesID10:  "1234567890",
				LattesID16:  "1234567890123456",
				LattesURL:   "http://lattes.cnpq.br/1234567890123456",
				UpdatedAt:   testUpdatedAt,
			}, testOccurredAt)),
			want: `
{
  "event_id": "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b",
  "event_version": "v1",
  "event_type": "ProfessorLattesIdentityUpserted",
  "occurred_at": "2026-11-08T12:00:00Z",
  "producer": "bussola-api",
  "aggregate": {
    "type": "professor_lattes_identity",
    "id": "018f4f2a-3c1b-7d2e-9a4f-555555555555"
  },
  "data": {
    "professor_id": "018f4f2a-3c1b-7d2e-9a4f-555555555555",
    "lattes_id_10": "1234567890",
    "lattes_id_16": "1234567890123456",
    "lattes_url": "http://lattes.cnpq.br/1234567890123456",
    "updated_at": "2026-11-08T11:30:00Z"
  }
}`,
		},
		{
			name: "professor_lattes_curriculum_with_knowledge_areas",
			event: must(NewProfessorLattesCurriculumEvent(ProfessorLattesCurriculumUpserted, ProfessorLattesCurriculumData{
				ProfessorID:  testProfessorID,
				CurriculumID: testCurriculumID,
				Areas: []KnowledgeAreaData{
					{
						ID:         testParentAreaID,
						Name:       "Ciências Exatas e da Terra",
						Normalized: "ciencias-exatas-e-da-terra",
						Path:       "ciencias-exatas-e-da-terra",
						Level:      1,
					},
					{
						ID:         testAreaID,
						Name:       "Ciência da Computação",
						Normalized: "ciencia-da-computacao",
						Path:       "ciencias-exatas-e-da-terra/ciencia-da-computacao",
						Level:      2,
						ParentID:   &testParentAreaID,
					},
				},
				UpdatedAt: testUpdatedAt,
			}, testOccurredAt)),
			want: `
{
  "event_id": "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b",
  "event_version": "v1",
  "event_type": "ProfessorLattesCurriculumUpserted",
  "occurred_at": "2026-11-08T12:00:00Z",
  "producer": "bussola-api",
  "aggregate": {
    "type": "professor_lattes_curriculum",
    "id": "018f4f2a-3c1b-7d2e-9a4f-777777777777"
  },
  "data": {
    "professor_id": "018f4f2a-3c1b-7d2e-9a4f-555555555555",
    "curriculum_id": "018f4f2a-3c1b-7d2e-9a4f-777777777777",
    "areas": [
      {
        "id": "018f4f2a-3c1b-7d2e-9a4f-222222222222",
        "name": "Ciências Exatas e da Terra",
        "normalized": "ciencias-exatas-e-da-terra",
        "path": "ciencias-exatas-e-da-terra",
        "level": 1,
        "parent_id": null
      },
      {
        "id": "018f4f2a-3c1b-7d2e-9a4f-111111111111",
        "name": "Ciência da Computação",
        "normalized": "ciencia-da-computacao",
        "path": "ciencias-exatas-e-da-terra/ciencia-da-computacao",
        "level": 2,
        "parent_id": "018f4f2a-3c1b-7d2e-9a4f-222222222222"
      }
    ],
    "updated_at": "2026-11-08T11:30:00Z"
  }
}`,
		},
		{
			name: "professor_publications",
			event: must(NewProfessorPublicationsEvent(ProfessorPublicationsUpserted, ProfessorPublicationsData{
				ProfessorID: testProfessorID,
				Publications: []ProfessorPublicationData{
					{
						ID:       testPublicationID,
						Position: 0,
						Category: "Artigos completos publicados em periódicos",
						Title:    "Subclasses of Circular-Arc Bigraphs: Helly, Normal and Proper",
						Details:  "GROSHAUS, MARINA ; GUEDES, ANDRÉ L.P. ; KOLBERG, FABRICIO SCHIAVON. ELECTRONIC NOTES IN THEORETICAL COMPUTER SCIENCE , v. 346, p. 497-509, 2019.",
						Year:     intPointer(2019),
						DOI:      stringPointer("http://dx.doi.org/10.1016/j.entcs.2019.08.044"),
					},
				},
				UpdatedAt: testUpdatedAt,
			}, testOccurredAt)),
			want: `
{
  "event_id": "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b",
  "event_version": "v1",
  "event_type": "ProfessorPublicationsUpserted",
  "occurred_at": "2026-11-08T12:00:00Z",
  "producer": "bussola-api",
  "aggregate": {
    "type": "professor_publication",
    "id": "018f4f2a-3c1b-7d2e-9a4f-555555555555"
  },
  "data": {
    "professor_id": "018f4f2a-3c1b-7d2e-9a4f-555555555555",
    "publications": [
      {
        "id": "018f4f2a-3c1b-7d2e-9a4f-333333333333",
        "position": 0,
        "category": "Artigos completos publicados em periódicos",
        "title": "Subclasses of Circular-Arc Bigraphs: Helly, Normal and Proper",
        "details": "GROSHAUS, MARINA ; GUEDES, ANDRÉ L.P. ; KOLBERG, FABRICIO SCHIAVON. ELECTRONIC NOTES IN THEORETICAL COMPUTER SCIENCE , v. 346, p. 497-509, 2019.",
        "year": 2019,
        "doi": "http://dx.doi.org/10.1016/j.entcs.2019.08.044"
      }
    ],
    "updated_at": "2026-11-08T11:30:00Z"
  }
}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.event.Validate(); err != nil {
				t.Fatalf("evento próprio não passou na validação: %v", err)
			}
			if test.event.ID != testEventID {
				t.Fatalf("event id = %s, esperado %s", test.event.ID, testEventID)
			}
			if len(test.event.Payload) == 0 {
				t.Fatal("payload vazio")
			}
			assertGolden(t, test.event, test.want)
		})
	}
}

func TestProfessorEventNormalizesName(t *testing.T) {
	fixedEventIDs(t)
	must := eventBuilder(t)

	event := must(NewProfessorEvent(ProfessorUpdated, ProfessorData{
		ID:                   testProfessorID,
		OrganizationalUnitID: testUnitID,
		FullName:             "  João \t da Conceição  ",
		UpdatedAt:            testUpdatedAt,
	}, testOccurredAt))

	envelope, err := event.Envelope()
	if err != nil {
		t.Fatalf("decodificar envelope: %v", err)
	}

	var data ProfessorData
	if err := json.Unmarshal(envelope.Data, &data); err != nil {
		t.Fatalf("decodificar data: %v", err)
	}
	if data.NormalizedName != "joao da conceicao" {
		t.Fatalf("normalized_name = %q, esperado %q", data.NormalizedName, "joao da conceicao")
	}
	if data.FullName != "  João \t da Conceição  " {
		t.Fatalf("full_name foi alterado: %q", data.FullName)
	}
}

func TestDeletedEventCarriesDeletedAt(t *testing.T) {
	fixedEventIDs(t)
	must := eventBuilder(t)

	deletedAt := testUpdatedAt.Add(time.Hour)
	event := must(NewOrganizationEvent(OrganizationDeleted, OrganizationData{
		ID:        testOrganizationID,
		Kind:      "university",
		Name:      "Universidade Tecnológica Federal do Paraná",
		UpdatedAt: testUpdatedAt,
		DeletedAt: &deletedAt,
	}, testOccurredAt))

	envelope, err := event.Envelope()
	if err != nil {
		t.Fatalf("decodificar envelope: %v", err)
	}

	var data OrganizationData
	if err := json.Unmarshal(envelope.Data, &data); err != nil {
		t.Fatalf("decodificar data: %v", err)
	}
	if data.DeletedAt == nil || !data.DeletedAt.Equal(deletedAt) {
		t.Fatalf("deleted_at = %v, esperado %s", data.DeletedAt, deletedAt)
	}
}

func TestOrganizationalUnitTypeDeletedEvent(t *testing.T) {
	fixedEventIDs(t)
	must := eventBuilder(t)

	deletedAt := testUpdatedAt.Add(time.Hour)
	event := must(NewOrganizationalUnitTypeEvent(
		OrganizationalUnitTypeDeleted,
		OrganizationalUnitTypeData{
			ID:             testTypeID,
			OrganizationID: testOrganizationID,
			Name:           "Departamento",
			Level:          1,
			UpdatedAt:      testUpdatedAt,
			DeletedAt:      &deletedAt,
		},
		testOccurredAt,
	))

	envelope, err := event.Envelope()
	if err != nil {
		t.Fatalf("decodificar envelope: %v", err)
	}
	if envelope.Aggregate.Type != AggregateOrganizationalUnitType {
		t.Fatalf("aggregate = %q; esperava %q", envelope.Aggregate.Type, AggregateOrganizationalUnitType)
	}

	var data OrganizationalUnitTypeData
	if err := json.Unmarshal(envelope.Data, &data); err != nil {
		t.Fatalf("decodificar data: %v", err)
	}
	if data.DeletedAt == nil || !data.DeletedAt.Equal(deletedAt) {
		t.Fatalf("deleted_at = %v; esperava %s", data.DeletedAt, deletedAt)
	}

	if _, err := NewOrganizationalUnitTypeEvent(OrganizationalUnitDeleted, data, testOccurredAt); err == nil {
		t.Fatal("construtor aceitou event_type de unidade organizacional no agregado de tipo")
	}
}

func TestEventValidateRejectsInvalidEnvelope(t *testing.T) {
	fixedEventIDs(t)
	must := eventBuilder(t)

	base := must(NewProfessorEvent(ProfessorUpdated, ProfessorData{
		ID:                   testProfessorID,
		OrganizationalUnitID: testUnitID,
		FullName:             "Maria Silva",
		UpdatedAt:            testUpdatedAt,
	}, testOccurredAt))

	tests := []struct {
		name  string
		event Event
	}{
		{
			name: "event_version inválida",
			event: mutateEnvelope(t, base, func(envelope *Envelope) {
				envelope.EventVersion = "v2"
			}),
		},
		{
			name: "event_id divergente",
			event: mutateEnvelope(t, base, func(envelope *Envelope) {
				envelope.EventID = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-999999999999")
			}),
		},
		{
			name: "producer inválido",
			event: mutateEnvelope(t, base, func(envelope *Envelope) {
				envelope.Producer = "outro-servico"
			}),
		},
		{
			name: "aggregate divergente",
			event: mutateEnvelope(t, base, func(envelope *Envelope) {
				envelope.Aggregate.ID = testAvailabilityID
			}),
		},
		{
			name: "updated_at ausente",
			event: mutateData(t, base, func(data map[string]any) {
				delete(data, "updated_at")
			}),
		},
		{
			name: "updated_at inválido",
			event: mutateData(t, base, func(data map[string]any) {
				data["updated_at"] = "08/11/2026 12:00"
			}),
		},
		{
			name: "payload vazio",
			event: Event{
				ID:            base.ID,
				AggregateType: base.AggregateType,
				AggregateID:   base.AggregateID,
				EventType:     base.EventType,
				OccurredAt:    base.OccurredAt,
			},
		},
		{
			name: "event_type incompatível com o agregado",
			event: Event{
				ID:            base.ID,
				AggregateType: base.AggregateType,
				AggregateID:   base.AggregateID,
				EventType:     OrganizationCreated,
				Payload:       base.Payload,
				OccurredAt:    base.OccurredAt,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.event.Validate(); err == nil {
				t.Fatal("validação aceitou evento inválido")
			}
		})
	}
}

func TestConstructorsRejectInvalidInput(t *testing.T) {
	fixedEventIDs(t)

	validOrganization := OrganizationData{
		ID:        testOrganizationID,
		Kind:      "university",
		Name:      "UTFPR",
		UpdatedAt: testUpdatedAt,
	}

	tests := []struct {
		name  string
		build func() (Event, error)
	}{
		{
			name: "event type incompatível",
			build: func() (Event, error) {
				return NewOrganizationEvent(ProfessorCreated, validOrganization, testOccurredAt)
			},
		},
		{
			name: "aggregate id nulo",
			build: func() (Event, error) {
				data := validOrganization
				data.ID = uuid.Nil
				return NewOrganizationEvent(OrganizationCreated, data, testOccurredAt)
			},
		},
		{
			name: "occurred_at zero",
			build: func() (Event, error) {
				return NewOrganizationEvent(OrganizationCreated, validOrganization, time.Time{})
			},
		},
		{
			name: "updated_at zero",
			build: func() (Event, error) {
				data := validOrganization
				data.UpdatedAt = time.Time{}
				return NewOrganizationEvent(OrganizationCreated, data, testOccurredAt)
			},
		},
		{
			name: "deleted sem deleted_at",
			build: func() (Event, error) {
				return NewOrganizationEvent(OrganizationDeleted, validOrganization, testOccurredAt)
			},
		},
		{
			name: "curriculum com professor_id nulo",
			build: func() (Event, error) {
				return NewProfessorLattesCurriculumEvent(ProfessorLattesCurriculumUpserted, ProfessorLattesCurriculumData{
					CurriculumID: testCurriculumID,
					UpdatedAt:    testUpdatedAt,
				}, testOccurredAt)
			},
		},
		{
			name: "curriculum com path inconsistente",
			build: func() (Event, error) {
				return NewProfessorLattesCurriculumEvent(ProfessorLattesCurriculumUpserted, ProfessorLattesCurriculumData{
					ProfessorID:  testProfessorID,
					CurriculumID: testCurriculumID,
					Areas: []KnowledgeAreaData{
						{
							ID:         testAreaID,
							Name:       "Ciência da Computação",
							Normalized: "ciencia-da-computacao",
							Path:       "engenharia-de-software",
							Level:      2,
							ParentID:   &testParentAreaID,
						},
					},
					UpdatedAt: testUpdatedAt,
				}, testOccurredAt)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := test.build(); err == nil {
				t.Fatal("construtor aceitou entrada inválida")
			}
		})
	}
}

func intPointer(value int) *int {
	return &value
}

func stringPointer(value string) *string {
	return &value
}

func mutateEnvelope(t *testing.T, event Event, mutate func(*Envelope)) Event {
	t.Helper()

	envelope, err := event.Envelope()
	if err != nil {
		t.Fatalf("decodificar envelope: %v", err)
	}
	mutate(&envelope)

	payload, err := json.Marshal(envelope)
	if err != nil {
		t.Fatalf("serializar envelope: %v", err)
	}
	event.Payload = payload
	return event
}

func mutateData(t *testing.T, event Event, mutate func(map[string]any)) Event {
	t.Helper()

	envelope, err := event.Envelope()
	if err != nil {
		t.Fatalf("decodificar envelope: %v", err)
	}

	var data map[string]any
	if err := json.Unmarshal(envelope.Data, &data); err != nil {
		t.Fatalf("decodificar data: %v", err)
	}
	mutate(data)

	envelope.Data, err = json.Marshal(data)
	if err != nil {
		t.Fatalf("serializar data: %v", err)
	}

	payload, err := json.Marshal(envelope)
	if err != nil {
		t.Fatalf("serializar envelope: %v", err)
	}
	event.Payload = payload
	return event
}
