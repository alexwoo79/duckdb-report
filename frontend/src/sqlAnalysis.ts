// Dependency-free SQL analysis for the editor: a forgiving tokenizer, scope
// resolution (FROM/JOIN sources, aliases, CTEs, sub-queries), name checking and
// cursor-context detection used by completion, highlighting and hover.

import type { ColumnRef, SQLCompletionTable } from "./types";

export type AnalysisColumn = Pick<ColumnRef, "name" | "type"> &
  Partial<Pick<ColumnRef, "nullable" | "defaultValue">>;

export type TokenKind = "word" | "quoted" | "string" | "number" | "comment" | "punct";

export interface Token {
  kind: TokenKind;
  text: string;
  from: number;
  to: number;
}

export interface AnalysisOptions {
  isKeyword(word: string): boolean;
  isType(word: string): boolean;
  functionInfo(name: string): { signature: string; description: string } | undefined;
}

export interface CatalogIndex {
  tables: SQLCompletionTable[];
  byName: Map<string, SQLCompletionTable[]>;
  schemas: Set<string>;
  catalogs: Set<string>;
}

export type SourceKind = "table" | "cte" | "subquery" | "function" | "file";

export interface Source {
  kind: SourceKind;
  parts: string[];
  alias: string | null;
  label: string;
  columns: AnalysisColumn[] | null;
  table: SQLCompletionTable | null;
  resolved: boolean;
}

export interface Cte {
  name: string;
  columns: AnalysisColumn[];
}

export interface Mark {
  from: number;
  to: number;
  kind: "table" | "cte" | "column" | "function" | "alias";
  title: string;
  detail?: string;
  lines?: string[];
}

export interface Issue {
  from: number;
  to: number;
  severity: "error" | "warning";
  message: string;
  suggestions: string[];
}

export interface BodyInfo {
  from: number;
  to: number;
  sources: Source[];
  ctes: Cte[];
  outer: BodyInfo | null;
}

export interface Analysis {
  issues: Issue[];
  marks: Mark[];
  bodies: BodyInfo[];
}

export type ContextKind =
  | "none"
  | "statement"
  | "table"
  | "expression"
  | "clause"
  | "member"
  | "insertColumns";

export interface CursorContext {
  kind: ContextKind;
  partialFrom: number;
  partial: string;
  qualifier: string[];
  clause: string;
  prevWord: string;
  sources: Source[];
  ctes: Cte[];
  insertTarget: SQLCompletionTable | null;
}

const WORD_START = /[\p{L}_]/u;
const WORD_PART = /[\p{L}\p{N}_$]/u;
const DIGIT = /[0-9]/;

export function tokenize(text: string): Token[] {
  const tokens: Token[] = [];
  const length = text.length;
  let i = 0;
  const push = (kind: TokenKind, from: number, to: number) => {
    tokens.push({ kind, text: text.slice(from, to), from, to });
  };
  while (i < length) {
    const ch = text[i];
    if (ch === " " || ch === "\t" || ch === "\n" || ch === "\r" || /\s/.test(ch)) {
      i++;
      continue;
    }
    const start = i;
    if (ch === "-" && text[i + 1] === "-") {
      while (i < length && text[i] !== "\n") i++;
      push("comment", start, i);
    } else if (ch === "/" && text[i + 1] === "*") {
      i += 2;
      let depth = 1;
      while (i < length && depth > 0) {
        if (text[i] === "*" && text[i + 1] === "/") {
          depth--;
          i += 2;
        } else if (text[i] === "/" && text[i + 1] === "*") {
          depth++;
          i += 2;
        } else {
          i++;
        }
      }
      push("comment", start, i);
    } else if (ch === "'") {
      i++;
      while (i < length) {
        if (text[i] === "'") {
          if (text[i + 1] === "'") {
            i += 2;
            continue;
          }
          i++;
          break;
        }
        i++;
      }
      push("string", start, i);
    } else if (ch === '"') {
      i++;
      while (i < length && text[i] !== "\n") {
        if (text[i] === '"') {
          if (text[i + 1] === '"') {
            i += 2;
            continue;
          }
          i++;
          break;
        }
        i++;
      }
      push("quoted", start, i);
    } else if (DIGIT.test(ch)) {
      while (i < length && DIGIT.test(text[i])) i++;
      if (text[i] === "." && DIGIT.test(text[i + 1] ?? "")) {
        i++;
        while (i < length && DIGIT.test(text[i])) i++;
      }
      if ((text[i] === "e" || text[i] === "E") && /[0-9+-]/.test(text[i + 1] ?? "")) {
        i += 2;
        while (i < length && DIGIT.test(text[i])) i++;
      }
      push("number", start, i);
    } else if (WORD_START.test(ch)) {
      i++;
      while (i < length && WORD_PART.test(text[i])) i++;
      push("word", start, i);
    } else {
      i++;
      push("punct", start, i);
    }
  }
  return tokens;
}

export function isQuotedClosed(token: Token): boolean {
  return token.kind === "quoted" && token.text.length > 1 && token.text.endsWith('"');
}

export function identValue(token: Token): string {
  if (token.kind !== "quoted") return token.text;
  const inner = isQuotedClosed(token) ? token.text.slice(1, -1) : token.text.slice(1);
  return inner.replace(/""/g, '"');
}

const isIdent = (token: Token | undefined): token is Token =>
  !!token && (token.kind === "word" || token.kind === "quoted");
const isPunct = (token: Token | undefined, value: string) =>
  !!token && token.kind === "punct" && token.text === value;
const lw = (token: Token | undefined) =>
  token && token.kind === "word" ? token.text.toLowerCase() : "";

export function buildCatalogIndex(tables: SQLCompletionTable[]): CatalogIndex {
  const byName = new Map<string, SQLCompletionTable[]>();
  const schemas = new Set<string>();
  const catalogs = new Set<string>();
  for (const table of tables) {
    const key = table.name.toLowerCase();
    const list = byName.get(key);
    if (list) list.push(table);
    else byName.set(key, [table]);
    schemas.add(table.schema.toLowerCase());
    catalogs.add(table.catalog.toLowerCase());
  }
  return { tables, byName, schemas, catalogs };
}

export function resolveTable(index: CatalogIndex, parts: string[]): SQLCompletionTable | null {
  if (parts.length === 0) return null;
  const lower = parts.map((part) => part.toLowerCase());
  const candidates = index.byName.get(lower[lower.length - 1]) ?? [];
  if (candidates.length === 0) return null;
  let matches = candidates;
  if (lower.length >= 2) {
    matches = candidates.filter((table) => table.schema.toLowerCase() === lower[lower.length - 2]);
    if (matches.length === 0 && lower.length === 2) {
      matches = candidates.filter((table) => table.catalog.toLowerCase() === lower[0]);
    }
  }
  if (lower.length >= 3) {
    matches = matches.filter((table) => table.catalog.toLowerCase() === lower[lower.length - 3]);
  }
  return matches.find((table) => table.schema === "main") ?? matches[0] ?? null;
}

export function tableTypeLabel(type: string | undefined): string {
  const value = (type ?? "").toUpperCase();
  if (value.includes("VIEW")) return "视图";
  if (value.includes("TEMP")) return "临时表";
  return "表";
}

export function levenshtein(a: string, b: string, limit: number): number {
  if (Math.abs(a.length - b.length) > limit) return limit + 1;
  let previous = Array.from({ length: b.length + 1 }, (_, index) => index);
  for (let i = 1; i <= a.length; i++) {
    const current = [i];
    let rowMin = i;
    for (let j = 1; j <= b.length; j++) {
      const cost = a[i - 1] === b[j - 1] ? 0 : 1;
      const value = Math.min(previous[j] + 1, current[j - 1] + 1, previous[j - 1] + cost);
      current.push(value);
      if (value < rowMin) rowMin = value;
    }
    if (rowMin > limit) return limit + 1;
    previous = current;
  }
  return previous[b.length];
}

export function nearestNames(name: string, candidates: string[], maxResults = 3): string[] {
  const lower = name.toLowerCase();
  const limit = lower.length <= 4 ? 1 : 2;
  const scored: { name: string; distance: number }[] = [];
  const seen = new Set<string>();
  for (const candidate of candidates) {
    const key = candidate.toLowerCase();
    if (seen.has(key) || key === lower) continue;
    seen.add(key);
    const distance = levenshtein(lower, key, limit);
    if (distance <= limit) scored.push({ name: candidate, distance });
  }
  return scored
    .sort((a, b) => a.distance - b.distance || a.name.localeCompare(b.name))
    .slice(0, maxResults)
    .map((item) => item.name);
}

const SOURCE_TRIGGERS = new Set(["from", "join", "into", "update", "describe", "summarize"]);
const FROM_FUNCTIONS = new Set(["extract", "substring", "trim", "overlay", "position"]);
const NOT_A_NAME = new Set([
  "select",
  "with",
  "values",
  "set",
  "where",
  "group",
  "order",
  "limit",
  "on",
  "using",
  "as",
  "table",
  "view",
  "default",
]);
const ALIAS_STOP = new Set([
  "where",
  "group",
  "order",
  "having",
  "limit",
  "offset",
  "union",
  "intersect",
  "except",
  "qualify",
  "window",
  "on",
  "using",
  "join",
  "left",
  "right",
  "full",
  "inner",
  "outer",
  "cross",
  "natural",
  "lateral",
  "positional",
  "asof",
  "anti",
  "semi",
  "sample",
  "tablesample",
  "returning",
  "set",
  "values",
  "select",
  "from",
  "into",
  "when",
  "then",
  "else",
  "end",
  "fetch",
  "for",
  "with",
  "pivot",
  "unpivot",
  "default",
  "to",
  "do",
  "and",
  "or",
]);
const DDL_NAME_PREV = new Set([
  "table",
  "view",
  "index",
  "sequence",
  "schema",
  "database",
  "macro",
  "exists",
  "type",
]);
const CLAUSES = new Set([
  "select",
  "from",
  "join",
  "where",
  "group",
  "order",
  "having",
  "qualify",
  "on",
  "using",
  "set",
  "limit",
  "offset",
  "window",
  "values",
  "returning",
  "into",
  "update",
  "with",
  "union",
  "intersect",
  "except",
]);

function matchingParen(tokens: Token[], open: number): number {
  let depth = 0;
  for (let i = open; i < tokens.length; i++) {
    if (isPunct(tokens[i], "(")) depth++;
    else if (isPunct(tokens[i], ")")) {
      depth--;
      if (depth === 0) return i;
    }
  }
  return tokens.length;
}

function startsSubquery(tokens: Token[], open: number): boolean {
  const next = lw(tokens[open + 1]);
  return next === "select" || next === "with" || next === "from" || next === "values";
}

interface RawSource {
  kind: SourceKind;
  parts: string[];
  nameTokens: Token[];
  alias: Token | null;
  aliasColumns: string[] | null;
  inner: [number, number] | null;
  next: number;
}

interface Context {
  index: CatalogIndex;
  options: AnalysisOptions;
  issues: Issue[];
  marks: Mark[];
  bodies: BodyInfo[];
  localTables: Set<string>;
  localCatalogs: Set<string>;
  depth: number;
}

function identsIn(tokens: Token[], from: number, to: number): string[] {
  const names: string[] = [];
  for (let i = from; i < to; i++) {
    if (isIdent(tokens[i])) names.push(identValue(tokens[i]));
  }
  return names;
}

function parseSource(tokens: Token[], start: number, asTable = false): RawSource | null {
  let i = start;
  if (lw(tokens[i]) === "lateral") i++;
  const first = tokens[i];
  if (!first) return null;
  const raw: RawSource = {
    kind: "table",
    parts: [],
    nameTokens: [],
    alias: null,
    aliasColumns: null,
    inner: null,
    next: i,
  };
  if (isPunct(first, "(")) {
    const close = matchingParen(tokens, i);
    raw.kind = "subquery";
    raw.inner = [i + 1, close];
    raw.next = close + 1;
  } else if (first.kind === "string") {
    raw.kind = "file";
    raw.parts = [first.text.slice(1, -1)];
    raw.next = i + 1;
  } else if (isIdent(first) && !NOT_A_NAME.has(lw(first))) {
    raw.parts.push(identValue(first));
    raw.nameTokens.push(first);
    let k = i + 1;
    while (isPunct(tokens[k], ".") && isIdent(tokens[k + 1])) {
      raw.parts.push(identValue(tokens[k + 1]));
      raw.nameTokens.push(tokens[k + 1]);
      k += 2;
    }
    if (!asTable && isPunct(tokens[k], "(")) {
      raw.kind = "function";
      k = matchingParen(tokens, k) + 1;
    }
    raw.next = k;
  } else {
    return null;
  }

  let k = raw.next;
  if (lw(tokens[k]) === "as") {
    k++;
    if (isIdent(tokens[k])) raw.alias = tokens[k++];
  } else if (
    (tokens[k]?.kind === "word" && !ALIAS_STOP.has(lw(tokens[k]))) ||
    tokens[k]?.kind === "quoted"
  ) {
    raw.alias = tokens[k++];
  }
  if (raw.alias && isPunct(tokens[k], "(")) {
    const close = matchingParen(tokens, k);
    raw.aliasColumns = identsIn(tokens, k + 1, close);
    k = close + 1;
  }
  raw.next = k;
  return raw;
}

function localDefinitions(tokens: Token[]): { tables: Set<string>; catalogs: Set<string> } {
  const tables = new Set<string>();
  const catalogs = new Set<string>();
  for (let i = 0; i < tokens.length; i++) {
    const word = lw(tokens[i]);
    if (word === "create") {
      let k = i + 1;
      while (["or", "replace", "temp", "temporary", "unlogged", "global", "local"].includes(lw(tokens[k]))) k++;
      const kind = lw(tokens[k]);
      if (kind !== "table" && kind !== "view") continue;
      k++;
      if (lw(tokens[k]) === "if" && lw(tokens[k + 1]) === "not" && lw(tokens[k + 2]) === "exists") k += 3;
      let last: Token | undefined;
      while (isIdent(tokens[k])) {
        last = tokens[k];
        k++;
        if (isPunct(tokens[k], ".")) k++;
        else break;
      }
      if (last) tables.add(identValue(last).toLowerCase());
    } else if (word === "attach") {
      for (let k = i + 1; k < tokens.length && !isPunct(tokens[k], ";"); k++) {
        if (lw(tokens[k]) === "as" && isIdent(tokens[k + 1])) {
          catalogs.add(identValue(tokens[k + 1]).toLowerCase());
          break;
        }
      }
    }
  }
  return { tables, catalogs };
}

function tableLines(table: SQLCompletionTable): string[] {
  const lines = table.columns.slice(0, 30).map((column) => `${column.name}  ${column.type}`);
  if (table.columns.length > 30) lines.push(`…另有 ${table.columns.length - 30} 列`);
  return lines;
}

function tablePath(table: SQLCompletionTable): string {
  return [table.catalog, table.schema, table.name].filter(Boolean).join(".");
}

function findColumn(columns: AnalysisColumn[] | null, name: string): AnalysisColumn | undefined {
  if (!columns) return undefined;
  const lower = name.toLowerCase();
  return columns.find((column) => column.name.toLowerCase() === lower);
}

function sourceMatches(source: Source, qualifier: string[]): boolean {
  const lower = qualifier.map((part) => part.toLowerCase());
  if (source.alias) {
    return lower.length === 1 && lower[0] === source.alias.toLowerCase();
  }
  const parts = source.parts.map((part) => part.toLowerCase());
  if (lower.length > parts.length) return false;
  const tail = parts.slice(parts.length - lower.length);
  return tail.every((part, index) => part === lower[index]);
}

export function findSources(sources: Source[], qualifier: string[]): Source[] {
  return sources.filter((source) => sourceMatches(source, qualifier));
}

function chainSources(body: BodyInfo): Source[] {
  const result: Source[] = [];
  for (let current: BodyInfo | null = body; current; current = current.outer) {
    result.push(...current.sources);
  }
  return result;
}

function resolveRaw(raw: RawSource, body: BodyInfo, context: Context): Source {
  const alias = raw.alias ? identValue(raw.alias) : null;
  const source: Source = {
    kind: raw.kind,
    parts: raw.parts,
    alias,
    label: alias ?? raw.parts[raw.parts.length - 1] ?? "子查询",
    columns: null,
    table: null,
    resolved: true,
  };

  if (raw.kind === "table") {
    const cte =
      raw.parts.length === 1
        ? body.ctes.find((item) => item.name.toLowerCase() === raw.parts[0].toLowerCase())
        : undefined;
    if (cte) {
      source.kind = "cte";
      source.columns = cte.columns;
    } else {
      const table = resolveTable(context.index, raw.parts);
      if (table) {
        source.table = table;
        source.columns = table.columns;
      } else if (context.localTables.has(raw.parts[raw.parts.length - 1].toLowerCase())) {
        source.columns = null;
      } else {
        source.resolved = false;
      }
    }
  } else if (raw.kind === "subquery" && raw.inner) {
    source.columns = [];
  }

  if (raw.aliasColumns && raw.aliasColumns.length > 0) {
    const base = source.columns;
    source.columns = raw.aliasColumns.map((name, index) => ({
      name,
      type: base?.[index]?.type ?? "",
    }));
  }
  return source;
}

function addSourceMarksAndIssues(raw: RawSource, source: Source, context: Context) {
  const index = context.index;
  if (raw.nameTokens.length > 0 && raw.kind !== "function") {
    const nameToken = raw.nameTokens[raw.nameTokens.length - 1];
    const from = raw.nameTokens[0].from;
    const to = nameToken.to;
    const display = raw.parts.join(".");
    if (source.resolved && (source.table || source.kind === "cte")) {
      if (source.table) {
        context.marks.push({
          from: nameToken.from,
          to,
          kind: "table",
          title: tablePath(source.table),
          detail: `${tableTypeLabel(source.table.type)} · ${source.table.columns.length} 列`,
          lines: tableLines(source.table),
        });
      } else {
        context.marks.push({
          from: nameToken.from,
          to,
          kind: "cte",
          title: display,
          detail: `CTE · ${source.columns?.length ?? 0} 列`,
          lines: (source.columns ?? []).slice(0, 30).map((column) => column.name),
        });
      }
    } else if (!source.resolved && index.tables.length > 0) {
      const qualifierKnown =
        raw.parts.length === 1 ||
        (raw.parts.length === 2 &&
          (index.schemas.has(raw.parts[0].toLowerCase()) ||
            index.catalogs.has(raw.parts[0].toLowerCase()))) ||
        (raw.parts.length >= 3 && index.catalogs.has(raw.parts[0].toLowerCase()));
      const attached =
        raw.parts.length > 1 && context.localCatalogs.has(raw.parts[0].toLowerCase());
      if (qualifierKnown && !attached) {
        const names = index.tables.map((table) => table.name);
        const suggestions = nearestNames(raw.parts[raw.parts.length - 1], names);
        context.issues.push({
          from,
          to,
          severity: "error",
          message: `未找到表或视图 “${display}”`,
          suggestions,
        });
      }
    }
  }
  if (raw.alias && source.alias) {
    context.marks.push({
      from: raw.alias.from,
      to: raw.alias.to,
      kind: "alias",
      title: source.alias,
      detail:
        source.kind === "subquery"
          ? "子查询别名"
          : `别名 → ${source.table ? tablePath(source.table) : raw.parts.join(".")}`,
    });
  }
}

function selectColumns(tokens: Token[], body: BodyInfo): AnalysisColumn[] {
  let i = 0;
  let depth = 0;
  while (i < tokens.length && !(depth === 0 && lw(tokens[i]) === "select")) {
    if (isPunct(tokens[i], "(")) depth++;
    else if (isPunct(tokens[i], ")")) depth--;
    i++;
  }
  const sources = chainSources(body);
  if (i >= tokens.length) {
    return lw(tokens[0]) === "from" ? sources.flatMap((source) => source.columns ?? []) : [];
  }
  i++;
  if (lw(tokens[i]) === "distinct") {
    i++;
    if (lw(tokens[i]) === "on" && isPunct(tokens[i + 1], "(")) i = matchingParen(tokens, i + 1) + 1;
  } else if (lw(tokens[i]) === "all") {
    i++;
  }
  const items: Token[][] = [[]];
  depth = 0;
  for (; i < tokens.length; i++) {
    const token = tokens[i];
    if (depth === 0 && lw(token) === "from") break;
    if (isPunct(token, "(") || isPunct(token, "[") || isPunct(token, "{")) depth++;
    else if (isPunct(token, ")") || isPunct(token, "]") || isPunct(token, "}")) depth--;
    if (depth === 0 && isPunct(token, ",")) items.push([]);
    else items[items.length - 1].push(token);
  }

  const columns: AnalysisColumn[] = [];
  for (const item of items) {
    if (item.length === 0) continue;
    const star = item.findIndex((token) => isPunct(token, "*"));
    if (star >= 0 && (star === 0 || isPunct(item[star - 1], "."))) {
      const qualifier = star >= 2 && isIdent(item[star - 2]) ? [identValue(item[star - 2])] : [];
      const pool = qualifier.length ? findSources(sources, qualifier) : body.sources;
      let expanded = pool.flatMap((source) => source.columns ?? []);
      const exclude = item.findIndex((token) => lw(token) === "exclude");
      if (exclude >= 0) {
        const skipped = new Set(
          identsIn(item, exclude + 1, item.length).map((name) => name.toLowerCase()),
        );
        expanded = expanded.filter((column) => !skipped.has(column.name.toLowerCase()));
      }
      columns.push(...expanded);
      continue;
    }
    let aliasIndex = -1;
    let level = 0;
    for (let k = 0; k < item.length; k++) {
      if (isPunct(item[k], "(")) level++;
      else if (isPunct(item[k], ")")) level--;
      else if (level === 0 && lw(item[k]) === "as" && isIdent(item[k + 1])) aliasIndex = k + 1;
    }
    const last = item[item.length - 1];
    if (aliasIndex >= 0) {
      columns.push({ name: identValue(item[aliasIndex]), type: "" });
    } else if (item.length === 1 && isIdent(last)) {
      const name = identValue(last);
      const found = sources.map((source) => findColumn(source.columns, name)).find(Boolean);
      columns.push({ name, type: found?.type ?? "" });
    } else if (isIdent(last) && isPunct(item[item.length - 2], ".") && isIdent(item[item.length - 3])) {
      const name = identValue(last);
      const owners = findSources(sources, [identValue(item[item.length - 3])]);
      const found = owners.map((source) => findColumn(source.columns, name)).find(Boolean);
      columns.push({ name, type: found?.type ?? "" });
    } else if (
      item.length > 1 &&
      isIdent(last) &&
      (isPunct(item[item.length - 2], ")") ||
        item[item.length - 2].kind === "number" ||
        item[item.length - 2].kind === "string" ||
        isIdent(item[item.length - 2]))
    ) {
      columns.push({ name: identValue(last), type: "" });
    }
  }
  return columns;
}

function analyzeBody(
  tokens: Token[],
  range: { from: number; to: number },
  outer: BodyInfo | null,
  context: Context,
): BodyInfo {
  const body: BodyInfo = {
    from: range.from,
    to: range.to,
    sources: [],
    ctes: [...(outer?.ctes ?? [])],
    outer,
  };
  context.bodies.push(body);
  const skip: boolean[] = new Array(tokens.length).fill(false);

  let start = 0;
  if (lw(tokens[0]) === "with" && context.depth < 8) {
    let i = 1;
    if (lw(tokens[i]) === "recursive") i++;
    while (isIdent(tokens[i])) {
      const nameToken = tokens[i];
      let k = i + 1;
      let explicit: string[] | null = null;
      if (isPunct(tokens[k], "(")) {
        const close = matchingParen(tokens, k);
        explicit = identsIn(tokens, k + 1, close);
        k = close + 1;
      }
      if (lw(tokens[k]) !== "as") break;
      k++;
      if (lw(tokens[k]) === "not") k++;
      if (lw(tokens[k]) === "materialized") k++;
      if (!isPunct(tokens[k], "(")) break;
      const close = matchingParen(tokens, k);
      const inner = tokens.slice(k + 1, close);
      context.depth++;
      const innerBody = analyzeBody(
        inner,
        { from: tokens[k].to, to: close < tokens.length ? tokens[close].from : Infinity },
        body,
        context,
      );
      context.depth--;
      const columns = explicit
        ? explicit.map((name) => ({ name, type: "" }))
        : selectColumns(inner, innerBody);
      body.ctes.push({ name: identValue(nameToken), columns });
      for (let m = i; m <= Math.min(close, tokens.length - 1); m++) skip[m] = true;
      context.marks.push({
        from: nameToken.from,
        to: nameToken.to,
        kind: "cte",
        title: identValue(nameToken),
        detail: `CTE · ${columns.length} 列`,
        lines: columns.slice(0, 30).map((column) => column.name),
      });
      i = close + 1;
      if (isPunct(tokens[i], ",")) {
        skip[i] = true;
        i++;
        continue;
      }
      break;
    }
    start = i;
    for (let m = 0; m < start && m < skip.length; m++) skip[m] = true;
  }

  const deferred: [number, number][] = [];
  const stack: number[] = [];
  for (let i = start; i < tokens.length; i++) {
    const token = tokens[i];
    if (isPunct(token, "(")) {
      if (startsSubquery(tokens, i)) {
        const close = matchingParen(tokens, i);
        deferred.push([i, close]);
        for (let m = i; m <= Math.min(close, tokens.length - 1); m++) skip[m] = true;
        i = close;
        continue;
      }
      stack.push(i);
      continue;
    }
    if (isPunct(token, ")")) {
      stack.pop();
      continue;
    }
    const word = lw(token);
    if (!SOURCE_TRIGGERS.has(word)) continue;
    const enclosing = stack.length > 0 ? lw(tokens[stack[stack.length - 1] - 1]) : "";
    if (word === "from" && (FROM_FUNCTIONS.has(enclosing) || lw(tokens[i - 1]) === "distinct")) continue;
    if (word === "update" && (lw(tokens[i + 1]) === "set" || lw(tokens[i - 1]) === "for")) continue;
    if (word === "into" && !["insert", "replace", "ignore"].includes(lw(tokens[i - 1]))) continue;
    let position = i + 1;
    for (;;) {
      const raw = parseSource(tokens, position, word === "into");
      if (!raw) break;
      let inner: BodyInfo | null = null;
      if (raw.kind === "subquery" && raw.inner) {
        const [open, close] = [raw.inner[0] - 1, raw.inner[1]];
        context.depth++;
        inner = analyzeBody(
          tokens.slice(raw.inner[0], close),
          { from: tokens[open].to, to: close < tokens.length ? tokens[close].from : Infinity },
          body,
          context,
        );
        context.depth--;
      }
      const source = resolveRaw(raw, body, context);
      if (inner) source.columns = raw.aliasColumns?.length ? source.columns : selectColumns(tokens.slice(raw.inner![0], raw.inner![1]), inner);
      body.sources.push(source);
      addSourceMarksAndIssues(raw, source, context);
      for (let m = position; m < Math.min(raw.next, tokens.length); m++) skip[m] = true;
      position = raw.next;
      if (word === "from" && isPunct(tokens[position], ",")) {
        position++;
        continue;
      }
      break;
    }
    i = Math.max(i, position - 1);
  }

  for (const [open, close] of deferred) {
    context.depth++;
    analyzeBody(
      tokens.slice(open + 1, close),
      { from: tokens[open].to, to: close < tokens.length ? tokens[close].from : Infinity },
      body,
      context,
    );
    context.depth--;
  }

  checkNames(tokens, start, skip, body, context);
  return body;
}

function checkNames(
  tokens: Token[],
  start: number,
  skip: boolean[],
  body: BodyInfo,
  context: Context,
) {
  const options = context.options;
  const chain = chainSources(body);
  const allKnown = chain.length > 0 && chain.every((source) => source.columns !== null);
  let hasLambda = false;
  const selectAliases = new Set<string>();
  for (let i = start; i < tokens.length; i++) {
    if (skip[i]) continue;
    if (isPunct(tokens[i], "-") && isPunct(tokens[i + 1], ">")) hasLambda = true;
    if (lw(tokens[i]) === "as" && isIdent(tokens[i + 1])) {
      selectAliases.add(identValue(tokens[i + 1]).toLowerCase());
    }
  }
  const sourceNames = new Set<string>();
  for (const source of chain) {
    sourceNames.add(source.label.toLowerCase());
    if (source.alias) sourceNames.add(source.alias.toLowerCase());
  }
  for (const cte of body.ctes) sourceNames.add(cte.name.toLowerCase());
  const allColumnNames = chain.flatMap((source) => (source.columns ?? []).map((column) => column.name));
  const handled = new Set<number>();

  for (let i = start; i < tokens.length; i++) {
    if (skip[i] || handled.has(i)) continue;
    const token = tokens[i];
    if (!isIdent(token)) continue;
    const previous = tokens[i - 1];
    const next = tokens[i + 1];
    const afterDot = isPunct(previous, ".");

    if (token.kind === "word" && isPunct(next, "(") && !afterDot) {
      const info = options.functionInfo(token.text);
      if (info || !options.isKeyword(token.text)) {
        context.marks.push({
          from: token.from,
          to: token.to,
          kind: "function",
          title: info?.signature ?? `${token.text}(…)`,
          detail: info?.description,
        });
      }
      continue;
    }

    if (!afterDot && isPunct(next, ".") && isIdent(tokens[i + 2]) && !skip[i + 2]) {
      const qualifier = identValue(token);
      const matched = findSources(chain, [qualifier]);
      const column = tokens[i + 2];
      handled.add(i + 2);
      if (matched.length > 0) {
        const source = matched[0];
        context.marks.push({
          from: token.from,
          to: token.to,
          kind: "alias",
          title: source.label,
          detail: source.table ? `${tableTypeLabel(source.table.type)} · ${tablePath(source.table)}` : source.kind,
        });
        if (source.columns && !isPunct(tokens[i + 3], "(")) {
          const found = findColumn(source.columns, identValue(column));
          if (found) {
            context.marks.push({
              from: column.from,
              to: column.to,
              kind: "column",
              title: found.name,
              detail: `${found.type || "字段"} · 来自 ${source.label}`,
            });
          } else if (source.kind !== "subquery" || source.columns.length > 0) {
            context.issues.push({
              from: column.from,
              to: column.to,
              severity: "error",
              message: `“${source.label}” 中没有字段 “${identValue(column)}”`,
              suggestions: nearestNames(
                identValue(column),
                source.columns.map((item) => item.name),
              ),
            });
          }
        }
      }
      continue;
    }
    if (afterDot) continue;

    const name = identValue(token);
    const lower = name.toLowerCase();
    if (token.kind === "word" && (options.isKeyword(name) || options.isType(name))) continue;
    if (isPunct(previous, ":") || isPunct(next, ":")) continue;
    if (lw(previous) === "as" || DDL_NAME_PREV.has(lw(previous))) continue;
    if (sourceNames.has(lower) || selectAliases.has(lower)) {
      continue;
    }

    const owners = chain.filter((source) => findColumn(source.columns, name));
    if (owners.length > 0) {
      const found = findColumn(owners[0].columns, name)!;
      context.marks.push({
        from: token.from,
        to: token.to,
        kind: "column",
        title: found.name,
        detail: `${found.type || "字段"} · 来自 ${owners.map((source) => source.label).join("、")}`,
      });
      continue;
    }
    if (allKnown && !hasLambda && name.length >= 3 && !isPunct(next, "(")) {
      const suggestions = nearestNames(name, allColumnNames);
      if (suggestions.length > 0) {
        context.issues.push({
          from: token.from,
          to: token.to,
          severity: "warning",
          message: `未知字段 “${name}”`,
          suggestions,
        });
      }
    }
  }
}

function splitStatements(
  text: string,
  tokens: Token[],
): { tokens: Token[]; from: number; to: number }[] {
  const statements: { tokens: Token[]; from: number; to: number }[] = [];
  let current: Token[] = [];
  let from = 0;
  for (const token of tokens) {
    if (isPunct(token, ";")) {
      statements.push({ tokens: current, from, to: token.from });
      current = [];
      from = token.to;
    } else {
      current.push(token);
    }
  }
  statements.push({ tokens: current, from, to: text.length });
  return statements;
}

export function analyzeText(
  text: string,
  index: CatalogIndex,
  options: AnalysisOptions,
): Analysis & { tokens: Token[] } {
  const all = tokenize(text);
  const significant = all.filter((token) => token.kind !== "comment");
  const { tables, catalogs } = localDefinitions(significant);
  const context: Context = {
    index,
    options,
    issues: [],
    marks: [],
    bodies: [],
    localTables: tables,
    localCatalogs: catalogs,
    depth: 0,
  };
  for (const statement of splitStatements(text, significant)) {
    if (statement.tokens.length === 0) {
      context.bodies.push({
        from: statement.from,
        to: statement.to,
        sources: [],
        ctes: [],
        outer: null,
      });
      continue;
    }
    analyzeBody(statement.tokens, { from: statement.from, to: statement.to }, null, context);
  }
  return { issues: context.issues, marks: context.marks, bodies: context.bodies, tokens: significant };
}

function enclosingOpen(tokens: Token[]): number {
  let depth = 0;
  for (let i = tokens.length - 1; i >= 0; i--) {
    if (isPunct(tokens[i], ")")) depth++;
    else if (isPunct(tokens[i], "(")) {
      if (depth === 0) return i;
      depth--;
    }
  }
  return -1;
}

function nearestClause(before: Token[]): string {
  let depth = 0;
  for (let i = before.length - 1; i >= 0; i--) {
    const token = before[i];
    if (isPunct(token, ")")) depth++;
    else if (isPunct(token, "(")) {
      if (depth > 0) depth--;
    } else if (depth === 0 && token.kind === "word" && CLAUSES.has(lw(token))) {
      return lw(token);
    }
  }
  return "";
}

export function cursorContext(
  text: string,
  pos: number,
  index: CatalogIndex,
  options: AnalysisOptions,
): CursorContext {
  const analysis = analyzeText(text, index, options);
  const all = tokenize(text);
  const empty: CursorContext = {
    kind: "none",
    partialFrom: pos,
    partial: "",
    qualifier: [],
    clause: "",
    prevWord: "",
    sources: [],
    ctes: [],
    insertTarget: null,
  };

  let partialFrom = pos;
  const inside = all.find((token) => token.from < pos && pos <= token.to);
  if (inside) {
    const closedString = inside.kind === "string" && inside.text.length > 1 && inside.text.endsWith("'");
    const closedBlock = inside.kind === "comment" && inside.text.startsWith("/*") && inside.text.endsWith("*/");
    if (inside.kind === "number") return empty;
    if (inside.kind === "string" && !(closedString && pos === inside.to)) return empty;
    if (inside.kind === "comment" && !(closedBlock && pos === inside.to)) return empty;
    if (inside.kind === "word") partialFrom = inside.from;
    if (inside.kind === "quoted" && !(isQuotedClosed(inside) && pos === inside.to)) {
      partialFrom = inside.from;
    }
  }

  const partial = text.slice(partialFrom, pos);
  const before = analysis.tokens.filter((token) => token.to <= partialFrom);

  let best: BodyInfo | null = null;
  for (const body of analysis.bodies) {
    if (body.from <= pos && pos <= body.to) {
      if (!best || body.to - body.from <= best.to - best.from) best = body;
    }
  }
  const sources = best ? chainSources(best) : [];
  const ctes = best?.ctes ?? [];
  const bodyBefore = best ? before.filter((token) => token.from >= best!.from) : before;

  const result: CursorContext = {
    ...empty,
    partialFrom,
    partial,
    sources,
    ctes,
    clause: nearestClause(bodyBefore),
    prevWord: lw(before[before.length - 1]),
  };

  const previous = before[before.length - 1];
  if (isPunct(previous, ".") && isIdent(before[before.length - 2])) {
    const qualifier: string[] = [];
    let k = before.length - 2;
    while (k >= 0 && isIdent(before[k])) {
      qualifier.unshift(identValue(before[k]));
      if (isPunct(before[k - 1], ".")) k -= 2;
      else break;
    }
    return { ...result, kind: "member", qualifier };
  }

  if (bodyBefore.length === 0) return { ...result, kind: "statement" };

  const prevWord = lw(previous);
  if (isPunct(previous, "(")) {
    let k = before.length - 2;
    const chain: Token[] = [];
    while (k >= 0 && isIdent(before[k])) {
      chain.unshift(before[k]);
      if (isPunct(before[k - 1], ".")) k -= 2;
      else {
        k -= 1;
        break;
      }
    }
    if (chain.length > 0 && lw(before[k]) === "into") {
      const target = resolveTable(index, chain.map(identValue));
      if (target) return { ...result, kind: "insertColumns", insertTarget: target };
    }
    return { ...result, kind: "expression" };
  }

  const open = enclosingOpen(before);
  const inFromFunction = open > 0 && FROM_FUNCTIONS.has(lw(before[open - 1]));
  if (SOURCE_TRIGGERS.has(prevWord) && !inFromFunction) {
    return { ...result, kind: "table" };
  }
  if (inFromFunction) return { ...result, kind: "expression" };
  if (isPunct(previous, ",")) {
    return { ...result, kind: result.clause === "from" ? "table" : "expression" };
  }
  if (isPunct(previous, ";")) return { ...result, kind: "statement" };
  if ((result.clause === "from" || result.clause === "join") && prevWord !== "on" && prevWord !== "using") {
    const operator = previous.kind === "punct" && previous.text !== ")";
    if (!operator) return { ...result, kind: "clause" };
  }
  return { ...result, kind: "expression" };
}
