-- Locais reais de Rio Grande/RS. Os locais de exemplo da migração 7 são desativados: saem da
-- lista e não aceitam novos jogos, mas os jogos já marcados neles continuam funcionando.
INSERT INTO venues (id, name, address, neighborhood, city) VALUES
    ('cassino-beach-sports', 'Cassino Beach Sports', 'Avenida Rio Grande, 679',        'Cassino',     'Rio Grande'),
    ('m9-arena-do-mestre',   'M9 Arena do Mestre',   'Rua Aquidaban, 736',             'Centro',      'Rio Grande'),
    ('rg-beach-club',        'RG Beach Club',        'Avenida Silva Paes, 16',         'Centro',      'Rio Grande'),
    ('sunset-padel',         'Sunset Padel',         'Rua Visconde do Rio Grande, 1',  'Cidade Nova', 'Rio Grande'),
    ('torrada-beach-sports', 'Torrada Beach Sports', 'Rua Santa Maria, 395',           'Cassino',     'Rio Grande');

UPDATE venues SET active = false WHERE id LIKE 'exemplo-%';
