-- Products with equal positions are ordered by ID, so existing order is kept.
ALTER TABLE products ADD COLUMN position INTEGER NOT NULL DEFAULT 0;
