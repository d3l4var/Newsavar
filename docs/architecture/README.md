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
