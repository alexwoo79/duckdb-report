// Package share implements read-only local-network sharing for DuckDB Report
// Studio.
//
// Manager persists share definitions and recipient credentials under the
// workspace shares directory, materializes isolated DuckDB snapshots for
// selected datasets and saved queries, and serves an embedded viewer and
// read-only API. Access may be restricted by share passwords, recipient expiry,
// revocation, and CIDR allowlists.
//
// The sharing server uses plain HTTP on a local network. Passwords and tokens
// control access to shared content but do not encrypt network traffic.
package share
