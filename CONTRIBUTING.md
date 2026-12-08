# Contributing

## Before you open a PR

```bash
gofmt -l ./cmd ./internal ./tests   # must print nothing
go vet ./...
go test -race -count=1 -p 1 ./...   # with NEWS_PLATFORM_TEST_DATABASE_URL set
```

DB-backed suites (`tests/e2e`, `internal/automation`, `internal/api/http`, …) skip
themselves when `NEWS_PLATFORM_TEST_DATABASE_URL` is unset, so a green run without
it does not mean much. Point it at a **disposable** database:

```bash
createdb newsplatform_test
export NEWS_PLATFORM_TEST_DATABASE_URL='postgres://user:***@127.0.0.1:5432/newsplatform_test?sslmode=disable'
```

CI runs the same commands against a fresh PostgreSQL 16 container. A test that
passes only because your dev database happens to contain rows will fail there —
seed what you assert on.

## Commit messages

Explain **why**, not what: the diff already says what changed. A message that
records the failure mode you found ("startup blocked for 4m39s because the feed
URL check had no deadline") is worth more than one that lists files.

## Invariants worth knowing before you change anything

- **Never edit an applied migration.** Add a new one. The runner records versions
  in `schema_migrations` and re-running an edited file changes nothing.
- **Never re-add a dimension rejection to the media validator.** Telegram's photo
  limits are enforced by *normalization* in `media/storage`; rejecting there turns
  the image into a dead letter that re-enqueues forever.
- **A source must not be able to break the process.** Collector wiring logs and
  skips a bad source (ADR-003); anything on a startup path that touches the network
  must be bounded, concurrent and retried in the background.
- **The publish queue is the source of truth for "did it go out"**, not the
  attempt table: every retry is an attempt, so success rates computed from
  `publish_attempts` read ~35% on a healthy pipeline.
- **`TREE` in `internal/webui/web/static/site.js` mirrors the taxonomy migration.**
  Change both together.
- **Long-running goroutines go through `supervisor.Supervisor.Go`**, never a bare
  `go func()`: a component that dies silently leaves a green health check.

## Scope

The project owns the Go service and its database. Provisioning the host, the
reverse proxy and the agent plane is out of scope — `deploy/` documents the
contract, it does not manage the machine.
