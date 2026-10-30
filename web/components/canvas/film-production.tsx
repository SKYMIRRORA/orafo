"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useSession } from "@/components/auth-gate";
import { FunctionHelp } from "@/components/function-help";
import { AiPreviewFrame } from "@/components/ai-preview-mark";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import type { Project } from "@/lib/studio";
import { filmBatchFingerprint, filmProductionItems, filmProductionTargets, filmVideoPrompt, requireFilmBatchReady, type FilmProductionItem } from "@/lib/orafo/film-production";
import { ensureFirstFrameVideoBinding, readFirstFrameVideoReadiness, startFirstFrameVideoRun, FirstFrameVideoError } from "@/lib/orafo/first-frame-video";
import { createSpeechRun, getRun, imagePrompt, imageSize, listRuns, videoControls, type Capability, type ImageCapabilityId, type RunRow } from "@/lib/orafo/runtime";
import { FilmProductionRunStatus } from "./film-run-status";
import { defaultFilmImageCapability, filmImageChannel, hasFilmImageContinuity, type FilmImageChannel } from "@/lib/orafo/film-image-capability";
import { filmImageApproveBlockedReason, filmImageApproveSubmitBlockedReason } from "@/lib/orafo/film-image-review";
import { getSnapshot } from "@/lib/orafo/projects";
import { continueAnchorMediaRetrieval, continueUnsentMediaRun, inspectAnchorOperation, listAnchorOperations, prepareAnchorOperation, settleAnchorOperation } from "@/lib/orafo/workspace-anchors";
import type { Candidate } from "@/lib/orafo/mapping";
import type { ProjectProduction } from "@/lib/orafo/production";
import { OrafoApiError } from "@/lib/orafo/http";
import { filmPlanJobs, isActiveFilmPlanJob } from "@/lib/orafo/film-run";
import { isLongFilm, longFilmProgress } from "@/lib/orafo/film-long";
import { shownError } from "@/lib/orafo/shown-error";
import { filmPollFailureMessage } from "@/lib/orafo/film-poll-feedback";
import { filmQuoteItems, generationQuoteDetail, quoteError, quoteGeneration, sameGenerationQuote, type GenerationQuote } from "@/lib/orafo/generation-quote";
import { getComposerModels } from "@/lib/orafo/composer-picks";
import { loadModelCatalog, readyUpstream } from "@/lib/orafo/model-catalog";
import { getBilling } from "@/lib/orafo/billing";
import { filmCapacityStatus, readFilmCapacity, unknownFilmCapacity, requireFilmCapacity, requireFilmBatchStillAccepted, withFilmCapacityReservations, type FilmCapacityRun } from "@/lib/orafo/film-capacity";
import "./film-production.css";

type Kind = FilmProductionItem["kind"];
const names: Record<Kind, string> = { reference: "人物与场景", keyframe: "逐镜首帧", video: "视频片段", speech: "逐句配音" };
const imageModelName = (model: string) => model.startsWith("doubao-seedream-5-0-pro") ? "Seedream 5.0 Pro" : model;
export type FilmProductionSelection = { kind: Kind; ids: string[]; videoModelId?: string };
export type FilmProductionProps = {
  project: Project; branchId: string; capabilities: Capability[]; production?: ProjectProduction;
  initialSelection?: FilmProductionSelection;
  onClose: () => void; onSave: () => Promise<Project>; onRefresh: () => Promise<void>;
  onRecoverFilmPlan?: () => Promise<string>;
  onRetryFilmPlan?: () => Promise<string>;
  onContinueFilmPlan?: () => Promise<string>;
  onRepairFilmPlan?: () => Promise<string>;
  onRebuildFilmPlan?: () => Promise<string>;
  onAdopt: (candidate: Candidate) => Promise<void>; onAdoptSpeech: (shotId: string, takeId: string) => Promise<unknown>;
  onReviewFilmImage?: (takeId: string, decision: "approved" | "rejected", issues: string[]) => Promise<void>;
  onTimeline: () => void; onFocus: (id: string) => void;
  onProgress?: () => void;
};

export function FilmProduction(props: FilmProductionProps) {
  const { session } = useSession();
  const latest = useRef(props); latest.current = props;
  const [kind, setKind] = useState<Kind>(() => props.initialSelection?.kind ?? "reference");
  const [imageCapabilityId, setImageCapabilityId] = useState<ImageCapabilityId | undefined>(() => defaultFilmImageCapability(props.project, props.capabilities));
  const channelTouched = useRef(false);
  const channelRef = useRef(imageCapabilityId); channelRef.current = imageCapabilityId;
  useEffect(() => { if (!channelTouched.current && props.capabilities.length) { const preferred = defaultFilmImageCapability(props.project, props.capabilities); channelRef.current = preferred; setImageCapabilityId(preferred); } }, [props.project.id, props.capabilities]);
  const [items, setItems] = useState<FilmProductionItem[]>([]);
  const [runs, setRuns] = useState<RunRow[]>([]);
  const [capacity, setCapacity] = useState(unknownFilmCapacity);
  const [segment, setSegment] = useState(() => Math.max(0, Math.floor(props.project.shots.filter(shot => shot.kind !== "poster").findIndex(shot => props.initialSelection?.ids.includes(shot.id)) / 6)));
  const [chosen, setChosen] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const busyRef = useRef(false);
  const [message, setMessage] = useState("");
  const [pollMessage, setPollMessage] = useState("");
  const [plannedSegments, setPlannedSegments] = useState(0);
  const [hasOriginalPlan, setHasOriginalPlan] = useState(false);
  const [planBlocked, setPlanBlocked] = useState(true);
  const [planIssues, setPlanIssues] = useState<string[]>([]);
  const [canRetryPlan, setCanRetryPlan] = useState(false);
  const [canRepairPlan, setCanRepairPlan] = useState(false);
  const [canRebuildPlan, setCanRebuildPlan] = useState(false);
  const [confirmPlanRebuild, setConfirmPlanRebuild] = useState(false);
  const [confirmPlanRepair, setConfirmPlanRepair] = useState(false);
  const [confirmPlanRetry, setConfirmPlanRetry] = useState(false);
  const [pending, setPending] = useState<{ kind: Kind; ids: string[]; fingerprint: string; imageChannel?: FilmImageChannel; videoModel?: string; videoSources?: Record<string, { takeId: string; assetId: string; bindingId?: string; digest?: string }> } | null>(null);
  const [batchQuote, setBatchQuote] = useState<GenerationQuote | null>(null);
  const [batchQuoteError, setBatchQuoteError] = useState<string | null>(null);
  const [batchQuoteLoading, setBatchQuoteLoading] = useState(false);
  const [selectedIds, setSelectedIds] = useState<string[]>(() => [...(props.initialSelection?.ids ?? [])]);
  const [review, setReview] = useState<{ title: string; candidate: FilmProductionItem["candidates"][number]; decision: "approved" | "rejected" } | null>(null);
  const reviewTrigger = useRef<HTMLButtonElement | null>(null);
  const ctx = useMemo(() => ({ session, projectId: props.project.id, branchId: props.branchId, onBeforeMutation: () => latest.current.onSave() }), [session, props.project.id, props.branchId]);
  const localCapacityRuns = () => listAnchorOperations(ctx).filter(operation => operation.kind === "media-run" && ["submitting", "unknown", "accepted", "running"].includes(operation.state)).map(operation => ({ id: operation.id, state: operation.state === "unknown" ? "unknown" : "queued" }));
  const readCapacity = async (reserved: readonly FilmCapacityRun[] = []) => {
    const p = latest.current;
    const observed = await readFilmCapacity({
      loadCapacity: async () => (await getBilling()).capacity,
      loadRuns: async () => { const serverRuns = await listRuns(p.project.id, p.branchId); return [...serverRuns, ...(p.production?.pendingImageRuns() ?? []).filter(run => !serverRuns.some(server => server.id === run.id))]; },
      reservations: () => [...localCapacityRuns(), ...reserved],
    });
    setCapacity(observed.status);
    return observed;
  };
  const reload = useCallback(async () => {
    const p = latest.current;
    for (const operation of listAnchorOperations(ctx).filter(operation => operation.kind === "media-run" && ["submitting", "unknown", "accepted", "running"].includes(operation.state))) await inspectAnchorOperation(ctx, operation);
    const [snapshot, serverRuns, billing] = await Promise.all([getSnapshot(p.project.id), listRuns(p.project.id, p.branchId), getBilling().catch(() => null)]);
    const currentRuns = [...serverRuns, ...(p.production?.pendingImageRuns() ?? []).filter(run => !serverRuns.some(server => server.id === run.id))];
    if (snapshot.project.branchId !== p.branchId) throw new Error("方案已变化，请重新打开制作");
    const projected = filmProductionItems(p.project, snapshot, currentRuns);
    try {
      const allJobs = filmPlanJobs(ctx);
      if (isLongFilm(p.project)) setPlannedSegments(longFilmProgress(p.project, allJobs).completed);
      const jobs = allJobs.filter(isActiveFilmPlanJob);
      setPlanIssues([...new Set(jobs.flatMap(job => job.invalidResult?.diagnostics ?? []))]);
      setHasOriginalPlan(jobs.length > 0);
      setPlanBlocked(jobs.length > 0);
      setCanRepairPlan(jobs.some(job => !job.failure && ['rejected', 'unknown'].includes(job.state) && currentRuns.some(run => run.id === job.runId && run.state === 'succeeded')));
      setCanRebuildPlan(jobs.some(job => currentRuns.some(run => run.id === job.runId && run.state === 'failed' && run.step === 0 && run.reason?.startsWith('MEMORY_NEW_RUN_REQUIRED:') && run.reason.includes('MEMORY_INPUT_INVALID:'))));
      setCanRetryPlan(jobs.some(job => job.state === 'rejected' && job.failure?.code === 'OUTPUT_INCOMPLETE' && job.failure.finishReason === 'length'));
    } catch { setHasOriginalPlan(true); setPlanBlocked(true); setCanRetryPlan(false); setCanRepairPlan(false); setCanRebuildPlan(false); setPlanIssues([]); }
    const status = filmCapacityStatus(billing?.capacity, withFilmCapacityReservations(currentRuns, localCapacityRuns()));
    setItems(projected); setRuns(currentRuns); setCapacity(status);
    return { project: p.project, items: projected, capacity: status };
  }, [ctx]);
  useEffect(() => {
    let alive = true; let timer: ReturnType<typeof setTimeout>;
    const tick = async () => {
      try { await latest.current.onRefresh(); if (alive) { await reload(); if (alive) setPollMessage(""); } }
      catch (error) { if (alive) setPollMessage(filmPollFailureMessage(error)); }
      if (alive) timer = setTimeout(() => { void tick(); }, 2500);
    };
    void tick();
    return () => { alive = false; clearTimeout(timer); };
  }, [reload]);
  const filmShots = props.project.shots.filter(shot => shot.kind !== "poster");
  const segmentIds = new Set(filmShots.slice(segment * 6, segment * 6 + 6).map(shot => shot.id));
  const visible = items.filter(item => item.kind === kind && (kind === "reference" || segmentIds.has(item.id)));
  const canAdopt = (candidate: FilmProductionItem["candidates"][number]) => !candidate.stale && (candidate.imageReview === undefined || candidate.imageReview === "approved");
  const chosenCount = visible.filter(item => item.candidates.some(candidate => candidate.takeId === chosen[`${kind}:${item.id}`] && canAdopt(candidate) && candidate.takeId !== item.adoptedTakeId)).length;
  const perform = async (action: () => Promise<void>) => {
    if (busyRef.current) return;
    busyRef.current = true; setBusy(true); setMessage("");
    try { await action(); await latest.current.onRefresh(); await reload(); }
    catch (error) { setMessage(shownError(error, "操作没有完成，已有产物保留，请核对原记录后继续。")); }
    finally { busyRef.current = false; setBusy(false); }
  };
  async function propose() {
    if (planBlocked) { setMessage("原文字方案尚未通过核对与保存，请先处理文字方案；没有制作媒体。"); return; }
    try {
      const fresh = await reload();
      const currentVisible = fresh.items.filter(item => item.kind === kind && (kind === "reference" || segmentIds.has(item.id)));
      const missing = filmProductionTargets(currentVisible, kind, selectedIds);
      if (!missing.length) { setMessage("本段已有候选或已采用；选择候选后采用，勾选具体一项可以只重做它。"); return; }
      requireFilmCapacity(fresh.capacity, Math.min(missing.length, fresh.capacity.available) || 1);
      const targetItems = missing.slice(0, fresh.capacity.available);
      requireFilmBatchReady(kind, targetItems);
      if ((kind === "reference" || kind === "keyframe") && hasFilmImageContinuity(props.project) && !imageCapabilityId) throw new Error("请选择已配置的图片模型，未发送请求。");
      const imageChannel = kind === "reference" || kind === "keyframe" ? filmImageChannel(props.capabilities, imageCapabilityId, targetItems.map(item => item.references.length)) : undefined;
      const videoSources: Record<string, { takeId: string; assetId: string; bindingId?: string; digest?: string }> = {};
      if (kind === "video") for (const item of targetItems) {
        const result = await readFirstFrameVideoReadiness({ projectId: props.project.id, branchId: props.branchId, targetObjectId: item.id });
        if (result.ready) videoSources[item.id] = { takeId: result.review.source.takeId, assetId: result.review.source.assetId, bindingId: result.review.selection.bindingId, digest: result.review.briefDigest };
        else if (result.source && result.code === "FIRST_FRAME_BINDING_REQUIRED") videoSources[item.id] = { takeId: result.source.takeId, assetId: result.source.assetId };
        else throw new Error(result.message);
      }
      const videoModel = kind === "video" ? readyUpstream(await loadModelCatalog(), props.initialSelection?.videoModelId ?? getComposerModels().video) : undefined;
      setPending({ kind, ids: targetItems.map(item => item.id), fingerprint: filmBatchFingerprint(props.project, props.branchId, kind, targetItems, imageChannel), imageChannel, videoModel, videoSources });
    } catch (error) { setMessage(shownError(error, "当前输入尚未就绪，请检查素材和制作通道。")); }
  }
  const pendingQuote = useRef<{ pending: typeof pending; promise: Promise<GenerationQuote> } | null>(null);
  useEffect(() => {
    if (!pending) { setBatchQuote(null); setBatchQuoteError(null); setBatchQuoteLoading(false); return; }
    let cancelled = false;
    let request = pendingQuote.current?.pending === pending ? pendingQuote.current.promise : null;
    try {
      if (!request) { setBatchQuote(null); setBatchQuoteLoading(true); setBatchQuoteError(null); request = quoteGeneration(filmQuoteItems(props.project, pending, visible, props.capabilities, pending.videoModel)); pendingQuote.current = { pending, promise: request }; }
    }
    catch (error) { setBatchQuoteError(quoteError(error)); setBatchQuoteLoading(false); return; }
    void request.then(quote => { if (!cancelled) { setBatchQuote(quote); setBatchQuoteLoading(false); } }, error => { if (!cancelled) { setBatchQuoteError(quoteError(error)); setBatchQuoteLoading(false); } });
    return () => { cancelled = true; };
  }, [pending]);
  async function confirm() {
    const plan = pending;
    if (!plan || !batchQuote) return;
    try {
      requireFilmCapacity((await readCapacity()).status, plan.ids.length);
      const fresh = await quoteGeneration(filmQuoteItems(props.project, plan, visible, props.capabilities, plan.videoModel));
      if (!sameGenerationQuote(batchQuote, fresh)) { setBatchQuote(fresh); setMessage("价目已更新，请再看一次积分后确认。"); return; }
    } catch (error) { setBatchQuoteError(quoteError(error)); return; }
    setPending(null);
    await perform(async () => {
      if (filmPlanJobs(ctx).some(isActiveFilmPlanJob)) throw new Error("原文字方案尚未通过核对与保存，未提交媒体制作。");
      const p = latest.current;
      const saved = await p.onSave();
      const [snapshot, serverRuns] = await Promise.all([getSnapshot(saved.id), listRuns(saved.id, p.branchId)]);
      const currentRuns = [...serverRuns, ...(p.production?.pendingImageRuns() ?? []).filter(run => !serverRuns.some(server => server.id === run.id))];
      const current = filmProductionItems(saved, snapshot, currentRuns).filter(item => item.kind === plan.kind && plan.ids.includes(item.id));
      const imageChannel = plan.imageChannel ? filmImageChannel(p.capabilities, channelRef.current, current.map(item => item.references.length)) : undefined;
      if (current.length !== plan.ids.length || filmBatchFingerprint(saved, p.branchId, plan.kind, current, imageChannel) !== plan.fingerprint) throw new Error("内容、参考、图片模型或采用版本已改变，请重新核对本批。");
      requireFilmCapacity((await readCapacity()).status, current.length);
      requireFilmBatchReady(plan.kind, current);
      let accepted = 0;
      const submitted: FilmCapacityRun[] = [];
      // Bounded batches are submitted sequentially; each accepted Run is durable
      // and independently recoverable. A later failure keeps earlier receipts.
      for (const item of current) {
        if (filmPlanJobs(ctx).some(isActiveFilmPlanJob)) throw new Error("文字方案状态已变化，停止本批后续项；已接单项保留。");
        // Re-read immediately before creating another identity. This is an
        // observation, never a backend reservation; atomic admission still wins.
        const freshCapacity = await readCapacity(submitted);
        requireFilmBatchStillAccepted(freshCapacity.runs, submitted.map(run => run.id));
        requireFilmCapacity(freshCapacity.status, 1);
        setMessage(`正在提交第${accepted + 1}/${current.length}项，已接单项会继续制作。`);
        if (plan.kind === "reference" || plan.kind === "keyframe") {
          if (!p.production) throw new Error("制作服务尚未就绪");
          const isCharacter = saved.characters.some(card => card.id === item.id);
          const result = await p.production.generate({ cardId: item.id, goal: imagePrompt(saved, item.id), size: imageSize(saved.ratio, isCharacter ? "character" : plan.kind === "reference" ? "scene" : "shot"), count: 1, referenceAssetIds: plan.kind === "keyframe" ? item.references.map(reference => reference.assetId) : [], ...(plan.imageChannel?.id ? { imageCapabilityId: plan.imageChannel.id } : {}) });
          if (!result.some(Boolean)) throw new Error("本项尚未接单，请核对原记录，已接单项仍保留。");
          submitted.push(...result.filter((run): run is RunRow => !!run));
          requireFilmBatchStillAccepted(submitted, submitted.map(run => run.id));
        } else {
          const shot = saved.shots.find(shot => shot.id === item.id);
          if (!shot) throw new Error("镜头已变化");
          const ready = plan.kind === "video" ? await ensureFirstFrameVideoBinding(ctx, shot.id) : null;
          if (ready && !ready.ready) throw new Error(ready.message);
          const priorVideo = plan.videoSources?.[shot.id];
          if (ready?.ready && (!priorVideo || ready.review.source.takeId !== priorVideo.takeId || priorVideo.bindingId && (ready.review.selection.bindingId !== priorVideo.bindingId || ready.review.briefDigest !== priorVideo.digest))) throw new Error("首帧绑定或需求已变化，请重新核对本批；未发送视频。");
          if (plan.kind === "speech" && !p.capabilities.some(capability => capability.id === "audio.tts" && capability.available && typeof capability.parameters?.voice?.default === "string")) throw new Error("没有可用的配音声线，未发送请求。");
          const id = crypto.randomUUID();
          const goal = plan.kind === "video" ? filmVideoPrompt(saved, shot) : shot.notes;
          const operation = prepareAnchorOperation(ctx, { id, targetId: shot.id, type: plan.kind === "video" ? "film.first-frame-video" : "film.speech", kind: "media-run", request: { id, projectId: saved.id, branchId: p.branchId, targetObjectId: shot.id, modality: plan.kind === "video" ? "video" : "speech", goal } });
          let submittedRun: RunRow;
          try {
            if (plan.kind === "video" && ready?.ready) {
              const controls = plan.videoModel ? videoControls(saved.ratio, shot.duration, plan.videoModel) : undefined;
              submittedRun = await startFirstFrameVideoRun({ id, review: ready.review, goal: goal!, durationSeconds: controls?.durationSeconds ?? shot.duration, model: plan.videoModel });
            } else {
              const run = await createSpeechRun({ id, projectId: saved.id, branchId: p.branchId, shots: saved.shots.map(shot => ({ id: shot.id, line: shot.notes ?? "" })), shotId: shot.id, capabilities: p.capabilities });
              if (!run) throw new OrafoApiError(422, { code: "speech_input_invalid", message: "配音输入尚未就绪，未发送请求。" });
              if (run.id !== id || run.modality !== "speech" || run.scope.projectId !== saved.id || run.scope.branchId !== p.branchId || run.scope.objectIds?.length !== 1 || run.scope.objectIds[0] !== shot.id) throw new Error("配音回执范围不符，已保留原ID核对，不会重新发送。");
              submittedRun = run;
            }
            settleAnchorOperation(ctx, operation, "accepted");
          } catch (error) {
            settleAnchorOperation(ctx, operation, error instanceof FirstFrameVideoError && error.code !== "RUN_RECEIPT_INVALID" || error instanceof OrafoApiError && [400, 401, 403, 404, 409, 422].includes(error.status) ? "rejected" : "unknown");
            throw error;
          }
          submitted.push(submittedRun);
          requireFilmBatchStillAccepted(submitted, [submittedRun.id]);
        }
        accepted++;
      }
      setMessage(`已提交${accepted}项，本批结果进入候选；请选择后采用。`);
      setSelectedIds([]);
    });
  }
  async function adoptChosen() {
    await perform(async () => {
      const saved = await latest.current.onSave();
      const [snapshot, currentRuns] = await Promise.all([getSnapshot(saved.id), listRuns(saved.id, latest.current.branchId)]);
      const freshItems = filmProductionItems(saved, snapshot, currentRuns);
      const selected = freshItems.filter(item => item.kind === kind && visible.some(visibleItem => visibleItem.id === item.id)).flatMap(item => {
        const candidate = item.candidates.find(candidate => candidate.takeId === chosen[`${kind}:${item.id}`]);
        if (candidate && !canAdopt(candidate)) throw new Error(`${item.title}的图片或审阅状态已变化，请先核对画面；没有采用。`);
        return candidate && candidate.takeId !== item.adoptedTakeId ? [{ item, candidate }] : [];
      });
      if (!selected.length) throw new Error("请先逐项选择要采用的候选；没有自动选择。");
      for (const { item, candidate } of selected) {
        if (kind === "speech") {
          const shot = latest.current.project.shots.find(shot => shot.id === item.id);
          if (candidate.durationMs && shot && candidate.durationMs > shot.duration * 1000) throw new Error(`${item.title}的配音超过本镜时长，请先调整句子或声音，未改动时间线。`);
          const result = await latest.current.onAdoptSpeech(item.id, candidate.takeId);
          if (result !== "caption" && result !== "written") throw new Error("声音或字幕尚未写入，已完成项保留。");
        } else await latest.current.onAdopt(candidate);
      }
      setMessage(`已明确采用${selected.length}项；其余候选保留。`);
    });
  }
  const hasActive = runs.some(run => ["queued", "running", "waiting_external", "cancel_requested"].includes(run.state));
  const waitingFor = (reason: string) => visible.filter(item => item.unknownRunId && runs.some(run => run.id === item.unknownRunId && run.state === 'waiting_input' && run.reason?.startsWith(reason)));
  async function continueOriginals(unsent: boolean) {
    await perform(async () => {
      const originals = waitingFor(unsent ? 'CONTROL_UNSUPPORTED:' : 'PROVIDER_RETRIEVAL_PENDING:');
      for (const item of originals) {
        const operation = listAnchorOperations(ctx).find(operation => operation.id === item.unknownRunId) ?? { id: item.unknownRunId!, projectId: props.project.id, branchId: props.branchId, targetId: item.id, type: `film.${kind}.recovery`, kind: 'media-run' as const, state: 'unknown' as const, createdAt: Date.now(), request: { id: item.unknownRunId, projectId: props.project.id, branchId: props.branchId, targetObjectId: item.id, modality: kind === 'video' ? 'video' : 'speech' } };
        await (unsent ? continueUnsentMediaRun : continueAnchorMediaRetrieval)(ctx, operation);
      }
      setMessage(`已核对${originals.length}个原任务，没有新建生成任务。`);
    });
  }
  return <><Dialog open onOpenChange={open => { if (!open) props.onClose(); }}>
    <DialogContent className="film-production-dialog canvas-surface" aria-busy={busy}>
      <DialogHeader><div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 12, paddingRight: 32 }}><DialogTitle>短剧制作</DialogTitle><FunctionHelp topic="production" compact /></div><DialogDescription>{props.project.shots.filter(shot => shot.kind !== "poster").length}镜 · {props.project.shots.filter(shot => shot.kind !== "poster").reduce((sum, shot) => sum + shot.duration, 0)}秒 · {props.project.style} · {props.project.ratio}</DialogDescription></DialogHeader>
      <div className="film-production-body">
      <nav aria-label="制作阶段">{(Object.keys(names) as Kind[]).map(value => <button type="button" key={value} aria-pressed={kind === value} onClick={() => { setKind(value); setSelectedIds([]); setPending(null); setConfirmPlanRebuild(false); setConfirmPlanRepair(false); setConfirmPlanRetry(false); }}>{names[value]} <small>{items.filter(item => item.kind === value && item.adoptedTakeId).length}/{items.filter(item => item.kind === value).length}</small></button>)}</nav>
      <p id="film-plan-blocked" className="film-production-note" role="status">{planBlocked ? "文字方案尚未通过核对与保存：人物与场景、关键帧、视频、配音四个阶段都不能新派发媒体；已有候选仍可查看与审阅。切换阶段会清空未确认的本批制作面板。" : `当前阶段：${names[kind]}。一次只确认本阶段一批，不会自动跨阶段连做。`}</p>
      {kind !== "reference" && filmShots.length > 6 && <label className="film-production-segments">制作分段 <select aria-label="制作分段" value={segment} onChange={event => { setSegment(Number(event.target.value)); setSelectedIds([]); setPending(null); }}>{Array.from({ length: Math.ceil(filmShots.length / 6) }, (_, index) => <option value={index} key={index}>第{index + 1}段 · 第{index * 6 + 1}–{Math.min(filmShots.length, index * 6 + 6)}镜</option>)}</select></label>}
      {(kind === "reference" || kind === "keyframe") && <label className="film-production-channel">图片模型<select aria-label="图片模型" value={imageCapabilityId ?? "legacy"} disabled={busy} onChange={event => { channelTouched.current = true; const value = event.target.value === "legacy" ? undefined : event.target.value as ImageCapabilityId; channelRef.current = value; setImageCapabilityId(value); setPending(null); }}>{!hasFilmImageContinuity(props.project) && <option value="legacy">使用项目当前模型</option>}{hasFilmImageContinuity(props.project) && !imageCapabilityId && <option value="legacy" disabled>暂无可用图片模型</option>}{(["image.generate", "image.multireference"] as const).map(id => { const cap = props.capabilities.find(cap => cap.id === id); return <option key={id} value={id} disabled={!cap?.available || id === "image.generate" && kind === "keyframe" && visible.some(item => item.references.length > 0)}>{cap?.model ? imageModelName(cap.model) : id === "image.multireference" ? "参考图模型" : "图片模型"} · {id === "image.multireference" ? "支持0–3张参考" : "仅无参考图"}{!cap?.available ? " · 未就绪" : ""}</option>; })}</select><small>选择仅用于本次新任务；已受理及待核对任务保留原模型。</small></label>}
      <div className="film-production-actions"><button type="button" disabled={busy || planBlocked || !visible.length || !capacity.known || capacity.available < 1} aria-describedby={planBlocked ? "film-plan-blocked" : undefined} onClick={propose}>{selectedIds.length ? `只重做所选${selectedIds.length}项` : `生成缺少的${names[kind]}`}</button><button type="button" disabled={busy} onClick={() => { void perform(async () => { for (const operation of listAnchorOperations(ctx).filter(operation => operation.kind === "media-run" && ["submitting", "unknown", "accepted", "running"].includes(operation.state))) await inspectAnchorOperation(ctx, operation); for (const run of runs.filter(run => run.state === "waiting_external")) await getRun(run.id); setMessage("已核对原运行，没有重新生成。"); }); }}>刷新原运行</button><button type="button" onClick={props.onTimeline}>进入时间线与导出</button></div>
      <p className="film-production-note" aria-label="制作容量">{capacity.message} 余下项目需另行确认，不会自动等待后重发。</p>
      <p className="film-production-note">每批安全上限4项，在途任务按原ID恢复。每次生成进入候选；图片需先明确审阅造型、空间、灯光与动作，再选择并采用。勾选镜头可只重做这一镜，其他素材保持。视频时长为实际请求量，计费以供应商回执为准。</p>
      {isLongFilm(props.project) && props.onContinueFilmPlan && <button type="button" disabled={busy || plannedSegments === 10} onClick={() => { void perform(async () => { setMessage(await props.onContinueFilmPlan!()); }); }}>已保存{plannedSegments}/10段 · 继续分段规划</button>}
      {hasOriginalPlan && props.onRecoverFilmPlan && <button type="button" disabled={busy} onClick={() => { void perform(async () => { setMessage(await props.onRecoverFilmPlan!()); }); }}>核对原文字方案</button>}
      {canRepairPlan && props.onRepairFilmPlan && <button type="button" disabled={busy} onClick={() => setConfirmPlanRepair(true)}>核对并修复文字方案</button>}
      {canRebuildPlan && props.onRebuildFilmPlan && <button type="button" disabled={busy} onClick={() => setConfirmPlanRebuild(true)}>核对未派发的文字方案</button>}
      {planIssues.length > 0 && <details className="film-production-feedback" open><summary>原文字方案有{planIssues.length}项待修复约束</summary><ul>{planIssues.map((issue,index) => <li key={index}>{issue}</li>)}</ul><p>原输出和用量保留，修复通过前不制作媒体。</p></details>}
      {canRetryPlan && props.onRetryFilmPlan && <button type="button" disabled={busy} onClick={() => setConfirmPlanRetry(true)}>重新生成截断的文字方案</button>}
      {(kind === 'video' || kind === 'speech') && waitingFor('PROVIDER_RETRIEVAL_PENDING:').length > 0 && <button type="button" disabled={busy} onClick={() => { void continueOriginals(false); }}>继续取回原结果</button>}
      {(kind === 'video' || kind === 'speech') && waitingFor('CONTROL_UNSUPPORTED:').length > 0 && <button type="button" disabled={busy} onClick={() => { void continueOriginals(true); }}>输入修复后继续原任务</button>}
      {(message || busy) && <p className="film-production-feedback" data-state={busy ? "busy" : "info"} role="status">{message || "正在处理本批，请稍候。"}</p>}
      {pollMessage && <p className="film-production-feedback" data-state="info" role="status">{pollMessage}</p>}
      {hasActive && <p className="film-production-feedback" data-state="info" role="status">原任务正在执行或核对，关闭此窗不会重新发送。重新打开可继续读取。</p>}
      <div className="film-production-grid">{visible.map(item => {
        const modality = kind === "video" ? "video" : kind === "speech" ? "speech" : "image";
        const lastRun = runs.filter(run => run.modality === modality && run.scope.projectId === props.project.id && run.scope.branchId === props.branchId && run.scope.objectIds?.includes(item.id)).sort((a, b) => b.createdAt.localeCompare(a.createdAt))[0];
        const failure = lastRun && ["failed", "interrupted"].includes(lastRun.state) ? lastRun : undefined;
        const state = item.activeRunId ? "running" : item.unknownRunId ? "unknown" : failure ? "failed" : item.adoptedTakeId ? "adopted" : item.candidates.length ? "candidate" : "idle";
        return <article key={`${kind}:${item.id}`} data-film-item={item.id}>
        <header><label><input type="checkbox" checked={selectedIds.includes(item.id)} aria-label={`只重做${item.title}`} onChange={event => setSelectedIds(ids => event.target.checked ? [...ids, item.id] : ids.filter(id => id !== item.id))} />{item.title}</label><button type="button" onClick={() => props.onFocus(item.id)}>定位节点</button></header>
        <FilmProductionRunStatus state={state} interrupted={failure?.state === "interrupted"} adopted={!!item.adoptedTakeId} reason={failure?.reason} busy={busy} onProgress={modality === "image" ? props.onProgress : undefined} />
        {!!item.continuityIssues?.length && <p role="alert" className="film-production-feedback">连续性需要核对：{item.continuityIssues.join("；")}</p>}
        {kind === "keyframe" && <p>实际参考：{item.references.map(ref => ref.title).join("、") || "无"}{item.missingReferences.length ? `；缺少 ${item.missingReferences.join("、")}` : ""}</p>}
        <div className="film-production-candidates">{item.candidates.map(candidate => <div key={candidate.takeId} data-film-take={candidate.takeId} className={`film-production-candidate${chosen[`${kind}:${item.id}`] === candidate.takeId ? " is-chosen" : ""}`}>
          <input type="radio" disabled={!canAdopt(candidate)} name={`${kind}:${item.id}`} aria-label={`选择${item.title}候选 ${candidate.takeId}`} checked={chosen[`${kind}:${item.id}`] === candidate.takeId} onChange={() => setChosen(value => ({ ...value, [`${kind}:${item.id}`]: candidate.takeId }))} />
          {kind === "video" ? <AiPreviewFrame media="video"><video src={candidate.url} controls playsInline preload="metadata" /></AiPreviewFrame> : kind === "speech" ? <audio src={candidate.url} controls preload="metadata" /> : <AiPreviewFrame media="image"><img src={candidate.url} alt={`${item.title}候选`} loading="lazy" /></AiPreviewFrame>}
          <span>{candidate.stale ? "旧设计候选 · 需重做" : candidate.takeId === item.adoptedTakeId ? "已采用" : "候选"}{candidate.durationMs ? ` · ${(candidate.durationMs / 1000).toFixed(2)}秒` : ""}</span>
          {candidate.imageReview && <div className="film-production-review-status"><p>{candidate.imageReviewReason}</p>{props.onReviewFilmImage && (() => {
            const approveBlocked = filmImageApproveBlockedReason({ busy, imageSourceFresh: !!candidate.imageSourceFresh, imageReview: candidate.imageReview });
            const approveGapId = `film-approve-gap-${candidate.takeId}`;
            return <div><button type="button" disabled={!!approveBlocked} aria-describedby={approveBlocked ? approveGapId : undefined} onClick={event => { reviewTrigger.current = event.currentTarget; setReview({ title: item.title, candidate, decision: "approved" }); }}>通过画面审阅</button><button type="button" disabled={busy || candidate.imageReview === "rejected" && !candidate.selected} onClick={event => { reviewTrigger.current = event.currentTarget; setReview({ title: item.title, candidate, decision: "rejected" }); }}>退回修复</button>{approveBlocked && <p id={approveGapId} className="film-production-feedback" role="status">{approveBlocked}</p>}</div>;
          })()}</div>}
        </div>)}</div>
      </article>})}</div>
      </div>
      {!pending && !confirmPlanRetry && !confirmPlanRepair && !confirmPlanRebuild && visible.some(item => item.candidates.length > 0) && <div className="film-production-result-actions" role="region" aria-label="候选采用"><p>{chosenCount ? `已选${chosenCount}项候选` : visible.every(item => item.adoptedTakeId) ? "本阶段已采用，其他候选保留" : kind === "reference" || kind === "keyframe" ? "先审阅图片，再选择并采用" : "选择候选后，再明确采用"}</p><button type="button" disabled={busy || !chosenCount} onClick={() => { void adoptChosen(); }}>采用所选候选</button></div>}
      {confirmPlanRebuild && <div className="film-production-confirm" role="region" aria-label="确认重建未派发方案"><p>先核对原任务终态和完整派发账本。只有确认文字方案在调用模型之前失败，才以原完整输入新建1份候选。原任务保留，未知回执继续读取原身份。</p><div className="film-production-confirm-actions"><button type="button" disabled={busy || !canRebuildPlan} onClick={() => { setConfirmPlanRebuild(false); void perform(async () => { setMessage(await props.onRebuildFilmPlan!()); }); }}>确认重建1份文字方案</button><button type="button" disabled={busy} onClick={() => setConfirmPlanRebuild(false)}>返回修改</button></div></div>}
      {confirmPlanRepair && <div className="film-production-confirm" role="region" aria-label="确认修复文字方案"><p>先核对原文字输出。只有原任务已成功返回、但输出不满足分镜结构时，才生成1份修复候选；原记录与用量保留。本次不制作图片、视频或声音。</p><div className="film-production-confirm-actions"><button type="button" disabled={busy || !canRepairPlan} onClick={() => { setConfirmPlanRepair(false); void perform(async () => { setMessage(await props.onRepairFilmPlan!()); }); }}>确认生成1份修复方案</button><button type="button" disabled={busy} onClick={() => setConfirmPlanRepair(false)}>返回修改</button></div></div>}
      {confirmPlanRetry && <div className="film-production-confirm" role="region" aria-label="确认重新生成文字方案"><p>原文字方案已核实因输出长度限制失败。本次新建1份文字方案，输出预算16384 token。原失败记录与用量保留，图片、视频和配音需另行确认。</p><div className="film-production-confirm-actions"><button type="button" disabled={busy || !canRetryPlan} onClick={() => { setConfirmPlanRetry(false); void perform(async () => { setMessage(await props.onRetryFilmPlan!()); }); }}>确认生成1份新文字方案</button><button type="button" disabled={busy} onClick={() => setConfirmPlanRetry(false)}>返回修改</button></div></div>}
      {pending && <div className="film-production-confirm" role="region" aria-label="确认制作数量"><p>本批制作{pending.ids.length}{pending.kind === "video" ? "段视频，使用下列已采用首帧，按各镜时长请求" : pending.kind === "speech" ? "句配音，使用当前已配置声线" : "张图片"}。结果逐项进入候选。{batchQuote ? ` ${generationQuoteDetail(batchQuote)}` : batchQuoteLoading ? " 正在核对本次积分。" : ""}</p>{batchQuoteError && <p role="alert">{batchQuoteError}</p>}{pending.imageChannel && <p>本批模型：{imageModelName(pending.imageChannel.model)}。该选择随原请求保存，不自动换模型重试。</p>}{pending.kind === "video" && <div className="film-production-inputs">{pending.ids.map(id => <figure key={id}><img src={`/api/v1/assets/${pending.videoSources![id].assetId}/file`} alt={`${visible.find(item => item.id === id)?.title}本次首帧`} /><figcaption>{visible.find(item => item.id === id)?.title}</figcaption></figure>)}</div>}<div className="film-production-confirm-actions"><button type="button" disabled={busy || batchQuoteLoading || !!batchQuoteError || !batchQuote} onClick={() => { void confirm(); }}>确认本批制作</button><button type="button" onClick={() => setPending(null)}>返回修改</button></div></div>}
    </DialogContent>
  </Dialog>{review && <FilmImageReviewDialog title={review.title} candidate={review.candidate} decision={review.decision} onClose={() => setReview(null)} onRestoreFocus={() => reviewTrigger.current?.focus()} onSave={async issues => {
    if (busyRef.current || !latest.current.onReviewFilmImage) throw new Error("审阅服务尚未就绪，请保留当前候选。");
    busyRef.current = true; setBusy(true);
    try {
      await latest.current.onReviewFilmImage(review.candidate.takeId, review.decision, issues);
      await latest.current.onRefresh(); await reload();
      setChosen(value => { const next = { ...value }; for (const key of Object.keys(next)) if (next[key] === review.candidate.takeId) delete next[key]; return next; });
      setMessage(review.decision === "approved" ? "画面审阅已保存，请选择后明确采用。" : "已退回并取消本图采用，原图与生成记录保留。请修改节点约束后明确制作新版本。");
    } finally { busyRef.current = false; setBusy(false); }
  }} />}</>;
}

function FilmImageReviewDialog({ title, candidate, decision, onClose, onRestoreFocus, onSave }: { title: string; candidate: FilmProductionItem["candidates"][number]; decision: "approved" | "rejected"; onClose: () => void; onRestoreFocus: () => void; onSave: (issues: string[]) => Promise<void> }) {
  const [checks, setChecks] = useState<boolean[]>([false, false, false]);
  const [issues, setIssues] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const approving = decision === "approved";
  const validIssues = issues.split(/\r?\n/).map(issue => issue.trim()).filter(Boolean);
  const checksComplete = checks.every(Boolean);
  const approveSubmitBlocked = approving ? filmImageApproveSubmitBlockedReason({ busy, imageSourceFresh: !!candidate.imageSourceFresh, checksComplete }) : null;
  const rejectReady = validIssues.length > 0 && validIssues.length <= 12 && validIssues.every(issue => issue.length <= 500);
  const ready = approving ? !approveSubmitBlocked : rejectReady;
  const submitGapId = "film-approve-submit-gap";
  return <Dialog open onOpenChange={open => { if (!open && !busy) onClose(); }}><DialogContent className="film-image-review-dialog canvas-surface" onCloseAutoFocus={event => { event.preventDefault(); onRestoreFocus(); }} onEscapeKeyDown={event => { if (busy) event.preventDefault(); }} onPointerDownOutside={event => { if (busy) event.preventDefault(); }}>
    <DialogHeader><div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 12, paddingRight: 32 }}><DialogTitle>画面审阅 · {title}</DialogTitle><FunctionHelp topic="production" compact /></div><DialogDescription>审阅绑定当前候选与素材指纹。退回会取消本图采用，保留原始生成记录。</DialogDescription></DialogHeader>
    <form aria-label="确认画面审阅" role="region" onSubmit={event => { event.preventDefault(); if (!ready || busy) return; setBusy(true); setError(""); void onSave(approving ? [] : validIssues).then(onClose).catch(error => setError(shownError(error, "审阅未保存，请核对原候选后继续。"))).finally(() => setBusy(false)); }}>
      <div className="film-image-review-body"><img src={candidate.url} alt={`${title}本次审阅原图`} />{approving ? <fieldset><legend>请逐项核对实际画面</legend>{["外观与已保存设计一致", "构图、方位和物件状态正确", "没有多余角色、文字或提前完成的动作"].map((label, index) => <label key={label}><input type="checkbox" checked={checks[index]} disabled={busy} onChange={event => setChecks(value => value.map((check, i) => i === index ? event.target.checked : check))} />{label}</label>)}</fieldset> : <label>画面问题<textarea aria-label="画面问题" value={issues} disabled={busy} maxLength={6012} rows={5} placeholder="每行一项，写明需要修正的外观、方位或状态" onChange={event => setIssues(event.target.value)} /><small>最多12项，每项500字；退回后先修改对应节点，再明确制作新版本。</small></label>}</div>
      <footer>{error && <p role="alert">{error}</p>}{approving && approveSubmitBlocked && <p id={submitGapId} className="film-production-feedback" role="status">{approveSubmitBlocked}</p>}<button type="button" disabled={busy} onClick={onClose}>返回候选</button><button type="submit" disabled={busy || !ready} aria-describedby={approving && approveSubmitBlocked ? submitGapId : undefined}>{busy ? "正在保存审阅" : approving ? "确认通过画面审阅" : "确认退回修复"}</button></footer>
    </form>
  </DialogContent></Dialog>;
}
