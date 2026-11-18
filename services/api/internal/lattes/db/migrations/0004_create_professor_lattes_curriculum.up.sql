-- Área de aterrissagem do currículo Lattes completo, enquanto o modelo
-- definitivo (tabelas por seção) não é implementado.
--
-- Tabela isolada no schema `lattes`; `professor_id` é referência lógica ao
-- agregado de outro módulo, sem FK (para não acoplar o ciclo de vida e
-- permitir a extração do módulo).
CREATE TABLE IF NOT EXISTS lattes.professor_lattes_curriculum (
    id UUID PRIMARY KEY,
    professor_id UUID UNIQUE NOT NULL,
    content JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ
);
