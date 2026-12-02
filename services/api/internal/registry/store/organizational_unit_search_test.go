package store

import (
	"context"
	"testing"

	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

func TestPostgresListOrganizationalUnitsBringsTypeData(t *testing.T) {
	pool := registryTestPool(t)
	store := newRegistryTestStore(pool)
	truncateRegistryTables(t, pool)
	ctx := context.Background()

	organization, err := store.CreateOrganization(ctx, domain.OrganizationCreate{
		Kind:    domain.OrganizationKindUniversity,
		Name:    "Universidade Tipo",
		Acronym: "UT",
	})
	if err != nil {
		t.Fatalf("criar organização: %v", err)
	}
	unitType, err := store.CreateOrganizationalUnitType(ctx, organization.ID, domain.OrganizationalUnitTypeCreate{
		Name: "Departamento",
	})
	if err != nil {
		t.Fatalf("criar tipo de unidade: %v", err)
	}
	unit, err := store.CreateOrganizationalUnit(ctx, organization.ID, domain.OrganizationalUnitCreate{
		TypeID:  unitType.ID,
		Name:    "Departamento de Informática",
		Acronym: "DAINF",
	})
	if err != nil {
		t.Fatalf("criar unidade: %v", err)
	}

	units, err := store.ListOrganizationalUnits(ctx, organization.ID, "", 0, 0)
	if err != nil {
		t.Fatalf("listar unidades: %v", err)
	}
	if len(units) != 1 {
		t.Fatalf("esperava 1 unidade, obteve %d", len(units))
	}
	got := units[0]
	if got.ID != unit.ID {
		t.Fatalf("id = %v, esperava %v", got.ID, unit.ID)
	}
	if got.ParentID != nil {
		t.Fatalf("parent_id deveria ser nulo, foi %v", got.ParentID)
	}
	if got.TypeID != unitType.ID || got.TypeName != "Departamento" {
		t.Fatalf("type = %v/%q, esperava %v/\"Departamento\"", got.TypeID, got.TypeName, unitType.ID)
	}
}

func TestPostgresListOrganizationalUnitsPagination(t *testing.T) {
	pool := registryTestPool(t)
	store := newRegistryTestStore(pool)
	truncateRegistryTables(t, pool)
	ctx := context.Background()

	organization, err := store.CreateOrganization(ctx, domain.OrganizationCreate{
		Kind:    domain.OrganizationKindUniversity,
		Name:    "Universidade Paginação",
		Acronym: "UP",
	})
	if err != nil {
		t.Fatalf("criar organização: %v", err)
	}
	unitType, err := store.CreateOrganizationalUnitType(ctx, organization.ID, domain.OrganizationalUnitTypeCreate{
		Name: "Departamento",
	})
	if err != nil {
		t.Fatalf("criar tipo de unidade: %v", err)
	}
	wantIDs := make([]string, 0, 5)
	for _, n := range []string{"01", "02", "03", "04", "05"} {
		unit, err := store.CreateOrganizationalUnit(ctx, organization.ID, domain.OrganizationalUnitCreate{
			TypeID:  unitType.ID,
			Name:    "Unidade " + n,
			Acronym: "U" + n,
		})
		if err != nil {
			t.Fatalf("criar unidade %s: %v", n, err)
		}
		wantIDs = append(wantIDs, unit.ID.String())
	}
	idsOf := func(units []domain.OrganizationalUnit) []string {
		got := make([]string, 0, len(units))
		for _, unit := range units {
			got = append(got, unit.ID.String())
		}
		return got
	}
	assertIDs := func(name string, units []domain.OrganizationalUnit, want []string) {
		t.Helper()
		got := idsOf(units)
		if len(got) != len(want) {
			t.Fatalf("%s: obteve %d unidades %v, esperava %d", name, len(got), got, len(want))
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s: ordem %v, esperava %v", name, got, want)
			}
		}
	}

	t.Run("sem paginacao retorna tudo", func(t *testing.T) {
		units, err := store.ListOrganizationalUnits(ctx, organization.ID, "", 0, 0)
		if err != nil {
			t.Fatalf("listar unidades: %v", err)
		}
		assertIDs("tudo", units, wantIDs)
	})

	t.Run("paginas fatiam em ordem", func(t *testing.T) {
		page1, err := store.ListOrganizationalUnits(ctx, organization.ID, "", 1, 2)
		if err != nil {
			t.Fatalf("página 1: %v", err)
		}
		assertIDs("página 1", page1, wantIDs[:2])

		page2, err := store.ListOrganizationalUnits(ctx, organization.ID, "", 2, 2)
		if err != nil {
			t.Fatalf("página 2: %v", err)
		}
		assertIDs("página 2", page2, wantIDs[2:4])

		page3, err := store.ListOrganizationalUnits(ctx, organization.ID, "", 3, 2)
		if err != nil {
			t.Fatalf("página 3: %v", err)
		}
		assertIDs("página 3", page3, wantIDs[4:])

		beyond, err := store.ListOrganizationalUnits(ctx, organization.ID, "", 4, 2)
		if err != nil {
			t.Fatalf("página além: %v", err)
		}
		if len(beyond) != 0 {
			t.Fatalf("página além deveria ser vazia, foi %v", idsOf(beyond))
		}
	})

	t.Run("paginacao combina com busca", func(t *testing.T) {
		first, err := store.ListOrganizationalUnits(ctx, organization.ID, "unidade", 1, 2)
		if err != nil {
			t.Fatalf("busca página 1: %v", err)
		}
		assertIDs("busca página 1", first, wantIDs[:2])

		rest, err := store.ListOrganizationalUnits(ctx, organization.ID, "unidade", 2, 2)
		if err != nil {
			t.Fatalf("busca página 2: %v", err)
		}
		assertIDs("busca página 2", rest, wantIDs[2:4])
	})
}

func TestPostgresListOrganizationalUnitsSubstringSearch(t *testing.T) {
	pool := registryTestPool(t)
	store := newRegistryTestStore(pool)
	truncateRegistryTables(t, pool)
	ctx := context.Background()

	organization, err := store.CreateOrganization(ctx, domain.OrganizationCreate{
		Kind:    domain.OrganizationKindUniversity,
		Name:    "Universidade Tecnológica Federal do Paraná",
		Acronym: "UTFPR",
	})
	if err != nil {
		t.Fatalf("criar organização: %v", err)
	}
	unitType, err := store.CreateOrganizationalUnitType(ctx, organization.ID, domain.OrganizationalUnitTypeCreate{
		Name: "Departamento",
	})
	if err != nil {
		t.Fatalf("criar tipo de unidade: %v", err)
	}
	definitions := []domain.OrganizationalUnitCreate{
		{TypeID: unitType.ID, Name: "Departamento de Informática", Acronym: "DAINF"},
		{TypeID: unitType.ID, Name: "Departamento Acadêmico de Comunicação e Expressão", Acronym: "DACOM"},
		{TypeID: unitType.ID, Name: "Departamento Acadêmico de Eletrônica", Acronym: "DAELN"},
	}
	ids := map[string]string{}
	for _, definition := range definitions {
		unit, err := store.CreateOrganizationalUnit(ctx, organization.ID, definition)
		if err != nil {
			t.Fatalf("criar unidade %q: %v", definition.Name, err)
		}
		ids[definition.Acronym] = unit.ID.String()
	}
	byAcronym := func(units []domain.OrganizationalUnit) map[string]bool {
		got := make(map[string]bool, len(units))
		for _, unit := range units {
			got[unit.Acronym] = true
		}
		return got
	}

	t.Run("sigla exata continua em primeiro", func(t *testing.T) {
		units, err := store.ListOrganizationalUnits(ctx, organization.ID, "dainf", 0, 0)
		if err != nil {
			t.Fatalf("listar unidades: %v", err)
		}
		if len(units) != 1 {
			t.Fatalf("esperava 1 unidade, obteve %d (%v)", len(units), byAcronym(units))
		}
		if units[0].ID.String() != ids["DAINF"] {
			t.Fatalf("primeira unidade = %q, esperava DAINF", units[0].Acronym)
		}
	})

	t.Run("sigla ignora caixa alta", func(t *testing.T) {
		units, err := store.ListOrganizationalUnits(ctx, organization.ID, "DAINF", 0, 0)
		if err != nil {
			t.Fatalf("listar unidades: %v", err)
		}
		if got := byAcronym(units); len(got) != 1 || !got["DAINF"] {
			t.Fatalf("esperava só DAINF, obteve %v", got)
		}
	})

	t.Run("sigla entra na filtragem", func(t *testing.T) {
		units, err := store.ListOrganizationalUnits(ctx, organization.ID, "dacom", 0, 0)
		if err != nil {
			t.Fatalf("listar unidades: %v", err)
		}
		if got := byAcronym(units); len(got) != 1 || !got["DACOM"] {
			t.Fatalf("esperava só DACOM, obteve %v", got)
		}
	})

	t.Run("nome sem acento casa com acento", func(t *testing.T) {
		units, err := store.ListOrganizationalUnits(ctx, organization.ID, "informatica", 0, 0)
		if err != nil {
			t.Fatalf("listar unidades: %v", err)
		}
		if got := byAcronym(units); len(got) != 1 || !got["DAINF"] {
			t.Fatalf("esperava só DAINF, obteve %v", got)
		}
	})

	t.Run("substring comum lista em ordem de nome", func(t *testing.T) {
		units, err := store.ListOrganizationalUnits(ctx, organization.ID, "departamento academico", 0, 0)
		if err != nil {
			t.Fatalf("listar unidades: %v", err)
		}
		if len(units) != 2 {
			t.Fatalf("esperava 2 unidades, obteve %v", byAcronym(units))
		}
		if units[0].Acronym != "DACOM" || units[1].Acronym != "DAELN" {
			t.Fatalf("ordem = [%s %s], esperava [DACOM DAELN]", units[0].Acronym, units[1].Acronym)
		}
	})

	t.Run("sem contiguidade não casa", func(t *testing.T) {
		for _, q := range []string{"dinf", "dpt", "cmnc"} {
			units, err := store.ListOrganizationalUnits(ctx, organization.ID, q, 0, 0)
			if err != nil {
				t.Fatalf("listar unidades com %q: %v", q, err)
			}
			if len(units) != 0 {
				t.Fatalf("busca %q deveria retornar vazio (sem fuzzy), obteve %v", q, byAcronym(units))
			}
		}
	})

	t.Run("sem match retorna vazio", func(t *testing.T) {
		units, err := store.ListOrganizationalUnits(ctx, organization.ID, "zzz", 0, 0)
		if err != nil {
			t.Fatalf("listar unidades: %v", err)
		}
		if len(units) != 0 {
			t.Fatalf("esperava vazio, obteve %v", byAcronym(units))
		}
	})

	t.Run("curinga literal não quebra a busca", func(t *testing.T) {
		for _, q := range []string{"100%", "d_in", `da\inf`} {
			units, err := store.ListOrganizationalUnits(ctx, organization.ID, q, 0, 0)
			if err != nil {
				t.Fatalf("listar unidades com %q: %v", q, err)
			}
			if len(units) != 0 {
				t.Fatalf("busca %q deveria retornar vazio, obteve %v", q, byAcronym(units))
			}
		}
	})
}
