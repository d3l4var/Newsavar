# Changelog

All notable changes to Newsavar. Dates are UTC.

## v0.3.0 — unattended operation

The theme of this release is the difference between "it runs" and "it keeps
running": every defect below was invisible in the logs and in a green test run,
and only showed up when the numbers were measured on a live instance.

### Added

- `internal/supervisor`: the publisher worker, both schedulers and the automation
  driver are restarted when they exit unexpectedly, and `/health` reports
  `{"components":{"ok":…,"down":[…]}}` — a dead component now degrades the status
  instead of leaving a green light over a stopped worker.
- `GET /metrics`: Prometheus text exposition (publish jobs by status, outputs by
  validation status, collector schedules by last status, runs in the last hour,
  article and media totals), cached 15s. Aggregates only — it is a public route.
- `GET /api/v1/admin/health/queue`: 24h operational summary (published, failed,
  superseded, retry depth, last publish, generation p50/p90, approved stock,
  publish success rate).
- `/health` reports disk free space, queue failure depth, publisher worker
  liveness **and publish freshness** — a stale publish with work waiting is the
  only signal that catches a dead outbound path. Only a dead database returns 503;
  anything degraded returns 200 with `"status":"degraded"` so the public tunnel
  does not reconnect over a warning.
- `deploy/systemd/dns-pin.service`: pins the bridge resolver ahead of the dead
  IPv6 server the DHCP-supplied link DNS lists.
- `internal/support` is a real store (transactional ticket + message insert) with
  tests; the router is a thin adapter over it.
- The public site is embedded (`internal/webui`) and served from the binary, so a
  relocated binary no longer answers the API while 404ing every page.
- `SECURITY.md`, `CONTRIBUTING.md`, a pull request template and a rewritten
  README with a pipeline diagram.

### Fixed

- **The collector could not keep up with its own schedule.** Two bugs compounded:
  the scheduler tick waited for every run it claimed, so one hung feed (15-minute
  timeout) starved every other schedule; and inside a run each item's image was
  fetched, validated and stored serially, so a completed run averaged 426s —
  longer than the 10-minute interval. Runs now take ~7s, the tick returns
  immediately, and throughput went from 7 to 37 runs per 10 minutes.
- **A degraded resolver took the service off the air.** Feed URLs were validated
  one after another with an unbounded DNS lookup; startup blocked for 4m39s with
  the listener closed and no log explaining why. Validation is now bounded
  (`NewWithContext`), runs 16 at a time, and sources that fail at boot are retried
  every minute for ten minutes instead of being dropped until the next restart.
- **Retention never deleted a media file.** It read `articles.source_image_path`,
  a legacy column that is NULL on every row, and only considered files of rows
  pruned in the same pass. It now reads `source_images.local_path` and sweeps
  unreferenced files (2435 files / 609 MB reclaimed on the first pass).
- **Feeds that declare a single-byte charset** (ISO-8859-1, windows-1252) were
  rejected outright by `encoding/xml` — 848 failed collector runs and 49 schedules
  stuck at `last_status='failed'`. The collector now supplies a `CharsetReader`.
- **Admin reads were public**: `isProtectedRoute` treated every GET as anonymous,
  so `/api/v1/admin/...` was reachable without a token.
- **Retention swallowed media-deletion errors**, letting orphaned files accumulate
  with no trace.
- `/health` reported `last_tick_seconds_ago: 1796684524` before the first tick
  (`time.Since(epoch)`); a zero heartbeat now means "has not ticked yet".
- The e2e stub used md5 for `content_hash` while production uses SHA-256, so the
  real dedup path was never exercised.

### Changed

- **The service runs as an unprivileged user** (`news`) with
  `ProtectSystem=strict`, `ProtectHome`, `NoNewPrivileges`, `PrivateTmp` and a
  single writable path (`var/`). The unit starts the in-repo wrapper instead of a
  copy under `/root`.
- `internal/agent/hermes` (an unused 8-line placeholder) is deleted.
- `configs/app.example.yaml` is renamed to `illustrative-reference.yaml` and
  marked as not loaded: configuration comes from environment variables only.

## v0.2.0 — operational hardening

Turns a working pipeline into one that keeps working unattended: generation
matches the model that is actually served, the queue recovers itself, and the
admin surface is throttled and audited.

### Fixed

- **Generation timed out on every call.** The provider serves a reasoning model
  (`deepseek-v4-flash`) that spends ~2500 of ~3000 completion tokens on reasoning
  and takes ~150s per Persian rewrite; the client timeout was 60s. `providerTimeout`
  is now 200s with a 300s whole-call budget, so one slow article cannot stall the
  driver for attempts × timeout.
- **Empty model responses were discarded.** When reasoning consumes the whole
  budget the model returns `content: null` with `finish_reason: length`. That is
  now `ErrEmptyOutput` and is retried once with a doubled budget (ceiling 8192).
- **A permanent failure re-enqueued forever.** `failed` is not an active job
  state, so an output whose image Telegram rejected got a fresh doomed job every
  cadence — 629 attempts across two outputs. `retireUnpublishable` blocks such
  outputs (by stored dimensions or by a recorded photo failure).
- **Oversized images were blocked instead of fixed.** Storage now center-crops a
  ratio violation, scales the long side to 1280 and re-encodes as JPEG q85 — only
  when the image violates Telegram's limits, so normal photos are stored
  byte-for-byte. The row records the dimensions and digest of the file actually
  written.
- **Migrations could not run on a fresh database.** Migration 018 records its own
  version; the runner re-inserted it and the transaction rolled back. Both the Go
  runner and `scripts/migrate.sh` now record with `ON CONFLICT DO NOTHING`.
- **The driver starved itself.** `step()` is sequential, so a tick that needed
  four articles occupied it for ~10 minutes — longer than the 6-minute publish
  interval. Generation now runs concurrently (`GenerateConcurrency`, default 3)
  with article selection serialised behind `genMu` and `genInFlight` preventing
  two workers from taking the same article.

### Added

- `MaxTotalStock` (`AUTO_PUBLISH_TOTAL_STOCK`, default 12): caps the approved
  buffer across all editorial domains, so the model is not paid to rewrite
  content that will sit unpublished.
- `admin_audit_log` (migration 028) plus a per-client rate limit (60/min,
  `ADMIN_RATE_PER_MINUTE`) applied before the token check.
- `content_outputs` now records `model_name` and the generation duration.
- `deploy/`: the systemd units, start wrapper, tunnel scripts and a
  fresh-install walkthrough the running instance actually uses.
- Database-backed tests for the automation driver (including `Run`/`step`) and
  the HTTP API; coverage of `internal/automation` 0% → 79.7% and
  `internal/api/http` 5.6% → 49%.

### Changed

- Module path is `github.com/d3l4var/Newsavar`; CI runs gofmt, vet,
  `go test -race` against PostgreSQL 16, and a build on every push.
- `scripts/migrate.sh` and the binary read the same migration directory
  (`internal/database/migrations`); the duplicated top-level copy is gone.
- `Makefile`: `e2e` and `test-db` run the DB-backed suite; the broken
  `verify-incus` target is gone.

## v0.1.0 — pipeline hardening

First tagged release. Fixes the redrive deadlock (transport-failed jobs now
recover instead of aborting the whole statement), enforces Telegram photo limits
at ingest, redacts the bot token from stored errors, and adds provider retries
plus CI.
