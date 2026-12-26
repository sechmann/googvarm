package main

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"googvarm/internal/store"
)

type course struct {
	store.Course
	Sessions []session
	Contacts []contact
}
type session struct{ Date, From, To, Note string }
type contact struct{ Kind, Value, Label string }

var validate = validator.New()

// userError is a complete sentence shown to the admin, unlike other Go errors.
type userError string

func (e userError) Error() string { return string(e) }

func (c course) validate() error {
	if validate.Var(c.Title, "required,max=200") != nil {
		return userError("Tittelen må inneholde 1 til 200 tegn.")
	}
	if validate.Var([]string{c.Duration, c.Arranger, c.Venue, c.Notes}, "dive,max=500") != nil {
		return userError("Varighet, arrangør, sted og notater kan ha maks 500 tegn hver.")
	}
	if len(c.Sessions) < 1 || len(c.Sessions) > 60 {
		return userError("Kurset må ha mellom 1 og 60 økter.")
	}
	for _, s := range c.Sessions {
		if validate.Var(s.Date, "datetime=2006-01-02") != nil || strings.HasPrefix(s.Date, "0000") {
			return userError("Ugyldig dato.")
		}
		if validate.Var(s.From, "len=5,datetime=15:04") != nil || validate.Var(s.To, "omitempty,len=5,datetime=15:04") != nil {
			return userError("Ugyldig klokkeslett. Bruk tt:mm.")
		}
		if validate.Var(s.Note, "max=500") != nil {
			return userError("Merknaden kan ha maks 500 tegn.")
		}
	}
	if len(c.Contacts) > 20 {
		return userError("Maks 20 kontakter per kurs.")
	}
	for _, v := range c.Contacts {
		if validate.Var(v.Kind, "oneof=email phone link") != nil {
			return userError("Ugyldig kontakttype.")
		}
		if validate.Var(v.Value, "required,max=300") != nil || validate.Var(v.Label, "max=300") != nil {
			return userError("Kontaktfeltene må ha en verdi og kan ha maks 300 tegn.")
		}
		if v.Kind == "link" && !webURL(v.Value) {
			return userError("Lenker må starte med http:// eller https://.")
		}
	}
	return nil
}

func webURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}
func (c contact) Href() string {
	switch c.Kind {
	case "email":
		return "mailto:" + c.Value
	case "phone":
		n := strings.ReplaceAll(c.Value, " ", "")
		if !strings.HasPrefix(n, "+") {
			n = "+47" + n
		}
		return n // The template supplies the fixed tel: scheme.
	case "link":
		if webURL(c.Value) {
			return c.Value
		}
	}
	return ""
}

func parseCourse(f url.Values) (course, error) {
	get := func(k string) string { return strings.TrimSpace(f.Get(k)) }
	c := course{Course: store.Course{Title: get("title"), Duration: get("duration"), Arranger: get("arranger"), Venue: get("venue"), Notes: get("notes")}}
	n, k := len(f["date"]), len(f["kind"])
	if len(f["from"]) != n || len(f["to"]) != n || len(f["note"]) != n || len(f["value"]) != k || len(f["label"]) != k || k > 20 || n > 60 {
		return c, userError("Ugyldig antall økter eller kontakter.")
	}
	for i, d := range f["date"] {
		c.Sessions = append(c.Sessions, session{d, f["from"][i], f["to"][i], strings.TrimSpace(f["note"][i])})
	}
	for i, kind := range f["kind"] {
		value := strings.TrimSpace(f["value"][i])
		label := ""
		if kind == "link" {
			label = strings.TrimSpace(f["label"][i])
		}
		c.Contacts = append(c.Contacts, contact{kind, value, label})
	}
	return c, c.validate()
}

func (c course) saveRows(ctx context.Context, q *store.Queries) error {
	for i, s := range c.Sessions {
		err := q.AddSession(ctx, store.AddSessionParams{CourseID: c.ID, Position: int64(i), Date: s.Date, StartTime: s.From, EndTime: sql.NullString{String: s.To, Valid: s.To != ""}, Note: s.Note})
		if err != nil {
			return err
		}
	}
	for i, v := range c.Contacts {
		if err := q.AddContact(ctx, store.AddContactParams{CourseID: c.ID, Position: int64(i), Kind: v.Kind, Value: v.Value, Label: v.Label}); err != nil {
			return err
		}
	}
	return nil
}

func (c *course) save(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := store.New(tx)
	if c.ID == 0 {
		c.ID, err = q.CreateCourse(ctx, store.CreateCourseParams{Title: c.Title, Duration: c.Duration, Arranger: c.Arranger, Venue: c.Venue, Notes: c.Notes})
		if err != nil {
			return err
		}
	} else {
		count, err := q.UpdateCourse(ctx, store.UpdateCourseParams{ID: c.ID, Title: c.Title, Duration: c.Duration, Arranger: c.Arranger, Venue: c.Venue, Notes: c.Notes})
		if err != nil {
			return err
		}
		if count == 0 {
			return sql.ErrNoRows
		}
		if err = q.DeleteSessions(ctx, c.ID); err != nil {
			return err
		}
		if err = q.DeleteContacts(ctx, c.ID); err != nil {
			return err
		}
	}
	if err = c.saveRows(ctx, q); err != nil {
		return err
	}
	return tx.Commit()
}

type season struct {
	Year    string
	Courses []course
}

func seasons(ctx context.Context, db *sql.DB, cutoff string) ([]season, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	q := store.New(tx)
	rows, err := q.ListCourses(ctx, cutoff)
	if err != nil {
		return nil, err
	}
	var out []season
	for _, row := range rows {
		c := course{Course: row}
		dates, err := q.Sessions(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		for _, s := range dates {
			c.Sessions = append(c.Sessions, session{s.Date, s.StartTime, s.EndTime.String, s.Note})
		}
		contacts, err := q.Contacts(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		for _, v := range contacts {
			c.Contacts = append(c.Contacts, contact{v.Kind, v.Value, v.Label})
		}
		year, _, _ := strings.Cut(dates[0].Date, "-")
		if len(out) == 0 || out[len(out)-1].Year != year {
			out = append(out, season{Year: year})
		}
		last := &out[len(out)-1]
		last.Courses = append(last.Courses, c)
	}
	return out, tx.Commit()
}

type dateGroup struct {
	Dates []string
	Time  string
	Past  bool
}

func clock(s string) string {
	if s == "" {
		return ""
	}
	return strings.Replace(strings.TrimPrefix(strings.TrimSuffix(s, ":00"), "0"), ":", ".", 1)
}
func shortDate(s string) string { t, _ := time.Parse(time.DateOnly, s); return t.Format("2/1") }
func (c course) Groups(today string) []dateGroup {
	var groups []dateGroup
	var prev session
	for i, s := range c.Sessions {
		if i == 0 || s.From != prev.From || s.To != prev.To || s.Note != prev.Note {
			text := "kl. " + clock(s.From) + "–" + clock(s.To)
			if s.Note != "" {
				text += " (" + s.Note + ")"
			}
			groups = append(groups, dateGroup{Time: text, Past: true})
		}
		g := &groups[len(groups)-1]
		g.Dates = append(g.Dates, s.Date)
		g.Past = g.Past && s.Date < today
		prev = s
	}
	return groups
}
