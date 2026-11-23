---
name: collector-maintenance
description: Diagnose and propose safe changes for a single source collector.
---
# Collector Maintenance

1. Identify the exact source adapter and failing fixture.
2. Inspect the source response and compare selectors/parsers with fixtures.
3. Propose the smallest deterministic parser change.
4. Run the source-specific unit tests.
5. Never silently disable source-image requirements.
6. Do not deploy a production parser change without the project deployment/approval workflow.
