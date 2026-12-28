<script setup lang="ts">
import { nextTick, ref, watch } from "vue";
import qrcode from "qrcode-generator";
import { backend, errorMessage } from "../api";
import type { Backend } from "../types";

const props = defineProps<{
  url: string;
  name?: string;
}>();

const emit = defineEmits<{
  notice: [value: { kind: "success" | "error"; text: string }];
}>();

const canvas = ref<HTMLCanvasElement | null>(null);
const qrImageUrl = ref("");
const copyBusy = ref(false);
const downloadBusy = ref(false);
let renderSequence = 0;

function safeFilename(value: string): string {
  const normalized = value
    .trim()
    .replace(/[\\/:*?"<>|]+/g, "_")
    .replace(/\s+/g, "_");
  return normalized || "share";
}

async function renderQrCode() {
  const sequence = ++renderSequence;
  await nextTick();
  const target = canvas.value;
  const value = props.url.trim();
  if (!target || !value) {
    qrImageUrl.value = "";
    return;
  }

  const qr = qrcode(0, "M");
  qr.addData(value);
  qr.make();

  const moduleCount = qr.getModuleCount();
  const quietZone = 4;
  const cellSize = Math.max(5, Math.ceil(320 / (moduleCount + quietZone * 2)));
  const size = (moduleCount + quietZone * 2) * cellSize;
  target.width = size;
  target.height = size;
  const context = target.getContext("2d");
  if (!context) {
    throw new Error("无法初始化二维码画布。");
  }

  context.fillStyle = "#ffffff";
  context.fillRect(0, 0, size, size);
  context.fillStyle = "#111827";
  for (let row = 0; row < moduleCount; row += 1) {
    for (let column = 0; column < moduleCount; column += 1) {
      if (!qr.isDark(row, column)) continue;
      context.fillRect(
        (column + quietZone) * cellSize,
        (row + quietZone) * cellSize,
        cellSize,
        cellSize,
      );
    }
  }
  if (sequence === renderSequence) {
    qrImageUrl.value = target.toDataURL("image/png");
  }
}

function canvasToBlob(target: HTMLCanvasElement): Promise<Blob> {
  return new Promise((resolve, reject) => {
    target.toBlob((blob) => {
      if (blob) resolve(blob);
      else reject(new Error("无法生成二维码图片。"));
    }, "image/png");
  });
}

async function copyShareLinkFallback() {
  const runtime = window.runtime as
    | {
        ClipboardSetText?: (text: string) => Promise<boolean>;
      }
    | undefined;
  if (runtime?.ClipboardSetText && (await runtime.ClipboardSetText(props.url))) {
    return;
  }
  if (navigator.clipboard?.writeText) {
    await navigator.clipboard.writeText(props.url);
    return;
  }
  const area = document.createElement("textarea");
  area.value = props.url;
  area.style.position = "fixed";
  area.style.opacity = "0";
  document.body.appendChild(area);
  area.select();
  const copied = document.execCommand("copy");
  area.remove();
  if (!copied) throw new Error("当前环境无法写入剪贴板。");
}

async function copyQrCode() {
  if (copyBusy.value) return;
  copyBusy.value = true;
  try {
    await renderQrCode();
    const target = canvas.value;
    if (!target) throw new Error("二维码尚未生成。");
    if (
      navigator.clipboard?.write &&
      typeof ClipboardItem !== "undefined"
    ) {
      try {
        const blob = await canvasToBlob(target);
        await navigator.clipboard.write([
          new ClipboardItem({ "image/png": blob }),
        ]);
        emit("notice", {
          kind: "success",
          text: "二维码图片已复制到剪贴板。",
        });
        return;
      } catch {
        // Fall through to copying the share URL when image clipboard is unavailable.
      }
    }
    await copyShareLinkFallback();
    emit("notice", {
      kind: "success",
      text: "已复制分享链接；当前环境不支持直接复制二维码图片。",
    });
  } catch (caught) {
    emit("notice", {
      kind: "error",
      text: caught instanceof Error ? caught.message : "复制二维码失败。",
    });
  } finally {
    copyBusy.value = false;
  }
}

async function downloadQrCode() {
  if (downloadBusy.value) return;
  downloadBusy.value = true;
  try {
    await renderQrCode();
    if (!qrImageUrl.value) throw new Error("二维码尚未生成。");
    const filename = `${safeFilename(props.name ?? "share")}-分享二维码.png`;
    let app: Backend | null = null;
    try {
      app = backend();
    } catch {
      app = null;
    }
    if (app && typeof app.SaveShareQRCode === "function") {
      const marker = ";base64,";
      const markerIndex = qrImageUrl.value.indexOf(marker);
      if (markerIndex < 0) throw new Error("无法编码二维码图片。");
      const path = await app.SaveShareQRCode(
        filename,
        qrImageUrl.value.slice(markerIndex + marker.length),
      );
      if (path) {
        emit("notice", {
          kind: "success",
          text: `二维码 PNG 图片已保存到：${path}`,
        });
      }
      return;
    }
    const anchor = document.createElement("a");
    anchor.href = qrImageUrl.value;
    anchor.download = filename;
    document.body.appendChild(anchor);
    anchor.click();
    anchor.remove();
    emit("notice", {
      kind: "success",
      text: "二维码 PNG 图片已交给浏览器下载。",
    });
  } catch (caught) {
    emit("notice", {
      kind: "error",
      text: errorMessage(caught) || "保存二维码失败。",
    });
  } finally {
    downloadBusy.value = false;
  }
}

watch(
  () => props.url,
  () => {
    void renderQrCode();
  },
  { immediate: true, flush: "post" },
);
</script>

<template>
  <div class="share-qr-panel">
    <canvas
      ref="canvas"
      class="share-qr-canvas"
      width="160"
      height="160"
      role="img"
      :aria-label="`${name || '分享'}链接二维码`"
    ></canvas>
    <div class="share-qr-copy">
      <strong>局域网扫码访问</strong>
      <small>
        同一局域网内的手机或平板可直接扫码打开；二维码绑定当前接收人链接。
      </small>
      <div class="share-qr-actions">
        <button
          type="button"
          class="ghost-button small"
          :disabled="copyBusy"
          @click="copyQrCode"
        >
          {{ copyBusy ? "复制中…" : "复制二维码" }}
        </button>
        <button
          type="button"
          class="text-button"
          :disabled="downloadBusy"
          @click="downloadQrCode"
        >
          {{ downloadBusy ? "保存中…" : "下载二维码" }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.share-qr-panel {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 12px 0;
  padding: 10px;
  border: 1px solid var(--border);
  border-radius: 10px;
  color: #18232c;
  background: #ffffff;
}

.share-qr-canvas {
  width: 132px;
  height: 132px;
  flex: 0 0 auto;
  border: 1px solid #dfe7ec;
  border-radius: 6px;
  background: #ffffff;
  image-rendering: pixelated;
}

.share-qr-copy {
  min-width: 0;
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 5px;
}

.share-qr-copy strong {
  color: #18232c;
  font-size: calc(12px * var(--ui-font-scale));
}

.share-qr-copy small {
  color: #60707b;
  font-size: calc(10px * var(--ui-font-scale));
  line-height: 1.5;
}

.share-qr-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
  margin-top: 4px;
}
</style>
