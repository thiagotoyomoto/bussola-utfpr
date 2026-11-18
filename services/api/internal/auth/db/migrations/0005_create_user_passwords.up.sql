-- Segredo de autenticação local por e-mail e senha. A tabela é separada de
-- `auth.users` para isolar o hash e permitir auditoria própria; a relação é 1:1,
-- então `user_id` é ao mesmo tempo PK e FK interna ao schema `auth`.
--
-- `password_hash` armazena apenas o hash (Argon2id em formato PHC), nunca a
-- senha em claro. Contas autenticadas via Google simplesmente não têm linha
-- aqui.
CREATE TABLE IF NOT EXISTS auth."user_passwords" (
    user_id UUID PRIMARY KEY
        REFERENCES auth."users" (id) ON DELETE CASCADE,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    CONSTRAINT user_passwords_password_hash_not_blank
        CHECK (length(btrim(password_hash)) > 0)
);
