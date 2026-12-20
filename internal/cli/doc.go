// Package cli implements the headless duckdb-report command tree used by the
// standalone CLI.
//
// Commands operate on the same workspace files, DuckDB database, saved query
// pages, QMD templates, and update/runtime configuration as the desktop
// application. Human-readable output is the default, while the persistent
// --json flag emits machine-readable results for automation.
package cli
