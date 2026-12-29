INSERT INTO categories (id, name, slug) VALUES
    (14, 'Vest', 'vest'),
    (15, 'Skinnvotter', 'skinnvotter'),
    (16, 'Skinnluer', 'skinnluer'),
    (17, 'Tøfler', 'tofler'),
    (18, 'Skinnkrager', 'skinnkrager'),
    (19, 'Pulsvanter', 'pulsvanter'),
    (20, 'Skinnputer', 'skinnputer'),
    (21, 'Sittunderlag', 'sittunderlag');

-- Reclassify known catalogue products only while they are still in Diverse.
UPDATE products SET category_id = 17 WHERE category_id = 6 AND id = 9 AND name = 'Barnetøfler';
UPDATE products SET category_id = 19 WHERE category_id = 6 AND id = 12 AND name = 'Pulsvarmere';
UPDATE products SET category_id = 20 WHERE category_id = 6 AND (id, name) IN (
    (11, 'Hjertepute'), (13, 'Pute'), (14, 'Pute med trykt skinn'), (15, 'Stor pute')
);
