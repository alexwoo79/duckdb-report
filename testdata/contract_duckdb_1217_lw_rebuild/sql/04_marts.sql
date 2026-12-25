CREATE OR REPLACE TABLE mart.agg_income_by_contract (
  contract_id VARCHAR PRIMARY KEY,
  total_valuation DECIMAL(38, 2) NOT NULL,
  detail_count BIGINT NOT NULL
);

INSERT INTO mart.agg_income_by_contract
SELECT
  contract_id,
  COALESCE(SUM(valuation_amount), 0),
  COUNT(*)
FROM core.fact_income_detail
WHERE contract_id IS NOT NULL
GROUP BY contract_id;

CREATE OR REPLACE TABLE mart.agg_payment_by_contract (
  contract_id VARCHAR PRIMARY KEY,
  total_payment DECIMAL(38, 2) NOT NULL,
  detail_count BIGINT NOT NULL
);

INSERT INTO mart.agg_payment_by_contract
SELECT
  contract_id,
  COALESCE(SUM(payment_amount), 0),
  COUNT(*)
FROM core.fact_payment_detail
WHERE contract_id IS NOT NULL
GROUP BY contract_id;

CREATE OR REPLACE TABLE mart.agg_invoice_by_contract (
  contract_id VARCHAR PRIMARY KEY,
  total_invoice DECIMAL(38, 2) NOT NULL,
  detail_count BIGINT NOT NULL
);

INSERT INTO mart.agg_invoice_by_contract
SELECT
  contract_id,
  COALESCE(SUM(gross_amount), 0),
  COUNT(*)
FROM core.fact_invoice_detail
WHERE contract_id IS NOT NULL
GROUP BY contract_id;

CREATE OR REPLACE TABLE mart.agg_vendor_receipt_by_vendor (
  vendor_contract_id VARCHAR PRIMARY KEY,
  total_receipt DECIMAL(38, 2) NOT NULL,
  detail_count BIGINT NOT NULL
);

INSERT INTO mart.agg_vendor_receipt_by_vendor
SELECT
  vendor_contract_id,
  COALESCE(SUM(receipt_amount), 0),
  COUNT(*)
FROM core.fact_vendor_receipt_detail
WHERE vendor_contract_id IS NOT NULL
GROUP BY vendor_contract_id;

CREATE OR REPLACE TABLE mart.agg_vendor_valuation_by_vendor (
  vendor_contract_id VARCHAR PRIMARY KEY,
  total_valuation DECIMAL(38, 2) NOT NULL,
  detail_count BIGINT NOT NULL
);

INSERT INTO mart.agg_vendor_valuation_by_vendor
SELECT
  vendor_contract_id,
  COALESCE(SUM(valuation_amount), 0),
  COUNT(*)
FROM core.fact_vendor_valuation_detail
WHERE vendor_contract_id IS NOT NULL
GROUP BY vendor_contract_id;

CREATE OR REPLACE TABLE mart.agg_vendor_payment_by_vendor (
  vendor_contract_id VARCHAR PRIMARY KEY,
  total_payment DECIMAL(38, 2) NOT NULL,
  detail_count BIGINT NOT NULL
);

INSERT INTO mart.agg_vendor_payment_by_vendor
SELECT
  vendor_contract_id,
  COALESCE(SUM(payment_amount), 0),
  COUNT(*)
FROM core.fact_vendor_payment_detail
WHERE vendor_contract_id IS NOT NULL
GROUP BY vendor_contract_id;

CREATE OR REPLACE TABLE mart.agg_contract_financial (
  contract_id VARCHAR PRIMARY KEY,
  income_valuation_total DECIMAL(38, 2) NOT NULL,
  invoice_total DECIMAL(38, 2) NOT NULL,
  payment_total DECIMAL(38, 2) NOT NULL,
  vendor_valuation_total DECIMAL(38, 2),
  vendor_receipt_total DECIMAL(38, 2),
  vendor_payment_total DECIMAL(38, 2),
  has_vendor_allocation_conflict BOOLEAN NOT NULL
);

INSERT INTO mart.agg_contract_financial
WITH confirmed_allocations AS (
  SELECT contract_id, vendor_contract_id
  FROM core.bridge_contract_vendor_allocation
  WHERE allocation_status = 'confirmed_100'
),
allocated_vendor_valuation AS (
  SELECT
    allocation.contract_id,
    SUM(summary.total_valuation) AS total_value
  FROM core.bridge_contract_vendor_allocation AS allocation
  JOIN mart.agg_vendor_valuation_by_vendor AS summary
    ON summary.vendor_contract_id = allocation.vendor_contract_id
  WHERE allocation.allocation_status = 'confirmed_100'
  GROUP BY allocation.contract_id
),
allocated_vendor_receipt AS (
  SELECT
    allocation.contract_id,
    SUM(summary.total_receipt) AS total_value
  FROM core.bridge_contract_vendor_allocation AS allocation
  JOIN mart.agg_vendor_receipt_by_vendor AS summary
    ON summary.vendor_contract_id = allocation.vendor_contract_id
  WHERE allocation.allocation_status = 'confirmed_100'
  GROUP BY allocation.contract_id
),
allocated_vendor_payment AS (
  SELECT
    allocation.contract_id,
    SUM(summary.total_payment) AS total_value
  FROM core.bridge_contract_vendor_allocation AS allocation
  JOIN mart.agg_vendor_payment_by_vendor AS summary
    ON summary.vendor_contract_id = allocation.vendor_contract_id
  WHERE allocation.allocation_status = 'confirmed_100'
  GROUP BY allocation.contract_id
),
conflict_contracts AS (
  SELECT DISTINCT contract_id
  FROM core.bridge_contract_vendor_allocation
  WHERE allocation_status = 'needs_confirmation'
)
SELECT
  contract.contract_id,
  COALESCE(income.total_valuation, 0),
  COALESCE(invoice.total_invoice, 0),
  COALESCE(payment.total_payment, 0),
  allocated_vendor_valuation.total_value,
  allocated_vendor_receipt.total_value,
  allocated_vendor_payment.total_value,
  conflict_contracts.contract_id IS NOT NULL
FROM core.dim_contract AS contract
LEFT JOIN mart.agg_income_by_contract AS income
  ON income.contract_id = contract.contract_id
LEFT JOIN mart.agg_invoice_by_contract AS invoice
  ON invoice.contract_id = contract.contract_id
LEFT JOIN mart.agg_payment_by_contract AS payment
  ON payment.contract_id = contract.contract_id
LEFT JOIN allocated_vendor_valuation
  ON allocated_vendor_valuation.contract_id = contract.contract_id
LEFT JOIN allocated_vendor_receipt
  ON allocated_vendor_receipt.contract_id = contract.contract_id
LEFT JOIN allocated_vendor_payment
  ON allocated_vendor_payment.contract_id = contract.contract_id
LEFT JOIN conflict_contracts
  ON conflict_contracts.contract_id = contract.contract_id;

CREATE OR REPLACE TABLE audit.subitem_vendor_amount_conflicts AS
SELECT
  vendor_contract_id,
  COUNT(*) AS subitem_row_count,
  COUNT(DISTINCT vendor_contract_amount) AS amount_variant_count,
  MIN(vendor_contract_amount) AS minimum_amount,
  MAX(vendor_contract_amount) AS maximum_amount
FROM core.bridge_contract_subitem
WHERE vendor_contract_id IS NOT NULL
  AND vendor_contract_amount IS NOT NULL
GROUP BY vendor_contract_id
HAVING COUNT(DISTINCT vendor_contract_amount) > 1
ORDER BY vendor_contract_id;

CREATE OR REPLACE TABLE mart.agg_contract_ledger (
  contract_id VARCHAR PRIMARY KEY,
  is_standard_code BOOLEAN NOT NULL,
  project_name VARCHAR,
  contract_name VARCHAR,
  party_name VARCHAR,
  lead_department VARCHAR,
  business_type VARCHAR,
  region_name VARCHAR,
  is_general_contract VARCHAR,
  signed_date DATE,
  contract_amount DECIMAL(18, 2),
  writeoff_receivable DECIMAL(18, 2),
  settlement_amount DECIMAL(18, 2),
  contract_status_class VARCHAR,
  income_settlement_class VARCHAR,
  income_valuation_total DECIMAL(38, 2) NOT NULL,
  invoice_total DECIMAL(38, 2) NOT NULL,
  payment_total DECIMAL(38, 2) NOT NULL,
  receivable_balance DECIMAL(38, 2) NOT NULL,
  effective_receivable DECIMAL(38, 2) NOT NULL,
  vendor_contract_amount_total DECIMAL(38, 2),
  vendor_valuation_total DECIMAL(38, 2),
  vendor_receipt_total DECIMAL(38, 2),
  vendor_payment_total DECIMAL(38, 2),
  vendor_payable_balance DECIMAL(38, 2),
  receipt_unpaid DECIMAL(38, 2),
  contract_valuation_rate DOUBLE,
  contract_payment_rate DOUBLE,
  vendor_valuation_rate DOUBLE,
  vendor_payment_rate DOUBLE,
  leader_names VARCHAR,
  has_vendor_allocation_conflict BOOLEAN NOT NULL,
  has_vendor_amount_conflict BOOLEAN NOT NULL
);

INSERT INTO mart.agg_contract_ledger
WITH vendor_contract_amount AS (
  SELECT
    vendor_amount.contract_id,
    SUM(vendor_amount.amount) AS vendor_contract_amount_total
  FROM (
    SELECT
      contract_id,
      vendor_contract_id,
      MAX(vendor_contract_amount) AS amount
    FROM core.bridge_contract_subitem
    WHERE vendor_contract_id IS NOT NULL
    GROUP BY contract_id, vendor_contract_id
  ) AS vendor_amount
  JOIN core.bridge_contract_vendor_allocation AS allocation
    ON allocation.contract_id = vendor_amount.contract_id
    AND allocation.vendor_contract_id = vendor_amount.vendor_contract_id
    AND allocation.allocation_status = 'confirmed_100'
  GROUP BY vendor_amount.contract_id
),
leaders AS (
  SELECT
    contract_id,
    string_agg(subitem_leader, '、' ORDER BY subitem_leader) AS leader_names
  FROM (
    SELECT DISTINCT contract_id, subitem_leader
    FROM core.bridge_contract_subitem
    WHERE subitem_leader IS NOT NULL
  )
  GROUP BY contract_id
),
vendor_amount_conflicts AS (
  SELECT DISTINCT contract_id
  FROM core.bridge_contract_subitem
  WHERE vendor_contract_id IN (
    SELECT vendor_contract_id
    FROM audit.subitem_vendor_amount_conflicts
  )
)
SELECT
  contract.contract_id,
  contract.is_standard_code,
  contract.project_name,
  contract.contract_name,
  contract.party_name,
  contract.lead_department,
  contract.business_type,
  contract.region_name,
  contract.is_general_contract,
  contract.signed_date,
  contract.total_contract_amount,
  contract.writeoff_receivable,
  contract.settlement_amount,
  contract.contract_status_class,
  contract.income_settlement_class,
  financial.income_valuation_total,
  financial.invoice_total,
  financial.payment_total,
  financial.income_valuation_total - financial.payment_total,
  financial.income_valuation_total
    - financial.payment_total
    - COALESCE(contract.writeoff_receivable, 0),
  vendor_contract_amount.vendor_contract_amount_total,
  financial.vendor_valuation_total,
  financial.vendor_receipt_total,
  financial.vendor_payment_total,
  COALESCE(financial.vendor_valuation_total, 0)
    - COALESCE(financial.vendor_payment_total, 0),
  financial.payment_total - COALESCE(financial.vendor_payment_total, 0),
  CASE
    WHEN COALESCE(contract.total_contract_amount, 0) = 0 THEN NULL
    ELSE CAST(financial.income_valuation_total AS DOUBLE)
      / CAST(contract.total_contract_amount AS DOUBLE)
  END,
  CASE
    WHEN financial.income_valuation_total = 0 THEN NULL
    ELSE CAST(financial.payment_total AS DOUBLE)
      / CAST(financial.income_valuation_total AS DOUBLE)
  END,
  CASE
    WHEN COALESCE(vendor_contract_amount.vendor_contract_amount_total, 0) = 0
      THEN NULL
    ELSE CAST(COALESCE(financial.vendor_valuation_total, 0) AS DOUBLE)
      / CAST(vendor_contract_amount.vendor_contract_amount_total AS DOUBLE)
  END,
  CASE
    WHEN COALESCE(financial.vendor_valuation_total, 0) = 0 THEN NULL
    ELSE CAST(COALESCE(financial.vendor_payment_total, 0) AS DOUBLE)
      / CAST(financial.vendor_valuation_total AS DOUBLE)
  END,
  leaders.leader_names,
  financial.has_vendor_allocation_conflict,
  vendor_amount_conflicts.contract_id IS NOT NULL
FROM core.dim_contract AS contract
JOIN mart.agg_contract_financial AS financial
  ON financial.contract_id = contract.contract_id
LEFT JOIN vendor_contract_amount
  ON vendor_contract_amount.contract_id = contract.contract_id
LEFT JOIN leaders
  ON leaders.contract_id = contract.contract_id
LEFT JOIN vendor_amount_conflicts
  ON vendor_amount_conflicts.contract_id = contract.contract_id
WHERE contract.is_ledger_contract;

CREATE OR REPLACE TABLE audit.contract_reconciliation AS
WITH subitem_amounts AS (
  SELECT
    contract_id,
    SUM(subitem_contract_amount) AS subitem_contract_amount,
    SUM(subitem_valuation_amount) AS subitem_valuation_amount,
    SUM(subitem_payment_amount) AS subitem_payment_amount
  FROM core.bridge_contract_subitem
  GROUP BY contract_id
)
SELECT
  ledger.contract_id,
  ledger.contract_amount,
  COALESCE(subitem_amounts.subitem_contract_amount, 0) AS subitem_contract_amount,
  ledger.contract_amount
    - COALESCE(subitem_amounts.subitem_contract_amount, 0)
    AS contract_amount_difference,
  ledger.income_valuation_total AS detail_valuation_amount,
  COALESCE(subitem_amounts.subitem_valuation_amount, 0)
    AS subitem_valuation_amount,
  ledger.income_valuation_total
    - COALESCE(subitem_amounts.subitem_valuation_amount, 0)
    AS valuation_difference,
  ledger.payment_total AS detail_payment_amount,
  COALESCE(subitem_amounts.subitem_payment_amount, 0)
    AS subitem_payment_amount,
  ledger.payment_total
    - COALESCE(subitem_amounts.subitem_payment_amount, 0)
    AS payment_difference
FROM mart.agg_contract_ledger AS ledger
LEFT JOIN subitem_amounts
  ON subitem_amounts.contract_id = ledger.contract_id;
