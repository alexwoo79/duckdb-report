import {
  PostgreSQL,
  SQLDialect,
} from "@codemirror/lang-sql";
import { HighlightStyle } from "@codemirror/language";
import { tags } from "@lezer/highlight";
import { DUCKDB_BUILTIN_NAMES, DUCKDB_KEYWORDS, DUCKDB_TYPES } from "./sqlCatalog";

// Dialect word lists must be lowercase: lang-sql looks words up lowercased.
export const duckDBDialect = SQLDialect.define({
  ...PostgreSQL.spec,
  keywords: DUCKDB_KEYWORDS.join(" "),
  types: DUCKDB_TYPES.join(" "),
  builtin: DUCKDB_BUILTIN_NAMES.join(" "),
  caseInsensitiveIdentifiers: true,
});

export const sqlHighlightStyle = HighlightStyle.define([
  { tag: tags.keyword, color: "var(--orange)", fontWeight: "600" },
  { tag: [tags.string, tags.regexp], color: "var(--teal)" },
  { tag: tags.special(tags.string), color: "var(--text)", fontWeight: "600" },
  { tag: tags.standard(tags.name), color: "var(--blue)" },
  {
    tag: [tags.number, tags.bool, tags.null, tags.atom],
    color: "var(--blue)",
  },
  {
    tag: [tags.function(tags.variableName), tags.function(tags.propertyName)],
    color: "var(--blue)",
  },
  { tag: [tags.typeName, tags.className], color: "var(--teal)" },
  { tag: tags.operator, color: "var(--muted)" },
  {
    tag: [tags.comment, tags.lineComment, tags.blockComment],
    color: "var(--subtle)",
    fontStyle: "italic",
  },
  { tag: [tags.variableName, tags.propertyName], color: "var(--text)" },
  { tag: [tags.bracket, tags.punctuation], color: "var(--muted)" },
  { tag: tags.invalid, color: "var(--red)" },
]);
