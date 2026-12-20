# 0001 — Modular Monolith with Shared Go Services

## Status

Accepted

## Context

DuckDB Report Studio ships as a local desktop application, a headless CLI, and
an embedded read-only sharing surface. SQL execution, workspace persistence,
workflow orchestration, report rendering, and ER diagram generation must behave
consistently across every entry point.

## Decision

Keep the product as a modular monolith:

- `internal/` packages own domain capabilities and do not depend on Wails.
- The desktop `App` and `internal/cli` compose the same internal services.
- The Vue desktop and sharing frontends are separate build entry points.
- We do not split domain capabilities into independently deployed services.

## Consequences

- One Go build, test suite, and transaction boundary preserve consistency.
- Desktop and CLI behavior stay aligned and fixes benefit both surfaces.
- `App` and CLI remain composition roots and must avoid accumulating domain
  logic as new capabilities are added.
