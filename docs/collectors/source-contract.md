# Source Collector Contract

Every source gets its own adapter package. A source adapter is responsible for its own discovery/fetch/parse/normalize rules and tests.

Required normalized fields:

- stable external ID
- canonical article URL
- title
- body or extracted source content
- source publication time when available
- source-provided image URL

A collector must fail closed when the source image cannot be identified. It must not fabricate an image URL.
