ALTER TABLE users DROP COLUMN deleted_at;
DROP TABLE IF EXISTS waitlist;
ALTER TABLE events DROP COLUMN cancel_reason;
