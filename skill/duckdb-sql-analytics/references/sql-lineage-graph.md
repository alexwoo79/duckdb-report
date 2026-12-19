# 从 SQL 构造数据血缘与 ER 图

只有当用户要求“从现有 SQL 脚本反推表关系 / 数据血缘 / ER 图”，而不是仅仅导出已经存在的
`ER_DIAGRAM` 时，才读取本文件。

核心原则：**图谱中的每条关系都必须能追溯到一个 SQL 文件、一个建表语句或一条已验证的
数据库约束。** 不要把字段名相似、金额碰巧相等或业务猜测写成确定关系；没有证据的内容只能
作为候选关系或备注。

## 1. 读取工作区，不要只看当前文件

按以下顺序盘点：

1. `sql/run_all.sql` 或等价的入口脚本，记录 `.read` 的执行顺序。
2. `sql/` 下所有 `.sql`、`templates/` 下 QMD 中的 `{sql}` 代码块。
3. 数据源定义：`read_xlsx`、`read_csv`、`read_parquet`、`sources.json` 和导入脚本。
4. 实际数据库元数据：`information_schema.tables`、`information_schema.columns`、
   `duckdb_constraints()`。
5. 现有 `ER_DIAGRAM`（如存在）：先比较它和新 SQL 逻辑是否一致，不要直接覆盖用户已有的
   图谱；需要替换时先确认或生成带任务语义的新脚本。

不要读取或更新旧版 `workflows/current.json`。

## 2. 识别节点

对每个 SQL 文件提取以下节点：

- **外部源**：`read_xlsx` / `read_csv` / `read_parquet` 读取的文件或 sheet；
- **采集表**：`CREATE OR REPLACE TABLE ... AS SELECT * FROM read_*`；
- **映射/维表**：由源表抽取、过滤、去重得到的映射组合；
- **中间汇总表**：`GROUP BY ... SUM/AVG/COUNT` 等聚合结果；
- **成果表**：`MERGE`、`UPDATE ... FROM`、`INSERT` 的目标表；
- **视图**：`CREATE VIEW` / `CREATE OR REPLACE VIEW`；
- **缺口节点**：SQL 中明确保留但没有来源的字段（例如只建列、从未赋值）。

每个节点至少记录：对象名、类型、粒度、业务键、字段类型、来源文件和当前数据是否存在。
表名不要写死在脚本里，必须来自实际文件或数据库元数据。

## 3. 识别边

逐条分析 SQL，提取“来源对象 → 目标对象”的有向边：

| SQL 形态 | 关系类型 | 需要记录的字段 |
|---|---|---|
| `read_*` → `CREATE TABLE` | 加载/抽取 | 文件/sheet、过滤条件 |
| `GROUP BY` + 聚合 | 分组汇总 | 分组键、聚合表达式 |
| `LEFT JOIN` / `JOIN` | 映射/连接 | 两端键、连接类型、是否放大 |
| `MERGE` / `UPDATE ... FROM` | Upssert/回填 | 匹配键、更新字段、保留策略 |
| `CREATE VIEW` | 过滤视图 | 过滤条件和字段投影 |
| 同一表内公式/派生字段 | 表内派生 | 目标字段、来源字段、公式 |
| 只创建无来源字段 | 缺口 | 当前值、需要的上游源 |

每条边至少记录：

- 结构化 `relation_name`（使用可读的“关系类型 · 阶段”）；
- `source_*` / `target_*` 的 catalog、schema、表名、字段 JSON 数组；
- 实际连接条件或聚合规则；
- 基数（`1:1`、`N:1`、`1:N` 等，无法确认时写 `待校验`）；
- 执行步骤和文件名；
- 备注（扇出、未匹配、共享代码、同名不同义等）。

### 3.1 数据校验先于外键声明

在生成图谱前，至少检查：

```sql
-- 业务键是否重复
SELECT 业务键, COUNT(*) AS n
FROM "目标表"
GROUP BY 1
HAVING COUNT(*) > 1;

-- 子表/明细是否能在主表找到来源键
SELECT COUNT(*) AS unmatched
FROM "明细表" d
LEFT JOIN "主表" p ON TRIM(d."关联键") = TRIM(p."关联键")
WHERE p."关联键" IS NULL;
```

存在未匹配键、重复键或一对多扇出时：

1. 不要伪造物理外键；
2. 在 `notes` 或单独的 `数据图谱_关联校验` 表中记录数量和原因；
3. 在图谱中保留逻辑关系，但不要宣称数据库会强制约束。

## 4. 生成 `ER_DIAGRAM`

桌面端和 `duckdb-report-cli er-diagram` 使用同一张关系清单表。最小契约：

```sql
CREATE OR REPLACE TABLE "ER_DIAGRAM" (
  sort_order INTEGER,
  relation_name VARCHAR,
  relation_label VARCHAR, -- 可选：图中显示的短标签，如“合同映射”
  cardinality VARCHAR,    -- 可选：来源:目标，如 N:1、1:1、0..1:0..1
  source_catalog VARCHAR,
  source_schema VARCHAR,
  source_table VARCHAR,
  source_columns VARCHAR,  -- JSON 字符串数组，如 ["合同编号","项目名称"]
  target_catalog VARCHAR,
  target_schema VARCHAR,
  target_table VARCHAR,
  target_columns VARCHAR,  -- JSON 字符串数组
  notes VARCHAR
);
```

写入口径：

- 物理数据库对象：catalog / schema / table 使用实际元数据；
- 外部 Excel/CSV 节点：`source_catalog`、`source_schema` 留空，表名写
  `文件#sheet` 或可读节点名；
- `source_columns` / `target_columns` 必须是有效 JSON 字符串数组；
- `relation_name` 保留完整的执行语义和追溯信息；`relation_label` 只放适合图上显示的
  短标签（通常是关键字段、业务动作或 2–8 个字符），不要把很长的约束名直接放进图里；
- `cardinality` 使用 `来源基数:目标基数`，例如 `N:1`、`1:N`、`1:1`、`N:0..1`；
  只能来自真实约束或明确业务规则。非唯一、非空外键默认为 `N:1`，唯一外键为 `1:1`，
  可空外键的目标端为 `0..1`；
- 关系按执行顺序稳定排序；
- 一条 SQL 中的多个独立投影可以拆成多条边，但不要重复计算同一依赖。

对于物理外键，桌面端和 CLI 会自动用源字段生成短标签，并根据字段唯一性、非空性计算
基数；清单表没有提供可选列时保持向后兼容。

生成脚本时优先写到工作区的 `sql/<task>_lineage.sql` 或
`sql/<task>_er_diagram.sql`。如果工作区已存在由用户维护的
`sql/10_data_lineage_graph.sql`，不要静默覆盖，先读取并说明是更新现有图谱还是新增独立
图谱脚本。

如果用户还需要完整血缘分析（而不只是 ER 图），可同时生成：

```text
数据图谱_节点
数据图谱_关系
数据图谱_执行步骤
数据图谱_路径闭包
数据图谱_关联校验
```

这些辅助表不是 ER 图渲染的硬依赖，但对审计、追溯和验证更有价值。

## 5. 执行与导出

1. 先在工作区数据库上执行图谱 SQL：

   ```bash
   duckdb-report-cli --workspace <workspace> query \
     --file sql/<task>_lineage.sql --json
   ```

2. 验证 `ER_DIAGRAM` 的 JSON、端点和关系数：

   ```sql
   SELECT
     COUNT(*) AS relation_count,
     COUNT(*) FILTER (
       WHERE NOT json_valid(source_columns)
          OR NOT json_valid(target_columns)
     ) AS invalid_column_json
   FROM "ER_DIAGRAM";
   ```

3. 导出图形：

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
     --scale 2 \
     --json
   ```

4. `--view workflow` 导出完整 `ER_DIAGRAM` 的表级流程，适合表达整体层次；
   `--view fields`（默认）只导出数据库物理外键，适合核对约束与字段对应；不要尝试用
   `ER_DIAGRAM` 补充字段视图。
5. 如果用户要求单表局部图，用 `--table <表名或 schema.表名>`；字段视图需要完整字段时
   不要加 `--compact`。
6. 桌面端 Diagram 提供“字段关系”和“整体流程”两个显式子视图。字段关系只显示当前
   选中表的直接数据库物理外键；整体流程只读 `ER_DIAGRAM`，并忽略字段锚点按表级展示。

## 6. 交付报告

向用户汇报时要区分：

- SQL 文件中真实存在的加载、聚合、连接、回填和视图依赖；
- 根据业务含义补充的逻辑关系；
- 无法确认的关系和未匹配记录；
- 图谱节点数、关系数、导出路径和导出格式。

不要把“生成了一张好看的图”当作验证完成；至少要确认 SQL 已执行、`ER_DIAGRAM` 行数
合理、导出文件可读。
