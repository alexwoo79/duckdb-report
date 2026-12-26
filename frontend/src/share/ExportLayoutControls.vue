<script setup lang="ts">
import { printLayout } from "./printLayout";
</script>

<template>
  <div class="export-layout-controls" aria-label="PDF 与打印布局">
    <div class="export-layout-row">
      <span>纸张</span>
      <div class="export-layout-options" role="group" aria-label="纸张尺寸">
        <button
          type="button"
          :class="{ active: printLayout.paperSize === 'A4' }"
          :aria-pressed="printLayout.paperSize === 'A4'"
          @click="printLayout.paperSize = 'A4'"
        >
          A4
        </button>
        <button
          type="button"
          :class="{ active: printLayout.paperSize === 'A3' }"
          :aria-pressed="printLayout.paperSize === 'A3'"
          @click="printLayout.paperSize = 'A3'"
        >
          A3
        </button>
      </div>
    </div>
    <div class="export-layout-row">
      <span>方向</span>
      <div class="export-layout-options" role="group" aria-label="纸张方向">
        <button
          type="button"
          :class="{ active: printLayout.orientation === 'landscape' }"
          :aria-pressed="printLayout.orientation === 'landscape'"
          @click="printLayout.orientation = 'landscape'"
        >
          横向
        </button>
        <button
          type="button"
          :class="{ active: printLayout.orientation === 'portrait' }"
          :aria-pressed="printLayout.orientation === 'portrait'"
          @click="printLayout.orientation = 'portrait'"
        >
          纵向
        </button>
      </div>
    </div>
    <small>PDF 导出与快速打印共用</small>
  </div>
</template>
