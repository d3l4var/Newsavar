---
name: news-quality
description: Validate factual structure, source attribution, image requirement, and publication readiness for collected news. Load only when evaluating an article for publication.
---

# News Quality

Never approve a news item for publication without a validated source image. Preserve the source article URL and source image URL.

Check:
1. Title and body are non-empty and coherent.
2. Source URL is present.
3. Source image is present, reachable, and marked validated by the application.
4. Generated content does not invent source facts.
5. Telegram formatting stays within configured limits.

The Go application is authoritative for publication gates. Do not bypass its validation with agent reasoning.
