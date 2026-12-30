<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import {
  acceptCompletion,
  autocompletion,
  closeBrackets,
  closeBracketsKeymap,
  completionKeymap,
  startCompletion,
  type Completion,
  type CompletionSource,
} from "@codemirror/autocomplete";
import {
  defaultKeymap,
  history,
  historyKeymap,
  indentWithTab,
  toggleLineComment,
} from "@codemirror/commands";
import {
  bracketMatching,
  indentOnInput,
  syntaxHighlighting,
} from "@codemirror/language";
import { sql } from "@codemirror/lang-sql";
import { highlightSelectionMatches, search, searchKeymap } from "@codemirror/search";
import { Compartment, EditorState } from "@codemirror/state";
import {
  crosshairCursor,
  drawSelection,
  dropCursor,
  EditorView,
  highlightActiveLine,
  highlightActiveLineGutter,
  highlightSpecialChars,
  keymap,
  lineNumbers,
  rectangularSelection,
} from "@codemirror/view";
import { useEditorFontSize } from "../editorPreferences";
import { formatDuckDBSQL } from "../sqlFormatter";
import { duckDBDialect, sqlHighlightStyle } from "../sqlLanguage";
import {
  setSqlCatalog,
  sqlFileCompletionContext,
  sqlCompletionSource,
  sqlIntelligence,
  sqlIssueCount,
} from "../sqlIntelligence";
import type {
  SQLCompletionFunction,
  SQLCompletionTable,
  SQLParserSuggestion,
} from "../types";
import AppIcon from "./AppIcon.vue";

const props = defineProps<{
  modelValue: string;
  documentKey?: string;
  tables: SQLCompletionTable[];
  functions: SQLCompletionFunction[];
  keywords: string[];
  busy?: boolean;
  completeParser?: (query: string) => Promise<SQLParserSuggestion[]>;
  completeFiles?: () => Promise<string[]>;
}>();

const emit = defineEmits<{
  "update:modelValue": [value: string];
  run: [query: string];
  save: [value: string];
  "save-as": [value: string];
}>();

const host = ref<HTMLDivElement | null>(null);
const line = ref(1);
const column = ref(1);
const selectedCharacters = ref(0);
const formatFeedback = ref<{
  kind: "success" | "error";
  message: string;
} | null>(null);
const isMac = /Mac|iPhone|iPad/.test(navigator.platform);
const modifierLabel = isMac ? "⌘" : "Ctrl";
const formatShortcutLabel = isMac
  ? `${modifierLabel}+Shift+F / ${modifierLabel}+Alt+L`
  : `${modifierLabel}+Shift+F`;
const issueErrors = ref(0);
const issueWarnings = ref(0);
const {
  editorFontSize,
  increaseEditorFontSize,
  decreaseEditorFontSize,
  resetEditorFontSize,
} = useEditorFontSize(host);

let editor: EditorView | null = null;
let syncingFromProps = false;
let modelSyncTimer: number | undefined;
let formatFeedbackTimer: number | undefined;
let activeDocumentKey = props.documentKey ?? "";
const historySlot = new Compartment();

const MODEL_SYNC_DELAY_MS = 160;
const FILE_CACHE_LIFETIME_MS = 15_000;
const MAX_FILE_OPTIONS = 80;

const fileSection = { name: "工作区文件", rank: -1 };
const parserSection = { name: "DuckDB 语法", rank: 7 };

let fileCandidates: string[] | null = null;
let fileCandidatesLoadedAt = 0;

function mergeCompletionOptions(
  local: Awaited<ReturnType<typeof sqlCompletionSource>>,
  parserSuggestions: SQLParserSuggestion[],
  cursor: number,
): Awaited<ReturnType<typeof sqlCompletionSource>> {
  if (parserSuggestions.length === 0) return local;
  const options: Completion[] = [...(local?.options ?? [])];
  const seen = new Set(options.map((option) => option.label.toLowerCase()));
  for (const suggestion of parserSuggestions) {
    const label = suggestion.suggestion.trim();
    if (!label || seen.has(label.toLowerCase())) continue;
    seen.add(label.toLowerCase());
    const type =
      suggestion.kind === "column"
        ? "property"
        : suggestion.kind === "table" || suggestion.kind === "table_function"
          ? "class"
          : suggestion.kind === "scalar_function"
            ? "function"
            : suggestion.kind === "type"
              ? "type"
              : suggestion.kind === "keyword"
                ? "keyword"
                : "text";
    options.push({
      label,
      apply: suggestion.suggestion,
      type,
      detail: suggestion.kind.replaceAll("_", " "),
      section: parserSection,
      boost: suggestion.score > 0 ? -suggestion.score : 0,
    });
  }
  if (options.length === 0) return null;
  return {
    from: local?.from ?? Math.max(0, Math.min(cursor, parserSuggestions[0].start)),
    to: local?.to,
    options,
    filter: true,
  };
}

async function workspaceFileOptions(context: {
  from: number;
  prefix: string;
}): Promise<Awaited<ReturnType<typeof sqlCompletionSource>> | null> {
  if (!props.completeFiles) return null;
  const now = Date.now();
  if (fileCandidates === null || now - fileCandidatesLoadedAt > FILE_CACHE_LIFETIME_MS) {
    try {
      fileCandidates = await props.completeFiles();
      fileCandidatesLoadedAt = now;
    } catch {
      fileCandidates = [];
      fileCandidatesLoadedAt = now;
    }
  }
  const prefix = context.prefix.replaceAll("\\", "/").toLowerCase();
  const options = fileCandidates
    .filter((path) => path.toLowerCase().startsWith(prefix))
    .slice(0, MAX_FILE_OPTIONS)
    .map((path): Completion => {
      const directory = path.endsWith("/");
      return {
        label: path,
        apply: path,
        type: directory ? "namespace" : "text",
        detail: directory ? "工作区目录" : "工作区文件",
        section: fileSection,
        boost: directory ? 5 : 0,
      };
    });
  return options.length > 0 ? { from: context.from, options, filter: true } : null;
}

const hybridCompletionSource: CompletionSource = async (context) => {
  const text = context.state.doc.toString();
  const fileContext = sqlFileCompletionContext(text, context.pos);
  if (fileContext) {
    return workspaceFileOptions(fileContext);
  }

  const local = await sqlCompletionSource(context);
  const useParser =
    context.explicit || !local || local.options.length <= 2;
  if (!useParser || !props.completeParser) return local;

  try {
    const parserSuggestions = await props.completeParser(text.slice(0, context.pos));
    return mergeCompletionOptions(local, parserSuggestions, context.pos);
  } catch {
    return local;
  }
};

const completionExtension = autocompletion({
  override: [hybridCompletionSource],
  activateOnTyping: true,
  activateOnTypingDelay: 80,
  closeOnBlur: true,
  defaultKeymap: false,
  icons: true,
  maxRenderedOptions: 40,
  selectOnOpen: true,
});

function selectedSQL(view: EditorView): string {
  const document = view.state.doc.toString();
  return view.state.selection.ranges
    .filter((range) => !range.empty)
    .map((range) => view.state.sliceDoc(range.from, range.to))
    .join("\n")
    .trim() || document;
}

function flushModelSync(view: EditorView | null = editor) {
  if (modelSyncTimer !== undefined) {
    window.clearTimeout(modelSyncTimer);
    modelSyncTimer = undefined;
  }
  if (view) emit("update:modelValue", view.state.doc.toString());
}

function showFormatFeedback(kind: "success" | "error", message: string) {
  if (formatFeedbackTimer !== undefined) {
    window.clearTimeout(formatFeedbackTimer);
  }
  formatFeedback.value = { kind, message };
  formatFeedbackTimer = window.setTimeout(() => {
    formatFeedback.value = null;
    formatFeedbackTimer = undefined;
  }, kind === "error" ? 5000 : 1800);
}

function formatSQLInEditor(view: EditorView): boolean {
  const state = view.state;
  const ranges = state.selection.ranges.filter((range) => !range.empty);
  const hasSingleSelection =
    ranges.length === 1 && state.selection.ranges.length === 1;
  const from = hasSingleSelection ? ranges[0].from : 0;
  const to = hasSingleSelection ? ranges[0].to : state.doc.length;
  const source = state.sliceDoc(from, to);
  if (!source.trim()) return false;

  try {
    const formatted = formatDuckDBSQL(source);
    if (formatted === source) {
      showFormatFeedback("success", hasSingleSelection ? "所选 SQL 已格式化" : "SQL 已格式化");
      return true;
    }
    const preserveSelection = hasSingleSelection;
    view.dispatch({
      changes: { from, to, insert: formatted },
      selection: preserveSelection
        ? { anchor: from, head: from + formatted.length }
        : { anchor: Math.min(state.selection.main.head, formatted.length) },
      scrollIntoView: true,
    });
    showFormatFeedback(
      "success",
      preserveSelection ? "已格式化所选 SQL" : "已格式化全部 SQL",
    );
    view.focus();
    return true;
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    showFormatFeedback("error", `格式化失败：${message}`);
    return false;
  }
}

function formatFromToolbar() {
  if (editor) formatSQLInEditor(editor);
}

function scheduleModelSync(view: EditorView) {
  if (modelSyncTimer !== undefined) window.clearTimeout(modelSyncTimer);
  modelSyncTimer = window.setTimeout(() => {
    modelSyncTimer = undefined;
    emit("update:modelValue", view.state.doc.toString());
  }, MODEL_SYNC_DELAY_MS);
}

const customKeymap = [
  {
    key: "Mod-=",
    preventDefault: true,
    run: increaseEditorFontSize,
  },
  {
    key: "Mod-Shift-=",
    preventDefault: true,
    run: increaseEditorFontSize,
  },
  {
    key: "Mod-+",
    preventDefault: true,
    run: increaseEditorFontSize,
  },
  {
    key: "Mod--",
    preventDefault: true,
    run: decreaseEditorFontSize,
  },
  {
    key: "Mod-0",
    preventDefault: true,
    run: resetEditorFontSize,
  },
  {
    key: "Tab",
    run: acceptCompletion,
  },
  {
    key: "Mod-Enter",
    preventDefault: true,
    run: (view: EditorView) => {
      flushModelSync(view);
      const query = selectedSQL(view);
      if (query.trim()) emit("run", query);
      return true;
    },
  },
  {
    key: "F5",
    preventDefault: true,
    run: (view: EditorView) => {
      flushModelSync(view);
      const query = selectedSQL(view);
      if (query.trim()) emit("run", query);
      return true;
    },
  },
  {
    key: "Mod-Shift-s",
    preventDefault: true,
    run: (view: EditorView) => {
      flushModelSync(view);
      emit("save-as", view.state.doc.toString());
      return true;
    },
  },
  {
    key: "Mod-s",
    preventDefault: true,
    run: (view: EditorView) => {
      flushModelSync(view);
      emit("save", view.state.doc.toString());
      return true;
    },
  },
  {
    key: "Mod-/",
    preventDefault: true,
    run: toggleLineComment,
  },
  {
    key: "Mod-Space",
    preventDefault: true,
    run: startCompletion,
  },
  {
    key: "Mod-Shift-f",
    preventDefault: true,
    run: formatSQLInEditor,
  },
  ...(isMac
    ? [
        {
          key: "Mod-Alt-l",
          preventDefault: true,
          run: formatSQLInEditor,
        },
      ]
    : []),
];

function updateCursorState(state: EditorState) {
  const selection = state.selection.main;
  const currentLine = state.doc.lineAt(selection.head);
  line.value = currentLine.number;
  column.value = selection.head - currentLine.from + 1;
  selectedCharacters.value = state.selection.ranges.reduce(
    (total, range) => total + Math.abs(range.to - range.from),
    0,
  );
}

function replaceDocument(value: string, resetHistory = false) {
  if (
    !editor ||
    (editor.state.doc.toString() === value && !resetHistory)
  ) {
    return;
  }
  if (modelSyncTimer !== undefined) {
    window.clearTimeout(modelSyncTimer);
    modelSyncTimer = undefined;
  }
  syncingFromProps = true;
  editor.dispatch({
    changes: { from: 0, to: editor.state.doc.length, insert: value },
    selection: { anchor: 0 },
    effects: resetHistory ? historySlot.reconfigure(history()) : undefined,
  });
  syncingFromProps = false;
}

function currentCompletionCatalog() {
  return {
    tables: props.tables,
    functions: props.functions,
    keywords: props.keywords,
  };
}

onMounted(() => {
  if (!host.value) return;
  const state = EditorState.create({
    doc: props.modelValue,
    extensions: [
      lineNumbers(),
      highlightActiveLineGutter(),
      highlightSpecialChars(),
      historySlot.of(history()),
      drawSelection(),
      dropCursor(),
      EditorState.allowMultipleSelections.of(true),
      EditorState.tabSize.of(2),
      indentOnInput(),
      bracketMatching(),
      closeBrackets(),
      rectangularSelection(),
      crosshairCursor(),
      highlightActiveLine(),
      highlightSelectionMatches(),
      search({ top: true }),
      sql({ dialect: duckDBDialect }),
      syntaxHighlighting(sqlHighlightStyle),
      EditorView.contentAttributes.of({
        "aria-label": "SQL 编辑器",
        spellcheck: "false",
      }),
      EditorView.domEventHandlers({
        blur: () => {
          flushModelSync();
          return false;
        },
      }),
      sqlIntelligence(),
      completionExtension,
      keymap.of([
        ...customKeymap,
        ...completionKeymap,
        ...closeBracketsKeymap,
        ...defaultKeymap,
        ...historyKeymap,
        ...searchKeymap,
        indentWithTab,
      ]),
      EditorView.updateListener.of((update) => {
        if (update.docChanged && !syncingFromProps) {
          scheduleModelSync(update.view);
        }
        if (update.docChanged || update.selectionSet) {
          updateCursorState(update.state);
        }
        if (update.docChanged || update.transactions.some((tr) => tr.effects.length > 0)) {
          const count = sqlIssueCount(update.state);
          issueErrors.value = count.errors;
          issueWarnings.value = count.warnings;
        }
      }),
    ],
  });
  editor = new EditorView({ state, parent: host.value });
  editor.scrollDOM.tabIndex = 0;
  editor.scrollDOM.setAttribute("role", "region");
  editor.scrollDOM.setAttribute("aria-label", "SQL 编辑器滚动区域");
  updateCursorState(state);
  editor.dispatch({ effects: setSqlCatalog(currentCompletionCatalog()) });
});

onBeforeUnmount(() => {
  flushModelSync();
  if (formatFeedbackTimer !== undefined) {
    window.clearTimeout(formatFeedbackTimer);
  }
  editor?.destroy();
  editor = null;
});

watch(
  [() => props.documentKey, () => props.modelValue],
  ([documentKey, value]) => {
    const nextDocumentKey = documentKey ?? "";
    const resetHistory = nextDocumentKey !== activeDocumentKey;
    activeDocumentKey = nextDocumentKey;
    replaceDocument(value, resetHistory);
  },
);

watch(
  [() => props.tables, () => props.functions, () => props.keywords],
  () => {
    editor?.dispatch({ effects: setSqlCatalog(currentCompletionCatalog()) });
  },
);

defineExpose({
  focus: () => editor?.focus(),
  getValue: () => editor?.state.doc.toString() ?? props.modelValue,
});
</script>

<template>
  <div class="sql-editor-shell">
    <div ref="host" class="sql-code-mirror"></div>
    <div class="sql-editor-status" aria-live="polite">
      <span>Ln {{ line }}, Col {{ column }}</span>
      <span v-if="selectedCharacters > 0">已选 {{ selectedCharacters }} 字符</span>
      <span v-if="issueErrors + issueWarnings > 0" class="sql-editor-issues">
        <span v-if="issueErrors > 0" class="issue-error">✕ {{ issueErrors }}</span>
        <span v-if="issueWarnings > 0" class="issue-warning">⚠ {{ issueWarnings }}</span>
      </span>
      <span>{{ busy ? "查询执行中…" : "Enter 换行" }}</span>
      <span
        v-if="formatFeedback"
        class="sql-format-feedback"
        :class="formatFeedback.kind"
      >
        {{ formatFeedback.message }}
      </span>
      <button
        type="button"
        class="sql-format-button"
        :title="`格式化 SQL (${formatShortcutLabel})`"
        @click="formatFromToolbar"
      >
        <AppIcon name="format" :size="12" />
        <span>格式化</span>
        <kbd>{{ modifierLabel }}+Shift+F</kbd>
      </button>
      <span class="editor-font-size-control">
        <button type="button" title="减小编辑器字号" @click="decreaseEditorFontSize">
          −
        </button>
        <span>{{ editorFontSize }}px</span>
        <button type="button" title="增大编辑器字号" @click="increaseEditorFontSize">
          +
        </button>
      </span>
      <span class="sql-editor-shortcuts">
        {{ modifierLabel }}+Enter 运行 · {{ modifierLabel }}+S 保存 ·
        {{ modifierLabel }}+Shift+F 格式化 · Tab 接受补全
      </span>
    </div>
  </div>
</template>
