"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useSession } from "@/components/auth-gate";
import { FunctionHelp } from "@/components/function-help";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { cancelFilmExport, downloadFilmExport, downloadFilmSubtitles, downloadFixedFilmSubtitles, getFilmExportStatus, prepareFilmExport, startFilmExport, type FilmExportReceipt, type PreparedFilmExport } from "@/lib/orafo/film-export";
import { film600Coverage } from "@/lib/orafo/film-600-coverage";
import { getSnapshot } from "@/lib/orafo/projects";
import { OrafoApiError } from "@/lib/orafo/http";
import type { Project } from "@/lib/studio";
import { FilmExportJournal, filmExportStorageKey, requireCurrentFilmExport, requireSettledTimelineForExport, startJournaledFilmExport } from "@/lib/orafo/film-export-entry";

const terminal = new Set(["succeeded", "failed", "cancelled"]);
const unavailable = "原导出状态暂时取不到；没有创建另一份任务，可稍后核对。";
function dimensions(ratio: string) {
  const [w, h] = ratio.split(":").map(Number);
  if (!w || !h) return { width: 1920, height: 1080 };
  return w >= h ? { width: Math.round(1080 * w / h / 2) * 2, height: 1080 } : { width: 1080, height: Math.round(1080 * h / w / 2) * 2 };
}
export function FilmExportDialog({ project, branchId, onSave, onClose, isCurrent }: { project: Project; branchId: string; onSave: () => Promise<Project>; onClose: () => void; isCurrent?: () => boolean }) {
  const { session } = useSession();
  const scope = { workspaceId: session.workspace.id, actorId: session.user.id, projectId: project.id, branchId };
  const storageKey = filmExportStorageKey(scope);
  const journal = useMemo(() => { let storage: Storage | undefined; try { storage = localStorage; } catch { /* blocked storage must refuse a new export */ } return new FilmExportJournal(scope, storage); }, [storageKey]);
  const [initial] = useState(() => { try { return { prepared: journal.read(), error: "" }; } catch (error) { return { prepared: null, error: error instanceof Error ? error.message : "原导出记录无法核对" }; } });
  const [prepared, setPrepared] = useState<PreparedFilmExport | null>(initial.prepared);
  const [receipt, setReceipt] = useState<FilmExportReceipt | null>(null);
  const [busy, setBusy] = useState(false);
  const lock = useRef(false);
  const [message, setMessage] = useState(initial.error);
  const [captionCount, setCaptionCount] = useState(0);
  const alive = useRef(true), scopeRef = useRef(storageKey), route = useRef(typeof location === "undefined" ? "" : location.hash), currentRef = useRef(isCurrent);
  scopeRef.current = storageKey; currentRef.current = isCurrent;
  const current = () => alive.current && scopeRef.current === storageKey && currentRef.current?.() !== false && (typeof location === "undefined" || location.hash === route.current);
  useEffect(() => { alive.current = true; return () => { alive.current = false; }; }, []);
  const close = () => { alive.current = false; onClose(); };
  const perform = async (action: () => Promise<void>) => {
    if (lock.current) return;
    if (!current()) return;
    lock.current = true; setBusy(true); setMessage("");
    try { await action(); }
    catch (error) { if (current()) setMessage(error instanceof OrafoApiError ? `导出尚未完成（${error.code}）。原身份已保留，请核对原导出。` : error instanceof Error ? error.message : "导出尚未完成，镜头与剪辑均已保留。"); }
    finally { lock.current = false; if (current()) setBusy(false); }
  };
  useEffect(() => {
    if (!prepared) return;
    let alive = true; let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      if (!alive || !current()) return;
      try { const result = await getFilmExportStatus(prepared); if (alive && current()) { setReceipt(result); setMessage(previous => previous === unavailable ? "" : previous); } if (terminal.has(result.status)) return; }
      catch { if (alive && current()) setMessage(unavailable); }
      if (alive && current()) timer = setTimeout(() => { void poll(); }, 2500);
    };
    void poll(); return () => { alive = false; clearTimeout(timer); };
  }, [prepared]);
  async function start() {
    await perform(async () => {
      if (initial.error) throw new Error(initial.error);
      requireSettledTimelineForExport(scope);
      const stored = journal.read();
      if (stored && stored.request.id !== prepared?.request.id) throw new Error("原导出身份已在另一窗口改变，请重新打开并核对。");
      if (prepared && (!receipt || !terminal.has(receipt.status))) throw new Error("已有导出仍需核对，请先读取原导出或继续原身份。");
      const result = await startJournaledFilmExport({ journal, isCurrent: current, prepare: async () => {
        const saved = await onSave();
        requireCurrentFilmExport(current);
        requireSettledTimelineForExport(scope);
        if (saved.id !== project.id) throw new Error("原工程已变化，请重新打开导出。");
        const snapshot = await getSnapshot(saved.id);
        requireCurrentFilmExport(current);
        requireSettledTimelineForExport(scope);
        if (snapshot.project.id !== project.id || snapshot.project.branchId !== branchId) throw new Error("方案已变化，请重新打开导出。");
        setCaptionCount(snapshot.captions?.length ?? 0);
        return prepareFilmExport({ projectId: saved.id, branchId, ...dimensions(saved.ratio), clips: snapshot.clips ?? [], revisions: { projectRevision: snapshot.project.revision }, coverage: film600Coverage(saved) });
      }, onPrepared: next => { setReceipt(null); setPrepared(next); }, onNotDispatched: original => { if (current()) { setPrepared(original); setReceipt(null); } }, beforePost: () => requireSettledTimelineForExport(scope), start: startFilmExport });
      setReceipt(result);
    });
  }
  return <Dialog open onOpenChange={open => { if (!open) close(); }}><DialogContent className="film-export-dialog">
    <DialogHeader><div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 12, paddingRight: 32 }}><DialogTitle>成片导出</DialogTitle><FunctionHelp topic="timeline" compact /></div><DialogDescription>{project.title} · MP4 / H.264 / AAC · 按当前画幅1080p</DialogDescription></DialogHeader>
    {prepared && <p>固定版本 {prepared.request.expectedPlanDigest.slice(0, 12)} · {prepared.plan.output.programDurationTick / 1000}秒</p>}
    <p role="status">{receipt?.status === "succeeded" ? "成片已完成，文件已核验" : receipt?.status === "failed" ? "渲染失败，源片段和剪辑均保留" : receipt?.status === "cancelled" ? "本次导出已取消" : prepared ? "正在读取或渲染原导出" : "由服务端编译当前时间线，再生成独立成片文件。"}</p>
    {message && <p role="alert">{message}</p>}
    {receipt?.status === "succeeded" && receipt.url && <video controls playsInline preload="metadata" src={receipt.url} aria-label="播放导出成片" />}
    <div className="film-export-buttons">
      <button type="button" disabled={!!initial.error || busy || !!prepared && (!receipt || !terminal.has(receipt.status))} onClick={() => { void start(); }}>{receipt?.status === "succeeded" ? "导出当前剪辑的新版本" : "开始导出MP4"}</button>
      {prepared && <button type="button" disabled={busy} onClick={() => { void perform(async () => { const next = await getFilmExportStatus(prepared); requireCurrentFilmExport(current); setReceipt(next); }); }}>核对原导出</button>}
      {prepared && !receipt && <p>只查询原导出身份；尚未查到时不重新发送。</p>}
      {prepared && receipt && !terminal.has(receipt.status) && <button type="button" disabled={busy} onClick={() => { void perform(async () => { const next = await cancelFilmExport(prepared); requireCurrentFilmExport(current); setReceipt(next); }); }}>取消本次导出</button>}
      {prepared && receipt?.status === "succeeded" && <button type="button" disabled={busy} onClick={() => { void perform(async () => { await downloadFilmExport(prepared, `${project.title.replace(/[<>:"/\\|?*]/g, "_")}.mp4`, undefined, current); }); }}>下载MP4</button>}
      {prepared && receipt?.status === "succeeded" && <button type="button" disabled={busy} onClick={() => { void perform(async () => { await downloadFixedFilmSubtitles(prepared, `${project.title.replace(/[<>:"/\\|?*]/g, "_")}.srt`, undefined, current); }); }}>下载本版字幕SRT</button>}
      <button type="button" disabled={busy} onClick={() => { void perform(async () => { const snapshot = await getSnapshot(project.id); requireCurrentFilmExport(current); if (snapshot.project.branchId !== branchId) throw new Error("分支已变化"); const count = snapshot.captions?.length ?? captionCount; if (!await downloadFilmSubtitles({ projectId: project.id, branchId, captionCount: count }, current)) throw new Error("字幕文件与当前句数不符，未交付。"); }); }}>下载当前字幕SRT</button>
    </div>
  </DialogContent></Dialog>;
}
