CREATE OR REPLACE TABLE core.fact_income_detail (
  detail_id VARCHAR PRIMARY KEY,
  contract_id VARCHAR,
  project_name VARCHAR,
  valuation_amount DECIMAL(18, 2),
  valuation_amount_raw VARCHAR,
  valuation_date DATE,
  valuation_date_raw VARCHAR,
  reference_status VARCHAR NOT NULL,
  source_file VARCHAR NOT NULL,
  source_sheet VARCHAR NOT NULL,
  source_row BIGINT NOT NULL,
  FOREIGN KEY (contract_id)
    REFERENCES core.dim_contract(contract_id)
);

INSERT INTO core.fact_income_detail
SELECT
  source_fact_id(raw.source_file, raw.source_sheet, raw.source_row),
  raw.contract_id,
  raw.project_name,
  parse_decimal(raw.valuation_amount_raw),
  raw.valuation_amount_raw,
  parse_excel_date(raw.valuation_date_raw),
  raw.valuation_date_raw,
  CASE
    WHEN raw.contract_id IS NULL THEN 'blank_reference'
    WHEN NOT contract.is_standard_code THEN 'non_standard_reference'
    WHEN contract.is_ledger_contract THEN 'ledger_contract'
    ELSE 'historical_contract'
  END,
  raw.source_file,
  raw.source_sheet,
  raw.source_row
FROM stg.income_detail_raw AS raw
LEFT JOIN core.dim_contract AS contract
  ON contract.contract_id = raw.contract_id;

CREATE OR REPLACE TABLE core.fact_payment_detail (
  detail_id VARCHAR PRIMARY KEY,
  contract_id VARCHAR,
  contract_name VARCHAR,
  payment_amount DECIMAL(18, 2),
  payment_amount_raw VARCHAR,
  payment_date DATE,
  payment_date_raw VARCHAR,
  reference_status VARCHAR NOT NULL,
  source_file VARCHAR NOT NULL,
  source_sheet VARCHAR NOT NULL,
  source_row BIGINT NOT NULL,
  FOREIGN KEY (contract_id)
    REFERENCES core.dim_contract(contract_id)
);

INSERT INTO core.fact_payment_detail
SELECT
  source_fact_id(raw.source_file, raw.source_sheet, raw.source_row),
  raw.contract_id,
  raw.contract_name,
  parse_decimal(raw.payment_amount_raw),
  raw.payment_amount_raw,
  parse_excel_date(raw.payment_date_raw),
  raw.payment_date_raw,
  CASE
    WHEN raw.contract_id IS NULL THEN 'blank_reference'
    WHEN NOT contract.is_standard_code THEN 'non_standard_reference'
    WHEN contract.is_ledger_contract THEN 'ledger_contract'
    ELSE 'historical_contract'
  END,
  raw.source_file,
  raw.source_sheet,
  raw.source_row
FROM stg.payment_detail_raw AS raw
LEFT JOIN core.dim_contract AS contract
  ON contract.contract_id = raw.contract_id;

CREATE OR REPLACE TABLE core.fact_invoice_detail (
  detail_id VARCHAR PRIMARY KEY,
  counterparty_name VARCHAR,
  net_amount DECIMAL(18, 2),
  net_amount_raw VARCHAR,
  tax_amount DECIMAL(18, 2),
  tax_amount_raw VARCHAR,
  gross_amount DECIMAL(18, 2),
  gross_amount_raw VARCHAR,
  contract_id VARCHAR,
  project_name VARCHAR,
  invoice_date DATE,
  invoice_date_raw VARCHAR,
  reference_status VARCHAR NOT NULL,
  source_file VARCHAR NOT NULL,
  source_sheet VARCHAR NOT NULL,
  source_row BIGINT NOT NULL,
  FOREIGN KEY (contract_id)
    REFERENCES core.dim_contract(contract_id)
);

INSERT INTO core.fact_invoice_detail
SELECT
  source_fact_id(raw.source_file, raw.source_sheet, raw.source_row),
  raw.counterparty_name,
  parse_decimal(raw.net_amount_raw),
  raw.net_amount_raw,
  parse_decimal(raw.tax_amount_raw),
  raw.tax_amount_raw,
  parse_decimal(raw.gross_amount_raw),
  raw.gross_amount_raw,
  raw.contract_id,
  raw.project_name,
  parse_excel_date(raw.invoice_date_raw),
  raw.invoice_date_raw,
  CASE
    WHEN raw.contract_id IS NULL THEN 'blank_reference'
    WHEN NOT contract.is_standard_code THEN 'non_standard_reference'
    WHEN contract.is_ledger_contract THEN 'ledger_contract'
    ELSE 'historical_contract'
  END,
  raw.source_file,
  raw.source_sheet,
  raw.source_row
FROM stg.invoice_detail_raw AS raw
LEFT JOIN core.dim_contract AS contract
  ON contract.contract_id = raw.contract_id;

CREATE OR REPLACE TABLE core.fact_vendor_receipt_detail (
  detail_id VARCHAR PRIMARY KEY,
  vendor_contract_id VARCHAR,
  contract_name VARCHAR,
  vendor_name VARCHAR,
  receipt_amount DECIMAL(18, 2),
  receipt_amount_raw VARCHAR,
  document_date DATE,
  document_date_raw VARCHAR,
  source_file VARCHAR NOT NULL,
  source_sheet VARCHAR NOT NULL,
  source_row BIGINT NOT NULL,
  FOREIGN KEY (vendor_contract_id)
    REFERENCES core.dim_vendor_contract(vendor_contract_id)
);

INSERT INTO core.fact_vendor_receipt_detail
SELECT
  source_fact_id(raw.source_file, raw.source_sheet, raw.source_row),
  raw.vendor_contract_id,
  raw.contract_name,
  raw.vendor_name,
  parse_decimal(raw.receipt_amount_raw),
  raw.receipt_amount_raw,
  parse_excel_date(raw.document_date_raw),
  raw.document_date_raw,
  raw.source_file,
  raw.source_sheet,
  raw.source_row
FROM stg.vendor_receipt_detail_raw AS raw;

CREATE OR REPLACE TABLE core.fact_vendor_valuation_detail (
  detail_id VARCHAR PRIMARY KEY,
  vendor_contract_id VARCHAR,
  contract_name VARCHAR,
  valuation_amount DECIMAL(18, 2),
  valuation_amount_raw VARCHAR,
  account_subject VARCHAR,
  document_date DATE,
  document_date_raw VARCHAR,
  source_file VARCHAR NOT NULL,
  source_sheet VARCHAR NOT NULL,
  source_row BIGINT NOT NULL,
  FOREIGN KEY (vendor_contract_id)
    REFERENCES core.dim_vendor_contract(vendor_contract_id)
);

INSERT INTO core.fact_vendor_valuation_detail
SELECT
  source_fact_id(raw.source_file, raw.source_sheet, raw.source_row),
  raw.vendor_contract_id,
  raw.contract_name,
  parse_decimal(raw.valuation_amount_raw),
  raw.valuation_amount_raw,
  raw.account_subject,
  parse_excel_date(raw.document_date_raw),
  raw.document_date_raw,
  raw.source_file,
  raw.source_sheet,
  raw.source_row
FROM stg.vendor_valuation_detail_raw AS raw;

CREATE OR REPLACE TABLE core.fact_vendor_payment_detail (
  detail_id VARCHAR PRIMARY KEY,
  vendor_contract_id VARCHAR,
  contract_name VARCHAR,
  vendor_name VARCHAR,
  payment_amount DECIMAL(18, 2),
  payment_amount_raw VARCHAR,
  document_date DATE,
  document_date_raw VARCHAR,
  source_file VARCHAR NOT NULL,
  source_sheet VARCHAR NOT NULL,
  source_row BIGINT NOT NULL,
  FOREIGN KEY (vendor_contract_id)
    REFERENCES core.dim_vendor_contract(vendor_contract_id)
);

INSERT INTO core.fact_vendor_payment_detail
SELECT
  source_fact_id(raw.source_file, raw.source_sheet, raw.source_row),
  raw.vendor_contract_id,
  raw.contract_name,
  raw.vendor_name,
  parse_decimal(raw.payment_amount_raw),
  raw.payment_amount_raw,
  parse_excel_date(raw.document_date_raw),
  raw.document_date_raw,
  raw.source_file,
  raw.source_sheet,
  raw.source_row
FROM stg.vendor_payment_detail_raw AS raw;

CREATE OR REPLACE TABLE audit.conversion_issues AS
SELECT *
FROM (
  SELECT
    'core.fact_income_detail' AS target_table,
    source_file,
    source_row,
    'valuation_amount' AS field_name,
    valuation_amount_raw AS raw_value,
    'amount' AS issue_type
  FROM stg.income_detail_raw
  WHERE NULLIF(valuation_amount_raw, '') IS NOT NULL
    AND parse_decimal(valuation_amount_raw) IS NULL
  UNION ALL
  SELECT
    'core.fact_income_detail',
    source_file,
    source_row,
    'valuation_date',
    valuation_date_raw,
    'date'
  FROM stg.income_detail_raw
  WHERE NULLIF(valuation_date_raw, '') IS NOT NULL
    AND parse_excel_date(valuation_date_raw) IS NULL
  UNION ALL
  SELECT
    'core.fact_payment_detail',
    source_file,
    source_row,
    'payment_amount',
    payment_amount_raw,
    'amount'
  FROM stg.payment_detail_raw
  WHERE NULLIF(payment_amount_raw, '') IS NOT NULL
    AND parse_decimal(payment_amount_raw) IS NULL
  UNION ALL
  SELECT
    'core.fact_payment_detail',
    source_file,
    source_row,
    'payment_date',
    payment_date_raw,
    'date'
  FROM stg.payment_detail_raw
  WHERE NULLIF(payment_date_raw, '') IS NOT NULL
    AND parse_excel_date(payment_date_raw) IS NULL
  UNION ALL
  SELECT
    'core.fact_invoice_detail',
    source_file,
    source_row,
    'gross_amount',
    gross_amount_raw,
    'amount'
  FROM stg.invoice_detail_raw
  WHERE NULLIF(gross_amount_raw, '') IS NOT NULL
    AND parse_decimal(gross_amount_raw) IS NULL
  UNION ALL
  SELECT
    'core.fact_invoice_detail',
    source_file,
    source_row,
    'invoice_date',
    invoice_date_raw,
    'date'
  FROM stg.invoice_detail_raw
  WHERE NULLIF(invoice_date_raw, '') IS NOT NULL
    AND parse_excel_date(invoice_date_raw) IS NULL
  UNION ALL
  SELECT
    'core.fact_vendor_receipt_detail',
    source_file,
    source_row,
    'receipt_amount',
    receipt_amount_raw,
    'amount'
  FROM stg.vendor_receipt_detail_raw
  WHERE NULLIF(receipt_amount_raw, '') IS NOT NULL
    AND parse_decimal(receipt_amount_raw) IS NULL
  UNION ALL
  SELECT
    'core.fact_vendor_valuation_detail',
    source_file,
    source_row,
    'valuation_amount',
    valuation_amount_raw,
    'amount'
  FROM stg.vendor_valuation_detail_raw
  WHERE NULLIF(valuation_amount_raw, '') IS NOT NULL
    AND parse_decimal(valuation_amount_raw) IS NULL
  UNION ALL
  SELECT
    'core.fact_vendor_payment_detail',
    source_file,
    source_row,
    'payment_amount',
    payment_amount_raw,
    'amount'
  FROM stg.vendor_payment_detail_raw
  WHERE NULLIF(payment_amount_raw, '') IS NOT NULL
    AND parse_decimal(payment_amount_raw) IS NULL
);

CREATE OR REPLACE TABLE audit.contract_reference_issues AS
SELECT
  source_table,
  contract_reference,
  reference_status,
  COUNT(*) AS row_count,
  MIN(source_file) AS example_source_file,
  MIN(source_row) AS example_source_row
FROM (
  SELECT
    'core.fact_income_detail' AS source_table,
    contract_id AS contract_reference,
    reference_status,
    source_file,
    source_row
  FROM core.fact_income_detail
  WHERE reference_status <> 'ledger_contract'
  UNION ALL
  SELECT
    'core.fact_payment_detail',
    contract_id,
    reference_status,
    source_file,
    source_row
  FROM core.fact_payment_detail
  WHERE reference_status <> 'ledger_contract'
  UNION ALL
  SELECT
    'core.fact_invoice_detail',
    contract_id,
    reference_status,
    source_file,
    source_row
  FROM core.fact_invoice_detail
  WHERE reference_status <> 'ledger_contract'
)
GROUP BY 1, 2, 3
ORDER BY 1, 4 DESC, 2;

CREATE OR REPLACE TABLE audit.vendor_mapping_coverage AS
SELECT
  vendor_contract_id,
  mapping_row_count,
  subitem_row_count,
  receipt_row_count,
  valuation_row_count,
  payment_row_count
FROM core.dim_vendor_contract
WHERE mapping_row_count = 0
  AND (subitem_row_count > 0
    OR receipt_row_count > 0
    OR valuation_row_count > 0
    OR payment_row_count > 0)
ORDER BY
  receipt_row_count + valuation_row_count + payment_row_count DESC,
  vendor_contract_id;
