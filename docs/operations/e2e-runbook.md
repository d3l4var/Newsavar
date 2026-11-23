# End-to-end runbook

## 1. Create the Incus instance

Run on the Incus host:

```bash
./scripts/prepare-incus.sh
incus exec news-platform -- bash
```

The script creates `incusbr0` when absent, attaches `eth0`, and is safe to re-run.

## 2. Install runtime dependencies inside the container

Install Go, PostgreSQL client/server as desired for the topology, Git, CA certificates and the Hermes Agent. Keep the app and DB on the same container only for the low-resource baseline; moving PostgreSQL out later should not change domain contracts.

## 3. Apply migrations

```bash
export DATABASE_URL='postgres://news:***@127.0.0.1:5432/news_platform?sslmode=disable'
./scripts/apply_migrations.sh
```

## 4. Configure Hermes

Install project skills into the active Hermes profile and keep the agent surface small. Use Skills for procedures, MCP for explicitly scoped integrations, Tool Search when MCP/plugin count grows, and Cron for maintenance/diagnostics rather than transactional publication state.

## 5. Runtime verification

```bash
curl -fsS http://127.0.0.1:8080/health
curl -fsS http://127.0.0.1:8080/api/v1/sources
```

Run a collector manually and verify:

```text
collector run -> article -> source_images -> content generation -> pending output
-> approval -> telegram queue -> worker -> published/failed with attempt log
```

A source article without a valid source image must stop before content output/publish.

## 6. Recovery test

Create a publication job, let a worker claim it, terminate that process, wait past the lease, and verify the scheduler recovers the job to `retry_wait`/`ready` without duplicate publication.

## 7. Production gate

Do not move to VPS production until the full suite runs in an environment with the required Go modules available, PostgreSQL integration tests pass, the collector can run repeatedly, and queue recovery survives controlled crashes.

## Telegram API mock

Set `TELEGRAM_API_BASE_URL` for local E2E runs so the publisher talks to a mock server instead of Telegram. Never use a real bot token in automated tests.


## 8. Install Hermes in the container

Hermes' current supported Linux installer is:

```bash
curl -fsSL https://hermes-agent.nousresearch.com/install.sh | bash
hermes doctor
hermes setup
```

For a low-resource deployment, enable only the toolsets and project skills required by the automation flows. Hermes Skills use progressive disclosure; Tool Search defers MCP/plugin schemas when configured, reducing context overhead.
