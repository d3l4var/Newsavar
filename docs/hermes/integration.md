# Hermes integration contract

Hermes is the intelligence/automation plane. The Go application and PostgreSQL remain authoritative for articles, media, content state, support state, and Telegram publication state.

## Skills

Project skills live under `docs/skills/` and cover content reproduction, Telegram publishing, source maintenance, and quality checks. Use skill-backed workflows when the agent needs contextual operating instructions.

## Cron

Use Hermes Cron for agentic maintenance and analysis tasks: source-health review, content-quality review, failure diagnosis, and operational reports. Deterministic publication scheduling remains in PostgreSQL/Go.

Hermes supports skill-backed cron jobs and no-agent/script-backed jobs. For low-token operation, use script/no-agent prechecks and let `wakeAgent`/equivalent gating decide whether an LLM turn is needed.

## MCP

Expose only the minimum internal tools Hermes needs. Prefer read-only inspection tools for diagnostics and explicit mutation tools for controlled changes. Avoid exposing raw database administration or unrestricted filesystem access.

## Tool Search

Keep Tool Search enabled when MCP/non-core tool count grows. This defers MCP/plugin schemas until the agent needs them, reducing context overhead.

## Example operational jobs

- `source-health`: every 30m; run a no-agent health script, invoke the agent only on anomalies.
- `content-quality-audit`: every 6h; inspect a small sample of newly generated outputs.
- `publisher-failure-review`: every 1h; summarize failed/retry jobs without sending messages directly.
- `collector-maintenance`: on demand; inspect one source adapter and propose a minimal tested change.
