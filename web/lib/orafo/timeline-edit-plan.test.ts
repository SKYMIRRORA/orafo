import { describe, expect, it } from "vitest";
import { defaultMaterialDurationTick, planClipEdit, planMaterialPlacement, planRippleDelete, timelinePreviewIsCurrent } from "./timeline-edit-plan";
import { presentFilmTimeline, volumeCommand, type FilmTimelineView, type TimelineClip } from "./timeline";

const clip = (id: string, startTick: number, durationTick: number, extra: Partial<TimelineClip> = {}): TimelineClip => ({ id, entityId: "shared-shot", trackId: "picture-track", trackRevision: 7, revision: 2, kind: "media", takeId: "old-take", startTick, durationTick, sourceInTick: 1000, volume: 1, timebase: 1000, sourceTimebase: 1000, playbackRate: { numerator: 1, denominator: 1 }, ...extra });
function sequence(): FilmTimelineView {
  return {
    picture: [clip("main", 0, 4000), clip("flashback", 6000, 2000)],
    narration: [clip("voice", 6000, 1000, { trackId: "sound-track", trackRevision: 4, takeId: "voice-take" })],
    captions: [{ id: "caption", revision: 5, startTick: 6000, endTick: 7000, text: "不要跟着移动" }],
    tracks: [{ id: "picture-track", kind: "video", revision: 7, name: "画面" }, { id: "sound-track", kind: "audio", revision: 4, name: "声音" }],
    durationTick: 8000, shots: [{ id: "shared-shot", duration: 8 }], titles: { "shared-shot": "同一镜头" }, media: [],
    sources: { "old-take": { url: "/old.mp4", mimeType: "video/mp4", durationMs: 12000 }, "new-take": { url: "/new.mp4", mimeType: "video/mp4", durationMs: 5000 }, "voice-take": { url: "/voice.wav", mimeType: "audio/wav", durationMs: 9000 } },
    materials: [{ takeId: "new-take", entityId: "new-shot", mimeType: "video/mp4", durationMs: 5000 }],
  };
}
const materialInput = (view: FilmTimelineView, operation: "insert" | "overwrite" = "insert") => ({ operation, material: view.materials![0], usageId: "new-usage", trackId: "picture-track", startTick: 1000, sourceInTick: 1000, sourceOutTick: 3000 });

describe("saved sequence editing", () => {
  it("gives a zero-duration PNG a useful still duration without inventing audio or video duration", () => {
    expect(defaultMaterialDurationTick({ mimeType: "image/png", durationMs: 0 })).toBe(3000);
    expect(defaultMaterialDurationTick({ mimeType: "image/jpeg" })).toBe(3000);
    expect(defaultMaterialDurationTick({ mimeType: "video/mp4", durationMs: 0 })).toBe(0);
    expect(defaultMaterialDurationTick({ mimeType: "audio/wav" })).toBe(0);
    expect(defaultMaterialDurationTick({ mimeType: "audio/wav", durationMs: 1234 })).toBe(1234);
    const view = sequence();
    view.sources!["new-take"].durationMs = 0;
    expect(planMaterialPlacement(view, materialInput(view)).error).toContain("真实素材");
  });
  it("inserts once, freezing downstream usages separately even when they share a shot", () => {
    const view = sequence();
    const before = structuredClone(view);
    const plan = planMaterialPlacement(view, materialInput(view));
    expect(plan.error).toBeUndefined();
    const command = plan.preview!.command;
    expect(command.type).toBe("timeline.edit");
    expect(command.usageIds).toEqual(["main", "flashback"]);
    expect(command.entityIds).toEqual(["new-shot", "shared-shot"]);
    expect(command.expected).toMatchObject({ main: 2, flashback: 2, "picture-track": 7 });
    expect(command.expected).not.toHaveProperty("voice");
    expect(command.expected).not.toHaveProperty("caption");
    expect(plan.preview!.changes.map(item => item.id)).toEqual(["new-usage", "main", "flashback"]);
    expect(JSON.stringify(command)).not.toMatch(/take.select|runtime|confirm/);
    expect(view).toEqual(before);
  });

  it("overwrites only the intersecting usage, leaving the second use, sound and captions out of scope", () => {
    const view = sequence();
    const plan = planMaterialPlacement(view, materialInput(view, "overwrite"));
    expect(plan.preview!.command.usageIds).toEqual(["main"]);
    expect(plan.preview!.command.expected).not.toHaveProperty("flashback");
    expect(plan.preview!.changes.map(change => change.id)).toEqual(["new-usage", "main"]);
    expect(plan.preview!.changes[1].action).toContain("两侧源片段保留");
  });

  it("uses real source duration rather than a caller's guessed duration", () => {
    const view = sequence();
    const request = materialInput(view);
    expect(planMaterialPlacement(view, { ...request, sourceOutTick: 5001, material: { ...request.material, durationMs: 100000 } }).error).toContain("真实素材");
    expect(planMaterialPlacement(view, { ...request, sourceInTick: 3000, sourceOutTick: 3000 }).error).toContain("有效");
    expect(planMaterialPlacement(view, { ...request, startTick: Number.MAX_SAFE_INTEGER }).error).toContain("有效");
  });

  it("includes passive neighbors in ripple scope while leaving subtitles independent", () => {
    const view = sequence();
    const plan = planRippleDelete(view, { startTick: 1000, endTick: 3000, trackIds: ["picture-track"] });
    expect(plan.preview!.command.usageIds).toEqual(["main", "flashback"]);
    expect(plan.preview!.command.expected).toEqual({ "picture-track": 7, main: 2, flashback: 2 });
    expect(plan.preview!.note).toContain("字幕和其他轨道保持");
    expect(plan.preview!.changes[1].action).toContain("2.000秒");
    const both = planRippleDelete(view, { startTick: 1000, endTick: 3000, trackIds: ["picture-track", "sound-track"] });
    expect(both.preview!.command.usageIds).toContain("voice");
    expect(both.preview!.command.expected["sound-track"]).toBe(4);
    expect(both.preview!.command.expected).not.toHaveProperty("caption");
  });

  it("refuses locks, inconsistent snapshots and unsupported precision", () => {
    const view = sequence();
    view.tracks![0].locked = true;
    expect(planMaterialPlacement(view, materialInput(view)).error).toContain("锁定");
    view.tracks![0].locked = false;
    view.picture[0].trackRevision = 6;
    expect(planRippleDelete(view, { startTick: 0, endTick: 1000, trackIds: ["picture-track"] }).error).toContain("快照不一致");
    view.picture[0].trackRevision = 7;
    view.picture[0].playbackRate = { numerator: 1, denominator: 3 };
    expect(planClipEdit(view, "main", { operation: "slip", sourceInTick: 3000 }).error).toContain("变速");
    view.picture[0].playbackRate = { numerator: 1, denominator: 1 };
    view.picture[0].timebase = 30000;
    expect(planClipEdit(view, "main", { operation: "move", startTick: 1000 }).error).toContain("时间基");
  });

  it("moves, slips and trims one usage without replacing its source globally", () => {
    const view = sequence();
    const move = planClipEdit(view, "flashback", { operation: "move", startTick: 9000 });
    expect(move.preview!.command.usageIds).toEqual(["flashback"]);
    expect(move.preview!.command.payload).not.toHaveProperty("sourceInTick");
    expect(planClipEdit(view, "flashback", { operation: "move", startTick: 3000 }).error).toContain("重叠");
    const slip = planClipEdit(view, "main", { operation: "slip", sourceInTick: 7000 });
    expect(slip.preview!.command.payload).not.toHaveProperty("startTick");
    expect(slip.preview!.command.payload).not.toHaveProperty("durationTick");
    expect(planClipEdit(view, "main", { operation: "slip", sourceInTick: 9000 }).error).toContain("超出");
    expect(planClipEdit(view, "main", { operation: "trim", startTick: 1000, endTick: 3000 }).preview!.changes[0].action).toContain("源入点2.000秒");
    expect(planClipEdit(view, "main", { operation: "trim", startTick: 0, endTick: 7000 }).error).toContain("重叠");
    expect(planClipEdit(view, "main", { operation: "split", atTick: 0 }).error).toContain("切点");
  });

  it("distinguishes ordinary delete from ripple delete", () => {
    const view = sequence();
    const ordinary = planClipEdit(view, "main", { operation: "delete" });
    const ripple = planRippleDelete(view, { startTick: 0, endTick: 4000, trackIds: ["picture-track"] });
    expect(ordinary.preview!.command.usageIds).toEqual(["main"]);
    expect(ordinary.preview!.changes[0].action).toContain("留下空隙");
    expect(ripple.preview!.command.usageIds).toEqual(["main", "flashback"]);
  });

  it("expires a preview for source edits, locks, captions or new usages but not a renewed asset URL", () => {
    const view = sequence();
    const proposal = planMaterialPlacement(view, materialInput(view)).preview!;
    expect(timelinePreviewIsCurrent(view, proposal)).toBe(true);
    for (const change of [(next: FilmTimelineView) => { next.picture[1].sourceInTick++; }, (next: FilmTimelineView) => { next.tracks![0].locked = true; }, (next: FilmTimelineView) => { next.captions[0].revision++; }, (next: FilmTimelineView) => { next.picture.push(clip("later", 10000, 1000)); }, (next: FilmTimelineView) => { next.sources!["new-take"].durationMs = 2000; }]) {
      const next = structuredClone(view); change(next);
      expect(timelinePreviewIsCurrent(next, proposal)).toBe(false);
    }
    const next = structuredClone(view); next.sources!["new-take"].url = "/renewed-url";
    expect(timelinePreviewIsCurrent(next, proposal)).toBe(true);
  });

  it("preserves non-unit speed when only changing volume and rejects another timebase", () => {
    const old = clip("usage", 0, 3000, { playbackRate: { numerator: 2, denominator: 3 } });
    const command = volumeCommand(old, .4)!;
    expect(command.payload.playbackRate).toEqual({ numerator: 2, denominator: 3 });
    expect(command.payload.sourceInTick).toBe(old.sourceInTick);
    expect(command.payload.durationTick).toBe(old.durationTick);
    expect(volumeCommand({ ...old, timebase: 30000 }, .4)).toBeNull();
  });

  it("only reads persisted usages without restoring deleted shots or promoting a placeholder", () => {
    const saved = clip("placeholder", 0, 3000, { kind: "placeholder", takeId: undefined });
    const view = presentFilmTimeline({ shots: [{ id: "shared-shot", duration: 8 }, { id: "deleted-shot", duration: NaN }], tracks: [{ id: "picture-track", kind: "video", revision: 7 }], clips: [saved], media: [{ shotId: "shared-shot", takeId: "new-take", mimeType: "video/mp4", durationMs: 9000 }] })!;
    expect(view.picture).toEqual([saved]);
    expect(view.picture[0].kind).toBe("placeholder");
    expect(view.picture.some(item => item.entityId === "deleted-shot")).toBe(false);
    expect(view.durationTick).toBe(3000);
  });
});
