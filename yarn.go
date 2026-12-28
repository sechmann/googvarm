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

const maxPriceRows = 500 // Including category names.

var errPartialPriceList = userError("Tabellen kom ikke fram i sin helhet. Ingenting er endret.")

// priceList is the whole price list. It is always edited and saved as one.
type priceList struct {
	Note       string
	Categories []priceCategory
}

type priceCategory struct {
	Name  string
	Items []store.PriceItem
}

func (y priceList) PrintColumns() [][]priceCategory {
	const singleColumnRows = 48 // Item rows plus space for category headings.
	const headingRows = 2
	height := headingRows * len(y.Categories)
	for _, category := range y.Categories {
		height += len(category.Items)
	}
	if height <= singleColumnRows {
		return [][]priceCategory{y.Categories}
	}

	columns := make([][]priceCategory, 2)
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
			columns[0] = append(columns[0], priceCategory{category.Name, category.Items[:split]})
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

func loadPriceList(ctx context.Context, db *sql.DB, slug string) (priceList, error) {
	var y priceList
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return y, err
	}
	defer tx.Rollback()
	q := store.New(tx)
	if y.Note, err = q.PriceListNote(ctx, slug); err != nil {
		return y, err
	}
	categories, err := q.PriceCategories(ctx, slug)
	if err != nil {
		return y, err
	}
	for _, c := range categories {
		items, err := q.PriceItems(ctx, store.PriceItemsParams{ListSlug: slug, Category: c.Position})
		if err != nil {
			return y, err
		}
		y.Categories = append(y.Categories, priceCategory{c.Name, items})
	}
	return y, tx.Commit()
}

// parsePriceList reads the rows in page order, where heading=1 starts a category.
// It also returns the submitted list on validation errors, so that no edits are
// lost. Empty rows and categories are dropped.
func parsePriceList(f url.Values) (priceList, error) {
	clean := func(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }
	y := priceList{Note: clean(f.Get("note"))}
	n := len(f["heading"])
	if n == 0 || f["heading"][0] != "1" || len(f["name"]) != n || len(f["detail"]) != n || len(f["amount"]) != n || len(f["price"]) != n {
		return y, errPartialPriceList
	}
	var problem error
	fail := func(format string, args ...any) {
		if problem == nil {
			problem = userError(fmt.Sprintf(format, args...))
		}
	}
	if n > maxPriceRows {
		fail("Prislisten kan ha maks %d rader.", maxPriceRows)
	}
	if validate.Var(y.Note, "max=300") != nil {
		fail("Teksten over tabellene kan ha maks 300 tegn.")
	}
	for i := range n {
		name := clean(f["name"][i])
		if f["heading"][i] == "1" {
			y.Categories = append(y.Categories, priceCategory{Name: name})
			if validate.Var(name, "max=300") != nil {
				fail("Kategorinavnet kan ha maks 300 tegn.")
			}
			continue
		}
		item := store.PriceItem{Name: name, Detail: clean(f["detail"][i]), Amount: clean(f["amount"][i]), Price: clean(f["price"][i])}
		if item == (store.PriceItem{}) {
			continue
		}
		c := &y.Categories[len(y.Categories)-1]
		c.Items = append(c.Items, item)
		if validate.Var([]string{item.Name, item.Detail, item.Amount, item.Price}, "dive,max=300") != nil {
			fail("Rad %d under «%s» har for lang tekst. Hver rute kan ha maks 300 tegn.", len(c.Items), c.Name)
		}
	}
	y.Categories = slices.DeleteFunc(y.Categories, func(c priceCategory) bool { return c.Name == "" && len(c.Items) == 0 })
	return y, problem
}

func (y priceList) save(ctx context.Context, db *sql.DB, slug string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := store.New(tx)
	if err = q.SetPriceListNote(ctx, store.SetPriceListNoteParams{Note: y.Note, Slug: slug}); err != nil {
		return err
	}
	if err = q.DeletePriceCategories(ctx, slug); err != nil {
		return err
	}
	for i, c := range y.Categories {
		if err = q.AddPriceCategory(ctx, store.AddPriceCategoryParams{ListSlug: slug, Position: int64(i), Name: c.Name}); err != nil {
			return err
		}
		for j, item := range c.Items {
			item.ListSlug, item.Category, item.Position = slug, int64(i), int64(j)
			if err = q.AddPriceItem(ctx, store.AddPriceItemParams(item)); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (a *application) registerPriceList(pages *http.ServeMux, slug, title string) {
	path := "/side/" + slug
	savedKey := "priceListSaved:" + slug
	pages.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		list, err := loadPriceList(r.Context(), a.db, slug)
		if err != nil {
			a.failure(w, r, err)
			return
		}
		a.render(w, r, http.StatusOK, page{View: "price-list", Title: title, Slug: slug, PriceList: list, Saved: a.sessions.PopBool(r.Context(), savedKey)})
	})
	pages.HandleFunc("POST /admin/"+slug, a.post(func(w http.ResponseWriter, r *http.Request) {
		list, err := parsePriceList(r.PostForm)
		if errors.Is(err, errPartialPriceList) {
			// Don't show an editor that could overwrite the table with a part of it.
			a.render(w, r, http.StatusBadRequest, page{Title: "Kunne ikke lagre tabellen", View: "invalid", Return: path, Message: err.Error()})
			return
		}
		if err != nil {
			a.render(w, r, http.StatusBadRequest, page{View: "price-list", Title: title, Slug: slug, PriceList: list, Message: err.Error()})
			return
		}
		if err = list.save(r.Context(), a.db, slug); err != nil {
			a.failure(w, r, err)
			return
		}
		a.sessions.Put(r.Context(), savedKey, true)
		http.Redirect(w, r, path, http.StatusSeeOther)
	}, true))
}
