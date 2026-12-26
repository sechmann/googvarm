package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"

	"googvarm/internal/store"
)

// uploads prefixes the name of every image stored in the database.
const uploads = "uploads/"

type product struct {
	store.Product
	RemoveImage bool
	Full, Thumb []byte // A newly uploaded image, if any.
}

func thumb(filename string) string {
	ext := path.Ext(filename)
	return strings.TrimSuffix(filename, ext) + ".thumb" + ext
}

func parseProduct(f url.Values) (product, error) {
	get := func(k string) string { return strings.TrimSpace(strings.ReplaceAll(f.Get(k), "\r\n", "\n")) }
	p := product{Product: store.Product{Name: get("name"), Price: get("price"), Description: get("description")}, RemoveImage: f.Get("remove_image") != ""}
	if validate.Var(p.Name, "required,max=200") != nil {
		return p, userError("Navnet må inneholde 1 til 200 tegn.")
	}
	if validate.Var(p.Price, "max=200") != nil {
		return p, userError("Prisen kan ha maks 200 tegn.")
	}
	if validate.Var(p.Description, "max=5000") != nil {
		return p, userError("Beskrivelsen kan ha maks 5000 tegn.")
	}
	return p, nil
}

// readImage leaves the product unchanged if no file was chosen.
func (p *product) readImage(r *http.Request) error {
	file, header, err := r.FormFile("image")
	if errors.Is(err, http.ErrMissingFile) || errors.Is(err, http.ErrNotMultipart) {
		return nil
	}
	if err != nil {
		return errImage
	}
	defer file.Close()
	if header.Size > 20<<20 {
		return userError("Bildet kan være maks 20 MB.")
	}
	raw, err := io.ReadAll(file)
	if err != nil {
		return errImage
	}
	p.Full, p.Thumb, err = productImages(raw)
	return err
}

func (p *product) save(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := store.New(tx)
	if p.Full != nil {
		// A new name per upload lets browsers cache images indefinitely.
		p.Image = uploads + strings.ToLower(rand.Text()) + ".jpg"
		if err = q.AddProductImage(ctx, store.AddProductImageParams{Name: p.Image, Full: p.Full, Thumb: p.Thumb}); err != nil {
			return err
		}
	}
	if p.ID == 0 {
		p.ID, err = q.CreateProduct(ctx, store.CreateProductParams{CategoryID: p.CategoryID, Name: p.Name, Price: p.Price, Description: p.Description, Image: p.Image})
		if err != nil {
			return err
		}
	} else {
		image := sql.NullString{String: p.Image, Valid: p.Full != nil || p.RemoveImage}
		n, err := q.UpdateProduct(ctx, store.UpdateProductParams{ID: p.ID, CategoryID: p.CategoryID, Name: p.Name, Price: p.Price, Description: p.Description, Image: image})
		if err != nil {
			return err
		}
		if n == 0 {
			return sql.ErrNoRows
		}
	}
	if err = q.PruneProductImages(ctx); err != nil {
		return err
	}
	return tx.Commit()
}

func removeProduct(ctx context.Context, db *sql.DB, id, category int64) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := store.New(tx)
	n, err := q.DeleteProduct(ctx, store.DeleteProductParams{ID: id, CategoryID: category})
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	if err = q.PruneProductImages(ctx); err != nil {
		return err
	}
	return tx.Commit()
}

// moveProduct swaps a product with its neighbour; moving past either end does nothing.
func moveProduct(ctx context.Context, db *sql.DB, id, category int64, offset int) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := store.New(tx)
	list, err := q.Products(ctx, category)
	if err != nil {
		return err
	}
	from := slices.IndexFunc(list, func(p store.Product) bool { return p.ID == id })
	if from < 0 {
		return sql.ErrNoRows
	}
	to := from + offset
	if to < 0 || to >= len(list) {
		return nil
	}
	list[from], list[to] = list[to], list[from]
	// Renumber all: products that were never moved can share a position.
	for i, p := range list {
		if err = q.SetProductPosition(ctx, store.SetProductPositionParams{Position: int64(i + 1), ID: p.ID}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (a *application) products(w http.ResponseWriter, r *http.Request) {
	q := store.New(a.db)
	cat, err := q.Category(r.Context(), r.PathValue("slug"))
	if err != nil {
		a.failure(w, r, err)
		return
	}
	products, err := q.Products(r.Context(), cat.ID)
	if err != nil {
		a.failure(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, page{View: "products", Title: cat.Name, Slug: cat.Slug, Products: products})
}

// productTarget resolves the category and optional product ID in an admin URL.
func (a *application) productTarget(r *http.Request) (store.Category, int64, error) {
	cat, err := store.New(a.db).Category(r.Context(), r.PathValue("slug"))
	if err != nil {
		return cat, 0, err
	}
	raw := r.PathValue("id")
	if raw == "" {
		return cat, 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		return cat, 0, sql.ErrNoRows
	}
	return cat, id, nil
}

func (a *application) saveProduct(w http.ResponseWriter, r *http.Request) {
	cat, id, err := a.productTarget(r)
	if err != nil {
		a.failure(w, r, err)
		return
	}
	p, err := parseProduct(r.PostForm)
	if err == nil {
		err = p.readImage(r)
	}
	if err != nil {
		a.render(w, r, http.StatusBadRequest, page{Title: "Kunne ikke lagre produktet", View: "invalid", Return: "/products/" + cat.Slug, Message: err.Error()})
		return
	}
	p.ID, p.CategoryID = id, cat.ID
	if err = p.save(r.Context(), a.db); err != nil {
		a.failure(w, r, err)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/products/%s#product-%d", cat.Slug, p.ID), http.StatusSeeOther)
}

func (a *application) moveProduct(w http.ResponseWriter, r *http.Request) {
	offset := map[string]int{"up": -1, "down": 1}[r.PostForm.Get("direction")]
	if offset == 0 {
		http.Error(w, "Ugyldig retning.", http.StatusBadRequest)
		return
	}
	cat, id, err := a.productTarget(r)
	if err == nil {
		err = moveProduct(r.Context(), a.db, id, cat.ID, offset)
	}
	if err != nil {
		a.failure(w, r, err)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/products/%s#product-%d", cat.Slug, id), http.StatusSeeOther)
}

func (a *application) deleteProduct(w http.ResponseWriter, r *http.Request) {
	cat, id, err := a.productTarget(r)
	if err == nil {
		err = removeProduct(r.Context(), a.db, id, cat.ID)
	}
	if err != nil {
		a.failure(w, r, err)
		return
	}
	http.Redirect(w, r, "/products/"+cat.Slug, http.StatusSeeOther)
}

func (a *application) productImage(w http.ResponseWriter, r *http.Request) {
	q := store.New(a.db)
	name := uploads + r.PathValue("file")
	get := q.ProductImage
	if base, ok := strings.CutSuffix(name, ".thumb"+path.Ext(name)); ok {
		name, get = base+path.Ext(name), q.ProductThumb
	}
	img, err := get(r.Context(), name)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "Noe gikk galt.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(img)) // JPEG or WebP
	w.Header().Set("Content-Length", strconv.Itoa(len(img)))
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(img)
}
