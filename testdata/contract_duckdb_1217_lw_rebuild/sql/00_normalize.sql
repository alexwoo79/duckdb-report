INSTALL excel;
LOAD excel;

CREATE OR REPLACE TEMP MACRO normalize_identifier(value) AS
  NULLIF(
    regexp_replace(
      COALESCE(CAST(value AS VARCHAR), ''),
      '[' || chr(9) || chr(10) || chr(11) || chr(12) || chr(13)
          || chr(32) || chr(160) || chr(12288) || ']+',
      '',
      'g'
    ),
    ''
  );

CREATE OR REPLACE TEMP MACRO normalize_text(value) AS
  NULLIF(
    trim(
      regexp_replace(
        COALESCE(CAST(value AS VARCHAR), ''),
        '[' || chr(9) || chr(10) || chr(11) || chr(12) || chr(13)
            || chr(32) || chr(160) || chr(12288) || ']+',
        ' ',
        'g'
      ),
      ' '
    ),
    ''
  );

CREATE OR REPLACE TEMP MACRO parse_excel_date(value) AS
  COALESCE(
    CASE
      WHEN TRY_CAST(normalize_text(value) AS DOUBLE) IS NULL THEN NULL
      ELSE DATE '1899-12-30'
        + CAST(TRY_CAST(normalize_text(value) AS DOUBLE) AS INTEGER)
    END,
    TRY_CAST(
      TRY_STRPTIME(normalize_text(value), '%Y年%m月%d日')
      AS DATE
    ),
    TRY_CAST(normalize_text(value) AS DATE)
  );

CREATE OR REPLACE TEMP MACRO parse_decimal(value) AS
  TRY_CAST(normalize_text(value) AS DECIMAL(18, 2));

CREATE OR REPLACE TEMP MACRO is_ascii_code(value) AS
  regexp_matches(COALESCE(value, ''), '^[A-Za-z0-9._-]+$')
  AND regexp_matches(COALESCE(value, ''), '[A-Za-z]')
  AND regexp_matches(COALESCE(value, ''), '[0-9]');

CREATE OR REPLACE TEMP MACRO source_fact_id(source_file, source_sheet, source_row) AS
  md5(
    COALESCE(source_file, '')
    || '|' || COALESCE(source_sheet, '')
    || '|' || CAST(source_row AS VARCHAR)
  );
