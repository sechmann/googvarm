-- Uploaded images only; the original product images are embedded in the binary.
CREATE TABLE product_images (
    name TEXT PRIMARY KEY, "full" BLOB NOT NULL, thumb BLOB NOT NULL
);
