<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from "vue";
import {
  defaultFilterOperator,
  filterOperators,
  filterValueRequired,
  normalizeFilters,
  type FilterColumn,
  type FilterRow,
} from "./filters";

const props = defineProps<{
  columns: FilterColumn[];
  modelValue: FilterRow[];
  activeColumn: string;
  anchor: { left: number; top: number; right: number; bottom: number };
}>();

const emit = defineEmits<{
  apply: [filters: FilterRow[]];
  close: [];
}>();

const popover = ref<HTMLElement | null>(null);
const viewportWidth = ref(window.innerWidth);
const viewportHeight = ref(window.innerHeight);
let nextKey = Math.max(0, ...props.modelValue.map((filter) => filter.key)) + 1;

const draft = ref<FilterRow[]>(
  props.modelValue.map((filter) => ({ ...filter })),
);

function addDraft(columnName: string) {
  if (draft.value.length >= 10) return;
  const column = props.columns.find((item) => item.name === columnName);
  draft.value.push({
    key: nextKey++,
    column: columnName || props.columns[0]?.name || "",
    operator: defaultFilterOperator(column?.type ?? ""),
    value: "",
    logic: "and",
  });
}

const activeColumnLabel = computed(
  () => props.activeColumn || props.columns[0]?.name || "选择列",
);
const popoverWidth = computed(() => Math.min(560, viewportWidth.value - 20));
const popoverStyle = computed(() => {
  const width = popoverWidth.value;
  const left = Math.min(
    Math.max(10, props.anchor.left),
    Math.max(10, viewportWidth.value - width - 10),
  );
  const spaceBelow = viewportHeight.value - props.anchor.bottom - 10;
  if (spaceBelow >= 240 || spaceBelow >= props.anchor.top - 10) {
    return {
      left: `${left}px`,
      top: `${props.anchor.bottom + 6}px`,
      width: `${width}px`,
      maxHeight: `${Math.max(180, spaceBelow)}px`,
    };
  }
  return {
    left: `${left}px`,
    bottom: `${viewportHeight.value - props.anchor.top + 6}px`,
    width: `${width}px`,
    maxHeight: `${Math.max(180, props.anchor.top - 16)}px`,
  };
});

function columnType(columnName: string): string {
  return (
    props.columns.find((column) => column.name === columnName)?.type ?? ""
  );
}

function changeColumn(filter: FilterRow) {
  filter.operator = defaultFilterOperator(columnType(filter.column));
  filter.value = "";
}

function removeDraft(index: number) {
  draft.value.splice(index, 1);
}

function applyDraft() {
  emit("apply", normalizeFilters(draft.value));
}

function updateViewport() {
  viewportWidth.value = window.innerWidth;
  viewportHeight.value = window.innerHeight;
}

function closeOnOutsidePointer(event: PointerEvent) {
  if (
    popover.value &&
    event.target instanceof Node &&
    !popover.value.contains(event.target)
  ) {
    emit("close");
  }
}

function closeOnEscape(event: KeyboardEvent) {
  if (event.key === "Escape") emit("close");
}

onMounted(async () => {
  if (!draft.value.some((filter) => filter.column === props.activeColumn)) {
    addDraft(props.activeColumn);
  }
  window.addEventListener("resize", updateViewport);
  document.addEventListener("pointerdown", closeOnOutsidePointer);
  document.addEventListener("keydown", closeOnEscape);
  await nextTick();
  popover.value
    ?.querySelector<HTMLElement>("select, input, button")
    ?.focus();
});

onBeforeUnmount(() => {
  window.removeEventListener("resize", updateViewport);
  document.removeEventListener("pointerdown", closeOnOutsidePointer);
  document.removeEventListener("keydown", closeOnEscape);
});
</script>

<template>
  <Teleport to="body">
    <section
      ref="popover"
      class="column-filter-popover"
      :style="popoverStyle"
      role="dialog"
      :aria-label="`筛选列「${activeColumnLabel}」`"
      @pointerdown.stop
    >
      <header class="column-filter-head">
        <div>
          <strong>筛选 · {{ activeColumnLabel }}</strong>
          <small>逐条设置 且 / 或</small>
        </div>
        <button type="button" aria-label="关闭筛选" @click="emit('close')">×</button>
      </header>

      <div class="column-filter-body">
        <div
          v-for="(filter, index) in draft"
          :key="filter.key"
          class="column-filter-row"
        >
          <span v-if="index === 0" class="column-filter-logic">首条</span>
          <select
            v-else
            v-model="filter.logic"
            class="column-filter-connector"
            aria-label="与上一条件的关系"
          >
            <option value="and">且</option>
            <option value="or">或</option>
          </select>
          <select
            v-model="filter.column"
            aria-label="筛选列"
            @change="changeColumn(filter)"
          >
            <option
              v-for="column in columns"
              :key="column.name"
              :value="column.name"
            >
              {{ column.name }}
            </option>
          </select>
          <select v-model="filter.operator" aria-label="筛选方式">
            <option
              v-for="operator in filterOperators"
              :key="operator.value"
              :value="operator.value"
            >
              {{ operator.label }}
            </option>
          </select>
          <input
            v-model="filter.value"
            :disabled="!filterValueRequired(filter.operator)"
            :inputmode="
              ['gt', 'gte', 'lt', 'lte', 'eq', 'neq'].includes(
                filter.operator,
              ) && /(?:INT|DECIMAL|NUMERIC|REAL|FLOAT|DOUBLE|HUGEINT)/i.test(
                columnType(filter.column),
              )
                ? 'decimal'
                : 'text'
            "
            :placeholder="
              filterValueRequired(filter.operator) ? '输入筛选值' : '无需填写'
            "
            @keydown.enter.prevent="applyDraft"
          />
          <button
            type="button"
            class="column-filter-remove"
            :aria-label="`移除第 ${index + 1} 个筛选条件`"
            @click="removeDraft(index)"
          >
            ×
          </button>
        </div>
        <p v-if="draft.length === 0" class="column-filter-empty">
          当前没有筛选条件。
        </p>
      </div>

      <footer class="column-filter-actions">
        <button
          type="button"
          class="column-filter-add"
          :disabled="draft.length >= 10"
          @click="addDraft(activeColumn)"
        >
          ＋ 添加条件
        </button>
        <span></span>
        <button type="button" class="text-button" @click="draft = []">
          清空全部
        </button>
        <button type="button" class="text-button" @click="emit('close')">
          取消
        </button>
        <button type="button" class="primary-button" @click="applyDraft">
          确定
        </button>
      </footer>
    </section>
  </Teleport>
</template>

<style scoped>
.column-filter-popover {
  position: fixed;
  z-index: 1200;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--border-strong, #cbd5df);
  border-radius: 9px;
  background: var(--panel, #fff);
  color: var(--text, #21313b);
  font-family: inherit;
  font-size: 12px;
  line-height: 1.35;
  box-shadow: 0 10px 28px rgba(23, 43, 55, 0.16);
}

.column-filter-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-height: 30px;
  padding: 5px 10px;
  border-bottom: 1px solid var(--border, #dce4ea);
}

.column-filter-head > div {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}

.column-filter-head strong {
  overflow: hidden;
  font-size: 12px;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.column-filter-head small {
  color: var(--muted, #70818e);
  font-size: 10px;
  white-space: nowrap;
}

.column-filter-head > button,
.column-filter-remove {
  flex: 0 0 auto;
  width: 24px;
  height: 24px;
  padding: 0;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--muted, #70818e);
  cursor: pointer;
  font-size: 16px;
  line-height: 1;
}

.column-filter-head > button:hover,
.column-filter-remove:hover {
  color: var(--text, #21313b);
  background: var(--panel-soft, var(--panel-2, #f1f5f6));
}

.column-filter-head > button {
  width: 22px;
  height: 22px;
}

.column-filter-body {
  display: grid;
  gap: 5px;
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 8px 10px;
}

.column-filter-row {
  display: grid;
  grid-template-columns: 48px minmax(100px, 1fr) minmax(82px, 0.72fr) minmax(120px, 1.35fr) 24px;
  align-items: center;
  gap: 6px;
}

.column-filter-row select,
.column-filter-row input {
  min-width: 0;
  height: 29px;
  border: 1px solid var(--border, #d5dfe6);
  border-radius: 6px;
  background-color: var(--panel, #fff);
  color: inherit;
  font: inherit;
  font-size: 11px;
  padding: 0 7px;
}

.column-filter-row select {
  padding-right: 24px;
}

.column-filter-row .column-filter-connector {
  padding-left: 5px;
  font-weight: 700;
  text-align: center;
}

.column-filter-row input:disabled {
  background: var(--panel-soft, var(--panel-2, #f4f7f9));
  color: var(--muted, #8a99a4);
}

.column-filter-logic {
  color: var(--accent, var(--blue, #1677c8));
  font-size: 10px;
  font-weight: 800;
  text-align: center;
}

.column-filter-empty {
  margin: 2px 0;
  color: var(--muted, #70818e);
  font-size: 11px;
  text-align: center;
}

.column-filter-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: 37px;
  padding: 5px 10px;
  border-top: 1px solid var(--border, #dce4ea);
  background: var(--panel-soft, var(--panel-2, #f6f8fa));
}

.column-filter-actions > span {
  flex: 1;
}

.column-filter-add {
  border: 0;
  background: transparent;
  color: var(--accent, var(--blue, #1677c8));
  cursor: pointer;
  font-size: 11px;
  font-weight: 700;
  padding: 5px 0;
}

.column-filter-add:disabled {
  cursor: not-allowed;
  opacity: 0.45;
}

.column-filter-actions .text-button,
.column-filter-actions .primary-button {
  height: 27px;
  padding: 0 8px;
  border-radius: 6px;
  font-size: 11px;
}

@media (max-width: 620px) {
  .column-filter-head small {
    display: none;
  }

  .column-filter-row {
    grid-template-columns: 46px minmax(0, 1fr) minmax(78px, 0.7fr) 24px;
    gap: 5px;
  }

  .column-filter-row input {
    grid-column: 2 / 4;
  }

  .column-filter-remove {
    grid-column: 4;
    grid-row: 1;
  }

  .column-filter-actions {
    gap: 4px;
    padding-inline: 8px;
  }

  .column-filter-actions .text-button,
  .column-filter-actions .primary-button {
    padding-inline: 6px;
  }
}
</style>
