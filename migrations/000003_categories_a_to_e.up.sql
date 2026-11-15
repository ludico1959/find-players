-- Categorias de nível definidas pelo frontend: A, B, C, D, E (usuário e evento).

ALTER TABLE users DROP CONSTRAINT users_category_check;
UPDATE users SET category = CASE category WHEN 'beginner' THEN 'E' WHEN 'pro' THEN 'A' ELSE category END;
ALTER TABLE users ADD CONSTRAINT users_category_check CHECK (category IN ('A', 'B', 'C', 'D', 'E'));

ALTER TABLE events DROP CONSTRAINT events_category_check;
UPDATE events SET category = CASE category WHEN 'beginner' THEN 'E' WHEN 'pro' THEN 'A' WHEN 'open' THEN 'E' ELSE category END;
ALTER TABLE events ADD CONSTRAINT events_category_check CHECK (category IN ('A', 'B', 'C', 'D', 'E'));
