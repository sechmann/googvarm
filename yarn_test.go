package main

import (
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// yarnForm submits the list as browsers do.
func yarnForm(token string, y priceList) url.Values {
	f := url.Values{"_csrf": {token}, "note": {y.Note}}
	add := func(heading, name, detail, amount, price string) {
		for key, value := range map[string]string{"heading": heading, "name": name, "detail": detail, "amount": amount, "price": price} {
			f.Add(key, strings.ReplaceAll(value, "\n", "\r\n"))
		}
	}
	for _, c := range y.Categories {
		add("1", c.Name, "", "", "")
		for _, item := range c.Items {
			add("0", item.Name, item.Detail, item.Amount, item.Price)
		}
	}
	return f
}

func (b *browser) yarnRows() (names []string, rows [][]string) {
	b.t.Helper()
	y, err := loadPriceList(b.t.Context(), b.app.db, "garn")
	if err != nil {
		b.t.Fatal(err)
	}
	for _, c := range y.Categories {
		names = append(names, c.Name)
		for _, i := range c.Items {
			rows = append(rows, []string{c.Name, i.Name, i.Detail, i.Amount, i.Price})
		}
	}
	return names, rows
}

func TestYarn(t *testing.T) {
	b := fresh(t)
	const public, admin = "/side/garn", "/admin/garn"
	if to := b.request("GET", "/side/prisliste-ullgarn", nil, 301).Header().Get("Location"); to != public {
		t.Fatal(to)
	}
	body := b.get(public)
	contains(t, body,
		`aria-label="Undersider"><a href="/products/garn">Garn</a>`,
		`href="/side/garn" aria-current="page">Prisliste garn</a>`)
	contains(t, b.get("/products/garn"), `href="/side/garn">Prisliste garn</a>`)
	contains(t, body, "Pris pr. 15.05.2024", "<h2>Askeladden</h2>", "350m, 175m, 117m",
		`<td role="cell" class="yarn-name">Lovikka 0,6</td><td role="cell" class="yarn-detail">natur, grå 60 m</td><td role="cell" class="yarn-amount">100 g</td><td role="cell" class="yarn-price">183,-</td>`)
	if strings.Contains(body, "<textarea") || strings.Contains(body, "Lagre") || strings.Count(body, "yarn-table--read") != 9 {
		t.Fatal("unexpected public page")
	}
	contains(t, body, `<thead><tr><th colspan="4">Hifa (forts.)</th></tr></thead>`)
	names, rows := b.yarnRows()
	if want := []string{"Go’ og varm", "Askeladden", "Leine merino", "Sjøllingstad", "Hoelfeldt Lund", "Kraftull", "Hifa", "Rauma", "Bockens"}; !slices.Equal(names, want) {
		t.Fatal(names)
	}
	if len(rows) != 69 || !slices.Equal(rows[0], []string{"Go’ og varm", "Go’ og varm garnet", "Norsk pelssau ullgarn 2tr", "100 g", "195,-"}) ||
		!slices.Equal(rows[1][:2], []string{"Askeladden", "Merino lammeull – tynn 2-tr."}) || rows[68][0] != "Bockens" {
		t.Fatal(len(rows), rows)
	}

	b.request("POST", admin, url.Values{}, 403)
	token := b.login()
	contains(t, b.get("/products/garn"), `action="/admin/produkter/garn"`)
	b.upload("/admin/produkter/garn", url.Values{"_csrf": {token}, "name": {"Prøvegarn"}}, nil, 303)
	contains(t, b.get("/products/garn"), "<h2>Prøvegarn</h2>")
	y, _ := loadPriceList(t.Context(), b.app.db, "garn")
	// Saving without edits changes nothing.
	b.request("POST", admin, yarnForm(token, y), 303)
	contains(t, b.get(public), "✓ Lagret", `<textarea name="name"`)
	if strings.Contains(b.get(public), "✓ Lagret") {
		t.Fatal("saved message shown twice")
	}
	if _, after := b.yarnRows(); !reflect.DeepEqual(rows, after) {
		t.Fatal("changed by saving")
	}

	// Moving a category takes its items along.
	last := len(y.Categories) - 1
	y.Categories[0], y.Categories[last] = y.Categories[last], y.Categories[0]
	b.request("POST", admin, yarnForm(token, y), 303)
	names, moved := b.yarnRows()
	if names[0] != "Bockens" || names[last] != "Go’ og varm" || len(moved) != 69 || moved[0][1] != "Lingarn 16/2" || moved[68][1] != "Go’ og varm garnet" {
		t.Fatal(names)
	}

	// Empty rows and categories are dropped, but a named category is kept.
	form := url.Values{"_csrf": {token}, "note": {"Ny pris"}, "heading": {"1", "0", "0", "1", "0", "1"}, "name": {"Merke", "", "Garn <b>", "", " ", "Tom"},
		"detail": {"", " ", "rød", "", "", ""}, "amount": {"", "", "50 g", "", "", ""}, "price": {"", "", "99,-", "", "", ""}}
	form.Set("note", strings.Repeat("x", 301))
	contains(t, b.request("POST", admin, form, 400).Body.String(), "ikke lagret", "rød")
	form.Set("note", "Ny pris")
	form["price"][2] = strings.Repeat("å", 301)
	contains(t, b.request("POST", admin, form, 400).Body.String(), "Rad 1 under «Merke» har for lang tekst", "rød")
	form["price"][2] = "99,-"
	b.request("POST", admin, form, 303)
	b.cookie = nil
	contains(t, b.request("GET", public, nil, 200).Body.String(), "Ny pris", "<h2>Merke</h2>", "<h2>Tom</h2>",
		`<td role="cell" class="yarn-name">Garn &lt;b&gt;</td><td role="cell" class="yarn-detail">rød</td><td role="cell" class="yarn-amount">50 g</td><td role="cell" class="yarn-price">99,-</td>`)
	names, rows = b.yarnRows()
	if !slices.Equal(names, []string{"Merke", "Tom"}) || len(rows) != 1 {
		t.Fatal(names, rows)
	}

	token = b.login()
	form.Set("_csrf", token)
	short, headless := url.Values{}, url.Values{}
	for key, values := range form {
		short[key], headless[key] = values, slices.Clone(values)
	}
	short["price"] = form["price"][:2]
	headless["heading"][0] = "0"
	for _, partial := range []url.Values{short, headless, {"_csrf": {token}, "note": {"x"}}} {
		if strings.Contains(b.request("POST", admin, partial, 400).Body.String(), "<textarea") {
			t.Fatal("editor shown for a partial list")
		}
	}
	y = priceList{Categories: slices.Repeat([]priceCategory{{Name: "x"}}, maxPriceRows+1)}
	b.request("POST", admin, yarnForm(token, y), 400)

	// An emptied list can still be edited.
	b.request("POST", admin, yarnForm(token, priceList{Categories: []priceCategory{{}}}), 303)
	if n := strings.Count(b.get(public), `<textarea name="name"`); n != 2 { // One row and the template.
		t.Fatal(n)
	}
}

func TestSheepskinPriceList(t *testing.T) {
	b := fresh(t)
	const public, admin = "/side/prisliste-saueskinn", "/admin/prisliste-saueskinn"
	const equipment, equipmentAdmin = "/side/prisliste-skinnfellutstyr", "/admin/prisliste-skinnfellutstyr"
	body := b.get(public)
	contains(t, body, `href="/yarn-print.css" media="print"`, `class="yarn-print-columns yarn-print-columns--single"`,
		"Prisliste saueskinn – Go' og varm", "Høst 26 · Klipping av saueskinn + 150,-",
		"<h2>Pelssau</h2>", "1850,-", "Norske babyskinn", "Spalt til såler")
	if strings.Contains(body, "<textarea") || strings.Contains(body, "Buntmakerkniv m/ blad") || strings.Count(body, "yarn-table--read") != 7 {
		t.Fatal("unexpected public price list")
	}
	contains(t, b.get("/products/skinnfeller"), `href="/side/prisliste-skinnfellutstyr">Prisliste skinnfellutstyr</a>`)
	equipmentBody := b.get(equipment)
	contains(t, equipmentBody, `href="/yarn-print.css" media="print"`, `class="yarn-print-columns yarn-print-columns--single"`,
		"Prisliste skinnfellutstyr – Go' og varm", "Høst 26", "Buntmakerkniv m/ blad", "495,-")
	if strings.Contains(equipmentBody, "Pelssau") || strings.Count(equipmentBody, "yarn-print-table") != 1 {
		t.Fatal("expected a single equipment print table")
	}

	b.request("POST", admin, url.Values{}, 403)
	b.request("POST", equipmentAdmin, url.Values{}, 403)
	token := b.login()
	contains(t, b.get(public), `action="/admin/prisliste-saueskinn"`, `data-yarn="add-category"`)
	contains(t, b.get(equipment), `action="/admin/prisliste-skinnfellutstyr"`, `data-yarn="add-category"`)
	list, err := loadPriceList(t.Context(), b.app.db, "prisliste-saueskinn")
	if err != nil {
		t.Fatal(err)
	}
	list.Categories[0].Items[0].Price = "1900,-"
	form := yarnForm(token, list)
	form.Set("note", strings.Repeat("x", 301))
	contains(t, b.request("POST", admin, form, 400).Body.String(), "ikke lagret", "1900,-", `action="/admin/prisliste-saueskinn"`)
	form.Set("note", list.Note)
	if to := b.request("POST", admin, form, 303).Header().Get("Location"); to != public {
		t.Fatal(to)
	}
	if strings.Contains(b.get("/side/garn"), "✓ Lagret") {
		t.Fatal("sheepskin save message shown on Garn")
	}
	contains(t, b.get(public), "✓ Lagret")

	tools, err := loadPriceList(t.Context(), b.app.db, "prisliste-skinnfellutstyr")
	if err != nil {
		t.Fatal(err)
	}
	tools.Note = "Oppdatert utstyrsliste"
	if to := b.request("POST", equipmentAdmin, yarnForm(token, tools), 303).Header().Get("Location"); to != equipment {
		t.Fatal(to)
	}
	b.cookie = nil
	contains(t, b.get(equipment), "Oppdatert utstyrsliste", "Buntmakerkniv m/ blad")
	contains(t, b.get(public), "1900,-", "Høst 26 · Klipping av saueskinn + 150,-")
	contains(t, b.get("/side/garn"), "Pris pr. 15.05.2024", "<h2>Askeladden</h2>")
}

func TestFeltingWoolPriceList(t *testing.T) {
	b := fresh(t)
	const slug = "prisliste-ull-til-toving"
	const public, admin = "/side/" + slug, "/admin/" + slug
	contains(t, b.get(public),
		`href="/yarn-print.css" media="print"`, `class="yarn-print-columns yarn-print-columns--single"`,
		"Ull og silke til toving og spinning", "Kardet C1", "63,-", "160cm Glorex", "369,-", "Kardebånd til lafting")
	b.request("POST", admin, url.Values{}, 403)
	token := b.login()
	contains(t, b.get(public), `action="/admin/prisliste-ull-til-toving"`)

	list, err := loadPriceList(t.Context(), b.app.db, slug)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Categories) != 1 || len(list.Categories[0].Items) != 32 {
		t.Fatal("expected all 32 source rows")
	}
	items := list.Categories[0].Items
	if items[27].Name != "Dukketrikot" || items[28].Name != "Dukketrikot" {
		t.Fatal("expected the source's ditto marks to expand to Dukketrikot")
	}
	items[0].Price = "65,-"
	if to := b.request("POST", admin, yarnForm(token, list), 303).Header().Get("Location"); to != public {
		t.Fatal(to)
	}
	b.cookie = nil
	contains(t, b.get(public), `<span class="yarn-price">65,-</span>`)
}
