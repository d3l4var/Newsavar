<div align="center">
  <img src="docs/assets/banner.svg" alt="Newsavar" width="100%">
</div>

# Newsavar

**An unattended Persian-language news platform.** It collects RSS feeds, rewrites each
story with an LLM in a fixed editorial voice, publishes to Telegram on a schedule, and
serves the same stories as a public website — from one Go binary and one PostgreSQL
database.

[![CI](https://github.com/d3l4var/Newsavar/actions/workflows/ci.yml/badge.svg)](https://github.com/d3l4var/Newsavar/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16-4169E1?logo=postgresql&logoColor=white)](deploy/README.md)
[![License](https://img.shields.io/badge/license-MIT-B08A52)](LICENSE)

---

## Why it exists

Most "AI news bot" projects are a script that calls a model and posts the result. This one
is built around the parts that decide whether it survives a month of unattended running:
a durable queue, retries that distinguish transient from permanent failures, a mandatory
source image, and a health surface that can tell a dead outbound path from an idle pipeline.

The rules the pipeline enforces:

- **No article without a validated source image.** The image is downloaded, SSRF-checked,
  normalized to Telegram's limits, and stored before the article is eligible.
- **Every publication is a state machine, not a `POST`.** Jobs carry leases, attempts and
  idempotency keys; a crash mid-send is recovered, not duplicated.
- **A failing source never breaks the others.** One dead feed is skipped and retried on its
  own schedule.
- **The model writes; it does not decide.** Prompts live in the database, the pipeline owns
  the state.

## Pipeline

```mermaid
flowchart LR
    A[RSS / Atom feeds] --> B[Collector<br/>per-source adapter]
    B --> C[Dedupe<br/>content hash]
    C --> D[Source image<br/>validate · normalize]
    D --> E[LLM rewrite<br/>editorial profile]
    E --> F[(content_outputs<br/>approved stock)]
    F --> G[Publish queue<br/>lease · retry · idempotent]
    G --> H[Telegram]
    F --> I[Public site<br/>/feed.xml · /sitemap.xml]
    J[Retention<br/>hourly] -.-> C
    J -.-> D
```

Three editorial domains (فناوری, سلامت, کار), nineteen subcategories, 227 sources in the
registry — 59 of them enabled, each only after its feed was verified live.

## Features

**Collection**
- Per-source RSS/Atom adapters, discovered feeds (never guessed), per-source schedules
- Charset-aware parsing (ISO-8859-1 / windows-1252 feeds included)
- Content-hash dedupe; SSRF guard on every outbound fetch
- Bounded parallel item processing — a feed with twenty images is not a seven-minute run

**Content**
- Profiles in the database (prompt, model, temperature) — the voice is data, not code
- Reasoning-model aware: truncation is detected and retried with a larger budget
- Latency and model name recorded per output

**Publishing**
- Stateful queue: `ready → sending → published`, with `retry_wait`, `failed`, `superseded`
- Lease-based claiming, per-job attempt budget, transport-vs-permanent error classification
- Superseding of duplicate active jobs (partial unique index, not application logic)
- Photo normalization: center-crop a ratio violation, scale the long side, re-encode once

**Operations**
- `/health` — database, disk, queue depth, worker heartbeat, supervised components, and
  publish freshness (the check that catches a dead outbound path)
- `/metrics` — Prometheus text: queue by status, outputs by validation status, collector
  runs, article and media totals
- Admin API behind a shared token, rate-limited before the token check, every mutation
  written to an audit log
- Retention pruner with an orphan-media sweep
- Migrations embedded in the binary and applied on startup

## Quick start

Requirements: Go 1.24+, PostgreSQL 16.

```bash
git clone https://github.com/d3l4var/Newsavar.git
cd Newsavar

createdb news_platform
cp .env.example .env          # set DATABASE_URL, ADMIN_TOKEN, AI_*, TELEGRAM_*

go build -o bin/news-platform ./cmd/server
./bin/news-platform           # applies migrations, serves on 127.0.0.1:8080
```

Open <http://localhost:8080> for the site, `/admin` for the console, `/health` for status.
The collector starts with whatever sources are enabled in the database; a fresh database
starts empty, so enable sources with the admin API or a migration.

Full deployment (systemd units, tunnel, fresh-install walkthrough): [`deploy/README.md`](deploy/README.md).

## Configuration

Everything is read from the environment; `.env.example` is the reference.

| Variable | Purpose |
|---|---|
| `DATABASE_URL` | PostgreSQL DSN |
| `HTTP_ADDR` | Listen address (default `127.0.0.1:8080`) |
| `ADMIN_TOKEN` | Shared token for every mutating `/api/v1` route; unset ⇒ writes return 503 |
| `ADMIN_RATE_PER_MINUTE` | Admin write budget per client (default 60) |
| `AI_BASE_URL`, `AI_API_KEY`, `AI_MODEL` | OpenAI-compatible provider |
| `TELEGRAM_BOT_TOKEN`, `TELEGRAM_PROXY_URL` | Bot credentials and optional SOCKS5 proxy |
| `AUTO_PUBLISH_STOCK`, `AUTO_PUBLISH_TOTAL_STOCK` | Stock floor per domain / global cap |
| `RETENTION_*` | Article cap per source, history windows, prune cadence |
| `NEWS_PLATFORM_TEST_DATABASE_URL` | Disposable database for the DB-backed suites |

## Testing

```bash
gofmt -l ./cmd ./internal ./tests   # must print nothing
go vet ./...
go test ./...                       # database-backed suites skip without a DSN

# with a disposable database
export NEWS_PLATFORM_TEST_DATABASE_URL='postgres://news:***@127.0.0.1:5432/newsplatform_test?sslmode=disable'
go test -race -count=1 -p 1 ./...
```

CI runs gofmt, vet, the full suite with `-race` against a PostgreSQL 16 service container,
and a build on every push and pull request. The E2E harness uses mock servers for the feed,
image, model and Telegram API — it never contacts a real provider.

## Project layout

```
cmd/server/            entrypoint, wiring, startup resilience
internal/collector/    source adapters, registry, scheduler, run pipeline
internal/content/      profiles, prompts, providers, generation workflow
internal/media/        SSRF policy, validation, normalization, storage
internal/publisher/    queue store and the publishing worker
internal/automation/   the driver that ties collect → generate → publish → redrive
internal/api/http/     public and admin HTTP surface
internal/webui/        embedded site (go:embed)
internal/retention/    pruning and the orphan-media sweep
internal/health/       the health surface
deploy/                systemd units, start wrapper, install guide
docs/                  architecture, operations, testing notes
```

## Documentation

- [Architecture](docs/architecture/README.md) — layering, vertical slice, decisions
- [Operations](docs/operations/reliability.md) — failure modes and what the system does
- [E2E runbook](docs/operations/e2e-runbook.md) — verifying a deployment end to end
- [Source contract](docs/collectors/source-contract.md) — what a source must provide
- [CHANGELOG](CHANGELOG.md)

## License

MIT — see [LICENSE](LICENSE).
