import { useEffect, useLayoutEffect, useRef, useState } from "react";
import type { PlannedCommand } from "@/lib/orafo/diff";
import type { FilmTimelineView, TimelineClip, TimelineMaterial, TimelineTrack } from "@/lib/orafo/timeline";
import { timelineCrossTrackSubtitlesUnavailableNotice, timelineEditBoundaryNote, timelineFrameAccurateUnavailableNotice, timelineJlCutUnavailableNotice, trackLockExplanation } from "@/lib/orafo/film-timeline-feedback";
import { defaultMaterialDurationTick, planClipEdit, planMaterialPlacement, planRippleDelete, timelineEditBasis, timelinePreviewIsCurrent, type TimelineEditPlan, type TimelineEditPreview } from "@/lib/orafo/timeline-edit-plan";
import { EditorDraftStatus } from "@/components/editor-draft-status";
import { useEditorDraft } from "@/lib/orafo/use-editor-draft";
import { parseTimelineToolsDraft, type TimelineToolsDraft } from "@/lib/orafo/timeline-editor-draft";

const tickOf = (seconds: number) => Number.isFinite(seconds) ? Math.round(seconds * 1000) : NaN;
const seconds = (tick: number) => `${(tick / 1000).toFixed(3)}秒`;

export function TimelineEditTools({ view, clip, playheadTick, busy, onEdit, draftScope }: { view: FilmTimelineView; clip?: TimelineClip; playheadTick: number; busy: boolean; onEdit: (commands: PlannedCommand[]) => Promise<void>; draftScope?: readonly string[] }) {
  const durableScope = [...(draftScope ?? ['preview']), 'timeline-tools'];
  const localDraft = useEditorDraft(durableScope, parseTimelineToolsDraft);
  const localKey = JSON.stringify(durableScope);
  const initial = (): TimelineToolsDraft => ({ selectedTake: '', trackId: '', sourceIn: 0, sourceOut: 0, start: 0, clipId: clip?.id ?? '', moveTo: (clip?.startTick ?? 0) / 1000, slipTo: (clip?.sourceInTick ?? 0) / 1000, basis: timelineEditBasis(view), materialOpen: !view.picture.length && !view.narration.length });
  const [hydratedScope, setHydratedScope] = useState(localKey);
  const [form, setForm] = useState<TimelineToolsDraft>(() => draftScope && localDraft.snapshot.value || initial());
  const { selectedTake, trackId, sourceIn, sourceOut, start, moveTo, slipTo, materialOpen } = form;
  const [proposal, setProposal] = useState<TimelineEditPreview | null>(null);
  const field = <K extends keyof TimelineToolsDraft>(key: K, value: TimelineToolsDraft[K]) => { if (busy || working || !requireBoundInput()) return; setForm(old => ({ ...old, [key]: value })); setProposal(null); };
  const setTrackId = (value: string) => field('trackId', value);
  const setSourceIn = (value: number) => field('sourceIn', value);
  const setSourceOut = (value: number) => field('sourceOut', value);
  const setStart = (value: number) => field('start', value);
  const setMoveTo = (value: number) => field('moveTo', value);
  const setSlipTo = (value: number) => field('slipTo', value);
  const [notice, setNotice] = useState("");
  const [working, setWorking] = useState(false);
  const sending = useRef(false);
  const tracks = (view.tracks ?? []).filter(track => track.kind === "video" || track.kind === "audio");
  const materials: TimelineMaterial[] = view.materials?.length ? view.materials : view.media.map(item => ({ entityId: item.shotId, takeId: item.takeId, mimeType: item.mimeType, durationMs: item.durationMs, selected: true }));
  const material = materials.find(item => item.takeId === selectedTake);
  const materialSource = material ? view.sources?.[material.takeId] : undefined;
  const materialUsages = material ? [...view.picture, ...view.narration].filter(item => item.takeId === material.takeId) : [];
  const selectedTrack = tracks.find(track => track.id === clip?.trackId);
  const inputMismatch = hydratedScope !== localKey || form.clipId !== (clip?.id ?? '');
  const binding = useRef({ key: localKey, inputClipId: form.clipId, clipId: clip?.id ?? '' });
  binding.current = { key: localKey, inputClipId: form.clipId, clipId: clip?.id ?? '' };
  const disabled = busy || working || inputMismatch;
  const stale = !!proposal && !timelinePreviewIsCurrent(view, proposal);
  const draftConflict = form.basis !== timelineEditBasis(view);

  function requireBoundInput() {
    if (!inputMismatch && binding.current.key === localKey && binding.current.inputClipId === form.clipId && binding.current.clipId === (clip?.id ?? '')) return true;
    setNotice('原输入仍属于先前片段，尚未用于当前选择。请先保留副本并读取当前片段。');
    return false;
  }
  function readCurrentClip() {
    if (busy || working || hydratedScope !== localKey || binding.current.key !== localKey || binding.current.clipId !== (clip?.id ?? '')) return;
    if (draftScope && !localDraft.client.checkpoint()) { setNotice('原输入未能另存，先前片段草稿保持。恢复本机存储或复制输入后再核对。'); return; }
    setForm(old => ({ ...old, clipId: clip?.id ?? '', moveTo: (clip?.startTick ?? 0) / 1000, slipTo: (clip?.sourceInTick ?? 0) / 1000, basis: timelineEditBasis(view) }));
    setProposal(null); setNotice('已保留先前输入副本，并读取当前片段；请重新预览。');
  }

  useLayoutEffect(() => {
    if (hydratedScope === localKey) return;
    setForm(draftScope && localDraft.client.getSnapshot().value || initial()); setProposal(null); setHydratedScope(localKey);
  }, [localKey, hydratedScope, localDraft.client]);
  useLayoutEffect(() => {
    if (!draftScope || hydratedScope !== localKey) return;
    if (JSON.stringify(localDraft.client.getSnapshot().value) !== JSON.stringify(form)) localDraft.client.setValue(form);
  }, [form, localKey, hydratedScope, localDraft.client]);
  useEffect(() => {
    if (!clip || hydratedScope !== localKey || form.clipId === clip.id) return;
    // Selection changes do not overwrite the previous clip's unfinished fields.
    if (draftScope && !localDraft.client.checkpoint()) return;
    setForm(old => ({ ...old, clipId: clip?.id ?? '', moveTo: (clip?.startTick ?? 0) / 1000, slipTo: (clip?.sourceInTick ?? 0) / 1000 })); setProposal(null);
  }, [clip?.id, form.clipId, hydratedScope, localKey, localDraft.client]);

  function choose(takeId: string) {
    if (busy || working || !requireBoundInput()) return;
    const next = materials.find(item => item.takeId === takeId);
    const target = tracks.find(track => next?.mimeType.startsWith("audio/") ? track.kind === "audio" : track.kind === "video");
    if (draftScope && !localDraft.client.checkpoint()) return;
    setForm(old => ({ ...old, selectedTake: takeId, sourceIn: 0, sourceOut: defaultMaterialDurationTick(next) / 1000, start: playheadTick / 1000, trackId: target?.id ?? '', basis: timelineEditBasis(view) })); setProposal(null);
  }
  function prepare(plan: TimelineEditPlan) {
    if (busy || working || !requireBoundInput()) return;
    if (plan.error) { setNotice(plan.error); setProposal(null); }
    else { setForm(old => ({ ...old, basis: timelineEditBasis(view) })); setProposal(plan.preview!); setNotice(""); }
  }
  function place(operation: "insert" | "overwrite") {
    if (!material || busy || working || !requireBoundInput()) return;
    prepare(planMaterialPlacement(view, { operation, material, usageId: crypto.randomUUID(), trackId, startTick: tickOf(start), sourceInTick: tickOf(sourceIn), sourceOutTick: tickOf(sourceOut) }));
  }
  async function send(commands: PlannedCommand[]) {
    if (busy || working || sending.current || !requireBoundInput()) return;
    sending.current = true; setWorking(true); setNotice("");
    try { await onEdit(commands); setProposal(null); setNotice("修改已提交，请以保存状态和回读结果为准。"); }
    catch { setNotice("修改没有完成，请刷新核对原记录后再操作；当前输入已保留。"); }
    finally { sending.current = false; setWorking(false); }
  }
  function trackSwitch(track: TimelineTrack, field: "locked" | "muted") {
    if (!Number.isSafeInteger(track.revision)) return;
    void send([{ type: "track.update", payload: { id: track.id, [field]: !track[field] }, entityIds: [], expected: { [track.id]: track.revision! }, refetchAfter: true }]);
  }

  return <div className="film-edit-tools" aria-label="选段组接与精确编辑">
    {!!draftScope && <EditorDraftStatus snapshot={localDraft.snapshot} onRestore={id => {
      const choice = localDraft.client.getSnapshot().alternatives.find(item => item.id === id);
      if (choice?.value.clipId && choice.value.clipId !== clip?.id) { setNotice('这份选段草稿属于另一个片段，请先在时间线选择原片段，再恢复。'); return; }
      localDraft.client.restore(id); const value = localDraft.client.getSnapshot().value; if (value) { setForm(value); setProposal(null); }
    }} />}
    {inputMismatch && <div role="alert"><p>选段输入仍属于先前片段，当前选择没有使用这份输入。原草稿保留，预览和修改暂不可用。</p><button type="button" disabled={busy || working || hydratedScope !== localKey} onClick={readCurrentClip}>保留副本并读取当前片段</button></div>}
    {draftConflict && <p role="alert">时间线已变化，选段输入仍保留。请重新预览修改范围，再明确确认；旧预览不会恢复。</p>}
    <details className="film-material-picker" open={materialOpen} onToggle={event => { if (event.currentTarget.open !== form.materialOpen) field('materialOpen', event.currentTarget.open); }}>
      <summary>选段组接</summary>
      <div className="film-edit-fields">
        <label>素材<select aria-label="组接素材" value={selectedTake} disabled={disabled} onChange={event => choose(event.target.value)}><option value="">选择工程中的真实素材</option>{materials.map(item => <option value={item.takeId} key={item.takeId}>{item.title || view.titles[item.entityId] || "素材"} · {item.mimeType.split("/")[0]} · {item.selected === true ? "节点已采用" : "节点未采用"} · {item.takeId.slice(0, 8)}</option>)}</select></label>
        {selectedTake && !material && <p role="status">原选择已不可用。没有借用其他素材，请刷新后明确重新选择。</p>}
        {material && <>
          <p className="film-tool-note">原 Take：<code>{material.takeId}</code>{material.assetId && <> · 原 Asset：<code>{material.assetId}</code></>}{material.sourceRunId && <> · 来源 Run：<code>{material.sourceRunId}</code></>}。当前用于 {materialUsages.length} 处片段。{material.selected === true ? "节点已采用；本次仍仅编辑列出的使用位置。" : "节点未采用；确认组接仅使用这份原件，不改变节点采用，也不替换其他片段。"}</p>
          {materialSource && (material.mimeType.startsWith("image/") ? <img src={materialSource.url} alt="组接素材实际预览" style={{ maxWidth: 240, maxHeight: 135, objectFit: "contain" }} /> : material.mimeType.startsWith("video/") ? <video src={materialSource.url} controls playsInline preload="metadata" aria-label="组接素材实际预览" style={{ maxWidth: 240, maxHeight: 135 }} /> : <audio src={materialSource.url} controls preload="metadata" aria-label="组接素材实际预览" />)}
          <label>轨道<select aria-label="目标轨道" value={trackId} disabled={disabled} onChange={event => setTrackId(event.target.value)}>{tracks.map(track => <option key={track.id} value={track.id}>{track.name || track.kind}{track.locked ? "（已锁定）" : ""}</option>)}</select></label>
          <label>源入点<input data-draft-field="timeline-material-in" aria-label="素材源入点" type="number" step={0.001} min={0} value={sourceIn} disabled={disabled} onChange={event => setSourceIn(Number(event.target.value))} /></label>
          <label>{material.mimeType.startsWith("image/") ? "显示时长" : "源出点"}<input data-draft-field="timeline-material-out" aria-label="素材源出点" type="number" step={0.001} min={0} value={sourceOut} disabled={disabled} onChange={event => setSourceOut(Number(event.target.value))} /></label>
          <label>放到<input data-draft-field="timeline-material-start" aria-label="素材时间线开始" type="number" step={0.001} min={0} value={start} disabled={disabled} onChange={event => setStart(Number(event.target.value))} /></label>
          <button type="button" disabled={disabled} onClick={() => setStart(playheadTick / 1000)}>放到播放头</button>
          <button type="button" disabled={disabled} onClick={() => place("insert")}>预览插入</button>
          <button type="button" disabled={disabled} onClick={() => place("overwrite")}>预览覆盖</button>
          <p className="film-tool-note">单位为秒，精确到毫秒。插入会后推本轨片段；覆盖保留区间外的源片段。字幕和其他轨道不随动。</p>
          <p className="film-tool-note" role="note">{timelineCrossTrackSubtitlesUnavailableNotice()}</p>
        </>}
        {!materials.length && <p className="film-tool-note">工程中还没有可读取的图片、视频或声音。先将真实素材导入工程，再来选段。</p>}
      </div>
    </details>
    {clip && <div className="film-edit-fields" aria-label="片段源区间与精确位置">
      <span className="film-tool-heading">{view.titles[clip.entityId] || "当前片段"} · {selectedTrack?.name || "轨道"}</span>
      <label>移到<input data-draft-field="timeline-move-to" aria-label="移动到秒数" type="number" min={0} step={0.001} value={moveTo} disabled={disabled || selectedTrack?.locked} onChange={event => setMoveTo(Number(event.target.value))} /></label>
      <button type="button" disabled={disabled || selectedTrack?.locked} onClick={() => prepare(planClipEdit(view, clip.id, { operation: "move", startTick: tickOf(moveTo) }))}>预览精确移动</button>
      {clip.kind === "media" && <><label>源入点<input data-draft-field="timeline-slip-to" aria-label="片段源入点" type="number" min={0} step={0.001} value={slipTo} disabled={disabled || selectedTrack?.locked} onChange={event => setSlipTo(Number(event.target.value))} /></label><span className="film-tool-note">当前源出点 {seconds(clip.sourceInTick + clip.durationTick)}</span><button type="button" disabled={disabled || selectedTrack?.locked} onClick={() => prepare(planClipEdit(view, clip.id, { operation: "slip", sourceInTick: tickOf(slipTo) }))}>预览滑移</button></>}
      <button type="button" disabled={disabled || selectedTrack?.locked} onClick={() => prepare(planRippleDelete(view, { startTick: clip.startTick, endTick: clip.startTick + clip.durationTick, trackIds: [clip.trackId] }))}>波纹删除本轨</button>
      <p className="film-tool-note">只修改当前使用位置。波纹删除仅关闭本轨空隙，字幕和其他轨道需单独调整。当前精剪支持毫秒时间基和原速。</p>
      <p className="film-tool-note" role="note">{timelineEditBoundaryNote()} {timelineFrameAccurateUnavailableNotice()} {timelineJlCutUnavailableNotice()}</p>
    </div>}
    <div className="film-track-settings" aria-label="轨道设置"><p className="film-tool-note">{trackLockExplanation()}</p>{tracks.map(track => <span key={track.id}><span>{track.name || track.kind}</span><button type="button" disabled={disabled || !Number.isSafeInteger(track.revision)} aria-pressed={!!track.locked} onClick={() => trackSwitch(track, "locked")}>{track.locked ? "解锁" : "锁定"}</button><button type="button" disabled={disabled || !Number.isSafeInteger(track.revision)} aria-pressed={!!track.muted} onClick={() => trackSwitch(track, "muted")}>{track.muted ? "取消静音" : "静音"}</button></span>)}</div>
    {notice && <p className="film-export-status" role="status">{notice}</p>}
    {proposal && <div className="film-edit-preview" aria-label="修改范围预览"><div><strong>{proposal.title}</strong><button type="button" disabled={working} onClick={() => setProposal(null)}>取消预览</button></div><ul>{proposal.changes.map(change => <li key={change.id}><span>{change.label}</span><span>{change.action}</span></li>)}</ul><p>{proposal.note}</p>{stale && <p role="alert">时间线已变化，此预览已过期，请重新选择操作。</p>}<button type="button" className="film-apply" disabled={disabled || stale} onClick={() => { if (!requireBoundInput()) return; if (!timelinePreviewIsCurrent(view, proposal)) { setNotice("时间线已变化，请重新预览修改范围。"); return; } void send([proposal.command]); }}>确认修改</button></div>}
  </div>;
}
