-- Motivo opcional do cancelamento, exibido no app e enviado no push.
ALTER TABLE events ADD COLUMN cancel_reason TEXT CHECK (cancel_reason IS NULL OR char_length(cancel_reason) <= 200);

-- Lista de espera: ordem de chegada por created_at.
CREATE TABLE waitlist (
    event_id   UUID        NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    user_id    UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (event_id, user_id)
);
CREATE INDEX waitlist_user_id_idx ON waitlist (user_id);

-- Exclusão de conta por anonimização: o registro fica (histórico de jogos), sem dados pessoais.
ALTER TABLE users ADD COLUMN deleted_at TIMESTAMPTZ;
