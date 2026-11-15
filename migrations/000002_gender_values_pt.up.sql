-- Valores de gênero definidos pelo frontend (em português).
-- Usuário: masculino | feminino. Evento: masculino | feminino | misto | livre.

ALTER TABLE users DROP CONSTRAINT users_gender_check;
UPDATE users SET gender = CASE gender WHEN 'male' THEN 'masculino' WHEN 'female' THEN 'feminino' ELSE gender END;
ALTER TABLE users ADD CONSTRAINT users_gender_check CHECK (gender IN ('masculino', 'feminino'));

ALTER TABLE events DROP CONSTRAINT events_gender_check;
UPDATE events SET gender = CASE gender WHEN 'male' THEN 'masculino' WHEN 'female' THEN 'feminino' WHEN 'mixed' THEN 'misto' ELSE gender END;
ALTER TABLE events ADD CONSTRAINT events_gender_check CHECK (gender IN ('masculino', 'feminino', 'misto', 'livre'));
