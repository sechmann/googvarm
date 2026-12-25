package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"golang.org/x/crypto/bcrypt"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func run() error {
	file := flag.String("db", env("DB_PATH", "db/googvarm-go.db"), "SQLite database path")
	legacy := flag.String("import", "", "import a legacy SQLite database read-only into a new -db and exit")
	hash := flag.Bool("hash-password", false, "read a password from stdin and print its bcrypt hash")
	flag.Parse()
	if *hash {
		input, err := io.ReadAll(io.LimitReader(os.Stdin, 128))
		if err != nil {
			return err
		}
		password := strings.TrimRight(string(input), "\r\n")
		if len([]rune(password)) < 12 || len(password) > 72 {
			return errors.New("password must be at least 12 characters and at most 72 bytes")
		}
		encoded, err := bcrypt.GenerateFromPassword([]byte(password), 12)
		if err != nil {
			return err
		}
		fmt.Println(string(encoded))
		return nil
	}
	db, err := openDatabase(*file, *legacy)
	if err != nil {
		return err
	}
	defer db.Close()
	if *legacy != "" {
		log.Println("Imported catalog and courses into", *file)
		return nil
	}
	ttl, err := strconv.Atoi(env("SESSION_TTL_DAYS", "14"))
	if err != nil || ttl < 1 || ttl > 365 {
		return errors.New("SESSION_TTL_DAYS must be 1..365")
	}
	zone, err := time.LoadLocation(env("TZ", "Europe/Oslo"))
	if err != nil {
		return err
	}
	cfg := config{
		hash:   os.Getenv("ADMIN_PASSWORD_HASH"),
		secure: env("COOKIE_SECURE", "1") != "0",
		proxy:  os.Getenv("TRUST_PROXY") == "1",
		ttl:    time.Duration(ttl) * 24 * time.Hour,
		zone:   zone,
	}
	if cfg.hash == "" {
		log.Print("ADMIN_PASSWORD_HASH missing: login disabled")
	} else if _, err = bcrypt.Cost([]byte(cfg.hash)); err != nil {
		return fmt.Errorf("ADMIN_PASSWORD_HASH: %w", err)
	}
	app, err := newApp(db, cfg)
	if err != nil {
		return err
	}
	defer app.close()
	server := &http.Server{
		Addr:              net.JoinHostPort("127.0.0.1", env("PORT", "3000")),
		Handler:           app.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { log.Print("Serving on ", server.Addr); done <- server.ListenAndServe() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		grace, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(grace)
	}
}
