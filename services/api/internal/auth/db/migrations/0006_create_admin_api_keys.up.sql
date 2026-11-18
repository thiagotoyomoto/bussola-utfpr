-- API Keys administrativas para autenticação Bearer. Cada key pertence a um
-- usuário (FK interna auth.users) e herda o acesso dele; não há constraint de
-- perfil no banco — usuários de e-mail/senha são `admin` por convenção de uso.
-- Nenhuma FK para fora do schema `auth`.
--
-- O segredo em claro só existe no momento da emissão: `token_hash` guarda
-- apenas o SHA-256 do token (mesmo princípio de HashTokenInStore das sessões)
-- e `token_prefix` guarda um trecho curto para o admin identificar a key.
-- `description` e `expires_at` são opcionais; `revoked_at` implementa
-- soft-delete e `last_used_at` registra o último uso bem-sucedido.
CREATE TABLE IF NOT EXISTS auth."admin_api_keys" (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL
        REFERENCES auth."users" (id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT,
    token_hash TEXT NOT NULL,
    token_prefix TEXT NOT NULL,
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    CONSTRAINT admin_api_keys_token_hash_uk UNIQUE (token_hash),
    CONSTRAINT admin_api_keys_name_not_blank
        CHECK (length(btrim(name)) > 0)
);

-- Listagem e gestão das keys de um usuário.
CREATE INDEX IF NOT EXISTS admin_api_keys_user_id_idx
    ON auth."admin_api_keys" (user_id);
