"use client";

import { useEffect, useRef, useState, type MouseEvent as ReactMouseEvent } from "react";
import { captionEditCommand } from "@/lib/orafo/caption";
import type { PlannedCommand } from "@/lib/orafo/diff";
import { filmCheckNotice, filmExportAction, filmExportProblems, type FilmExportProblem } from "@/lib/orafo/film-export";
import {
  deleteClipCommand,
  fadeCommand,
  reorderCommands,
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
import "./film-timeline.css";

type Selection = { kind: "picture" | "narration" | "caption"; id: string };
type TimelineApi = { toggle: () => void; seek: (delta: number) => void };

function SyncedMedia({ clip, source, tick, playing, onBlocked }: { clip: TimelineClip; source: { url: string; mimeType: string }; tick: number; playing: boolean; onBlocked: () => void }) {
  const element = useRef<HTMLVideoElement & HTMLAudioElement>(null);
  useEffect(() => {
    const media = element.current;
    if (!media) return;
    const speed = (clip.playbackRate?.numerator ?? 1) / (clip.playbackRate?.denominator ?? 1);
    const desired = (clip.sourceInTick + Math.max(0, tick - clip.startTick) * speed) / 1000;
    if (media.readyState > 0 && Math.abs(media.currentTime - desired) > .18) media.currentTime = desired;
    media.playbackRate = speed;
    let gain = clip.volume;
    const fade = clip.audioFades;
    const local = tick - clip.startTick;
    if (fade?.fadeInTick) gain *= Math.min(1, Math.max(0, local / fade.fadeInTick));
    if (fade?.fadeOutTick) gain *= Math.min(1, Math.max(0, (clip.durationTick - local) / fade.fadeOutTick));
    media.volume = Math.max(0, Math.min(1, gain));
    if (playing && media.paused) void media.play().catch(onBlocked);
    else if (!playing && !media.paused) media.pause();
  }, [clip, source.url, tick, playing, onBlocked]);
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

export function FilmTimeline({ view, shots = [], candidates = [], busy, apiRef, onClose, onEdit, onShot, onSubtitles, onExport }: { view: FilmTimelineView | null; shots?: ExportShot[]; candidates?: ReplaceCandidate[]; busy: boolean; apiRef: { current: TimelineApi | null }; onClose: () => void; onEdit: (commands: PlannedCommand[]) => Promise<void>; onShot: (shotId: string | null) => void; onSubtitles?: (captionCount: number) => Promise<void>; onExport?: () => void }) {
  const [tick, setTick] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [selected, setSelected] = useState<Selection | null>(null);
  const [problems, setProblems] = useState<FilmExportProblem[]>([]);
  const [notice, setNotice] = useState("");
  const [exporting, setExporting] = useState(false);
  const [showPicture, setShowPicture] = useState(true);
  const [startSeconds, setStartSeconds] = useState(0);
  const [endSeconds, setEndSeconds] = useState(0);
  const [volume, setVolume] = useState(1);
  const [fadeIn, setFadeIn] = useState(0);
  const [fadeOut, setFadeOut] = useState(0);
  const durationRef = useRef(1000);
  const shotRef = useRef<string | null>(null);
  const onShotRef = useRef(onShot);
  onShotRef.current = onShot;
  const duration = view?.durationTick ?? 1000;
  durationRef.current = duration;
  const picture = selected?.kind === "picture" ? view?.picture.find((clip) => clip.id === selected.id) : undefined;
  const narration = selected?.kind === "narration" ? view?.narration.find((clip) => clip.id === selected.id) : undefined;
  const caption = selected?.kind === "caption" ? view?.captions.find((item) => item.id === selected.id) : undefined;
  const clip = picture ?? narration;
  const mediaPicture = picture?.kind === "media" ? picture : undefined;
  const offers = mediaPicture ? replaceOffers(mediaPicture, candidates) : [];
  const adoptedPictureTake = mediaPicture ? shots.find(shot => shot.id === mediaPicture.entityId)?.takeId : undefined;
  const activePicture = view?.picture.find(clip => tick >= clip.startTick && tick < clip.startTick + clip.durationTick);
  const pictureSource = activePicture?.takeId ? view?.sources?.[activePicture.takeId] : undefined;
  const currentCaption = view?.captions.find(caption => tick >= caption.startTick && tick < caption.endTick);
  const onPlaybackBlocked = () => { setPlaying(false); setNotice("媒体暂时不能播放，请检查文件后再点播放。"); };

  useEffect(() => {
    apiRef.current = {
      toggle: () => setPlaying((value) => !value),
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
    if (playing && tick >= duration) setPlaying(false);
  }, [playing, tick, duration]);

  useEffect(() => {
    const shot = view ? shotAtPlayhead(view.picture, tick) : null;
    if (shot === shotRef.current) return;
    shotRef.current = shot;
    onShotRef.current(shot);
  }, [tick, view]);

  useEffect(() => {
    if (!view || !selected) return;
    const pool = selected.kind === "caption" ? view.captions : selected.kind === "narration" ? view.narration : view.picture;
    if (!pool.some((item) => item.id === selected.id)) setSelected(null);
  }, [view, selected]);

  useEffect(() => {
    if (clip) {
      setStartSeconds(clip.startTick / 1000);
      setEndSeconds((clip.startTick + clip.durationTick) / 1000);
      setVolume(clip.volume);
      setFadeIn((clip.audioFades?.fadeInTick ?? 0) / 1000);
      setFadeOut((clip.audioFades?.fadeOutTick ?? 0) / 1000);
    } else if (caption) {
      setStartSeconds(caption.startTick / 1000);
      setEndSeconds(caption.endTick / 1000);
    }
  }, [clip, caption]);

  function seek(event: ReactMouseEvent<HTMLDivElement>) {
    const bounds = event.currentTarget.getBoundingClientRect();
    const ratio = (event.clientX - bounds.left) / Math.max(1, bounds.width);
    setTick(Math.round(Math.max(0, Math.min(1, ratio)) * duration));
  }

  async function run(commands: PlannedCommand[] | null) {
    if (!commands?.length || busy) return;
    await onEdit(commands);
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
  const lane = (kind: "picture" | "narration") => (kind === "picture" ? view?.picture ?? [] : view?.narration ?? []);

  return (
    <section className="film-timeline" aria-label="时间线" aria-busy={busy}>
      <div className="film-timeline-bar">
        <button type="button" aria-label={playing ? "暂停" : "播放"} disabled={!view || busy} onClick={() => setPlaying((value) => !value)}>{playing ? "暂停" : "播放"}</button>
        <span>{clock(tick)} / {clock(duration)}</span>
        <strong>时间线</strong>
        <button type="button" aria-pressed={showPicture} onClick={() => setShowPicture(value => !value)}>预览画面</button>
        <button type="button" className="film-check" disabled={!view || busy} onClick={inspectFilm}>校验</button>
        <button type="button" className="film-export" disabled={!view || busy || exporting} onClick={() => { void exportFilm(); }}>导出</button>
        <button type="button" className="film-close" onClick={onClose}>关闭</button>
      </div>
      {showPicture && pictureSource && activePicture && <div className="film-playback" aria-label="时间线实际媒体预览">
        {pictureSource.mimeType.startsWith("image/") ? <img src={pictureSource.url} alt="时间线采用画面" /> : <SyncedMedia key={activePicture.id + activePicture.takeId} clip={activePicture} source={pictureSource} tick={tick} playing={playing} onBlocked={onPlaybackBlocked} />}
        {currentCaption && <p>{currentCaption.text}</p>}
      </div>}
      {view?.narration.filter(clip => clip.takeId && view.sources?.[clip.takeId] && tick >= clip.startTick && tick < clip.startTick + clip.durationTick).map(clip => <SyncedMedia key={clip.id + clip.takeId} clip={clip} source={view.sources![clip.takeId!]} tick={tick} playing={playing} onBlocked={onPlaybackBlocked} />)}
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
      {!view ? <p className="film-wait">正在排时间线</p> : (
        <div className="film-lanes">
          {([
            ["画面", "picture"],
            ["声音", "narration"],
          ] as const).map(([label, kind]) => (
            <div className="film-lane" key={kind}>
              <span>{label}</span>
              <div className="film-lane-body" onClick={event => { const hit = event.target instanceof Element ? event.target : event.target instanceof Node ? event.target.parentElement : null; if (hit?.closest("button")) return; seek(event); }}>
                {lane(kind).map((item) => (
                  <Block
                    key={item.id}
                    clip={item}
                    title={view.titles[item.entityId] || label}
                    selected={selected?.kind === kind && selected.id === item.id}
                    duration={duration}
                    className={kind === "narration" ? "is-narration" : ""}
                    onSelect={() => setSelected({ kind, id: item.id })}
                  />
                ))}
                <i className="film-playhead" style={{ left: `${ratio * 100}%` }} />
              </div>
            </div>
          ))}
          <div className="film-lane">
            <span>音乐</span>
            <div className="film-lane-body" onClick={event => { const hit = event.target instanceof Element ? event.target : event.target instanceof Node ? event.target.parentElement : null; if (hit?.closest("button")) return; seek(event); }}>
              <span className="film-lane-empty">空着</span>
              <i className="film-playhead" style={{ left: `${ratio * 100}%` }} />
            </div>
          </div>
          <div className="film-lane">
            <span>字幕</span>
            <div className="film-lane-body" onClick={event => { const hit = event.target instanceof Element ? event.target : event.target instanceof Node ? event.target.parentElement : null; if (hit?.closest("button")) return; seek(event); }}>
              {view.captions.map((item) => (
                <Block
                  key={item.id}
                  clip={item}
                  title={item.text}
                  selected={selected?.kind === "caption" && selected.id === item.id}
                  duration={duration}
                  className="is-caption"
                  onSelect={() => setSelected({ kind: "caption", id: item.id })}
                />
              ))}
              <i className="film-playhead" style={{ left: `${ratio * 100}%` }} />
            </div>
          </div>
        </div>
      )}
      <div className="film-timeline-tools">
        {clip && (
          <>
            <button type="button" disabled={busy || !reorderCommands(lane(picture ? "picture" : "narration"), clip.id, -1)?.length} onClick={() => void run(reorderCommands(lane(picture ? "picture" : "narration"), clip.id, -1))}>往前</button>
            <button type="button" disabled={busy || !reorderCommands(lane(picture ? "picture" : "narration"), clip.id, 1)?.length} onClick={() => void run(reorderCommands(lane(picture ? "picture" : "narration"), clip.id, 1))}>往后</button>
            <label>开始<input aria-label="开始" type="number" min={0} step={0.001} value={startSeconds} disabled={busy} onChange={(event) => setStartSeconds(Number(event.target.value))} /></label>
            <label>结束<input aria-label="结束" type="number" min={0} step={0.001} value={endSeconds} disabled={busy} onChange={(event) => setEndSeconds(Number(event.target.value))} /></label>
            <button type="button" disabled={busy || !trimCommand(clip, Math.round(startSeconds * 1000), Math.round(endSeconds * 1000))} onClick={() => { const command = trimCommand(clip, Math.round(startSeconds * 1000), Math.round(endSeconds * 1000)); if (command) void run([command]); }}>裁剪</button>
            <button type="button" disabled={busy || !splitCommand(clip, Math.round(tick))} onClick={() => { const command = splitCommand(clip, Math.round(tick)); if (command) void run([command]); }}>拆分</button>
            <button type="button" disabled={busy || !deleteClipCommand(clip)} onClick={() => { const command = deleteClipCommand(clip); if (command) void run([command]); }}>删除</button>
            {mediaPicture && adoptedPictureTake && adoptedPictureTake !== mediaPicture.takeId && <p className="film-replacement-note">本片段仍使用旧版本。选择下方已采用版本，只替换当前片段，其余使用位置保持。</p>}
            {mediaPicture && offers.map((candidate) => {
              if (!view || !mediaPicture) return null;
              const command = replaceTakeCommand({ clips: view.picture, usageId: mediaPicture.id, newTakeId: candidate.takeId, confirm: true });
              const source = view.sources?.[candidate.takeId];
              const name = `${candidate.takeId === adoptedPictureTake ? '节点已采用 · ' : ''}${candidate.mimeType.startsWith('video/') ? '视频' : '图片'} ${candidate.takeId.slice(0, 8)}`;
              return <span className="film-replacement" key={candidate.takeId} data-replacement-take={candidate.takeId}>
                {source && (candidate.mimeType.startsWith('video/') ? <video src={source.url} controls playsInline preload="metadata" aria-label={`预览${name}`} /> : <img src={source.url} alt={name} />)}
                <button type="button" aria-label="换成这条候选" title={`仅替换当前片段为${name}`} disabled={busy || !command} onClick={() => { if (command) void run([command]); }}>换成这条候选<small>{name}</small></button>
              </span>;
            })}
            <label>音量<input aria-label="音量" type="range" min={0} max={4} step={0.1} value={volume} disabled={busy} onChange={(event) => setVolume(Number(event.target.value))} onPointerUp={(event) => commitVolume(Number(event.currentTarget.value))} onKeyUp={(event) => commitVolume(Number(event.currentTarget.value))} /></label>
            {narration?.kind === "media" && (
              <>
                <label>淡入<input aria-label="淡入" type="number" min={0} step={0.001} value={fadeIn} disabled={busy} onChange={(event) => setFadeIn(Number(event.target.value))} /></label>
                <label>淡出<input aria-label="淡出" type="number" min={0} step={0.001} value={fadeOut} disabled={busy} onChange={(event) => setFadeOut(Number(event.target.value))} /></label>
                <button type="button" disabled={busy} onClick={() => {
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
            <label>开始<input aria-label="字幕开始" type="number" min={0} step={0.001} value={startSeconds} disabled={busy} onChange={(event) => setStartSeconds(Number(event.target.value))} /></label>
            <label>结束<input aria-label="字幕结束" type="number" min={0} step={0.001} value={endSeconds} disabled={busy} onChange={(event) => setEndSeconds(Number(event.target.value))} /></label>
            <button type="button" disabled={busy} onClick={() => {
              const command = captionEditCommand({
                caption: { id: caption.id, revision: caption.revision, startTick: caption.startTick, endTick: caption.endTick, text: caption.text },
                text: caption.text,
                startTick: Math.round(startSeconds * 1000),
                endTick: Math.round(endSeconds * 1000),
              });
              if (command) void run([command]);
            }}>移动字幕</button>
          </>
        )}
      </div>
    </section>
  );
}
