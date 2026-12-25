CREATE OR REPLACE TABLE audit.vendor_allocation_impact AS
WITH conflicts AS (
  SELECT
    vendor_contract_id,
    COUNT(*) AS candidate_contract_count,
    string_agg(contract_id, '、' ORDER BY contract_id) AS candidate_contracts
  FROM core.bridge_contract_vendor_allocation
  WHERE allocation_status = 'needs_confirmation'
  GROUP BY vendor_contract_id
)
SELECT
  conflicts.vendor_contract_id,
  conflicts.candidate_contract_count,
  conflicts.candidate_contracts,
  valuation.total_valuation,
  receipt.total_receipt,
  payment.total_payment
FROM conflicts
LEFT JOIN mart.agg_vendor_valuation_by_vendor AS valuation
  ON valuation.vendor_contract_id = conflicts.vendor_contract_id
LEFT JOIN mart.agg_vendor_receipt_by_vendor AS receipt
  ON receipt.vendor_contract_id = conflicts.vendor_contract_id
LEFT JOIN mart.agg_vendor_payment_by_vendor AS payment
  ON payment.vendor_contract_id = conflicts.vendor_contract_id
ORDER BY conflicts.vendor_contract_id;

CREATE OR REPLACE TABLE audit.contract_reference_summary AS
SELECT
  source_table,
  reference_status,
  SUM(row_count) AS row_count,
  COUNT(*) AS distinct_reference_count
FROM audit.contract_reference_issues
GROUP BY 1, 2
ORDER BY 1, 3 DESC, 2;

CREATE OR REPLACE TABLE audit.model_summary AS
SELECT 'core.dim_contract' AS object_name, COUNT(*) AS row_count
FROM core.dim_contract
UNION ALL
SELECT 'core.dim_contract.ledger', COUNT(*)
FROM core.dim_contract
WHERE is_ledger_contract
UNION ALL
SELECT 'core.dim_vendor_contract', COUNT(*)
FROM core.dim_vendor_contract
UNION ALL
SELECT 'core.bridge_contract_subitem', COUNT(*)
FROM core.bridge_contract_subitem
UNION ALL
SELECT 'core.bridge_contract_vendor_mapping', COUNT(*)
FROM core.bridge_contract_vendor_mapping
UNION ALL
SELECT 'core.bridge_contract_vendor_allocation', COUNT(*)
FROM core.bridge_contract_vendor_allocation
UNION ALL
SELECT 'core.fact_income_detail', COUNT(*)
FROM core.fact_income_detail
UNION ALL
SELECT 'core.fact_payment_detail', COUNT(*)
FROM core.fact_payment_detail
UNION ALL
SELECT 'core.fact_invoice_detail', COUNT(*)
FROM core.fact_invoice_detail
UNION ALL
SELECT 'core.fact_vendor_receipt_detail', COUNT(*)
FROM core.fact_vendor_receipt_detail
UNION ALL
SELECT 'core.fact_vendor_valuation_detail', COUNT(*)
FROM core.fact_vendor_valuation_detail
UNION ALL
SELECT 'core.fact_vendor_payment_detail', COUNT(*)
FROM core.fact_vendor_payment_detail
UNION ALL
SELECT 'audit.contract_parent_orphans', COUNT(*)
FROM audit.contract_parent_orphans
UNION ALL
SELECT 'audit.vendor_allocation_conflicts', COUNT(*)
FROM audit.vendor_allocation_conflicts
UNION ALL
SELECT 'audit.vendor_mapping_coverage', COUNT(*)
FROM audit.vendor_mapping_coverage
UNION ALL
SELECT 'audit.conversion_issues', COUNT(*)
FROM audit.conversion_issues
UNION ALL
SELECT 'audit.change_log', COUNT(*)
FROM audit.change_log
UNION ALL
SELECT 'meta.workflow_relation', COUNT(*)
FROM meta.workflow_relation
ORDER BY object_name;

CREATE OR REPLACE VIEW main."检查分项表手填列信息" AS
WITH subitem_amounts AS (
  SELECT
    contract_id,
    COUNT(*) AS subitem_row_count,
    SUM(subitem_contract_amount) AS subitem_contract_amount,
    SUM(subitem_valuation_amount) AS subitem_valuation_amount,
    SUM(subitem_payment_amount) AS subitem_payment_amount
  FROM core.bridge_contract_subitem
  GROUP BY contract_id
),
checks AS (
  SELECT
    ledger.contract_id,
    CASE
      WHEN subitem_amounts.contract_id IS NULL THEN '仅在总表'
      ELSE '两表均有'
    END AS contract_presence,
    ledger.contract_amount,
    subitem_amounts.subitem_contract_amount,
    ledger.income_valuation_total,
    subitem_amounts.subitem_valuation_amount,
    ledger.payment_total,
    subitem_amounts.subitem_payment_amount,
    subitem_amounts.subitem_contract_amount
      - ledger.contract_amount AS contract_amount_difference,
    subitem_amounts.subitem_valuation_amount
      - ledger.income_valuation_total AS valuation_difference,
    subitem_amounts.subitem_payment_amount
      - ledger.payment_total AS payment_difference
  FROM mart.agg_contract_ledger AS ledger
  LEFT JOIN subitem_amounts
    ON subitem_amounts.contract_id = ledger.contract_id
),
classified AS (
  SELECT
    *,
    CASE
      WHEN contract_presence = '仅在总表' THEN '分项缺失'
      WHEN contract_amount IS NULL AND subitem_contract_amount IS NULL
        THEN '双方为空'
      WHEN contract_amount IS NULL THEN '总表为空'
      WHEN subitem_contract_amount IS NULL THEN '分项为空'
      WHEN contract_amount = subitem_contract_amount THEN '一致'
      ELSE '不一致'
    END AS contract_amount_check,
    CASE
      WHEN contract_presence = '仅在总表' THEN '分项缺失'
      WHEN income_valuation_total IS NULL
        AND subitem_valuation_amount IS NULL THEN '双方为空'
      WHEN income_valuation_total IS NULL THEN '总表为空'
      WHEN subitem_valuation_amount IS NULL THEN '分项为空'
      WHEN income_valuation_total = subitem_valuation_amount THEN '一致'
      ELSE '不一致'
    END AS valuation_check,
    CASE
      WHEN contract_presence = '仅在总表' THEN '分项缺失'
      WHEN payment_total IS NULL AND subitem_payment_amount IS NULL
        THEN '双方为空'
      WHEN payment_total IS NULL THEN '总表为空'
      WHEN subitem_payment_amount IS NULL THEN '分项为空'
      WHEN payment_total = subitem_payment_amount THEN '一致'
      ELSE '不一致'
    END AS payment_check
  FROM checks
)
SELECT
  contract_id AS "合同编号",
  contract_presence AS "合同存在情况",
  contract_amount AS "总合同额",
  subitem_contract_amount AS "分项合同额合计",
  income_valuation_total AS "总开累计价",
  subitem_valuation_amount AS "分项开累计价合计",
  payment_total AS "总开累回款",
  subitem_payment_amount AS "分项开累回款合计",
  contract_amount_difference AS "合同额差异",
  valuation_difference AS "开累计价差异",
  payment_difference AS "开累回款差异",
  contract_amount_check AS "合同额核对",
  valuation_check AS "开累计价核对",
  payment_check AS "开累回款核对",
  CASE
    WHEN contract_presence <> '两表均有' THEN '合同缺项'
    WHEN '不一致' IN (contract_amount_check, valuation_check, payment_check)
      THEN '金额不一致'
    WHEN '总表为空' IN (contract_amount_check, valuation_check, payment_check)
      OR '分项为空' IN (contract_amount_check, valuation_check, payment_check)
      OR '双方为空' IN (contract_amount_check, valuation_check, payment_check)
      THEN '空值待核'
    ELSE '一致'
  END AS "核对结论"
FROM classified
WHERE
  contract_presence <> '两表均有'
  OR '不一致' IN (contract_amount_check, valuation_check, payment_check)
  OR '总表为空' IN (contract_amount_check, valuation_check, payment_check)
  OR '分项为空' IN (contract_amount_check, valuation_check, payment_check)
  OR '双方为空' IN (contract_amount_check, valuation_check, payment_check);

CREATE OR REPLACE VIEW main."总表vs分项vs明细检查" AS
WITH counts AS (
  SELECT
    ledger.contract_id,
    ledger.contract_amount,
    ledger.income_valuation_total,
    ledger.payment_total,
    ledger.has_vendor_allocation_conflict,
    reconciliation.subitem_contract_amount,
    reconciliation.subitem_valuation_amount,
    reconciliation.subitem_payment_amount,
    COALESCE(income.detail_count, 0) AS income_rows,
    COALESCE(payment.detail_count, 0) AS payment_rows,
    (
      SELECT COUNT(*)
      FROM core.bridge_contract_subitem AS subitem
      WHERE subitem.contract_id = ledger.contract_id
    ) AS subitem_rows
  FROM mart.agg_contract_ledger AS ledger
  JOIN audit.contract_reconciliation AS reconciliation
    ON reconciliation.contract_id = ledger.contract_id
  LEFT JOIN mart.agg_income_by_contract AS income
    ON income.contract_id = ledger.contract_id
  LEFT JOIN mart.agg_payment_by_contract AS payment
    ON payment.contract_id = ledger.contract_id
),
checks AS (
  SELECT
    contract_id,
    '分项合同额' AS check_metric,
    contract_amount AS total_value,
    subitem_contract_amount AS subitem_value,
    CAST(NULL AS DECIMAL(38, 2)) AS detail_value,
    subitem_rows,
    0::BIGINT AS detail_rows,
    0::BIGINT AS invalid_detail_rows,
    '总表来源 → 分项表手填' AS source_chain,
    contract_amount - COALESCE(subitem_contract_amount, 0) AS total_minus_subitem
  FROM counts
  UNION ALL
  SELECT
    contract_id,
    '分项开累计价',
    income_valuation_total,
    subitem_valuation_amount,
    income_valuation_total,
    subitem_rows,
    income_rows,
    0::BIGINT,
    '收入明细 → 收入汇总；分项表手填',
    income_valuation_total - COALESCE(subitem_valuation_amount, 0)
  FROM counts
  UNION ALL
  SELECT
    contract_id,
    '分项开累回款',
    payment_total,
    subitem_payment_amount,
    payment_total,
    subitem_rows,
    payment_rows,
    0::BIGINT,
    '回款明细 → 回款汇总；分项表手填',
    payment_total - COALESCE(subitem_payment_amount, 0)
  FROM counts
),
classified AS (
  SELECT
    *,
    CASE
      WHEN total_value IS NULL AND subitem_value IS NULL
        AND (detail_value IS NULL OR detail_value = 0) THEN '三方均为空'
      WHEN total_value IS NOT DISTINCT FROM subitem_value
        AND (detail_value IS NULL OR total_value IS NOT DISTINCT FROM detail_value)
        THEN '一致'
      WHEN total_value IS NOT DISTINCT FROM detail_value
        AND subitem_value IS NULL THEN '分项缺失或为空'
      WHEN total_value IS NULL
        AND subitem_value IS NOT DISTINCT FROM detail_value
        THEN '总表未回填（分项与明细一致）'
      WHEN subitem_value IS NOT DISTINCT FROM detail_value
        THEN '总表与分项一致但均不同于明细'
      ELSE '分项汇总与明细不符'
    END AS diagnosis
  FROM checks
)
SELECT
  row_number() OVER (
    ORDER BY ABS(COALESCE(subitem_value, 0) - COALESCE(total_value, 0)) DESC,
      contract_id,
      check_metric
  ) AS "优先级",
  contract_id AS "合同编号",
  check_metric AS "核对指标",
  total_value AS "总表值",
  subitem_value AS "分项汇总值",
  detail_value AS "明细重算值",
  subitem_rows AS "分项行数",
  detail_rows AS "明细行数",
  invalid_detail_rows AS "明细空金额行数",
  source_chain AS "数据来源链路",
  diagnosis AS "诊断结论",
  CASE
    WHEN diagnosis = '分项缺失或为空' THEN '核分项表是否漏行或金额未填'
    WHEN diagnosis = '总表未回填（分项与明细一致）' THEN '重算合同汇总以回填总表'
    WHEN diagnosis = '分项汇总与明细不符' THEN '先核明细重复、错挂或漏项，再核分项拆分'
    WHEN diagnosis = '总表与分项一致但均不同于明细' THEN '核对总表与分项是否使用旧口径'
    ELSE '复核合同编号与来源行'
  END AS "核查建议",
  CAST(NULL AS VARCHAR) AS "附加线索",
  COALESCE(subitem_value, 0) - COALESCE(total_value, 0) AS "分项减总表",
  COALESCE(subitem_value, 0) - COALESCE(detail_value, 0) AS "分项减明细",
  CASE
    WHEN total_value IS NULL OR total_value = 0 OR subitem_value IS NULL
      THEN NULL
    ELSE CAST(subitem_value - total_value AS DOUBLE)
      / ABS(CAST(total_value AS DOUBLE))
  END AS "差异率"
FROM classified
WHERE diagnosis <> '一致'
ORDER BY "优先级";
