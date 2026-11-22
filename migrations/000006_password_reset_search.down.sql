DROP EXTENSION IF EXISTS unaccent;
ALTER TABLE users DROP COLUMN password_changed_at;
DROP TABLE password_resets;
