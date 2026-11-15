ALTER TABLE events DROP CONSTRAINT events_category_check;
UPDATE events SET category = 'D' WHERE category = 'E';
ALTER TABLE events ADD CONSTRAINT events_category_check CHECK (category IN ('beginner', 'D', 'C', 'B', 'A', 'pro', 'open'));

ALTER TABLE users DROP CONSTRAINT users_category_check;
UPDATE users SET category = 'beginner' WHERE category = 'E';
ALTER TABLE users ADD CONSTRAINT users_category_check CHECK (category IN ('beginner', 'D', 'C', 'B', 'A', 'pro'));
