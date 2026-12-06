# Changelog

All notable changes to Newsavar. Dates are UTC.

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
