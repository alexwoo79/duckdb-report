# 0002 — Embedded DuckDB and Per-Run Snapshots

## Status

Accepted

## Context

The product targets single-user local analysis and reproducible report
delivery. Users need fast SQL execution without operating a database server,
while reports and shares must not observe half-written or later-mutated data.

## Decision

Embed DuckDB in the application process and use one serialized service
connection per workspace. Reports and shares receive isolated snapshot files;
reports retain `analysis.duckdb`, and shares materialize only selected datasets
into their own read-only database.

## Consequences

- The installation has no external database dependency.
- Snapshots provide reproducibility and a clear read-only boundary.
- Database work is serialized, so long operations must not hold the desktop
  application's short-operation mutex.
- Snapshot files increase workspace disk usage and need future retention
  tooling.
