<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { backend, errorMessage } from "../api";
import type {
  RunInfo,
  QueryPage,
  Share,
  ShareDatasetCandidate,
  ShareRecipient,
  ShareRecipientLink,
  ShareState,
} from "../types";
import AppIcon from "./AppIcon.vue";
import ShareLinkQRCode from "./ShareLinkQRCode.vue";

const props = defineProps<{
  runs: RunInfo[];
  queryPages: QueryPage[];
  activeRunId: string;
  refreshRuns: () => Promise<void>;
}>();

const state = ref<ShareState | null>(null);
const loading = ref(true);
const refreshingPage = ref(false);
const busy = ref<
  | ""
  | "service"
  | "save"
  | "inspect"
  | "recipient"
  | "refresh"
  | "delete"
  | "link"
  | "toggle"
>("");
const error = ref("");
const feedback = ref("");
const interfaceAddress = ref("");
const port = ref(41735);
const keepAwake = ref(true);
const powerBusy = ref(false);

const editingId = ref("");
const shareName = ref("");
const runId = ref("");
const passwordEnabled = ref(false);
const password = ref("");
const candidates = ref<ShareDatasetCandidate[]>([]);
const selectedKeys = ref<string[]>([]);
const selectedQueryIds = ref<string[]>([]);
const inspectedRunId = ref("");
const sourceReportRenderedAt = ref("");
const sourceDataSnapshotAt = ref("");
const sourceCatalog = ref("");

const recipientName = ref("");
const recipientExpires = ref("");
const recipientAllowlist = ref("");
const lastLink = ref<ShareRecipientLink | null>(null);
const recipientNotice = ref<{ kind: "success" | "error"; text: string } | null>(null);
const pendingRecipientAction = ref<{
  id: string;
  kind: "stop" | "rotate" | "delete";
} | null>(null);
const deleteConfirmOpen = ref(false);
const bulkDeleteConfirmOpen = ref(false);

let stopShareEvents: (() => void) | undefined;
let inspectSequence = 0;
let pendingRunSourceRefresh = false;

const htmlRuns = computed(() =>
  props.runs.filter((run) => Boolean(run.htmlPath)),
);
const currentShare = computed<Share | null>(() => {
  if (!editingId.value) return null;
  return state.value?.shares.find((share) => share.id === editingId.value) ?? null;
});
const passwordValidationMessage = computed(() => {
  if (!passwordEnabled.value) return "";
  if (!password.value && currentShare.value?.passwordProtected) return "";
  if (!password.value.trim()) return "请输入访问密码。";
  const length = Array.from(password.value).length;
  if (length < 6) return "访问密码至少需要 6 个字符。";
  if (length > 128) return "访问密码不能超过 128 个字符。";
  return "";
});
const inactiveRecipientCount = computed(
  () =>
    currentShare.value?.recipients.filter(
      (recipient) => recipient.status !== "active",
    ).length ?? 0,
);
const running = computed(() => Boolean(state.value?.running));
const waitingForNetwork = computed(
  () => Boolean(state.value?.desiredRunning) && !running.value,
);
const serviceStatusLabel = computed(() => {
  if (running.value) return "服务运行中";
  if (waitingForNetwork.value) return "等待网络恢复";
  return "服务未启动";
});
const serviceBusy = computed(() => busy.value === "service");
const recipientExpiryMin = computed(() => {
  const date = new Date(Date.now() + 10 * 60 * 1000);
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60000);
  return local.toISOString().slice(0, 16);
});

function datasetKey(dataset: {
  catalog?: string;
  schema: string;
  name: string;
}): string {
  return `${dataset.catalog ?? ""}\u0000${dataset.schema}\u0000${dataset.name}`;
}

function applyState(next: ShareState) {
  state.value = next;
  keepAwake.value = next.keepAwake;
  const hasSelected = next.interfaces.some(
    (candidate) => candidate.address === interfaceAddress.value,
  );
  if (!hasSelected) {
    interfaceAddress.value =
      next.interfaceAddress || next.interfaces[0]?.address || "";
  }
  if (next.running) {
    port.value = next.port;
  } else if (!port.value) {
    port.value = next.port || 41735;
  }
}

async function onKeepAwakeChange(event: Event) {
  const target = event.target as HTMLInputElement | null;
  if (!target || powerBusy.value) return;
  powerBusy.value = true;
  error.value = "";
  try {
    applyState(await backend().SetShareKeepAwake(target.checked));
  } catch (caught) {
    keepAwake.value = state.value?.keepAwake ?? !target.checked;
    error.value = errorMessage(caught);
  } finally {
    powerBusy.value = false;
  }
}

async function loadState(showLoading = false) {
  if (showLoading) loading.value = true;
  try {
    applyState(await backend().GetShareState());
  } catch (caught) {
    error.value = errorMessage(caught);
  } finally {
    loading.value = false;
  }
}

function resetRecipientForm() {
  recipientName.value = "";
  recipientExpires.value = "";
  recipientAllowlist.value = "";
}

function onPasswordEnabledChange() {
  if (!passwordEnabled.value) password.value = "";
}

async function newShare() {
  editingId.value = "";
  shareName.value = "数据分享";
  passwordEnabled.value = false;
  password.value = "";
  const preferred =
    htmlRuns.value.find((run) => run.id === props.activeRunId)?.id ??
    htmlRuns.value[0]?.id ??
    "";
  runId.value = preferred;
  candidates.value = [];
  selectedKeys.value = [];
  selectedQueryIds.value = [];
  inspectedRunId.value = "";
  sourceReportRenderedAt.value = "";
  sourceDataSnapshotAt.value = "";
  sourceCatalog.value = "";
  lastLink.value = null;
  recipientNotice.value = null;
  pendingRecipientAction.value = null;
  deleteConfirmOpen.value = false;
  bulkDeleteConfirmOpen.value = false;
  error.value = "";
  feedback.value = "";
  resetRecipientForm();
  await inspectRun([]);
}

async function editShare(share: Share) {
  editingId.value = share.id;
  shareName.value = share.name;
  runId.value = share.runId;
  passwordEnabled.value = share.passwordProtected;
  password.value = "";
  candidates.value = [];
  selectedQueryIds.value = share.queries.map((query) => query.id);
  sourceReportRenderedAt.value = "";
  sourceDataSnapshotAt.value = "";
  lastLink.value = null;
  recipientNotice.value = null;
  pendingRecipientAction.value = null;
  deleteConfirmOpen.value = false;
  bulkDeleteConfirmOpen.value = false;
  error.value = "";
  feedback.value = "";
  resetRecipientForm();
  const preselected = share.datasets.map((dataset) => ({
    catalog: dataset.catalog ?? "",
    schema: dataset.schema ?? "main",
    name: dataset.name ?? dataset.label,
  }));
  await inspectRun(preselected);
}

async function selectShareById(id: string) {
  if (!id) {
    await newShare();
    return;
  }
  const share = state.value?.shares.find((candidate) => candidate.id === id);
  if (share) await editShare(share);
}

async function inspectRun(
  preselect?: Array<{ catalog?: string; schema: string; name: string }>,
) {
  const sequence = ++inspectSequence;
  const targetRun = runId.value;
  candidates.value = [];
  inspectedRunId.value = "";
  sourceReportRenderedAt.value = "";
  sourceDataSnapshotAt.value = "";
  sourceCatalog.value = "";
  busy.value = "inspect";
  error.value = "";
  try {
    const info = targetRun
      ? await backend().InspectShareSource(targetRun)
      : await backend().InspectWorkspaceShareSource();
    if (sequence !== inspectSequence || runId.value !== targetRun) return;
    candidates.value = info.datasets;
    inspectedRunId.value = targetRun || "workspace";
    sourceReportRenderedAt.value = info.reportRenderedAt || "";
    sourceDataSnapshotAt.value = info.dataSnapshotAt || "";
    sourceCatalog.value = info.currentCatalog || "";
    const available = new Set(info.datasets.map(datasetKey));
    if (preselect) {
      selectedKeys.value = preselect.flatMap((dataset) => {
        const catalog = dataset.catalog || info.currentCatalog || "";
        const key = datasetKey({
          catalog,
          schema: dataset.schema,
          name: dataset.name,
        });
        return available.has(key) ? [key] : [];
      });
    } else {
      selectedKeys.value = selectedKeys.value.filter((key) => available.has(key));
    }
    if (info.datasets.length === 0) {
      error.value = targetRun
        ? "当前工作库中没有可分享的数据表，仍可只分享 HTML 报告。"
        : "当前工作库中没有可分享的数据表。";
    }
  } catch (caught) {
    if (sequence !== inspectSequence || runId.value !== targetRun) return;
    error.value = errorMessage(caught);
  } finally {
    if (sequence === inspectSequence && busy.value === "inspect") busy.value = "";
  }
}

async function onRunChange() {
  selectedKeys.value = [];
  inspectedRunId.value = "";
  await inspectRun([]);
}

async function refreshSharePage() {
  if (refreshingPage.value) return;
  refreshingPage.value = true;
  pendingRunSourceRefresh = false;
  error.value = "";
  feedback.value = "";
  try {
    await props.refreshRuns();
    await loadState();
    await inspectRun();
  } catch (caught) {
    error.value = errorMessage(caught);
  } finally {
    refreshingPage.value = false;
  }
}

async function startService() {
  if (!interfaceAddress.value) {
    error.value = "没有发现可用的局域网 IPv4 地址。";
    return;
  }
  busy.value = "service";
  error.value = "";
  feedback.value = "";
  try {
    const next = await backend().StartShareService({
      interfaceAddress: interfaceAddress.value,
      port: Number(port.value),
    });
    applyState(next);
    feedback.value = `分享服务已启动：${next.baseUrl}`;
  } catch (caught) {
    error.value = errorMessage(caught);
    await loadState();
  } finally {
    busy.value = "";
  }
}

async function stopService() {
  busy.value = "service";
  error.value = "";
  feedback.value = "";
  try {
    applyState(await backend().StopShareService());
    feedback.value = "分享服务已停止，局域网访问链接暂时不可用。";
  } catch (caught) {
    error.value = errorMessage(caught);
  } finally {
    busy.value = "";
  }
}

async function saveShare() {
  busy.value = "save";
  error.value = "";
  feedback.value = "";
  try {
    if (passwordValidationMessage.value) {
      throw new Error(passwordValidationMessage.value);
    }
    const datasets = candidates.value
      .filter((dataset) => selectedKeys.value.includes(datasetKey(dataset)))
      .map((dataset) => ({
        catalog: dataset.catalog,
        schema: dataset.schema,
        name: dataset.name,
      }));
    if (!runId.value && datasets.length === 0 && selectedQueryIds.value.length === 0) {
      throw new Error("请选择报告、查询页面或至少勾选一个数据表。");
    }
    const saved = await backend().SaveShare({
      id: editingId.value,
      name: shareName.value.trim(),
      runId: runId.value,
      passwordEnabled: passwordEnabled.value,
      password: passwordEnabled.value ? password.value : "",
      datasets,
      queryIds: selectedQueryIds.value,
    });
    editingId.value = saved.id;
    shareName.value = saved.name;
    sourceReportRenderedAt.value = saved.reportRenderedAt || "";
    sourceDataSnapshotAt.value = saved.dataUpdatedAt || "";
    passwordEnabled.value = saved.passwordProtected;
    password.value = "";
    await loadState();
    feedback.value = `“${saved.name}”已保存，${saved.reportFile ? "含报告" : "无报告"}，包含 ${saved.datasets.length} 个数据表、${saved.queries.length} 个查询页面${
      saved.passwordProtected ? "，已启用访问密码" : ""
    }。`;
  } catch (caught) {
    error.value = errorMessage(caught);
  } finally {
    busy.value = "";
  }
}

async function refreshData() {
  const share = currentShare.value;
  if (!share) return;
  busy.value = "refresh";
  error.value = "";
  feedback.value = "";
  try {
    const refreshed = await backend().RefreshShareData(share.id);
    sourceDataSnapshotAt.value = refreshed.dataUpdatedAt || sourceDataSnapshotAt.value;
    await loadState();
    await inspectRun();
    feedback.value = `已从当前工作库刷新 ${refreshed.datasets.length} 个数据表，报告 HTML 保持不变。`;
  } catch (caught) {
    error.value = errorMessage(caught);
  } finally {
    busy.value = "";
  }
}

function requestDeleteShare() {
  deleteConfirmOpen.value = true;
  recipientNotice.value = null;
}

function cancelDeleteShare() {
  deleteConfirmOpen.value = false;
}

async function deleteShare() {
  const share = currentShare.value;
  if (!share) return;
  busy.value = "delete";
  error.value = "";
  feedback.value = "";
  deleteConfirmOpen.value = false;
  try {
    await backend().DeleteShare(share.id);
    await loadState();
    await newShare();
    feedback.value = "分享已删除。";
  } catch (caught) {
    const message = errorMessage(caught);
    error.value = message;
    recipientNotice.value = { kind: "error", text: message };
  } finally {
    busy.value = "";
  }
}

async function addRecipient() {
  const share = currentShare.value;
  if (!share || !running.value) return;
  busy.value = "recipient";
  error.value = "";
  feedback.value = "";
  try {
    let expiresAt = "";
    if (recipientExpires.value) {
      const parsed = new Date(recipientExpires.value);
      if (Number.isNaN(parsed.getTime())) {
        throw new Error("访问有效期格式无效。");
      }
      expiresAt = parsed.toISOString();
    }
    const allowedCidrs = recipientAllowlist.value
      .split(/[\s,，]+/)
      .map((value) => value.trim())
      .filter(Boolean);
    const link = await backend().AddShareRecipient({
      shareId: share.id,
      name: recipientName.value.trim(),
      expiresAt,
      allowedCidrs,
    });
    lastLink.value = link;
    resetRecipientForm();
    await loadState();
    feedback.value = "新的接收人链接已生成，可在接收人列表中再次复制。";
    recipientNotice.value = {
      kind: "success",
      text: "新的分享链接已生成，可在下方列表再次复制。",
    };
  } catch (caught) {
    const message = errorMessage(caught);
    error.value = message;
    recipientNotice.value = { kind: "error", text: message };
  } finally {
    busy.value = "";
  }
}

async function revokeRecipient(recipient: ShareRecipient) {
  const share = currentShare.value;
  if (!share || recipient.status === "revoked") return;
  busy.value = "recipient";
  error.value = "";
  feedback.value = "";
  recipientNotice.value = null;
  pendingRecipientAction.value = null;
  try {
    await backend().RevokeShareRecipient({
      shareId: share.id,
      recipientId: recipient.id,
    });
    if (lastLink.value?.recipientId === recipient.id) {
      lastLink.value = null;
    }
    await loadState();
    feedback.value = `${recipient.name} 的分享链接已立即停止。`;
    recipientNotice.value = {
      kind: "success",
      text: `${recipient.name} 的分享链接已停止，其他接收人不受影响。`,
    };
  } catch (caught) {
    const message = errorMessage(caught);
    error.value = message;
    recipientNotice.value = { kind: "error", text: message };
  } finally {
    busy.value = "";
  }
}

async function restoreRecipient(recipient: ShareRecipient) {
  const share = currentShare.value;
  if (!share || recipient.status !== "revoked") return;
  busy.value = "recipient";
  error.value = "";
  feedback.value = "";
  recipientNotice.value = null;
  pendingRecipientAction.value = null;
  try {
    await backend().RestoreShareRecipient(share.id, recipient.id);
    await loadState();
    const availability = !running.value
      ? "，启动分享服务后生效"
      : share.disabled
        ? "，恢复此分享后生效"
        : "，原链接已重新生效";
    feedback.value = `已恢复 ${recipient.name} 的个人链接${availability}。`;
    recipientNotice.value = { kind: "success", text: feedback.value };
  } catch (caught) {
    const message = errorMessage(caught);
    error.value = message;
    recipientNotice.value = { kind: "error", text: message };
  } finally {
    busy.value = "";
  }
}

async function writeClipboard(value: string) {
  const runtime = window.runtime as
    | {
        ClipboardSetText?: (text: string) => Promise<boolean>;
      }
    | undefined;
  if (runtime?.ClipboardSetText) {
    const copied = await runtime.ClipboardSetText(value);
    if (copied) return;
  }
  if (navigator.clipboard?.writeText) {
    await navigator.clipboard.writeText(value);
    return;
  }
  const area = document.createElement("textarea");
  area.value = value;
  area.style.position = "fixed";
  area.style.opacity = "0";
  document.body.appendChild(area);
  area.select();
  const copied = document.execCommand("copy");
  area.remove();
  if (!copied) throw new Error("复制失败");
}

async function copyLink() {
  if (!lastLink.value) return;
  try {
    await writeClipboard(lastLink.value.url);
    feedback.value = "分享链接已复制。";
    recipientNotice.value = { kind: "success", text: "分享链接已复制到剪贴板。" };
  } catch {
    error.value = "无法自动复制，请手动选择链接文本。";
    recipientNotice.value = {
      kind: "error",
      text: "无法自动复制，请选中上方链接文本手动复制。",
    };
  }
}

async function copyRecipientLink(recipient: ShareRecipient) {
  const share = currentShare.value;
  if (!share) return;
  busy.value = "link";
  error.value = "";
  feedback.value = "";
  recipientNotice.value = null;
  pendingRecipientAction.value = null;
  try {
    const link = await backend().GetShareRecipientLink(share.id, recipient.id);
    lastLink.value = link;
    await writeClipboard(link.url);
    feedback.value = `已读取并复制 ${recipient.name} 的分享链接。`;
    recipientNotice.value = {
      kind: "success",
      text: `已读取并复制 ${recipient.name} 的分享链接。`,
    };
  } catch (caught) {
    const message = errorMessage(caught);
    error.value = message;
    recipientNotice.value = { kind: "error", text: message };
  } finally {
    busy.value = "";
  }
}

function handleQrNotice(notice: {
  kind: "success" | "error";
  text: string;
}) {
  recipientNotice.value = notice;
  if (notice.kind === "success") feedback.value = notice.text;
  else error.value = notice.text;
}

function requestRecipientAction(
  recipient: ShareRecipient,
  kind: "stop" | "rotate" | "delete",
) {
  recipientNotice.value = null;
  pendingRecipientAction.value = { id: recipient.id, kind };
}

function cancelRecipientAction() {
  pendingRecipientAction.value = null;
}

function pendingActionDescription(kind?: "stop" | "rotate" | "delete"): string {
  if (kind === "stop") return "停止后链接立即失效";
  if (kind === "rotate") return "重建后旧链接立即失效";
  return "删除后无法恢复";
}

function pendingActionConfirmLabel(kind?: "stop" | "rotate" | "delete"): string {
  if (kind === "stop") return "确认停止";
  if (kind === "rotate") return "确认重建";
  return "确认删除";
}

async function deleteRecipientRecord(recipient: ShareRecipient) {
  const share = currentShare.value;
  if (!share) return;
  busy.value = "recipient";
  error.value = "";
  feedback.value = "";
  recipientNotice.value = null;
  pendingRecipientAction.value = null;
  try {
    await backend().DeleteShareRecipient(share.id, recipient.id);
    if (lastLink.value?.recipientId === recipient.id) lastLink.value = null;
    await loadState();
    feedback.value = `已删除 ${recipient.name} 的停用链接记录。`;
    recipientNotice.value = {
      kind: "success",
      text: `${recipient.name} 的停用链接记录已删除。`,
    };
  } catch (caught) {
    const message = errorMessage(caught);
    error.value = message;
    recipientNotice.value = { kind: "error", text: message };
  } finally {
    busy.value = "";
  }
}

async function confirmPendingRecipientAction(recipient: ShareRecipient) {
  const action = pendingRecipientAction.value;
  if (!action) return;
  if (action.kind === "stop") {
    await revokeRecipient(recipient);
  } else if (action.kind === "rotate") {
    await rotateRecipientLink(recipient);
  } else {
    await deleteRecipientRecord(recipient);
  }
}

function requestBulkDelete() {
  bulkDeleteConfirmOpen.value = true;
  recipientNotice.value = null;
  pendingRecipientAction.value = null;
}

function cancelBulkDelete() {
  bulkDeleteConfirmOpen.value = false;
}

async function deleteInactiveRecipients() {
  const share = currentShare.value;
  if (!share) return;
  const inactiveIDs = new Set(
    share.recipients
      .filter((recipient) => recipient.status !== "active")
      .map((recipient) => recipient.id),
  );
  busy.value = "recipient";
  error.value = "";
  feedback.value = "";
  recipientNotice.value = null;
  bulkDeleteConfirmOpen.value = false;
  pendingRecipientAction.value = null;
  try {
    const removed = await backend().DeleteInactiveShareRecipients(share.id);
    if (lastLink.value && inactiveIDs.has(lastLink.value.recipientId)) {
      lastLink.value = null;
    }
    await loadState();
    feedback.value = `已清理 ${removed} 条已停用或已过期的个人链接。`;
    recipientNotice.value = { kind: "success", text: feedback.value };
  } catch (caught) {
    const message = errorMessage(caught);
    error.value = message;
    recipientNotice.value = { kind: "error", text: message };
  } finally {
    busy.value = "";
  }
}

async function rotateRecipientLink(recipient: ShareRecipient) {
  const share = currentShare.value;
  if (!share) return;
  busy.value = "link";
  error.value = "";
  feedback.value = "";
  recipientNotice.value = null;
  pendingRecipientAction.value = null;
  try {
    const link = await backend().RotateShareRecipientToken(
      share.id,
      recipient.id,
    );
    lastLink.value = link;
    await writeClipboard(link.url);
    await loadState();
    feedback.value = `${recipient.name} 的新分享链接已生成并复制，旧链接已失效。`;
    recipientNotice.value = {
      kind: "success",
      text: `${recipient.name} 的新链接已生成并复制，旧链接已失效。`,
    };
  } catch (caught) {
    const message = errorMessage(caught);
    error.value = message;
    recipientNotice.value = { kind: "error", text: message };
  } finally {
    busy.value = "";
  }
}

async function setShareEnabled(enabled: boolean) {
  const share = currentShare.value;
  if (!share) return;
  busy.value = "toggle";
  error.value = "";
  feedback.value = "";
  recipientNotice.value = null;
  try {
    await backend().SetShareEnabled(share.id, enabled);
    if (state.value) {
      state.value = {
        ...state.value,
        shares: state.value.shares.map((candidate) =>
          candidate.id === share.id
            ? { ...candidate, disabled: !enabled }
            : candidate,
        ),
      };
    }
    await loadState();
    feedback.value = enabled
      ? `已恢复“${share.name}”，原有效链接重新可用。`
      : `已停止“${share.name}”，该分享的链接暂时失效，其他分享不受影响。`;
    recipientNotice.value = { kind: "success", text: feedback.value };
  } catch (caught) {
    const message = errorMessage(caught);
    error.value = message;
    recipientNotice.value = { kind: "error", text: message };
  } finally {
    busy.value = "";
  }
}

function openLink() {
  if (!lastLink.value) return;
  const runtime = window.runtime as
    | { BrowserOpenURL?: (url: string) => void }
    | undefined;
  if (runtime?.BrowserOpenURL) {
    runtime.BrowserOpenURL(lastLink.value.url);
  } else {
    void copyLink();
  }
}

function selectLinkText(event: FocusEvent) {
  const target = event.target;
  if (target instanceof HTMLTextAreaElement) target.select();
}

function formatDate(value?: string): string {
  if (!value) return "长期有效";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  }).format(date);
}

function recipientStatus(recipient: ShareRecipient): string {
  if (recipient.status === "revoked") return "已停用";
  if (recipient.status === "expired") return "已过期";
  return "有效";
}

watch(
  () => props.runs,
  () => {
    if (refreshingPage.value) return;
    if (busy.value) {
      pendingRunSourceRefresh = true;
      return;
    }
    void inspectRun();
  },
);

watch(busy, (next) => {
  if (next || !pendingRunSourceRefresh || refreshingPage.value) return;
  pendingRunSourceRefresh = false;
  void inspectRun();
});

onMounted(async () => {
  stopShareEvents = window.runtime?.EventsOn<ShareState>(
    "share:stateChanged",
    (next) => applyState(next),
  );
  await loadState(true);
  const share = state.value?.shares[0];
  if (share) {
    await editShare(share);
  } else {
    await newShare();
  }
});

onBeforeUnmount(() => {
  stopShareEvents?.();
});
</script>

<template>
  <div class="share-page">
    <header class="page-head compact-head share-page-head">
      <div>
        <span class="eyebrow">LAN SHARE</span>
        <h1>局域网分享</h1>
        <p>集中管理监听服务、分享内容和接收人访问链接。</p>
      </div>
      <div class="page-actions">
        <span
          class="share-status"
          :class="{ running, waiting: waitingForNetwork }"
        >
          {{ serviceStatusLabel }}
        </span>
        <button
          type="button"
          class="ghost-button"
          :disabled="serviceBusy || refreshingPage"
          @click="refreshSharePage"
        >
          <AppIcon name="refresh" :size="14" />
          {{ refreshingPage ? "正在刷新…" : "刷新状态" }}
        </button>
      </div>
    </header>

    <div v-if="loading" class="share-loading">正在读取分享状态…</div>
    <div v-else class="share-page-body">
      <div class="share-side-column">
        <section class="share-card share-service-card">
            <div class="share-card-title">
              <div>
                <span class="share-section-kicker">01 · 服务</span>
                <strong>局域网监听</strong>
              </div>
              <span
                class="share-status"
                :class="{ running, waiting: waitingForNetwork }"
              >
                {{ running ? "运行中" : waitingForNetwork ? "等待网络" : "未启动" }}
              </span>
            </div>

            <div class="share-grid two">
              <label>
                <span>局域网网卡</span>
                <select v-model="interfaceAddress" :disabled="running || serviceBusy">
                  <option v-if="!state?.interfaces.length" value="">未发现局域网 IPv4</option>
                  <option
                    v-for="candidate in state?.interfaces ?? []"
                    :key="candidate.address"
                    :value="candidate.address"
                  >
                    {{ candidate.label }}
                  </option>
                </select>
              </label>
              <label>
                <span>端口</span>
                <input
                  v-model.number="port"
                  type="number"
                  min="1024"
                  max="65535"
                  :disabled="running || serviceBusy"
                />
              </label>
            </div>

            <div v-if="running" class="share-running-url">
              <span>局域网地址</span>
              <code>{{ state?.baseUrl }}</code>
            </div>
            <div v-if="running" class="share-power-status">
              <span>防休眠状态</span>
              <strong :class="{ active: state?.sleepPrevented }">
                {{
                  state?.sleepPrevented
                    ? "已阻止系统自动休眠"
                    : state?.powerError
                      ? "未能阻止自动休眠"
                      : "未启用"
                }}
              </strong>
            </div>
            <p v-if="state?.lastError" class="share-inline-warning">{{ state.lastError }}</p>
            <p class="share-hint">
              服务只绑定所选局域网 IP，不提供公网发布。唤醒或网络恢复后会自动重连；手动睡眠、合盖或退出应用仍会中断访问。
            </p>
            <div class="share-actions-row">
              <button
                v-if="!running"
                type="button"
                class="primary-button"
                :disabled="serviceBusy || !state?.interfaces.length"
                @click="startService"
              >
                <AppIcon name="play" :size="14" />
                {{
                  serviceBusy
                    ? "正在启动…"
                    : waitingForNetwork
                      ? "立即重新连接"
                      : "启动分享服务"
                }}
              </button>
              <button
                v-else
                type="button"
                class="ghost-button"
                :disabled="serviceBusy"
                @click="stopService"
              >
                {{ serviceBusy ? "正在停止…" : "停止分享服务" }}
              </button>
            </div>
            <div
              class="share-password-panel share-power-panel"
              :class="{ enabled: keepAwake && running }"
            >
              <label class="share-password-toggle">
                <input
                  :checked="keepAwake"
                  type="checkbox"
                  :disabled="powerBusy"
                  @change="onKeepAwakeChange"
                />
                <span>
                  <strong>分享期间保持电脑唤醒</strong>
                  <small>
                    阻止系统空闲休眠，适合持续等待接收人访问。接电源时可保持开启，使用电池时请按需关闭。
                  </small>
                </span>
              </label>
              <p v-if="state?.powerError" class="share-inline-warning">
                {{ state.powerError }}
              </p>
            </div>
            <div class="share-password-panel" :class="{ enabled: passwordEnabled }">
              <label class="share-password-toggle">
                <input
                  v-model="passwordEnabled"
                  type="checkbox"
                  @change="onPasswordEnabledChange"
                />
                <span>
                  <strong>访问密码</strong>
                  <small>开启后，打开此分享的 HTML 页面时需先输入密码；报告与数据表同时受保护。</small>
                </span>
              </label>
              <label v-if="passwordEnabled" class="share-field share-password-input">
                <span>
                  {{
                    currentShare?.passwordProtected
                      ? "修改密码（留空则保持原密码）"
                      : "设置访问密码"
                  }}
                </span>
                <input
                  v-model="password"
                  type="password"
                  maxlength="128"
                  autocomplete="new-password"
                  :placeholder="
                    currentShare?.passwordProtected
                      ? '已设置访问密码，留空保持不变'
                      : '至少 6 个字符'
                  "
                />
                <small>密码只会保存为加盐哈希；修改后已有访问会话需重新验证。</small>
              </label>
              <p v-if="passwordValidationMessage" class="share-inline-warning">
                {{ passwordValidationMessage }}
              </p>
              <p v-else class="share-password-save-note">
                修改后点击右侧“{{ editingId ? "更新分享设置" : "保存分享" }}”生效。
              </p>
            </div>
          </section>
        <section class="share-card share-list-card">
          <div class="share-card-title">
            <div>
              <span class="share-section-kicker">02 · 列表</span>
              <strong>已保存分享</strong>
            </div>
            <button type="button" class="text-button" @click="newShare">
              <AppIcon name="plus" :size="13" /> 新建
            </button>
          </div>
          <div v-if="state?.shares.length" class="share-list">
            <button
              v-for="share in state.shares"
              :key="share.id"
              type="button"
              class="share-list-item"
              :class="{ active: editingId === share.id, stopped: share.disabled }"
              @click="selectShareById(share.id)"
            >
              <span>
                <strong>{{ share.name }}</strong>
                <small>
                  {{ share.reportFile ? "含报告" : "无报告" }} ·
                  {{ share.datasets.length }} 个数据表 ·
                  <template v-if="share.queries.length">{{ share.queries.length }} 个查询页面 · </template>
                  {{ share.recipients.length }} 位接收人 ·
                  {{ share.passwordProtected ? "已设密码" : "无密码" }} ·
                  {{ share.disabled ? "已停止" : "运行中" }}
                </small>
              </span>
              <em>{{ share.disabled ? "已停止" : editingId === share.id ? "编辑中" : "打开" }}</em>
            </button>
          </div>
          <div v-else class="share-empty">暂无分享，点击“新建”开始配置。</div>
        </section>
      </div>

      <div class="share-main-column">
        <div v-if="error" class="share-message error">{{ error }}</div>
        <div v-if="feedback" class="share-message success">{{ feedback }}</div>

          <section class="share-card">
            <div class="share-card-title">
              <div>
                <span class="share-section-kicker">03 · 内容</span>
                <strong>报告与数据表</strong>
              </div>
              <div v-if="currentShare" class="share-title-actions">
                <span class="share-item-state" :class="{ stopped: currentShare.disabled }">
                  {{ currentShare.disabled ? "已停止" : "运行中" }}
                </span>
                <button
                  v-if="!currentShare.disabled"
                  type="button"
                  class="ghost-button small"
                  :disabled="busy !== ''"
                  @click="setShareEnabled(false)"
                >
                  {{ busy === "toggle" ? "处理中…" : "停止此分享" }}
                </button>
                <button
                  v-else
                  type="button"
                  class="primary-button small"
                  :disabled="busy !== ''"
                  @click="setShareEnabled(true)"
                >
                  {{ busy === "toggle" ? "处理中…" : "恢复此分享" }}
                </button>
              </div>
            </div>
            <p v-if="currentShare?.disabled" class="share-inline-warning">
              此分享已停止，接收人链接暂时无法访问；其他分享不受影响，可随时恢复。
            </p>

            <div class="share-grid two share-content-meta">
              <label>
                <span>分享名称</span>
                <input v-model="shareName" maxlength="80" placeholder="例如：华东区销售月报" />
              </label>
              <label>
                <span>报告（可选）</span>
                <select v-model="runId" :disabled="busy === 'inspect'" @change="onRunChange">
                  <option value="">不分享报告，仅分享数据表</option>
                  <option v-for="run in htmlRuns" :key="run.id" :value="run.id">
                    {{ run.name || run.id }}
                  </option>
                </select>
              </label>
            </div>
            <p v-if="!runId" class="share-hint">
              未选择报告时，将从当前工作库创建独立数据快照，只分享所选数据表，不包含报告 HTML。
            </p>
            <p v-else class="share-hint">
              所选报告只决定分享的 HTML；下方数据表始终来自当前工作库快照。
            </p>
            <div v-if="runId || sourceDataSnapshotAt || busy === 'inspect'" class="share-source-times">
              <span v-if="runId">
                报告渲染：{{ sourceReportRenderedAt ? formatDate(sourceReportRenderedAt) : "读取中…" }}
              </span>
              <span>
                工作库数据快照：{{ sourceDataSnapshotAt ? formatDate(sourceDataSnapshotAt) : "读取中…" }}
              </span>
            </div>

            <div class="share-dataset-head">
              <span>授权数据表</span>
              <small v-if="busy === 'inspect'">正在读取可分享数据…</small>
              <small v-else-if="inspectedRunId">{{ selectedKeys.length }} / {{ candidates.length }} 已选择</small>
            </div>
            <div v-if="candidates.length" class="share-dataset-list">
              <label v-for="dataset in candidates" :key="datasetKey(dataset)" class="share-dataset-item">
                <input v-model="selectedKeys" type="checkbox" :value="datasetKey(dataset)" />
                <span>
                  <strong>{{ dataset.name }}</strong>
                  <small>{{ dataset.catalog && dataset.catalog !== sourceCatalog ? `${dataset.catalog} · ` : "" }}{{ dataset.schema }} · {{ dataset.columns.length }} 字段 · {{ dataset.type }}</small>
                </span>
              </label>
            </div>
            <div v-else-if="inspectedRunId" class="share-empty">
              {{ runId ? "当前工作库中没有可分享的数据表；仍可只分享 HTML 报告。" : "当前工作库中没有可分享的数据表。" }}
            </div>

            <div class="share-dataset-head">
              <span>查询页面（可选）</span>
              <small>{{ selectedQueryIds.length }} / {{ queryPages.length }} 已选择</small>
            </div>
            <div v-if="queryPages.length" class="share-dataset-list">
              <label v-for="page in queryPages" :key="page.id" class="share-dataset-item">
                <input v-model="selectedQueryIds" type="checkbox" :value="page.id" />
                <span>
                  <strong>{{ page.name }}</strong>
                  <small>{{ page.parameters.length }} 个参数 · 最大 {{ page.maxRows }} 行</small>
                </span>
              </label>
            </div>
            <div v-else class="share-empty">
              尚未配置参数化查询页面；可在“查询”页面中创建。
            </div>

            <div class="share-actions-row">
              <button
                type="button"
                class="primary-button"
                :disabled="
                  busy === 'save' ||
                  busy === 'inspect' ||
                  passwordValidationMessage !== '' ||
                  (!runId && selectedKeys.length === 0 && selectedQueryIds.length === 0)
                "
                @click="saveShare"
              >
                <AppIcon name="save" :size="14" />
                {{ busy === "save" ? "正在准备数据…" : editingId ? "更新分享设置" : "保存分享" }}
              </button>
              <button
                v-if="currentShare"
                type="button"
                class="ghost-button"
                :disabled="busy !== ''"
                @click="refreshData"
              >
                <AppIcon name="refresh" :size="13" />
                {{ busy === "refresh" ? "刷新中…" : "刷新数据快照" }}
              </button>
              <template v-if="currentShare">
                <template v-if="deleteConfirmOpen">
                  <span class="share-confirm-text">删除后所有链接立即失效</span>
                  <button
                    type="button"
                    class="text-button danger-text"
                    :disabled="busy !== ''"
                    @click="deleteShare"
                  >
                    {{ busy === "delete" ? "删除中…" : "确认删除" }}
                  </button>
                  <button
                    type="button"
                    class="text-button"
                    :disabled="busy !== ''"
                    @click="cancelDeleteShare"
                  >
                    取消
                  </button>
                </template>
                <button
                  v-else
                  type="button"
                  class="text-button danger-text"
                  :disabled="busy !== ''"
                  @click="requestDeleteShare"
                >
                  <AppIcon name="trash" :size="13" /> 删除
                </button>
              </template>
            </div>
            <p v-if="currentShare" class="share-hint">
              已保存数据快照：{{ currentShare.dataUpdatedAt ? formatDate(currentShare.dataUpdatedAt) : "未知" }}。
              <template v-if="currentShare.runId">
                当前 HTML 来自报告运行记录；刷新数据会从工作库生成新快照，仅替换可查询数据，不重新渲染报告。
              </template>
              <template v-else>
                当前为纯数据表分享；刷新数据会从工作库重新生成独立快照。
              </template>
              新建表需勾选并点击“更新分享设置”后才会授权。
            </p>
          </section>

          <section v-if="currentShare" class="share-card">
            <div class="share-card-title">
              <div>
                <span class="share-section-kicker">04 · 接收人</span>
                <strong>个人访问链接</strong>
              </div>
              <div class="recipient-card-actions">
                <span class="share-count">{{ currentShare.recipients.length }} 人</span>
                <template v-if="inactiveRecipientCount > 0">
                  <template v-if="bulkDeleteConfirmOpen">
                    <span class="share-confirm-text">
                      清理 {{ inactiveRecipientCount }} 条已停用记录
                    </span>
                    <button
                      type="button"
                      class="text-button danger-text"
                      :disabled="busy === 'recipient'"
                      @click="deleteInactiveRecipients"
                    >
                      {{ busy === "recipient" ? "清理中…" : "确认清理" }}
                    </button>
                    <button
                      type="button"
                      class="text-button"
                      :disabled="busy === 'recipient'"
                      @click="cancelBulkDelete"
                    >
                      取消
                    </button>
                  </template>
                  <button
                    v-else
                    type="button"
                    class="text-button danger-text"
                    :disabled="busy === 'recipient'"
                    @click="requestBulkDelete"
                  >
                    清理已停用 {{ inactiveRecipientCount }}
                  </button>
                </template>
              </div>
            </div>

            <div class="share-grid two">
              <label>
                <span>接收人</span>
                <input v-model="recipientName" maxlength="60" placeholder="姓名或设备说明" />
              </label>
              <label>
                <span>有效期（可选）</span>
                <input v-model="recipientExpires" type="datetime-local" :min="recipientExpiryMin" />
              </label>
            </div>
            <label class="share-field">
              <span>IP 白名单（可选）</span>
              <textarea
                v-model="recipientAllowlist"
                rows="2"
                placeholder="例如 192.168.1.25 或 192.168.1.0/24，用逗号或换行分隔"
              ></textarea>
            </label>
            <div class="share-actions-row">
              <button
                type="button"
                class="primary-button"
                :disabled="
                  busy === 'recipient' ||
                  !running ||
                  currentShare.disabled ||
                  !recipientName.trim()
                "
                @click="addRecipient"
              >
                <AppIcon name="share" :size="14" />
                {{ busy === "recipient" ? "正在生成…" : "生成个人链接" }}
              </button>
              <span v-if="!running" class="share-disabled-note">先启动分享服务</span>
              <span v-else-if="currentShare.disabled" class="share-disabled-note">
                先恢复此分享
              </span>
            </div>

            <div v-if="lastLink" class="share-link-box">
              <div>
                <span>给 {{ lastLink.name }} 的链接</span>
                <small>之后可在下方接收人列表中再次读取或复制此链接。</small>
              </div>
              <textarea readonly :value="lastLink.url" rows="3" @focus="selectLinkText"></textarea>
              <ShareLinkQRCode
                :url="lastLink.url"
                :name="lastLink.name"
                @notice="handleQrNotice"
              />
              <div class="share-actions-row">
                <button type="button" class="ghost-button small" @click="copyLink">复制链接</button>
                <button type="button" class="text-button" @click="openLink">
                  <AppIcon name="external" :size="13" /> 在本机浏览器打开
                </button>
              </div>
            </div>

            <div
              v-if="recipientNotice"
              class="recipient-notice"
              :class="recipientNotice.kind"
              role="status"
            >
              {{ recipientNotice.text }}
            </div>

            <div v-if="currentShare.recipients.length" class="share-recipient-list">
              <div
                v-for="recipient in currentShare.recipients"
                :key="recipient.id"
                class="share-recipient-item"
                :class="{ confirming: pendingRecipientAction?.id === recipient.id }"
              >
                <div>
                  <strong>{{ recipient.name }}</strong>
                  <small>
                    创建 {{ formatDate(recipient.createdAt) }} · 到期 {{ formatDate(recipient.expiresAt) }}
                    <template v-if="recipient.allowedCidrs.length">
                      · 白名单 {{ recipient.allowedCidrs.join("、") }}
                    </template>
                  </small>
                </div>
                <span class="recipient-state" :class="recipient.status">
                  {{ recipientStatus(recipient) }}
                </span>
                <div class="share-recipient-actions">
                  <template
                    v-if="pendingRecipientAction?.id === recipient.id"
                  >
                    <span class="recipient-confirm-text">
                      {{ pendingActionDescription(pendingRecipientAction?.kind) }}
                    </span>
                    <button
                      type="button"
                      class="text-button danger-text"
                      :disabled="busy === 'recipient' || busy === 'link'"
                      @click="confirmPendingRecipientAction(recipient)"
                    >
                      {{ pendingActionConfirmLabel(pendingRecipientAction?.kind) }}
                    </button>
                    <button
                      type="button"
                      class="text-button"
                      :disabled="busy === 'recipient' || busy === 'link'"
                      @click="cancelRecipientAction"
                    >
                      取消
                    </button>
                  </template>
                  <template v-else>
                    <button
                      v-if="recipient.status === 'active' && recipient.recoverable"
                      type="button"
                      class="text-button"
                      :disabled="busy === 'link' || busy === 'recipient'"
                      @click="copyRecipientLink(recipient)"
                    >
                      {{ busy === "link" ? "读取中…" : "复制链接" }}
                    </button>
                    <button
                      v-else-if="recipient.status === 'active'"
                      type="button"
                      class="text-button"
                      :disabled="busy === 'link' || busy === 'recipient'"
                      @click="requestRecipientAction(recipient, 'rotate')"
                    >
                      重建链接
                    </button>
                    <button
                      v-if="recipient.status === 'active'"
                      type="button"
                      class="text-button danger-text"
                      :disabled="busy === 'recipient' || busy === 'link'"
                      @click="requestRecipientAction(recipient, 'stop')"
                    >
                      停止链接
                    </button>
                    <button
                      v-if="recipient.status === 'revoked'"
                      type="button"
                      class="text-button"
                      :disabled="busy === 'recipient' || busy === 'link'"
                      @click="restoreRecipient(recipient)"
                    >
                      恢复链接
                    </button>
                    <button
                      v-if="recipient.status !== 'active'"
                      type="button"
                      class="text-button danger-text"
                      :disabled="busy === 'recipient' || busy === 'link'"
                      @click="requestRecipientAction(recipient, 'delete')"
                    >
                      删除记录
                    </button>
                  </template>
                </div>
              </div>
            </div>
            <div v-else class="share-empty">还没有接收人链接。</div>
          </section>
        </div>
      </div>
    </div>
</template>

<style scoped>
.share-page {
  width: 100%;
  min-width: 0;
}

.share-page-head {
  margin-bottom: 16px;
}

.share-page-head p {
  margin: 5px 0 0;
  color: var(--muted);
  font-size: calc(11px * var(--ui-font-scale));
}

.share-page-body {
  display: grid;
  grid-template-columns: minmax(270px, 300px) minmax(0, 1fr);
  align-items: start;
  gap: 12px;
}

.share-side-column,
.share-main-column {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.share-page .share-card {
  margin-bottom: 0;
  padding: 13px 14px;
  border: 1px solid var(--border);
  border-radius: 12px;
  background: var(--panel);
  box-shadow: var(--shadow-card);
}

.share-loading {
  padding: 72px 22px;
  color: var(--muted);
  text-align: center;
}

.share-main-column .share-message {
  margin-bottom: 0;
}

.share-list {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.share-list-item {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 10px 11px;
  border: 1px solid var(--border);
  border-radius: 9px;
  color: var(--text);
  background: var(--panel-2);
  text-align: left;
}

.share-list-item:hover {
  border-color: var(--border-strong);
}

.share-list-item.active {
  border-color: color-mix(in srgb, var(--blue) 42%, var(--border));
  background: var(--blue-soft);
}

.share-list-item > span {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.share-list-item strong {
  overflow: hidden;
  font-size: calc(11px * var(--ui-font-scale));
  text-overflow: ellipsis;
  white-space: nowrap;
}

.share-list-item small {
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
}

.share-list-item em {
  flex: 0 0 auto;
  color: var(--muted);
  font-size: calc(11px * var(--ui-font-scale));
  font-style: normal;
  font-weight: 700;
}

.share-list-item.active em {
  color: var(--blue);
}

.share-list-item.stopped {
  background: color-mix(in srgb, var(--panel-2) 70%, var(--bg-deep));
}

.share-list-item.stopped em {
  color: var(--orange);
}

.share-title-actions {
  display: flex;
  align-items: center;
  gap: 7px;
}

.recipient-card-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 7px;
}

.share-title-actions .primary-button {
  height: 28px;
  padding: 0 10px;
  font-size: calc(11px * var(--ui-font-scale));
}

.share-item-state {
  padding: 3px 8px;
  border-radius: 999px;
  color: var(--teal);
  background: var(--teal-soft);
  font-size: calc(11px * var(--ui-font-scale));
  font-weight: 700;
}

.share-item-state.stopped {
  color: var(--orange);
  background: var(--orange-soft);
}

.share-card-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 13px;
}

.share-card-title > div:first-child {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.share-card-title strong {
  font-size: calc(13px * var(--ui-font-scale));
}

.share-section-kicker {
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
  font-weight: 750;
  letter-spacing: 0.12em;
}

.share-status {
  padding: 4px 9px;
  border-radius: 999px;
  color: var(--muted);
  background: var(--panel-3);
  font-size: calc(11px * var(--ui-font-scale));
  font-weight: 700;
}

.share-status.running {
  color: var(--teal);
  background: var(--teal-soft);
}

.share-status.waiting {
  color: var(--orange);
  background: var(--orange-soft);
}

.share-grid {
  display: grid;
  gap: 10px;
}

.share-grid.two {
  grid-template-columns: minmax(0, 1.6fr) minmax(120px, 0.8fr);
}

.share-grid.share-content-meta {
  grid-template-columns: minmax(0, 0.82fr) minmax(160px, 1.18fr);
}

.share-grid label,
.share-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  color: var(--muted);
  font-size: calc(11px * var(--ui-font-scale));
  font-weight: 700;
}

.share-field {
  margin-top: 10px;
}

.share-password-panel {
  margin-top: 12px;
  padding: 11px 12px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--panel-2);
  transition:
    border-color 120ms ease,
    background-color 120ms ease;
}

.share-password-panel.enabled {
  border-color: color-mix(in srgb, var(--teal) 34%, var(--border));
  background: color-mix(in srgb, var(--teal-soft) 32%, var(--panel-2));
}

.share-password-toggle {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  cursor: pointer;
}

.share-password-toggle input {
  flex: 0 0 auto;
  margin: 2px 0 0;
  accent-color: var(--teal);
}

.share-password-toggle span {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.share-password-toggle strong {
  color: var(--text);
  font-size: calc(11px * var(--ui-font-scale));
}

.share-password-toggle small,
.share-password-input small {
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
  font-weight: 500;
  line-height: 1.45;
}

.share-password-input {
  margin-top: 10px;
}

.share-password-panel .share-inline-warning {
  margin-top: 6px;
}

.share-password-save-note {
  margin: 8px 0 0;
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
  line-height: 1.45;
}

.share-grid input,
.share-grid select,
.share-field input,
.share-field select,
.share-field textarea,
.share-link-box textarea {
  width: 100%;
  min-width: 0;
  border: 1px solid var(--border);
  border-radius: 8px;
  color: var(--text);
  background-color: var(--panel-2);
  font: inherit;
  font-size: calc(11px * var(--ui-font-scale));
  font-weight: 500;
}

.share-grid input,
.share-grid select,
.share-field input,
.share-field select {
  height: 36px;
  padding: 0 10px;
}

.share-grid select,
.share-field select {
  padding-right: 26px;
}

.share-field textarea,
.share-link-box textarea {
  padding: 9px 10px;
  resize: vertical;
  line-height: 1.45;
}

.share-running-url {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: 12px;
  padding: 10px 11px;
  border: 1px solid color-mix(in srgb, var(--teal) 28%, var(--border));
  border-radius: 9px;
  background: var(--teal-soft);
}

.share-running-url span {
  color: var(--muted);
  font-size: calc(11px * var(--ui-font-scale));
}

.share-running-url code {
  overflow: hidden;
  color: var(--teal);
  font-size: calc(11px * var(--ui-font-scale));
  text-overflow: ellipsis;
  white-space: nowrap;
}

.share-power-status {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: 8px;
  padding: 8px 11px;
  border: 1px solid var(--border);
  border-radius: 9px;
  color: var(--muted);
  background: var(--panel-2);
  font-size: calc(11px * var(--ui-font-scale));
}

.share-power-status strong {
  color: var(--muted);
  font-weight: 650;
}

.share-power-status strong.active {
  color: var(--teal);
}

.share-hint,
.share-inline-warning,
.share-disabled-note {
  display: block;
  margin: 10px 0 0;
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
  line-height: 1.55;
}

.share-inline-warning {
  color: var(--orange);
}

.share-source-times {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 16px;
  margin-top: 9px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--panel-2);
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
  line-height: 1.5;
}

.share-actions-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 12px;
}

.share-actions-row .text-button {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.share-confirm-text {
  color: var(--red);
  font-size: calc(11px * var(--ui-font-scale));
  font-weight: 700;
  white-space: nowrap;
}

.share-dataset-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 14px;
  color: var(--muted);
  font-size: calc(11px * var(--ui-font-scale));
  font-weight: 700;
}

.share-dataset-head small,
.share-count {
  color: var(--subtle);
  font-weight: 600;
}

.share-dataset-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
  gap: 8px;
  max-height: 320px;
  margin-top: 7px;
  overflow-y: auto;
}

.share-dataset-item {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  padding: 10px 11px;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: var(--panel-2);
  cursor: pointer;
}

.share-dataset-item:hover {
  border-color: var(--border-strong);
}

.share-dataset-item input {
  margin-top: 2px;
}

.share-dataset-item span {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.share-dataset-item strong {
  overflow: hidden;
  font-size: calc(11px * var(--ui-font-scale));
  text-overflow: ellipsis;
  white-space: nowrap;
}

.share-dataset-item small,
.share-recipient-item small {
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
}

.share-empty {
  margin-top: 8px;
  padding: 13px;
  border: 1px dashed var(--border);
  border-radius: 9px;
  color: var(--subtle);
  text-align: center;
  font-size: calc(11px * var(--ui-font-scale));
}

.share-link-box {
  margin-top: 13px;
  padding: 12px;
  border: 1px solid color-mix(in srgb, var(--blue) 28%, var(--border));
  border-radius: 10px;
  background: var(--blue-soft);
}

.share-link-box > div:first-child {
  display: flex;
  flex-direction: column;
  gap: 3px;
  margin-bottom: 8px;
}

.share-link-box span {
  font-size: calc(11px * var(--ui-font-scale));
  font-weight: 700;
}

.share-link-box small {
  color: var(--muted);
  font-size: calc(11px * var(--ui-font-scale));
}

.share-link-box textarea {
  color: var(--text);
  font-family: var(--mono);
  font-size: calc(11px * var(--ui-font-scale));
  word-break: break-all;
}

.share-recipient-list {
  margin-top: 13px;
  border-top: 1px solid var(--border);
}

.recipient-notice {
  margin-top: 12px;
  padding: 9px 11px;
  border: 1px solid color-mix(in srgb, var(--teal) 32%, var(--border));
  border-radius: 8px;
  color: var(--teal);
  background: var(--teal-soft);
  font-size: calc(11px * var(--ui-font-scale));
  line-height: 1.45;
}

.recipient-notice.error {
  border-color: color-mix(in srgb, var(--red) 35%, var(--border));
  color: var(--red);
  background: var(--red-soft);
}

.share-recipient-item {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto;
  align-items: center;
  gap: 9px;
  padding: 11px 0;
  border-bottom: 1px solid var(--border);
}

.share-recipient-item.confirming {
  background: color-mix(in srgb, var(--orange-soft) 38%, transparent);
}

.share-recipient-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 5px;
}

.share-recipient-actions .text-button {
  height: 26px;
  padding: 0 5px;
  font-size: calc(11px * var(--ui-font-scale));
  white-space: nowrap;
}

.recipient-confirm-text {
  color: var(--orange);
  font-size: calc(11px * var(--ui-font-scale));
  white-space: nowrap;
}

.share-recipient-item > div:first-child {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.share-recipient-item strong {
  font-size: calc(11px * var(--ui-font-scale));
}

.recipient-state {
  padding: 3px 7px;
  border-radius: 999px;
  color: var(--teal);
  background: var(--teal-soft);
  font-size: calc(11px * var(--ui-font-scale));
  font-weight: 700;
}

.recipient-state.expired {
  color: var(--orange);
  background: var(--orange-soft);
}

.recipient-state.revoked {
  color: var(--muted);
  background: var(--panel-3);
}

.share-message {
  margin-bottom: 12px;
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: 9px;
  font-size: calc(11px * var(--ui-font-scale));
  line-height: 1.5;
}

.share-message.error {
  border-color: color-mix(in srgb, var(--red) 35%, var(--border));
  color: var(--red);
  background: var(--red-soft);
}

.share-message.success {
  border-color: color-mix(in srgb, var(--teal) 35%, var(--border));
  color: var(--teal);
  background: var(--teal-soft);
}

@media (max-width: 1180px) {
  .share-page-body {
    grid-template-columns: minmax(0, 1fr);
  }

  .share-side-column {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-items: start;
  }
}

@media (max-width: 720px) {
  .share-side-column,
  .share-grid.two {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
