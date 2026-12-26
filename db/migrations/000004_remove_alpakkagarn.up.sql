DELETE FROM products WHERE category_id IN (SELECT id FROM categories WHERE slug='alpakkagarn');
DELETE FROM product_images WHERE name NOT IN (SELECT image FROM products);
DELETE FROM categories WHERE slug='alpakkagarn';
