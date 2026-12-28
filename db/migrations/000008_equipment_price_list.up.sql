INSERT INTO price_lists (slug, note) VALUES ('prisliste-skinnfellutstyr', 'Høst 26');

-- Copy the current equipment category and its items before removing the originals.
INSERT INTO price_categories (list_slug, position, name)
SELECT 'prisliste-skinnfellutstyr', position, name
FROM price_categories
WHERE list_slug = 'prisliste-saueskinn' AND name = 'Skinnfellutstyr' COLLATE NOCASE;

INSERT INTO price_items (list_slug, category, position, name, detail, amount, price)
SELECT 'prisliste-skinnfellutstyr', item.category, item.position, item.name, item.detail, item.amount, item.price
FROM price_items AS item
JOIN price_categories AS moved
    ON moved.list_slug = 'prisliste-skinnfellutstyr' AND moved.position = item.category
WHERE item.list_slug = 'prisliste-saueskinn';

DELETE FROM price_categories
WHERE list_slug = 'prisliste-saueskinn'
    AND position IN (SELECT position FROM price_categories WHERE list_slug = 'prisliste-skinnfellutstyr');
