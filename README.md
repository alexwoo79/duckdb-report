# DuckDB Report Studio

[![CI](https://github.com/alexwoo79/duckdb-report/actions/workflows/ci.yml/badge.svg)](https://github.com/alexwoo79/duckdb-report/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/alexwoo79/duckdb-report)](https://github.com/alexwoo79/duckdb-report/releases)
[![License](https://img.shields.io/github/license/alexwoo79/duckdb-report)](LICENSE)

<p align="center">
  <img src="build/appicon.png" width="160" alt="DuckDB Report Studio icon">
</p>

<p align="center">
  <strong>v3.2.3 · 2027 New Year（2027 元旦特别版）</strong><br>
  结果搜索恢复、不包含筛选与只读 SQL 保存修复 · 2026-12-31
</p>

DuckDB Report Studio 是一款本地优先的 DuckDB + SQL + Quarto 桌面分析工作台。它把数据接入、表结构维护、SQL 分析、参数化查询、报告生成和局域网只读分享放进同一套本地分析体验中。

## 核心能力

- **数据接入与表编辑**：导入 CSV、JSON、Parquet、Excel（`.xlsx` / `.xlsm`）或附接 DuckDB 数据库；浏览库、schema、表与视图；检查表属性、数据和关系图；在 DDL 预览和确认保护下调整表结构。
- **SQL 工作台**：支持多标签同时编辑多个 SQL，标签各自保留参数、执行状态和查询结果；切换标签不会自动重跑，点击“运行”才更新结果；双击标签栏空白处可新建标签。结果区提供执行历史标签，按工作区保留最近 500 次实际执行的 SQL，支持筛选、失败回溯和带语法高亮的格式化 hover 预览。基于上下文补全表、视图、CTE、列、函数、关键字和文件路径，结果表支持分页、全屏、CSV 和 Parquet 导出。
- **参数化查询**：保存只读单条 `SELECT` / `WITH` 页面，支持内联 SQL 或工作区 SQL 文件；自动识别 `$参数` 并配置控件类型、默认值、提示和下拉选项，其中下拉参数既可手动维护，也可按 `表.列` / `模式.表.列` 自动读取该列的 `DISTINCT` 值；通过 DuckDB 原生参数绑定执行。
- **报告生成**：使用支持 Quarto 补全的 QMD 编辑器编写报告，按需结合 Python / Jupyter 或 R，渲染为 HTML 或 PDF；保留 QMD、输出文件、日志和 `analysis.duckdb` 快照，便于复现与审阅。
- **局域网只读分享**：分享报告、授权数据表或参数化查询页面；使用独立只读快照、个人链接、有效期、IP/CIDR 白名单和可选访问密码；接收端支持搜索、筛选、排序、冻结列、列宽调整、汇总、分页、CSV / Excel / PDF 导出及快速打印。
- **本地桌面体验**：三栏工作台、可拖动侧栏、可收起检查器、四套主题、界面字号设置、运行日志、文件变更监听，以及带 SHA-256 校验的应用内更新检查。

## 典型流程

1. 导入数据文件或连接 DuckDB，在表编辑器中检查字段、数据与表结构。
2. 在 SQL 页分析并物化结果表；需要反复下钻的口径可保存为参数化查询页面。
3. 在报告页编写 QMD，读取本次报告的 `analysis.duckdb` 快照并渲染 HTML / PDF。
4. 需要协作时，在局域网分享页选择报告、数据表和查询页面，为接收人生成独立访问链接。

## 安装

从 [GitHub Releases](https://github.com/alexwoo79/duckdb-report/releases) 下载对应平台安装包：

- macOS Universal：`duckdb-report-v*-macos-universal.zip`
- Windows x64：`duckdb-report-v*-windows-amd64-setup.exe` 或便携 ZIP
- Linux x64：`duckdb-report-v*-linux-amd64.zip`

Windows setup 使用 NSIS 按当前用户安装，不需要管理员权限。Quarto、R、Python、PDF 中文字体及资源目录说明见 [安装文档](docs/INSTALL.md)。

## 从源码运行

需要 Go 1.26+、Node.js 20+；生成报告还需要 Quarto 1.8+。Linux 构建需安装 GTK 3 与 WebKitGTK 4.1 开发包。

```bash
make test       # Go 测试 + 前端类型检查与生产构建
make dev        # Wails 热重载开发
make run        # 构建并启动桌面应用
make build-cli  # 构建独立 CLI
```

其他平台构建命令与环境变量见 [Makefile](Makefile) 和 [安装文档](docs/INSTALL.md)。

## CLI

`duckdb-report-cli` 与桌面应用共用工作区、DuckDB、SQL 和 Quarto 能力，`--json` 可输出机器可读结果：

```bash
duckdb-report-cli --workspace /path/to/workspace status --json
duckdb-report-cli --workspace /path/to/workspace query \
  --file example/sql/01_join.sql --limit 100 --json
duckdb-report-cli --workspace /path/to/workspace query \
  --sql 'SELECT $region AS region' --param region=华东 --json
duckdb-report-cli --workspace /path/to/workspace query-page list --json
duckdb-report-cli --workspace /path/to/workspace query-page run <id> \
  --param start_date=2026-01-01 --json
duckdb-report-cli --workspace /path/to/workspace doctor --json
duckdb-report-cli --workspace /path/to/workspace render \
  --template example/reports/monthly_sales_python.qmd \
  --query "SELECT * FROM region_category_pivot" --format html --json
duckdb-report-cli --workspace /path/to/workspace er-diagram \
  --format svg --output exports/er-diagram.svg --json
duckdb-report-cli --workspace /path/to/workspace er-diagram \
  --view workflow --format svg --output exports/er-diagram-workflow.svg --json
duckdb-report-cli --workspace /path/to/workspace er-diagram \
  --format png --output exports/er-diagram.png --scale 2 --json
```

主要命令为 `status`、`query`、`query-page`、`import`、`doctor`、`render`、
`er-diagram` 和 `version`。桌面端 Diagram 页和 CLI 均可导出 SVG 矢量图或高清 PNG；
Diagram 分为“字段关系”和“整体流程”两个视图；CLI 默认 `--view fields` 导出字段关系，
桌面端字段关系只显示当前选中表的直接物理外键；CLI 默认汇总整个工作区的物理外键，
可用 `--table` 聚焦单表，两种方式都不混入 `ER_DIAGRAM`。`--view workflow` 独占读取
`ER_DIAGRAM` 并导出表级流程。CLI 还支持
`--theme dark|light`、`--compact`、`--scale` 和 `--font`。
桌面端切换“全部字段 / 精简字段”只改变字段展开状态，不会重排已拖动的节点；工具栏可
“暂存布局”并“恢复暂存”，暂存内容按工作区、当前表与视图模式隔离保存节点位置、缩放、
平移和字段展开状态。
参数化查询页的创建和编辑仍在桌面界面中完成；CLI 负责列出、查看并按参数执行已保存页面。

## 工作区

默认工作区：

```text
macOS:   ~/Library/Application Support/duckdb_report/
Windows: %APPDATA%\duckdb_report\
Linux:   ${XDG_CONFIG_HOME:-~/.config}/duckdb_report/
```

可通过 `DUCKDB_REPORT_HOME` 切换工作区。核心内容：

```text
workspace.duckdb     当前工作库
data/                数据文件
sql/                 SQL 源文件
templates/           QMD 模板与资源
runs/<run-id>/       报告、日志与分析快照
query-pages.json     参数化查询页面
workspace.format.json 工作区格式版本与迁移元数据
```

## 技术结构

- `main.go` / `app*.go`：Wails 桌面入口、长操作并发边界与前后端绑定
- `internal/database`：DuckDB 会话、导入、SQL 执行与表编辑
- `internal/report`：Quarto 渲染与报告快照
- `internal/share`：局域网分享服务、访问控制、只读查询与导出
- `internal/update`：GitHub Release 跟踪与更新包校验
- `internal/workspace`：工作区、模板、文件监听与产物管理
- `frontend`：Vue 3 + TypeScript + Vite
- `cmd/duckdb-report-cli`：独立命令行入口
- `skill/duckdb-sql-analytics`：Agent 可安装的 DuckDB SQL 分析与 Studio 集成 Skill
- `skill/excel-config-extractor`：仅在明确需要时调用的复杂 Excel 特定收集与检查 Skill

桌面应用面向本地单用户使用。局域网分享只暴露隔离的只读分享库与白名单查询接口，不接受任意 SQL；启用访问密码也不能替代 HTTPS 对局域网链路的加密。

## Agent 协作

仓库内置两套 Agent Skill：

- [DuckDB SQL Analytics Skill](skill/duckdb-sql-analytics/SKILL.md)：SQL-first 穿透分析、
  数据校验、时间序列、R/Python 高级建模、参数化查询、Quarto 报告和 Studio CLI 协作。
- [Excel Config Extractor Skill](skill/excel-config-extractor/SKILL.md)：复杂 Excel 只读探查、
  YAML 定位规则、跨工作簿提取、行级比对、合计校验和可复跑 R 批处理。它是专项工具，
  仅在用户明确提出复杂 Excel 特定收集或检查需求时调用；普通表格仍用 DuckDB/pandas/Polars。
- [Excel Config Extractor Go Skill](skill/excel-config-extractor-go/SKILL.md)：同一
  YAML 配置契约的 Go CLI + `excelize` 实现，提供 `inspect`、`validate`、`extract`
  子命令，适用于需要单二进制分发和跨平台批处理的场景；与 R 版的逐项对比见
  [go-vs-r-comparison.md](skill/excel-config-extractor-go/references/go-vs-r-comparison.md)。

SQL 负责可信数据准备与结果底座，R/Python 在必要时承担复杂分析与模型验证。CLI、桌面
应用和 Skill 共享同一套工作区契约；Agent 优先调用 `duckdb-report-cli`，创建或修改查询页、
分享授权等桌面状态再交给应用界面。

安装到 Codex：

```bash
mkdir -p "${CODEX_HOME:-$HOME/.codex}/skills"
cp -R skill/. "${CODEX_HOME:-$HOME/.codex}/skills/"
```

## 文档

- [安装与运行环境](docs/INSTALL.md)
- [架构决策记录](docs/adr/README.md)
- [更新日志](CHANGELOG.md)
- [参与贡献](CONTRIBUTING.md)
- [许可证](LICENSE)
