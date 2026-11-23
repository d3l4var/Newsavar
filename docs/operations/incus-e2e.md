# Existing Incus E2E Runbook

This project assumes an existing Incus container and a manually installed Hermes Agent. It does not create Incus resources or install Hermes.

## 1. Resolve dependencies

Set the Go proxy appropriate for the host, then run:

```bash
go mod download
go test ./...
go build -o bin/news-platform ./cmd/server
```

## 2. Provision PostgreSQL

Create a database and user for the application. Keep the connection string in the service environment, not in Git.

Example:

```bash
export DATABASE_URL='postgres://news:CHANGE_ME@127.0.0.1:5432/news_platform?sslmode=disable'
```

## 3. Configure the application

Required operational settings:

```text
DATABASE_URL
MEDIA_DIR
HTTP_ADDR
```

For AI generation:

```text
AI_BASE_URL
AI_API_KEY
AI_MODEL
```

For Telegram publishing:

```text
TELEGRAM_BOT_TOKEN
TELEGRAM_API_BASE_URL   # optional; use a mock server for E2E
```

Enable a dedicated collector explicitly. Never enable a source before its publication/usage rights have been reviewed.

## 4. Verify the database and migrations

Start the application once. It applies embedded migrations before registering runtime workers.

Check:

```bash
curl -fsS http://127.0.0.1:8080/health
psql "$DATABASE_URL" -c 'SELECT version, applied_at FROM schema_migrations ORDER BY version;'
```

## 5. Seed a local E2E source

Use a local/mock feed that includes a source image. Do not use a real publisher endpoint for automated CI tests.

Verify the resulting article has a non-empty `source_image_url` and a validated row in `source_images` before moving to content generation.

## 6. Full workflow

```text
collector
  -> article
  -> source_images
  -> content generation
  -> approval
  -> telegram_publish_jobs
  -> worker
  -> mock Telegram API
```

Check that a published job has:

- `status = published`
- `telegram_message_id` set
- an attempt row
- the source image attached

## 7. Recovery tests

Kill the application while a Telegram job is `processing`. Restart it after the lease window. The job must return to `retry_wait/ready` and must not remain permanently stuck.

Repeat for a collector schedule lock.

## 8. Soak test

Run the application continuously while repeatedly collecting, generating test content, queuing and publishing to a mock Telegram API. Record:

- queue depth
- oldest pending job
- retry count
- failed jobs
- collector failures
- memory usage
- CPU usage
- PostgreSQL connection count

Do not move to VPS production until the soak test completes without orphaned jobs, duplicate publications or unbounded resource growth.
