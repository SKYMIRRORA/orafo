"use client";

import { useEffect, useRef, useState } from "react";
import { ArrowRight, Check, FileText, LoaderCircle, LocateFixed, RefreshCw, ShieldCheck, Square } from "lucide-react";
import type { Project } from "@/lib/studio";
import { FunctionHelp, useHelpPreservedOperation } from "@/components/function-help";
import { extractScriptSection, type SourceSection } from "@/lib/orafo/script-source";
import { applyPreparationSubject, auditPreparation, AUDIT_LABELS, cancelPreparationJob, loadPreparationRecords, markPreparationShotsApplied, preparationCurrent, preparationReviewable, proposePreparation, readOriginalPreparationRun, resumePreparationJob, saveReviewedPreparation, verifiedPreparationShotChanges, ScriptPreparationError, type PreparationDiscoveredRun, type PreparationDiscoveryView, type PreparationDraft, type PreparationJob, type PreparationNote } from "@/lib/orafo/script-preparation";
import "./script-preparation.css";

export type ScriptPreparationProps = {
  project: Project;
  branchId: string;
  section: string;
  onBeforeMutation?: () => Promise<unknown>;
  onRefresh?: () => Promise<void>;
  onFocus: (id: string) => void;
  onApplyShots?: (changes: { id: string; prompt: string; characters?: string[]; scenes?: string[]; expectedPromptHash?: string }[]) => Promise<void>;
};
const KIND = { character: "人物", location: "场景", prop: "道具" };

export function ScriptPreparation(props: ScriptPreparationProps) {
  const [source, setSource] = useState<SourceSection | null>(null);
  const [draft, setDraft] = useState<PreparationDraft | null>(null);
  const [notes, setNotes] = useState<PreparationNote[]>([]);
  const [jobs, setJobs] = useState<PreparationJob[]>([]);
  const [discovered, setDiscovered] = useState<PreparationDiscoveredRun[]>([]);
  const [discovery, setDiscovery] = useState<PreparationDiscoveryView | null>(null);
  const [entities, setEntities] = useState<Awaited<ReturnType<typeof loadPreparationRecords>>["entities"]>([]);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [reviewed, setReviewed] = useState(false);
  const [stale, setStale] = useState(false);
  const task = useRef<AbortController | null>(null);
  const lock = useRef(false);
  const live = useRef(props);
  live.current = props;
  const mounted = useRef(true);
  const initializedScope = useRef<string | null>(null);
  const loadedScope = useRef<string | null>(null);
  const sourceInput = useRef<{ prompt: string; section: string } | null>(null);

  useHelpPreservedOperation(() => { mounted.current = false; task.current?.abort(); });
  useEffect(() => { mounted.current = true; if (!lock.current) setBusy(""); }, []);
  useEffect(() => {
    if (sourceInput.current?.prompt === props.project.script.prompt && sourceInput.current.section === props.section) return;
    sourceInput.current = { prompt: props.project.script.prompt, section: props.section };
    setError("");
    try { setSource(extractScriptSection(props.project.script.prompt, props.section)); }
    catch (caught) { setSource(null); setError(caught instanceof Error ? caught.message : "当前章节还没有正文。"); }
  }, [props.project.script.prompt, props.section]);
  useEffect(() => {
    let active = true;
    if (!draft) { setStale(false); return; }
    void preparationCurrent(props.project, props.branchId, draft).then((current) => { if (active) setStale(!current); });
    return () => { active = false; };
  }, [draft, props.project, props.branchId]);
  useEffect(() => {
    let active = true;
    const identity = JSON.stringify([props.project.id, props.branchId]);
    if (initializedScope.current !== identity) { if (initializedScope.current) task.current?.abort(); initializedScope.current = identity; loadedScope.current = null; setDraft(null); setReviewed(false); setNotes([]); setJobs([]); setDiscovered([]); setDiscovery(null); }
    if (loadedScope.current !== identity) void loadPreparationRecords(props.project.id, props.branchId).then((result) => { if (active) { loadedScope.current = identity; setNotes(result.notes); setJobs(result.jobs); setDiscovered(result.discovered); setDiscovery(result.discovery); setEntities(result.entities); if (result.discovery.kind === "auth-denied" || result.discovery.kind === "load-error" || result.discovery.kind === "truncated") setNotice(result.discovery.message); } }).catch(() => { if (active) setError("准备记录暂时取不到，可以重新读取。"); });
    return () => { active = false; };
  }, [props.project.id, props.branchId]);

  async function reload() {
    const current = live.current;
    const result = await loadPreparationRecords(current.project.id, current.branchId);
    if (mounted.current && live.current.project.id === current.project.id) { setNotes(result.notes); setJobs(result.jobs); setEntities(result.entities); }
    return result;
  }
  function accept(note: PreparationNote) {
    setDraft(note.draft);
    setNotes((previous) => [...previous.filter((item) => item.draft.id !== note.draft.id), note]);
    setReviewed(false);
  }
  function perform(label: string, action: (signal: AbortSignal) => Promise<void>) {
    if (lock.current) return;
    const controller = new AbortController();
    const projectId = live.current.project.id;
    lock.current = true; task.current = controller; setBusy(label); setError(""); setNotice("");
    void action(controller.signal).catch((caught) => {
      if (!mounted.current || projectId !== live.current.project.id) return;
      if (caught instanceof Error && caught.name === "AbortError") setNotice("已停止等待，原任务可在下面查询。");
      else setError(caught instanceof Error && caught.name === "ScriptPreparationError" ? caught.message : "这一步没有确认完成，请重新读取准备记录后再试。");
    }).finally(() => {
      lock.current = false;
      if (task.current === controller) task.current = null;
      if (mounted.current && projectId === live.current.project.id) { setBusy(""); void reload().catch(() => {}); }
    });
  }
  const isCurrent = async (candidate: PreparationDraft) => {
    if (!await preparationCurrent(live.current.project, live.current.branchId, candidate)) throw new ScriptPreparationError("章节原文已经变化，这份准备方案已失效，请按当前原文重新准备。");
  };
  const begin = () => perform("正在整理章节", async (signal) => {
    await live.current.onBeforeMutation?.();
    const current = live.current;
    const result = await proposePreparation(current.project, current.branchId, current.section, signal);
    if (signal.aborted || current.project.id !== live.current.project.id) return;
    await isCurrent(result);
    setDraft(result); setReviewed(false); setNotice("提案已取得，尚未创建素材或改写分镜。请继续独立复核。");
  });
  const audit = () => { if (draft) perform("正在独立复核", async (signal) => {
    await live.current.onBeforeMutation?.();
    const result = await auditPreparation(live.current.project, live.current.branchId, draft, signal);
    if (signal.aborted) return;
    await isCurrent(result); setDraft(result); setReviewed(false);
    setNotice("独立文字复核已完成，请逐项查看原文依据。这不是媒体效果或外部事实验证。");
  }); };
  const save = () => { if (draft && reviewed) perform("正在保存审阅决定", async () => {
    await live.current.onBeforeMutation?.();
    const note = await saveReviewedPreparation(live.current.project, live.current.branchId, draft);
    accept(note); await live.current.onRefresh?.(); setNotice("审阅决定已保存为真实准备文档。材料仍需逐项创建或引用。");
  }); };
  const material = (key: string, choice: "create" | "reference" | "skip") => { if (draft) perform("正在保存这一项", async () => {
    await live.current.onBeforeMutation?.();
    const expected = entities.find((entity) => entity.id === draft.proposal.subjects.find((subject) => subject.key === key)?.existingId)?.revision;
    const note = await applyPreparationSubject(live.current.project, live.current.branchId, draft, key, choice, expected);
    accept(note); await live.current.onRefresh?.(); setNotice(choice === "skip" ? "这项材料已标记为不用；不计入采用前置，也不会创建对象。" : "这一项对象及准备记录已保存；没有生成图片或声音。");
  }); };
  const applyShots = () => { if (draft && live.current.onApplyShots) perform("正在写入已有分镜", async () => {
    await live.current.onBeforeMutation?.(); await isCurrent(draft);
    const changes = await verifiedPreparationShotChanges(live.current.project, live.current.branchId, draft);
    if (changes.some((change) => !live.current.project.shots.some((shot) => shot.id === change.id && shot.kind !== "poster"))) throw new Error("分镜已变化");
    await live.current.onApplyShots!(changes);
    const note = await markPreparationShotsApplied(live.current.project, live.current.branchId, draft);
    accept(note); await live.current.onRefresh?.(); setNotice("已有分镜描述与关联已保存，镜头数和时长没有改动。");
  }); };
  const restore = (job: PreparationJob) => perform("正在查询原文字任务", async (signal) => {
    const result = await resumePreparationJob(live.current.project, live.current.branchId, job, signal);
    if (signal.aborted) return;
    await isCurrent(result); setDraft(result); setReviewed(false); setNotice("已读取原运行结果，没有重新调用模型。");
  });
  const verifyDiscovered = (row: PreparationDiscoveredRun) => perform("正在查询原文字任务", async () => {
    const original = await readOriginalPreparationRun(row.runId);
    if (original.id !== row.runId) throw new ScriptPreparationError("原任务编号无法核对，没有采用结果。");
    setNotice(`已回读原 RunID ${original.id.slice(0, 8)}… · 状态 ${original.state}。本地索引缺项不判定丢失；没有重新调用模型或自动重派。`);
  });
  const canReview = !!draft && !stale && preparationReviewable(draft);
  const unknown = draft?.audit?.checks.filter((check) => check.status === "not_assessable").length ?? 0;

  return <section className="script-preparation canvas-surface" aria-label="章节制作准备">
    <header className="prep-header"><div><p>从原文到制作</p><h2>章节制作准备</h2><span>先读这一章，整理人物、场景和道具。核对后写入已有分镜，不出图。</span></div><FunctionHelp topic="preparation" compact /><button type="button" disabled={!!busy} onClick={() => perform("正在读取记录", async () => { await reload(); })}><RefreshCw size={14} />重新读取</button></header>
    {(error || notice) && <p className={error ? "prep-alert is-error" : "prep-alert"} role={error ? "alert" : "status"}>{error || notice}</p>}
    {source && <details className="prep-source" open><summary><FileText size={15} /><strong>{source.headingPath.join(" / ")}</strong><span>{source.beats.length} 段原文</span></summary><pre>{source.quote}</pre><small>来源使用正文 SHA-256 和 Unicode 字符区间记录；不会把剧本 JSON 元数据当作原文。</small></details>}
    <div className="prep-actions"><button type="button" className="prep-primary" disabled={!source || !!busy} onClick={begin}>{busy === "正在整理章节" ? <LoaderCircle size={14} className="prep-spin" /> : <ArrowRight size={14} />}{draft ? "按当前原文重新提案" : "整理制作提案"}</button>{["正在整理章节", "正在独立复核", "正在查询原文字任务"].includes(busy) && <button type="button" onClick={() => task.current?.abort()}><Square size={12} />停止等待</button>}<span>{busy || "提案与独立复核各使用一次文字生成"}</span></div>
    {notes.length > 0 && <label className="prep-history">已保存准备文档<select value={draft && notes.some((note) => note.draft.id === draft.id) ? draft.id : ""} disabled={!!busy} onChange={(event) => { const note = notes.find((item) => item.draft.id === event.target.value); if (note) accept(note); }}><option value="">选择已保存的文档</option>{notes.map((note) => <option key={note.draft.id} value={note.draft.id}>{note.draft.proposal.title}{note.placed ? "（放置待清理）" : ""}</option>)}</select></label>}
    {draft && <div className="prep-draft">
      <header><div><h3>{draft.proposal.title}</h3><p>{draft.source.title} · {draft.proposal.segments.length} 个已有分镜 · {draft.proposal.subjects.length} 项材料建议</p></div>{draft.reviewedAt && <span className="prep-saved"><Check size={13} />审阅已保存</span>}</header>
      {stale && <p className="prep-alert is-error">原文或方案已经变化。原记录保留，不能继续采用，请按新稿重新准备。</p>}
      {draft.proposal.questions.length > 0 && <div className="prep-alert is-error"><strong>先补齐创作决定</strong><ul>{draft.proposal.questions.map((question, index) => <li key={index}>{question}</li>)}</ul></div>}
      <h4>原文覆盖与分镜切片</h4>
      <div className="prep-segments">{draft.proposal.segments.map((segment, index) => <article key={segment.shotId}><header><strong>{index + 1}. {props.project.shots.find((shot) => shot.id === segment.shotId)?.title || "原分镜已移除"}</strong><button type="button" onClick={() => props.onFocus(segment.shotId)}><LocateFixed size={12} />定位</button></header><p>{segment.prompt}</p><details><summary>{segment.beatIds.length} 段原文依据</summary>{segment.beatIds.map((id) => <blockquote key={id}>{draft.source.beats.find((beat) => beat.id === id)?.quote}</blockquote>)}</details></article>)}</div>
      <div className="prep-audit-heading"><h4>独立连续性复核</h4><button type="button" disabled={!!busy || stale} onClick={audit}><ShieldCheck size={14} />{draft.audit ? "重新复核" : "开始独立复核"}</button></div>
      <p className="prep-muted">另一次文字运行逐类查看原文依据。未发现问题不等于质量保证；没有依据的项目明确保留为无法判断。</p>
      {draft.audit && <div className="prep-checks">{draft.audit.checks.map((check) => <details key={check.category} className={`prep-check is-${check.status}`}><summary><strong>{AUDIT_LABELS[check.category]}</strong><span>{check.status === "checked" ? "范围内已检查" : check.status === "issue" ? "发现待解决问题" : "依据不足，无法判断"}</span></summary><p>{check.message}</p>{check.evidence.map((evidence, index) => <blockquote key={index}>{evidence.quote}</blockquote>)}</details>)}</div>}
      <label className="prep-review"><input type="checkbox" checked={reviewed} disabled={!canReview || !!busy} onChange={(event) => setReviewed(event.target.checked)} /><span>我已对照原文审阅方案{unknown ? `，并知悉 ${unknown} 类问题仍无法判断` : ""}。只保存准备决定，不生成媒体。</span></label>
      <button type="button" className="prep-primary" disabled={!canReview || !reviewed || !!busy} onClick={save}><Check size={14} />保存审阅后的准备文档</button>
      <h4>逐项建立材料</h4><p className="prep-muted">以下先是文字建议。创建得到真实人物、场景或道具对象，图片、音频仍为空；各项单独保存，中断后可以重新读取。</p>
      <div className="prep-materials">{draft.proposal.subjects.map((subject) => { const progress = draft.materials[subject.key]; const existing = entities.find((entity) => entity.id === subject.existingId); return <article key={subject.key}><header><strong>{subject.title}</strong><span>{KIND[subject.kind]} · {progress ? progress.state === "created" ? "已创建对象" : progress.state === "referenced" ? "已引用对象" : "已忽略" : "未建立"}</span></header><p>{subject.description}</p>{progress ? progress.state === "skipped" ? <span className="prep-skipped">已标记为不用，不计入采用前置。</span> : <><code>{progress.entityId}</code><button type="button" onClick={() => props.onFocus(progress.entityId)}><LocateFixed size={12} />查看对象</button></> : <div><button type="button" disabled={!draft.reviewedAt || stale || !!busy} onClick={() => material(subject.key, "create")}>创建{KIND[subject.kind]}对象</button>{subject.existingId && <button type="button" disabled={!draft.reviewedAt || stale || !!busy || !existing} onClick={() => material(subject.key, "reference")}>引用「{existing?.title ?? "对象已移除"}」第{existing?.revision ?? "?"}版</button>}<button type="button" className="prep-skip" disabled={!draft.reviewedAt || stale || !!busy} onClick={() => material(subject.key, "skip")}>这项不用</button></div>}</article>; })}</div>
      {(draft.proposal.poses.length > 0 || draft.proposal.voices.length > 0) && <details className="prep-suggestions"><summary>站位与声音方向建议（尚未形成资产）</summary>{draft.proposal.poses.map((pose, index) => <p key={`pose-${index}`}>站位 · {pose.description}</p>)}{draft.proposal.voices.map((voice, index) => <p key={`voice-${index}`}>声音 · {voice.description}</p>)}</details>}
      {props.onApplyShots && <div className="prep-shot-apply"><button type="button" className="prep-primary" disabled={!!busy || stale || !draft.reviewedAt || draft.proposal.subjects.some((subject) => !draft.materials[subject.key])} onClick={applyShots}><ArrowRight size={14} />{draft.shotsApplied ? "再次核对并写入已有分镜" : "采用到这些已有分镜"}</button><span>只写描述及明确关联；不新增镜头，不改时长，不进入时间线。{(() => { const missing = draft.proposal.subjects.filter((subject) => !draft.materials[subject.key]).map((subject) => subject.title); return missing.length ? `尚未处理：${missing.join("、")}。可创建、引用或标记「这项不用」。` : ""; })()}</span></div>}
    </div>}
    {(jobs.length > 0 || discovered.length > 0 || (discovery && discovery.kind !== "ready" && discovery.kind !== "empty" && discovery.message)) && <details className="prep-jobs" open={discovered.length > 0 || (discovery?.truncated ?? false) || discovery?.kind === "auth-denied" || discovery?.kind === "load-error"}><summary>原文字任务 · {jobs.length + discovered.length} 条</summary><p>刷新后只查询原运行；不会再次提交付费请求。待采用方案需按当前原文核对。</p>{discovery && discovery.kind !== "ready" && <p className={discovery.kind === "auth-denied" || discovery.kind === "load-error" ? "prep-alert is-error" : "prep-alert"} role="status">{discovery.message}</p>}{discovery?.localMissNotLost && discovery.kind === "ready" && <p className="prep-alert" role="status">{discovery.message}</p>}{jobs.map((job) => <div key={job.runId}><span>{job.kind === "plan" ? "制作提案" : "独立复核"} · {job.source.title}</span><code>{job.runId.slice(0, 8)}</code><button type="button" disabled={!!busy} onClick={() => restore(job)}>查询原任务</button>{(!job.state || job.state === "pending" || job.state === "unknown") && <button type="button" disabled={!!busy} onClick={() => perform("正在取消原任务", async () => { const accepted = await cancelPreparationJob(job); setNotice(accepted ? "原任务的取消请求已送达，仍可查询最终状态；远端结果可能未知。" : "原任务已经结束，没有重复发送取消。"); })}>取消原任务</button>}</div>)}{discovered.map((row) => <div key={row.runId}><span>{row.kind === "plan" ? "制作提案" : "独立复核"} · {row.title}<em>（跨浏览器发现 · 本地索引缺项）</em></span><code>{row.runId.slice(0, 8)}</code><button type="button" disabled={!!busy} onClick={() => verifyDiscovered(row)}>查询原任务</button></div>)}</details>}
  </section>;
}
