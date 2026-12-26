package main

import (
	"strings"
	"testing"

	"googvarm/internal/store"
)

func TestExpiredLogin(t *testing.T) {
	b := fresh(t)
	b.login()
	if _, err := b.app.db.Exec(`UPDATE web_sessions SET expiry=julianday('now','-1 day')`); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.get("/side/kurs"), "Nytt kurs") {
		t.Error("expired login still active")
	}
}

func TestCourseWriteIsAtomic(t *testing.T) {
	b := fresh(t)
	db := b.app.db
	q := store.New(db)
	ctx := t.Context()
	original, err := q.Sessions(ctx, 1)
	if err != nil || len(original) == 0 {
		t.Fatal(err)
	}
	// Simulate a database constraint failure after replacing the session rows.
	edit := course{Course: store.Course{ID: 1, Title: "Edited"}, Sessions: []session{{Date: "2028-01-01", From: "12:00"}}, Contacts: []contact{{Kind: "invalid", Value: "value"}}}
	if err = edit.save(ctx, db); err == nil {
		t.Fatal("expected constraint error")
	}
	after, err := q.Sessions(ctx, 1)
	if err != nil || len(after) != len(original) || after[0] != original[0] {
		t.Fatal("sessions not rolled back", err)
	}
	var title string
	if err = db.QueryRow("SELECT title FROM courses WHERE id=1").Scan(&title); err != nil || title != "Skinnfellkurs" {
		t.Fatal("title not rolled back", err)
	}
}

func TestFormLimits(t *testing.T) {
	valid := course{Course: store.Course{Title: strings.Repeat("å", 200)}, Sessions: []session{{Date: "2028-02-29", From: "00:00", To: "23:59"}}}
	if err := valid.validate(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*course){
		"title":    func(c *course) { c.Title += "å" },
		"venue":    func(c *course) { c.Venue = strings.Repeat("x", 501) },
		"sessions": func(c *course) { c.Sessions = make([]session, 61) },
		"contacts": func(c *course) { c.Contacts = make([]contact, 21) },
		"label": func(c *course) {
			c.Contacts = []contact{{Kind: "link", Value: "https://example.org", Label: strings.Repeat("x", 301)}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := valid
			change(&c)
			if c.validate() == nil {
				t.Fatal("accepted invalid course")
			}
		})
	}
}

func TestSessionDisplayTime(t *testing.T) {
	for _, tc := range []struct {
		session session
		want    string
	}{
		{session{From: "09:30", To: "12:00"}, "kl. 9.30–12"},
		{session{From: "10:00", Note: "*"}, "kl. 10– (*)"},
	} {
		if got := tc.session.DisplayTime(); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}
