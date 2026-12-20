# 0003 — LAN Sharing Is a Trusted-Network Boundary

## Status

Accepted

## Context

Users need to share reports, selected tables, and parameterized queries with
colleagues without uploading workspace data to a cloud service. The embedded
sharing server is intended for local networks, not public internet exposure.

## Decision

Serve sharing over an embedded HTTP server backed by isolated read-only
snapshots. Protect access with optional PBKDF2-SHA256 passwords, recipient
tokens, expiry and revocation, and CIDR allowlists. Apply CSP, `nosniff`,
`no-store`, request body limits, HTTP timeouts, and bounded query concurrency.

## Consequences

- Sharing remains local and requires no cloud account or external database.
- Passwords and tokens control authorization but do not encrypt traffic.
- Operators must treat plain HTTP as suitable only for trusted LAN segments.
  HTTPS termination or an encrypted tunnel is required outside that boundary.
