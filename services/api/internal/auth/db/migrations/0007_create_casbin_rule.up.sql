-- Policies RBAC do Casbin. O schema espelha exatamente o DDL usado pelo
-- gtoxlili/pgx-adapter em NewAdapter (que executa CREATE TABLE IF NOT EXISTS);
-- manter os dois idênticos evita divergência entre a migration e o adapter.
-- Tabela isolada no schema `auth`; `v0` guarda `auth.users.id` como texto,
-- sem FK (referência lógica, para não acoplar o ciclo de vida das policies
-- ao das contas e permitir a extração do módulo).
--
-- ptype identifica o tipo da regra ('p' para policy, 'g' para grouping policy)
-- e v0..v5 guardam os campos do modelo. O modelo atual usa:
--   g, v0=userID (auth.users.id.String()), v1=role
CREATE TABLE IF NOT EXISTS auth.casbin_rule (
    id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ptype TEXT NOT NULL,
    v0 TEXT NOT NULL,
    v1 TEXT NOT NULL,
    v2 TEXT NOT NULL,
    v3 TEXT NOT NULL,
    v4 TEXT NOT NULL,
    v5 TEXT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_casbin_rule
    ON auth.casbin_rule (ptype, v0, v1, v2, v3, v4, v5);
