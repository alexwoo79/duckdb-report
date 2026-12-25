WITH
  table_counts AS (
    SELECT COUNT(*) AS table_count
    FROM duckdb_tables()
    WHERE database_name = current_database()
      AND schema_name = current_schema()
  ),
  constraint_counts AS (
    SELECT
      COUNT(*) FILTER (
        WHERE constraint_type = 'PRIMARY KEY'
      ) AS primary_key_count,
      COUNT(*) FILTER (
        WHERE constraint_type = 'UNIQUE'
      ) AS unique_key_count,
      COUNT(*) FILTER (
        WHERE constraint_type = 'FOREIGN KEY'
      ) AS foreign_key_count
    FROM duckdb_constraints()
    WHERE database_name = current_database()
      AND schema_name = current_schema()
  ),
  manifest_counts AS (
    SELECT COUNT(*) AS er_diagram_table_count
    FROM duckdb_tables()
    WHERE database_name = current_database()
      AND schema_name = current_schema()
      AND table_name = 'ER_DIAGRAM'
  )
SELECT
  t.table_count,
  c.primary_key_count,
  c.unique_key_count,
  c.foreign_key_count,
  m.er_diagram_table_count
FROM table_counts AS t
CROSS JOIN constraint_counts AS c
CROSS JOIN manifest_counts AS m;
