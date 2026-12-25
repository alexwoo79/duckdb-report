# Contract DuckDB 1217 Rebuilt Workspace

This workspace is a non-destructive reconstruction of
`/Users/alex/Documents/github/contract_duckdb_1217_lw`.

The original workspace remains unchanged. The eight source Excel files were
copied into `data/`, and `workspace.duckdb` is rebuilt from those files.

## Rebuild

From the `duckdb_report` repository root:

```bash
build/bin/duckdb-report-cli \
  --workspace testdata/contract_duckdb_1217_lw_rebuild \
  query --file sql/run_rebuild.sql --limit 1 --json
```

The rebuild drops and recreates `stg`, `core`, `mart`, `audit`, and `meta`,
then recreates compatibility views in `main`. It does not modify the original
workspace.

## Schemas

### `stg`

Normalized source snapshots loaded directly from Excel. Source rows keep
`source_file`, `source_sheet`, and `source_row`.

### `core`

The field-relationship model. All physical foreign keys are inside this
schema because DuckDB does not support cross-schema foreign keys.

Dimensions:

- `core.dim_contract`
- `core.dim_vendor_contract`

Bridges:

- `core.bridge_contract_hierarchy`
- `core.bridge_contract_subitem`
- `core.bridge_contract_vendor_mapping`
- `core.bridge_contract_vendor_allocation`

Facts:

- `core.fact_income_detail`
- `core.fact_payment_detail`
- `core.fact_invoice_detail`
- `core.fact_vendor_receipt_detail`
- `core.fact_vendor_valuation_detail`
- `core.fact_vendor_payment_detail`

Every fact has a deterministic `detail_id` primary key derived from the
source file, sheet, and row number. Amounts are stored as `DECIMAL(18, 2)`,
while raw normalized text is retained alongside them for audit.

### `mart`

Derived aggregate and result tables. They retain primary keys but intentionally
do not create cross-schema foreign keys, keeping the field-relationship graph
focused on `core`.

- `mart.agg_income_by_contract`
- `mart.agg_payment_by_contract`
- `mart.agg_invoice_by_contract`
- `mart.agg_vendor_receipt_by_vendor`
- `mart.agg_vendor_valuation_by_vendor`
- `mart.agg_vendor_payment_by_vendor`
- `mart.agg_contract_financial`
- `mart.agg_contract_ledger`

### `main`

Compatibility views keep the original report-facing table names, including
`收支合同台账_总表`, `收支合同台账_分项`, the detail and summary tables, and
`ER_DIAGRAM`.

Existing queries and templates can continue to read these names without
changing to schema-qualified `core` references immediately.

### `audit`

Quality, reconciliation, allocation and conversion issues:

- `audit.contract_total_duplicates`
- `audit.contract_subitem_source_duplicates`
- `audit.contract_mapping_source_duplicates`
- `audit.contract_parent_orphans`
- `audit.vendor_allocation_conflicts`
- `audit.vendor_allocation_impact`
- `audit.subitem_vendor_duplication`
- `audit.subitem_vendor_amount_conflicts`
- `audit.vendor_mapping_coverage`
- `audit.contract_reference_issues`
- `audit.contract_reference_summary`
- `audit.conversion_issues`
- `audit.contract_reconciliation`
- `audit.change_log`
- `audit.model_summary`

### `meta`

`meta.workflow_relation` retains the original 47-row workflow graph. The
`main.ER_DIAGRAM` view exposes it under the original name.

## Current Constraint Inventory

- Primary keys: 22
- Foreign keys: 14, all inside `core`
- `NOT NULL` constraints: 85
- Field-relationship export: 12 tables, 14 relationships
- Workflow export: 35 nodes, 47 relationships

## Key Modeling Decisions

1. `core.dim_contract` contains every non-empty contract reference found in
   ledger, mapping, subitem, income, payment and invoice data.
   - 258 are ledger contracts.
   - 191 are historical or non-ledger references.
   - Non-standard references are retained and flagged rather than silently
     dropped.
2. `core.dim_vendor_contract` contains all 665 non-empty vendor contract
   references.
3. Mapping data is split into:
   - detailed mapping: contract + vendor contract + subitem content;
   - allocation: contract + vendor contract, with `allocation_ratio`.
4. External detail summaries are keyed by vendor contract only. They are not
   duplicated into every candidate income contract.
5. A vendor contract mapped to multiple income contracts is marked
   `needs_confirmation`; its contract-level allocation amount is excluded from
   the ledger and exposed in `audit.vendor_allocation_impact`.
6. Repeated vendor contracts in `收支合同台账_分项` do not copy the full vendor
   actual amount into every subitem. The compatibility view returns NULL for
   those ambiguous subitem actual values and the conflict remains visible in
   audit tables.
7. The one income source row with a blank contract reference is preserved in
   `core.fact_income_detail` with `contract_id IS NULL`; the compatibility
   `main.收入明细` view excludes it to preserve the original 936-row interface.

## Open Business Decisions

The new model does not invent allocations for these items:

- `CRCCRE-SJ-XM-2024-010` maps to both
  `CRCCRE-SJ-XM-2023-074` and `CRCCRE-SJ-XM-2023-074-B1`.
  Each candidate currently has `allocation_ratio IS NULL`.
- 250 vendor contracts have detail or subitem rows but no mapping row.
- 3 child contract references have no parent contract row.
- 34 ledger contracts still differ from the sum of subitem contract amounts;
  82 differ on valuation and 76 on payment. See
  `audit.contract_reconciliation`.

These are data-governance decisions, not values that should be guessed during
ETL.

## ER Exports

- `exports/erd-compact-light.svg`
- `exports/erd-compact-light.png`
- `exports/erd-light.svg`
- `exports/erd-light.png`
- `exports/workflow-light.svg`

The field export contains only physical relationships from `core`. The
workflow export retains the original logical processing graph separately.
