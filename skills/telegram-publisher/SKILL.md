---
name: telegram-publisher
description: Inspect and operate the Telegram publication pipeline without bypassing the durable PostgreSQL queue.
---
# Telegram Publisher

- Never publish directly from an Agent session when a durable publication job exists.
- Every news post must carry the validated source image.
- Respect scheduled_at, retry state, attempt limits, and Telegram flood-wait information.
- Prefer the Go publisher and Bot API client for actual sends.
- Use Hermes only for diagnostics, queue analysis, recovery proposals, or operator workflows unless explicitly delegated an execution task.
