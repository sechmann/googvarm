package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"googvarm/internal/store"
)

func testImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{B: 255, A: 255}
			if x < w/2 {
				c = color.RGBA{R: 255, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func pngFile(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, testImage(w, h)); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// upload submits the form as a browser does; a nil file means none was chosen.
func (b *browser) upload(path string, form url.Values, file []byte, want int) *httptest.ResponseRecorder {
	b.t.Helper()
	if file == nil {
		return b.uploadPhotos(path, form, want)
	}
	return b.uploadPhotos(path, form, want, file)
}

func (b *browser) uploadPhotos(path string, form url.Values, want int, files ...[]byte) *httptest.ResponseRecorder {
	b.t.Helper()
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	for k, values := range form {
		for _, v := range values {
			_ = m.WriteField(k, v)
		}
	}
	for _, file := range files {
		part, _ := m.CreateFormFile("image", "original-filename.png")
		_, _ = part.Write(file)
	}
	m.Close()
	r := httptest.NewRequest("POST", path, &body)
	r.Header.Set("Content-Type", m.FormDataContentType())
	if b.cookie != nil {
		r.AddCookie(b.cookie)
	}
	w := httptest.NewRecorder()
	b.ServeHTTP(w, r)
	if w.Code != want {
		b.t.Fatalf("POST %s: got %d want %d: %s", path, w.Code, want, w.Body)
	}
	return w
}

func TestProductForms(t *testing.T) {
	b := fresh(t)
	const public, admin = "/products/skinnfeller", "/admin/produkter/skinnfeller"
	if strings.Contains(b.get(public), "product-editor") {
		t.Fatal("editor shown to visitors")
	}
	b.upload(admin, url.Values{"name": {"X"}}, nil, 403)
	token := b.login()
	b.upload(admin, url.Values{"name": {"X"}}, nil, 403)
	contains(t, b.get(public), "+ Nytt produkt", "Rediger produkt", "Slett produkt")

	form := url.Values{"_csrf": {token}, "name": {"Ny fell"}, "description": {"Linje 1\r\nLinje 2"}}
	for key, invalid := range map[string]string{"name": " ", "description": strings.Repeat("x", 5001)} {
		original := form.Get(key)
		form.Set(key, invalid)
		contains(t, b.upload(admin, form, nil, 400).Body.String(), "Kunne ikke lagre produktet", `href="`+public+`"`)
		form.Set(key, original)
	}
	b.upload(admin, form, []byte("not an image"), 400)
	b.upload(admin, form, make([]byte, maxUpload), 413)
	b.upload("/admin/produkter/missing", form, nil, 404)
	b.upload(admin+"/9999", form, nil, 404)

	location := b.upload(admin, form, pngFile(t, 2000, 1000), 303).Header().Get("Location")
	id, ok := strings.CutPrefix(location, public+"#product-")
	if !ok {
		t.Fatal(location)
	}
	contains(t, b.get(public), `<h2>Ny fell</h2><p class="product-description">`+"Linje 1\nLinje 2</p>")
	productID, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	photos := func() []store.ProductPhoto {
		t.Helper()
		list, err := store.New(b.app.db).ProductPhotos(t.Context(), productID)
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	first := photos()
	if len(first) != 1 {
		t.Fatal(first)
	}
	image1 := "/products/" + first[0].Image
	for file, width := range map[string]int{image1: fullSize, thumb(image1): thumbSize} {
		w := b.request("GET", file, nil, 200)
		img, err := jpeg.Decode(w.Body)
		if err != nil || img.Bounds().Dx() != width || img.Bounds().Dy() != width/2 {
			t.Fatal(file, err)
		}
		contains(t, w.Header().Get("Cache-Control"), "immutable")
	}

	// A product can only be changed through its own category.
	b.upload("/admin/produkter/babyposer/"+id, form, nil, 404)
	b.request("POST", "/admin/produkter/babyposer/"+id+"/delete", form, 404)

	form.Set("name", "Endret fell")
	b.upload(admin+"/"+id, form, nil, 303)
	contains(t, b.get(public), `<h2>Endret fell</h2><p class="product-description">`, image1)

	firstID := strconv.FormatInt(first[0].ID, 10)
	form.Set("photo_snapshot", firstID)
	form["photo_order"] = []string{"new", firstID, "new"}
	b.uploadPhotos(admin+"/"+id, form, 400, pngFile(t, 10, 10), []byte("not an image"))
	if got := photos(); !slices.Equal(got, first) {
		t.Fatal("invalid upload changed the gallery", got)
	}
	b.uploadPhotos(admin+"/"+id, form, 303, pngFile(t, 10, 10), pngFile(t, 20, 10))
	gallery := photos()
	if len(gallery) != 3 || gallery[1].ID != first[0].ID {
		t.Fatal("wrong photo order", gallery)
	}
	image2 := "/products/" + gallery[0].Image
	image3 := "/products/" + gallery[2].Image
	body := b.get(public)
	contains(t, body, `data-gallery-step="-1"`, `data-gallery-step="1"`, "Bilde 1 av 3", `name="image" multiple`, `class="photo-preview"`,
		`src="`+thumb(image2)+`"`, `src="`+thumb(image3)+`"`)
	if strings.Contains(body, "original-filename.png") || strings.Contains(body, `name="price"`) || strings.Contains(body, `<p class="price">`) {
		t.Fatal("editor exposed a filename or product price field")
	}
	if strings.Index(body, thumb(image2)) >= strings.Index(body, thumb(image1)) || strings.Index(body, thumb(image1)) >= strings.Index(body, thumb(image3)) {
		t.Fatal("incorrect public photo order")
	}

	// An older edit must not remove or reorder photos added in the meantime.
	form["photo_order"] = []string{firstID}
	b.upload(admin+"/"+id, form, nil, 409)

	form.Set("photo_snapshot", (productView{Photos: gallery}).PhotoSnapshot())
	form["photo_order"] = []string{strconv.FormatInt(gallery[2].ID, 10), firstID}
	b.upload(admin+"/"+id, form, nil, 303)
	if got := photos(); len(got) != 2 || got[0].ID != gallery[2].ID || got[1].ID != first[0].ID {
		t.Fatal("reorder and removal did not persist", got)
	}
	b.request("GET", image1, nil, 200)
	b.request("GET", image2, nil, 404)
	b.request("GET", image3, nil, 200)

	b.request("POST", admin+"/"+id+"/delete", form, 303)
	b.request("GET", image1, nil, 404)
	b.request("GET", image3, nil, 404)
	b.request("POST", admin+"/"+id+"/delete", form, 404)
	if strings.Contains(b.get(public), "Endret fell") {
		t.Fatal("not deleted")
	}
	var n int
	if err := b.app.db.QueryRow("SELECT count(*) FROM product_images WHERE name LIKE '%.jpg'").Scan(&n); err != nil || n != 0 {
		t.Fatal(err, n)
	}
}

func TestMoveProduct(t *testing.T) {
	b := fresh(t)
	const public, admin = "/products/skinnfeller", "/admin/produkter/skinnfeller"
	order := func() []string {
		var ids []string
		for _, m := range regexp.MustCompile(`<article id="product-(\d+)"`).FindAllStringSubmatch(b.get(public), -1) {
			ids = append(ids, m[1])
		}
		return ids
	}
	form := url.Values{"_csrf": {b.login()}, "name": {"Ny"}}
	want := order()
	if len(want) < 2 {
		t.Fatal("need at least two seeded products")
	}
	check := func() {
		t.Helper()
		if got := order(); !slices.Equal(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	move := func(id, direction string, status int) {
		t.Helper()
		form.Set("direction", direction)
		b.request("POST", admin+"/"+id+"/move", form, status)
	}
	first := want[0]
	move(first, "up", 303)
	check()
	move(first, "down", 303)
	want[0], want[1] = want[1], want[0]
	check()

	// New products go last, also after reordering.
	location := b.upload(admin, form, nil, 303).Header().Get("Location")
	added := strings.TrimPrefix(location, public+"#product-")
	want = append(want, added)
	check()
	move(added, "down", 303)
	check()
	move(added, "up", 303)
	n := len(want)
	want[n-1], want[n-2] = want[n-2], want[n-1]
	check()

	// Editing keeps the position.
	b.upload(admin+"/"+added, form, nil, 303)
	check()
	move(added, "sideways", 400)
	move("9999", "up", 404)
	b.request("POST", "/admin/produkter/babyposer/"+added+"/move", url.Values{"_csrf": form["_csrf"], "direction": {"up"}}, 404)
	check()
}

func TestImageOrientation(t *testing.T) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, testImage(80, 40), nil); err != nil {
		t.Fatal(err)
	}
	// Orientation 6: rotate 90° clockwise, so the red left half ends up on top.
	exif := []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	raw := append([]byte{0xff, 0xd8, 0xff, 0xe1}, binary.BigEndian.AppendUint16(nil, uint16(len(exif)+2))...)
	raw = append(append(raw, exif...), b.Bytes()[2:]...)
	full, _, err := productImages(raw)
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(full))
	if err != nil || img.Bounds().Dx() != 40 || img.Bounds().Dy() != 80 {
		t.Fatal(err, img.Bounds())
	}
	r, _, blue, _ := img.At(20, 10).RGBA()
	if r < blue {
		t.Fatal("rotated the wrong way")
	}
	// Truncated metadata must not panic.
	for i := range raw[:60] {
		jpegOrientation(raw[:i])
	}
}

func TestAdoptImages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	b := start(t, path)
	count := func(b *browser, query string) (n int) {
		t.Helper()
		if err := b.app.db.QueryRow(query).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	const stored = "SELECT count(*) FROM product_photos p JOIN product_images i ON i.name=p.image"
	if n := count(b, stored); n != 16 {
		t.Fatal("seeded images", n)
	}
	// Return to the state of a database from before images were stored in it.
	// One image is unknown and one was removed by an admin.
	if _, err := b.app.db.Exec(`DELETE FROM product_images; UPDATE product_photos SET image=replace(image,'uploads/','');
 UPDATE product_photos SET image='unknown.webp' WHERE product_id=1; DELETE FROM product_photos WHERE product_id=3`); err != nil {
		t.Fatal(err)
	}
	b.app.db.Close()
	for range 2 { // Later starts change nothing.
		b = start(t, path)
		if n := count(b, stored); n != 15 {
			t.Fatal("adopted images", n)
		}
		if n := count(b, "SELECT count(*) FROM product_photos WHERE product_id=3"); n != 0 {
			t.Fatal("removed image came back")
		}
		if got := b.request("GET", "/products/uploads/5-1.thumb.webp", nil, 200).Header().Get("Content-Type"); got != "image/webp" {
			t.Fatal(got)
		}
		b.app.db.Close()
	}
}

func TestImageFormats(t *testing.T) {
	raw, err := data.ReadFile("db/images/3-1.webp")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = productImages(raw); err != nil {
		t.Fatal(err)
	}
}
