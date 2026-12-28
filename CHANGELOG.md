# Changelog

## Unreleased

### Added

- Add an optional shared-page setting to append summary rows to Excel and PDF
  exports as well as quick print output. Totals follow the selected display
  unit and omit redundant non-empty counts.

## v3.1.1 - 2026-12-27

### Added

- Add shared-page display settings for summary units (`原值` / `万` / `亿`) and
  optional color highlights for negative values and percentages above 100%.
- Add “取消全选” and “反选” actions to shared table column selection, including a
  clear empty state when no columns are visible.
- Show a QR code for each recipient’s LAN share link with image copy and PNG
  download actions.

### Fixed

- Resolve relative file paths in DuckDB `FROM` and `JOIN` replacement scans
  against the active workspace.
- Create the missing workspace `sql/` directory before opening the SQL save
  dialog.

## v3.1.0 - 2026-12-21

### Added

- Record workspace compatibility in `workspace.format.json` and migrate legacy
  workspaces sequentially; reject workspaces written by newer application
  versions instead of modifying them.
- Add full-viewport ER diagram editing with `Esc` exit, layer-aware node
  snapping and alignment, and draggable/keyboard-adjustable edge bends that are
  preserved in staged layouts and SVG/PNG exports.
- Add a “当前表 / 全库” switch inside the field-relationship diagram so users can
  view only the selected table's direct physical foreign keys or all physical
  foreign-key relationships in the current database.

### Changed

- Keep short UI requests responsive while long-running report renders and
  workflows execute, while still waiting for active work before switching
  workspaces or closing the previous DuckDB connection.
- Give the ER diagram canvas more usable space with automatic layer alignment,
  alignment guides, and one-click restoration of automatic edge routing.
- Use compact 36px table headers in field-relationship views, align SVG and PNG
  export typography with deterministic font weights, and use the same card
  surface for light-theme export headers and bodies.

## v3.0.2 - 2026-12-19

### Changed

- Adapt shared dataset and parameterized-query tables to fill the available page
  width by default, reflow when the viewport changes, and use horizontal scrolling
  once columns reach their minimum widths.
- Preserve frozen-column offsets, manual column widths, column visibility, and
  column resizing while shared tables reflow.

### Fixed

- Keep the ER diagram export button and SVG/PNG menu reachable in narrow desktop
  windows and side-panel layouts.
- Include edge labels in ER diagram export bounds so labels are no longer clipped
  at the canvas edge.
- Use the interface monospace font with Unicode fallback for ER PNG exports, and
  render export text against the resolved font so labels and glyphs stay
  consistent.

## v3.0.1 - 2026-12-19

### Added

- Add the `er-diagram` CLI command for exporting physical-key field diagrams or the
  `ER_DIAGRAM` workflow graph as SVG or 2x PNG, with theme, compact-field, scale, and
  font options.
- Add explicit “字段关系” and “整体流程” views to the desktop Diagram page, including
  directed flow animation, layered workflow groups, whole-group dragging, search and
  focus, minimap navigation, dark themes, and SVG/PNG export.
- Add per-workspace, per-table, and per-view layout staging so users can preserve
  adjusted node positions, zoom, pan, and field expansion state and restore them later.
- Expand CLI query-page workflows and bundle the advanced analytics and Excel
  extraction skills.

### Changed

- Keep desktop field relationships focused on the selected table's direct physical
  foreign keys while the workflow view exclusively reads `ER_DIAGRAM`.
- Toggle between “全部字段” and “精简字段” without resetting manually moved nodes.

### Fixed

- Separate physical foreign-key discovery from logical workflow relationships so
  `ER_DIAGRAM` rows no longer interfere with field-level relationship diagrams.

## v3.0.0 "Donald Duck" - 2026-12-17

首个正式版。唐老鸭（Donald Duck）将本地数据工作、参数化查询、报告生成与局域网只读分享整合为一套稳定的桌面工作流。

### Highlights

- 完成本地数据分析闭环：多格式导入、DuckDB 资产管理、表数据与结构编辑、上下文 SQL 智能补全及结果导出。
- 新增可复用的参数化查询页面，支持内联或文件 SQL、原生命名参数绑定、参数控件配置和通用结果表格。
- 强化 Quarto 报告体验：QMD 编辑器、HTML / PDF 渲染、独立 `analysis.duckdb` 快照、运行日志与最近产物。
- 提供局域网只读分享：报告、授权数据表与查询页面可独立发布，支持个人链接、有效期、CIDR 白名单、访问密码及隔离快照。
- 分享端数据表支持搜索、筛选、排序、列显示控制、冻结列、列宽调整、汇总、分页及 CSV / Excel 导出。
- 统一三栏工作台布局与交互：左右侧栏可调整或收起，各主页面、运行日志和侧栏功能入口保持一致的行为。
- 完善桌面体验：四套主题、界面字号、工作区文件监听、数据库导出、应用内更新检查与 SHA-256 校验。

### Documentation

- 重写 README，以功能概览、典型流程、安装、构建、CLI 和工作区入口为主，详细环境信息统一放在安装文档中。
- 将当前产品版本统一为 `3.0.0`，正式发布代号为 `Donald Duck`（唐老鸭）。

## v2.6.0 - 2026-12-17

### Added

- Add DuckDB native named-parameter support (`$name`) with automatic parameter detection, editor input controls, and bound execution through `sql.Named`.
- Add reusable parameterized query pages with optional workspace SQL files or inline SQL, configurable input labels/types/defaults/options, CodeMirror editing with syntax highlighting and completion, and generic tabular results.
- Add query-page sharing with isolated read-only workspace snapshots, `POST /api/v1/shares/<shareId>/queries/<queryId>/run`, recipient parameter forms, and password/token protection.
- Reuse the full shared table interface for query results, including search, filters, sorting, column visibility, frozen columns, summaries, resizable columns, pagination, and CSV/Excel export.

### Changed

- Combine saved query pages, configuration, parameter controls, and execution results into one continuous single-column panel with aligned 36px controls.
- Move the query page between Report and Share in navigation and add a persistent edge control for restoring the collapsed inspector.
- Document native parameterized SQL, query-page configuration, shared query execution, and generic table export.

## v2.5.3 - 2026-12-17

### Changed

- Decouple report HTML from share data: selecting a report now shares only its HTML while selectable datasets and saved share snapshots always come from the current workspace database; `analysis.duckdb` remains only for report rendering and reproducibility.
- Display report render time, current workspace snapshot time, and saved share snapshot time, and mark saved shares as containing a report or data only.
- Keep new tables out of existing shares until explicitly selected and saved; refreshing data updates only currently authorized tables.

### Fixed

- Automatically refresh report lists, current share dataset candidates, and report artifacts when report files change, without restarting the app; the share page refresh button now also reloads report choices and the active data source.

## v2.5.2 - 2026-12-16

### Added

- Add an optional per-share access password with a standalone password prompt, salted PBKDF2 hashing, attempt throttling, and automatic session invalidation when the password changes or is disabled.

### Fixed

- Let shared web data tables resize columns by dragging the header edge, double-clicking to auto-fit, or using the arrow keys, with frozen-column offsets and full-value tooltips kept in sync.
- Keep the run-log drawer closed by default and hidden on the full-width LAN share page.

## v2.5.1 - 2026-12-16

### Added

- Allow data-only LAN shares to be created from the current workspace without first rendering an HTML report.

## v2.5.0 - 2026-12-16

### Added

- Add filtered-result summaries, column visibility controls, sticky headers, and selectable left-column freezing to shared web data tables.
- Add a display option to show summary totals in units of 10,000 while leaving averages and source cells unchanged.
- Show non-null counts for every summarized column and calculate averages for numeric-looking text in rate columns.
- Export the complete filtered and sorted result as UTF-8 CSV or Excel workbooks using the currently visible columns.
- Highlight ratio values above 100 and negative numeric values in shared web tables using the AB ledger warning colors.

## v2.4.0 - 2026-12-16

### Added

- Let share managers reopen and copy existing recipient links, with token ciphertext protected by a local workspace key; legacy hash-only links can be explicitly rebuilt.
- Add per-share stop and resume controls so one published share can be disabled without stopping the LAN service or affecting other shares.
- Allow stopped or expired recipient link records to be deleted individually or cleared together without affecting active links.
- Allow stopped, non-expired recipient links to be restored with their original token.

### Changed

- Move LAN share management from a narrow side drawer to a dedicated full-width page with a multi-column layout.
- Make shared web data pages dataset-specific and simplify the table viewer by keeping filtering collapsed until requested.

## v2.3.0 - 2026-12-16

### Added

- Add workspace-relative file and directory completion inside quoted paths used by `FROM`, `JOIN`, `read_*`, `scan_*`, `ATTACH`, and `COPY`.
- Merge functions and keywords from the active DuckDB session into SQL completion, so installed extensions become discoverable after they are loaded.
- Add an opt-in LAN-only report sharing service built with Gin and an embedded Vue viewer, with per-recipient tokens, expiry and IP allowlists, isolated read-only dataset snapshots, and structured search/filter/sort/pagination APIs.

### Changed

- Keep semantic SQL completion as the primary source while merging asynchronous DuckDB PEG Parser suggestions when semantic candidates are sparse or completion is manually requested.

### Fixed

- Resolve relative spreadsheet paths passed to the `rusty_sheet` extension's `read_sheet()`, `read_sheets()`, `analyze_sheet()`, and `analyze_sheets()` functions against the active workspace.

## v2.2.0 - 2026-12-11

### Changed

- Rebuild SQL editor intelligence: context-aware completion (tables, views, CTEs, aliases, schema/catalog members, `INSERT` column lists, ~250 built-in functions with signatures, complete DuckDB keyword/clause/type vocabulary, snippets), identifier quoting for non-ASCII and reserved names, and hover details for tables, columns and functions.
- Underline unknown tables and columns with "did you mean" quick fixes and show an issue count in the status bar.
- Fix dialect word lists so DuckDB-specific keywords and built-in functions are actually highlighted; give quoted identifiers and built-in functions distinct colours.

## v2.1.3 - 2026-11-29

### Added

- Publish a per-user Windows NSIS installer alongside the portable ZIP, with compressed application and CLI payloads, WebView2 bootstrap support, desktop and Start Menu shortcuts, and an uninstall entry.

### Changed

- Prefer the Windows setup installer for in-app updates, while falling back to the portable ZIP when an older release does not provide a setup package.

### Fixed

- Enable CGO and use the MinGW-w64 compiler for macOS and Linux Windows cross-builds so DuckDB's prebuilt Windows bindings compile correctly.

## v2.1.2 - 2026-11-29

### Added

- Watch workspace SQL and QMD files and reload external edits automatically while preserving unsaved editor content through explicit conflict prompts.

### Changed

- Prompt before switching SQL files, QMD files, or workspaces when the active editor contains unsaved changes.

## v2.1.1 - 2026-11-28

### Changed

- Show live download and verification progress for application updates, with clearer failure messages and guards against concurrent update actions.

### Fixed

- Reject PDF rendering for HTML-only QMD templates before Quarto starts, so the editor explains how to enable PDF or Typst output.

## v2.1.0 - 2026-11-26

### Added

- Add a dedicated table editor with table properties, data browsing, row insertion and update, schema relationships, and an ER diagram.
- Add guarded table structure editing for adding and renaming columns, changing column types and nullability, managing defaults and keys, and renaming tables, with DDL preview and confirmation.
- Add DuckDB SQL formatting to the editor, plus formatted read-only previews for DDL, parameterized writes, and schema changes.

### Changed

- Open database tables directly in the table editor and remove the duplicate write-table entry from the SQL analysis page.
- Start the desktop window maximized so high-resolution and 5K displays use the full work area on launch.

### Fixed

- Keep native select menus aligned with the active light or dark theme.

## v2.0.9 - 2026-11-24

### Changed

- Rebalance the Settings page into two independently stacked columns so cards no longer leave blank gaps from row-height mismatches.

## v2.0.8 - 2026-11-24

### Added

- Track the latest stable GitHub Release on startup and every six hours, show an update badge on the Settings rail button, and expose release details in Settings.
- Download the matching macOS, Windows, or Linux package to `Downloads/duckdb-report-updates`, verify it against the published SHA-256 checksum, and open the verified package from Settings.

## v2.0.7 - 2026-11-23

### Changed

- Keep SQL and QMD editing inside CodeMirror and defer Vue model synchronization until typing pauses, while forcing a final synchronization before run, render, save, and blur.
- Refresh only the database catalog after SQL execution and rebuild completions only when the table catalog changes.
- Cache report runtime detection for one minute and reuse the number formatter in query results.
- Enable Linux WebKit GPU acceleration on demand by default, with `DUCKDB_REPORT_WEBVIEW_GPU=never` as a compatibility fallback.
- Default DuckDB to half the available CPU threads and a 60% memory limit, configurable through `DUCKDB_REPORT_THREADS` and `DUCKDB_REPORT_MEMORY_LIMIT`.

## v2.0.6 - 2026-11-21

### Fixed

- Prevent Windows console windows from flashing when the desktop app probes or starts Quarto, R, Python, and system file handlers.

## v2.0.5 - 2026-11-21

### Changed

- Remove the CLI `workflow` command group and its runner wiring. `status` no longer reads workflow metadata, and `doctor` now audits workspace SQL and QMD files directly while ignoring legacy `workflows/current.json`.

## v2.0.4 - 2026-11-20

### Fixed

- Resolve relative SQL file paths against the active workspace for `COPY`, common DuckDB readers, `ATTACH`, and `EXPORT DATABASE`, instead of the desktop process working directory.
- Resolve relative data import paths against the active workspace while leaving absolute paths, URLs, path expressions, and SQL-file-relative `.read` includes unchanged.

## v2.0.3 - 2026-11-20

### Changed

- Move workspace switching and DuckDB export controls into the data asset sidebar, remove the workspace card from Settings, and rebalance the remaining Settings cards into a two-column layout.

## v2.0.2 - 2026-11-20

### Fixed

- Treat only the application default directory as a seeded workspace. User-selected workspaces no longer receive starter folders or `workflows/current.json`; optional directories are created only when files or reports are written.
- Remove the SQL parameter strip so SQL executes exactly as edited and report rendering does not inject preset parameters.
- Make bundled SQL and QMD samples self-contained with `analysis_params`, fixed QMD defaults, and a one-click `run_all.sql` so older demo assets remain usable.
- Render the R sample with `ragg_png` so report generation works when macOS R cannot load X11 or Cairo graphics libraries.
- Remove the obsolete starter `templates/monthly_report.qmd` and provide non-null empty SQL, template, and workflow collections when switching to an empty workspace.

## v2.0.1 - 2026-11-20

### Changed

- Refocus the desktop interface on manual SQL analysis and report generation. Remove the Workflow entry point, Preset sidebar, workflow inspector, and workflow shortcuts while keeping the CLI-compatible backend for existing workspaces.
- Keep report rendering free of preset data SQL; all analysis and chart code lives directly in the QMD script.
- Make the data asset sidebar horizontally resizable, persist the selected width, and expose keyboard resizing plus double-click reset.

## v0.1.11 - 2026-11-19

### Changed

- Tighten dashboard spacing, align the log drawer with the main content gutters, soften card and overlay shadows, brighten the light palette, and use the new application icon in the title bar.

## v0.1.10 - 2026-11-18

### Changed

- Expand the remaining SQL or report pane when its counterpart is collapsed, and return the inspector's grid space to the main workspace when the inspector is hidden.

## v0.1.9 - 2026-11-18

### Fixed

- Exclude bundled example directories from SQL and QMD lists in existing workspaces, remove unchanged unreferenced starter files, and hide known sample tables injected by earlier workspace-switch versions.

## v0.1.8 - 2026-11-18

### Fixed

- Keep existing workspaces isolated by skipping built-in starter SQL, QMD, CSV, and sample tables unless the selected directory is new or is the application's default workspace.

## v0.1.7 - 2026-11-18

### Fixed

- Apply a workspace selected through the directory picker immediately, without requiring a separate settings save from the page header.

## v0.1.6 - 2026-11-18

### Fixed

- Apply workspace path changes immediately by reinitializing the DuckDB session, workflow runtime, and report preview against the selected workspace, while preserving the active workspace if switching fails.

## v0.1.5 - 2026-11-17

### Added

- Add a collapsible database/schema/table asset tree with attached-database status, search, and detach actions.
- Add a CodeMirror SQL editor with Tab-accepted DuckDB keyword, function, table, and column completion plus common keyboard shortcuts.
- Add a Quarto-aware QMD editor with YAML and Quarto completion plus new-document, save-as, and rendering shortcuts.
- Add editor font-size shortcuts and a persistent 11–17px application UI font-size setting.
- Add Parquet export for query results alongside UTF-8 BOM CSV export.
- Add Linux x64 desktop builds, CI verification, and release packaging for WebKitGTK 4.1.
- Discover common Linux Quarto, R, Miniforge, Mambaforge, and app-specific Jupyter installation paths for GUI-launched reports.
- Add `duckdb-report-cli` with JSON commands for workspace status, SQL, imports, report rendering, and workflow validation/execution/import/export.
- Add a read-only `doctor` command for workflow, SQL, QMD, asset, and runtime diagnostics, with opt-in `EXPLAIN`.
- Package the desktop app, CLI, documentation, and companion `duckdb-sql-analytics` Skill together for macOS, Windows, and Linux, with manual snapshot packaging support.
- Publish manually triggered snapshot packages as GitHub prereleases with all platform ZIPs and checksums.

## v0.1.4 - 2026-11-16

### Changed

- Replace sample sales owner names with clearly fictional English placeholders.
- Detect the legacy sample by SHA-256 and refresh both its CSV and DuckDB table without embedding the old names in source code.
- Add resizable and collapsible SQL editor/result panes.
- Add resizable and collapsible QMD/HTML report panes.
- Add syntax highlighting for SQL and QMD editors with synchronized scrolling and line numbers.

## v0.1.3 - 2026-11-15

### Added

- Support multiple report tables with `query_xxx` Preset parameters and `{{table_xxx}}` placeholders.
- Pass report Preset parameters into direct report rendering while preserving workflow runtime overrides.

## v0.1.2 - 2026-11-15

### Fixed

- Resolve QMD `params` defaults when rendering reports outside a workflow.
- Keep `top_n=8` as a compatibility default for earlier monthly report templates.
- Discover Jupyter and Python installed through Python.org Framework, pyenv, Conda, and Windows user installs.
- Force UTF-8 locale for GUI-launched R sessions so Chinese DuckDB strings render correctly.
- Prevent the starter workflow from overwriting the monthly example KPI table schema.

## v0.1.1 - 2026-11-15

### Fixed

- Publish a macOS Universal application for both Apple Silicon and Intel Macs.
- Select a Windows-compatible Chinese report font and normalize report database paths for Windows.

## v0.1.0 - 2026-11-15

### Added

- Local DuckDB SQL workbench with CSV, Excel, JSON, Parquet, and external DuckDB imports.
- Reusable data source, SQL, report, and export presets with editable workflow steps.
- Quarto HTML/PDF rendering with Python, R, and Go-injected report tables.
- Report preview, source download, CSV query export, sorting, search, and fullscreen result tables.
- Workflow ZIP import/export and report packages containing `analysis.duckdb`, QMD, assets, and rendered output.
- Monthly sales example covering table joins, summary tables, pivots, validation, and Python/R reports.
- macOS and Windows application builds based on the `duckui_notebook` icon.
