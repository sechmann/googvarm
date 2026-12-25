-- Product images, named as in products.image. See adoptImages for the originals.
CREATE TABLE product_images (
    name TEXT PRIMARY KEY, "full" BLOB NOT NULL, thumb BLOB NOT NULL
);
