# Vertical Slice

The current production-oriented slice is:

`RSS source -> source-image gate -> media validation -> content/profile -> durable Telegram job -> leased worker -> Telegram API`

Collector adapters are source-specific. The RSS adapter is only an implementation example; each real source gets its own package and fixture tests.

Publication is blocked when source image validation is absent. Queue state is transactional in PostgreSQL. Hermes is not the source of truth for queue state.
