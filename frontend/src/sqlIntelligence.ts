// CodeMirror glue for the SQL editor: semantic marks, diagnostics underlines,
// hover details and context-aware completion built on sqlAnalysis.ts.

import {
  snippetCompletion,
  startCompletion,
  type Completion,
  type CompletionContext,
  type CompletionResult,
  type CompletionSource,
} from "@codemirror/autocomplete";
import { EditorState, StateEffect, StateField, type Extension } from "@codemirror/state";
import { Decoration, EditorView, hoverTooltip, type DecorationSet } from "@codemirror/view";
import {
  analyzeText,
  buildCatalogIndex,
  cursorContext,
  findSources,
  resolveTable,
  tableTypeLabel,
  type AnalysisColumn,
  type AnalysisOptions,
  type CatalogIndex,
  type Issue,
  type Mark,
  type Source,
} from "./sqlAnalysis";
import {
  CLAUSE_KEYWORDS,
  DUCKDB_FUNCTIONS,
  DUCKDB_RESERVED,
  DUCKDB_TYPES,
  EXPRESSION_KEYWORDS,
  FUNCTION_KIND_LABEL,
  STATEMENT_STARTERS,
  findSQLFunction,
  isSQLKeyword,
  isSQLType,
  type SQLFunctionKind,
} from "./sqlCatalog";
import type {
  SQLCompletionCatalog,
  SQLCompletionFunction,
  SQLCompletionTable,
} from "./types";

const MAX_ANALYZED_CHARS = 100_000;

const baseAnalysisOptions: AnalysisOptions = {
  isKeyword: isSQLKeyword,
  isType: isSQLType,
  functionInfo: findSQLFunction,
};

const setCatalogEffect = StateEffect.define<SQLCompletionCatalog>();

interface CatalogState {
  tables: SQLCompletionTable[];
  functions: SQLCompletionFunction[];
  extensionKeywords: string[];
  index: CatalogIndex;
  functionInfo: Map<string, SQLCompletionFunction>;
}

function normalizedFunctionKind(kind: string): string {
  return kind.trim().toLowerCase().replaceAll("-", "_");
}

function isTableFunction(item: SQLCompletionFunction): boolean {
  const kind = normalizedFunctionKind(item.kind);
  return kind === "table" || kind === "table_function" || kind === "table_macro";
}

function mergeCompletionFunctions(
  dynamicFunctions: SQLCompletionFunction[],
): SQLCompletionFunction[] {
  const merged: SQLCompletionFunction[] = [];
  const seen = new Set<string>();
  for (const item of dynamicFunctions) {
    const name = item.name?.trim();
    if (!name || seen.has(name.toLowerCase())) continue;
    seen.add(name.toLowerCase());
    merged.push({ ...item, name });
  }
  for (const item of DUCKDB_FUNCTIONS) {
    if (seen.has(item.name.toLowerCase())) continue;
    seen.add(item.name.toLowerCase());
    merged.push(item);
  }
  return merged;
}

function extensionKeywords(keywords: string[]): string[] {
  const result: string[] = [];
  const seen = new Set<string>();
  for (const value of keywords) {
    const keyword = value.trim();
    const lower = keyword.toLowerCase();
    if (!keyword || seen.has(lower) || isSQLKeyword(keyword) || isSQLType(keyword)) {
      continue;
    }
    seen.add(lower);
    result.push(keyword);
  }
  return result;
}

function createCatalogState(catalog: SQLCompletionCatalog): CatalogState {
  const tables = catalog.tables ?? [];
  const functions = mergeCompletionFunctions(catalog.functions ?? []);
  return {
    tables,
    functions,
    extensionKeywords: extensionKeywords(catalog.keywords ?? []),
    index: buildCatalogIndex(tables),
    functionInfo: new Map(
      functions.map((item) => [item.name.toLowerCase(), item]),
    ),
  };
}

function analysisOptionsFor(state: CatalogState): AnalysisOptions {
  return {
    ...baseAnalysisOptions,
    functionInfo: (name) => state.functionInfo.get(name.toLowerCase()),
  };
}

const catalogField = StateField.define<CatalogState>({
  create: () => createCatalogState({ tables: [], functions: [], keywords: [] }),
  update(value, transaction) {
    for (const effect of transaction.effects) {
      if (effect.is(setCatalogEffect)) {
        return createCatalogState(effect.value);
      }
    }
    return value;
  },
});

interface AnalysisState {
  issues: Issue[];
  marks: Mark[];
  decorations: DecorationSet;
}

const EMPTY_ANALYSIS: AnalysisState = { issues: [], marks: [], decorations: Decoration.none };

const markClass: Record<Mark["kind"], string> = {
  table: "cm-sql-table",
  cte: "cm-sql-cte",
  column: "cm-sql-column",
  function: "cm-sql-function",
  alias: "cm-sql-alias",
};

function computeAnalysis(state: EditorState): AnalysisState {
  if (state.doc.length > MAX_ANALYZED_CHARS) return EMPTY_ANALYSIS;
  const catalog = state.field(catalogField);
  const { issues, marks } = analyzeText(
    state.doc.toString(),
    catalog.index,
    analysisOptionsFor(catalog),
  );
  const ranges = [
    ...marks.map((mark) => Decoration.mark({ class: markClass[mark.kind] }).range(mark.from, mark.to)),
    ...issues.map((issue) =>
      Decoration.mark({
        class: issue.severity === "error" ? "cm-sql-error" : "cm-sql-warning",
      }).range(issue.from, issue.to),
    ),
  ].filter((range) => range.to > range.from);
  return { issues, marks, decorations: Decoration.set(ranges, true) };
}

const analysisField = StateField.define<AnalysisState>({
  create: (state) => computeAnalysis(state),
  update(value, transaction) {
    const catalogChanged = transaction.effects.some((effect) => effect.is(setCatalogEffect));
    if (!transaction.docChanged && !catalogChanged) return value;
    // The catalog field is updated before this field within the same transaction.
    return computeAnalysis(transaction.state);
  },
  provide: (field) => EditorView.decorations.from(field, (value) => value.decorations),
});

export function setSqlCatalog(catalog: SQLCompletionCatalog) {
  return setCatalogEffect.of(catalog);
}

export function sqlIssueCount(state: EditorState): { errors: number; warnings: number } {
  const { issues } = state.field(analysisField);
  const errors = issues.filter((issue) => issue.severity === "error").length;
  return { errors, warnings: issues.length - errors };
}

// ---------------------------------------------------------------- hover

function replaceRange(view: EditorView, from: number, to: number, insert: string) {
  view.dispatch({ changes: { from, to, insert }, selection: { anchor: from + insert.length } });
  view.focus();
}

const hover = hoverTooltip(
  (view, pos) => {
    const { issues, marks } = view.state.field(analysisField);
    const issue = issues.find((item) => item.from <= pos && pos <= item.to);
    const mark = marks.find((item) => item.from <= pos && pos <= item.to);
    if (!issue && !mark) return null;
    const from = Math.min(issue?.from ?? Infinity, mark?.from ?? Infinity);
    const to = Math.max(issue?.to ?? 0, mark?.to ?? 0);
    return {
      pos: from,
      end: to,
      above: true,
      create() {
        const dom = document.createElement("div");
        dom.className = "cm-sql-tip";
        if (issue) {
          const message = document.createElement("div");
          message.className = `cm-sql-tip-issue ${issue.severity}`;
          message.textContent = issue.message;
          dom.append(message);
          if (issue.suggestions.length > 0) {
            const fix = document.createElement("div");
            fix.className = "cm-sql-tip-fixes";
            fix.append("你是不是想输入：");
            for (const suggestion of issue.suggestions) {
              const button = document.createElement("button");
              button.type = "button";
              button.textContent = suggestion;
              button.addEventListener("mousedown", (event) => {
                event.preventDefault();
                replaceRange(view, issue.from, issue.to, quoteIdentifier(suggestion));
              });
              fix.append(button);
            }
            dom.append(fix);
          }
        }
        if (mark) {
          const title = document.createElement("div");
          title.className = "cm-sql-tip-title";
          title.textContent = mark.title;
          dom.append(title);
          if (mark.detail) {
            const detail = document.createElement("div");
            detail.className = "cm-sql-tip-detail";
            detail.textContent = mark.detail;
            dom.append(detail);
          }
          if (mark.lines?.length) {
            const lines = document.createElement("div");
            lines.className = "cm-sql-tip-lines";
            lines.textContent = mark.lines.join("\n");
            dom.append(lines);
          }
        }
        return { dom };
      },
    };
  },
  { hideOnChange: true },
);

// ----------------------------------------------------------- completion

const PLAIN_IDENTIFIER = /^[A-Za-z_][A-Za-z0-9_$]*$/;

function quoteIdentifier(name: string, force = false): string {
  if (!force && PLAIN_IDENTIFIER.test(name) && !DUCKDB_RESERVED.has(name.toLowerCase())) return name;
  return `"${name.replace(/"/g, '""')}"`;
}

const sections = {
  column: { name: "字段", rank: 0 },
  alias: { name: "表别名", rank: 1 },
  table: { name: "表与视图", rank: 0 },
  schema: { name: "架构", rank: 2 },
  tableFunction: { name: "表函数", rank: 3 },
  fn: { name: "函数", rank: 2 },
  keyword: { name: "SQL 关键字", rank: 4 },
  type: { name: "数据类型", rank: 5 },
  snippet: { name: "代码片段", rank: 6 },
};

function columnList(columns: AnalysisColumn[], limit = 12): string {
  const shown = columns.slice(0, limit).map((column) => `${column.name}  ${column.type}`);
  if (columns.length > limit) shown.push(`… 共 ${columns.length} 个字段`);
  return shown.join("\n");
}

function tableInfo(table: SQLCompletionTable): string {
  return `${table.catalog}.${table.schema}.${table.name}\n${columnList(table.columns)}`;
}

function columnCompletion(column: AnalysisColumn, origin: string, label = column.name, boost = 10): Completion {
  return {
    label,
    apply: quoteIdentifier(column.name),
    type: "property",
    detail: column.type,
    info: `${origin}.${column.name}\n类型：${column.type}`,
    section: sections.column,
    boost,
  };
}

const FILE_COMPLETION_TRIGGERS = new Set([
  "analyze_sheet",
  "analyze_sheets",
  "attach",
  "copy",
  "from",
  "join",
  "read_csv",
  "read_csv_auto",
  "read_json",
  "read_json_auto",
  "read_ndjson",
  "read_ndjson_auto",
  "read_parquet",
  "read_sheet",
  "read_sheets",
  "scan_csv",
  "scan_json",
  "scan_parquet",
  "to",
]);

export interface SQLFileCompletionContext {
  from: number;
  prefix: string;
}

export function sqlFileCompletionContext(
  text: string,
  pos: number,
): SQLFileCompletionContext | null {
  if (pos < 0 || pos > text.length) return null;
  let inString = false;
  let stringStart = -1;
  for (let index = 0; index < pos; index++) {
    if (text[index] !== "'") continue;
    if (inString && text[index + 1] === "'" && index + 1 < pos) {
      index++;
      continue;
    }
    if (inString) {
      inString = false;
      stringStart = -1;
    } else {
      inString = true;
      stringStart = index;
    }
  }
  if (!inString || stringStart < 0) return null;

  const prefix = text.slice(stringStart + 1, pos);
  if (prefix.includes("\n") || prefix.includes("\r")) return null;
  const before = text.slice(Math.max(0, stringStart - 80), stringStart).trimEnd();
  const trigger = before.match(/([A-Za-z_][A-Za-z0-9_]*)\s*\(?\s*$/)?.[1]?.toLowerCase();
  const pathLike = prefix.includes("/") || prefix.startsWith(".");
  if ((!trigger || !FILE_COMPLETION_TRIGGERS.has(trigger)) && !pathLike) {
    return null;
  }
  return { from: stringStart + 1, prefix };
}

function tableCompletion(table: SQLCompletionTable, defaultCatalog: string, forceQuote: boolean): Completion {
  const parts =
    table.catalog !== defaultCatalog
      ? [table.catalog, table.schema, table.name]
      : table.schema !== "main"
        ? [table.schema, table.name]
        : [table.name];
  const insert = parts.map((part) => quoteIdentifier(part, forceQuote)).join(".");
  return {
    label: forceQuote ? insert : parts.join("."),
    apply: insert,
    type: "class",
    detail: tableTypeLabel(table.type),
    info: tableInfo(table),
    section: sections.table,
    boost: parts.length === 1 ? 12 : 4,
  };
}

const DYNAMIC_FUNCTION_KIND_LABEL: Record<string, string> = {
  scalar: "标量函数",
  scalar_function: "标量函数",
  scalar_macro: "标量宏",
  table_macro: "表宏",
  macro: "宏",
  aggregate: "聚合",
  table: "表函数",
  table_function: "表函数",
};

function functionKindLabel(kind: string): string {
  const normalized = normalizedFunctionKind(kind);
  if (normalized in FUNCTION_KIND_LABEL) {
    return FUNCTION_KIND_LABEL[normalized as SQLFunctionKind];
  }
  return DYNAMIC_FUNCTION_KIND_LABEL[normalized] ?? kind ?? "函数";
}

function functionCompletion(item: SQLCompletionFunction): Completion {
  return snippetCompletion(`${item.name}(\${})`, {
    label: item.name,
    type: "function",
    detail: functionKindLabel(item.kind),
    info: `${item.signature}\n${item.description}`,
    section: isTableFunction(item) ? sections.tableFunction : sections.fn,
  });
}

function keywordCompletions(list: string[], boost = 0): Completion[] {
  return list.map((label) => ({ label, type: "keyword", section: sections.keyword, boost }));
}

function extensionKeywordCompletions(keywords: string[], boost = -10): Completion[] {
  return keywords.map((label) => ({
    label,
    type: "keyword",
    section: sections.keyword,
    boost,
  }));
}

const snippet = (label: string, template: string, detail: string, boost = 0) =>
  snippetCompletion(template, { label, detail, type: "text", section: sections.snippet, boost });

const statementSnippets: Completion[] = [
  snippet("select-from", "SELECT ${1:*}\nFROM ${2:table}\nLIMIT ${3:100};", "查询模板", 8),
  snippet("with-cte", "WITH ${1:summary} AS (\n  SELECT ${2:*}\n  FROM ${3:table}\n)\nSELECT *\nFROM ${1:summary};", "CTE 模板", 6),
  snippet("left-join", "SELECT ${1:a.*}\nFROM ${2:left_table} AS a\nLEFT JOIN ${3:right_table} AS b\n  ON ${4:a.id = b.id};", "连接模板", 5),
  snippet("group-by-all", "SELECT ${1:dimension}, count(*) AS ${2:cnt}\nFROM ${3:table}\nGROUP BY ALL\nORDER BY ${2:cnt} DESC;", "分组统计（GROUP BY ALL）", 5),
  snippet("qualify-row_number", "SELECT *\nFROM ${1:table}\nQUALIFY row_number() OVER (PARTITION BY ${2:key} ORDER BY ${3:ts} DESC) = 1;", "每组取最新一条", 5),
  snippet("create-table-as", "CREATE OR REPLACE TABLE ${1:new_table} AS\nSELECT ${2:*}\nFROM ${3:table};", "建表（CTAS）", 3),
  snippet("insert-values", "INSERT INTO ${1:table} (${2:col1, col2})\nVALUES (${3:1, 'a'});", "插入数据", 3),
  snippet("update-set", "UPDATE ${1:table}\nSET ${2:col} = ${3:value}\nWHERE ${4:condition};", "更新数据", 3),
  snippet("delete-from", "DELETE FROM ${1:table}\nWHERE ${2:condition};", "删除数据", 3),
  snippet("read_csv", "SELECT *\nFROM read_csv('${1:file.csv}')\nLIMIT ${2:100};", "读取 CSV", 4),
  snippet("read_parquet", "SELECT *\nFROM read_parquet('${1:file.parquet}')\nLIMIT ${2:100};", "读取 Parquet", 4),
  snippet("copy-to", "COPY (${1:SELECT * FROM table}) TO '${2:out.csv}' (HEADER, DELIMITER ',');", "导出文件", 3),
  snippet("pivot", "PIVOT ${1:table}\nON ${2:category}\nUSING ${3:sum(amount)}\nGROUP BY ${4:key};", "透视表", 3),
  snippet("summarize", "SUMMARIZE ${1:table};", "字段统计概览", 2),
  snippet("unnest", "SELECT unnest(${1:list_col}) AS ${2:item}\nFROM ${3:table};", "展开列表", 2),
];

const expressionSnippets: Completion[] = [
  snippet("case-when", "CASE\n  WHEN ${1:condition} THEN ${2:value}\n  ELSE ${3:value}\nEND", "条件表达式", 4),
  snippet("window-over", "${1:sum}(${2:col}) OVER (PARTITION BY ${3:key} ORDER BY ${4:ts})", "窗口函数", 3),
  snippet("filter-agg", "${1:count}(*) FILTER (WHERE ${2:condition})", "条件聚合", 2),
];

const nextWordHints: Record<string, string[]> = {
  group: ["BY", "BY ALL"],
  order: ["BY", "BY ALL"],
  partition: ["BY"],
  union: ["ALL", "BY NAME"],
  left: ["JOIN", "OUTER JOIN"],
  right: ["JOIN", "OUTER JOIN"],
  full: ["JOIN", "OUTER JOIN"],
  inner: ["JOIN"],
  cross: ["JOIN"],
  natural: ["JOIN", "LEFT JOIN", "INNER JOIN"],
  asof: ["JOIN", "LEFT JOIN"],
  positional: ["JOIN"],
  semi: ["JOIN"],
  anti: ["JOIN"],
  create: ["TABLE", "OR REPLACE TABLE", "VIEW", "OR REPLACE VIEW", "TEMP TABLE", "SCHEMA", "SEQUENCE", "MACRO", "INDEX"],
  drop: ["TABLE", "TABLE IF EXISTS", "VIEW", "VIEW IF EXISTS", "SCHEMA"],
  alter: ["TABLE"],
  insert: ["INTO", "OR REPLACE INTO", "OR IGNORE INTO"],
  delete: ["FROM"],
  show: ["TABLES", "ALL TABLES", "DATABASES"],
  explain: ["ANALYZE"],
};

function defaultCatalog(tables: SQLCompletionTable[]): string {
  const counts = new Map<string, number>();
  for (const table of tables) counts.set(table.catalog, (counts.get(table.catalog) ?? 0) + 1);
  let best = "";
  let bestCount = 0;
  for (const [catalog, count] of counts) {
    if (count > bestCount) [best, bestCount] = [catalog, count];
  }
  return best;
}

function memberOptions(qualifier: string[], sources: Source[], ctx: ReturnType<typeof cursorContext>, state: CatalogState): Completion[] {
  const matched = findSources(sources, qualifier).filter((source) => source.columns);
  if (matched.length > 0) {
    const seen = new Set<string>();
    const options: Completion[] = [];
    for (const source of matched) {
      for (const column of source.columns ?? []) {
        if (seen.has(column.name)) continue;
        seen.add(column.name);
        options.push(columnCompletion(column, source.label));
      }
    }
    return options;
  }
  const cte = ctx.ctes.find((item) => item.name.toLowerCase() === qualifier[0]?.toLowerCase());
  if (cte && qualifier.length === 1) return cte.columns.map((column) => columnCompletion(column, cte.name));

  const lower = qualifier.map((part) => part.toLowerCase());
  const { tables, index } = state;
  const forceQuote = ctx.partial.startsWith('"');
  const options: Completion[] = [];
  if (lower.length === 1 && index.catalogs.has(lower[0]) && !index.schemas.has(lower[0])) {
    for (const schema of new Set(tables.filter((table) => table.catalog.toLowerCase() === lower[0]).map((table) => table.schema))) {
      options.push({ label: schema, apply: quoteIdentifier(schema, forceQuote), type: "namespace", detail: "架构", section: sections.schema });
    }
  }
  if (lower.length === 1 && index.schemas.has(lower[0])) {
    for (const table of tables.filter((item) => item.schema.toLowerCase() === lower[0])) {
      options.push({
        label: table.name,
        apply: quoteIdentifier(table.name, forceQuote),
        type: "class",
        detail: tableTypeLabel(table.type),
        info: tableInfo(table),
        section: sections.table,
      });
    }
  }
  if (lower.length === 2) {
    for (const table of tables.filter(
      (item) => item.catalog.toLowerCase() === lower[0] && item.schema.toLowerCase() === lower[1],
    )) {
      options.push({
        label: table.name,
        apply: quoteIdentifier(table.name, forceQuote),
        type: "class",
        detail: tableTypeLabel(table.type),
        info: tableInfo(table),
        section: sections.table,
      });
    }
  }
  if (options.length > 0) return options;
  const table = resolveTable(index, qualifier);
  if (table) return table.columns.map((column) => columnCompletion(column, table.name));
  return [];
}

function tableOptions(ctx: ReturnType<typeof cursorContext>, state: CatalogState): Completion[] {
  const forceQuote = ctx.partial.startsWith('"');
  const catalog = defaultCatalog(state.tables);
  const options: Completion[] = state.tables.map((table) => tableCompletion(table, catalog, forceQuote));
  for (const cte of ctx.ctes) {
    options.push({
      label: cte.name,
      apply: quoteIdentifier(cte.name, forceQuote),
      type: "interface",
      detail: "CTE",
      info: columnList(cte.columns),
      section: sections.table,
      boost: 14,
    });
  }
  for (const schema of new Set(state.tables.filter((table) => table.schema !== "main").map((table) => table.schema))) {
    options.push({ label: schema, apply: `${quoteIdentifier(schema, forceQuote)}.`, type: "namespace", detail: "架构", section: sections.schema });
  }
  if (ctx.prevWord !== "into" && ctx.prevWord !== "update") {
    options.push(...state.functions.filter(isTableFunction).map(functionCompletion));
  }
  return options;
}

function aliasCompletion(name: string, source: Source): Completion {
  return {
    label: name,
    type: "namespace",
    detail: source.kind === "subquery" ? "子查询" : source.kind === "cte" ? "CTE" : "别名",
    info: source.columns ? `${source.label}\n${columnList(source.columns)}` : source.label,
    section: sections.alias,
    boost: 6,
    apply: (view, _completion, from, to) => {
      const text = `${quoteIdentifier(name)}.`;
      view.dispatch({ changes: { from, to, insert: text }, selection: { anchor: from + text.length } });
      startCompletion(view);
    },
  };
}

function expressionOptions(
  ctx: ReturnType<typeof cursorContext>,
  state: CatalogState,
): Completion[] {
  const options: Completion[] = [];
  const owners = new Map<string, number>();
  for (const source of ctx.sources) {
    for (const column of source.columns ?? []) {
      const key = column.name.toLowerCase();
      owners.set(key, (owners.get(key) ?? 0) + 1);
    }
  }
  const multiple = ctx.sources.length > 1;
  const seenAliases = new Set<string>();
  for (const source of ctx.sources) {
    const qualifier = source.alias ?? source.label;
    for (const column of source.columns ?? []) {
      const ambiguous = (owners.get(column.name.toLowerCase()) ?? 0) > 1;
      if (ambiguous) {
        const prefix = quoteIdentifier(qualifier);
        options.push({
          ...columnCompletion(column, source.label, `${qualifier}.${column.name}`, 8),
          apply: `${prefix}.${quoteIdentifier(column.name)}`,
        });
      } else {
        options.push(columnCompletion(column, source.label));
      }
    }
    if ((multiple || source.alias) && !seenAliases.has(qualifier.toLowerCase())) {
      seenAliases.add(qualifier.toLowerCase());
      options.push(aliasCompletion(qualifier, source));
    }
  }
  options.push(...state.functions.filter((item) => !isTableFunction(item)).map(functionCompletion));
  options.push(...expressionSnippets);
  options.push(...keywordCompletions(EXPRESSION_KEYWORDS, -5));
  options.push(...extensionKeywordCompletions(state.extensionKeywords, -10));
  options.push(
    ...DUCKDB_TYPES.map((name) => ({ label: name.toUpperCase(), type: "type", section: sections.type, boost: -8 })),
  );
  return options;
}

function buildOptions(ctx: ReturnType<typeof cursorContext>, state: CatalogState): Completion[] {
  const hint = nextWordHints[ctx.prevWord];
  if (hint && ctx.kind !== "member" && ctx.kind !== "table") {
    return keywordCompletions(hint, 30);
  }
  switch (ctx.kind) {
    case "member":
      return memberOptions(ctx.qualifier, ctx.sources, ctx, state);
    case "table":
      return tableOptions(ctx, state);
    case "insertColumns":
      return (ctx.insertTarget?.columns ?? []).map((column) => columnCompletion(column, ctx.insertTarget!.name));
    case "clause":
      return [
        ...keywordCompletions(CLAUSE_KEYWORDS, 5),
        ...extensionKeywordCompletions(state.extensionKeywords, -5),
      ];
    case "statement":
      return [
        ...keywordCompletions(STATEMENT_STARTERS, 5),
        ...extensionKeywordCompletions(state.extensionKeywords, -5),
        ...statementSnippets,
      ];
    case "expression":
      return expressionOptions(ctx, state);
    default:
      return [];
  }
}

const sqlCompletionSource: CompletionSource = (context: CompletionContext): CompletionResult | null => {
  const state = context.state.field(catalogField);
  const text = context.state.doc.toString();
  if (text.length > MAX_ANALYZED_CHARS) return null;
  const ctx = cursorContext(
    text,
    context.pos,
    state.index,
    analysisOptionsFor(state),
  );
  if (ctx.kind === "none") return null;
  const implicitOk = ctx.kind === "member" || ctx.kind === "table" || ctx.kind === "insertColumns" || ctx.kind === "clause" || ctx.prevWord in nextWordHints;
  if (!context.explicit && ctx.partial === "" && !implicitOk) return null;
  let options = buildOptions(ctx, state);
  if (options.length === 0) return null;
  if (ctx.partial.startsWith('"')) {
    // Typed text includes the opening quote, so match against the quoted form.
    options = options.map((option) => {
      if (typeof option.apply !== "string") return option;
      const forced = option.apply
        .split(".")
        .map((part) => (part ? quoteIdentifier(part.replace(/^"|"$/g, "").replace(/""/g, '"'), true) : ""))
        .join(".");
      return { ...option, label: forced, apply: forced };
    });
  }
  const closing = ctx.partial.startsWith('"') && context.state.sliceDoc(context.pos, context.pos + 1) === '"';
  return {
    from: ctx.partialFrom,
    to: closing ? context.pos + 1 : undefined,
    options,
    filter: true,
  };
};

export function sqlIntelligence(): Extension {
  return [catalogField, analysisField, hover];
}

export { sqlCompletionSource };
