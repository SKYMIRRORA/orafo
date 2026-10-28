import { api } from "./http";

export type Appearance = "dark" | "light";
export type GenerationPermission = "manual" | "automatic";
export type AccountPanel = "order" | "redeem" | "watermark" | "plugin";
export type RedemptionNote = { code: string; savedAt: string };
export type AccountControls = {
  appearance: Appearance;
  watermark: { show: boolean; text: string };
  pluginIds: string[];
  budget: { enabled: boolean; threshold: number };
  generation: GenerationPermission;
  redemptionNotes: RedemptionNote[];
};

export const BUILTIN_PLUGINS = [
  { id: "service-text", name: "文字生成服务", note: "查看文字模型是否已由本机服务配置。" },
  { id: "service-image", name: "图像生成服务", note: "查看图像模型是否已由本机服务配置。" },
  { id: "service-video", name: "视频生成服务", note: "查看视频模型是否已由本机服务配置。" },
  { id: "service-audio", name: "语音生成服务", note: "查看语音模型是否已由本机服务配置。" },
  { id: "video-smoothing", name: "视频补帧引擎", note: "专用补帧引擎就绪后，才能在工具里处理原件。" },
  { id: "video-upscaler", name: "视频超分引擎", note: "专用超分引擎就绪后，才能在工具里处理原件。" },
] as const;

export const creditSpendOrder = [
  { id: "expiry", title: "最先到期", detail: "冻结时先用到期时间更早的积分，不按会员或充值分开排队。" },
  { id: "daily", title: "今日积分", detail: "到期时间相同时，先用今日额度。" },
  { id: "trial", title: "体验积分", detail: "然后用体验额度。" },
  { id: "subscription", title: "会员订阅积分", detail: "然后用当前会员周期里的订阅积分。" },
  { id: "topup", title: "充值积分", detail: "最后才用加油包或充值积分。" },
] as const;

const KEY = "orafo:account-controls:v1";
const PLUGIN_IDS = new Set<string>(BUILTIN_PLUGINS.map(item => item.id));
export const DEFAULT_ACCOUNT_CONTROLS: AccountControls = {
  appearance: "dark",
  watermark: { show: true, text: "AI生成" },
  pluginIds: [],
  budget: { enabled: false, threshold: 1000 },
  generation: "manual",
  redemptionNotes: [],
};

const listeners = new Set<() => void>();
let snapshot = DEFAULT_ACCOUNT_CONTROLS;
let volatile: { diskValue: string | null | undefined } | null = null;
let listeningWindow: Window | null = null;

function watermarkText(value: unknown) {
  if (typeof value !== "string") return "AI生成";
  const text = value.trim();
  if (!text || Array.from(text).length > 8 || /[\u0000-\u001f]/.test(text)) return "AI生成";
  return text;
}

function threshold(value: unknown) {
  return typeof value === "number" && Number.isInteger(value) && value >= 1 && value <= 10_000_000 ? value : 1000;
}

function pluginIds(value: unknown) {
  if (!Array.isArray(value)) return [];
  const ids: string[] = [];
  for (const item of value) if (typeof item === "string" && PLUGIN_IDS.has(item) && !ids.includes(item)) ids.push(item);
  return ids;
}

function notes(value: unknown): RedemptionNote[] {
  if (!Array.isArray(value)) return [];
  const saved: RedemptionNote[] = [];
  for (const item of value) {
    if (!item || typeof item !== "object") continue;
    const code = (item as { code?: unknown }).code;
    const savedAt = (item as { savedAt?: unknown }).savedAt;
    if (typeof code === "string" && normalizeRedeemCode(code) === code && typeof savedAt === "string" && savedAt.length <= 40) saved.push({ code, savedAt });
    if (saved.length === 8) break;
  }
  return saved;
}

export function normalizeRedeemCode(value: string) {
  const code = value.trim().toUpperCase();
  return /^[A-Z0-9-]{4,32}$/.test(code) ? code : null;
}

function sanitized(value: unknown): AccountControls {
  if (!value || typeof value !== "object" || Array.isArray(value)) return DEFAULT_ACCOUNT_CONTROLS;
  const raw = value as Record<string, unknown>;
  const watermark = raw.watermark && typeof raw.watermark === "object" ? raw.watermark as Record<string, unknown> : {};
  const budget = raw.budget && typeof raw.budget === "object" ? raw.budget as Record<string, unknown> : {};
  return {
    appearance: raw.appearance === "light" ? "light" : "dark",
    watermark: { show: watermark.show !== false, text: watermarkText(watermark.text) },
    pluginIds: pluginIds(raw.pluginIds),
    budget: { enabled: budget.enabled === true, threshold: threshold(budget.threshold) },
    generation: raw.generation === "automatic" ? "automatic" : "manual",
    redemptionNotes: notes(raw.redemptionNotes),
  };
}

export function parseAccountControls(raw: string | null): AccountControls {
  if (!raw || raw.length > 8192) return DEFAULT_ACCOUNT_CONTROLS;
  try {
    const value = JSON.parse(raw) as { version?: unknown };
    return value?.version === 1 ? sanitized(value) : DEFAULT_ACCOUNT_CONTROLS;
  } catch { return DEFAULT_ACCOUNT_CONTROLS; }
}

function diskValue(): string | null | undefined {
  try { return globalThis.localStorage?.getItem(KEY) ?? null; } catch { return undefined; }
}

function equals(left: AccountControls, right: AccountControls) {
  return JSON.stringify(left) === JSON.stringify(right);
}

function setSnapshot(next: AccountControls) {
  if (!equals(snapshot, next)) snapshot = next;
}

function emit() {
  for (const listener of [...listeners]) {
    try { listener(); } catch { /* A closed view must not interrupt other subscribers. */ }
  }
}

export function readAccountControls(): AccountControls {
  const raw = diskValue();
  if (raw === undefined || volatile && raw === volatile.diskValue) return snapshot;
  volatile = null;
  setSnapshot(parseAccountControls(raw));
  return snapshot;
}

export function applyAppearance(mode: Appearance) {
  if (typeof document === "undefined") return;
  document.documentElement.dataset.appearance = mode;
  document.documentElement.style.colorScheme = mode;
}

export function applyStoredAppearance() {
  applyAppearance(readAccountControls().appearance);
}

export function saveAccountControls(next: AccountControls): boolean {
  const previousDisk = diskValue();
  const saved = sanitized(next);
  setSnapshot(saved);
  applyAppearance(saved.appearance);
  let stored = false;
  try {
    globalThis.localStorage.setItem(KEY, JSON.stringify({ version: 1, ...saved }));
    volatile = null;
    stored = true;
  } catch { volatile = { diskValue: previousDisk }; }
  emit();
  return stored;
}

function storageChanged(event: StorageEvent) {
  if (event.key !== KEY && event.key !== null) return;
  volatile = null;
  const next = parseAccountControls(event.key === null ? null : event.newValue);
  setSnapshot(next);
  applyAppearance(next.appearance);
  emit();
}

export function subscribeAccountControls(listener: () => void): () => void {
  listeners.add(listener);
  if (!listeningWindow && typeof window !== "undefined") {
    listeningWindow = window;
    listeningWindow.addEventListener("storage", storageChanged);
  }
  return () => {
    listeners.delete(listener);
    if (!listeners.size && listeningWindow) {
      listeningWindow.removeEventListener("storage", storageChanged);
      listeningWindow = null;
    }
  };
}

export function budgetNotice(spent: number | null, limit: number, enabled: boolean) {
  if (!enabled) return "生成已按价目冻结积分。可以打开本周期已结算积分提醒。";
  if (spent === null || !Number.isFinite(spent) || spent < 0) return "预算提醒已打开。正在读取本周期已结算积分。本次生成仍要单独确认报价。";
  const amount = Math.floor(spent).toLocaleString("zh-CN");
  const thresholdText = limit.toLocaleString("zh-CN");
  if (spent >= limit) return `本周期已结算 ${amount} 点，已经达到提醒阈值 ${thresholdText} 点。本次生成仍要单独确认报价。这是工作室账本，不是按项目另计。`;
  return `本周期已结算 ${amount} 点，尚未达到提醒阈值 ${thresholdText} 点。本次生成仍要单独确认报价。`;
}

export type ServerPreferences = { appearance: Appearance; watermarkShow: boolean; watermarkText: string; pluginIds: string[]; budgetEnabled: boolean; budgetThreshold: number; generation: GenerationPermission };

export function toServerPreferences(value: AccountControls): ServerPreferences {
  return { appearance: value.appearance, watermarkShow: value.watermark.show, watermarkText: value.watermark.text, pluginIds: value.pluginIds, budgetEnabled: value.budget.enabled, budgetThreshold: value.budget.threshold, generation: value.generation };
}

export function applyServerPreferences(value: ServerPreferences) {
  return saveAccountControls({ ...readAccountControls(), appearance: value.appearance === "light" ? "light" : "dark", watermark: { show: value.watermarkShow !== false, text: value.watermarkText || "AI生成" }, pluginIds: Array.isArray(value.pluginIds) ? value.pluginIds : [], budget: { enabled: value.budgetEnabled === true, threshold: Number.isInteger(value.budgetThreshold) ? value.budgetThreshold : 1000 }, generation: value.generation === "automatic" ? "automatic" : "manual", redemptionNotes: [] });
}

export async function pullAccountPreferences() {
  const value = await api.request<ServerPreferences>("GET", "/account/preferences");
  applyServerPreferences(value);
  return value;
}

export async function pushAccountPreferences(value = readAccountControls()) {
  const saved = await api.request<ServerPreferences>("PUT", "/account/preferences", toServerPreferences(value));
  applyServerPreferences(saved);
  return saved;
}

export async function persistAccountControls(next: AccountControls) {
  saveAccountControls(next);
  try { await pushAccountPreferences(readAccountControls()); return true; } catch { return false; }
}

export async function redeemAccountCode(code: string) {
  const normalized = normalizeRedeemCode(code);
  if (!normalized) throw new Error("兑换码须为 4 到 32 位字母、数字或连字符。");
  return api.request<{ credits: number; expiresAt: string; alreadyRedeemed: boolean }>("POST", "/billing/redemptions", { code: normalized });
}
