CREATE OR REPLACE TABLE audit.contract_total_duplicates AS
SELECT
  contract_id,
  COUNT(*) AS row_count,
  COUNT(DISTINCT ROW(
    project_name,
    contract_name,
    party_name,
    lead_department,
    business_type,
    region_name,
    is_general_contract,
    signed_date_raw,
    total_contract_amount_raw,
    writeoff_receivable_raw,
    settlement_amount_raw,
    contract_status_class,
    income_settlement_class
  )) AS distinct_payload_count,
  string_agg(DISTINCT source_file, ', ' ORDER BY source_file) AS source_files
FROM stg.contract_total_raw
GROUP BY contract_id
HAVING COUNT(*) > 1;

CREATE OR REPLACE TEMP TABLE tmp_contract_conflict_ids AS
SELECT contract_id
FROM audit.contract_total_duplicates
WHERE distinct_payload_count > 1;

CREATE OR REPLACE TEMP TABLE tmp_contract_total_clean AS
SELECT DISTINCT ON (contract_id)
  *
FROM stg.contract_total_raw
WHERE contract_id NOT IN (SELECT contract_id FROM tmp_contract_conflict_ids)
ORDER BY contract_id, source_order DESC, source_row DESC;

CREATE OR REPLACE TEMP TABLE tmp_contract_refs AS
SELECT contract_id FROM stg.contract_total_raw
UNION
SELECT contract_id FROM stg.contract_subitem_raw
UNION
SELECT contract_id FROM stg.contract_mapping_raw
UNION
SELECT contract_id FROM stg.income_detail_raw
UNION
SELECT contract_id FROM stg.payment_detail_raw
UNION
SELECT contract_id FROM stg.invoice_detail_raw
ORDER BY contract_id;

DELETE FROM tmp_contract_refs WHERE contract_id IS NULL;

CREATE OR REPLACE TABLE core.dim_contract (
  contract_id VARCHAR PRIMARY KEY,
  is_ledger_contract BOOLEAN NOT NULL,
  is_standard_code BOOLEAN NOT NULL,
  project_name VARCHAR,
  contract_name VARCHAR,
  party_name VARCHAR,
  lead_department VARCHAR,
  business_type VARCHAR,
  region_name VARCHAR,
  is_general_contract VARCHAR,
  signed_date DATE,
  total_contract_amount DECIMAL(18, 2),
  writeoff_receivable DECIMAL(18, 2),
  settlement_amount DECIMAL(18, 2),
  contract_status_class VARCHAR,
  income_settlement_class VARCHAR
);

INSERT INTO core.dim_contract
SELECT
  refs.contract_id,
  attrs.contract_id IS NOT NULL AS is_ledger_contract,
  is_ascii_code(refs.contract_id) AS is_standard_code,
  attrs.project_name,
  attrs.contract_name,
  attrs.party_name,
  attrs.lead_department,
  attrs.business_type,
  attrs.region_name,
  attrs.is_general_contract,
  parse_excel_date(attrs.signed_date_raw) AS signed_date,
  parse_decimal(attrs.total_contract_amount_raw) AS total_contract_amount,
  parse_decimal(attrs.writeoff_receivable_raw) AS writeoff_receivable,
  parse_decimal(attrs.settlement_amount_raw) AS settlement_amount,
  attrs.contract_status_class,
  attrs.income_settlement_class
FROM tmp_contract_refs AS refs
LEFT JOIN tmp_contract_total_clean AS attrs
  ON attrs.contract_id = refs.contract_id
ORDER BY refs.contract_id;

CREATE OR REPLACE TABLE core.bridge_contract_hierarchy (
  child_contract_id VARCHAR PRIMARY KEY,
  parent_contract_id VARCHAR NOT NULL,
  FOREIGN KEY (child_contract_id)
    REFERENCES core.dim_contract(contract_id),
  FOREIGN KEY (parent_contract_id)
    REFERENCES core.dim_contract(contract_id)
);

INSERT INTO core.bridge_contract_hierarchy
SELECT
  child.contract_id AS child_contract_id,
  parent.contract_id AS parent_contract_id
FROM tmp_contract_refs AS child
JOIN tmp_contract_refs AS parent
  ON parent.contract_id = regexp_replace(child.contract_id, '-B[0-9]+$', '')
WHERE regexp_matches(child.contract_id, '-B[0-9]+$')
ORDER BY child.contract_id;

CREATE OR REPLACE TABLE audit.contract_parent_orphans AS
SELECT
  contract_id,
  regexp_replace(contract_id, '-B[0-9]+$', '') AS missing_parent_contract_id
FROM tmp_contract_refs
WHERE regexp_matches(contract_id, '-B[0-9]+$')
  AND regexp_replace(contract_id, '-B[0-9]+$', '')
    NOT IN (SELECT contract_id FROM tmp_contract_refs)
ORDER BY contract_id;

CREATE OR REPLACE TEMP TABLE tmp_vendor_refs AS
SELECT vendor_contract_id FROM stg.contract_subitem_raw
WHERE vendor_contract_id IS NOT NULL
UNION
SELECT vendor_contract_id FROM stg.contract_mapping_raw
WHERE vendor_contract_id IS NOT NULL
UNION
SELECT vendor_contract_id FROM stg.vendor_receipt_detail_raw
WHERE vendor_contract_id IS NOT NULL
UNION
SELECT vendor_contract_id FROM stg.vendor_valuation_detail_raw
WHERE vendor_contract_id IS NOT NULL
UNION
SELECT vendor_contract_id FROM stg.vendor_payment_detail_raw
WHERE vendor_contract_id IS NOT NULL
ORDER BY vendor_contract_id;

CREATE OR REPLACE TABLE core.dim_vendor_contract (
  vendor_contract_id VARCHAR PRIMARY KEY,
  is_standard_code BOOLEAN NOT NULL,
  mapping_row_count BIGINT NOT NULL,
  subitem_row_count BIGINT NOT NULL,
  receipt_row_count BIGINT NOT NULL,
  valuation_row_count BIGINT NOT NULL,
  payment_row_count BIGINT NOT NULL
);

INSERT INTO core.dim_vendor_contract
WITH mapping_counts AS (
  SELECT vendor_contract_id, COUNT(*) AS row_count
  FROM stg.contract_mapping_raw
  GROUP BY vendor_contract_id
),
subitem_counts AS (
  SELECT vendor_contract_id, COUNT(*) AS row_count
  FROM stg.contract_subitem_raw
  WHERE vendor_contract_id IS NOT NULL
  GROUP BY vendor_contract_id
),
receipt_counts AS (
  SELECT vendor_contract_id, COUNT(*) AS row_count
  FROM stg.vendor_receipt_detail_raw
  GROUP BY vendor_contract_id
),
valuation_counts AS (
  SELECT vendor_contract_id, COUNT(*) AS row_count
  FROM stg.vendor_valuation_detail_raw
  GROUP BY vendor_contract_id
),
payment_counts AS (
  SELECT vendor_contract_id, COUNT(*) AS row_count
  FROM stg.vendor_payment_detail_raw
  GROUP BY vendor_contract_id
)
SELECT
  refs.vendor_contract_id,
  is_ascii_code(refs.vendor_contract_id),
  COALESCE(mapping_counts.row_count, 0),
  COALESCE(subitem_counts.row_count, 0),
  COALESCE(receipt_counts.row_count, 0),
  COALESCE(valuation_counts.row_count, 0),
  COALESCE(payment_counts.row_count, 0)
FROM tmp_vendor_refs AS refs
LEFT JOIN mapping_counts
  ON mapping_counts.vendor_contract_id = refs.vendor_contract_id
LEFT JOIN subitem_counts
  ON subitem_counts.vendor_contract_id = refs.vendor_contract_id
LEFT JOIN receipt_counts
  ON receipt_counts.vendor_contract_id = refs.vendor_contract_id
LEFT JOIN valuation_counts
  ON valuation_counts.vendor_contract_id = refs.vendor_contract_id
LEFT JOIN payment_counts
  ON payment_counts.vendor_contract_id = refs.vendor_contract_id
ORDER BY refs.vendor_contract_id;

CREATE OR REPLACE TABLE audit.contract_subitem_source_duplicates AS
SELECT
  contract_id,
  subitem_content,
  COALESCE(vendor_contract_id, '') AS vendor_contract_id,
  COUNT(*) AS row_count,
  COUNT(DISTINCT ROW(
    is_equity,
    subitem_contract_amount_raw,
    subitem_valuation_amount_raw,
    subitem_payment_amount_raw,
    subitem_leader,
    vendor_contract_name,
    vendor_unit_name,
    vendor_contract_amount_raw,
    vendor_settlement_class
  )) AS distinct_payload_count,
  string_agg(DISTINCT source_file, ', ' ORDER BY source_file) AS source_files
FROM stg.contract_subitem_raw
GROUP BY 1, 2, 3
HAVING COUNT(*) > 1;

CREATE OR REPLACE TEMP TABLE tmp_contract_subitem_dedup AS
SELECT DISTINCT ON (contract_id, subitem_content, COALESCE(vendor_contract_id, ''))
  *
FROM stg.contract_subitem_raw
ORDER BY
  contract_id,
  subitem_content,
  COALESCE(vendor_contract_id, ''),
  source_order DESC,
  source_row DESC;

CREATE OR REPLACE TABLE core.bridge_contract_subitem (
  subitem_id VARCHAR PRIMARY KEY,
  contract_id VARCHAR NOT NULL,
  vendor_contract_id VARCHAR,
  subitem_content VARCHAR NOT NULL,
  is_equity VARCHAR,
  subitem_contract_amount DECIMAL(18, 2),
  subitem_valuation_amount DECIMAL(18, 2),
  subitem_payment_amount DECIMAL(18, 2),
  subitem_leader VARCHAR,
  vendor_contract_name VARCHAR,
  vendor_unit_name VARCHAR,
  vendor_contract_amount DECIMAL(18, 2),
  vendor_settlement_class VARCHAR,
  source_file VARCHAR,
  source_order INTEGER,
  source_row BIGINT,
  FOREIGN KEY (contract_id)
    REFERENCES core.dim_contract(contract_id),
  FOREIGN KEY (vendor_contract_id)
    REFERENCES core.dim_vendor_contract(vendor_contract_id)
);

INSERT INTO core.bridge_contract_subitem
SELECT
  md5(
    contract_id
    || chr(31) || subitem_content
    || chr(31) || COALESCE(vendor_contract_id, '')
  ) AS subitem_id,
  contract_id,
  vendor_contract_id,
  subitem_content,
  is_equity,
  parse_decimal(subitem_contract_amount_raw),
  parse_decimal(subitem_valuation_amount_raw),
  parse_decimal(subitem_payment_amount_raw),
  subitem_leader,
  vendor_contract_name,
  vendor_unit_name,
  parse_decimal(vendor_contract_amount_raw),
  vendor_settlement_class,
  source_file,
  source_order,
  source_row
FROM tmp_contract_subitem_dedup;

CREATE OR REPLACE TABLE audit.contract_mapping_source_duplicates AS
SELECT
  contract_id,
  vendor_contract_id,
  subitem_content,
  COUNT(*) AS row_count
FROM stg.contract_mapping_raw
GROUP BY 1, 2, 3
HAVING COUNT(*) > 1;

CREATE OR REPLACE TEMP TABLE tmp_contract_mapping_dedup AS
SELECT DISTINCT ON (contract_id, vendor_contract_id, subitem_content)
  *
FROM stg.contract_mapping_raw
ORDER BY contract_id, vendor_contract_id, subitem_content,
  source_row DESC;

CREATE OR REPLACE TABLE core.bridge_contract_vendor_mapping (
  mapping_id VARCHAR PRIMARY KEY,
  contract_id VARCHAR NOT NULL,
  vendor_contract_id VARCHAR NOT NULL,
  subitem_content VARCHAR NOT NULL,
  vendor_subitem_label VARCHAR NOT NULL,
  source_file VARCHAR,
  source_row BIGINT,
  FOREIGN KEY (contract_id)
    REFERENCES core.dim_contract(contract_id),
  FOREIGN KEY (vendor_contract_id)
    REFERENCES core.dim_vendor_contract(vendor_contract_id)
);

INSERT INTO core.bridge_contract_vendor_mapping
SELECT
  md5(
    contract_id
    || chr(31) || vendor_contract_id
    || chr(31) || subitem_content
  ) AS mapping_id,
  contract_id,
  vendor_contract_id,
  subitem_content,
  contract_id || '-' || subitem_content AS vendor_subitem_label,
  source_file,
  source_row
FROM tmp_contract_mapping_dedup;

CREATE OR REPLACE TABLE core.bridge_contract_vendor_allocation (
  contract_id VARCHAR NOT NULL,
  vendor_contract_id VARCHAR NOT NULL,
  allocation_status VARCHAR NOT NULL,
  allocation_ratio DECIMAL(9, 6),
  mapping_item_count INTEGER NOT NULL,
  mapping_items VARCHAR,
  PRIMARY KEY (contract_id, vendor_contract_id),
  FOREIGN KEY (contract_id)
    REFERENCES core.dim_contract(contract_id),
  FOREIGN KEY (vendor_contract_id)
    REFERENCES core.dim_vendor_contract(vendor_contract_id)
);

INSERT INTO core.bridge_contract_vendor_allocation
WITH pair_rows AS (
  SELECT contract_id, vendor_contract_id, subitem_content
  FROM tmp_contract_mapping_dedup
),
pair_items AS (
  SELECT
    contract_id,
    vendor_contract_id,
    COUNT(*)::INTEGER AS mapping_item_count,
    string_agg(subitem_content, ' | ' ORDER BY subitem_content) AS mapping_items
  FROM pair_rows
  GROUP BY 1, 2
),
vendor_contract_counts AS (
  SELECT vendor_contract_id, COUNT(*) AS contract_count
  FROM pair_items
  GROUP BY 1
)
SELECT
  pair_items.contract_id,
  pair_items.vendor_contract_id,
  CASE
    WHEN vendor_contract_counts.contract_count = 1
      THEN 'confirmed_100'
    ELSE 'needs_confirmation'
  END AS allocation_status,
  CASE
    WHEN vendor_contract_counts.contract_count = 1
      THEN CAST(1 AS DECIMAL(9, 6))
    ELSE NULL
  END AS allocation_ratio,
  pair_items.mapping_item_count,
  pair_items.mapping_items
FROM pair_items
JOIN vendor_contract_counts
  ON vendor_contract_counts.vendor_contract_id = pair_items.vendor_contract_id
ORDER BY pair_items.contract_id, pair_items.vendor_contract_id;

CREATE OR REPLACE TABLE audit.vendor_allocation_conflicts AS
SELECT
  allocation.contract_id,
  allocation.vendor_contract_id,
  allocation.allocation_status,
  allocation.mapping_item_count,
  allocation.mapping_items,
  COUNT(*) OVER (
    PARTITION BY allocation.vendor_contract_id
  ) AS candidate_contract_count
FROM core.bridge_contract_vendor_allocation AS allocation
WHERE allocation.allocation_status = 'needs_confirmation'
ORDER BY allocation.vendor_contract_id, allocation.contract_id;

CREATE OR REPLACE TABLE audit.subitem_vendor_duplication AS
SELECT
  vendor_contract_id,
  COUNT(*) AS subitem_row_count,
  COUNT(DISTINCT contract_id) AS contract_count,
  MAX(vendor_contract_amount) AS vendor_contract_amount,
  SUM(vendor_contract_amount) AS repeated_vendor_contract_amount
FROM core.bridge_contract_subitem
WHERE vendor_contract_id IS NOT NULL
GROUP BY vendor_contract_id
HAVING COUNT(*) > 1
ORDER BY subitem_row_count DESC, vendor_contract_id;
