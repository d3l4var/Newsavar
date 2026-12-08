# Security policy

## Reporting a vulnerability

Please use GitHub's private vulnerability reporting on this repository
(**Security → Report a vulnerability**) rather than a public issue. Include the
affected route or package, a reproduction, and the impact you believe it has.

Expect an acknowledgement within a few days. This is a single-maintainer project
run alongside other work; there is no bug bounty.

## What the project already assumes

These are deliberate design decisions, not oversights — a report that one of them
is bypassable is a real finding, a report that it exists is not:

- **Every mutating `/api/v1` route requires `ADMIN_TOKEN`** (`X-Admin-Token` or
  `Authorization: Bearer`). The guard fails closed: with the variable unset,
  writes return `503`. Public reads and the contact form stay anonymous.
- **Admin writes are rate-limited before the token is checked**, so the token
  cannot be brute-forced through the throttle.
- **`X-Forwarded-For` is only trusted when the peer is loopback** — i.e. behind the
  reverse proxy or tunnel, not from the internet.
- **Outbound fetches are SSRF-checked** (`internal/media/netpolicy`): loopback,
  link-local, private and metadata addresses are rejected, and the check runs on
  every fetch, not only at configuration time.
- **Bot tokens are masked before any error is persisted** (`client.SanitizeError`);
  transport errors quote the request URL, which carries the token.
- **The service runs unprivileged** under systemd with `ProtectSystem=strict` and a
  single writable path (`var/`).

## Secrets

`.env` is git-ignored and must never be committed. If a token was ever written to
a log, a database row or a commit, rotate it — masking the stored value does not
undo the exposure.
