-- Schema próprio do módulo `lattes`. Todas as tabelas de busca no Lattes
-- (lattes_request, professor_lattes_identity, professor_lattes_curriculum,
-- lattes_knowledge_areas, professor_lattes_curriculum_knowledge_areas) vivem
-- aqui, sem FKs para fora do schema, para permitir a extração futura para um
-- microsserviço próprio.
CREATE SCHEMA IF NOT EXISTS lattes;
