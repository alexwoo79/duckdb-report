# duckdb-report main Architecture Diagrams

Generated from the `main` branch on 2026-12-18 with the `stack-diagram` skill.

## Deliverables

- `duckdb-report-main-architecture.html` — self-contained technical architecture diagram
- `duckdb-report-main-architecture.png` — light theme
- `duckdb-report-main-architecture-dark.png` — dark theme
- `duckdb-report-main-data-flow.html` — self-contained data-flow diagram
- `duckdb-report-main-data-flow.png` — light theme
- `duckdb-report-main-data-flow-dark.png` — dark theme

The editable sources are `architecture.draft.html` and `data-flow.draft.html`.

## Architecture Summary

### Desktop experience

- Wails hosts the embedded Vue 3 desktop application and exposes Go methods as desktop bindings.
- The preview handler serves controlled report outputs into the desktop WebView.
- Vite produces the desktop UI bundle during development and release builds.

### Go application core

- The `App` facade validates UI requests and coordinates the core services.
- The workflow runner executes ordered import, SQL, report-render, and ZIP-export steps.
- Query pages execute validated read-only DuckDB queries with native named parameters.
- The report renderer combines QMD with a report snapshot and invokes Quarto.
- The workspace store manages SQL, QMD templates, workflows, runs, query pages, and imported data.
- The DuckDB service owns the workspace database, SQL execution, table mutations, and database snapshots.

### External runtime

- Quarto renders QMD into HTML, PDF, or Typst outputs.
- R chunks execute through `Rscript`.
- Python chunks execute through Python and Jupyter.

### LAN share service

- The share manager copies only selected datasets and query-page snapshots into the share's private data directory.
- Each share can include a report HTML artifact, selected data tables, selected query pages, and an optional password.
- Per-recipient access is controlled by token, expiry, IP/CIDR allowlist, and explicit stop/restore operations.
- Gin serves the embedded Vue share viewer, report assets, structured read-only queries, query-page execution, and CSV/Excel exports.
- The share service binds to a selected private LAN address instead of `0.0.0.0`.

### Workspace and delivery

- The CLI reuses the same workspace, DuckDB, query-page, and report-rendering services without the desktop shell.
- The file watcher emits change events for SQL, QMD, and report-run files.
- The update checker compares the installed version with GitHub Releases.

## Data Flows

### Workspace and SQL

CSV/JSON/Parquet/Excel/DuckDB inputs enter the DuckDB service and `workspace.duckdb`. The Vue desktop UI sends SQL and query-page runs, displays rows, and can export query results to CSV or Parquet.

### Report generation

The report renderer creates `analysis.duckdb` in a new run directory, embeds tables or data bridges into QMD, and invokes Quarto. Quarto executes R or Python chunks and writes HTML/PDF outputs. The run directory keeps the rendered report, QMD, snapshot, logs, and assets; workflow export can package selected artifacts as ZIP.

### LAN sharing

The share manager takes a workspace or report snapshot, copies selected datasets into `share.duckdb` and query-page sources into `queries.duckdb`, and references the selected report HTML. Gin authenticates recipients and serves the embedded Vue viewer. The viewer queries only the isolated copies and exports filtered tables as CSV or Excel.
