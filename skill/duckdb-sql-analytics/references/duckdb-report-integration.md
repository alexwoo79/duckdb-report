# DuckDB Report Studio 集成

只有任务涉及 DuckDB Report Studio 工作区、参数化查询页、QMD 报告、报告产物或局域网分享时
读取本文件。
纯 DuckDB CLI 分析不需要这些约束。

配套文档：

- 源码与 README：<https://github.com/alexwoo79/duckdb-report>
- 安装、CLI 与运行时：<https://github.com/alexwoo79/duckdb-report/blob/main/docs/INSTALL.md>
- Agent 协作说明：<https://github.com/alexwoo79/duckdb-report/tree/main#agent-协作>

## 应用边界

DuckDB Report Studio 是本地 Wails 桌面工作台：

- 将 CSV、JSON、Parquet、Excel 导入 `workspace.duckdb`，将外部 DuckDB 作为 catalog 附加。
- 执行多语句 SQL 与 `.read`，展示结果并导出 CSV/Parquet。
- 在表数据工作台中浏览、筛选、排序、更新、导出和调整表结构。
- 保存带 `$name` 原生命名参数的只读查询页，并配置参数控件。
- 用 QMD 编写分析报告，由 Quarto 渲染 HTML/PDF。
- 每次渲染生成独立 run 目录，其中包含 QMD、报告、`analysis.duckdb` 和日志。
- 通过局域网只读分享发布报告、授权数据和参数化查询页，支持密码、个人链接、有效期与
  CIDR 白名单。

应用采用手工 SQL + QMD 流程，不提供 Workflow、Preset、Step、runner 或工作流 ZIP
命令。`workflows/current.json` 是旧版本残留，不应读取、修改或作为任务状态来源。

两个入口：

- `duckdb-report-cli`：headless CLI，优先用于 Agent、脚本和 CI。
- `duckdb_report`：无参数启动 GUI；带子命令时使用同一 CLI 命令树。

```text
duckdb-report-cli status
duckdb-report-cli doctor
duckdb-report-cli query
duckdb-report-cli query-page
duckdb-report-cli import
duckdb-report-cli render
duckdb-report-cli er-diagram
duckdb-report-cli version
```

应用不提供供 Agent 驱动 GUI 的本机控制 HTTP/RPC API；Agent 应调用 CLI，而不是直接调用
Wails 前端绑定。局域网分享服务运行后会开放受令牌、密码、有效期和 CIDR 限制的只读
查看接口，供分享页面查询已授权的元数据、数据表和查询页；不要把它当作应用控制接口或
用于绕过分享权限。

## 定位工作区

优先级：

1. 显式 `--workspace`。
2. `DUCKDB_REPORT_HOME`。
3. `settings.json` 中保存的 workspace。
4. 默认目录：

```text
macOS:   ~/Library/Application Support/duckdb_report
Windows: %APPDATA%\duckdb_report
Linux:   ${XDG_CONFIG_HOME:-~/.config}/duckdb_report
```

标准工作区：

```text
workspace.duckdb
sources.json
query-pages.json
data/
sql/
templates/
  assets/
runs/<run-id>/
exports/
shares/
examples/monthly_sales/
```

开始编辑前先检查实际文件，不要假设示例目录存在：

```bash
find sql templates data -maxdepth 3 -type f 2>/dev/null | sort
duckdb-report-cli --workspace <workspace> status --json
```

不要无条件覆盖现有 SQL 或 QMD。优先使用带任务语义的新文件名；需要替换用户文件时先确认。

## CLI 契约

优先解析 `duckdb-report-cli`；开发目录中也可使用 `duckdb_report <子命令>`。

```bash
duckdb-report-cli --workspace /path/to/workspace status --json
duckdb-report-cli --workspace /path/to/workspace doctor --json
duckdb-report-cli --workspace /path/to/workspace doctor --explain --json
duckdb-report-cli --workspace /path/to/workspace query \
  --file sql/query.sql --limit 100 --json
duckdb-report-cli --workspace /path/to/workspace query \
  --sql 'SELECT $region AS region' --param region=华东 --json
duckdb-report-cli --workspace /path/to/workspace query-page list --json
duckdb-report-cli --workspace /path/to/workspace query-page show <id> --json
duckdb-report-cli --workspace /path/to/workspace query-page run <id> \
  --param start_date=2026-01-01 --json
duckdb-report-cli --workspace /path/to/workspace import \
  --file data/source.csv --table source --json
duckdb-report-cli --workspace /path/to/workspace render \
  --template templates/report.qmd --format pdf --json
duckdb-report-cli --workspace /path/to/workspace er-diagram \
  --format svg --output exports/er-diagram.svg --json
```

- 显式传 `--workspace`；未传时依次使用 `DUCKDB_REPORT_HOME` 和保存的工作区。
- 自动化使用 `--json`。stdout 只放 JSON，诊断写 stderr。
- 退出码：`0` 成功，`1` 运行错误，`2` 参数或命令使用错误。
- GUI 打开时不要运行会写 `workspace.duckdb` 的 CLI 命令；先关闭 GUI。
- `doctor` 直接检查工作区 SQL、QMD 资源与运行时；`--explain` 验证 SQL 查询计划。

## SQL 与报告流程

推荐手工路径：

1. 在 `sql/` 中执行文件或内联 SQL。
2. 用 `CREATE OR REPLACE TABLE` 物化最终结果。
3. 在 `templates/` 中编写 QMD。
4. QMD 中的 Python/R 代码直接读取运行目录中的 `analysis.duckdb`。
5. 用 `duckdb-report-cli render` 或桌面报告页生成 HTML/PDF。

普通 `query --file` / `--sql` 按原文执行；需要 `$name` 命名参数时重复传入
`--param key=value`。CLI 参数以字符串绑定，数值或日期可在 SQL 中显式转换，例如
`CAST($value AS INTEGER)`。`.read` 路径以当前 SQL 文件目录为基准，其他 DuckDB 文件
操作路径以工作区为基准。

## 参数化查询页与局域网分享

查询页保存在工作区 `query-pages.json`，每页包含稳定 ID、名称、内联 SQL 或工作区 SQL
文件、最大返回行数和参数定义。桌面端负责创建、编辑和删除页面；CLI 负责检查并执行：

```bash
duckdb-report-cli --workspace <workspace> query-page list --json
duckdb-report-cli --workspace <workspace> query-page show <id> --json
duckdb-report-cli --workspace <workspace> query-page run <id> \
  --param region=华东 --param start_date=2026-01-01 --json
```

- 查询页只允许单条只读 `SELECT` / `WITH` SQL，并校验 SQL 文件位于工作区且扩展名为 `.sql`。
- `query-page run` 复用桌面端的参数默认值、数字转换、下拉选项校验和最大返回行数。
- 不要把含 `$参数` 的查询页 SQL 直接交给普通 `query --file`；改用 `query-page run`，
  或在一次性查询中同时传入 `--sql` / `--file` 与对应 `--param`。
- 应用打开时不要直接改写 `query-pages.json`；需要新增或修改页面时使用桌面界面，或先退出
  应用并完整保留无关页面与字段。
- 分享配置位于工作区 `shares/`。创建、授权、停用和接收人令牌由桌面界面管理；不要在
  文档、命令示例或日志中复制访问令牌、密码哈希或本地加密密钥。

## 渲染参数与表格注入

```bash
duckdb-report-cli --workspace <workspace> render \
  --template templates/report.qmd \
  --format pdf \
  --param title="月度经营分析" \
  --query-file sql/result.sql \
  --named-query-file regions=sql/regions.sql \
  --json
```

- `--query` 或 `--query-file` 填充主表 `{{table}}`。
- `--named-query name=SQL` 或 `--named-query-file name=path` 填充
  `{{table_name}}`。
- `--param key=value` 填充 QMD 中的 `{{key}}` 模板变量；它不做 SQL 转义。
- `--format` 仅接受 `html`、`pdf`。
- 不注入查询时，QMD 可以自行读取 `analysis.duckdb`，这是手工分析路径的默认方式。

纯 Markdown 不依赖 R/Python。含 `{r}` 代码块时需要 Rscript；含 `{python}` 代码块时
需要 Jupyter。PDF 默认由 Quarto 生成，缺少 PDF 能力时应先运行 `doctor`。

## ER 图导出

桌面端在“表数据工作台 → Diagram”中提供“字段关系”和“整体流程”两个子视图：

- **字段关系**：只显示当前选中表的直接数据库物理外键，连线锚定到字段；不读取
  `ER_DIAGRAM`。
- **整体流程**：读取完整 `ER_DIAGRAM` 清单，忽略字段锚点，按表级来源 → 目标
  展示流程层次。

两个视图都支持工具栏导出 SVG 或 2x PNG。“全部字段 / 精简字段”只切换字段展开状态，
不重排已拖动节点；桌面端可“暂存布局”并按工作区、当前表与视图恢复坐标、缩放、平移和
字段展开状态。CLI 使用同一套构图规则，适合脚本化交付：

```bash
duckdb-report-cli --workspace <workspace> er-diagram \
  --format svg \
  --output exports/er-diagram.svg \
  --json

duckdb-report-cli --workspace <workspace> er-diagram \
  --view workflow \
  --format svg \
  --output exports/er-diagram-workflow.svg \
  --json

duckdb-report-cli --workspace <workspace> er-diagram \
  --format png \
  --output exports/er-diagram.png \
  --theme dark \
  --scale 2 \
  --json

duckdb-report-cli --workspace <workspace> er-diagram \
  --format svg \
  --output exports/contract-total.svg \
  --table 收支合同台账_总表 \
  --json
```

- `--format`：`svg`（默认，矢量）或 `png`（默认 2x 像素密度）。
- `--view`：`fields`（默认）或 `workflow`。`fields` 只导出数据库物理外键，不读取
  `ER_DIAGRAM`，也不绘制外层分层框；`workflow` 只读取 `ER_DIAGRAM`，忽略字段列并按
  表级层次排布，保留分层框。
- `--output`：工作区相对路径或绝对路径；省略时 `fields` 写入
  `exports/er-diagram.<format>`，`workflow` 写入 `exports/er-diagram-workflow.<format>`，
  扩展名必须与格式一致。
- `--table`：只导出指定表及其直接关系；支持表名、`schema.表名` 或
  `catalog.schema.表名`。省略时导出完整图谱。
- `--theme`：`dark`（默认）或 `light`。
- `--compact`：每表只显示关联字段并补足最多 8 个字段；默认导出全部字段。
- `--scale`：PNG 缩放倍数，范围 `1..4`，默认 `2`；SVG 忽略此参数。
- `--font`：PNG 文字所用 TTF/TTC 字体路径；未指定时自动探测系统 CJK 字体，
  也可通过 `DUCKDB_REPORT_ER_FONT` 设置。

构图来源按视图确定：

1. `--view fields`：只读取数据库物理外键；`ER_DIAGRAM` 中的加载、映射、汇总、回填
   等逻辑关系无论是否填写字段，都不会进入字段视图。
2. `--view workflow`：只读取 `ER_DIAGRAM` 全量清单。该表不存在或缺少约定列时返回
   运行错误，不自动退回物理外键。
3. 对应视图没有任何关系时返回运行错误，不生成空图。

如果工作区只有 SQL 脚本、没有 `ER_DIAGRAM` 和物理外键，不要让用户手写图谱；Agent 应按
[sql-lineage-graph.md](sql-lineage-graph.md) 逐个分析 `run_all.sql`、SQL/QMD 和实际数据库
元数据，构造带证据的 `ER_DIAGRAM`，再执行导出。

`ER_DIAGRAM` 的机器可读列契约为：

```text
sort_order
relation_name
relation_label（可选）
cardinality（可选）
source_catalog, source_schema, source_table, source_columns
target_catalog, target_schema, target_table, target_columns
notes（可选）
```

`source_columns` / `target_columns` 是 JSON 字符串数组，例如
`["合同编号","项目名称"]`。外部 Excel 节点可将 catalog/schema 留空，table 使用
可读节点名。`ER_DIAGRAM` 是逻辑关系清单，不等同于数据库物理外键；不要把数据中
存在未匹配键的关系伪装为强制外键。

`ER_DIAGRAM` 只服务于“整体流程”视图。`source_columns` / `target_columns` 可保留
SQL 分析得到的字段级证据，但视图会忽略字段锚点并按表级节点展示，不会混入“字段关系”
视图。

`relation_label` 用于图上的短标签，`relation_name` 继续保留完整语义和追溯信息；
`cardinality` 按 `来源:目标` 描述，例如 `N:1`、`1:N`、`1:1`、`0..1:0..1`。
没有物理外键时，Agent 应先核对主键、唯一键、空值和外键字段，再填写基数。

## 报告产物

```text
runs/<run-id>/
  report.qmd
  report.html 或 report.pdf
  analysis.duckdb
  quarto.log
  assets/
```

`analysis.duckdb` 是渲染开始时的完整工作库快照，可独立打开，不依赖原始 CSV。
CLI 没有工作流 ZIP 导出或导入命令。用户需要交付包时，按实际 run 目录选择并打包现有
报告、QMD、日志和数据库快照，不要伪造 Workflow 包。

## Agent 推荐流程

### 在已有工作区做一次性分析

1. 读取现有 SQL、QMD、表清单和数据源；忽略旧 `workflows/`。
2. 新建 `sql/<task>.sql`，先做质量检查，再把结果物化为表。
3. 用 `duckdb-report-cli query --file sql/<task>.sql --json` 执行。
4. 返回少量摘要和异常样本；大结果留在 DuckDB。

### 创建可直接复跑的月报

产出：

- `sql/<metric>_analysis.sql`
- `sql/<metric>_result.sql`
- `templates/<metric>_report.qmd`
- `templates/assets/report.css`（需要自定义样式时）

把时间范围写进 SQL 文件或 QMD `params`。每次运行使用：

```bash
duckdb-report-cli --workspace <workspace> render \
  --template templates/<metric>_report.qmd \
  --format html \
  --param start_date=2026-01-01 \
  --param end_date=2026-12-31 \
  --json
```

不要在 QMD 中创建隐式工作流状态，也不要把参数写入 `workflows/current.json`。

### 使用已保存的参数化查询页

1. 用 `query-page list --json` 查找页面及其参数数量。
2. 用 `query-page show <id> --json` 查看 SQL 来源、参数默认值和最大返回行数。
3. 用 `query-page run <id> --param key=value --json` 执行；大结果只返回摘要或导出文件。
4. 查询页缺失、参数失效或需要修改 SQL 时，使用桌面查询页编辑界面；不要假设存在
   `query-page create/update/delete` CLI 命令。

### 导出 ER 图

1. 先明确用户要“字段关系”还是“整体流程”：字段视图只使用数据库物理外键；整体流程
   视图必须存在 `ER_DIAGRAM`，没有时按
   [sql-lineage-graph.md](sql-lineage-graph.md) 从 SQL 逻辑构造。
2. 用 `er-diagram --view fields --table <名称> --format svg` 检查局部字段图；
   用 `er-diagram --view workflow --format svg` 检查整体流程。
3. 需要嵌入文档或印刷时用 SVG；需要位图时用默认 2x PNG。
4. 字段视图不加 `--compact`，确保字段完整；整体流程本身按表级显示。
5. 导出后检查结果 JSON 中的 `view`、`tables`、`relations`、`bytes` 和 `output` 路径。

### 单报告输出多张表

优先在 QMD 中直接查询 `analysis.duckdb`，或者使用：

```bash
duckdb-report-cli --workspace <workspace> render \
  --template templates/report.qmd \
  --format html \
  --query-file sql/kpis.sql \
  --named-query-file regions=sql/regions.sql \
  --named-query-file products=sql/products.sql \
  --json
```

QMD：

```markdown
{{table}}

## 区域

{{table_regions}}

## 产品

{{table_products}}
```

每个 `{{table_name}}` 必须有对应的命令行查询。缺少参数时渲染应失败，不要生成空表。

### SQL 预处理 + Python/R 报告

过滤、连接、聚合、窗口和可审计指标放在 SQL。R/Python 可承担 SQL 不适合的高级分析：

- 读取 `analysis.duckdb`；
- 回归、分类、聚类、因果推断、时间序列模型、异常建模和优化；
- 模型诊断、残差检查、时间外回测和复杂统计图形；
- 不能合理用 SQL 表达的文档计算与最终版式；
- 将模型指标、预测和摘要写回 `analysis_*` 结果表。

R 优先使用 `tidyverse`、`ggplot2`、`DBI`/`duckdb`、`lubridate`，建模按任务选择
`tidymodels`、`fable` 等；Python 优先使用 `pandas` 或 `polars`，按任务选择
`statsmodels`、`scikit-learn` 等，并可用 `matplotlib`/`plotnine`。Studio QMD 含
`{r}` 或 `{python}` 代码块时需要 `Rscript` 或 Jupyter；缺少运行时时先运行 `doctor`，
再安装或说明限制。边界、可复现性和验证要求见
[advanced-analysis.md](advanced-analysis.md)。

## 验证清单

- `duckdb-report-cli doctor --json` 无 error。
- 可选运行 `doctor --explain --json`，确认 SQL 能在当前工作库绑定。
- 每个 SQL/`template` 路径都能从工作区解析。
- SQL 已在样例数据库或工作库副本上跑通。
- 涉及 `$参数` 时，已通过 `query --param` 或 `query-page run` 执行，而不是期待普通 SQL
  文件自动获得参数值。
- 涉及查询页时，`query-page show <id> --json` 可解析，参数默认值、类型和选项有效。
- 所有渲染参数和 QMD 模板变量一一对应。
- 用户要求 PDF 时确认 Quarto/PDF 可用；需要 R/Python 时确认对应运行时可用。
- 最终 PDF/HTML、QMD、日志和 `analysis.duckdb` 均存在且可读。
- 使用 R/Python 高级分析时，输入来自 SQL 物化的 `analysis_input_*`，结果回写
  `analysis_*`，并保留随机种子、方法、版本、回测/验证指标和适用边界。
- 涉及局域网分享时，通过桌面界面管理授权，不泄露令牌、密码哈希或本地密钥。
- 涉及 ER 图导出时，确认 `er-diagram` 结果中的表数、关系数、格式与输出文件一致；
  PNG 需确认字体可用，SVG/PNG 文件已实际生成且可读。
- 不读取、不修改、不生成 `workflows/current.json`。
