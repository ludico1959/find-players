ALTER TABLE events ADD COLUMN location TEXT;
UPDATE events e SET location = v.name FROM venues v WHERE v.id = e.venue_id;
ALTER TABLE events ALTER COLUMN location SET NOT NULL;
ALTER TABLE events ADD CONSTRAINT events_location_check CHECK (char_length(location) BETWEEN 1 AND 200);
ALTER TABLE events DROP COLUMN venue_id;
DROP TABLE venues;
