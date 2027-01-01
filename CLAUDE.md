# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

The Go backend for derekgarnett.com — a Fiber (`gofiber/fiber/v2`) server rendering `templ` components server-side, sprinkled with HTMX on the frontend and hand-written CSS (no Tailwind, no build step) for styling. It serves a personal landing page, a `/tech` page for recruiters, an unlinked `/accessibility` page for the accessibility-check outreach (noindex, no price; the test in `controllers/landing_test.go` keeps it unlinked from `/` and `/tech`), an `/apps` page (ledger, pipeline, desk and the application tracker, each with a screenshot of made-up data and a link to its `/request-access` page; linked from `/tech`), a contact form (emails via Mailgun), and an email reply-relay (see below) that lets `*@derekgarnett.com` aliases forward to a personal inbox and reply back out without exposing it.

## Commands

Development (hot reload, requires [air](https://github.com/air-verse/air)):
```
air
```
This runs `templ generate && go build -o ./tmp/main .` on every change to `.go`/`.templ` files (see `.air.toml`).

Manual build/run:
```
templ generate    # regenerate *_templ.go from *.templ files — required after editing any .templ file
go build -o ./tmp/main .
./tmp/main
```

Tests: `go test ./...` (controller tests only). There is no linter config or CI in this repo.

Docker:
```
docker compose up --build
```
Uses `network_mode: host` so the container's Postgres connection (`DB_HOST=localhost` in `.env`) and nginx reverse proxy keep working unchanged from the pre-Docker systemd setup. `.env` is loaded via `env_file` in `docker-compose.yml`; `godotenv.Load()` in `utils/config.go` tolerates a missing `.env` file (expected inside the container) but fatals on any other load error.

## Deployment

Production runs on the home server reachable via the SSH alias `debian` (host `r-debian`), deployed from `~/sites/derekgarnett.com` there via Docker Compose behind an nginx reverse proxy; a thin systemd unit (`ExecStart=docker compose up -d`) keeps it running across reboots. Standard sequence for a real (non-trivial) change:

1. Commit, push.
2. Wait for the user's explicit go-ahead ("merge and deploy" or equivalent) — never deploy on your own judgment just because the build succeeds. CI (`.github/workflows/test.yml`) runs on every push, and a green run is not a go-ahead.
3. `ssh debian "cd ~/sites/derekgarnett.com && git pull --ff-only && docker compose build && docker compose up -d"`.
4. Check `docker compose logs` for a clean startup, then hit the live site to confirm a real response.

This repo has no feature-branch convention — every commit in its history is direct to `main` (confirm with `git log --all --oneline` before assuming otherwise).

## Keeping the docs current

Treat updating `CLAUDE.md` and `docs/` as part of finishing a change that touches them, not a separate follow-up to remember later:
- A new controller, package, or real architectural shift → this file's Architecture section.
- A new reusable playbook (the email reply-relay pattern in `docs/email-reply-relay-playbook.md` is the existing example, and the Docker/systemd deploy pattern above is documented the same way in memory for reuse across this user's other home-server Go sites) → write it as a standalone, project-agnostic writeup under `docs/`, not just a narrative of what happened in this repo — the point is that it's copyable into a different repo later without re-deriving the gotchas.

## Configuration

Environment variables (see `.env`, not committed) are loaded once into a package-level `Config` singleton by `utils.LoadConfig` and read anywhere via `utils.GetConfig()`. Key vars: `PORT`, `ENVIRONMENT` (`development` unlocks `/routes`), `MG_DOMAIN`/`MG_API_KEY`/`MG_WEBHOOK_SIGNING_KEY`/`RECIPIENT_EMAIL` (Mailgun), `DB_HOST`/`DB_PORT`/`DB_NAME`/`DB_USER`/`DB_PASSWORD`.

`MG_WEBHOOK_SIGNING_KEY` is the account's **HTTP webhook signing key** (Mailgun dashboard → Account Settings → API Security) — a distinct secret from `MG_API_KEY`, used only to verify inbound webhook requests (see below). Don't confuse it with `MG_API_KEY`: Mailgun signs webhooks with the former, not the latter, and mailgun-go's own `VerifyWebhookSignature` helper checks against the API key, so it can't be used here — `controllers/mail.go` verifies the HMAC itself.

## Architecture

Request flow: `main.go` → `controllers.InitializeControllers` → per-feature `*Controller` → `handlers` (render templ pages) or inline controller logic (form parsing, DB writes, Mailgun sends).

- **`controllers/`** — one file per feature area (`landing`, `contact`, `utils`). Each defines a `New*Controller(views, api fiber.Router)` that registers both HTML view routes (under `views`, the root group) and JSON/form API routes (under `api`, mounted at `/api`). `controller.go` wires them all together in `registerRoutes` and also exposes `/metrics` (Fiber monitor) and, non-production only, `/routes` (dumps the full route table as JSON).
- **`handlers/`** — thin adapters that call into `templ` components and wrap them via `adaptor.HTTPHandler(templ.Handler(...))` to satisfy Fiber's handler signature. Controllers call handlers to render full pages; handlers take no persistence responsibility themselves.
- **`components/`** — `templ` templates, one subdirectory per feature (`theme`, `landing`, `tech`, `apps`, `accessibility`, `contact`). Each `.templ` file has a generated `*_templ.go` sibling — **never edit the generated file directly**; edit the `.templ` and run `templ generate`. `theme.Styles()` holds the CSS shared by the home page and `/tech` (one typeface, blue and yellow); each page is a standalone document that adds its own rules after it. `components/tech` also keeps the page tests' expectations in `controllers/landing_test.go`. Images live in `static/`, embedded into the binary and served at `/static`.
- **`models/`** — plain structs with `db:"..."` struct tags for `sqlx` scanning, plus view-helper methods called directly from templates.
- **`database/`** — `Connect()` opens the `sqlx` Postgres connection into a package-level `*sqlx.DB` (`database.GetDatabase()`) and immediately calls `Migrate()`, which runs an idempotent `CREATE TABLE IF NOT EXISTS` schema string. There is no migration framework — schema changes are made by editing `database/migrate.go`'s `schema` string directly.
- **`utils/`** — config loading, a `LogFatalError` helper (many call sites `log.Fatal` on error rather than returning it — this is existing style, not something to silently "fix" unless asked), and small map helpers. The contact form (`controllers/contact.go`) and `/api/utils/log` no longer `log.Fatal`: they log, answer with an error status and keep serving. `/api/utils/log` emails a debug message to the owner and needs the `X-Log-Secret` header to match `LOG_SECRET`; with that unset it answers 404 to everyone. The contact form is validated, has a honeypot (`company_url`) and a per-IP limit of 5 per 10 minutes (`clientIP` trusts `X-Real-IP` / `X-Forwarded-For` only from loopback), and has tests in `controllers/contact_test.go`.

The blog and music page were removed in 2026-12. The `blogs` table is still created by `database/migrate.go` and its data is untouched; dropping it is a separate decision. `/music` redirects to `/`. There is no admin or user system.

## Email reply-relay

`controllers/mail.go` (`MailController`) implements a masked-alias relay so `hey@derekgarnett.com` (or any made-up `*@derekgarnett.com` alias) can forward to `RECIPIENT_EMAIL` and be replied to without ever revealing that address to the outside sender. Both directions hit the same public webhook, `POST /api/mail/webhook`:

- **Inbound** (stranger → alias): a Mailgun route forwards the message here. A row is inserted into `email_relays` (alias, external sender, subject, `Message-Id`) and the content is forwarded to `RECIPIENT_EMAIL`, with `Reply-To` rewritten to `relay+<row id>@<MG_DOMAIN>`.
- **Outbound** (reply from the personal inbox): replying lands on that `relay+<id>@` address, which a second Mailgun route also forwards here. The row is looked up by `<id>` and a fresh message is sent out **from the original alias** to the original external address, with `In-Reply-To`/`References` set for threading. Guarded so only mail whose `From` matches `RECIPIENT_EMAIL` can trigger an outbound send — otherwise a leaked `relay+<id>@` address could be used to send mail "from" the domain as us.

Every request is verified against Mailgun's webhook signature (HMAC-SHA256 over `timestamp`+`token`, keyed by `MG_WEBHOOK_SIGNING_KEY` — see above) before anything is trusted or stored.

This depends on one-time Mailgun configuration that lives outside the codebase, not in this repo:
1. **Receiving must be enabled for the domain** (MX records pointed at Mailgun) — separate from whatever's already configured for sending.
2. **One route**, matching every recipient on the domain and forwarding to the webhook:
   - expression: `match_recipient(".*@derekgarnett\.com")`
   - action: `forward("https://derekgarnett.com/api/mail/webhook")`
   - It catches both fresh mail to any alias and replies to `relay+<id>@` addresses — `handleWebhook` tells them apart by the `relay+` recipient prefix, so no second route is needed.

Reuses `MG_DOMAIN`, `MG_API_KEY`, and `RECIPIENT_EMAIL`, plus one new var: `MG_WEBHOOK_SIGNING_KEY` (see above).

## Cold outreach (accessibility pilot)

Opt-out and send tooling for a small cold-email pilot. Plan and results live in the hq repo (`business/a11y-outreach-plan.md`).

- **Table** `outreach_contacts` (in `database/migrate.go`, created at startup like the rest). `token` is the secret in each email's opt-out link. `opted_out` is final.
- **Routes** `GET /optout/:token` (shows a button, changes nothing) and `POST /optout/:token` (opts out; also accepts the one-click `List-Unsubscribe=One-Click` post). Public on purpose, the same answer for any token. GET and POST have separate, generous rate limits so a mail scanner opening every link can't block a real opt-out. `controllers/optout.go`.
- **CLI** `go run ./cmd/outreach import|send|optout|status`. `send` is a dry run unless given `--send`. Rules (cap, opt-out re-check, link and postal address in every email) live in `outreach/`. Needs `OUTREACH_FROM`, `OUTREACH_POSTAL_ADDRESS`, `OUTREACH_BASE_URL`, optional `OUTREACH_DAILY_CAP` and `OUTREACH_GAP_SECONDS`.
- **Tests** `models/outreach_db_test.go` needs `OUTREACH_TEST_DSN` pointing at a throwaway Postgres (it skips otherwise, and empties `outreach_contacts`).

## Free-sample requests (accessibility pilot)

A form on `/accessibility` where a visitor gives a site address and an email to get a free sample review. Phase 0 of the plan in the hq repo (`business/a11y-checker-design.md`): the site never fetches or scans anything; I run the check by hand.

- **Route** `POST /api/accessibility/sample` (`controllers/sample.go`), public on purpose. Honeypot `company_url`, a per-IP limit of 3 per 10 minutes, no login and no owner data. `models.ParseSiteHost` reduces what was typed to a bare public domain name (no IPs, single names, reserved suffixes, logins or spaces), and the email must be a plain address.
- **Table** `sample_requests` (`database.SampleRequestSchema`, created at startup). One row per email and host (`UNIQUE (email, host)`, so repeats change nothing). `status` is moved by hand: `new`, `sent`, `closed`. Read new ones with `SELECT * FROM sample_requests WHERE status = 'new';`.
- **Notice** an email to `RECIPIENT_EMAIL` for each new row, sent in the background, with a fixed subject (visitor text only in the body). If it fails the row is still saved and the visitor still sees success.
- **Follow-up** a requester who is not already an `outreach_contacts` row needs one (with its opt-out link) before I email them the sample. If that row is `opted_out`, send nothing: anyone can type someone else's email into the form.
- **Limits** 3 per 10 minutes per visitor (IPv6 counted per /64), and 50 requests a day in total (in memory, so a restart resets it). Emails are plain ASCII only; paste them quoted into any command anyway.
- **Tests** `controllers/sample_test.go`, `models/sample_request_test.go` (the DB test needs `OUTREACH_TEST_DSN`, like the outreach ones).

