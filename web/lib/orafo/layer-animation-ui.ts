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

export function designsListEmptyNotice(state: DesignsLoadState, designsLength: number): string | null {
  if (state === "error") return null;
  if (state === "ready" && designsLength === 0) return "此工程还没有可读取的分层设计。请先在画板保存设计，再回来读取。";
  return null;
}

export function animationAdoptBlockedReason(): string {
  return "视频候选已保存为工程 Take；本页尚未提供「采用到画板节点」入口。请复制 Take 编号，到时间线组接或项目素材库手工选用。";
}

/** Stuck intents without an active cancel path need an explicit abandon. */
export function animationIntentNeedsAbandon(intent: AnimationIntent | undefined, run: LayerAnimationRun | undefined, terminal: boolean): boolean {
  if (!intent || terminal || intent.prepareRejected) return false;
  const canCancel = !!(run && intent.digest && intent.stage !== "cancelling");
  return !canCancel;
}
