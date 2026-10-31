"use client";

import { useEffect, useLayoutEffect, useRef, useState, type MouseEvent as ReactMouseEvent } from "react";
import { captionEditCommand } from "@/lib/orafo/caption";
import type { PlannedCommand } from "@/lib/orafo/diff";
import { shownError } from "@/lib/orafo/shown-error";
import { filmCheckNotice, filmExportAction, filmExportProblems, type FilmExportProblem } from "@/lib/orafo/film-export";
import {
  deleteClipCommand,
  fadeCommand,
  shotAtPlayhead,
  splitCommand,
  trimCommand,
  volumeCommand,
  type FilmTimelineView,
  type TimelineCaption,
  type TimelineClip,
} from "@/lib/orafo/timeline";
import { replaceOffers, replaceTakeCommand, type ReplaceCandidate } from "@/lib/orafo/replace-take";
import { formatDuration } from "@/lib/studio";
import { TimelineEditTools } from "./timeline-edit-tools";
import { TimelineRecovery } from "./timeline-recovery";
import { ChangeSetPreview } from "./change-set-preview";
import { MediaCandidateReviewLauncher } from "./media-candidate-review";
import type { TimelineCommandScope } from "@/lib/orafo/timeline-command-journal";
import { resolveTimelineUsageLocation, type TimelineLocationRequest } from "@/lib/orafo/timeline-location";
import { FunctionHelp } from "@/components/function-help";
import { AiPreviewFrame } from "@/components/ai-preview-mark";
import { EditorDraftStatus } from "@/components/editor-draft-status";
import { useEditorDraft } from "@/lib/orafo/use-editor-draft";
import { useDraftPosition } from "@/lib/orafo/use-draft-position";
import { emptyTimelineForm, parseTimelineFormDraft, timelineFieldsFor, timelineFieldsMatch, timelineFormConflict, timelineSelectionBaseline, type TimelineFormDraft, type TimelineSelection } from "@/lib/orafo/timeline-editor-draft";
import { TimelineAudioPreview, timelinePreviewFrame, type TimelineAudioLease } from '@/lib/orafo/timeline-audio-preview';
import "./film-timeline.css";

type TimelineApi = { toggle: () => void; seek: (delta: number) => void };

function SyncedMedia({ clip, source, tick, playing, muted, onBlocked, onLimit, mixer }: { clip: TimelineClip; source: { url: string; mimeType: string }; tick: number; playing: boolean; muted?: boolean; onBlocked: (message:string) => void; onLimit:(message:string|null)=>void; mixer:TimelineAudioPreview }) {
  const element = useRef<HTMLVideoElement & HTMLAudioElement>(null);
  const lease=useRef<TimelineAudioLease|null>(null),callbacks=useRef({onBlocked,onLimit});callbacks.current={onBlocked,onLimit};
  useLayoutEffect(() => {
    const media=element.current;if(!media)return;
    const current=mixer.register(media,source.url,{onBlocked:message=>callbacks.current.onBlocked(message),onLimit:message=>callbacks.current.onLimit(message)});lease.current=current;
    return()=>{current.release();if(lease.current===current)lease.current=null;};
  },[mixer,source.url,source.mimeType]);
  useEffect(()=>{try{lease.current?.sync(timelinePreviewFrame(clip,tick,playing,muted));}catch(error){lease.current?.fail(shownError(error, '时间线预览暂时无法同步。'));}},[clip,source.url,source.mimeType,tick,playing,muted,mixer]);
  return source.mimeType.startsWith("video/") ? <video ref={element} src={source.url} playsInline preload="auto" aria-label="时间线画面" /> : <audio ref={element} src={source.url} preload="auto" />;
}

function clock(tick: number) {
  return formatDuration(Math.max(0, tick) / 1000);
}

function Block({ clip, title, selected, duration, className, onSelect }: { clip: TimelineClip | TimelineCaption; title: string; selected: boolean; duration: number; className: string; onSelect: () => void }) {
  const start = "startTick" in clip ? clip.startTick : 0;
  const length = "durationTick" in clip ? clip.durationTick : clip.endTick - clip.startTick;
  return (
    <button
      type="button"
      data-timeline-usage={clip.id}
      className={`film-block ${className}${selected ? " is-selected" : ""}`}
      style={{ left: `${(start / duration) * 100}%`, width: `${(length / duration) * 100}%` }}
      aria-pressed={selected}
      onClick={() => onSelect()}
    >
      {title}
    </button>
  );
}

type ExportShot = { id: string; duration: number; kind?: string; notes?: string; title?: string; image?: string; takeId?: string };

export function FilmTimeline({ view, shots = [], candidates = [], busy: incomingBusy, apiRef, onClose, onEdit, onShot, onSubtitles, onExport, onAssemble, readOnly = false, commandScope, onRecovered, draftScope, locationRequest, lifetimeSignal, isPlaybackCurrent }: { view: FilmTimelineView | null; shots?: ExportShot[]; candidates?: ReplaceCandidate[]; busy: boolean; apiRef: { current: TimelineApi | null }; onClose: () => void; onEdit: (commands: PlannedCommand[]) => Promise<void>; onShot: (shotId: string | null) => void; onSubtitles?: (captionCount: number) => Promise<void>; onExport?: () => void; onAssemble?: () => Promise<void>; readOnly?: boolean; commandScope?: TimelineCommandScope; onRecovered?: () => Promise<unknown>; draftScope?: readonly string[]; locationRequest?: TimelineLocationRequest | null; lifetimeSignal?:AbortSignal; isPlaybackCurrent?:()=>boolean }) {
  const [pendingCommands, setPendingCommands] = useState(0);
  const [timelineZoom, setTimelineZoom] = useState(1), [locateQuery, setLocateQuery] = useState(''), [rereading, setRereading] = useState(false);
  const rereadRequest = useRef(0);
  useEffect(() => { setRereading(false); return () => { rereadRequest.current++; }; }, [draftScope?.join(':'), lifetimeSignal]);
  const busy = incomingBusy || pendingCommands > 0;
  const durableScope = [...(draftScope ?? ['preview']), 'timeline-form'];
  const localDraft = useEditorDraft(durableScope, parseTimelineFormDraft);
  const localKey = JSON.stringify(durableScope);
  const [hydratedScope, setHydratedScope] = useState(localKey);
  const [form, setForm] = useState<TimelineFormDraft>(() => draftScope && !readOnly && localDraft.snapshot.value || emptyTimelineForm());
  const { tick, selected, showPicture, startSeconds, endSeconds, volume, fadeIn, fadeOut, captionText } = form;
  const setTick = (value: number | ((value: number) => number)) => setForm(old => ({ ...old, tick: typeof value === 'function' ? value(old.tick) : value }));
  const setShowPicture = (value: boolean | ((value: boolean) => boolean)) => setForm(old => ({ ...old, showPicture: typeof value === 'function' ? value(old.showPicture) : value }));
  const setStartSeconds = (value: number) => setForm(old => ({ ...old, startSeconds: value }));
  const setEndSeconds = (value: number) => setForm(old => ({ ...old, endSeconds: value }));
  const setVolume = (value: number) => setForm(old => ({ ...old, volume: value }));
  const setFadeIn = (value: number) => setForm(old => ({ ...old, fadeIn: value }));
  const setFadeOut = (value: number) => setForm(old => ({ ...old, fadeOut: value }));
  const setCaptionText = (value: string) => setForm(old => ({ ...old, captionText: value }));
  const root = useRef<HTMLElement>(null);
  const positionError = useDraftPosition(durableScope, root, !!draftScope && !readOnly && !!view && !busy && hydratedScope === localKey);
  const [playing, setPlaying] = useState(false);
  const handledLocation = useRef('');

  const [starting,setStarting]=useState(false),[previewLimits,setPreviewLimits]=useState<Record<string,string>>({});
  const playbackControl=useRef({intent:false,request:0}),playbackOwner=useRef({lifetimeSignal,isPlaybackCurrent});playbackOwner.current={lifetimeSignal,isPlaybackCurrent};
  const mixerRef=useRef<TimelineAudioPreview|null>(null);
  if(!mixerRef.current)mixerRef.current=new TimelineAudioPreview({origin:typeof location==='undefined'?'':location.origin,isCurrent:()=>!playbackOwner.current.lifetimeSignal?.aborted&&(playbackOwner.current.isPlaybackCurrent?.()??true)});
  const mixer=mixerRef.current;
  const [problems, setProblems] = useState<FilmExportProblem[]>([]);
  const [notice, setNotice] = useState("");
  const [exporting, setExporting] = useState(false);
  const durationRef = useRef(1000);
  const shotRef = useRef<string | null>(null);
  const onShotRef = useRef(onShot);
  onShotRef.current = onShot;
  const duration = view?.durationTick ?? 1000;
  durationRef.current = duration;
  // Commands use the read baseline, never a later revision attached to old input.
  const picture = selected?.kind === "picture" ? form.baseline?.clip ?? undefined : undefined;
  const narration = selected?.kind === "narration" ? form.baseline?.clip ?? undefined : undefined;
  const caption = selected?.kind === "caption" ? form.baseline?.caption ?? undefined : undefined;
  const clip = picture ?? narration;
  const draftConflict = !!selected && (!view || timelineFormConflict(form, view));
  const selectedTrackLocked = !!view?.tracks?.find(track => track.id === clip?.trackId)?.locked;
  const mediaPicture = picture?.kind === "media" ? picture : undefined;
  const offers = mediaPicture ? replaceOffers(mediaPicture, candidates) : [];
  const adoptedPictureTake = mediaPicture ? shots.find(shot => shot.id === mediaPicture.entityId)?.takeId : undefined;
  const activePicture = view?.picture.find(clip => tick >= clip.startTick && tick < clip.startTick + clip.durationTick);
  const pictureSource = activePicture?.takeId ? view?.sources?.[activePicture.takeId] : undefined;
  const currentCaption = view?.captions.find(caption => tick >= caption.startTick && tick < caption.endTick);
  const onPlaybackBlocked = (message:string) => {playbackControl.current.intent=false;++playbackControl.current.request;mixer.pause();setStarting(false);setPlaying(false);setNotice(message);};
  const onPreviewLimit=(key:string,message:string|null)=>setPreviewLimits(old=>{if((old[key]??null)===message)return old;const next={...old};if(message)next[key]=message;else delete next[key];return next;});
  function togglePlayback(){
    if(!mixer.isCurrent())return;
    const control=playbackControl.current;const request=++control.request;
    if(control.intent){control.intent=false;mixer.pause();setStarting(false);setPlaying(false);return;}
    control.intent=true;setStarting(true);
    const anticipated=view?[...view.picture,...view.narration].flatMap(clip=>{const source=clip.takeId?view.sources?.[clip.takeId]:undefined;return source&&/^(audio|video)\//.test(source.mimeType)?[source.url]:[];}):[];
    void mixer.start(anticipated).then(started=>{if(request!==control.request||!mixer.isCurrent())return;setStarting(false);control.intent=started;setPlaying(started);}).catch(error=>{if(request===control.request&&mixer.isCurrent())onPlaybackBlocked(shownError(error, '时间线预览暂时无法播放。'));});
  }
  const toggleRef=useRef(togglePlayback);toggleRef.current=togglePlayback;
  useLayoutEffect(()=>{
    const node=root.current;if(!node)return;
    playbackControl.current.intent=false;++playbackControl.current.request;setStarting(false);setPlaying(false);setPreviewLimits({});
    return mixer.bind(node,lifetimeSignal,()=>{playbackControl.current.intent=false;++playbackControl.current.request;setStarting(false);setPlaying(false);});
  },[mixer,localKey,lifetimeSignal]);

  useEffect(() => {
    apiRef.current = {
      toggle: () => toggleRef.current(),
      seek: (delta) => setTick((value) => Math.max(0, Math.min(durationRef.current, value + delta))),
    };
    return () => { apiRef.current = null; };
  }, [apiRef]);

  useEffect(() => {
    if (!playing) return;
    let last = performance.now();
    let frame = 0;
    const step = (now: number) => {
      const delta = now - last;
      last = now;
      setTick((value) => Math.min(durationRef.current, value + delta));
      frame = requestAnimationFrame(step);
    };
    frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  }, [playing]);

  useEffect(() => {
    if (playing && tick >= duration) {playbackControl.current.intent=false;++playbackControl.current.request;mixer.pause();setPlaying(false);}
  }, [playing, tick, duration]);

  useEffect(() => {
    const shot = view ? shotAtPlayhead(view.picture, tick) : null;
    if (shot === shotRef.current) return;
    shotRef.current = shot;
    onShotRef.current(shot);
  }, [tick, view]);

  useLayoutEffect(() => {
    if (hydratedScope === localKey) return;
    setForm(draftScope && !readOnly && localDraft.client.getSnapshot().value || emptyTimelineForm());
    setPlaying(false); setHydratedScope(localKey);
  }, [localKey, hydratedScope, localDraft.client, readOnly]);
  useLayoutEffect(() => {
    if (!draftScope || readOnly || hydratedScope !== localKey) return;
    if (JSON.stringify(localDraft.client.getSnapshot().value) !== JSON.stringify(form)) localDraft.client.setValue(form);
  }, [localKey, hydratedScope, form, localDraft.client, readOnly]);
  useEffect(() => {
    if (!view || !selected || !draftConflict || hydratedScope !== localKey) return;
    const current = timelineSelectionBaseline(view, selected);
    // Unedited fields follow fresh reads; a successful save may also match them.
    if (current && (timelineFieldsMatch(form, form.baseline) || timelineFieldsMatch(form, current))) setForm(old => ({ ...old, baseline: current, ...timelineFieldsFor(current) }));
  }, [view, form, draftConflict, hydratedScope, localKey]);

  function selectItem(next: TimelineSelection) {
    if (!view || selected?.id === next.id && selected.kind === next.kind) return;
    if (draftScope && !timelineFieldsMatch(form, form.baseline) && !localDraft.client.checkpoint()) return;
    const baseline = timelineSelectionBaseline(view, next);
    if (baseline) setForm(old => ({ ...old, selected: next, baseline, ...timelineFieldsFor(baseline) }));
  }
  useEffect(() => {
    if (!locationRequest || handledLocation.current === locationRequest.requestId || !view || incomingBusy || hydratedScope !== localKey) return;
    handledLocation.current = locationRequest.requestId;
    const location = resolveTimelineUsageLocation(view, locationRequest);
    if (!location) { setNotice('此片段已变化，请重新读取原任务关联。'); return; }
    if (draftScope && !timelineFieldsMatch(form, form.baseline) && !localDraft.client.checkpoint()) { setNotice('原剪辑输入尚未保存在本机，请保留输入后再定位。'); return; }
    const selection: TimelineSelection = { kind: location.kind, id: location.id };
    const baseline = timelineSelectionBaseline(view, selection);
    if (!baseline) return;
    playbackControl.current.intent = false; ++playbackControl.current.request;
    mixer.pause(); setStarting(false);
    setPlaying(false);
    setForm(old => ({ ...old, selected: selection, baseline, ...timelineFieldsFor(baseline), tick: location.startTick }));
    setNotice('已定位片段使用位置。');
    const frame = requestAnimationFrame(() => {
      const target = Array.from(root.current?.querySelectorAll<HTMLButtonElement>('[data-timeline-usage]') ?? []).find(element => element.dataset.timelineUsage === location.id);
      target?.scrollIntoView({ block: 'nearest', inline: 'nearest' }); target?.focus({ preventScroll: true });
    });
    return () => cancelAnimationFrame(frame);
  }, [locationRequest, view, incomingBusy, hydratedScope, localKey, localDraft.client, mixer]);
  function readCurrentSelection() {
    if (!view || !selected || draftScope && !localDraft.client.checkpoint()) return;
    const baseline = timelineSelectionBaseline(view, selected);
    setForm(old => baseline ? { ...old, baseline, ...timelineFieldsFor(baseline) } : { ...emptyTimelineForm(), tick: old.tick, showPicture: old.showPicture });
  }

  function seek(event: ReactMouseEvent<HTMLDivElement>) {
    const bounds = event.currentTarget.getBoundingClientRect();
    const ratio = (event.clientX - bounds.left) / Math.max(1, bounds.width);
    setTick(Math.round(Math.max(0, Math.min(1, ratio)) * duration));
  }

  async function run(commands: PlannedCommand[] | null) {
    if (!view || !commands?.length || busy || readOnly || draftConflict) return;
    try {
      await onEdit(commands);
      setNotice("");
    } catch {
      setNotice("修改没有完成，请核对原记录后再操作；当前输入已保留。");
    }
  }

  function currentProblems() {
    if (!view) return [];
    const source: ExportShot[] = shots.length ? shots : view.shots;
    const adopted = [
      ...view.media.map((item) => ({ shotId: item.shotId, mimeType: item.mimeType })),
      ...source.flatMap((shot) => (shot.kind === "poster" || !shot.takeId || !shot.image ? [] : [{ shotId: shot.id, mimeType: "image/" }])),
    ];
    return filmExportProblems({
      shots: source.map((shot) => ({ id: shot.id, duration: shot.duration, kind: shot.kind, notes: shot.notes })),
      adopted,
      narration: view.narration.map((clip) => ({ shotId: clip.entityId, durationTick: clip.durationTick })),
      captions: view.captions.map((item) => ({ id: item.id, endTick: item.endTick })),
      clips: view.picture.map((clip) => ({ id: clip.id, entityId: clip.entityId, trackId: clip.trackId, startTick: clip.startTick, durationTick: clip.durationTick })),
    });
  }

  function locate(shotId: string) {
    onShot(shotId);
    const clip = view?.picture.find((item) => item.entityId === shotId);
    if (clip) setTick(clip.startTick);
  }

  function inspectFilm() {
    if (!view || busy) return;
    const found = currentProblems();
    setProblems(found);
    setNotice(filmCheckNotice(found));
  }

  async function exportFilm() {
    if (!view || busy || exporting) return;
    const found = currentProblems();
    const action = filmExportAction(found);
    if (found.length || !action.render || action.format !== "mp4") {
      setProblems(found);
      setNotice(found.length ? filmCheckNotice(found) : "");
      return;
    }
    setProblems([]);
    setNotice("");
    setExporting(true);
    try {
      if (onExport) onExport();
      else setNotice("成片导出入口尚未就绪");
    } catch {
      return;
    } finally {
      setExporting(false);
    }
  }

  function commitVolume(next: number) {
    if (!clip || next === clip.volume) return;
    const command = volumeCommand(clip, next);
    if (command) void run([command]);
  }

  const ratio = Math.max(0, Math.min(1, tick / duration));
  const pickerRows = view ? [...view.picture.map(item => ({ kind: 'picture' as const, item, title: view.titles[item.entityId] || '画面' })), ...view.narration.map(item => ({ kind: 'narration' as const, item, title: view.titles[item.entityId] || '声音' })), ...view.captions.map(item => ({ kind: 'caption' as const, item, title: item.text }))].sort((a,b) => a.item.startTick - b.item.startTick || a.item.id.localeCompare(b.item.id)) : [];
  const pickerMatches = pickerRows.filter(row => `${row.title} ${row.item.id}`.toLocaleLowerCase().includes(locateQuery.trim().toLocaleLowerCase()));
  const selectPickerRow = (value: string) => {
    const row = pickerRows.find(row => `${row.kind}:${row.item.id}` === value);
    if (!row) return;
    if (draftScope && !timelineFieldsMatch(form, form.baseline) && !localDraft.client.checkpoint()) { setNotice('原剪辑填写尚未另存，请保留输入后再切换片段。'); return; }
    selectItem({ kind: row.kind, id: row.item.id }); setTick(row.item.startTick);
    requestAnimationFrame(() => root.current?.querySelector<HTMLElement>(`[data-timeline-usage="${row.item.id}"]`)?.scrollIntoView({ block: 'nearest', inline: 'center' }));
  };
  const rereadTimeline = async () => {
    if (!onRecovered || rereading) return;
    const token = ++rereadRequest.current; setRereading(true);
    const current = () => token === rereadRequest.current && !lifetimeSignal?.aborted && isPlaybackCurrent?.() !== false;
    try { await onRecovered(); if (current()) setNotice('已重新读取时间线，原有填写保留；如版本变化，请核对后再提交。'); }
    catch { if (current()) setNotice('时间线仍未读出，原剪辑输入保留。可稍后再次读取，不会重新提交任务。'); }
    finally { if (current()) setRereading(false); }
  };
  const lane = (kind: "picture" | "narration") => (kind === "picture" ? view?.picture ?? [] : view?.narration ?? []);

  return (
    <section ref={root} className="film-timeline" aria-label={readOnly ? "历史时间线" : "时间线"} aria-busy={incomingBusy}>
      <div className="film-timeline-bar">
        <button type="button" aria-label={playing||starting ? "暂停" : "播放"} disabled={!view || busy} onClick={togglePlayback}>{playing||starting ? "暂停" : "播放"}</button>
        <span>{clock(tick)} / {clock(duration)}</span>
        <strong>{readOnly ? "历史时间线 · 只读" : "时间线"}</strong>
        <FunctionHelp topic="timeline" compact />
        {onRecovered && <button type="button" disabled={busy || rereading} onClick={() => { void rereadTimeline(); }}>{rereading ? '正在读取…' : '重新读取时间线'}</button>}
        <label className="film-time-input">播放头<input data-draft-field="timeline-playhead" aria-label="播放头秒数" type="number" min={0} max={duration / 1000} step={0.001} value={Number((tick / 1000).toFixed(3))} onChange={event => setTick(Math.max(0, Math.min(duration, Math.round(Number(event.target.value) * 1000) || 0)))} /></label>
        {!readOnly && onAssemble && <button type="button" disabled={busy} onClick={() => { void onAssemble().catch(() => setNotice("分镜没有补齐，请核对保存状态后再操作。")); }}>按分镜补齐</button>}
        <button type="button" aria-pressed={showPicture} onClick={() => setShowPicture(value => !value)}>预览画面</button>
        <button type="button" className="film-check" disabled={!view || busy} onClick={inspectFilm}>校验</button>
        {!readOnly && onExport && <button type="button" className="film-export" disabled={!view || busy || exporting} onClick={() => { void exportFilm(); }}>导出</button>}
        <button type="button" className="film-close" onClick={onClose}>关闭</button>
      </div>
      {!!draftScope && !readOnly && <EditorDraftStatus snapshot={localDraft.snapshot} onRestore={id => { localDraft.client.restore(id); const value = localDraft.client.getSnapshot().value; if (value) { playbackControl.current.intent=false;++playbackControl.current.request;mixer.pause();setStarting(false);setForm(value);setPlaying(false); } }} />}
      {positionError && <p role="alert">{positionError}</p>}
      {draftConflict && !readOnly && <div role="alert">时间线尚未完成读取，或所选字幕、片段和轨道已变化。本机输入仍保留，暂不能按旧版本提交。<button type="button" disabled={busy || !view} onClick={readCurrentSelection}>保留副本并读取当前版本</button></div>}
      {showPicture && pictureSource && activePicture && <div className="film-playback" aria-label="时间线实际媒体预览">
        <AiPreviewFrame media={pictureSource.mimeType.startsWith("image/") ? "image" : "video"}>
        {pictureSource.mimeType.startsWith("image/") ? <img src={pictureSource.url} alt="时间线采用画面" /> : <SyncedMedia key={activePicture.id + activePicture.takeId + pictureSource.url} mixer={mixer} clip={activePicture} source={pictureSource} tick={tick} playing={playing} muted={view?.tracks?.find(track => track.id === activePicture.trackId)?.muted} onBlocked={onPlaybackBlocked} onLimit={message=>onPreviewLimit(activePicture.id+pictureSource.url,message)} />}
        {currentCaption && <p>{currentCaption.text}</p>}
        <small>源素材预览 · 合成结果以固定导出为准</small>
        </AiPreviewFrame>
      </div>}
      {view?.narration.filter(clip => clip.takeId && view.sources?.[clip.takeId] && tick >= clip.startTick && tick < clip.startTick + clip.durationTick).map(clip => <SyncedMedia key={clip.id + clip.takeId + view.sources![clip.takeId!].url} mixer={mixer} clip={clip} source={view.sources![clip.takeId!]} tick={tick} playing={playing} muted={view.tracks?.find(track => track.id === clip.trackId)?.muted} onBlocked={onPlaybackBlocked} onLimit={message=>onPreviewLimit(clip.id+view.sources![clip.takeId!].url,message)} />)}
      {Object.values(previewLimits).length>0&&<p className="film-export-status" role="status">{[...new Set(Object.values(previewLimits))].join(' ')}</p>}
      {notice ? <p className="film-export-status" role="status">{notice}</p> : null}
      {problems.length > 0 && view ? (
        <div className="film-export-problems" role="region" aria-label="短剧校验">
          {problems.map((problem) => {
            const title = view.titles[problem.shotId] || shots.find((shot) => shot.id === problem.shotId)?.title || view.shots.find((shot) => shot.id === problem.shotId)?.title || "分镜";
            return (
              <button type="button" key={`${problem.shotId}:${problem.kind}`} onClick={() => locate(problem.shotId)}>
                {title} {problem.label}
              </button>
            );
          })}
        </div>
      ) : null}
      {view && <div className="film-locate-controls"><label>时间轴缩放<select aria-label="时间轴缩放" value={timelineZoom} onChange={event => setTimelineZoom(Number(event.target.value))}>{[1,2,4,8].map(value => <option value={value} key={value}>{value * 100}%</option>)}</select></label><label>查找片段<input type="search" aria-label="查找时间线片段或字幕" placeholder="名称、字幕或编号" value={locateQuery} onChange={event => setLocateQuery(event.target.value)} /></label><label>精确定位<select aria-label="定位时间线片段或字幕" value="" onChange={event => selectPickerRow(event.target.value)}><option value="">{pickerMatches.length ? `${pickerMatches.length} 项，选择后定位` : '没有匹配的片段或字幕'}</option>{pickerMatches.map(row => <option key={`${row.kind}:${row.item.id}`} value={`${row.kind}:${row.item.id}`}>{row.kind === 'caption' ? '字幕' : row.kind === 'picture' ? '画面' : '声音'} · {(row.item.startTick / 1000).toFixed(3)}秒 · {row.title} · {row.item.id.slice(0,8)}</option>)}</select></label>{locateQuery && <button type="button" onClick={() => setLocateQuery('')}>清除查找</button>}</div>}
      <div className="film-timeline-content" data-draft-scroll="timeline-content">
      {!view ? <p className="film-wait" role="status">时间线暂未读出。{onRecovered && <button type="button" disabled={incomingBusy} onClick={() => { void onRecovered().catch(() => setNotice("时间线没有重新读出。这次读取不会改片段。")); }}>重新读取时间线</button>}</p> : (
        <div className="film-lanes" style={{ minWidth: `${timelineZoom * 100}%` }}>
          {(view.tracks ?? []).filter(track => track.kind === "video" || track.kind === "audio").map(track => {
            const kind = track.kind === "audio" ? "narration" : "picture";
            const label = track.name || (kind === "picture" ? "画面" : "声音");
            return <div className="film-lane" key={track.id}>
              <span>{label}</span>
              <div className="film-lane-body" onClick={event => { const hit = event.target instanceof Element ? event.target : event.target instanceof Node ? event.target.parentElement : null; if (hit?.closest("button")) return; seek(event); }}>
                {lane(kind).filter(item => item.trackId === track.id).map((item) => (
                  <Block
                    key={item.id}
                    clip={item}
                    title={view.titles[item.entityId] || label}
                    selected={selected?.kind === kind && selected.id === item.id}
                    duration={duration}
                    className={kind === "narration" ? "is-narration" : ""}
                    onSelect={() => selectItem({ kind, id: item.id })}
                  />
                ))}
                <i className="film-playhead" style={{ left: `${ratio * 100}%` }} />
              </div>
            </div>;
          })}
          <div className="film-lane">
            <span style={{ display: "flex", alignItems: "center", gap: 4, flexWrap: "wrap" }}>字幕<FunctionHelp topic="captions" compact /></span>
            <div className="film-lane-body" onClick={event => { const hit = event.target instanceof Element ? event.target : event.target instanceof Node ? event.target.parentElement : null; if (hit?.closest("button")) return; seek(event); }}>
              {view.captions.map((item) => (
                <Block
                  key={item.id}
                  clip={item}
                  title={item.text}
                  selected={selected?.kind === "caption" && selected.id === item.id}
                  duration={duration}
                  className="is-caption"
                  onSelect={() => selectItem({ kind: "caption", id: item.id })}
                />
              ))}
              <i className="film-playhead" style={{ left: `${ratio * 100}%` }} />
            </div>
          </div>
        </div>
      )}
      {clip?.kind === "media" && clip.takeId && commandScope && <MediaCandidateReviewLauncher key={`${clip.id}:${clip.revision}:${clip.takeId}`} projectId={commandScope.projectId} branchId={commandScope.branchId} usageId={clip.id} takeId={clip.takeId} draftScope={[...durableScope,"media-review"]} onEdit={run} readOnly={readOnly} disabled={busy || draftConflict || selectedTrackLocked}/>}
      {!readOnly && <fieldset className="film-timeline-tools" disabled={busy || selectedTrackLocked}>
        {clip && (
          <>
            <label>开始<input data-draft-field="timeline-clip-start" aria-label="开始" type="number" min={0} step={0.001} value={startSeconds} disabled={busy} onChange={(event) => setStartSeconds(Number(event.target.value))} /></label>
            <label>结束<input data-draft-field="timeline-clip-end" aria-label="结束" type="number" min={0} step={0.001} value={endSeconds} disabled={busy} onChange={(event) => setEndSeconds(Number(event.target.value))} /></label>
            <button type="button" disabled={busy || draftConflict || !trimCommand(clip, Math.round(startSeconds * 1000), Math.round(endSeconds * 1000))} onClick={() => { const command = trimCommand(clip, Math.round(startSeconds * 1000), Math.round(endSeconds * 1000)); if (command) void run([command]); }}>裁剪</button>
            <button type="button" disabled={busy || draftConflict || !splitCommand(clip, Math.round(tick))} onClick={() => { const command = splitCommand(clip, Math.round(tick)); if (command) void run([command]); }}>拆分</button>
            <button type="button" disabled={busy || draftConflict || !deleteClipCommand(clip)} onClick={() => { const command = deleteClipCommand(clip); if (command) void run([command]); }}>删除</button>
            {mediaPicture && adoptedPictureTake && adoptedPictureTake !== mediaPicture.takeId && <p className="film-replacement-note">本片段仍使用旧版本。选择下方已采用版本，只替换当前片段，其余使用位置保持。</p>}
            {mediaPicture && commandScope && <ChangeSetPreview key={`${mediaPicture.id}:${mediaPicture.revision}`} scope={commandScope} usageId={mediaPicture.id} candidates={offers} disabled={busy || draftConflict || selectedTrackLocked || readOnly} onApply={run} />}
            {mediaPicture && offers.map((candidate) => {
              if (!view || !mediaPicture) return null;
              const command = replaceTakeCommand({ clips: view.picture, usageId: mediaPicture.id, newTakeId: candidate.takeId, confirm: true });
              const source = view.sources?.[candidate.takeId];
              const name = `${candidate.takeId === adoptedPictureTake ? '节点已采用 · ' : ''}${candidate.mimeType.startsWith('video/') ? '视频' : '图片'} ${candidate.takeId.slice(0, 8)}`;
              return <span className="film-replacement" key={candidate.takeId} data-replacement-take={candidate.takeId}>
                {source && (candidate.mimeType.startsWith('video/') ? <video src={source.url} controls playsInline preload="metadata" aria-label={`预览${name}`} /> : <img src={source.url} alt={name} />)}
                <button type="button" aria-label="换成这条候选" title={`仅替换当前片段为${name}`} disabled={busy || draftConflict || !command} onClick={() => { if (command) void run([command]); }}>换成这条候选<small>{name}</small></button>
              </span>;
            })}
            <label>音量<input data-draft-field="timeline-volume" aria-label="音量" type="range" min={0} max={4} step={0.1} value={volume} disabled={busy} onChange={(event) => setVolume(Number(event.target.value))} onPointerUp={(event) => commitVolume(Number(event.currentTarget.value))} onKeyUp={(event) => commitVolume(Number(event.currentTarget.value))} /></label>
            {narration?.kind === "media" && (
              <>
                <label>淡入<input data-draft-field="timeline-fade-in" aria-label="淡入" type="number" min={0} step={0.001} value={fadeIn} disabled={busy} onChange={(event) => setFadeIn(Number(event.target.value))} /></label>
                <label>淡出<input data-draft-field="timeline-fade-out" aria-label="淡出" type="number" min={0} step={0.001} value={fadeOut} disabled={busy} onChange={(event) => setFadeOut(Number(event.target.value))} /></label>
                <button type="button" disabled={busy || draftConflict} onClick={() => {
                  const fadeInTick = Math.round(fadeIn * 1000);
                  const fadeOutTick = Math.round(fadeOut * 1000);
                  if ((narration.audioFades?.fadeInTick ?? 0) === fadeInTick && (narration.audioFades?.fadeOutTick ?? 0) === fadeOutTick) return;
                  const command = fadeCommand(narration, "audio", fadeInTick, fadeOutTick);
                  if (command) void run([command]);
                }}>设置淡入淡出</button>
              </>
            )}
          </>
        )}
        {caption && (
          <>
            <label className="film-caption-text">字幕<textarea data-draft-field="timeline-caption-text" aria-label="字幕文字" value={captionText} disabled={busy} onChange={event => setCaptionText(event.target.value)} /></label>
            <label>开始<input data-draft-field="timeline-caption-start" aria-label="字幕开始" type="number" min={0} step={0.001} value={startSeconds} disabled={busy} onChange={(event) => setStartSeconds(Number(event.target.value))} /></label>
            <label>结束<input data-draft-field="timeline-caption-end" aria-label="字幕结束" type="number" min={0} step={0.001} value={endSeconds} disabled={busy} onChange={(event) => setEndSeconds(Number(event.target.value))} /></label>
            <button type="button" disabled={busy || draftConflict} onClick={() => {
              const command = captionEditCommand({
                caption: { id: caption.id, revision: caption.revision, startTick: caption.startTick, endTick: caption.endTick, text: caption.text },
                text: captionText,
                startTick: Math.round(startSeconds * 1000),
                endTick: Math.round(endSeconds * 1000),
              });
              if (command) void run([command]);
            }}>保存字幕</button>
            <button type="button" disabled={busy || draftConflict} onClick={() => { void run([{ type: "caption.delete", payload: { id: caption.id }, entityIds: [], expected: { [caption.id]: caption.revision }, refetchAfter: true }]); }}>删除字幕</button>
          </>
        )}
      </fieldset>}
      {!readOnly && view && <TimelineEditTools view={view} busy={busy} onEdit={onEdit} clip={selected?.kind === 'caption' ? undefined : [...view.picture, ...view.narration].find(item => item.id === selected?.id)} playheadTick={Math.round(tick)} draftScope={draftScope} />}
      {!readOnly && commandScope && <TimelineRecovery scope={commandScope} busy={incomingBusy} onRecovered={onRecovered} onPendingChange={setPendingCommands} onUndo={command => onEdit([command])} />}
      {readOnly && <p className="film-tool-note">历史时间线只读。回看不会装配、采用或重新生成。</p>}
      </div>
    </section>
  );
}
