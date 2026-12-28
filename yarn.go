package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"googvarm/internal/store"
)

const maxYarnRows = 500 // Including category names.

var errPartialYarn = userError("Tabellen kom ikke fram i sin helhet. Ingenting er endret.")

// yarnList is the whole price list. It is always edited and saved as one.
type yarnList struct {
	Note       string
	Categories []yarnCategory
}

type yarnCategory struct {
	Name  string
	Items []store.YarnItem
}

func (y yarnList) PrintColumns() [2][]yarnCategory {
	const headingRows = 2
	var columns [2][]yarnCategory
	height := headingRows * len(y.Categories)
	for _, category := range y.Categories {
		height += len(category.Items)
	}

	remaining := max(headingRows+1, (height+1)/2)
	for _, category := range y.Categories {
		switch {
		case len(category.Items)+headingRows <= remaining:
			columns[0] = append(columns[0], category)
			remaining -= len(category.Items) + headingRows
		case remaining <= headingRows:
			columns[1] = append(columns[1], category)
			remaining = 0
		default:
			split := remaining - headingRows
			columns[0] = append(columns[0], yarnCategory{category.Name, category.Items[:split]})
			if category.Name != "" {
				category.Name += " (forts.)"
			}
			category.Items = category.Items[split:]
			columns[1] = append(columns[1], category)
			remaining = 0
		}
	}
	return columns
}

func loadYarn(ctx context.Context, db *sql.DB) (yarnList, error) {
	var y yarnList
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return y, err
	}
	defer tx.Rollback()
	q := store.New(tx)
	if y.Note, err = q.YarnNote(ctx); err != nil {
		return y, err
	}
	categories, err := q.YarnCategories(ctx)
	if err != nil {
		return y, err
	}
	for _, c := range categories {
		items, err := q.YarnItems(ctx, c.Position)
		if err != nil {
			return y, err
		}
		y.Categories = append(y.Categories, yarnCategory{c.Name, items})
	}
	return y, tx.Commit()
}

// parseYarn reads the rows in page order, where heading=1 starts a category.
// It also returns the submitted list on validation errors, so that no edits are
// lost. Empty rows and categories are dropped.
func parseYarn(f url.Values) (yarnList, error) {
	clean := func(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }
	y := yarnList{Note: clean(f.Get("note"))}
	n := len(f["heading"])
	if n == 0 || f["heading"][0] != "1" || len(f["name"]) != n || len(f["detail"]) != n || len(f["amount"]) != n || len(f["price"]) != n {
		return y, errPartialYarn
	}
	var problem error
	fail := func(format string, args ...any) {
		if problem == nil {
			problem = userError(fmt.Sprintf(format, args...))
		}
	}
	if n > maxYarnRows {
		fail("Prislisten kan ha maks %d rader.", maxYarnRows)
	}
	if validate.Var(y.Note, "max=300") != nil {
		fail("Teksten over tabellene kan ha maks 300 tegn.")
	}
	for i := range n {
		name := clean(f["name"][i])
		if f["heading"][i] == "1" {
			y.Categories = append(y.Categories, yarnCategory{Name: name})
			if validate.Var(name, "max=300") != nil {
				fail("Kategorinavnet kan ha maks 300 tegn.")
			}
			continue
		}
		item := store.YarnItem{Name: name, Detail: clean(f["detail"][i]), Amount: clean(f["amount"][i]), Price: clean(f["price"][i])}
		if item == (store.YarnItem{}) {
			continue
		}
		c := &y.Categories[len(y.Categories)-1]
		c.Items = append(c.Items, item)
		if validate.Var([]string{item.Name, item.Detail, item.Amount, item.Price}, "dive,max=300") != nil {
			fail("Rad %d under «%s» har for lang tekst. Hver rute kan ha maks 300 tegn.", len(c.Items), c.Name)
		}
	}
	y.Categories = slices.DeleteFunc(y.Categories, func(c yarnCategory) bool { return c.Name == "" && len(c.Items) == 0 })
	return y, problem
}

func (y yarnList) save(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := store.New(tx)
	if err = q.SetYarnNote(ctx, y.Note); err != nil {
		return err
	}
	if err = q.DeleteYarnCategories(ctx); err != nil {
		return err
	}
	for i, c := range y.Categories {
		if err = q.AddYarnCategory(ctx, store.AddYarnCategoryParams{Position: int64(i), Name: c.Name}); err != nil {
			return err
		}
		for j, item := range c.Items {
			item.Category, item.Position = int64(i), int64(j)
			if err = q.AddYarnItem(ctx, store.AddYarnItemParams(item)); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (a *application) yarn(w http.ResponseWriter, r *http.Request) {
	y, err := loadYarn(r.Context(), a.db)
	if err != nil {
		a.failure(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, page{View: "yarn", Title: "Garn", Yarn: y, Saved: a.sessions.PopBool(r.Context(), "yarnSaved")})
}

func (a *application) saveYarn(w http.ResponseWriter, r *http.Request) {
	y, err := parseYarn(r.PostForm)
	if errors.Is(err, errPartialYarn) {
		// Don't show an editor that could overwrite the table with a part of it.
		a.render(w, r, http.StatusBadRequest, page{Title: "Kunne ikke lagre tabellen", View: "invalid", Return: "/side/garn", Message: err.Error()})
		return
	}
	if err != nil {
		a.render(w, r, http.StatusBadRequest, page{View: "yarn", Title: "Garn", Yarn: y, Message: err.Error()})
		return
	}
	if err = y.save(r.Context(), a.db); err != nil {
		a.failure(w, r, err)
		return
	}
	a.sessions.Put(r.Context(), "yarnSaved", true)
	http.Redirect(w, r, "/side/garn", http.StatusSeeOther)
}
