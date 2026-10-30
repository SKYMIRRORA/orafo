import { describe, expect, it } from "vitest";
import {
  animationAdoptBlockedReason,
  animationAuthoringPrefsKey,
  animationIntentNeedsAbandon,
  animationLimitsForUi,
  animationPrepareBlockedReason,
  capabilityAuthoringGate,
  designsListEmptyNotice,
  projectsListEmptyNotice,
  readAnimationAuthoringPrefs,
  shouldArchiveUnreadDraftHistory,
  writeAnimationAuthoringPrefs,
} from "./layer-animation-ui";
import type { AnimationIntent } from "./layer-animation";

describe("layer animation UI limits, prefs, and honest empties", () => {
  it("reads duration/fps/track caps from capability.limits", () => {
    const limits = animationLimitsForUi({
      limits: { maxDurationTick: 4000, maxPixels: 1, maxLayers: 8, maxTracks: 7, fps: [12] },
    });
    expect(limits.maxDurationTick).toBe(4000);
    expect(limits.maxTracks).toBe(7);
    expect(limits.fps).toEqual([12]);
    expect(limits.durationOptionsMs).toEqual([1000, 2000, 3000, 4000]);
  });

  it("falls back when capability is missing, and never invents unread draft-history archives", () => {
    expect(animationLimitsForUi(undefined).maxTracks).toBe(16);
    expect(animationLimitsForUi(undefined).fps).toEqual([12, 24]);
    expect(shouldArchiveUnreadDraftHistory()).toBe(false);
  });

  it("reads and writes authoring prefs under a dedicated key", () => {
    const rows = new Map<string, string>();
    const storage = {
      getItem: (key: string) => rows.get(key) ?? null,
      setItem: (key: string, value: string) => { rows.set(key, value); },
    };
    const key = "orafo:layer-animation:v1:fixture";
    expect(readAnimationAuthoringPrefs(storage, key)).toBeNull();
    writeAnimationAuthoringPrefs(storage, key, { duration: 2000, fps: 24 });
    expect(rows.get(animationAuthoringPrefsKey(key))).toBe(JSON.stringify({ duration: 2000, fps: 24 }));
    expect(readAnimationAuthoringPrefs(storage, key)).toEqual({ duration: 2000, fps: 24 });
  });

  it("keeps designs load error distinct from an honest empty list", () => {
    expect(designsListEmptyNotice("error", 0)).toBeNull();
    expect(designsListEmptyNotice("loading", 0)).toBeNull();
    expect(designsListEmptyNotice("ready", 0)).toMatch(/还没有可读取的分层设计/);
    expect(designsListEmptyNotice("ready", 2)).toBeNull();
  });

  it("keeps projects load error distinct from an honest empty list", () => {
    expect(projectsListEmptyNotice("error", 0)).toBeNull();
    expect(projectsListEmptyNotice("loading", 0)).toBeNull();
    expect(projectsListEmptyNotice("ready", 0)).toMatch(/没有可编辑的活跃工程/);
    expect(projectsListEmptyNotice("ready", 1)).toBeNull();
  });

  it("gates the authoring shell until capability is confirmed", () => {
    expect(capabilityAuthoringGate("loading")).toBe("loading");
    expect(capabilityAuthoringGate("error")).toBe("error");
    expect(capabilityAuthoringGate("ready", { available: false, reason: "migration" })).toBe("blocked");
    expect(capabilityAuthoringGate("ready", { available: true, reason: "ok" })).toBe("open");
  });

  it("explains why freeze is disabled instead of a silent dead control", () => {
    expect(animationPrepareBlockedReason({ capabilityAvailable: true, hasSource: true, trackCount: 0, writable: true })).toMatch(/至少添加一条/);
    expect(animationPrepareBlockedReason({ capabilityAvailable: false, hasSource: true, trackCount: 1, writable: true })).toMatch(/尚未确认可用/);
    expect(animationPrepareBlockedReason({ capabilityAvailable: true, hasSource: true, trackCount: 2, writable: true })).toBeNull();
  });

  it("blocks fake adopt and offers abandon only when cancel is unavailable", () => {
    expect(animationAdoptBlockedReason()).toMatch(/尚未/);
    const intent = { prepareRejected: undefined, digest: undefined, stage: "preparing" } as AnimationIntent;
    expect(animationIntentNeedsAbandon(intent, undefined, false)).toBe(true);
    expect(animationIntentNeedsAbandon({ ...intent, digest: "a".repeat(64), stage: "prepared" } as AnimationIntent, { state: "prepared" } as never, false)).toBe(false);
    expect(animationIntentNeedsAbandon({ ...intent, prepareRejected: "conflict" } as AnimationIntent, undefined, false)).toBe(false);
  });
});
