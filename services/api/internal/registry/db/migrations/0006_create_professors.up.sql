-- Docente vinculado a uma unidade organizacional.
-- FK interna ao schema `registry`; nenhuma referência para fora.
CREATE TABLE IF NOT EXISTS registry."professors" (
    id UUID PRIMARY KEY,
    organizational_unit_id UUID NOT NULL
        REFERENCES registry."organizational_unit" (id) ON DELETE RESTRICT,
    full_name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ
);
