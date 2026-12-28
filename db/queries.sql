-- name: Category :one
SELECT * FROM categories WHERE slug = ?;

-- name: Products :many
SELECT * FROM products WHERE category_id = ? ORDER BY position, id;

-- name: CreateProduct :one
-- New products go last in their category.
INSERT INTO products (category_id, name, price, description, image, position)
VALUES (sqlc.arg(category_id), sqlc.arg(name), sqlc.arg(price), sqlc.arg(description), sqlc.arg(image),
    (SELECT coalesce(max(p.position), 0) + 1 FROM products p WHERE p.category_id = sqlc.arg(category_id)))
RETURNING id;

-- name: SetProductPosition :exec
UPDATE products SET position=? WHERE id=?;

-- name: UpdateProduct :execrows
-- A null image keeps the current one.
UPDATE products SET name=sqlc.arg(name), price=sqlc.arg(price), description=sqlc.arg(description),
    image=coalesce(sqlc.narg(image), image)
WHERE id=sqlc.arg(id) AND category_id=sqlc.arg(category_id);

-- name: DeleteProduct :execrows
DELETE FROM products WHERE id=? AND category_id=?;

-- name: AddProductImage :exec
INSERT INTO product_images (name, "full", thumb) VALUES (?, ?, ?);

-- name: ProductImage :one
SELECT "full" FROM product_images WHERE name=?;

-- name: ProductThumb :one
SELECT thumb FROM product_images WHERE name=?;

-- name: BundledImages :many
SELECT DISTINCT image FROM products WHERE image <> '' AND image NOT LIKE 'uploads/%';

-- name: RenameProductImage :exec
UPDATE products SET image=sqlc.arg(new_name) WHERE image=sqlc.arg(old_name);

-- name: PruneProductImages :exec
DELETE FROM product_images WHERE name NOT IN (SELECT image FROM products);

-- name: ListCourses :many
SELECT c.* FROM courses c JOIN course_sessions s ON s.course_id = c.id
WHERE EXISTS (SELECT 1 FROM course_sessions active WHERE active.course_id = c.id AND active.date >= sqlc.arg(cutoff))
GROUP BY c.id
ORDER BY min(s.date), c.id;

-- name: Sessions :many
SELECT * FROM course_sessions WHERE course_id = ? ORDER BY date, position;

-- name: Contacts :many
SELECT * FROM course_contacts WHERE course_id = ? ORDER BY position;

-- name: CreateCourse :one
INSERT INTO courses (title, duration, arranger, venue, notes) VALUES (?, ?, ?, ?, ?) RETURNING id;

-- name: UpdateCourse :execrows
UPDATE courses SET title=?, duration=?, arranger=?, venue=?, notes=? WHERE id=?;

-- name: DeleteCourse :execrows
DELETE FROM courses WHERE id=?;

-- name: DeleteSessions :exec
DELETE FROM course_sessions WHERE course_id=?;

-- name: DeleteContacts :exec
DELETE FROM course_contacts WHERE course_id=?;

-- name: AddSession :exec
INSERT INTO course_sessions (course_id, position, date, start_time, end_time, note) VALUES (?, ?, ?, ?, ?, ?);

-- name: AddContact :exec
INSERT INTO course_contacts (course_id, position, kind, value, label) VALUES (?, ?, ?, ?, ?);

-- name: PriceListNote :one
SELECT note FROM price_lists WHERE slug=?;

-- name: SetPriceListNote :exec
UPDATE price_lists SET note=? WHERE slug=?;

-- name: PriceCategories :many
SELECT * FROM price_categories WHERE list_slug=? ORDER BY position;

-- name: PriceItems :many
SELECT * FROM price_items WHERE list_slug=? AND category=? ORDER BY position;

-- name: DeletePriceCategories :exec
-- Also deletes their items.
DELETE FROM price_categories WHERE list_slug=?;

-- name: AddPriceCategory :exec
INSERT INTO price_categories (list_slug, position, name) VALUES (?, ?, ?);

-- name: AddPriceItem :exec
INSERT INTO price_items (list_slug, category, position, name, detail, amount, price) VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: PruneAttempts :exec
DELETE FROM login_attempts WHERE at <= unixepoch() - 900;

-- name: ReserveAttempt :one
INSERT INTO login_attempts (ip, at) SELECT CAST(sqlc.arg(ip) AS TEXT), unixepoch()
WHERE (SELECT count(*) FROM login_attempts WHERE ip = sqlc.arg(ip) AND at > unixepoch() - 900) < 5
RETURNING id;

-- name: ForgetAttempt :exec
DELETE FROM login_attempts WHERE id=?;
