package main

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "modernc.org/sqlite"

	"googvarm/internal/store"
)

//go:embed db/migrations/*.up.sql db/seed.json db/images
var data embed.FS

func connect(path, mode string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	u := url.URL{Scheme: "file", Path: abs}
	db, err := sql.Open("sqlite", u.String()+"?mode="+mode+"&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	// A small, mostly read-only site. Serialize writes and keep connection settings consistent.
	db.SetMaxOpenConns(1)
	return db, nil
}

func openDatabase(path string) (*sql.DB, error) {
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := createDatabase(path); err != nil {
			return nil, err
		}
		return connect(path, "rw")
	}
	if err != nil {
		return nil, err
	}
	db, err := connect(path, "rw")
	if err != nil {
		return nil, err
	}
	if err = initialize(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// Only publish a complete database. Closing the sole connection checkpoints
// the WAL; linking the new file fails rather than replacing another writer's DB.
func createDatabase(path string) error {
	dir, err := os.MkdirTemp(filepath.Dir(path), ".googvarm-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "new.db")
	db, err := connect(tmp, "rwc")
	if err != nil {
		return err
	}
	if err = initialize(db); err != nil {
		db.Close()
		return err
	}
	if err = db.Close(); err != nil {
		return err
	}
	if err = os.Chmod(tmp, 0600); err != nil {
		return err
	}
	return os.Link(tmp, path)
}

func initialize(db *sql.DB) error {
	var existing, managed int
	err := db.QueryRow(`SELECT count(*),count(*) FILTER(WHERE name='go_migrations') FROM sqlite_master WHERE type='table'`).Scan(&existing, &managed)
	if err != nil {
		return err
	}
	if existing > 0 && managed == 0 {
		return errors.New("unrecognized database schema; choose a new -db path")
	}
	if _, err = db.Exec(`PRAGMA journal_mode=WAL`); err != nil {
		return err
	}
	src, err := iofs.New(data, "db/migrations")
	if err != nil {
		return err
	}
	defer src.Close()
	driver, err := sqlite.WithInstance(db, &sqlite.Config{MigrationsTable: "go_migrations"})
	if err != nil {
		return err
	}
	// The driver shares our *sql.DB; migrate.Close would close the app's handle.
	m, err := migrate.NewWithInstance("iofs", src, "sqlite", driver)
	if err != nil {
		return err
	}
	if err = m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	var ready bool
	if err = db.QueryRow(`SELECT EXISTS(SELECT 1 FROM initialization)`).Scan(&ready); err != nil {
		return err
	}
	if ready {
		return adoptImages(db)
	}
	if managed != 0 {
		return errors.New("incomplete initialization: inspect database before retrying with a new path")
	}
	b, err := data.ReadFile("db/seed.json")
	if err != nil {
		return err
	}
	var seed seedData
	if err = json.Unmarshal(b, &seed); err != nil {
		return err
	}
	if err = seed.install(db); err != nil {
		return err
	}
	return adoptImages(db)
}

// adoptImages copies bundled product images referenced by filename into SQLite.
func adoptImages(db *sql.DB) error {
	ctx := context.Background()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := store.New(tx)
	names, err := q.BundledImages(ctx)
	if err != nil {
		return err
	}
	for _, name := range names {
		full, err := data.ReadFile("db/images/" + name)
		if err != nil {
			log.Printf("product image %q is not bundled; skipping", name)
			continue
		}
		small, err := data.ReadFile("db/images/" + thumb(name))
		if err != nil {
			return err
		}
		if err = q.AddProductImage(ctx, store.AddProductImageParams{Name: uploads + name, Full: full, Thumb: small}); err != nil {
			return err
		}
		if err = q.RenameProductImage(ctx, store.RenameProductImageParams{NewName: uploads + name, OldName: name}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type seedData struct {
	Categories []store.Category
	Products   []struct {
		store.Product
		Image string `json:"image"`
	}
	Courses []course
}

func (s seedData) install(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ctx := context.Background()
	q := store.New(tx)
	for _, c := range s.Categories {
		if _, err = tx.Exec(`INSERT INTO categories(id,name,slug) VALUES (?,?,?)`, c.ID, c.Name, c.Slug); err != nil {
			return err
		}
	}
	for _, p := range s.Products {
		if _, err = tx.Exec(`INSERT INTO products(id,category_id,name,description) VALUES(?,?,?,?)`, p.ID, p.CategoryID, p.Name, p.Description); err != nil {
			return err
		}
		if p.Image != "" {
			if err = q.AddProductPhoto(ctx, store.AddProductPhotoParams{ProductID: p.ID, Image: p.Image}); err != nil {
				return err
			}
		}
	}
	for _, c := range s.Courses {
		if err = c.validate(); err != nil {
			return fmt.Errorf("course %d: %w", c.ID, err)
		}
		if _, err = tx.Exec(`INSERT INTO courses(id,title,duration,arranger,venue,notes) VALUES (?,?,?,?,?,?)`, c.ID, c.Title, c.Duration, c.Arranger, c.Venue, c.Notes); err != nil {
			return err
		}
		if err = c.saveRows(ctx, q); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`INSERT INTO initialization(source) VALUES ('seed')`); err != nil {
		return err
	}
	return tx.Commit()
}
