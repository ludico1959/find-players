UPDATE venues SET active = true WHERE id LIKE 'exemplo-%';
DELETE FROM venues WHERE id IN
    ('cassino-beach-sports', 'm9-arena-do-mestre', 'rg-beach-club', 'sunset-padel', 'torrada-beach-sports');
