package main

import (
	"context"
	"database/sql"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"googvarm/internal/store"
)

const testPass = "testing-only-password"

type browser struct {
	t   *testing.T
	app *application
	http.Handler
	cookie *http.Cookie
}

func start(t *testing.T, path string) *browser {
	t.Helper()
	db, err := openDatabase(path, "")
	if err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(testPass), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	a, err := newApp(db, config{hash: string(hash), ttl: 24 * time.Hour, secure: true, zone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.close(); db.Close() })
	return &browser{t: t, app: a, Handler: a.routes()}
}
func fresh(t *testing.T) *browser { return start(t, filepath.Join(t.TempDir(), "test.db")) }
func (b *browser) request(method, path string, form url.Values, want int) *httptest.ResponseRecorder {
	b.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if b.cookie != nil {
		r.AddCookie(b.cookie)
	}
	w := httptest.NewRecorder()
	b.ServeHTTP(w, r)
	if w.Code != want {
		b.t.Fatalf("%s %s: got %d want %d", method, path, w.Code, want)
	}
	for _, cookie := range w.Result().Cookies() {
		b.cookie = cookie
	}
	return w
}
func (b *browser) get(path string) string {
	b.t.Helper()
	return html.UnescapeString(b.request("GET", path, nil, 200).Body.String())
}
func (b *browser) token(path string) string {
	b.t.Helper()
	m := regexp.MustCompile(`name="_csrf" value="([^"]+)"`).FindStringSubmatch(b.get(path))
	if len(m) != 2 {
		b.t.Fatal("missing form token", path)
	}
	return m[1]
}
func (b *browser) login() string {
	b.t.Helper()
	before := b.token("/login")
	if b.cookie == nil || !b.cookie.HttpOnly || !b.cookie.Secure || b.cookie.Name != "__Host-gv_session" {
		b.t.Fatal("cookie settings")
	}
	b.request("POST", "/login", url.Values{"_csrf": {before}, "password": {testPass}}, 303)
	after := b.token("/side/kurs")
	if before == after {
		b.t.Fatal("expected new form token")
	}
	return after
}
func contains(t *testing.T, body string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(body, p) {
			t.Errorf("missing %q", p)
		}
	}
}
func TestPublic(t *testing.T) {
	b := fresh(t)
	for _, s := range nav {
		for _, item := range append([]link{s.link}, s.Children...) {
			code := 200
			if item.Path != "/" && !strings.Contains(item.Path[1:], "/") && item.Path != "/kontakt" {
				code = 302
			}
			b.request("GET", item.Path, nil, code)
		}
	}
	for _, path := range []string{"/", "/login", "/healthz", "/side/kurs", "/styles.css", "/site.js", "/logo.svg", "/products/uploads/3-1.webp", "/products/uploads/3-1.thumb.webp", "/speculation.json"} {
		w := b.request("HEAD", path, nil, 200)
		contains(t, w.Header().Get("Content-Security-Policy"), "script-src 'self';")
		if w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Error(path)
		}
	}
	for _, path := range []string{"/side/missing", "/products/missing", "/products/alpakkagarn", "/missing"} {
		b.request("GET", path, nil, 404)
	}
	b.request("GET", "/toving", nil, 301)
	b.request("GET", "/saueskinn", nil, 301)
	contains(t, b.get("/"), "10.00-18.00", "Go' og varm")
	contains(t, b.get("/kontakt"), "Kart til", "10–18")
	contains(t, b.get("/products/skinnfeller"), "lightbox-trigger")
	all := b.get("/side/kurs?vis=tidligere")
	contains(t, all, "Plantefargekurs", "tel:+4792621297", "kl. 10–15", "12/1")
	if strings.Count(all, `class="kurs-row"`) != 23 || strings.Contains(all, "btn-edit") || strings.Contains(all, "ZgotmplZ") {
		t.Fatal("unexpected seed page")
	}
	b.app.db.Close()
	b.request("GET", "/healthz", nil, 503)
}
func TestLogin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	b := start(t, path)
	b.request("POST", "/login", url.Values{}, 403)
	b.request("POST", "/admin/kurs", nil, 403)
	csrf := b.login()
	b.request("POST", "/logout", nil, 403)
	b.request("POST", "/admin/kurs/999/delete", url.Values{"_csrf": {csrf}}, 404)
	if got := b.request("GET", "/login?return=%2Fside%2Fkurs", nil, 303).Header().Get("Location"); got != "/side/kurs" {
		t.Error(got)
	}
	b.app.db.Close()
	next := start(t, path)
	next.cookie = b.cookie
	contains(t, next.get("/side/kurs"), "+ Nytt kurs", "type=\"date\"", "Legg til økt")
	next.request("POST", "/logout", url.Values{"_csrf": {csrf}}, 303)
	if strings.Contains(next.get("/"), "Logg ut") {
		t.Fatal("logout")
	}
	var n int
	if err := next.app.db.QueryRow("SELECT count(*) FROM web_sessions").Scan(&n); err != nil || n != 0 {
		t.Fatal(err, n)
	}
}
func TestThrottle(t *testing.T) {
	b := fresh(t)
	token := b.token("/login")
	form := url.Values{"_csrf": {token}, "password": {"incorrect"}}
	for range 5 {
		b.request("POST", "/login", form, 401)
	}
	b.request("POST", "/login", form, 429)
	b.app.cfg.hash = ""
	b.request("POST", "/login", form, 503)
}
func TestCourseForms(t *testing.T) {
	b := fresh(t)
	token := b.login()
	const path = "/admin/kurs"
	form := url.Values{"_csrf": {token}, "title": {"Nytt kurs"}, "date": {"2099-12-20", "2099-12-13"}, "from": {"10:00", "10:00"}, "to": {"15:00", "15:00"}, "note": {"*", "*"}, "kind": {"phone", "link"}, "value": {"+46 70 123", "https://example.org"}, "label": {"", "Påmelding"}}
	for key, invalid := range map[string]string{"title": "", "from": "24:00", "to": "9:00", "date": "2100-02-29", "kind": "unknown"} {
		original := form[key][0]
		form[key][0] = invalid
		contains(t, b.request("POST", path, form, 400).Body.String(), "Kunne ikke lagre kurset")
		form[key][0] = original
	}
	form["value"][1] = "ftp://example.org"
	b.request("POST", path, form, 400)
	form["value"][1] = "https://example.org"
	b.request("POST", path+"/9999", form, 404)
	w := b.request("POST", path, form, 303)
	id := strings.TrimPrefix(w.Header().Get("Location"), "/side/kurs#course-")
	if _, err := strconv.Atoi(id); err != nil {
		t.Fatal(id)
	}
	contains(t, b.get("/side/kurs"), "Nytt kurs", "tel:+4670123", "Påmelding", "kl. 10–15 (*)", "13/12</span> og")
	form.Set("title", "Endret")
	form.Set("date", "2028-02-29")
	form.Set("from", "11:00")
	form.Set("to", "")
	form.Set("note", "")
	for _, k := range []string{"kind", "label", "value"} {
		form.Del(k)
	}
	b.request("POST", path+"/"+id, form, 303)
	contains(t, b.get("/side/kurs?vis=tidligere"), "Endret", "29/2")
	b.request("POST", path+"/"+id+"/delete", form, 303)
	b.request("POST", path+"/"+id+"/delete", form, 404)
	for _, table := range []string{"course_contacts", "course_sessions"} {
		var n int
		if err := b.app.db.QueryRow("SELECT count(*) FROM "+table+" WHERE course_id=?", id).Scan(&n); err != nil || n != 0 {
			t.Fatal(err, n)
		}
	}
}
func TestRestartAndFilter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	b := start(t, path)
	q := store.New(b.app.db)
	if _, err := q.DeleteCourse(context.Background(), 5); err != nil {
		t.Fatal(err)
	}
	b.app.db.Close()
	db, err := openDatabase(path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	q = store.New(db)
	for date, want := range map[string]int{"": 22, "2027-10-17": 1, "2027-10-18": 0} {
		rows, err := q.ListCourses(t.Context(), date)
		if err != nil || len(rows) != want {
			t.Fatal(date, err, len(rows))
		}
	}
}
func TestImport(t *testing.T) {
	dir := t.TempDir()
	src, dest := filepath.Join(dir, "old.db"), filepath.Join(dir, "new.db")
	db, err := sql.Open("sqlite", src)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE categories(id,name,slug);INSERT INTO categories VALUES(8,'Sau','sau'),(12,'Alpakkagarn','alpakkagarn');
 CREATE TABLE products(id,category_id,name,price,description,image); INSERT INTO products VALUES(3,8,'Skinn','100','',''),(21,12,'Babysilk','','','');
 CREATE TABLE courses(id,title,duration,arranger,venue,notes,sessions,contacts);
 INSERT INTO courses VALUES(42,'Test','5t','Ola','Oslo','Notat','[{"date":"2027-01-20","from":"12:00","to":null,"note":"*"}]','[{"kind":"email","value":"a@example.org"}]');`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	before, _ := os.ReadFile(src)
	if _, err = openDatabase(src, ""); err == nil {
		t.Fatal("opened legacy file in place")
	}
	target, err := openDatabase(dest, src)
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	if _, err = openDatabase(dest, src); err == nil {
		t.Fatal("overwrote existing DB")
	}
	after, _ := os.ReadFile(src)
	if string(before) != string(after) {
		t.Fatal("source changed")
	}
	var categories, products int
	if err = target.QueryRow("SELECT (SELECT count(*) FROM categories), (SELECT count(*) FROM products)").Scan(&categories, &products); err != nil || categories != 1 || products != 1 {
		t.Fatal("alpakkagarn imported", categories, products, err)
	}
	list, err := seasons(t.Context(), target, "")
	if err != nil || len(list) != 1 || len(list[0].Courses) != 1 {
		t.Fatal(err, list)
	}
	c := list[0].Courses[0]
	if c.ID != 42 || c.Sessions[0].Note != "*" || c.Contacts[0].Value != "a@example.org" {
		t.Fatal(c)
	}
}
