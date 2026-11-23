# News Platform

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

The application assumes an existing Incus container and an already-installed Hermes Agent. Deployment automation for creating Incus or installing Hermes is intentionally excluded from the project scope.

Database migrations are embedded into the Go binary and are applied automatically on startup.

## Section scope

The platform is scoped to the **war-politics** section and its subtree
(war-politics, international, territorial, iran, middle-east, persian-gulf).
Migration 017 removed all other sections and their content; the deployment is
an empty, single-section template. To produce a copy for another section, see
the notes in PROJECT_STATUS.md.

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
./scripts/run-e2e.sh
```

The harness uses mock HTTP servers for the source feed, source image, AI provider, and Telegram API. It does not contact real external providers.
