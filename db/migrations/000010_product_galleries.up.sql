CREATE TABLE product_photos (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    image TEXT NOT NULL,
    UNIQUE (product_id, position)
);
CREATE INDEX product_photos_image ON product_photos(image);

INSERT INTO product_photos (product_id, position, image)
SELECT id, 0, image FROM products WHERE image <> '';

ALTER TABLE products DROP COLUMN image;
