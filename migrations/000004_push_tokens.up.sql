-- Um usuário pode ter vários aparelhos; cada token pertence a um único usuário.
CREATE TABLE push_tokens (
    token      TEXT PRIMARY KEY CHECK (char_length(token) <= 255),
    user_id    UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX push_tokens_user_id_idx ON push_tokens (user_id);

-- Substituído pela tabela acima (nunca foi usado).
ALTER TABLE users DROP COLUMN push_token;
