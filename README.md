# Go' og varm

Server-rendered farm shop and course calendar. One Go binary embeds the HTML
(`html/template`), CSS, browser JavaScript, images, migrations and seed data.
`net/http` serves the site on loopback. SQLite runs in process.

## Local development

```sh
mise install
mise run test
mise run dev                 # http://127.0.0.1:3000
```

`mise run dev` uses `dev-admin-password` unless `ADMIN_PASSWORD_HASH` is set.
Only use this task locally. To override the password in Bash or zsh:

```bash
mise run build
printf 'Admin password: '; read -rs password; echo
ADMIN_PASSWORD_HASH=$(printf '%s' "$password" | dist/googvarm -hash-password)
unset password
export ADMIN_PASSWORD_HASH
mise run dev
```

Use at least 12 characters and at most 72 UTF-8 bytes. `mise run dev` rebuilds
on startup and disables Secure cookies for local HTTP. Restart after edits,
including changes to embedded assets. `mise run start` runs an existing build.
Outside the dev task, login requires `ADMIN_PASSWORD_HASH`.

## SQLite data

A new database is seeded from `db/seed.json` once. If `db/googvarm.db`
exists and `db/googvarm-go.db` does not, `mise run dev` imports the former
instead. Setting `DB_PATH` disables automatic import in development.

For a manual import, stop the source app and run this before first startup:

```sh
mise run build
dist/googvarm -import db/googvarm.db -db db/googvarm-go.db
```

The importer reads the source without modifying it and requires a new
destination. It preserves IDs and the order of course sessions and contacts.
Admin sessions and login attempts are not transferred.

## Development workflow

- `mise run build` → `dist/googvarm`. Go 1.27, no CGO required.
- `mise run test` → Go HTTP handler and persistence tests using isolated
  temporary SQLite files. `go test -race ./...` also checks for Go data races.
- `mise run check` → formatting, golangci-lint, staticcheck and govulncheck. Run
  one with e.g. `mise run check:fmt`.
- Add forward migrations as `db/migrations/000002_description.up.sql`, etc.
  `golang-migrate` applies them on startup and tracks `go_migrations`. Don't
  edit deployed migrations or wrap them in explicit transactions.
- Edit `db/queries.sql`, then run `mise run generate` and commit generated
  `internal/store/` alongside the SQL. `sqlc` is not needed to run the site.
- `web.go` contains routes, navigation and templates' view data; `auth.go`
  handles SCS sessions, CSRF and login. `courses.go` validates ordinary form
  fields with go-playground/validator and saves the related rows together.
  `products.go` does the same for products; `images.go` turns uploads (JPEG,
  PNG or WebP, max 20 MB) into a full-size and a thumbnail JPEG, stored in the
  `product_images` table and so included in database backups. `db/images/`
  holds the original images; startup copies any a product still refers to by
  plain filename into that table.
  `yarn.go` handles the Garn page, where the admin edits the whole price list
  in place and saves it in one go.
  `database.go` handles migration and initial data. `public/site.js` enhances
  native dialogs and adds or removes form rows.

## Production

See [the NixOS module](nix/README.md) for HTTPS, deployment and upgrades.
`GET /healthz` and `HEAD /healthz` check app and DB readiness.

| Environment variable | Default | Meaning |
|---|---|---|
| `DB_PATH` | `db/googvarm-go.db` | SQLite file; parent directory must exist |
| `PORT` | `3000` | HTTP port on `127.0.0.1` |
| `TZ` | `Europe/Oslo` | Course calendar timezone |
| `ADMIN_PASSWORD_HASH` | unset | bcrypt hash; unset disables login |
| `SESSION_TTL_DAYS` | `14` | Session lifetime, 1–365 days |
| `COOKIE_SECURE` | `1` | Secure, `__Host-` prefixed cookie; `0` for local HTTP |
| `TRUST_PROXY` | `0` | Set `1` only behind a local proxy which sets `X-Forwarded-For` |
