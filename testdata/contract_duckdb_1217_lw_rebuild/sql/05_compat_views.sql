CREATE OR REPLACE TABLE meta.workflow_relation (
  sort_order BIGINT PRIMARY KEY,
  relation_name VARCHAR,
  source_catalog VARCHAR,
  source_schema VARCHAR,
  source_table VARCHAR,
  source_columns VARCHAR,
  target_catalog VARCHAR,
  target_schema VARCHAR,
  target_table VARCHAR,
  target_columns VARCHAR,
  notes VARCHAR
);

INSERT INTO meta.workflow_relation
SELECT
  sort_order,
  relation_name,
  source_catalog,
  source_schema,
  source_table,
  source_columns,
  target_catalog,
  target_schema,
  target_table,
  target_columns,
  notes
FROM read_parquet('data/er_diagram.parquet');

CREATE OR REPLACE VIEW main."ER_DIAGRAM" AS
SELECT * FROM meta.workflow_relation ORDER BY sort_order;

CREATE OR REPLACE TABLE audit.change_log (
  audit_id VARCHAR PRIMARY KEY,
  changed_at TIMESTAMP,
  ledger_object VARCHAR,
  operation_type VARCHAR,
  business_key VARCHAR,
  changed_column VARCHAR,
  old_value VARCHAR,
  new_value VARCHAR,
  old_row JSON,
  new_row JSON,
  update_channel VARCHAR,
  script_name VARCHAR
);

INSERT INTO audit.change_log
SELECT
  "审计ID",
  "变更时间",
  "台账对象",
  "操作类型",
  "业务键",
  "变更列",
  "旧值",
  "新值",
  TRY_CAST("旧行" AS JSON),
  TRY_CAST("新行" AS JSON),
  "更新渠道",
  "执行脚本"
FROM read_parquet('data/legacy_change_audit.parquet');

CREATE OR REPLACE VIEW main."AB合同台账_变更审计" AS
SELECT
  audit_id AS "审计ID",
  changed_at AS "变更时间",
  ledger_object AS "台账对象",
  operation_type AS "操作类型",
  business_key AS "业务键",
  changed_column AS "变更列",
  old_value AS "旧值",
  new_value AS "新值",
  old_row AS "旧行",
  new_row AS "新行",
  update_channel AS "更新渠道",
  script_name AS "执行脚本"
FROM audit.change_log;

CREATE OR REPLACE VIEW main."view_AB_变更明细" AS
SELECT
  "审计ID",
  "变更时间",
  "台账对象",
  "操作类型",
  "业务键",
  "变更列",
  "旧值",
  "新值",
  "旧行",
  "新行",
  "更新渠道",
  "执行脚本"
FROM main."AB合同台账_变更审计";

CREATE OR REPLACE VIEW main."view_AB_变更汇总" AS
SELECT
  date_trunc('minute', "变更时间") AS "变更分钟",
  "台账对象",
  "操作类型",
  "更新渠道",
  "执行脚本",
  COUNT(*) AS "字段变更行数",
  COUNT(DISTINCT "业务键") AS "涉及业务键数"
FROM main."AB合同台账_变更审计"
GROUP BY ALL;

CREATE OR REPLACE VIEW main."收入明细" AS
SELECT
  contract_id AS "合同编号",
  project_name AS "项目名称",
  valuation_amount_raw AS "收入计价金额",
  valuation_date AS "收入计价时间"
FROM core.fact_income_detail
WHERE contract_id IS NOT NULL;

CREATE OR REPLACE VIEW main."回款明细" AS
SELECT
  contract_id AS "合同编号",
  contract_name AS "合同名称",
  payment_amount_raw AS "回款金额",
  payment_date AS "回款日期"
FROM core.fact_payment_detail
WHERE contract_id IS NOT NULL;

CREATE OR REPLACE VIEW main."开票明细" AS
SELECT
  counterparty_name AS "对方单位",
  net_amount_raw AS "不含税金额",
  tax_amount_raw AS "税额",
  gross_amount_raw AS "含税金额",
  contract_id AS "合同编号",
  project_name AS "项目名称",
  invoice_date AS "开票日期"
FROM core.fact_invoice_detail
WHERE contract_id IS NOT NULL;

CREATE OR REPLACE VIEW main."外委收票明细" AS
SELECT
  vendor_contract_id AS "委外合同编号",
  contract_name AS "合同名称",
  vendor_name AS "客商名称",
  receipt_amount_raw AS "本次收票金额",
  document_date AS "凭证日期"
FROM core.fact_vendor_receipt_detail
WHERE vendor_contract_id IS NOT NULL;

CREATE OR REPLACE VIEW main."外委计价明细" AS
SELECT
  vendor_contract_id AS "委外合同编号",
  contract_name AS "合同名称",
  valuation_amount_raw AS "本次计价金额",
  account_subject AS "会计科目",
  document_date AS "凭证日期"
FROM core.fact_vendor_valuation_detail
WHERE vendor_contract_id IS NOT NULL;

CREATE OR REPLACE VIEW main."外委付款明细" AS
SELECT
  vendor_contract_id AS "委外合同编号",
  contract_name AS "合同名称",
  vendor_name AS "客商名称",
  payment_amount_raw AS "外委付款金额",
  document_date AS "外委付款日期"
FROM core.fact_vendor_payment_detail
WHERE vendor_contract_id IS NOT NULL;

CREATE OR REPLACE VIEW main."合同编号映射表" AS
SELECT
  contract_id AS "合同编号",
  vendor_contract_id AS "委外合同编号",
  subitem_content AS "分项合同内容",
  vendor_subitem_label AS "委外分项标签"
FROM core.bridge_contract_vendor_mapping;

CREATE OR REPLACE VIEW main."收入汇总" AS
SELECT
  contract_id AS "合同编号",
  total_valuation AS "总开累计价"
FROM mart.agg_income_by_contract;

CREATE OR REPLACE VIEW main."回款汇总" AS
SELECT
  contract_id AS "合同编号",
  total_payment AS "总开累回款"
FROM mart.agg_payment_by_contract;

CREATE OR REPLACE VIEW main."开票汇总" AS
SELECT
  contract_id AS "合同编号",
  total_invoice AS "总开累开票"
FROM mart.agg_invoice_by_contract;

CREATE OR REPLACE VIEW main."外委收票汇总" AS
SELECT
  allocation.contract_id AS "合同编号",
  summary.vendor_contract_id AS "委外合同编号",
  CASE
    WHEN allocation.allocation_status = 'confirmed_100'
      THEN summary.total_receipt
    ELSE NULL
  END AS "总委外开累收票"
FROM mart.agg_vendor_receipt_by_vendor AS summary
LEFT JOIN core.bridge_contract_vendor_allocation AS allocation
  ON allocation.vendor_contract_id = summary.vendor_contract_id;

CREATE OR REPLACE VIEW main."外委计价汇总" AS
SELECT
  allocation.contract_id AS "合同编号",
  summary.vendor_contract_id AS "委外合同编号",
  CASE
    WHEN allocation.allocation_status = 'confirmed_100'
      THEN summary.total_valuation
    ELSE NULL
  END AS "总委外开累计价"
FROM mart.agg_vendor_valuation_by_vendor AS summary
LEFT JOIN core.bridge_contract_vendor_allocation AS allocation
  ON allocation.vendor_contract_id = summary.vendor_contract_id;

CREATE OR REPLACE VIEW main."外委付款汇总" AS
SELECT
  allocation.contract_id AS "合同编号",
  summary.vendor_contract_id AS "委外合同编号",
  CASE
    WHEN allocation.allocation_status = 'confirmed_100'
      THEN summary.total_payment
    ELSE NULL
  END AS "总委外开累付款"
FROM mart.agg_vendor_payment_by_vendor AS summary
LEFT JOIN core.bridge_contract_vendor_allocation AS allocation
  ON allocation.vendor_contract_id = summary.vendor_contract_id;

CREATE OR REPLACE VIEW main."收支合同台账_总表" AS
SELECT
  strftime(signed_date, '%Y-%m-%d') AS "签订日期",
  project_name AS "项目名称",
  contract_name AS "合同名称",
  party_name AS "甲方单位名称",
  contract_id AS "合同编号",
  lead_department AS "牵头部门",
  business_type AS "业务类型",
  region_name AS "所属区域",
  is_general_contract AS "是否总包",
  signed_date AS "签订时间",
  contract_amount AS "总合同额",
  income_valuation_total AS "总开累计价",
  invoice_total AS "总开累开票",
  payment_total AS "总开累回款",
  receivable_balance AS "总账面应收账款余额",
  CASE
    WHEN contract_valuation_rate IS NULL THEN NULL
    ELSE printf('%.2f%%', contract_valuation_rate * 100)
  END AS "总合同计价率",
  CASE
    WHEN contract_payment_rate IS NULL THEN NULL
    ELSE printf('%.2f%%', contract_payment_rate * 100)
  END AS "总合同回款率",
  writeoff_receivable AS "冲销应收账款",
  settlement_amount AS "结算金额",
  effective_receivable AS "总有效应收账款",
  contract_status_class AS "合同状态分类",
  income_settlement_class AS "收入合同结算分类",
  leader_names AS "责任领导",
  vendor_contract_amount_total AS "总委外合同额",
  vendor_valuation_total AS "总委外开累计价",
  vendor_receipt_total AS "总委外开累收票",
  vendor_payment_total AS "总委外开累付款",
  CASE
    WHEN vendor_valuation_rate IS NULL THEN NULL
    ELSE printf('%.2f%%', vendor_valuation_rate * 100)
  END AS "总委外计价率",
  CASE
    WHEN vendor_payment_rate IS NULL THEN NULL
    ELSE printf('%.2f%%', vendor_payment_rate * 100)
  END AS "总委外计价付款率",
  vendor_payable_balance AS "总委外应付账款余额",
  receipt_unpaid AS "总回款未支付"
FROM mart.agg_contract_ledger;

CREATE OR REPLACE VIEW main."收支合同台账_分项" AS
WITH safe_vendor AS (
  SELECT
    subitem.subitem_id,
    subitem.contract_id,
    contract.project_name,
    contract.contract_name,
    contract.income_settlement_class,
    subitem.vendor_contract_id,
    subitem.subitem_content,
    subitem.is_equity,
    subitem.subitem_contract_amount,
    subitem.subitem_valuation_amount,
    subitem.subitem_payment_amount,
    subitem.subitem_leader,
    subitem.vendor_contract_name,
    subitem.vendor_unit_name,
    subitem.vendor_contract_amount,
    subitem.vendor_settlement_class,
    vendor.subitem_row_count,
    CASE
      WHEN vendor.subitem_row_count = 1
        THEN valuation.total_valuation
      ELSE NULL
    END AS vendor_valuation_actual,
    CASE
      WHEN vendor.subitem_row_count = 1
        THEN receipt.total_receipt
      ELSE NULL
    END AS vendor_receipt_actual,
    CASE
      WHEN vendor.subitem_row_count = 1
        THEN payment.total_payment
      ELSE NULL
    END AS vendor_payment_actual
  FROM core.bridge_contract_subitem AS subitem
  JOIN core.dim_contract AS contract
    ON contract.contract_id = subitem.contract_id
  LEFT JOIN core.dim_vendor_contract AS vendor
    ON vendor.vendor_contract_id = subitem.vendor_contract_id
  LEFT JOIN mart.agg_vendor_valuation_by_vendor AS valuation
    ON valuation.vendor_contract_id = subitem.vendor_contract_id
  LEFT JOIN mart.agg_vendor_receipt_by_vendor AS receipt
    ON receipt.vendor_contract_id = subitem.vendor_contract_id
  LEFT JOIN mart.agg_vendor_payment_by_vendor AS payment
    ON payment.vendor_contract_id = subitem.vendor_contract_id
)
SELECT
  project_name AS "项目名称",
  contract_name AS "合同名称",
  contract_id AS "合同编号",
  subitem_content AS "分项合同内容",
  is_equity AS "是否权益",
  subitem_contract_amount AS "分项合同额",
  subitem_valuation_amount AS "分项开累计价",
  subitem_payment_amount AS "分项开累回款",
  CASE
    WHEN COALESCE(subitem_contract_amount, 0) = 0 THEN NULL
    ELSE printf(
      '%.2f%%',
      COALESCE(subitem_valuation_amount, 0) / subitem_contract_amount * 100
    )
  END AS "分项计价率",
  CASE
    WHEN COALESCE(subitem_valuation_amount, 0) = 0 THEN NULL
    ELSE printf(
      '%.2f%%',
      COALESCE(subitem_payment_amount, 0) / subitem_valuation_amount * 100
    )
  END AS "分项计价回款率",
  subitem_leader AS "分项责任领导",
  vendor_contract_name AS "委外合同名称",
  vendor_contract_id AS "委外合同编号",
  vendor_unit_name AS "委外单位名称",
  vendor_contract_amount AS "委外合同额",
  vendor_valuation_actual AS "委外合同开累计价",
  vendor_receipt_actual AS "委外合同开累收票",
  vendor_payment_actual AS "委外合同开累付款",
  CASE
    WHEN vendor_valuation_actual IS NULL
      OR vendor_payment_actual IS NULL THEN NULL
    ELSE vendor_valuation_actual - vendor_payment_actual
  END AS "委外应付账款余额",
  CASE
    WHEN COALESCE(vendor_contract_amount, 0) = 0
      OR vendor_valuation_actual IS NULL THEN NULL
    ELSE printf(
      '%.2f%%',
      vendor_valuation_actual / vendor_contract_amount * 100
    )
  END AS "委外计价率",
  CASE
    WHEN COALESCE(vendor_valuation_actual, 0) = 0
      OR vendor_payment_actual IS NULL THEN NULL
    ELSE printf(
      '%.2f%%',
      vendor_payment_actual / vendor_valuation_actual * 100
    )
  END AS "委外计价付款率",
  vendor_settlement_class AS "委外结算情况分类",
  CASE
    WHEN vendor_payment_actual IS NULL THEN NULL
    ELSE COALESCE(subitem_payment_amount, 0) - vendor_payment_actual
  END AS "已回款未支付",
  income_settlement_class AS "收入合同结算分类"
FROM safe_vendor;

CREATE OR REPLACE VIEW main."view_active_总表_A" AS
SELECT *
FROM main."收支合同台账_总表"
WHERE "合同编号" IS NOT NULL
  AND COALESCE("收入合同结算分类", '') NOT IN (
    '合同未执行',
    '已结算，无欠款',
    '甲方无结算流程，无欠款',
    '有争议，延后'
  );

CREATE OR REPLACE VIEW main."view_active_分项_B" AS
SELECT *
FROM main."收支合同台账_分项"
WHERE "合同编号" IS NOT NULL
  AND COALESCE("收入合同结算分类", '') NOT IN (
    '合同未执行',
    '已结算，无欠款',
    '甲方无结算流程，无欠款',
    '有争议，延后'
  );

CREATE OR REPLACE VIEW main."ER_contract" AS
SELECT *
FROM main."收支合同台账_总表"
WHERE "业务类型" IN ('能源管理', '研究业务', '策划业务', '营销代理业务')
ORDER BY "签订日期";

CREATE OR REPLACE VIEW main.contract_list_info AS
SELECT
  "合同编号",
  "签订日期",
  "项目名称",
  "合同名称",
  "总合同额",
  "所属区域",
  "甲方单位名称",
  "业务类型",
  "责任领导",
  "牵头部门",
  "是否总包",
  "合同状态分类",
  "收入合同结算分类"
FROM main."收支合同台账_总表";
