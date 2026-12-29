package main

import (
	"bytes"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/alexedwards/scs/sqlite3store"
	"github.com/alexedwards/scs/v2"
	"googvarm/internal/store"
)

//go:embed public templates/*.html
var web embed.FS

type config struct {
	hash          string
	secure, proxy bool
	ttl           time.Duration
	zone          *time.Location
}
type application struct {
	db        *sql.DB
	cfg       config
	sessions  *scs.SessionManager
	templates *template.Template
	close     func()
}

func newApp(db *sql.DB, cfg config) (*application, error) {
	funcs := template.FuncMap{
		"shortDate":        shortDate,
		"last":             func(i, length int) bool { return i == length-1 },
		"thumb":            thumb,
		"emptyContact":     func() contact { return contact{Kind: "email"} },
		"emptyYarn":        func() priceCategory { return priceCategory{Items: []store.PriceItem{{}}} },
		"emptyProduct":     func() productView { return productView{} },
		"maxProductPhotos": func() int { return maxProductPhotos },
		"editor":           func(p page, c course) editorView { return editorView{c, p.CSRF, p.ShowPast} },
		"productEditor": func(p page, v productView) productEditorView {
			return productEditorView{v, p.CSRF, p.Slug}
		},
	}
	views, err := template.New("site").Funcs(funcs).ParseFS(web, "templates/*.html")
	if err != nil {
		return nil, err
	}
	sm := scs.New()
	sm.Lifetime = cfg.ttl
	sm.Cookie.Name = "gv_session"
	sm.Cookie.Secure = cfg.secure
	sm.Cookie.HttpOnly = true
	sm.Cookie.Persist = true
	if cfg.secure {
		sm.Cookie.Name = "__Host-gv_session"
	}
	backend := sqlite3store.NewWithConfig(db, sqlite3store.Config{TableName: "web_sessions", CleanUpInterval: time.Hour})
	sm.Store = backend
	return &application{db: db, cfg: cfg, sessions: sm, templates: views, close: backend.StopCleanup}, nil
}

type link struct{ Label, Path string }

func (l link) External() bool {
	return strings.HasPrefix(l.Path, "https://") || strings.HasPrefix(l.Path, "http://")
}

type section struct {
	link
	Children []link
}

var nav = []section{
	{link{"Hjem", "/"}, nil},
	{link{"Saueskinn", "/products/saueskinn"}, []link{
		{"Saueskinn", "/products/saueskinn"},
		{"Vask av saueskinn", "https://www.granberggarveri.no/tips-og-raad"},
		{"Prisliste saueskinn", "/side/prisliste-saueskinn"},
	}},
	{link{"Skinnprodukter", "/skinnprodukter"}, []link{
		{"Skinnfeller", "/products/skinnfeller"},
		{"Prisliste skinnfellutstyr", "/side/prisliste-skinnfellutstyr"},
		{"Babyposer", "/products/babyposer"},
		{"Vuggefell", "/products/vuggefell"},
		{"Vest", "/products/vest"},
		{"Skinnvotter", "/products/skinnvotter"},
		{"Skinnluer", "/products/skinnluer"},
		{"Tøfler", "/products/tofler"},
		{"Skinnkrager", "/products/skinnkrager"},
		{"Pulsvanter", "/products/pulsvanter"},
		{"Skinnputer", "/products/skinnputer"},
		{"Sittunderlag", "/products/sittunderlag"},
		{"Diverse", "/products/diverse"},
	}},
	{link{"Ull til toving", "/products/ull-til-toving"}, []link{
		{"Ull til toving", "/products/ull-til-toving"},
		{"Prisliste ull til toving", "/side/prisliste-ull-til-toving"},
	}},
	{link{"Garn", "/products/garn"}, []link{
		{"Garn", "/products/garn"},
		{"Prisliste garn", "/side/garn"},
	}},
	{link{"Ullsåler", "/products/ullsaler"}, nil},
	{link{"Kurs", "/side/kurs"}, nil}, {link{"Kontakt", "/kontakt"}, nil},
}

func navigation(path string) (string, []link) {
	for _, s := range nav {
		if s.Path == path {
			return s.Label, s.Children
		}
		for _, child := range s.Children {
			if child.Path == path {
				return child.Label, s.Children
			}
		}
	}
	return "", nil
}

type editorView struct {
	course
	CSRF     string
	ShowPast bool
}

type productEditorView struct {
	productView
	CSRF, Slug string
}

type page struct {
	View, Title, Message, Return, Path, CSRF, Today, Slug string
	CurrentPath                                           string
	Admin, ShowPast                                       bool
	Nav                                                   []section
	Sidebar                                               []link
	Products                                              []productView
	Seasons                                               []season
	New                                                   course
	PriceList                                             priceList
	Saved                                                 bool
}

func (a *application) render(w http.ResponseWriter, r *http.Request, status int, p page) {
	p.Nav = nav
	p.CurrentPath = r.URL.Path
	p.Path = localPath(r.URL.RequestURI())
	if p.View == "price-list" && r.Method == http.MethodPost {
		p.CurrentPath = "/side/" + p.Slug
		p.Path = p.CurrentPath
	}
	_, p.Sidebar = navigation(p.CurrentPath)
	p.Admin = a.sessions.GetBool(r.Context(), "admin")
	p.CSRF = a.sessions.GetString(r.Context(), "csrf")
	var b bytes.Buffer
	if err := a.templates.ExecuteTemplate(&b, "layout", p); err != nil {
		log.Print(err)
		http.Error(w, "Noe gikk galt.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Speculation-Rules", `"/speculation.json"`)
	w.WriteHeader(status)
	_, _ = b.WriteTo(w)
}
func (a *application) failure(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		a.render(w, r, http.StatusNotFound, page{Title: "Siden finnes ikke", View: "error"})
		return
	}
	log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	a.render(w, r, http.StatusInternalServerError, page{Title: "Beklager!", View: "error", Message: "Noe gikk galt. Prøv igjen senere."})
}

func (a *application) routes() http.Handler {
	pages := http.NewServeMux()
	pages.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		a.render(w, r, http.StatusOK, page{Title: "Hjem", View: "home"})
	})
	pages.HandleFunc("GET /kontakt", func(w http.ResponseWriter, r *http.Request) {
		a.render(w, r, http.StatusOK, page{Title: "Kontakt", View: "contact"})
	})
	pages.HandleFunc("GET /side/kurs", a.courses)
	a.registerPriceList(pages, "garn", "Garn")
	a.registerPriceList(pages, "prisliste-saueskinn", "Prisliste saueskinn")
	a.registerPriceList(pages, "prisliste-skinnfellutstyr", "Prisliste skinnfellutstyr")
	a.registerPriceList(pages, "prisliste-ull-til-toving", "Prisliste ull til toving")
	pages.HandleFunc("GET /side/{slug}", func(w http.ResponseWriter, r *http.Request) {
		title, _ := navigation(r.URL.Path)
		if title == "" {
			a.failure(w, r, sql.ErrNoRows)
			return
		}
		a.render(w, r, http.StatusOK, page{Title: title, View: "static"})
	})
	pages.HandleFunc("GET /products/{slug}", a.products)
	for _, s := range nav {
		if len(s.Children) > 0 && !strings.Contains(s.Path[1:], "/") {
			pages.Handle("GET "+s.Path, http.RedirectHandler(s.Children[0].Path, http.StatusFound))
		}
	}
	pages.Handle("GET /saueskinn", http.RedirectHandler("/products/saueskinn", http.StatusMovedPermanently))
	pages.Handle("GET /toving", http.RedirectHandler("/products/ull-til-toving", http.StatusMovedPermanently))
	pages.Handle("GET /side/prisliste-ullgarn", http.RedirectHandler("/side/garn", http.StatusMovedPermanently))
	pages.HandleFunc("GET /login", a.loginForm)
	pages.HandleFunc("POST /login", a.post(a.login, false))
	pages.HandleFunc("POST /logout", a.post(a.logout, true))
	pages.HandleFunc("POST /admin/kurs", a.post(a.saveCourse, true))
	pages.HandleFunc("POST /admin/kurs/{id}", a.post(a.saveCourse, true))
	pages.HandleFunc("POST /admin/kurs/{id}/delete", a.post(a.deleteCourse, true))
	pages.HandleFunc("POST /admin/produkter/{slug}", a.post(a.saveProduct, true))
	pages.HandleFunc("POST /admin/produkter/{slug}/{id}", a.post(a.saveProduct, true))
	pages.HandleFunc("POST /admin/produkter/{slug}/{id}/move", a.post(a.moveProduct, true))
	pages.HandleFunc("POST /admin/produkter/{slug}/{id}/delete", a.post(a.deleteProduct, true))
	pages.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { a.failure(w, r, sql.ErrNoRows) })
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		var n int
		if err := a.db.QueryRowContext(r.Context(), "SELECT count(*) FROM initialization").Scan(&n); err != nil || n != 1 {
			http.Error(w, "db unavailable", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	// Register exact asset URLs only, so other paths reach the site's own 404 page.
	assets, _ := fs.Sub(web, "public")
	files := http.FileServerFS(assets)
	err := fs.WalkDir(assets, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			mux.HandleFunc("GET /"+path, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "public, no-cache")
				if path == "speculation.json" {
					w.Header().Set("Content-Type", "application/speculationrules+json")
				}
				files.ServeHTTP(w, r)
			})
		}
		return nil
	})
	if err != nil {
		panic(err) // The assets are embedded, so this is a build error.
	}
	mux.HandleFunc("GET /products/uploads/{file}", a.productImage)
	mux.Handle("/", a.sessions.LoadAndSave(pages))
	protected := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; frame-src https://www.google.com; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'")
		h.Set("Cache-Control", "private, no-store")
		protected.ServeHTTP(w, r)
	})
}

func (a *application) courses(w http.ResponseWriter, r *http.Request) {
	now := time.Now().In(a.cfg.zone)
	today := now.Format(time.DateOnly)
	past := r.URL.Query().Get("vis") == "tidligere"
	cutoff := ""
	if !past {
		cutoff = now.AddDate(0, 0, -7).Format(time.DateOnly)
	}
	list, err := seasons(r.Context(), a.db, cutoff)
	if err != nil {
		a.failure(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, page{View: "courses", Title: "Kurs", Today: today, ShowPast: past, Seasons: list, New: course{Sessions: []session{{Date: today, From: "10:00", To: "15:00"}}}})
}
func (a *application) saveCourse(w http.ResponseWriter, r *http.Request) {
	c, err := parseCourse(r.PostForm)
	if err != nil {
		a.render(w, r, http.StatusBadRequest, page{Title: "Kunne ikke lagre kurset", View: "invalid", Return: "/side/kurs", Message: err.Error()})
		return
	}
	if raw := r.PathValue("id"); raw != "" {
		c.ID, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || c.ID < 1 {
			a.failure(w, r, sql.ErrNoRows)
			return
		}
	}
	if err = c.save(r.Context(), a.db); err != nil {
		a.failure(w, r, err)
		return
	}
	target := "/side/kurs"
	if r.PostForm.Get("vis") == "tidligere" {
		target += "?vis=tidligere"
	}
	http.Redirect(w, r, fmt.Sprintf("%s#course-%d", target, c.ID), http.StatusSeeOther)
}
func (a *application) deleteCourse(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		a.failure(w, r, sql.ErrNoRows)
		return
	}
	n, err := store.New(a.db).DeleteCourse(r.Context(), id)
	if err != nil {
		a.failure(w, r, err)
		return
	}
	if n == 0 {
		a.failure(w, r, sql.ErrNoRows)
		return
	}
	http.Redirect(w, r, "/side/kurs", http.StatusSeeOther)
}
