import type { PrintLayout } from "./printLayout";

export interface PrintableTableOptions {
  title: string;
  subtitle?: string;
  columns: string[];
  rows: string[][];
  summaryRow?: string[];
  layout?: PrintLayout;
}

function escapeHTML(value: string): string {
  return value
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

function buildPrintMarkup(options: PrintableTableOptions): string {
  const headers = options.columns
    .map((column) => `<th scope="col">${escapeHTML(column)}</th>`)
    .join("");
  const body =
    options.rows.length > 0
      ? options.rows
          .map(
            (row) =>
              `<tr>${row
                .map((value) => `<td>${escapeHTML(value)}</td>`)
                .join("")}</tr>`,
          )
          .join("")
      : `<tr><td colspan="${Math.max(1, options.columns.length)}" class="empty">没有符合条件的数据</td></tr>`;
  const summary =
    options.summaryRow && options.summaryRow.length === options.columns.length
      ? `<tbody class="share-print-summary"><tr class="summary-row">${options.summaryRow
          .map((value) => `<td>${escapeHTML(value)}</td>`)
          .join("")}</tr></tbody>`
      : "";
  return `
    <article class="share-print-sheet">
      <header class="share-print-head">
        <span>DUCKDB REPORT</span>
        <h1>${escapeHTML(options.title)}</h1>
        ${options.subtitle ? `<p>${escapeHTML(options.subtitle)}</p>` : ""}
      </header>
      <table class="share-print-table">
        <thead><tr>${headers}</tr></thead>
        <tbody>${body}</tbody>
        ${summary}
      </table>
      <footer>由 DuckDB Report 只读分享生成 · ${escapeHTML(
        new Date().toLocaleString("zh-CN"),
      )}</footer>
    </article>
  `;
}

export function printTable(options: PrintableTableOptions): void {
  for (const existing of document.querySelectorAll(".share-print-root")) {
    existing.remove();
  }
  document.body.classList.remove("share-printing-table");
  document.getElementById("share-print-page-rule")?.remove();

  const layout = options.layout ?? {
    paperSize: "A4",
    orientation: "landscape",
  };
  const pageStyle = document.createElement("style");
  pageStyle.id = "share-print-page-rule";
  pageStyle.textContent = `@page { size: ${layout.paperSize} ${layout.orientation}; margin: 10mm; }`;
  document.head.appendChild(pageStyle);

  const root = document.createElement("section");
  root.className = "share-print-root";
  root.setAttribute("aria-hidden", "true");
  root.innerHTML = buildPrintMarkup(options);
  document.body.appendChild(root);
  document.body.classList.add("share-printing-table");

  let cleaned = false;
  const cleanup = () => {
    if (cleaned) return;
    cleaned = true;
    document.body.classList.remove("share-printing-table");
    root.remove();
    pageStyle.remove();
    window.removeEventListener("afterprint", cleanup);
  };
  window.addEventListener("afterprint", cleanup);
  window.setTimeout(cleanup, 60_000);
  window.print();
}
