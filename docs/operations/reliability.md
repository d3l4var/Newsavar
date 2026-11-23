# Reliability Policy

The publication pipeline is fail-closed:

- Missing/invalid source image => no final publish job.
- Lost worker lease => job becomes eligible for recovery.
- Retryable Telegram error => retry with bounded backoff.
- Non-retryable Telegram error => terminal failure with full attempt record.
- Hermes outage => deterministic application services continue.
- Database outage => application reports degraded health and does not acknowledge durable work.
