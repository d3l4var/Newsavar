# Architecture Decisions

## ADR-001: Modular monolith
Deterministic business rules, storage, scheduling, and public APIs stay in Go. This minimizes operational overhead on weak VPS hardware.

## ADR-002: Hermes is intelligence/automation plane
Hermes Skills, MCP and Agent Cron may inspect, reason, research, and propose actions. PostgreSQL + Go retain transactional state and publish authority.

## ADR-003: Source-specific collectors
Each source has an independent adapter and fixture-based tests. A failing source must not break unrelated sources.

## ADR-004: Source image is mandatory
Publication is blocked unless the source image is present and validated. This is enforced at domain and database layers.

## ADR-005: PostgreSQL durable queue
Telegram jobs persist in PostgreSQL. Workers use leases/locking and recovery so jobs do not disappear on restart.

## ADR-006: Admin writes require a shared token
Every mutating API route is guarded by `ADMIN_TOKEN` (constant-time compare) and
fails closed when the token is unset. Public reads and the support form stay
anonymous. Rationale: the deployment is exposed through a public tunnel, and
article deletion or queue resets must never be reachable anonymously.

## ADR-007: Only evidence-backed feeds are enabled
The source directory records 227 sources, but a source is enabled only when its
RSS/Atom feed was discovered on the site itself (or taken from the recorded
endpoint) and verified to parse with at least one item. No endpoint is guessed;
unverified sources stay disabled until someone proves the feed.

## ADR-008: Attribution is part of the publication contract
Every published article ends with the source name and its editorial
subcategory — on the site (attribution block) and in the Telegram caption
(footer reserved before the body is fitted to the 1024-rune limit).
