# DuckDB Report Studio

[![CI](https://github.com/alexwoo79/duckdb-report/actions/workflows/ci.yml/badge.svg)](https://github.com/alexwoo79/duckdb-report/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/alexwoo79/duckdb-report)](https://github.com/alexwoo79/duckdb-report/releases)
[![License](https://img.shields.io/github/license/alexwoo79/duckdb-report)](LICENSE)

<p align="center">
  <img src="build/appicon.png" width="160" alt="DuckDB Report Studio icon">
</p>

一个以 SQL 为中心的本地 DuckDB + Quarto 分析工作台。界面使用 Vue 3 + TypeScript，桌面壳与执行层使用 Go + Wails。桌面版围绕 SQL 执行、参数化下钻查询、报告生成、数据资产浏览与局域网只读分享组织页面。

## 能力

- 接入 CSV、JSON、Parquet、Excel（`.xlsx` / `.xlsm`）和 DuckDB 数据库。
- 数据资产按 database → schema → table/view 分层浏览，支持 attached database、只读状态和断开连接。
- “数据与分析资产”侧栏支持拖动、键盘方向键和双击恢复默认宽度，较长的表名可以完整展开。
- SQL 编辑、保存、执行与结果表格分页展示。
- SQL 编辑器根据当前查询上下文提示 DuckDB 关键字、子句、函数、类型、表、视图、CTE 和列（字段），支持别名点号列提示与 `INSERT` 目标列提示。
- SQL 补全会在输入时自动出现，也可用 `⌘/Ctrl + Space` 主动触发；Tab 接受候选。编辑器同时支持运行、保存、搜索和注释快捷键。
- SQL 支持 DuckDB 原生命名参数 `$name`：编辑器自动识别参数并生成输入项，通过参数绑定执行，不将输入拼接进 SQL。
- 可保存参数化查询页面：SQL 文件可选、内联 SQL 可用、输入控件名称与类型可配置，并支持通过局域网分享 API 获取通用表格结果。
- 表、列和函数支持悬浮说明；未知表或列会显示下划线，并提供“你是不是想输入”的快速修复候选。
- 查询结果支持全屏查看，并导出 UTF-8 BOM CSV 或压缩 Parquet 文件。
- QMD 编辑器支持 Quarto YAML、代码块选项、短代码和交叉引用补全，新建、另存以及 HTML/PDF 渲染快捷键。
- SQL/QMD 编辑器支持 `⌘/Ctrl + -/+` 调整字号；设置页支持 11–17px 界面字体大小。
- 手工分析路径固定为“打开 SQL → 运行并物化结果表 → 在 QMD 编写分析代码 → 生成 HTML/PDF”。
- 报告页不预设数据 SQL；Python、R、图表和最终表格代码全部由用户在 QMD 中维护。
- 报告同时保留 QMD、HTML/PDF、日志与 `analysis.duckdb` 快照，便于审阅和复用。
- 报告页支持局域网只读分享：按接收人生成独立 token、有效期和可选 IP 白名单，通过 Gin API 与 Vue 查看页浏览报告并检索授权数据表。
- 报告快照与分享数据源相互独立：选择报告只决定分享的 HTML，分享页候选数据表和保存后的分享库统一来自当前工作库快照。
- 工作区 SQL、QMD 文件发生变化后会自动刷新对应文件列表；报告产物变化后会自动刷新报告列表和分享页当前数据源，无需重启应用。
- macOS、Windows 与 Linux 发布包支持原生桌面运行，界面沿用 `duckui_notebook` 的图标与视觉风格。
- SQL 直接按编辑器内容执行；仅在 SQL 使用 `$参数` 时显示对应输入项。QMD 在报告运行目录直接读取 `analysis.duckdb`。
- SQL 中的 `COPY`、`read_csv`、`read_parquet`、`ATTACH` 等文件路径以当前工作区为基准解析；`.read` 继续相对当前 SQL 文件解析。
- SQL 与报告执行日志、独立产物目录和最近产物入口。
- 数据资产栏可直接切换工作区、打开工作区目录或导出数据库；设置页用于应用显示名、主题、界面字号和报告运行时状态。
- 应用启动后静默跟踪 GitHub 最新正式 Release，并在左下角设置按钮显示新版本角标；设置页可查看发布说明、下载当前平台更新包并校验 SHA-256。
- 工作区可导出为独立 `.duckdb` 发布快照，使用 R DuckDB 驱动可读取的兼容存储格式。
- 深色/浅色主题，布局延续 `duckui_notebook` 的三栏工作台和低干扰工具栏风格。

## SQL 编辑器提示

SQL 页会根据光标所在的语句、子句和表达式位置筛选候选，而不是始终展示同一份固定列表。

| 输入位置 | 示例 | 主要候选 |
| --- | --- | --- |
| 语句开头或子句边界 | `SEL`、`WHERE `、`GROUP BY ` | DuckDB 语句关键字、子句关键字和相关代码片段 |
| 表位置 | `FROM `、`JOIN ` | 当前工作库中的表、视图、CTE、架构成员和表函数 |
| 表达式或条件 | `SELECT `、`WHERE ` | 当前 `FROM` / `JOIN` 查询链中的列、表别名、函数、类型、关键字和代码片段 |
| 限定列名 | `FROM sales s WHERE s.` | 表别名对应的列；CTE 和子查询也会参与列推导 |
| 点号成员 | `schema.`、`catalog.` | 对应架构中的表，或数据库中的架构 |
| `INSERT` 列列表 | `INSERT INTO sales (` | 目标表的实际列名 |
| 文件路径 | `FROM 'data/`、`read_csv('data/` | 当前工作区内可读取的目录和数据文件 |

输入时会自动打开候选列表；也可以使用 `⌘/Ctrl + Space` 重新触发。继续输入可过滤候选，按 Tab 接受当前项。非 ASCII 或与保留字冲突的标识符会自动加双引号。

当前语义分析器负责表、别名、CTE、列和 `INSERT` 目标列。当它没有候选、候选很少或用户主动触发补全时，编辑器会异步请求 DuckDB PEG Parser 的建议作为语法后备；两者会合并去重，并优先保留当前查询上下文中的列。

编辑器还会读取当前 DuckDB 会话中的函数目录。扩展执行 `LOAD` 后，新增的标量函数、表函数、签名和说明会进入自动补全，不需要重新启动应用；静态内置函数目录仅用于尚未加载扩展时的兜底。

将鼠标移到表、列或函数上可查看来源、类型、函数签名等说明。若查询引用了未找到的表或列，编辑器会标记问题，并在悬浮提示中给出“你是不是想输入”的快速修复候选。

## 参数化查询

SQL 中的查询参数使用 DuckDB 原生命名参数，而不是自定义字符串模板。例如：

```sql
WITH params AS (
    SELECT CAST($target_contract AS VARCHAR) AS target_contract
)
SELECT
    b."合同编号",
    b."分项合同额"
FROM "收支合同台账_分项" AS b
CROSS JOIN params AS p
WHERE b."合同编号" = p.target_contract;
```

SQL 编辑器会自动识别 `$target_contract` 并显示输入框，运行时通过 `sql.Named` 绑定参数。也可以使用 DuckDB 的 `PREPARE ... EXECUTE ...` 直接执行同一类命名参数 SQL；未提供参数值时，DuckDB 会按原生行为拒绝执行。

“查询”页面用于把这类 SQL 保存为可重复使用的下钻页面：

- SQL 来源可选工作区内的 `.sql` 文件，也可以直接使用内联 SQL；引用文件时每次运行都读取最新文件内容。
- 页面会从 SQL 自动识别 `$参数`，可逐个配置显示名称、控件类型、是否必填、默认值、提示文字和下拉选项。
- 查询页面只允许单条只读 `SELECT` / `WITH ... SELECT`，不得包含写入、建表、附加数据库或多语句。
- 运行结果使用通用表格输出，包含列顺序、行数据、截断标记和耗时；桌面端使用现有结果表格展示。
- 查询页面定义保存在工作区根目录的 `query-pages.json` 中。

## 技术结构

```text
main.go / app.go    Wails 桌面入口与前端绑定
internal/cli        CLI 命令树与无界面工作区执行
internal/database   DuckDB 会话、数据导入、SQL 执行
internal/report     Quarto 渲染与报告表格生成
internal/share      局域网分享服务、访问控制与只读查询 API
internal/update     GitHub Release 跟踪、平台包选择与校验下载
internal/workspace  工作区、模板、参数与产物管理
internal/preview    受控 HTML/PDF 预览路由
frontend            Vue 3 + TypeScript + Vite
example             四表 Join → 汇总 → 透视 → Python/R 报告完整样例
```

依赖采用显式构造器手工注入，没有引入 DI 框架。工作台仍是单用户本地应用，SQL 与 QMD 被设计为可直接执行，因此不应作为多租户远程服务暴露。局域网分享服务使用独立只读分享库和结构化查询接口，不开放工作库或任意 SQL。

## 安装

普通用户请从 [GitHub Releases](https://github.com/alexwoo79/duckdb-report/releases) 下载：

- `duckdb-report-v*-macos-universal.zip`
- `duckdb-report-v*-windows-amd64-setup.exe`（推荐）
- `duckdb-report-v*-windows-amd64.zip`
- `duckdb-report-v*-linux-amd64.zip`

Windows setup 使用 NSIS 按当前用户安装，不需要管理员权限，会创建桌面与开始菜单
快捷方式、注册卸载入口，并在首次安装时按需补齐 WebView2 Runtime。ZIP 仍作为免安装版本保留。

详细环境、Quarto、R、Python、PDF 中文字体及资源目录说明见 [安装文档](docs/INSTALL.md)。

## 软件更新

应用启动后会查询 GitHub 最新正式 Release，并每隔六小时再次检查。发现比当前版本更新的正式发布时，左下角“设置”按钮会出现版本角标；设置页会展示 Release 说明、当前平台对应安装包和下载入口。

更新包保存在用户下载目录的 `duckdb-report-updates/` 子目录中。下载完成前会对照 Release 内的 `checksums.txt` 校验 SHA-256，校验失败的文件不会替换已有更新包。应用不会直接覆盖正在运行的安装；点击“打开更新包”后，可按操作系统提示完成替换或安装。

## 局域网分享

在报告页点击“局域网分享”会进入独立的全宽分享管理页，可为该工作区启用临时只读分享：

1. 选择要监听的局域网 IPv4 网卡和端口（默认 `41735`），启动分享服务。
2. 可以选择一份已经渲染为 HTML 的报告，也可以选择参数化查询页面，或不选择报告、只勾选允许接收人查询的数据表。选择报告只决定分享的 HTML；下方可选数据表始终来自当前工作库快照。未选择报告时，不包含报告 HTML。“已保存分享”列表会明确标注“含报告”或“无报告”，并显示数据表与查询页面数量。
3. 每个分享可独立开启“访问密码”。启用后，接收人打开对应分享的 HTML 页面时会先看到密码输入页，验证通过后才能进入图文报告和授权数据表；修改密码或关闭密码后，已有访问会话立即失效。
4. 为每个接收人单独生成链接，可附加有效期和 IP/CIDR 白名单；已有链接可随时重新读取和复制。个人链接停止后可以恢复，过期后需删除并重新生成；停用或过期的记录可以单条删除，也可以一键清理。每个分享也可单独停止或恢复，不影响其他分享。
5. 接收人打开个人链接后，可以从顶部导航在图文报告、各授权数据表和已授权查询页面之间分项切换；数据表支持搜索、排序、分页和按需筛选，查询页面按配置的参数表单执行。

共享数据表会固定表头，并在表格底部显示筛选后汇总行：普通数值列显示合计和非空数量，名称包含“率、比例、占比、百分比、平均、均值”的列即使以文本保存，也会安全解析数字后显示均值和数量；其他文本列显示非空数量。工具栏的“合计按万”可将合计值除以 10,000 并以两位小数显示，均值不受影响。“选择列”和“冻结列”可按当前可见列顺序隐藏列或将左侧一列或多列锁定。

数据预警沿用 AB 台账规则：比率类列的值超过 `100` 时以橙色高亮，任意数值小于 `0` 时以红色高亮，悬浮可查看具体预警原因。

工具栏“导出”支持将当前搜索、筛选和排序命中的全部数据导出为 UTF-8 CSV 或 Excel `.xlsx`。导出只包含当前可见列，不受当前分页限制；单次最多导出 100,000 行，超过时需先缩小筛选范围。

服务只绑定所选局域网 IP，不监听 `0.0.0.0`，也不包含公网发布、域名或隧道配置。关闭应用或点击“停止分享服务”后端口立即释放；再次启动后，未过期且未停用的个人链接会重新生效。被分享设备必须处于同一局域网，并允许系统防火墙放行入站访问。

分享使用 256 位随机 token。浏览器链接把 token 放在 URL fragment 中，换取短期 HttpOnly 会话 Cookie 后立即从地址栏移除。鉴权使用 token 摘要，便于管理端再次读取链接的 token 密文保存在本地工作区的受保护密钥文件中；公开 API 不返回 token，也不返回其他接收人的链接。访问密码只保存随机盐 PBKDF2-SHA256 哈希，不保存明文，也不出现在分享链接或页面地址中；密码错误尝试按接收人与来源地址限速，修改密码、关闭密码或停止个人链接后，旧会话立即失效。当前分享服务通过局域网 HTTP 传输，访问密码用于限制页面访问，不能替代 HTTPS 对网络链路的加密。报告 HTML 在隔离的 iframe 中运行，报告目录中的 `analysis.duckdb`、QMD、SQL、日志等非页面资源不会被下载。

升级前生成、只保存摘要的旧链接无法直接找回；接收人列表会显示“重建链接”，确认后会生成并复制新链接，同时使旧链接失效。

分享页会分别显示报告渲染时间、当前工作库数据快照时间和已保存分享的数据快照时间。报告运行目录中的 `analysis.duckdb` 仅用于报告渲染与复现，不作为分享数据源；保存分享时会从当前工作库创建独立快照，只把选中的表复制到分享库。工具栏中的“刷新数据快照”会再次从当前工作库创建新快照，只替换分享库内已经授权的数据表，不重新渲染报告 HTML，也不会自动暴露新建表。每个分享库仅包含选中的表副本；分享 API 不接受自定义 SQL，只接受白名单字段上的筛选、搜索、排序和分页。

分享管理页会监听 `runs/` 下报告目录和 `report*.html/pdf` 的变更，并自动刷新报告列表及当前数据表候选；报告文件更新后无需重启应用。

分享勾选查询页面后，页面定义和当前工作库隔离快照会随分享一起保存。接收人只能提交参数值，不能提交任意 SQL。查询 API：

```http
POST /api/v1/shares/<shareId>/queries/<queryId>/run
Content-Type: application/json
Authorization: Bearer <token>

{
  "params": {
    "target_contract": "CRCCRE-JT-JTZB-GL.CPYF-2021-001"
  }
}
```

通用响应：

```json
{
  "queryId": "qry_contract_drilldown",
  "columns": ["记录类型", "序号", "合同编号", "名称"],
  "rows": [],
  "rowCount": 0,
  "truncated": false,
  "elapsedMs": 25,
  "parameters": ["target_contract"]
}
```

分享查询在独立 DuckDB 快照上以只读方式执行，并继续使用现有 token、访问密码、超时和并发限制。“刷新数据快照”会同时刷新分享数据表和参数化查询所使用的工作库快照；查询定义本身在保存分享时固定，修改 SQL 或参数配置后需更新分享设置。

参数查询结果页复用数据表分享页的完整表格交互与样式，支持字段搜索、条件筛选、排序、列显示控制、冻结列、汇总行、列宽拖拽/自动适应、分页以及按当前筛选结果导出 CSV 或 Excel。

未启用访问密码时，API 客户端可以直接用个人 token 作为 Bearer 凭据。例如：

```bash
curl -H "Authorization: Bearer <token>" \
  http://192.168.1.20:41735/api/v1/shares/<shareId>/meta

curl -X POST \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"page":1,"pageSize":50,"search":"Alice","sort":[{"column":"amount","direction":"desc"}],"filters":[]}' \
  http://192.168.1.20:41735/api/v1/shares/<shareId>/datasets/<datasetId>/query
```

启用访问密码后，token 不能单独作为 Bearer 凭据访问数据。API 客户端需要先提交 token 和密码换取会话 Cookie，再在后续请求中携带该 Cookie：

```bash
curl -c share-cookie.txt -X POST \
  -H "Content-Type: application/json" \
  -d '{"token":"<token>","password":"<password>"}' \
  http://192.168.1.20:41735/api/v1/shares/<shareId>/session

curl -b share-cookie.txt \
  http://192.168.1.20:41735/api/v1/shares/<shareId>/meta
```

可用的筛选操作为 `contains`、`eq`、`neq`、`gt`、`gte`、`lt`、`lte`、`is_null`、`not_null`；单页最多 200 行，单次查询默认 15 秒超时。

## 源码构建环境

- Go 1.26+
- Node.js 20+
- Wails 2.13.0（`make` 会自动运行固定版本，无需单独安装 CLI）
- Quarto 1.8+
- PDF 默认使用 Quarto 内置 Typst；只有自定义 LaTeX 格式时才需要 LaTeX 发行版
- 示例提供 Python/Jupyter 与 R 两套 Quarto 报告
- Linux 构建需要 GCC、GTK 3 与 WebKitGTK 4.1 开发包；Ubuntu 24.04/Debian 13 可安装 `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`

当前机器上的检测结果：

```text
DuckDB  v2.0.0 / go-duckdb v2.20000.0
Quarto  1.8.26
Wails   2.13.0
```

### 交互性能设置

DuckDB 默认使用机器一半逻辑核心，并将单进程内存上限设为物理内存的 60%。
可在启动应用前覆盖：

```bash
DUCKDB_REPORT_THREADS=4 \
DUCKDB_REPORT_MEMORY_LIMIT=4GB \
duckdb_report
```

Windows PowerShell：

```powershell
$env:DUCKDB_REPORT_THREADS = "4"
$env:DUCKDB_REPORT_MEMORY_LIMIT = "4GB"
.\duckdb_report.exe
```

`DUCKDB_REPORT_THREADS` 接受 1–1024 的整数；
`DUCKDB_REPORT_MEMORY_LIMIT` 接受 `B`、`KB`、`MB`、`GB`、`TB` 或百分比。

Linux WebKit 默认使用按需 GPU 加速。如果某些 Wayland/GPU 驱动组合出现空白窗口，
可关闭硬件加速后重启：

```bash
DUCKDB_REPORT_WEBVIEW_GPU=never duckdb_report
```

也可设为 `always` 强制启用，或设为 `on-demand` 恢复默认策略。

## 构建与运行

```bash
make          # 类型检查、测试并构建当前平台应用
make dev      # Wails 热重载开发（Linux 自动使用 WebKitGTK 4.1 标签）
make test     # Go 测试 + Vue TypeScript 构建
make run      # 构建后打开应用
make build-cli # 构建独立 CLI
make build-linux  # 在 Linux 原生环境构建 x64 程序
make build-windows # 构建 Windows x64 程序和 NSIS 安装包
```

输出：

```text
build/bin/duckdb_report.app
build/bin/duckdb_report.exe
build/bin/duckdb_report-amd64-installer.exe
build/bin/duckdb_report
build/bin/duckdb-report-cli
build/bin/duckdb-report-cli.exe
```

也可以直接使用：

```bash
wails build -trimpath -ldflags="-s -w"
wails build -platform linux/amd64 -tags webkit2_41 -trimpath -ldflags="-s -w"
# Windows 原生环境
wails build -platform windows/amd64 -nsis -installscope user -webview2 download -trimpath -ldflags="-s -w"
# macOS/Linux 交叉构建
CGO_ENABLED=1 CC=x86_64-w64-mingw32-gcc CXX=x86_64-w64-mingw32-g++ \
  wails build -platform windows/amd64 -nsis -installscope user -webview2 download \
  -trimpath -ldflags="-s -w"
```

DuckDB 使用带 CGO 的 Windows 预编译静态库。macOS 交叉构建请先执行
`brew install mingw-w64 makensis`；Linux 安装对应的 MinGW-w64 交叉编译器和 NSIS。
`make build-windows` 会自动启用 CGO 并使用 `x86_64-w64-mingw32-gcc/g++`。

Linux 默认使用 `webkit2_41` 构建标签，并通过 `GOTOOLCHAIN=go1.26.0` 固定已验证的 Wails 2.13 工具链。`make dev`、`make build` 和 `make build-linux` 会通过 Go 运行项目固定的 Wails CLI，避免系统中其他版本管理器把 `wails` 绑定到不兼容的 Go 版本。需要兼容仍只提供 WebKitGTK 4.0 的旧发行版时，可使用 `make dev LINUX_WEBKIT_TAGS=webkit2_40` 或 `make build-linux LINUX_WEBKIT_TAGS=webkit2_40`，并在目标发行版上验证对应开发包。

GitHub Actions 的 `v*` 标签发布会分别编译 macOS Universal（Apple Silicon + Intel）、Windows x64 和 Linux x64。Windows 同时发布 NSIS setup 与便携 ZIP；也可以手动触发 `Release` 工作流：默认上传三平台 snapshot 包，并创建 `snapshot-<short-sha>` 预发布页面。每个包都包含桌面程序、CLI、安装文档和同一提交的 `duckdb-sql-analytics` Skill。

## CLI 自动化

桌面二进制在带子命令时进入 CLI 模式；发布包同时提供独立的
`duckdb-report-cli`，避免 Windows GUI 子系统影响控制台输出。CLI 与 GUI
共用工作区、DuckDB、SQL 与 Quarto 报告能力。

```bash
duckdb-report-cli --workspace /path/to/workspace status --json
duckdb-report-cli --workspace /path/to/workspace query \
  --file examples/monthly_sales/sql/01_join.sql --limit 100 --json
duckdb-report-cli --workspace /path/to/workspace doctor --json
duckdb-report-cli --workspace /path/to/workspace render \
  --template examples/monthly_sales/reports/monthly_sales_python.qmd \
  --format html --query "SELECT * FROM region_category_pivot" --json
```

主要命令：

- `status`：工作区、DuckDB、Quarto、R、Python、Jupyter、表和数据源状态。
- `query`：执行文件或内联 SQL，支持 `.read`。
- `doctor`：只读检查工作区 SQL、QMD、资源路径和运行时依赖。
- `import`：导入 CSV、JSON、Parquet、Excel 或附加 DuckDB。
- `render`：渲染 QMD 为 HTML/PDF；QMD 直接读取运行目录中的报告快照。

`--json` 将机器可读结果写到 stdout，诊断写到 stderr；退出码 `0`
表示成功，`1` 表示运行错误，`2` 表示参数或命令使用错误。应用正在运行时不要用
CLI 并发写同一个 `workspace.duckdb`。

`doctor` 发现 error 时返回退出码 `1`；warning 默认不阻断，使用 `--strict`
可将 warning 也视为失败。它不自动修改 SQL 或业务口径。

## 工作区

默认工作区：

```text
macOS:   ~/Library/Application Support/duckdb_report/
Windows: %APPDATA%\duckdb_report\
Linux:   ${XDG_CONFIG_HOME:-~/.config}/duckdb_report/
```

可用环境变量切换：

```bash
DUCKDB_REPORT_HOME=/path/to/workspace wails build
```

目录内容：

```text
workspace.duckdb
data/
sql/
templates/
runs/<run-id>/report.qmd
runs/<run-id>/report.html
runs/<run-id>/report.pdf
runs/<run-id>/analysis.duckdb
runs/<run-id>/quarto.log
exports/<package-name>.zip
query-pages.json
examples/monthly_sales/
```

只有应用默认工作区会在首次启动时复制内置示例和月度销售样例。通过设置页选择的任意工作区不会被识别为示例工作区；应用只会在该目录创建按需使用的 `workspace.duckdb`，不会预建 `data/sql/templates/runs` 目录。

设置保存在独立文件：

```text
~/Library/Application Support/duckdb_report/settings.json
```

Windows 对应 `%APPDATA%\duckdb_report\settings.json`，Linux 对应 `${XDG_CONFIG_HOME:-~/.config}/duckdb_report/settings.json`。

通过数据资产栏选择新的工作区目录后会立即切换，并重新加载 SQL、QMD、数据库表和报告产物。用户选择的工作区只读取现有内容，不会注入内置示例、工作流或目录骨架；SQL、模板和报告目录只在用户保存或生成产物时按需创建。只有应用默认工作区会初始化示例资产。现有工作区数据不会自动迁移，需要时自行复制目录。通过 `DUCKDB_REPORT_HOME` 启动时，环境变量优先于设置文件中的工作区。

数据管理支持两种清理方式：

- 点击数据源旁的 `×` 只移除该导入表或外部数据库连接。
- “清空工作库”会删除当前工作库中的用户表、视图和外部连接；SQL、QMD 和报告文件不会删除。

数据资产栏中的“导出数据库”会生成完整工作库 `.duckdb` 快照，便于组合分析结果并作为发布数据交付。导出使用兼容存储版本，可供 R DuckDB 驱动和常见 DuckDB 客户端读取。

“数据与分析资产”中的导入行为：

- CSV、JSON、Parquet、Excel 会进入工作库 `workspace.duckdb`，成为可查询表。
- DuckDB 文件以外部 catalog 附加，不会复制数据库内容。
- 导入完成后直接生成可查询的数据表，不创建 Preset 或工作流步骤。

## QMD 运行时

QMD 不一定需要 R 或 Python：

- 纯 Markdown / HTML 报告不需要脚本运行时。
- 显式包含 ```` ```{r} ```` 代码块时，需要 Quarto 能找到 R/Rscript。
- 显式包含 ```` ```{python} ```` 代码块时，需要 Python 与 Jupyter。
- PDF 默认由 Quarto 内置 Typst 生成。
- PDF 中文字体会根据 macOS、Windows 或 Linux 自动选择，也可在 QMD 的 `params` 中覆盖。

报告页会实时识别当前 QMD 的依赖；缺少运行时时会禁用渲染按钮并说明替代方案。
QMD 在报告运行目录中直接打开自动生成的只读 `analysis.duckdb` 快照。

## 手工分析

桌面版采用手工 SQL 分析路径：

1. 在 SQL 页选择或新建 `.sql` 源文件。
2. 手工运行 SQL，并使用 `CREATE OR REPLACE TABLE` 将每个分析结果物化为可查询表。
3. 检查结果与质量问题，确定报告需要展示的最终结果表。
4. 选择 QMD，在脚本块中自行编写数据读取、计算和图表代码。
5. 在 QMD 中直接连接 `analysis.duckdb`，生成 HTML 或 PDF。

报告运行目录同时保留：

```text
runs/<run-id>/
  report.qmd
  report.html 或 report.pdf
  analysis.duckdb
  quarto.log
  assets/
```

旧工作区中可能残留的 `workflows/current.json` 不再由 CLI 读取或校验。

## 验证

```bash
gofmt -w .
make test
```

在 Linux 上直接调用 Go 工具链时需带桌面后端标签：`go test -tags webkit2_41 ./...`。

当前测试覆盖：

- `{{variable}}` 替换和路径越界防护
- DuckDB 多语句查询
- `.read` SQL 嵌套文件展开
- Excel 导入
- 报告表格 HTML 转义
- 旧版 `{{table}}` 兼容注入顺序
- 预览文件路由和目录穿越拦截
- 报告数据库快照与数据库发布包
- SQL/QMD 与报告产物文件监听及列表自动刷新
- 报告分享与当前工作库数据源解耦、按白名单物化分享库
- DuckDB 原生命名参数识别、参数化查询页面与分享查询 API
- 跨平台 PDF 中文字体选择

## Agent 协作

推荐配合 [DuckDB SQL Analytics Skill](https://github.com/alexwoo79/skills_plugins/tree/main/codex-skills/duckdb-sql-analytics)
使用。Skill 负责定位 SQL 源文件、确认数据表、物化分析结果和生成 QMD 报告；桌面程序
提供实际的 DuckDB、Quarto 和结果审阅能力。

安装 Skill：

```bash
git clone https://github.com/alexwoo79/skills_plugins.git
mkdir -p "${CODEX_HOME:-$HOME/.codex}/skills"
cp -a skills_plugins/codex-skills/duckdb-sql-analytics \
  "${CODEX_HOME:-$HOME/.codex}/skills/"
```

典型 Agent 分析路径：

```text
$duckdb-sql-analytics
  → 定位工作区与 SQL 源文件
  → query 执行并物化各结果表
  → 检查表、行数和质量问题
  → render 生成 HTML/PDF
  → 用户按需在 GUI 审阅报告
```

对应命令：

```bash
duckdb-report-cli --workspace /path/to/workspace status --json
duckdb-report-cli --workspace /path/to/workspace doctor --json
duckdb-report-cli --workspace /path/to/workspace query \
  --file examples/monthly_sales/sql/03_pivot.sql --json
duckdb-report-cli --workspace /path/to/workspace render \
  --template examples/monthly_sales/reports/monthly_sales_python.qmd \
  --query "SELECT * FROM region_category_pivot" --format html --json
```

Agent 主要读写工作区中的：

- `sql/*.sql`
- `templates/*.qmd`
- `runs/<run-id>/`

CLI 适合自动化执行，GUI 适合人工审核、编辑和预览产物。运行前建议先检查
SQL/QMD 权限，因为该工作台刻意保留了本地分析工具的完整表达能力。
