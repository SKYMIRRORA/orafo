import type { PlannedCommand } from "./diff";
import { deleteClipCommand, moveCommand, splitCommand, trimCommand, type FilmTimelineView, type TimelineClip, type TimelineMaterial, type TimelineTrack } from "./timeline";

export type TimelineEditPreview = {
  title: string;
  basis: string;
  command: PlannedCommand;
  changes: { id: string; label: string; action: string }[];
  note: string;
};
export type TimelineEditPlan = { preview: TimelineEditPreview; error?: never } | { error: string; preview?: never };

const fail = (error: string): TimelineEditPlan => ({ error });
const safeTick = (value: number) => Number.isSafeInteger(value) && value >= 0;
const endOf = (clip: TimelineClip) => clip.startTick + clip.durationTick;
const allClips = (view: FilmTimelineView) => [...view.picture, ...view.narration];
const seconds = (tick: number) => `${(tick / 1000).toFixed(3)}秒`;
const unitRate = (clip: TimelineClip) => !clip.playbackRate || (clip.playbackRate.numerator === 1 && clip.playbackRate.denominator === 1);

export function defaultMaterialDurationTick(material: Pick<TimelineMaterial, "mimeType" | "durationMs"> | undefined) {
  if (material?.mimeType.startsWith("image/")) return 3000;
  return material && Number.isSafeInteger(material.durationMs) && material.durationMs! > 0 ? material.durationMs! : 0;
}

// This is a stale-preview guard, not a replacement for the server's revision/scope checks.
export function timelineEditBasis(view: FilmTimelineView) {
  return JSON.stringify({
    tracks: (view.tracks ?? []).slice().sort((a, b) => a.id.localeCompare(b.id)),
    clips: allClips(view).slice().sort((a, b) => a.id.localeCompare(b.id)),
    captions: view.captions.slice().sort((a, b) => a.id.localeCompare(b.id)),
    materials: (view.materials ?? []).slice().sort((a, b) => a.takeId.localeCompare(b.takeId)),
    sources: Object.fromEntries(Object.entries(view.sources ?? {}).sort(([a], [b]) => a.localeCompare(b)).map(([id, source]) => [id, { mimeType: source.mimeType, durationMs: source.durationMs }])),
  });
}

export function timelinePreviewIsCurrent(view: FilmTimelineView, preview: TimelineEditPreview) {
  return timelineEditBasis(view) === preview.basis;
}

function trackFor(view: FilmTimelineView, clip: TimelineClip): TimelineTrack | undefined {
  return view.tracks?.find(track => track.id === clip.trackId);
}

function editGuard(view: FilmTimelineView, clips: TimelineClip[], tracks: TimelineTrack[]) {
  if (!tracks.length || tracks.some(track => track.locked)) return "涉及的轨道已锁定，请先解锁。";
  if (tracks.some(track => !Number.isSafeInteger(track.revision))) return "轨道版本尚未读全，请刷新后再修改。";
  if (clips.some(clip => !Number.isSafeInteger(clip.revision) || !Number.isSafeInteger(clip.trackRevision))) return "片段版本尚未读全，请刷新后再修改。";
  if (clips.some(clip => tracks.find(track => track.id === clip.trackId)?.revision !== clip.trackRevision)) return "片段与轨道快照不一致，请刷新后再修改。";
  if (clips.some(clip => (clip.timebase ?? 1000) !== 1000 || (clip.sourceTimebase ?? 1000) !== 1000 || !unitRate(clip))) return "此片段使用了其他时间基或变速，请先保留原片段；当前编辑只支持毫秒时间基和原速。";
  if (clips.some(clip => !safeTick(clip.startTick) || !safeTick(clip.sourceInTick) || !Number.isSafeInteger(clip.durationTick) || clip.durationTick < 1 || !safeTick(endOf(clip)))) return "片段时间范围无效，请先核对原工程。";
  if (clips.some(clip => !allClips(view).some(saved => saved.id === clip.id))) return "片段不在当前时间线，请重新选择。";
  return null;
}

function expectedFor(clips: TimelineClip[], tracks: TimelineTrack[]): Record<string, number> {
  return Object.fromEntries([...tracks.map(track => [track.id, track.revision!] as const), ...clips.map(clip => [clip.id, clip.revision!] as const)]);
}

function preview(view: FilmTimelineView, title: string, command: PlannedCommand, changes: TimelineEditPreview["changes"], note = "仅修改列出的媒体使用位置；字幕和其他轨道保持原来的时间。确认后由服务端校验并保存，预览不会修改工程。"): TimelineEditPlan {
  return { preview: { title, basis: timelineEditBasis(view), command, changes, note } };
}

function labelOf(view: FilmTimelineView, clip: TimelineClip) {
  return `${view.titles[clip.entityId] || "片段"}（${seconds(clip.startTick)}—${seconds(endOf(clip))}）`;
}

function sourceAllowed(view: FilmTimelineView, clip: TimelineClip, sourceIn: number, duration: number) {
  if (!safeTick(sourceIn) || !Number.isSafeInteger(duration) || duration < 1 || !safeTick(sourceIn + duration)) return false;
  if (clip.kind === "placeholder") return true;
  const source = clip.takeId ? view.sources?.[clip.takeId] : undefined;
  if (!source) return false;
  if (source.mimeType.startsWith("image/")) return sourceIn === 0;
  return Number.isSafeInteger(source.durationMs) && sourceIn + duration <= source.durationMs!;
}

export function planClipEdit(view: FilmTimelineView, usageId: string, input: { operation: "move"; startTick: number } | { operation: "slip"; sourceInTick: number } | { operation: "trim"; startTick: number; endTick: number } | { operation: "split"; atTick: number } | { operation: "delete" }): TimelineEditPlan {
  const clip = allClips(view).find(item => item.id === usageId);
  if (!clip) return fail("请先选择一个已保存的片段。");
  const track = trackFor(view, clip);
  if (!track) return fail("轨道资料尚未读全，请刷新后再修改。");
  const blocked = editGuard(view, [clip], [track]);
  if (blocked) return fail(blocked);
  let command: PlannedCommand | null = null;
  let action = "";
  let title = "";
  switch (input.operation) {
    case "move": {
      const end = input.startTick + clip.durationTick;
      if (!safeTick(input.startTick) || !safeTick(end)) return fail("开始位置必须是有效的非负毫秒数。");
      if (input.startTick === clip.startTick) return fail("片段已经在这个位置。");
      if (allClips(view).some(other => other.id !== clip.id && other.trackId === clip.trackId && input.startTick < endOf(other) && end > other.startTick)) return fail("移动后会与同轨片段重叠，请改用插入或覆盖。");
      command = moveCommand(clip, input.startTick);
      title = "移动这一处片段";
      action = `移到${seconds(input.startTick)}，源入点与时长保持`;
      break;
    }
    case "slip":
      if (clip.kind !== "media" || !sourceAllowed(view, clip, input.sourceInTick, clip.durationTick)) return fail("源范围超出了真实素材，或素材时长还没有读出。");
      if (input.sourceInTick === clip.sourceInTick) return fail("源入点没有变化。");
      command = { type: "timeline.edit", payload: { operation: "slip", usageId: clip.id, sourceInTick: input.sourceInTick }, entityIds: [clip.entityId], usageIds: [clip.id], expected: expectedFor([clip], [track]), refetchAfter: true };
      title = "滑移源片段";
      action = `源入点改为${seconds(input.sourceInTick)}，时间线位置与时长保持`;
      break;
    case "trim": {
      if (!safeTick(input.startTick) || !safeTick(input.endTick) || input.endTick <= input.startTick) return fail("请输入有效的时间线开始与结束位置。");
      const sourceIn = clip.sourceInTick + input.startTick - clip.startTick;
      if (!sourceAllowed(view, clip, sourceIn, input.endTick - input.startTick)) return fail("裁剪超出了真实源素材，或素材时长还没有读出。");
      if (allClips(view).some(other => other.id !== clip.id && other.trackId === clip.trackId && input.startTick < endOf(other) && input.endTick > other.startTick)) return fail("裁剪后会与同轨片段重叠，请先调整相邻片段。");
      if (input.startTick === clip.startTick && input.endTick === endOf(clip)) return fail("裁剪范围没有变化。");
      command = trimCommand(clip, input.startTick, input.endTick);
      title = "裁剪这一处片段";
      action = `保留${seconds(input.startTick)}—${seconds(input.endTick)}，源入点${seconds(sourceIn)}`;
      break;
    }
    case "split":
      command = splitCommand(clip, input.atTick);
      title = "在播放头拆分";
      action = `在${seconds(input.atTick)}拆为两个使用位置，源区间相接`;
      break;
    case "delete":
      command = deleteClipCommand(clip);
      title = "删除这一处片段";
      action = "删除并留下空隙，其他使用位置不移动";
  }
  if (!command) return fail("这个切点或范围不能修改，请核对播放头与片段边界。");
  return preview(view, title, command, [{ id: clip.id, label: labelOf(view, clip), action }]);
}

export function planRippleDelete(view: FilmTimelineView, input: { startTick: number; endTick: number; trackIds: string[] }): TimelineEditPlan {
  const { startTick: start, endTick: end } = input;
  if (!safeTick(start) || !safeTick(end) || end <= start || !input.trackIds.length) return fail("请明确波纹删除范围和影响轨道。");
  const ids = [...new Set(input.trackIds)];
  const tracks = ids.flatMap(id => view.tracks?.find(track => track.id === id) ?? []);
  if (tracks.length !== ids.length || tracks.some(track => track.kind !== "video" && track.kind !== "audio")) return fail("当前波纹删除只支持明确选择的画面或声音轨道，字幕需单独调整。");
  const affected = allClips(view).filter(clip => ids.includes(clip.trackId) && endOf(clip) > start);
  const blocked = editGuard(view, affected, tracks);
  if (blocked) return fail(blocked);
  if (!affected.length) return fail("所选范围后没有需要修改的片段。");
  const command: PlannedCommand = { type: "timeline.edit", payload: { operation: "rippleDelete", startTick: start, endTick: end, trackIds: ids }, entityIds: [...new Set(affected.map(clip => clip.entityId))], usageIds: affected.map(clip => clip.id), expected: expectedFor(affected, tracks), refetchAfter: true };
  const changes = affected.map(clip => ({ id: clip.id, label: labelOf(view, clip), action: clip.startTick >= end ? `前移${seconds(end - start)}` : clip.startTick < start && endOf(clip) > end ? "删除中间选段，前后两段保留并合拢" : clip.startTick < start ? "保留删除范围之前的源片段" : endOf(clip) > end ? "保留范围之后的源片段并前移" : "删除此使用位置" }));
  return preview(view, `波纹删除${seconds(start)}—${seconds(end)}`, command, changes);
}

export function planMaterialPlacement(view: FilmTimelineView, input: { operation: "insert" | "overwrite"; material: TimelineMaterial; usageId: string; trackId: string; startTick: number; sourceInTick: number; sourceOutTick: number }): TimelineEditPlan {
  const { material, startTick: start, sourceInTick: sourceIn, sourceOutTick: sourceOut } = input;
  const track = view.tracks?.find(item => item.id === input.trackId);
  if (!track || !material.takeId || !material.entityId || !input.usageId || allClips(view).some(clip => clip.id === input.usageId)) return fail("请选择已读出的素材与轨道，再重新预览。");
  if (!safeTick(start) || !safeTick(sourceIn) || !safeTick(sourceOut) || sourceOut <= sourceIn || !safeTick(start + sourceOut - sourceIn)) return fail("请输入有效的源入点、源出点和时间线开始位置。");
  const source = view.sources?.[material.takeId];
  if (!source || source.mimeType !== material.mimeType) return fail("素材文件尚未读出，不能放入时间线。");
  const still = material.mimeType.startsWith("image/");
  if (still ? sourceIn !== 0 : !Number.isSafeInteger(source.durationMs) || sourceOut > source.durationMs!) return fail("选段超出了真实素材时长；静态图片的源入点应为零。");
  if ((track.kind === "video" && !still && !material.mimeType.startsWith("video/")) || (track.kind === "audio" && !material.mimeType.startsWith("audio/") && !material.mimeType.startsWith("video/")) || (track.kind !== "video" && track.kind !== "audio")) return fail("这个素材与所选轨道不兼容。");
  const duration = sourceOut - sourceIn;
  const finish = start + duration;
  const affected = allClips(view).filter(clip => clip.trackId === track.id && endOf(clip) > start && (input.operation === "insert" || clip.startTick < finish));
  const blocked = editGuard(view, affected, [track]);
  if (blocked) return fail(blocked);
  if (input.operation === "insert" && affected.some(clip => !safeTick(endOf(clip) + duration))) return fail("插入后的时间超出可保存范围。");
  const command: PlannedCommand = {
    type: "timeline.edit",
    payload: { operation: input.operation, clip: { id: input.usageId, entityId: material.entityId, takeId: material.takeId, kind: "media", trackId: track.id, startTick: start, sourceInTick: sourceIn, durationTick: duration, timebase: 1000, sourceTimebase: 1000, playbackRate: { numerator: 1, denominator: 1 }, volume: 1 } },
    entityIds: [...new Set([material.entityId, ...affected.map(clip => clip.entityId)])], usageIds: affected.map(clip => clip.id), expected: expectedFor(affected, [track]), refetchAfter: true,
  };
  const changes = affected.map(clip => ({ id: clip.id, label: labelOf(view, clip), action: input.operation === "insert" ? clip.startTick >= start ? `后移${seconds(duration)}` : "在插入点拆分，后半段后移" : clip.startTick < start && endOf(clip) > finish ? "覆盖中段，两侧源片段保留" : "覆盖相交区间，其余源片段保留" }));
  changes.unshift({ id: input.usageId, label: material.title || view.titles[material.entityId] || "新片段", action: `源${seconds(sourceIn)}—${seconds(sourceOut)}放到${seconds(start)}` });
  return preview(view, input.operation === "insert" ? "插入选段" : "覆盖选段", command, changes);
}
