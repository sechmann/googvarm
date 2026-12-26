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

func openDatabase(path, legacy string) (*sql.DB, error) {
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := createDatabase(path, legacy); err != nil {
			return nil, err
		}
		return connect(path, "rw")
	}
	if err != nil {
		return nil, err
	}
	if legacy != "" {
		return nil, errors.New("import requires a new destination")
	}
	db, err := connect(path, "rw")
	if err != nil {
		return nil, err
	}
	if err = initialize(db, legacy); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// Only publish a complete database. Closing the sole connection checkpoints
// the WAL; linking the new file fails rather than replacing another writer's DB.
func createDatabase(path, legacy string) error {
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
	if err = initialize(db, legacy); err != nil {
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

func initialize(db *sql.DB, legacy string) error {
	var existing, managed int
	err := db.QueryRow(`SELECT count(*),count(*) FILTER(WHERE name='go_migrations') FROM sqlite_master WHERE type='table'`).Scan(&existing, &managed)
	if err != nil {
		return err
	}
	if existing > 0 && managed == 0 {
		return errors.New("not a Go database; use -import with a new -db path")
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
	var snap snapshot
	source := "seed"
	if legacy != "" {
		source = "legacy"
		snap, err = legacyData(legacy)
	} else {
		var b []byte
		b, err = data.ReadFile("db/seed.json")
		if err == nil {
			err = json.Unmarshal(b, &snap)
		}
	}
	if err != nil {
		return err
	}
	if err = snap.install(db, source); err != nil {
		return err
	}
	return adoptImages(db)
}

// adoptImages copies the original product images into the database. Seed data,
// legacy imports and older databases only hold their filenames.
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

type snapshot struct {
	Categories []store.Category
	Products   []store.Product
	Courses    []course
}

// Read a consistent snapshot, without importing old login sessions, migration
// state or the discontinued alpakkagarn category.
func legacyData(path string) (snapshot, error) {
	var s snapshot
	db, err := connect(path, "ro")
	if err != nil {
		return s, err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return s, err
	}
	defer tx.Rollback()
	for _, q := range []struct {
		sql  string
		dest any
	}{
		{`SELECT json_group_array(json_object('id',id,'name',name,'slug',slug)) FROM categories WHERE slug<>'alpakkagarn'`, &s.Categories},
		{`SELECT json_group_array(json_object('id',id,'category_id',category_id,'name',name,'price',price,'description',description,'image',image)) FROM products WHERE category_id NOT IN (SELECT id FROM categories WHERE slug='alpakkagarn')`, &s.Products},
		{`SELECT json_group_array(json_object('id',id,'title',title,'duration',duration,'arranger',arranger,'venue',venue,'notes',notes,'sessions',json(sessions),'contacts',json(contacts))) FROM courses`, &s.Courses},
	} {
		var raw []byte
		if err = tx.QueryRow(q.sql).Scan(&raw); err != nil {
			return s, err
		}
		if err = json.Unmarshal(raw, q.dest); err != nil {
			return s, err
		}
	}
	return s, tx.Commit()
}

func (s snapshot) install(db *sql.DB, source string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, c := range s.Categories {
		if _, err = tx.Exec(`INSERT INTO categories(id,name,slug) VALUES (?,?,?)`, c.ID, c.Name, c.Slug); err != nil {
			return err
		}
	}
	for _, p := range s.Products {
		if _, err = tx.Exec(`INSERT INTO products(id,category_id,name,price,description,image) VALUES(?,?,?,?,?,?)`, p.ID, p.CategoryID, p.Name, p.Price, p.Description, p.Image); err != nil {
			return err
		}
	}
	for _, c := range s.Courses {
		if err = c.validate(); err != nil {
			return fmt.Errorf("course %d: %w", c.ID, err)
		}
		if _, err = tx.Exec(`INSERT INTO courses(id,title,duration,arranger,venue,notes) VALUES (?,?,?,?,?,?)`, c.ID, c.Title, c.Duration, c.Arranger, c.Venue, c.Notes); err != nil {
			return err
		}
		if err = c.saveRows(context.Background(), store.New(tx)); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`INSERT INTO initialization(source) VALUES (?)`, source); err != nil {
		return err
	}
	return tx.Commit()
}
