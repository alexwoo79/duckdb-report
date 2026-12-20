# 0005 — Separate Short and Long Operation Locking

## Status

Accepted

## Context

Report rendering and workflow execution can run for minutes. Holding the same
application mutex used by rapid UI requests would block workspace browsing,
catalog reads, and other controls for the duration of those tasks.

## Decision

Use three concurrency guards:

- `mu` serializes short workspace and database operations.
- `longOperationMu` serializes report rendering and workflow execution with
  each other.
- `workspaceLifecycleMu` permits active long operations under a read lock while
  workspace switching takes the write lock before replacing or closing services.

Long operations capture their service dependencies while holding `mu`, then
release `mu` before waiting on `longOperationMu`.

## Consequences

- Short UI requests remain responsive while rendering or workflows are active.
- Workspace switching waits for active long operations, preventing use of a
  closed database.
- The lock order is `mu` then `workspaceLifecycleMu`; long operations must not
  reacquire `mu` after releasing it.
