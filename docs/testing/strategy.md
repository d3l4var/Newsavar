# Testing Strategy

## Unit
Domain validation, image requirements, state transitions, retry policy, prompt/profile rendering.

## Integration
PostgreSQL migrations, queue leasing, idempotency, collector persistence, HTTP API.

## E2E
Source -> article -> image validation -> content profile -> Telegram queue -> publish -> audit.

## Soak
Long-running collector and publisher workers with injected failures, restarts, network errors, and stale leases.

## Release gate
No VPS production deployment until tests pass and the application survives extended runtime without queue loss or publication without an image.
