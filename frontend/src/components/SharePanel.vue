<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { backend, errorMessage } from "../api";
import type {
  RunInfo,
  Share,
  ShareDatasetCandidate,
  ShareRecipient,
  ShareRecipientLink,
  ShareState,
} from "../types";
import AppIcon from "./AppIcon.vue";

const props = defineProps<{
  runs: RunInfo[];
  activeRunId: string;
}>();

const emit = defineEmits<{
  close: [];
}>();

const state = ref<ShareState | null>(null);
const loading = ref(true);
const busy = ref<
  "" | "service" | "save" | "inspect" | "recipient" | "refresh" | "delete"
>("");
const error = ref("");
const feedback = ref("");
const interfaceAddress = ref("");
const port = ref(41735);

const editingId = ref("");
const shareName = ref("");
const runId = ref("");
const candidates = ref<ShareDatasetCandidate[]>([]);
const selectedKeys = ref<string[]>([]);
const inspectedRunId = ref("");

const recipientName = ref("");
const recipientExpires = ref("");
const recipientAllowlist = ref("");
const lastLink = ref<ShareRecipientLink | null>(null);

let stopShareEvents: (() => void) | undefined;

const htmlRuns = computed(() =>
  props.runs.filter((run) => Boolean(run.htmlPath)),
);
const currentShare = computed<Share | null>(() => {
  if (!editingId.value) return null;
  return state.value?.shares.find((share) => share.id === editingId.value) ?? null;
});
const running = computed(() => Boolean(state.value?.running));
const serviceBusy = computed(() => busy.value === "service");
const recipientExpiryMin = computed(() => {
  const date = new Date(Date.now() + 10 * 60 * 1000);
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60000);
  return local.toISOString().slice(0, 16);
});

function datasetKey(dataset: { schema: string; name: string }): string {
  return `${dataset.schema}\u0000${dataset.name}`;
}

function applyState(next: ShareState) {
  state.value = next;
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

async function newShare() {
  editingId.value = "";
  shareName.value = "报告分享";
  const preferred =
    htmlRuns.value.find((run) => run.id === props.activeRunId)?.id ??
    htmlRuns.value[0]?.id ??
    "";
  runId.value = preferred;
  candidates.value = [];
  selectedKeys.value = [];
  inspectedRunId.value = "";
  lastLink.value = null;
  error.value = "";
  feedback.value = "";
  resetRecipientForm();
  if (preferred) await inspectRun([]);
}

async function editShare(share: Share) {
  editingId.value = share.id;
  shareName.value = share.name;
  runId.value = share.runId;
  candidates.value = [];
  lastLink.value = null;
  error.value = "";
  feedback.value = "";
  resetRecipientForm();
  const preselected = share.datasets.map(
    (dataset) => `${dataset.schema ?? "main"}\u0000${dataset.name ?? dataset.label}`,
  );
  await inspectRun(preselected);
}

async function onExistingChange(event: Event) {
  const id = (event.target as HTMLSelectElement).value;
  if (!id) {
    await newShare();
    return;
  }
  const share = state.value?.shares.find((candidate) => candidate.id === id);
  if (share) await editShare(share);
}

async function inspectRun(preselect?: string[]) {
  candidates.value = [];
  inspectedRunId.value = "";
  if (!runId.value) {
    selectedKeys.value = [];
    return;
  }
  busy.value = "inspect";
  error.value = "";
  try {
    const targetRun = runId.value;
    const info = await backend().InspectShareSource(targetRun);
    if (runId.value !== targetRun) return;
    candidates.value = info.datasets;
    inspectedRunId.value = targetRun;
    const available = new Set(info.datasets.map(datasetKey));
    if (preselect) {
      selectedKeys.value = preselect.filter((key) => available.has(key));
    } else {
      selectedKeys.value = selectedKeys.value.filter((key) => available.has(key));
    }
    if (info.datasets.length === 0) {
      error.value = "该报告快照中没有可分享的数据表，仍可只分享 HTML 报告。";
    }
  } catch (caught) {
    error.value = errorMessage(caught);
  } finally {
    busy.value = "";
  }
}

async function onRunChange() {
  selectedKeys.value = [];
  inspectedRunId.value = "";
  await inspectRun([]);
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
  if (!runId.value) {
    error.value = "请选择一份已经渲染为 HTML 的报告。";
    return;
  }
  busy.value = "save";
  error.value = "";
  feedback.value = "";
  try {
    const datasets = candidates.value
      .filter((dataset) => selectedKeys.value.includes(datasetKey(dataset)))
      .map((dataset) => ({ schema: dataset.schema, name: dataset.name }));
    const saved = await backend().SaveShare({
      id: editingId.value,
      name: shareName.value.trim(),
      runId: runId.value,
      datasets,
    });
    editingId.value = saved.id;
    shareName.value = saved.name;
    await loadState();
    feedback.value = `“${saved.name}”已保存，包含 ${saved.datasets.length} 个数据表。`;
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
    await loadState();
    feedback.value = `已从当前工作库刷新 ${refreshed.datasets.length} 个数据表，报告 HTML 保持不变。`;
  } catch (caught) {
    error.value = errorMessage(caught);
  } finally {
    busy.value = "";
  }
}

async function deleteShare() {
  const share = currentShare.value;
  if (!share) return;
  if (!window.confirm(`删除分享“${share.name}”？所有接收人链接将立即失效。`)) {
    return;
  }
  busy.value = "delete";
  error.value = "";
  feedback.value = "";
  try {
    await backend().DeleteShare(share.id);
    await loadState();
    await newShare();
    feedback.value = "分享已删除。";
  } catch (caught) {
    error.value = errorMessage(caught);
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
    feedback.value = "新的接收人链接已生成。完整链接只显示在本次界面中，请及时复制。";
  } catch (caught) {
    error.value = errorMessage(caught);
  } finally {
    busy.value = "";
  }
}

async function revokeRecipient(recipient: ShareRecipient) {
  const share = currentShare.value;
  if (!share || recipient.status === "revoked") return;
  if (!window.confirm(`停用 ${recipient.name} 的访问链接？`)) return;
  busy.value = "recipient";
  error.value = "";
  feedback.value = "";
  try {
    await backend().RevokeShareRecipient({
      shareId: share.id,
      recipientId: recipient.id,
    });
    if (lastLink.value?.recipientId === recipient.id) {
      lastLink.value = null;
    }
    await loadState();
    feedback.value = `${recipient.name} 的访问链接已立即失效。`;
  } catch (caught) {
    error.value = errorMessage(caught);
  } finally {
    busy.value = "";
  }
}

async function copyLink() {
  if (!lastLink.value) return;
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(lastLink.value.url);
    } else {
      const area = document.createElement("textarea");
      area.value = lastLink.value.url;
      area.style.position = "fixed";
      area.style.opacity = "0";
      document.body.appendChild(area);
      area.select();
      const copied = document.execCommand("copy");
      area.remove();
      if (!copied) throw new Error("复制失败");
    }
    feedback.value = "分享链接已复制。";
  } catch {
    error.value = "无法自动复制，请手动选择链接文本。";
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
  <Teleport to="body">
    <div class="share-drawer-backdrop" @click.self="emit('close')">
      <aside class="share-drawer" role="dialog" aria-modal="true" aria-label="局域网分享">
        <header class="share-drawer-head">
          <div>
            <span class="eyebrow">LAN SHARE</span>
            <h2>局域网分享</h2>
          </div>
          <button type="button" class="share-close" aria-label="关闭" @click="emit('close')">
            ×
          </button>
        </header>

        <div v-if="loading" class="share-loading">正在读取分享状态…</div>
        <div v-else class="share-drawer-body">
          <div v-if="error" class="share-message error">{{ error }}</div>
          <div v-if="feedback" class="share-message success">{{ feedback }}</div>

          <section class="share-card">
            <div class="share-card-title">
              <div>
                <span class="share-section-kicker">01 · 服务</span>
                <strong>局域网监听</strong>
              </div>
              <span class="share-status" :class="{ running }">
                {{ running ? "运行中" : "未启动" }}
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
            <p v-if="state?.lastError" class="share-inline-warning">{{ state.lastError }}</p>
            <p class="share-hint">
              服务只绑定所选局域网 IP，不提供公网发布。接收设备需处于同一局域网，并允许系统防火墙放行该端口。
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
                {{ serviceBusy ? "正在启动…" : "启动分享服务" }}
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
              <button type="button" class="text-button" :disabled="serviceBusy" @click="loadState()">
                <AppIcon name="refresh" :size="13" /> 刷新状态
              </button>
            </div>
          </section>

          <section class="share-card">
            <div class="share-card-title">
              <div>
                <span class="share-section-kicker">02 · 内容</span>
                <strong>报告与数据表</strong>
              </div>
              <button type="button" class="text-button" @click="newShare">
                <AppIcon name="plus" :size="13" /> 新建分享
              </button>
            </div>

            <label v-if="state?.shares.length" class="share-field">
              <span>已保存的分享</span>
              <select :value="editingId" @change="onExistingChange">
                <option value="">＋ 新建分享</option>
                <option v-for="share in state.shares" :key="share.id" :value="share.id">
                  {{ share.name }} · {{ share.datasets.length }} 表
                </option>
              </select>
            </label>

            <label class="share-field">
              <span>分享名称</span>
              <input v-model="shareName" maxlength="80" placeholder="例如：华东区销售月报" />
            </label>
            <label class="share-field">
              <span>报告运行记录</span>
              <select v-model="runId" :disabled="busy === 'inspect'" @change="onRunChange">
                <option value="">请选择 HTML 报告</option>
                <option v-for="run in htmlRuns" :key="run.id" :value="run.id">
                  {{ run.name || run.id }}
                </option>
              </select>
            </label>
            <p v-if="!htmlRuns.length" class="share-inline-warning">
              还没有可分享的 HTML 报告，请先在报告页点击“渲染 HTML”。
            </p>

            <div class="share-dataset-head">
              <span>授权数据表</span>
              <small v-if="busy === 'inspect'">正在读取报告快照…</small>
              <small v-else-if="inspectedRunId">{{ selectedKeys.length }} / {{ candidates.length }} 已选择</small>
            </div>
            <div v-if="candidates.length" class="share-dataset-list">
              <label v-for="dataset in candidates" :key="datasetKey(dataset)" class="share-dataset-item">
                <input v-model="selectedKeys" type="checkbox" :value="datasetKey(dataset)" />
                <span>
                  <strong>{{ dataset.name }}</strong>
                  <small>{{ dataset.schema }} · {{ dataset.columns.length }} 字段 · {{ dataset.type }}</small>
                </span>
              </label>
            </div>
            <div v-else-if="inspectedRunId" class="share-empty">
              报告快照中没有数据表；仍可只分享 HTML 报告。
            </div>

            <div class="share-actions-row">
              <button
                type="button"
                class="primary-button"
                :disabled="busy === 'save' || busy === 'inspect' || !runId"
                @click="saveShare"
              >
                <AppIcon name="save" :size="14" />
                {{ busy === "save" ? "正在准备数据…" : editingId ? "更新分享内容" : "保存分享" }}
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
              <button
                v-if="currentShare"
                type="button"
                class="text-button danger-text"
                :disabled="busy !== ''"
                @click="deleteShare"
              >
                <AppIcon name="trash" :size="13" /> 删除
              </button>
            </div>
            <p v-if="currentShare" class="share-hint">
              当前 HTML 来自报告运行记录；刷新数据会从工作库生成新快照，仅替换可查询数据，不重新渲染报告。
            </p>
          </section>

          <section v-if="currentShare" class="share-card">
            <div class="share-card-title">
              <div>
                <span class="share-section-kicker">03 · 接收人</span>
                <strong>个人访问链接</strong>
              </div>
              <span class="share-count">{{ currentShare.recipients.length }} 人</span>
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
                :disabled="busy === 'recipient' || !running || !recipientName.trim()"
                @click="addRecipient"
              >
                <AppIcon name="share" :size="14" />
                {{ busy === "recipient" ? "正在生成…" : "生成个人链接" }}
              </button>
              <span v-if="!running" class="share-disabled-note">先启动分享服务</span>
            </div>

            <div v-if="lastLink" class="share-link-box">
              <div>
                <span>给 {{ lastLink.name }} 的链接</span>
                <small>token 只在此处显示一次；关闭或刷新后需重新生成链接。</small>
              </div>
              <textarea readonly :value="lastLink.url" rows="3" @focus="selectLinkText"></textarea>
              <div class="share-actions-row">
                <button type="button" class="ghost-button small" @click="copyLink">复制链接</button>
                <button type="button" class="text-button" @click="openLink">
                  <AppIcon name="external" :size="13" /> 在本机浏览器打开
                </button>
              </div>
            </div>

            <div v-if="currentShare.recipients.length" class="share-recipient-list">
              <div
                v-for="recipient in currentShare.recipients"
                :key="recipient.id"
                class="share-recipient-item"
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
                <button
                  v-if="recipient.status !== 'revoked'"
                  type="button"
                  class="text-button danger-text"
                  :disabled="busy === 'recipient'"
                  @click="revokeRecipient(recipient)"
                >
                  停用
                </button>
              </div>
            </div>
            <div v-else class="share-empty">还没有接收人链接。</div>
          </section>
        </div>
      </aside>
    </div>
  </Teleport>
</template>

<style scoped>
.share-drawer-backdrop {
  position: fixed;
  z-index: 75;
  inset: 0;
  display: flex;
  justify-content: flex-end;
  background: rgba(5, 8, 11, 0.58);
  backdrop-filter: blur(5px);
}

.share-drawer {
  width: min(560px, 94vw);
  height: 100vh;
  display: flex;
  flex-direction: column;
  border-left: 1px solid var(--border-strong);
  background: var(--bg-deep);
  box-shadow: -24px 0 70px rgba(0, 0, 0, 0.35);
}

.share-drawer-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 20px 22px 16px;
  border-bottom: 1px solid var(--border);
  background: var(--panel);
}

.share-drawer-head h2 {
  margin: 3px 0 0;
  font-size: calc(18px * var(--ui-font-scale));
}

.share-close {
  width: 34px;
  height: 34px;
  border: 1px solid var(--border);
  border-radius: 9px;
  color: var(--muted);
  background: var(--panel-2);
  font-size: 22px;
  line-height: 1;
}

.share-drawer-body {
  flex: 1;
  overflow-y: auto;
  padding: 16px 18px 28px;
}

.share-loading {
  padding: 36px 22px;
  color: var(--muted);
}

.share-card {
  margin-bottom: 14px;
  padding: 16px;
  border: 1px solid var(--border);
  border-radius: 14px;
  background: var(--panel);
}

.share-card-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 13px;
}

.share-card-title > div {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.share-card-title strong {
  font-size: calc(13px * var(--ui-font-scale));
}

.share-section-kicker {
  color: var(--subtle);
  font-size: calc(8px * var(--ui-font-scale));
  font-weight: 750;
  letter-spacing: 0.12em;
}

.share-status {
  padding: 4px 9px;
  border-radius: 999px;
  color: var(--muted);
  background: var(--panel-3);
  font-size: calc(9px * var(--ui-font-scale));
  font-weight: 700;
}

.share-status.running {
  color: var(--teal);
  background: var(--teal-soft);
}

.share-grid {
  display: grid;
  gap: 10px;
}

.share-grid.two {
  grid-template-columns: minmax(0, 1.6fr) minmax(120px, 0.8fr);
}

.share-grid label,
.share-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  color: var(--muted);
  font-size: calc(9px * var(--ui-font-scale));
  font-weight: 700;
}

.share-field {
  margin-top: 10px;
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
  background: var(--panel-2);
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
  font-size: calc(9px * var(--ui-font-scale));
}

.share-running-url code {
  overflow: hidden;
  color: var(--teal);
  font-size: calc(10px * var(--ui-font-scale));
  text-overflow: ellipsis;
  white-space: nowrap;
}

.share-hint,
.share-inline-warning,
.share-disabled-note {
  display: block;
  margin: 10px 0 0;
  color: var(--subtle);
  font-size: calc(9px * var(--ui-font-scale));
  line-height: 1.55;
}

.share-inline-warning {
  color: var(--orange);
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

.share-dataset-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 14px;
  color: var(--muted);
  font-size: calc(9px * var(--ui-font-scale));
  font-weight: 700;
}

.share-dataset-head small,
.share-count {
  color: var(--subtle);
  font-weight: 600;
}

.share-dataset-list {
  max-height: 190px;
  margin-top: 7px;
  overflow-y: auto;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--panel-2);
}

.share-dataset-item {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  padding: 9px 10px;
  border-bottom: 1px solid var(--border);
  cursor: pointer;
}

.share-dataset-item:last-child {
  border-bottom: 0;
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
  font-size: calc(8px * var(--ui-font-scale));
}

.share-empty {
  margin-top: 8px;
  padding: 13px;
  border: 1px dashed var(--border);
  border-radius: 9px;
  color: var(--subtle);
  text-align: center;
  font-size: calc(10px * var(--ui-font-scale));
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
  font-size: calc(10px * var(--ui-font-scale));
  font-weight: 700;
}

.share-link-box small {
  color: var(--muted);
  font-size: calc(8px * var(--ui-font-scale));
}

.share-link-box textarea {
  color: var(--text);
  font-family: var(--mono);
  font-size: calc(9px * var(--ui-font-scale));
  word-break: break-all;
}

.share-recipient-list {
  margin-top: 13px;
  border-top: 1px solid var(--border);
}

.share-recipient-item {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto;
  align-items: center;
  gap: 9px;
  padding: 11px 0;
  border-bottom: 1px solid var(--border);
}

.share-recipient-item > div {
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
  font-size: calc(8px * var(--ui-font-scale));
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
  font-size: calc(10px * var(--ui-font-scale));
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
</style>
