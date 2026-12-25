DROP SCHEMA IF EXISTS stg CASCADE;
DROP SCHEMA IF EXISTS core CASCADE;
DROP SCHEMA IF EXISTS fact CASCADE;
DROP SCHEMA IF EXISTS mart CASCADE;
DROP SCHEMA IF EXISTS audit CASCADE;
DROP SCHEMA IF EXISTS meta CASCADE;

CREATE SCHEMA IF NOT EXISTS stg;
CREATE SCHEMA IF NOT EXISTS core;
CREATE SCHEMA IF NOT EXISTS mart;
CREATE SCHEMA IF NOT EXISTS audit;
CREATE SCHEMA IF NOT EXISTS meta;

CREATE OR REPLACE TABLE stg.contract_total_raw AS
WITH source_rows AS (
  SELECT
    'G_01_合同数据库-创新研发.xlsx' AS source_file,
    1 AS source_order,
    row_number() OVER () AS source_row,
    *
  FROM read_xlsx(
    'data/G_01_合同数据库-创新研发.xlsx',
    sheet = '收支合同台账-总表',
    range = 'A1:N9999',
    header = true,
    all_varchar = true
  )
  UNION ALL BY NAME
  SELECT
    'G_02_合同数据库-项管总表.xlsx' AS source_file,
    2 AS source_order,
    row_number() OVER () AS source_row,
    *
  FROM read_xlsx(
    'data/G_02_合同数据库-项管总表.xlsx',
    sheet = '收支合同台账-总表',
    range = 'A1:N9999',
    header = true,
    all_varchar = true
  )
)
SELECT
  source_file,
  source_order,
  source_row,
  normalize_identifier("合同编号") AS contract_id,
  normalize_text("项目名称") AS project_name,
  normalize_text("合同名称") AS contract_name,
  normalize_text("甲方单位名称") AS party_name,
  normalize_text("牵头部门") AS lead_department,
  normalize_text("业务类型") AS business_type,
  normalize_text("所属区域") AS region_name,
  normalize_text("是否总包") AS is_general_contract,
  normalize_text("签订时间") AS signed_date_raw,
  normalize_text("总合同额") AS total_contract_amount_raw,
  normalize_text("冲销应收账款") AS writeoff_receivable_raw,
  normalize_text("结算金额") AS settlement_amount_raw,
  normalize_text("合同状态分类") AS contract_status_class,
  normalize_text("收入合同结算分类") AS income_settlement_class
FROM source_rows
WHERE normalize_identifier("合同编号") IS NOT NULL;

CREATE OR REPLACE TABLE stg.contract_subitem_raw AS
WITH source_rows AS (
  SELECT
    'G_01_合同数据库-创新研发.xlsx' AS source_file,
    1 AS source_order,
    row_number() OVER () AS source_row,
    *
  FROM read_xlsx(
    'data/G_01_合同数据库-创新研发.xlsx',
    sheet = '收支合同台账-分项',
    range = 'A1:M9999',
    header = true,
    all_varchar = true
  )
  UNION ALL BY NAME
  SELECT
    'G_02_合同数据库-项管总表.xlsx' AS source_file,
    2 AS source_order,
    row_number() OVER () AS source_row,
    *
  FROM read_xlsx(
    'data/G_02_合同数据库-项管总表.xlsx',
    sheet = '收支合同台账-分项',
    range = 'A1:M9999',
    header = true,
    all_varchar = true
  )
)
SELECT
  source_file,
  source_order,
  source_row,
  normalize_identifier("合同编号") AS contract_id,
  COALESCE(normalize_text("分项合同内容"), '') AS subitem_content,
  normalize_text("是否权益") AS is_equity,
  normalize_text("分项合同额") AS subitem_contract_amount_raw,
  normalize_text("分项开累计价") AS subitem_valuation_amount_raw,
  normalize_text("分项开累回款") AS subitem_payment_amount_raw,
  normalize_text("分项责任领导") AS subitem_leader,
  normalize_text("委外合同名称") AS vendor_contract_name,
  normalize_identifier("委外合同编号") AS vendor_contract_id,
  normalize_text("委外单位名称") AS vendor_unit_name,
  normalize_text("委外合同额") AS vendor_contract_amount_raw,
  normalize_text("委外结算情况分类") AS vendor_settlement_class
FROM source_rows
WHERE normalize_identifier("合同编号") IS NOT NULL;

CREATE OR REPLACE TABLE stg.contract_mapping_raw AS
WITH source_rows AS (
  SELECT
    'G_02_合同数据库-项管总表.xlsx' AS source_file,
    row_number() OVER () AS source_row,
    *
  FROM read_xlsx(
    'data/G_02_合同数据库-项管总表.xlsx',
    sheet = '收支合同台账-分项',
    range = 'A1:M9999',
    header = true,
    all_varchar = true
  )
)
SELECT
  source_file,
  source_row,
  normalize_identifier("合同编号") AS contract_id,
  normalize_identifier("委外合同编号") AS vendor_contract_id,
  COALESCE(normalize_text("分项合同内容"), '') AS subitem_content
FROM source_rows
WHERE normalize_identifier("合同编号") IS NOT NULL
  AND normalize_identifier("委外合同编号") IS NOT NULL;

CREATE OR REPLACE TABLE stg.income_detail_raw AS
SELECT
  'D_01_收入明细台账.xlsx' AS source_file,
  'Sheet0' AS source_sheet,
  row_number() OVER () AS source_row,
  normalize_identifier("合同编号") AS contract_id,
  normalize_text("项目名称") AS project_name,
  normalize_text("收入计价金额") AS valuation_amount_raw,
  normalize_text("收入计价时间") AS valuation_date_raw
FROM read_xlsx(
  'data/D_01_收入明细台账.xlsx',
  sheet = 'Sheet0',
  header = true,
  all_varchar = true
);

CREATE OR REPLACE TABLE stg.payment_detail_raw AS
SELECT
  'D_02_回款明细台账.xlsx' AS source_file,
  'Sheet0' AS source_sheet,
  row_number() OVER () AS source_row,
  normalize_identifier("合同编号") AS contract_id,
  normalize_text("合同名称") AS contract_name,
  normalize_text("回款金额") AS payment_amount_raw,
  normalize_text("回款日期") AS payment_date_raw
FROM read_xlsx(
  'data/D_02_回款明细台账.xlsx',
  sheet = 'Sheet0',
  header = true,
  all_varchar = true
);

CREATE OR REPLACE TABLE stg.invoice_detail_raw AS
SELECT
  'D_03_开票台账.xlsx' AS source_file,
  'Sheet0' AS source_sheet,
  row_number() OVER () AS source_row,
  normalize_text("对方单位") AS counterparty_name,
  normalize_text("不含税金额") AS net_amount_raw,
  normalize_text("税额") AS tax_amount_raw,
  normalize_text("含税金额") AS gross_amount_raw,
  normalize_identifier("合同编号") AS contract_id,
  normalize_text("项目名称") AS project_name,
  normalize_text("开票日期") AS invoice_date_raw
FROM read_xlsx(
  'data/D_03_开票台账.xlsx',
  sheet = 'Sheet0',
  header = true,
  all_varchar = true
);

CREATE OR REPLACE TABLE stg.vendor_receipt_detail_raw AS
SELECT
  'D_04_收票明细台账.xlsx' AS source_file,
  'Sheet0' AS source_sheet,
  row_number() OVER () AS source_row,
  normalize_identifier("委外合同编号") AS vendor_contract_id,
  normalize_text("合同名称") AS contract_name,
  normalize_text("客商名称") AS vendor_name,
  normalize_text("本次收票金额") AS receipt_amount_raw,
  normalize_text("凭证日期") AS document_date_raw
FROM read_xlsx(
  'data/D_04_收票明细台账.xlsx',
  sheet = 'Sheet0',
  header = true,
  all_varchar = true
);

CREATE OR REPLACE TABLE stg.vendor_valuation_detail_raw AS
SELECT
  'D_05_外委计价明细台账.xlsx' AS source_file,
  'Sheet0' AS source_sheet,
  row_number() OVER () AS source_row,
  normalize_identifier("委外合同编号") AS vendor_contract_id,
  normalize_text("合同名称") AS contract_name,
  normalize_text("本次计价金额") AS valuation_amount_raw,
  normalize_text("会计科目") AS account_subject,
  normalize_text("凭证日期") AS document_date_raw
FROM read_xlsx(
  'data/D_05_外委计价明细台账.xlsx',
  sheet = 'Sheet0',
  header = true,
  all_varchar = true
);

CREATE OR REPLACE TABLE stg.vendor_payment_detail_raw AS
SELECT
  'D_06_外委付款明细台账.xlsx' AS source_file,
  'Sheet0' AS source_sheet,
  row_number() OVER () AS source_row,
  normalize_identifier("委外合同编号") AS vendor_contract_id,
  normalize_text("合同名称") AS contract_name,
  normalize_text("客商名称") AS vendor_name,
  normalize_text("外委付款金额") AS payment_amount_raw,
  normalize_text("外委付款日期") AS document_date_raw
FROM read_xlsx(
  'data/D_06_外委付款明细台账.xlsx',
  sheet = 'Sheet0',
  header = true,
  all_varchar = true
);
