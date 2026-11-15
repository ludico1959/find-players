ALTER TABLE events DROP CONSTRAINT events_gender_check;
-- 'livre' não existia antes; vira 'mixed' ao reverter.
UPDATE events SET gender = CASE gender WHEN 'masculino' THEN 'male' WHEN 'feminino' THEN 'female' ELSE 'mixed' END;
ALTER TABLE events ADD CONSTRAINT events_gender_check CHECK (gender IN ('male', 'female', 'mixed'));

ALTER TABLE users DROP CONSTRAINT users_gender_check;
UPDATE users SET gender = CASE gender WHEN 'masculino' THEN 'male' WHEN 'feminino' THEN 'female' ELSE gender END;
ALTER TABLE users ADD CONSTRAINT users_gender_check CHECK (gender IN ('male', 'female'));
