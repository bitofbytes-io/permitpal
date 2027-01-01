# PermitPal

PermitPal is a self-hosted Go dashboard for tracking progress toward the North Carolina Level 2 road test. Each driver has a separate login and tracker for the Level 1 to Level 2 requirement of 60 total driving hours, including 10 night hours. It supports an ephemeral in-memory preview and persistent PostgreSQL deployments.

## Dashboard

**Today** follows US 64 from Murphy to Manteo. The car and four highway shields track credited hours. The sign lists the next towns and how much driving remains. Each credited night hour lights one street lamp, up to ten. The route stops at 60 hours and the odometer keeps counting.

Start with the preset daytime hour. Use + and − for half-hour steps or select a time to enter exact minutes. **Set time** changes the draft. The route and bars preview the credit available this week. **Add** records the drive. A successful save clears the entry. A failed save keeps the draft. Save outstanding edits to totals and dates first. An adjusted quick entry survives that save.

**Hours** shows the ready estimate, weekly credit, recorded milestones and last entry. Use the totals and dates form for corrections. The account menu links to that form and includes logout.

**Skills** suggests up to three skills to practice. Open a row to save a rating, date and notes. Several rows can stay open together. **Recently mastered** lists Good ratings in sign-off order.

**Road test** counts down to the appointment and flags dates that may be too early. Check the permit hold, other requirements and links to outstanding hours and skills here.

With JavaScript disabled, type drive amounts in the text fields and use the expanded checklist. Reduced motion applies changes immediately. The page uses pre-rendered landscapes and works without WebGL.

Quick entry (`/save/drive`) and the totals editor (`/save/profile`) submit the starting totals and the length of the hour journal. The store checks both under the same lock as the update. A validation retry keeps the original starting values. If a drive or correction has been saved in the meantime, reload to review it before saving. A quick add preserves the saved dates. If an older profile has more night than total hours, use the totals editor to correct it first. The original opening balance stays in the journal.

## Recorded hours and weekly credit

Ready estimates use the observed pace of cumulative total and night hours since the permit issue date and apply a 9-month permit-hold floor. Both recorded totals accept up to 1,000 hours in H:MM or decimal hours with one decimal place. Night hours count toward the total. The credited requirements stay 60 total and 10 night. Each changed save journals a cumulative snapshot with its server entry timestamp and `APP_TIMEZONE` calendar date. Positive increments count in that recorded Monday–Sunday ISO week, capped at 10 total hours; night hours count within that shared limit and are selected first. The projection applies the same cap to future weeks and names the weekly cap when it delays the date. These are **entry dates, not actual drive dates**; this is an estimate, not verification of an official driving log.

Migration 009 preserves all existing values and dates. Each stored tenth of an hour equals six minutes. Two new columns hold the extra zero to five minutes for total and night time on each profile and journal entry. Migration 010 updates the triggers for saves from the previous release. Neither migration rewrites existing totals or journal entries.

During a rolling deployment the previous release displays whole tenths. Both the profile and journal carry the hidden minutes through saves. When an older correction would push night above total, the triggers preserve the unchanged field and adjust the other remainder to match. If both fields changed, the total takes precedence. At the 1,000-hour limit the remainder must be zero. To revert the app, roll back the binary and keep migrations 009 and 010 in place. Migration 009 refuses to drop recorded minutes, even if only a historical entry needs them.

Repeated unchanged submissions and permit-date-only changes create no hour entry. Corrections reverse the newest matching day/night hours first, then undated opening hours; moving daytime hours to night records the new night classification on the save date. Previously saved totals remain an explicitly undated, unverified opening balance without invented historical weeks. Writes by an older binary during rollout are likewise reconciled as undated changes. Migration 007 adds this journal while preserving cumulative profile totals. Reverting the binary retains current totals, but rolling back migration 007 discards entry-date history while retaining cumulative totals and their expanded input bounds. An older binary still enforces its old 60/10 input limits; do not reduce recorded totals to satisfy them.

## Road-test appointment

In the full editor, both hour fields are required. Enter `0` to reset a total. Leaving a date blank clears it, while an older form that omits the field preserves the saved date. Editing a form while its save is queued cancels that save. Click Save again to submit the edit. If htmx fails to load, forms still submit by POST. Validation errors keep the draft editable. Successful saves return to the dashboard. Reload the dashboard if you switch accounts in another tab.

The full editor and skill forms use `/save/profile` and `/save/requirements/{key}` with or without JavaScript. Both routes check that the same driver is still signed in. The new server rejects totals submissions from pre-upgrade tabs that lack starting values, including on the older `/profile` route. Reload those tabs before saving. The previous release lacks this totals check, so wait for the rollout to finish before editing totals in multiple tabs.

The progress form takes an optional road-test appointment date. The dashboard's "What's left" panel counts down to it and warns when the date is before the permit hold ends, or when the 60 total or 10 night credited hours will not be reached by then at the observed pace, including the weekly cap. Without a permit issue date the warnings cannot be checked, so the panel asks for one. A date that has passed shows "Date has passed" without warnings. Leaving the field empty clears the appointment. The warnings are estimates, not a check against the DMV. Migration 008 adds the nullable `app_profile.road_test_date` column. The previous release keeps working on the migrated schema, and rolling the migration back discards saved appointments. No new configuration is needed.

## Requirements

- Docker 24+
- PostgreSQL 15+ for persistent deployments
- Apache `htpasswd` for generating bcrypt users entries
- Goose for database migrations

## Build the image

```bash
docker build -t permitpal:local .
```

## Configure the application

Create separate bcrypt credentials. These commands prompt for each password:

```bash
umask 077
mkdir -p "$HOME/.config/permitpal"
htpasswd -cB -C 12 "$HOME/.config/permitpal/permitpal_users" caleb
htpasswd -B -C 12 "$HOME/.config/permitpal/permitpal_users" aiden
openssl rand -base64 48
```

Use `-c` only for the first account because it replaces the file. Keep the users file private and outside Git. A new username gets a fresh tracker on first login, with zero hours, no permit date, and the 17 road-test skills. Caleb's migrated tracker retains his original 13 skills and history. The town reuses related maneuvers for older skills while keeping each original label, edit link and saved rating. Migration 001 also seeds that tracker into a new database; migration 006 removes it again when the same goose run created the database and nobody has saved to it, so a new install starts with no drivers.

Mount `permitpal_users` at `/run/secrets/permitpal_users`. With Docker Swarm, create an external secret using `docker secret create permitpal_users "$HOME/.config/permitpal/permitpal_users"` and mount it on every PermitPal replica. Swarm distributes the secret to the hosts running those replicas. Restart or redeploy after credential changes. The application reads credentials at startup; a removed account's cookie is rejected by the updated replicas. Session cookies last 30 days. Logging out signs that driver out on every device, because it advances a per-driver session generation that every cookie must match; cookies issued before generations existed count as generation 0 and stay valid until the driver's next logout. Replicas of a release from before session generations do not check them, so during that rolling update a logout takes full effect once every replica runs the new release.

Create an untracked `permitpal.env` file:

```dotenv
APP_ENV=production
DATA_STORE=postgres
DATABASE_URL=postgres://permitpal:change-me@db:5432/permitpal?sslmode=disable
PERMITPAL_USERS_FILE=/run/secrets/permitpal_users
SESSION_SECRET=replace-with-a-32-character-or-longer-session-secret
PORT=4600
SECURE_COOKIES=true
```

Accounts come only from `PERMITPAL_USERS` or the users file. An explicitly empty `*_FILE` setting disables the default file fallback; an unset setting allows the optional default file to load. Keep secure cookies enabled behind HTTPS. For local HTTP development, use `APP_ENV=development` and `SECURE_COOKIES=false`.

| Setting | Required | Purpose |
| --- | --- | --- |
| `APP_ENV` | No | `development` or `production`; any other value stops startup. Docker defaults to `production`; local runs default to `development` |
| `DATA_STORE` | No | Docker defaults to `postgres`; development defaults to `memory` |
| `DATABASE_URL` | With Postgres | PostgreSQL connection string |
| `PERMITPAL_USERS` / `PERMITPAL_USERS_FILE` | Yes | Newline-separated `username:bcrypthash` entries; the optional default file is `/run/secrets/permitpal_users` |
| `SESSION_SECRET` | Yes | Session-signing secret of at least 32 characters |
| `SESSION_COOKIE` | No | Cookie name; defaults to `permitpal_session` |
| `SECURE_COOKIES` | No | Defaults to `true` in production and `false` in development |
| `PORT` | No | HTTP port; defaults to `4600` |
| `LOG_LEVEL` | No | Application log level; defaults to `info` |
| `APP_TIMEZONE` | No | IANA time zone that decides "today" for rating dates and pace estimates; defaults to `America/New_York`. Time zone data is built into the binary |
| `METRICS_ADDR` | No | Listen address of the internal Prometheus `/metrics` listener; defaults to `:9464`. `off` disables it |
| `TRUSTED_PROXY_CIDRS` | Behind a reverse proxy | Comma-separated CIDRs or IPs whose `X-Forwarded-For` header is trusted; defaults to empty, which ignores forwarded headers and disables the per-IP login limit |

Failed logins are limited to 20 per username and, when the real client IP is known, 20 per client IP in a 15-minute window; further attempts get HTTP 429 with `Retry-After` until the window ends, and a successful login clears that username's failures. Counters are in memory per replica and reset on restart. The per-IP limit applies only when `TRUSTED_PROXY_CIDRS` is set: a peer outside those CIDRs is a direct client keyed by its TCP address, and a peer inside them is keyed by the rightmost `X-Forwarded-For` address that is not a trusted proxy. With `TRUSTED_PROXY_CIDRS` empty, or when a trusted proxy sends no usable `X-Forwarded-For`, only the username limit applies. The username limit lets anyone lock a known username out for 15 minutes. A username that cannot exist under the rule below fails without a password check and counts only toward the per-IP limit. The limiter tracks at most 10,000 keys and evicts the oldest window beyond that. Behind Traefik on a Docker Swarm overlay network, set `TRUSTED_PROXY_CIDRS` to that network's subnet, for example the output of `docker network inspect proxy --format '{{range .IPAM.Config}}{{.Subnet}} {{end}}'`.

Usernames must match `^[a-z0-9][a-z0-9_-]{0,31}$`; login trims whitespace and ignores username case. Duplicate usernames are rejected. Bcrypt hashes with `$2a$`, `$2b$`, or `$2y$` prefixes are accepted. The database URL, users list, and session secret support corresponding `*_FILE` variables. Explicit file paths must exist; a missing implicit default users file is allowed.

## Milestone badges

The progress panel shows a badge at 10, 30, 45 and 60 total hours and when night hours reach 10, each dated by the hour entry that crossed the line. Badges follow the recorded cumulative totals in Hours, before the weekly credit cap. A correction that drops the totals back below a line removes that badge, and the save that crosses it again gives it the new date. Hours that were already saved before entry dates existed show "Before dates were recorded" instead of a date. Like all entry dates, these are save dates, not actual drive dates.

With htmx loaded, the save that crosses a milestone also shows a one-time banner. It is part of that save's response only and is not stored, so reloading the page or making another save clears it. Badges are computed from the existing hour journal: there is no migration and no configuration.

## Dusk palette

`static/road.css` loads after `static/styles.css` and sets the dusk palette on `.road` and `.login-page`. The dashboard, sign-in and save-error pages use dark controls regardless of the system colour scheme. The manifest matches the page background (`#070b14`).

Landscape and terrain WebPs in `static/road/v1/` are immutable for one year. Publish new art under a new version directory and deploy it before changing any URLs. The render scripts and scene coordinates are in `design/on-the-road/`. A phone loads the phone frame and a laptop selects a 1× or 2× frame. Partial lamps blend two frames. Within two hours of a change, the next landscape can preload while idle.

## Install to the home screen

The sign-in page and browser tab share the road mark in `static/icons/favicon.svg`. After editing it, run `node test-support/browser/render-icons.cjs` with the browser test dependencies installed to refresh the multi-size ICO, PNG logo and home-screen icons. The Safari pinned tab uses a separate hand-drawn SVG. Icon URLs use `?v=4`. An existing home-screen shortcut may need to be added again to show the new mark.

Every page links a web app manifest (`static/site.webmanifest`), a theme color, and an `apple-touch-icon`, so Chrome offers to install PermitPal and iOS Safari uses the icon for "Add to Home Screen". The manifest and its 192, 512, and maskable 512 icons (`static/icons/`) are static files served by the existing `/static/` handler with no login, because browsers fetch the manifest without credentials. The `.webmanifest` extension is registered as `application/manifest+json` in the binary. No configuration is needed. Installation needs HTTPS, which production already uses; `http://localhost` also qualifies in development.

## Database and migrations

```bash
docker network create permitpal

docker run -d --name db --network permitpal \
  -e POSTGRES_DB=permitpal \
  -e POSTGRES_USER=permitpal \
  -e POSTGRES_PASSWORD=change-me \
  -p 5432:5432 \
  -v permitpal-postgres:/var/lib/postgresql/data \
  postgres:17

until docker exec db pg_isready -U permitpal -d permitpal >/dev/null 2>&1; do sleep 1; done
```

With `DATA_STORE=postgres`, PermitPal applies the migrations embedded in the binary (`migrations/*.sql`) at startup, after connecting and before it listens, so a deploy needs no manual migration step. Goose takes a Postgres advisory lock for the run: with several replicas, one migrates and the others wait, then find nothing pending. Database startup shares one 30-second deadline, matching the 30-second healthcheck start period. It covers connecting (at most 10 seconds), applying migrations (at most 20 seconds). Goose retries a contended lock once a second for about 15 seconds. Releasing the migration lock is cleanup with its own separate 5-second allowance, so a failed startup can exit up to 5 seconds after that deadline; normally it takes milliseconds. A migration that fails or runs out of time exits PermitPal with a non-zero status, so the new task never becomes healthy and Swarm rolls the update back. SIGTERM during the wait also exits non-zero. Startup logs each `migration applied` and the final version. No configuration is needed.

CI deploys new images automatically on pushes to `main`, and Swarm starts new replicas before stopping old ones. The previous release therefore keeps running on the migrated schema for a while, so every migration must stay backward compatible with it: add columns, tables and constraints that old code never violates, and do not drop or rename anything the previous release uses. Migrations 004 to 008 are additive in this sense, and 006 only removes the unused seed.

The goose CLI still works and shares the same `goose_db_version` table, so a migration applied by hand first (for example `make migrate`) is simply skipped at startup. The startup advisory lock serializes app replicas only; the goose CLI does not take it, so do not run `make migrate` while an app instance is starting against the same database. To run migrations without starting PermitPal against a local database:

```bash
go install github.com/pressly/goose/v3/cmd/goose@latest
export DATABASE_URL='postgres://permitpal:change-me@localhost:5432/permitpal?sslmode=disable'
make migrate
```

## Run with Docker

```bash
docker run --rm --name permitpal --network permitpal \
  --env-file permitpal.env \
  --mount type=bind,src="$HOME/.config/permitpal/permitpal_users",dst=/run/secrets/permitpal_users,readonly \
  -p 4600:4600 \
  permitpal:local
```

Open <http://localhost:4600>. Two unauthenticated probes report status:

- `/health` returns `200 ok` whenever the process is up. It checks nothing else.
- `/ready` pings the database with a 2-second timeout. It returns `200 {"status":"ok","db":"ok"}`, or `503 {"status":"degraded","db":"error"}` when the database does not answer; the cause goes to the log, not the response. With `DATA_STORE=memory` it always reports ok.

`METRICS_ADDR` is trimmed and `off` is case-insensitive. Other values must be `host:port` with a numeric port from 0 to 65535 (IPv6 addresses need brackets). A malformed `host:port` or bad port stops startup; the host itself is not validated, so an unusable host is logged when the listener fails to bind and the app keeps serving without metrics. Keep the metrics port private and never publish it through Docker or the public proxy.

Prometheus metrics are served at `GET /metrics` on a separate internal listener, `METRICS_ADDR` (default `:9464`), and never on the public port, where `/metrics` returns 404. The Dockerfile does not publish that port, so only peers on the container's network, such as a Prometheus job scraping over the Swarm overlay, can reach it. If the address cannot be bound, PermitPal logs the error and keeps serving without metrics; `METRICS_ADDR=off` turns the listener off. The metrics are:

- `http_requests_total` and `http_request_duration_seconds`, labelled by `method`, chi route pattern (`route`, such as `/requirements/{key}`; requests that match no route, or that a middleware refuses before routing, use `unmatched`) and status `code`. `/health`, `/ready` and `/metrics` are not counted.
- `pgxpool_*` connection pool statistics, such as `pgxpool_acquired_conns`, `pgxpool_idle_conns`, `pgxpool_total_conns`, `pgxpool_max_conns` and `pgxpool_empty_acquire_wait_seconds_total`, with `DATA_STORE=postgres`.
- `permitpal_login_failures_total{reason}`, where `reason` is `invalid_request`, `rate_limited`, `invalid_username` or `invalid_password`.
- The Go runtime (`go_*`) and process (`process_*`) collectors.

For a disposable preview, clear the production database secret path and pass a users line:

```bash
docker run --rm -p 4600:4600 \
  -e APP_ENV=development \
  -e DATA_STORE=memory \
  -e DATABASE_URL_FILE= \
  -e PERMITPAL_USERS="$(htpasswd -nB driver)" \
  -e SESSION_SECRET=replace-with-a-32-character-or-longer-secret \
  permitpal:local
```

Postgres and migrations are not needed in this mode. `htpasswd` prompts for the preview password. Log in as `driver` with that password; all preview data disappears on restart.

## Development

Git ignores generated `*_templ.go` files. Commit only the `.templ` sources. Docker and `make dev`, `make run-postgres`, `make lint`, `make test` and `make build` generate the Go files automatically. After cloning or changing templates, run `make templ` before invoking Go directly (for example, `go test ./...` or `go mod tidy`).

```bash
cp local.mk.example local.mk
make dev
make test
```

Use `make run-postgres` for a persistent local run and the `make migrate*` targets for database maintenance.

## Verification

```bash
make check-js
make lint
PERMITPAL_TEST_DATABASE_URL='postgres://user:password@localhost/permitpal_test?sslmode=disable' make test
make build
```

`make test` runs the whole suite once with the race detector, so it needs cgo and a C compiler. Set `PERMITPAL_TEST_DATABASE_URL` to a disposable database, as a `postgres://` or `postgresql://` URL, to include the Postgres tests; without it they are skipped.

`make lint` regenerates templ output and runs golangci-lint (which also reports unformatted Go files through its `gofmt` formatter, without rewriting them) with the checks in `.golangci.yml` (staticcheck, errcheck, gosec, govet, errorlint, bodyclose, ineffassign, unused, gofmt), which is the single `go vet` path in CI. golangci-lint runs through `go run` at the version pinned as `GOLANGCI_LINT_VERSION` in the `Makefile`, so no global installation is needed and Renovate tracks that pin. Suppress a finding only with a `//nolint:gosec // reason` comment that explains why it is safe. Fix formatting in Go source files with `gofmt -w`.

`make check-js` checks every top-level JavaScript file in `static/` with Node. The deferred `dashboard.js` installs the save queue before loading the bundled htmx script. `drive-form.js` handles the steppers, exact minutes and pending edits. `road.js` animates successful saves and previews drafts using the server-rendered route and `data-road`. The previous town scripts, Three.js and older assets remain available during the rollout.

New dashboard tabs send `X-PermitPal-Dashboard: road` on htmx requests. A tab opened before the switch has no header and receives the previous town fragments after a save, so other drafts stay in place. During the switch, an older replica that receives a road request asks the driver to retry before making any change. The header only selects markup. It never identifies a driver or replaces the save guards.

CI runs `save-feedback`, `cumulative-limit`, `instruments`, `minutes`, `road`, `image-budget`, `crossing`, `keyboard` and `fallback` in Chromium against memory and Postgres. Postgres also runs `original-checklist` for the 13-skill tracker. To run all 19 subtests locally with Node 24–26, set `PERMITPAL_TEST_DATABASE_URL` to a disposable database and run the following from the repository root.

```bash
make templ
npm ci --prefix test-support/browser
test-support/browser/node_modules/.bin/playwright install --with-deps chromium
export PERMITPAL_PLAYWRIGHT_MODULE="$PWD/test-support/browser/node_modules/playwright"
: "${PERMITPAL_TEST_DATABASE_URL:?Set a disposable Postgres test database}"
go test -race -count=1 -v ./internal/server -run '^TestDashboardSaveFeedbackInBrowser$'
```

The test uses its own `aiden`/`test-password` fixture and temporary database schema; it needs no production credentials. Leave `PERMITPAL_PLAYWRIGHT_MODULE` unset for ordinary Go test runs to avoid running Chromium twice.

Database tests use isolated temporary schemas to check fresh installation, upgrades with legacy data, compatibility with the previous release, migration locking and recovery after a failed migration. Use only a disposable database for the test URL. For two-account browser checks, set `PERMITPAL_USERS_FILE` and `SESSION_SECRET` in `local.mk`, then run `make dev`. Sign in as each driver, save hours and a rating, and confirm that the other driver's tracker is unchanged.
