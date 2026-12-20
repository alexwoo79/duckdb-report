// Command duckdb-report runs DuckDB Report Studio, a local-first desktop
// workbench for DuckDB analysis, saved SQL queries, Quarto reports, workflows,
// and read-only sharing on a local network.
//
// # Desktop and CLI Modes
//
// With no command-line arguments, the command starts the Wails desktop
// application. When arguments are supplied, it runs the headless CLI exposed
// by the duckdb-report-cli command, sharing the same workspace, database,
// rendering, workflow, and ER-diagram implementations.
//
// # Frontend Bindings
//
// App contains the methods bound to the Wails frontend. The methods expose
// workspace lifecycle, imports and table editing, SQL execution, saved query
// pages, Quarto rendering, workflow execution, ER-diagram export, update
// management, and share administration.
//
// # Workspace Model
//
// A workspace stores workspace.duckdb, imported and query files, report
// templates, rendered runs, query-page definitions, and source metadata.
// Mutating desktop operations are serialized through App so frontend requests
// observe a consistent workspace and database state.
package main
