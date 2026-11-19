-- Schema próprio do módulo `registry`. Todas as tabelas de cadastro
-- (organization, organizational_unit, organizational_unit_type,
-- academic_terms, professors, professor_tcc_availability,
-- professor_tcc_themes, knowledge_area, outbox) vivem aqui, sem FKs para
-- fora do schema, para permitir a extração futura para um microsserviço
-- próprio.
CREATE SCHEMA IF NOT EXISTS registry;
