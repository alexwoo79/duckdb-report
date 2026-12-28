import { reactive, watch } from "vue";

export type PrintPaperSize = "A4" | "A3";
export type PrintOrientation = "landscape" | "portrait";

export interface PrintLayout {
  paperSize: PrintPaperSize;
  orientation: PrintOrientation;
}

const STORAGE_KEY = "duckdb-share-print-layout";

function loadPrintLayout(): PrintLayout {
  const fallback: PrintLayout = {
    paperSize: "A4",
    orientation: "landscape",
  };
  try {
    const parsed = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? "{}") as {
      paperSize?: string;
      orientation?: string;
    };
    return {
      paperSize: parsed.paperSize === "A3" ? "A3" : fallback.paperSize,
      orientation:
        parsed.orientation === "portrait"
          ? "portrait"
          : fallback.orientation,
    };
  } catch {
    return fallback;
  }
}

export const printLayout = reactive<PrintLayout>(loadPrintLayout());

watch(
  () => [printLayout.paperSize, printLayout.orientation] as const,
  ([paperSize, orientation]) => {
    try {
      localStorage.setItem(
        STORAGE_KEY,
        JSON.stringify({ paperSize, orientation }),
      );
    } catch {
      // Storage can be unavailable in restricted embedded browsers.
    }
  },
);
