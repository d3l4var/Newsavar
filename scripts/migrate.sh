#!/usr/bin/env bash
set -euo pipefail
: "${DATABASE_URL:?DATABASE_URL is required}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# Single source of truth: the same directory the binary embeds via go:embed.
MIGRATIONS="$ROOT/internal/database/migrations"
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f "$MIGRATIONS/000_schema_migrations.sql" >/dev/null
for migration in "$MIGRATIONS"/[0-9][0-9][0-9]_*.sql; do
  version="$(basename "$migration" .sql)"
  if psql "$DATABASE_URL" -Atqc "SELECT 1 FROM schema_migrations WHERE version='${version}'" | grep -qx 1; then
    echo "==> skip ${version}"
    continue
  fi
  echo "==> apply ${version}"
  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f "$migration"
  # ON CONFLICT: a legacy migration (018) records its own version inside the SQL
  # body, and re-inserting it aborted the run on a fresh database.
  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -c "INSERT INTO schema_migrations(version) VALUES ('${version}') ON CONFLICT DO NOTHING" >/dev/null
done
