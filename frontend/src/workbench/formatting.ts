import { errorMessage } from "../api";

export function templateSupportsPDF(content: string): boolean {
  const lines = content.replace(/\r\n?/g, "\n").replace(/^\uFEFF/, "").split("\n");
  if (lines.length < 3 || lines[0]?.trim() !== "---") return false;

  const frontMatterEnd = lines.findIndex(
    (line, index) => index > 0 && line.trim() === "---",
  );
  if (frontMatterEnd < 0) return false;

  let formatIndent = -1;
  let formatChildIndent = -1;
  for (let index = 1; index < frontMatterEnd; index += 1) {
    const line = lines[index] ?? "";
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith("#")) continue;

    const indent = line.length - line.trimStart().length;
    if (formatIndent < 0) {
      const separator = trimmed.indexOf(":");
      if (separator < 0 || trimmed.slice(0, separator).trim() !== "format") {
        continue;
      }
      if (outputFormatsContainPDF(trimmed.slice(separator + 1))) return true;
      formatIndent = indent;
      continue;
    }

    if (indent <= formatIndent) break;
    if (formatChildIndent < 0) formatChildIndent = indent;
    if (indent === formatChildIndent && outputFormatsContainPDF(trimmed)) {
      return true;
    }
  }
  return false;
}

export function outputFormatsContainPDF(value: string): boolean {
  return value
    .replace(/[\[\]{},'"]/g, " ")
    .split(/\s+/)
    .map((field) => field.toLowerCase().replace(/^[-:]+|[-:]+$/g, ""))
    .some((field) => field === "pdf" || field === "typst");
}

export function releaseVersion(value: string | undefined): string {
  if (!value) return "未知";
  return value.startsWith("v") ? value : `v${value}`;
}

export function formatBytes(value: number): string {
  if (!Number.isFinite(value) || value < 0) return "大小未知";
  if (value === 0) return "0 B";
  if (value >= 1024 * 1024) return `${(value / 1024 / 1024).toFixed(1)} MB`;
  if (value >= 1024) return `${Math.round(value / 1024)} KB`;
  return `${value} B`;
}

export function formatReleaseDate(value: string): string {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(date);
}

export function friendlyUpdateError(
  error: unknown,
  action: "check" | "download",
): string {
  const message = errorMessage(error).toLowerCase();
  if (message.includes("checksum")) {
    return "更新包校验失败，请重新下载。";
  }
  if (
    message.includes("has no package") ||
    message.includes("checksums are not available")
  ) {
    return "当前版本暂无可用的安装包，请前往 Release 页面手动下载。";
  }
  if (
    message.includes("timeout") ||
    message.includes("deadline exceeded") ||
    message.includes("timed out")
  ) {
    return "更新服务器响应超时，请检查网络后重试。";
  }
  if (
    message.includes("no such host") ||
    message.includes("connection") ||
    message.includes("network is unreachable") ||
    message.includes("networkerror") ||
    message.includes("tls") ||
    message.includes("proxy") ||
    message.includes("github") ||
    message.includes("http 5")
  ) {
    return "无法连接更新服务器，请检查网络或代理设置后重试。";
  }
  return action === "check"
    ? "检查更新失败，请稍后重试。"
    : "下载更新失败，请稍后重试。";
}
