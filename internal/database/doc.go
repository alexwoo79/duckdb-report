// Package database manages DuckDB access for DuckDB Report Studio.
//
// Service owns a single connection, configures resource limits, executes SQL
// and named-parameter queries, inspects and modifies tables, and imports local
// data sources. Package helpers also validate read-only SQL, expand workspace
// scripts, and encode query results as CSV or Parquet.
package database
