-- Recuperação de senha: um pedido ativo por usuário. Guardamos só o hash do código.
CREATE TABLE password_resets (
    user_id    UUID        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    code_hash  TEXT        NOT NULL,
    attempts   INT         NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Tokens emitidos antes da última troca de senha deixam de valer. NULL = senha nunca trocada.
ALTER TABLE users ADD COLUMN password_changed_at TIMESTAMPTZ;

-- Busca de eventos por local/descrição sem diferenciar acentos ("praca" encontra "Praça").
-- unaccent é uma extensão "trusted": o dono do banco pode criá-la sem ser superusuário.
CREATE EXTENSION IF NOT EXISTS unaccent;
