# Newsavar

Production-oriented, low-resource news collection, content reproduction, Telegram publishing, and support platform.

## Architecture

- Go modular monolith for deterministic business logic and durable state.
- PostgreSQL for application state and durable publishing queue.
- Dedicated collector adapter per source.
- Content profiles with configurable system/user prompts and styles.
- Source image is mandatory for publishable news.
- Telegram publishing is stateful, retryable, lease-based, and idempotency-aware.
- Hermes Agent is the intelligence/automation plane: Skills, MCP, Cron, Tool Search. Hermes installation and Incus provisioning are external prerequisites and are not part of this repository.
- Public/support/admin web surfaces are part of the application boundary.

## Development principle

No article may enter the final publication path without a validated source image.
Hermes does not own transactional business state; the Go application and PostgreSQL do.


## Current production-safety additions

- Database migrations are tracked in `schema_migrations` and are safe to rerun.
- Source-image publication requires a validated `source_images.validated_at` record.
- External media downloads reject private/loopback/link-local destinations by default to reduce SSRF risk.
- Telegram enqueue is idempotent and reports an explicit conflict when publication prerequisites are not satisfied.
- Local E2E tests can point Telegram requests to a mock with `TELEGRAM_API_BASE_URL`.

## Runtime prerequisites

The application assumes an existing Incus container and an already-installed Hermes Agent. Provisioning Incus or installing Hermes is intentionally excluded from the project scope, but everything needed to deploy the service itself — systemd units, the start wrapper, the tunnel and a fresh-install walkthrough — lives in [`deploy/`](deploy/README.md).

Database migrations are embedded into the Go binary and are applied automatically on startup.

## Development

```bash
cp .env.example .env          # then fill in DATABASE_URL, ADMIN_TOKEN, ...
export PATH=/opt/go1.27/bin:$PATH   # any Go >= 1.24 toolchain works
gofmt -l ./cmd ./internal ./tests   # must print nothing
go vet ./...
go test ./...                       # database-backed tests skip without a DSN
go build -o bin/news-platform ./cmd/server
```

The PostgreSQL suites (`tests/e2e`, `internal/automation`) are opt-in and need a
disposable database:

```bash
export NEWS_PLATFORM_TEST_DATABASE_URL='postgres://news:news@127.0.0.1:5432/newsplatform_test?sslmode=disable'
go test -count=1 -p 1 ./...
```

CI (`.github/workflows/ci.yml`) runs gofmt, vet, `go test -race` against a
PostgreSQL 16 service container, and a build on every push and pull request.

## Section scope

The platform publishes three domains (حوزه), each with its own subcategories:

| domain | slug | subcategories |
|---|---|---|
| کامپیوتر و فناوری | `tech` | `tech-ai`, `tech-hardware`, `tech-software`, `tech-dev`, `tech-devices`, `tech-security` |
| سلامت و سبک زندگی | `health` | `health-nutrition`, `health-food-safety`, `health-cooking`, `health-fitness`, `health-medical`, `health-lifestyle` |
| ابزارها و اکوسیستم‌های شغلی | `work` | `work-discovery`, `work-packages`, `work-management`, `work-automation`, `work-os`, `work-design`, `work-trends` |

Migration 022 installs this tree; `TREE` in `internal/webui/web/static/site.js` mirrors it and
must be updated together with any SQL change. Every article page and every
Telegram post ends with the source name and the subcategory it belongs to.

## Source registry

Migration 023 installs the v2 specialist directory: **227 sources** across the
19 subcategories. A source is stored for every directory entry but only
**enabled** when a live RSS/Atom feed was verified (59 sources at the time of
the reset). Feeds are discovered from the site's own
`<link rel="alternate" type="application/rss+xml">` tag or from the endpoint
recorded in the registry — never guessed — and accepted only when the body
parses as RSS/Atom with at least one item. Sources without a verified feed stay
`enabled=false` with `config->>'collector'` unset, so the scheduler never polls
an unproven endpoint.

To enable a source later: confirm the feed, then
`UPDATE sources SET enabled=true, config = config || '{"feed_url":"...","collector":"rss"}' WHERE slug='...'`
and insert a `collector_schedules` row (or let the next migration do it).

## Admin API

Every mutating `/api/v1` route (collector runs, content generate/approve,
publish enqueue, admin delete/toggle/retry) requires the shared token from
`ADMIN_TOKEN`, sent as `X-Admin-Token: <token>` or `Authorization: Bearer <token>`.
The guard **fails closed**: with `ADMIN_TOKEN` unset every write returns 503.
Public reads and the contact-form ticket endpoint stay anonymous. The admin UI
(`/admin`) asks for the token once and stores it in `localStorage`.

## Telegram transport

Telegram is unreachable directly from the deployment network, so all Telegram
traffic is routed through a SOCKS5 proxy configured with `TELEGRAM_PROXY_URL`
(default `socks5://10.39.99.1:9150`, the host Tor with a Snowflake bridge).
RSS, media and AI-provider traffic stay on the direct path. The Telegram client
timeout is 90s to tolerate the proxy's throughput.

## Retention & maintenance

Under unattended running the pipeline keeps collecting; the retention pruner
(`internal/retention`) caps stored articles per source and deletes their
outputs, jobs, images, media files on disk, and aged run/attempt history.
Configure via `.env`:

```
RETENTION_MAX_ARTICLES_PER_SOURCE=300   # newest-N cap per source; 0 = off
RETENTION_RUNS_AGE=744h                 # collector_runs history window (0 = keep all)
RETENTION_ATTEMPTS_AGE=744h             # publish_attempts history window (0 = keep all)
RETENTION_INTERVAL=1h                   # prune cadence
```

## E2E verification

The PostgreSQL E2E harness is opt-in and must point at a disposable database:

```bash
export NEWS_PLATFORM_TEST_DATABASE_URL='postgres://...'
make e2e            # go test -race -p 1 ./...  (needs the DSN above)
```

The harness uses mock HTTP servers for the source feed, source image, AI provider, and Telegram API. It does not contact real external providers.
