import type { AnimationCapability, AnimationIntent, LayerAnimationRun } from "./layer-animation";

export type AnimationAuthoringPrefs = { duration: number; fps: 12 | 24 };

const FALLBACK_MAX_DURATION_TICK = 5000;
const FALLBACK_MAX_TRACKS = 16;
const FALLBACK_FPS = [12, 24] as const;

/** Prefer server capability.limits; fall back only when capability is missing. */
export function animationLimitsForUi(capability?: Pick<AnimationCapability, "limits"> | null) {
  const limits = capability?.limits;
  const maxDurationTick = Number.isSafeInteger(limits?.maxDurationTick) && (limits!.maxDurationTick as number) >= 100
    ? (limits!.maxDurationTick as number)
    : FALLBACK_MAX_DURATION_TICK;
  const maxTracks = Number.isSafeInteger(limits?.maxTracks) && (limits!.maxTracks as number) >= 1
    ? (limits!.maxTracks as number)
    : FALLBACK_MAX_TRACKS;
  const fpsRaw = Array.isArray(limits?.fps) ? limits!.fps.filter((value): value is number => value === 12 || value === 24) : [];
  const fps = (fpsRaw.length ? fpsRaw : [...FALLBACK_FPS]) as Array<12 | 24>;
  const durationOptionsMs: number[] = [];
  for (let seconds = 1; seconds * 1000 <= maxDurationTick; seconds += 1) durationOptionsMs.push(seconds * 1000);
  if (!durationOptionsMs.length) durationOptionsMs.push(Math.min(1000, maxDurationTick));
  return { maxDurationTick, maxTracks, fps, durationOptionsMs };
}

export function animationAuthoringPrefsKey(baseKey: string) {
  return `${baseKey}:prefs`;
}

export function readAnimationAuthoringPrefs(storage: Pick<Storage, "getItem"> | null | undefined, baseKey: string): AnimationAuthoringPrefs | null {
  if (!storage) return null;
  try {
    const raw = storage.getItem(animationAuthoringPrefsKey(baseKey));
    if (!raw) return null;
    const value = JSON.parse(raw) as AnimationAuthoringPrefs;
    if (![1000, 2000, 3000, 4000, 5000].includes(value.duration) || ![12, 24].includes(value.fps)) return null;
    return { duration: value.duration, fps: value.fps };
  } catch {
    return null;
  }
}

export function writeAnimationAuthoringPrefs(storage: Pick<Storage, "setItem"> | null | undefined, baseKey: string, prefs: AnimationAuthoringPrefs) {
  if (!storage) throw new Error("无法保存动画偏好。");
  if (![1000, 2000, 3000, 4000, 5000].includes(prefs.duration) || ![12, 24].includes(prefs.fps)) throw new Error("动画偏好无效。");
  const raw = JSON.stringify(prefs);
  storage.setItem(animationAuthoringPrefsKey(baseKey), raw);
}

/** draft-history:* keys were written and never listed; stop creating unread archives. */
export function shouldArchiveUnreadDraftHistory() {
  return false;
}

export type DesignsLoadState = "idle" | "loading" | "ready" | "error";
export type ProjectsLoadState = "idle" | "loading" | "ready" | "error";
export type CapabilityLoadState = "idle" | "loading" | "ready" | "error";

export function designsListEmptyNotice(state: DesignsLoadState, designsLength: number): string | null {
  if (state === "error") return null;
  if (state === "ready" && designsLength === 0) return "此工程还没有可读取的分层设计。请先在画板保存设计，再回来读取。";
  return null;
}

export function projectsListEmptyNotice(state: ProjectsLoadState, projectsLength: number): string | null {
  if (state !== "ready") return null;
  if (projectsLength === 0) return "当前账号下没有可编辑的活跃工程。请先创建或恢复工程，再回来做图层动画。";
  return null;
}

/** Collapse the authoring shell until capability is confirmed available (or an in-flight intent must stay visible). */
export function capabilityAuthoringGate(
  state: CapabilityLoadState,
  capability?: Pick<AnimationCapability, "available" | "reason"> | null,
): "loading" | "error" | "blocked" | "open" {
  if (state === "idle" || state === "loading") return "loading";
  if (state === "error") return "error";
  if (capability && !capability.available) return "blocked";
  return "open";
}

export function animationAdoptBlockedReason(): string {
  return "视频候选已保存为工程 Take；本页尚未提供「采用到画板节点」入口。请复制 Take 编号，到时间线组接或项目素材库手工选用。";
}

export function animationPrepareBlockedReason(input: {
  busy?: boolean;
  sourceConflict?: boolean;
  writable?: boolean;
  storageFailed?: boolean;
  capabilityAvailable?: boolean;
  hasSource?: boolean;
  trackCount?: number;
}): string | null {
  if (input.busy) return "正在处理上一次请求，请稍候。";
  if (input.storageFailed) return "本地草稿存储失败，无法冻结。";
  if (input.writable === false) return "当前身份只读；需要工程编辑权限才能冻结。";
  if (input.sourceConflict) return "设计已换版，请先确认是否按当前设计重新设置关键帧。";
  if (input.capabilityAvailable !== true) return "动画引擎尚未确认可用，不能冻结导出。";
  if (!input.hasSource) return "请先选择可读取的原设计。";
  if ((input.trackCount ?? 0) < 1) return "请至少添加一条动画轨道后再冻结。";
  return null;
}

/** Stuck intents without an active cancel path need an explicit abandon. */
export function animationIntentNeedsAbandon(intent: AnimationIntent | undefined, run: LayerAnimationRun | undefined, terminal: boolean): boolean {
  if (!intent || terminal || intent.prepareRejected) return false;
  const canCancel = !!(run && intent.digest && intent.stage !== "cancelling");
  return !canCancel;
}
