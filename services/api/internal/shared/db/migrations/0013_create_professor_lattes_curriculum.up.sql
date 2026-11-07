-- Área de aterrissagem do currículo Lattes completo, enquanto o modelo
-- definitivo (tabelas por seção) não é implementado.
CREATE TABLE IF NOT EXISTS "professor_lattes_curriculum" (
    id UUID PRIMARY KEY,
    professor_id UUID UNIQUE NOT NULL,
    content JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ
);
