-- Locais pré-cadastrados: o evento escolhe um local desta lista em vez de digitar texto livre,
-- garantindo que o jogo acontece num lugar conhecido. Novos locais entram por migração.
-- O id é um identificador legível e estável (slug), usado pelo app como um "enum".
CREATE TABLE venues (
    id           TEXT        PRIMARY KEY CHECK (id ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND char_length(id) <= 64),
    name         TEXT        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    address      TEXT        NOT NULL CHECK (char_length(address) BETWEEN 1 AND 200),
    neighborhood TEXT        NOT NULL CHECK (char_length(neighborhood) BETWEEN 1 AND 100),
    city         TEXT        NOT NULL CHECK (char_length(city) BETWEEN 1 AND 100),
    -- Desativar (em vez de apagar) impede novos eventos no local sem afetar os existentes.
    active       BOOLEAN     NOT NULL DEFAULT true,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- LOCAIS DE EXEMPLO, para desenvolvimento e testes. Antes do deploy, crie uma migração que
-- cadastre os locais reais e desative estes (UPDATE venues SET active = false WHERE id LIKE 'exemplo-%').
INSERT INTO venues (id, name, address, neighborhood, city) VALUES
    ('exemplo-arena-centro',     'Arena Centro (exemplo)',     'Rua Exemplo, 100',     'Centro',     'Cidade Exemplo'),
    ('exemplo-quadras-da-praca', 'Quadras da Praça (exemplo)', 'Praça Exemplo, s/n',   'Jardim',     'Cidade Exemplo'),
    ('exemplo-clube-beira-mar',  'Clube Beira-Mar (exemplo)',  'Avenida Exemplo, 500', 'Orla',       'Cidade Exemplo'),
    ('exemplo-areia-zona-sul',   'Areia Zona Sul (exemplo)',   'Rua Modelo, 42',       'Zona Sul',   'Cidade Exemplo');

-- Eventos criados antes desta migração tinham o local em texto livre: passam para um local de
-- exemplo (só existem em bancos de desenvolvimento).
ALTER TABLE events ADD COLUMN venue_id TEXT REFERENCES venues (id);
UPDATE events SET venue_id = 'exemplo-arena-centro';
ALTER TABLE events ALTER COLUMN venue_id SET NOT NULL;
CREATE INDEX events_venue_id_idx ON events (venue_id);
ALTER TABLE events DROP COLUMN location;
