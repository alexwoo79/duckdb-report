# ER Diagram 物理键测试工作区

该工作区用于验证 DuckDB Report Studio 在没有 `ER_DIAGRAM` 关系清单表时，
能否仅根据物理主键、唯一键和外键自动生成 ER 图。

## 测试范围

- 12 张表
- 12 个主键
- 1 个唯一键
- 16 个外键
- 单列外键、组合外键、同表多外键、自引用外键和三级链路
- `ER_DIAGRAM` 表数量必须为 0

## 重建数据库

在仓库根目录执行：

```bash
build/bin/duckdb-report-cli \
  --workspace testdata/er-diagram-pk-fk \
  --json query \
  --file sql/run_all.sql
```

预期验证结果为：

```text
table_count=12
primary_key_count=12
unique_key_count=1
foreign_key_count=16
er_diagram_table_count=0
```

## 导出完整关系图

```bash
build/bin/duckdb-report-cli \
  --workspace testdata/er-diagram-pk-fk \
  er-diagram \
  --format svg \
  --output exports/er-diagram-pk-fk.svg \
  --json
```

预期导出结果中的 `tables` 为 `12`，`relations` 为 `16`。

桌面端可直接打开 `testdata/er-diagram-pk-fk`，选择一张表并切换到
`Diagram` 页查看基于物理外键生成的关系图。
