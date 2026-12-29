package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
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

const maxProductPhotos = 10

var (
	errPhotoOrder  = userError("Ugyldig bilderekkefølge. Last siden på nytt.")
	errPhotoLimit  = userError("Et produkt kan ha maks 10 bilder.")
	errStalePhotos = userError("Bildene er endret siden du åpnet skjemaet. Last siden på nytt.")
)

type productView struct {
	store.Product
	Photos []store.ProductPhoto
}

func (p productView) PhotoSnapshot() string {
	ids := make([]string, len(p.Photos))
	for i, photo := range p.Photos {
		ids[i] = strconv.FormatInt(photo.ID, 10)
	}
	return strings.Join(ids, ",")
}

type product struct {
	store.Product
	snapshot *string
	order    []string
	uploads  []photoUpload
}

type photoUpload struct {
	Full, Thumb []byte
}

func thumb(filename string) string {
	ext := path.Ext(filename)
	return strings.TrimSuffix(filename, ext) + ".thumb" + ext
}

func parseProduct(f url.Values) (product, error) {
	get := func(k string) string { return strings.TrimSpace(strings.ReplaceAll(f.Get(k), "\r\n", "\n")) }
	p := product{Product: store.Product{Name: get("name"), Description: get("description")}}
	if f.Has("photo_snapshot") {
		snapshot := f.Get("photo_snapshot")
		p.snapshot = &snapshot
		p.order = f["photo_order"]
		if len(p.order) > maxProductPhotos {
			return p, errPhotoLimit
		}
	}
	if validate.Var(p.Name, "required,max=200") != nil {
		return p, userError("Navnet må inneholde 1 til 200 tegn.")
	}
	if validate.Var(p.Description, "max=5000") != nil {
		return p, userError("Beskrivelsen kan ha maks 5000 tegn.")
	}
	return p, nil
}

func (p *product) readImages(r *http.Request) error {
	if r.MultipartForm == nil {
		return nil
	}
	files := r.MultipartForm.File["image"]
	if len(files) > maxProductPhotos {
		return errPhotoLimit
	}
	var total int64
	for _, header := range files {
		total += header.Size
		if header.Size > maxImageSize {
			return userError("Hvert bilde kan være maks 20 MB.")
		}
	}
	if total > maxPhotoBytes {
		return userError("Nye bilder kan være maks 40 MB til sammen per lagring.")
	}
	for _, header := range files {
		upload, err := readPhoto(header)
		if err != nil {
			return err
		}
		p.uploads = append(p.uploads, upload)
	}
	return nil
}

func readPhoto(header *multipart.FileHeader) (photoUpload, error) {
	file, err := header.Open()
	if err != nil {
		return photoUpload{}, errImage
	}
	defer file.Close()
	raw, err := io.ReadAll(file)
	if err != nil {
		return photoUpload{}, errImage
	}
	full, thumb, err := productImages(raw)
	return photoUpload{Full: full, Thumb: thumb}, err
}

func (p *product) savePhotos(ctx context.Context, q *store.Queries) error {
	current, err := q.ProductPhotos(ctx, p.ID)
	if err != nil {
		return err
	}
	order := p.order
	if p.snapshot == nil {
		// Older forms can still update text or append photos.
		for _, photo := range current {
			order = append(order, strconv.FormatInt(photo.ID, 10))
		}
	} else if *p.snapshot != (productView{Photos: current}).PhotoSnapshot() {
		return errStalePhotos
	}

	byID := make(map[string]store.ProductPhoto, len(current))
	for _, photo := range current {
		byID[strconv.FormatInt(photo.ID, 10)] = photo
	}
	pending := make([]store.ProductPhoto, 0, len(order))
	newPhotos := 0
	for _, entry := range order {
		if entry == "new" {
			newPhotos++
			pending = append(pending, store.ProductPhoto{})
			continue
		}
		photo, ok := byID[entry]
		if !ok {
			return errPhotoOrder
		}
		delete(byID, entry)
		pending = append(pending, photo)
	}
	if newPhotos > len(p.uploads) {
		return errPhotoOrder
	}
	// A native file submission appends photos without requiring order markers.
	for range len(p.uploads) - newPhotos {
		pending = append(pending, store.ProductPhoto{})
	}
	if len(pending) > maxProductPhotos {
		return errPhotoLimit
	}
	if slices.Equal(pending, current) {
		return nil
	}
	if err := q.DeleteProductPhotos(ctx, p.ID); err != nil {
		return err
	}
	next := 0
	for i, photo := range pending {
		if photo.ID == 0 {
			upload := p.uploads[next]
			next++
			// An opaque URL per upload allows immutable caching.
			photo.Image = uploads + strings.ToLower(rand.Text()) + ".jpg"
			if err := q.AddProductImage(ctx, store.AddProductImageParams{Name: photo.Image, Full: upload.Full, Thumb: upload.Thumb}); err != nil {
				return err
			}
		}
		if err := q.AddProductPhoto(ctx, store.AddProductPhotoParams{ID: photo.ID, ProductID: p.ID, Position: int64(i), Image: photo.Image}); err != nil {
			return err
		}
	}
	return q.PruneProductImages(ctx)
}

func (p *product) save(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := store.New(tx)
	if p.ID == 0 {
		p.ID, err = q.CreateProduct(ctx, store.CreateProductParams{CategoryID: p.CategoryID, Name: p.Name, Description: p.Description})
		if err != nil {
			return err
		}
	} else {
		n, err := q.UpdateProduct(ctx, store.UpdateProductParams{ID: p.ID, CategoryID: p.CategoryID, Name: p.Name, Description: p.Description})
		if err != nil {
			return err
		}
		if n == 0 {
			return sql.ErrNoRows
		}
	}
	if err := p.savePhotos(ctx, q); err != nil {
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
	cat, views, err := loadProducts(r.Context(), a.db, r.PathValue("slug"))
	if err != nil {
		a.failure(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, page{View: "products", Title: cat.Name, Slug: cat.Slug, Products: views})
}

func loadProducts(ctx context.Context, db *sql.DB, slug string) (store.Category, []productView, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return store.Category{}, nil, err
	}
	defer tx.Rollback()
	q := store.New(tx)
	cat, err := q.Category(ctx, slug)
	if err != nil {
		return cat, nil, err
	}
	products, err := q.Products(ctx, cat.ID)
	if err != nil {
		return cat, nil, err
	}
	photos, err := q.CategoryPhotos(ctx, cat.ID)
	if err != nil {
		return cat, nil, err
	}
	byProduct := make(map[int64][]store.ProductPhoto)
	for _, photo := range photos {
		byProduct[photo.ProductID] = append(byProduct[photo.ProductID], photo)
	}
	views := make([]productView, 0, len(products))
	for _, p := range products {
		views = append(views, productView{Product: p, Photos: byProduct[p.ID]})
	}
	return cat, views, tx.Commit()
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
	p.ID, p.CategoryID = id, cat.ID
	if err == nil {
		err = p.readImages(r)
	}
	if err == nil {
		err = p.save(r.Context(), a.db)
	}
	if err != nil {
		var invalid userError
		if !errors.As(err, &invalid) {
			a.failure(w, r, err)
			return
		}
		status := http.StatusBadRequest
		if errors.Is(err, errStalePhotos) {
			status = http.StatusConflict
		}
		a.render(w, r, status, page{Title: "Kunne ikke lagre produktet", View: "invalid", Return: "/products/" + cat.Slug, Message: err.Error()})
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
