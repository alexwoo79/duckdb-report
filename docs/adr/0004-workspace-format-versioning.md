# 0004 — Explicit Workspace Format Versioning

## Status

Accepted

## Context

A workspace is a directory containing DuckDB files, JSON metadata, SQL files,
templates, workflows, and rendered runs. These files are long-lived user data,
but earlier releases had no explicit format version, making future migrations
and forward-compatibility checks implicit.

## Decision

Persist `workspace.format.json` with `formatVersion` and `updatedAt`.
Treat workspaces without this file as format version `0`, apply migrations
sequentially to `CurrentFormatVersion`, and write metadata only after the
migration chain succeeds. Reject workspaces whose format version is newer than
the running application supports.

## Consequences

- Existing workspaces migrate automatically without moving user files.
- Newer workspaces fail with an explicit compatibility error instead of being
  partially modified.
- Every future format change must add one sequential migration and tests for
  both upgrade and forward-version rejection.
