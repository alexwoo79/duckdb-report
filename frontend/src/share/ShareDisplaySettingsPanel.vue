<script setup lang="ts">
import { computed } from "vue";
import {
  SUMMARY_DISPLAY_UNITS,
  createShareDisplaySettings,
  customDisplaySettingCount,
  type ShareDisplayHighlightSettings,
  type ShareDisplaySettings,
  type SummaryDisplayUnitId,
} from "./displaySettings";

const props = defineProps<{
  modelValue: ShareDisplaySettings;
}>();

const emit = defineEmits<{
  "update:modelValue": [value: ShareDisplaySettings];
}>();

const customizedCount = computed(() =>
  customDisplaySettingCount(props.modelValue),
);

function updateSettings(
  summaryUnit: SummaryDisplayUnitId = props.modelValue.summaryUnit,
  highlight: ShareDisplayHighlightSettings = props.modelValue.highlight,
  exportSummaryRow: boolean = props.modelValue.exportSummaryRow,
) {
  emit("update:modelValue", {
    summaryUnit,
    highlight: { ...highlight },
    exportSummaryRow,
  });
}

function setSummaryUnit(summaryUnit: SummaryDisplayUnitId) {
  updateSettings(summaryUnit, props.modelValue.highlight);
}

function toggleHighlight(key: keyof ShareDisplayHighlightSettings) {
  updateSettings(props.modelValue.summaryUnit, {
    ...props.modelValue.highlight,
    [key]: !props.modelValue.highlight[key],
  });
}

function toggleExportSummaryRow() {
  updateSettings(
    props.modelValue.summaryUnit,
    props.modelValue.highlight,
    !props.modelValue.exportSummaryRow,
  );
}

function resetSettings() {
  emit("update:modelValue", createShareDisplaySettings());
}
</script>

<template>
  <div class="display-settings-panel">
    <div class="popover-head">
      <strong>显示设置</strong>
      <span>即时生效</span>
    </div>
    <p class="popover-hint">
      设置仅影响当前分享页面的显示与导出方式，不修改原始数据。
    </p>

    <section class="display-settings-section" aria-label="合计显示单位">
      <div class="display-settings-section-head">
        <strong>合计显示单位</strong>
        <span>均值保持不变</span>
      </div>
      <div
        class="summary-unit-options"
        role="radiogroup"
        aria-label="合计显示单位"
      >
        <button
          v-for="option in SUMMARY_DISPLAY_UNITS"
          :key="option.id"
          type="button"
          role="radio"
          class="summary-unit-option"
          :class="{ active: modelValue.summaryUnit === option.id }"
          :aria-checked="modelValue.summaryUnit === option.id"
          @click="setSummaryUnit(option.id)"
        >
          {{ option.label }}
        </button>
      </div>
    </section>

    <section class="display-settings-section" aria-label="导出汇总行">
      <div class="display-settings-section-head">
        <strong>导出汇总行</strong>
        <span>Excel、PDF 和快速打印</span>
      </div>
      <button
        type="button"
        class="highlight-switch-row"
        role="switch"
        aria-label="导出汇总行数据"
        :aria-checked="modelValue.exportSummaryRow"
        @click="toggleExportSummaryRow"
      >
        <span class="highlight-switch-copy">
          <strong>输出汇总行</strong>
          <small>在导出和打印结果末尾附加合计、均值及非空计数</small>
        </span>
        <span
          class="highlight-switch-track"
          :class="{ active: modelValue.exportSummaryRow }"
          aria-hidden="true"
        >
          <span></span>
        </span>
      </button>
    </section>

    <section class="display-settings-section" aria-label="数据颜色显示">
      <div class="display-settings-section-head">
        <strong>数据颜色显示</strong>
        <span>关闭后仅取消颜色强调</span>
      </div>
      <div class="highlight-switch-list">
        <button
          type="button"
          class="highlight-switch-row"
          role="switch"
          aria-label="负数颜色显示"
          :aria-checked="modelValue.highlight.negative"
          @click="toggleHighlight('negative')"
        >
          <span class="highlight-switch-copy">
            <strong>负数</strong>
            <small>将小于 0 的数值标红</small>
          </span>
          <span
            class="highlight-switch-track"
            :class="{ active: modelValue.highlight.negative }"
            aria-hidden="true"
          >
            <span></span>
          </span>
        </button>
        <button
          type="button"
          class="highlight-switch-row"
          role="switch"
          aria-label="百分比超过 100% 颜色显示"
          :aria-checked="modelValue.highlight.percentageAbove100"
          @click="toggleHighlight('percentageAbove100')"
        >
          <span class="highlight-switch-copy">
            <strong>百分比超过 100%</strong>
            <small>突出显示超限的率、比例和占比</small>
          </span>
          <span
            class="highlight-switch-track"
            :class="{ active: modelValue.highlight.percentageAbove100 }"
            aria-hidden="true"
          >
            <span></span>
          </span>
        </button>
      </div>
    </section>

    <div v-if="customizedCount > 0" class="display-settings-actions">
      <span>已调整 {{ customizedCount }} 项</span>
      <button type="button" class="text-button" @click="resetSettings">
        恢复默认
      </button>
    </div>
  </div>
</template>
