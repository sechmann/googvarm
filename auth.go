package main

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"golang.org/x/crypto/bcrypt"
	"googvarm/internal/store"
)

func localPath(raw string) string {
	if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.ContainsAny(raw, "\\") || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return "/"
	}
	u, err := url.ParseRequestURI(raw)
	if err != nil || u.Path == "/login" {
		return "/"
	}
	return u.String()
}

func (a *application) loginForm(w http.ResponseWriter, r *http.Request) {
	dest := localPath(r.URL.Query().Get("return"))
	if a.sessions.GetBool(r.Context(), "admin") {
		http.Redirect(w, r, dest, http.StatusSeeOther)
		return
	}
	if a.sessions.GetString(r.Context(), "csrf") == "" {
		a.sessions.Put(r.Context(), "csrf", rand.Text())
	}
	a.render(w, r, http.StatusOK, page{View: "login", Title: "Logg inn", Return: dest})
}

// Every mutation, including login, uses an explicit token in addition to the
// browser's origin checks. Only POST form data counts (never query parameters).
func (a *application) post(next http.HandlerFunc, admin bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if admin && !a.sessions.GetBool(r.Context(), "admin") {
			http.Error(w, "Krever admin-pålogging.", http.StatusForbidden)
			return
		}
		limit := int64(1 << 20)
		if admin {
			limit = maxUpload
			// Allow for large photos over slow mobile connections.
			deadline := time.Now().Add(5 * time.Minute)
			rc := http.NewResponseController(w)
			_ = rc.SetReadDeadline(deadline)
			_ = rc.SetWriteDeadline(deadline)
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		err := r.ParseForm()
		if err == nil {
			// Large files spill to temporary files, which net/http removes.
			if err = r.ParseMultipartForm(1 << 20); errors.Is(err, http.ErrNotMultipart) {
				err = nil
			}
		}
		if tooLarge := (*http.MaxBytesError)(nil); errors.As(err, &tooLarge) {
			http.Error(w, "Skjemaet eller bildet er for stort.", http.StatusRequestEntityTooLarge)
			return
		}
		if err != nil {
			http.Error(w, "Ugyldig skjema.", http.StatusBadRequest)
			return
		}
		expected := a.sessions.GetString(r.Context(), "csrf")
		if expected == "" || subtle.ConstantTimeCompare([]byte(expected), []byte(r.PostForm.Get("_csrf"))) != 1 {
			http.Error(w, "Ugyldig CSRF-token. Last siden på nytt.", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func (a *application) login(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	dest := localPath(r.PostForm.Get("return"))
	fail := func(status int, msg string) {
		a.render(w, r, status, page{View: "login", Title: "Logg inn", Return: dest, Message: msg})
	}
	if a.sessions.GetBool(ctx, "admin") {
		http.Redirect(w, r, dest, http.StatusSeeOther)
		return
	}
	if a.cfg.hash == "" {
		fail(http.StatusServiceUnavailable, "Innlogging er ikke konfigurert.")
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if a.cfg.proxy {
		first, _, _ := strings.Cut(r.Header.Get("X-Forwarded-For"), ",")
		if parsed := net.ParseIP(strings.TrimSpace(first)); parsed != nil {
			ip = parsed.String()
		}
	}
	q := store.New(a.db)
	if err := q.PruneAttempts(ctx); err != nil {
		a.failure(w, r, err)
		return
	}
	id, err := q.ReserveAttempt(ctx, ip)
	if errors.Is(err, sql.ErrNoRows) {
		fail(http.StatusTooManyRequests, "For mange forsøk. Prøv igjen om 15 minutter.")
		return
	}
	if err != nil {
		a.failure(w, r, err)
		return
	}
	password := []byte(r.PostForm.Get("password"))
	if len(password) > 72 || bcrypt.CompareHashAndPassword([]byte(a.cfg.hash), password) != nil {
		fail(http.StatusUnauthorized, "Feil passord.")
		return
	}
	if err = q.ForgetAttempt(ctx, id); err != nil {
		a.failure(w, r, err)
		return
	}
	if err = a.sessions.RenewToken(ctx); err != nil {
		a.failure(w, r, err)
		return
	}
	a.sessions.Put(ctx, "admin", true)
	a.sessions.Put(ctx, "csrf", rand.Text())
	http.Redirect(w, r, dest, http.StatusSeeOther)
}

func (a *application) logout(w http.ResponseWriter, r *http.Request) {
	if err := a.sessions.Destroy(r.Context()); err != nil {
		a.failure(w, r, err)
		return
	}
	http.Redirect(w, r, localPath(r.PostForm.Get("return")), http.StatusSeeOther)
}
