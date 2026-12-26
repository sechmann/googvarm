-- Split the flat yarn list into categories, each with its own items.
CREATE TABLE yarn_categories (position INTEGER PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE yarn_items (
    category INTEGER NOT NULL REFERENCES yarn_categories(position) ON DELETE CASCADE,
    position INTEGER NOT NULL, name TEXT NOT NULL, detail TEXT NOT NULL,
    amount TEXT NOT NULL, price TEXT NOT NULL,
    PRIMARY KEY (category, position)
);
INSERT INTO yarn_categories SELECT position, name FROM yarn_rows WHERE detail='' AND amount='' AND price='';
-- The shop's own yarn came first, without a heading.
INSERT INTO yarn_categories SELECT 0, 'Go’ og varm' FROM yarn_rows
WHERE position=1 AND NOT (detail='' AND amount='' AND price='');
INSERT INTO yarn_items
SELECT (SELECT max(c.position) FROM yarn_categories c WHERE c.position <= r.position), r.position, r.name, r.detail, r.amount, r.price
FROM yarn_rows r WHERE NOT (r.detail='' AND r.amount='' AND r.price='');
DROP TABLE yarn_rows;
