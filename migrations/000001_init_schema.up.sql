-- Valores de categoria e gênero ficam em CHECK constraints (fáceis de alterar em migrações futuras).

CREATE TABLE users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name          TEXT        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    email         TEXT        NOT NULL,
    password_hash TEXT        NOT NULL,
    gender        TEXT        NOT NULL CHECK (gender IN ('male', 'female')),
    category      TEXT        NOT NULL CHECK (category IN ('beginner', 'D', 'C', 'B', 'A', 'pro')),
    push_token    TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX users_email_unique ON users (lower(email));

CREATE TABLE events (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    creator_id  UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    starts_at   TIMESTAMPTZ NOT NULL,
    category    TEXT        NOT NULL CHECK (category IN ('beginner', 'D', 'C', 'B', 'A', 'pro', 'open')),
    gender      TEXT        NOT NULL CHECK (gender IN ('male', 'female', 'mixed')),
    max_players INTEGER     NOT NULL CHECK (max_players BETWEEN 2 AND 64),
    location    TEXT        NOT NULL CHECK (char_length(location) BETWEEN 1 AND 200),
    description TEXT        CHECK (description IS NULL OR char_length(description) <= 1000),
    status      TEXT        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'cancelled')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX events_starts_at_idx ON events (starts_at);
CREATE INDEX events_creator_id_idx ON events (creator_id);

CREATE TABLE registrations (
    event_id   UUID        NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    user_id    UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (event_id, user_id)
);

CREATE INDEX registrations_user_id_idx ON registrations (user_id);
