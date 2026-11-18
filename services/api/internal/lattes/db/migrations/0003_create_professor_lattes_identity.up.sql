-- Identidade Lattes resolvida de um professor.
--
-- Um professor tem no máximo uma identidade (UNIQUE em professor_id). O
-- upsert por professor_id permite atualizar os IDs quando o currículo mudar.
--
-- Tabela isolada no schema `lattes`; `professor_id` é referência lógica ao
-- agregado de outro módulo, sem FK (para não acoplar o ciclo de vida e
-- permitir a extração do módulo).
CREATE TABLE IF NOT EXISTS lattes.professor_lattes_identity (
    id UUID PRIMARY KEY,
    professor_id UUID UNIQUE NOT NULL,
    lattes_10_id TEXT NOT NULL,
    lattes_16_id TEXT NOT NULL,
    lattes_url TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    CONSTRAINT professor_lattes_identity_id10_check
        CHECK (lattes_10_id ~ '^[A-Za-z0-9]{10}$'),
    CONSTRAINT professor_lattes_identity_id16_check
        CHECK (lattes_16_id ~ '^[0-9]{16}$')
);
