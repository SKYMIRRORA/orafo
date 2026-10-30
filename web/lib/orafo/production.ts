import type { ProjectReference } from "@/lib/studio";
import { speechCaptionId, speechWillSelect } from "./caption";
import { OrafoApiError } from "./http";
import { shownError } from "./shown-error";
import { assetUrl, snapshotCandidates, snapshotReferences, snapshotToProject, type Candidate } from "./mapping";
import { replaceCandidates, type ReplaceCandidate } from "./replace-take";
import { buildImageGenerationRequest, describeFailure, imageEditBlocked, requiresImageRequestRecovery, TERMINAL_STATES, type Capability, type ImageCapabilityId, type ImageEditRequest, type ImageProviderId, type RunRow } from "./runtime";
import { readImageRequestJournal, withImageRequestLock, writeImageRequestJournal, type ImageJournalOwner, type ImageJournalScope, type ImageRequestRecord } from "./image-request-journal";
import type { Snapshot } from "./types";
import { failureSource, type FailureSource } from "./generation-source";
import { buildReferenceFence, type ReferenceFence } from "./reference-fence";
import { conversationReferenceManifest, type ConversationDraftManifest } from './conversation-draft-source';
import { recipeReferenceIds } from './node-look';
import type { ImageReferencePlan } from './image-reference-plan';
import { shotPropReferences } from './shot-prop-references';
import { cacheScopeKey, type CacheScope } from './cache/scope';
import { getSessionScope } from './session-scope';
import { ImageBatchJournal, IMAGE_BATCH_NOTICE, type ImageBatchExport, type ImageBatchAtomicSlot } from './image-batch-journal';
import { canonicalImageBatchJSON, createImageBatch, getImageBatch, validateImageBatchRequest, type ImageBatchRequest, type ImageBatchReceipt } from './runtime-image-batch';
import type { GenerationQuote } from './generation-quote';

export type SpeechOffer = { takeId: string; selected: boolean; adopt: boolean; url?: string; durationMs?: number };
export type SpeechCaptionView = { text: string; startTick: number; endTick: number };
export type CardStatus = "queued" | "running" | "unknown" | "failed" | "new" | null;
export type ProductionFailure = { runId: string; message: string; source?: FailureSource };
export type CardView = { status: CardStatus; active: number; failures: ProductionFailure[]; unknown: ProductionFailure[]; candidates: Candidate[]; unseen: number; cancelledRunIds: string[] };
export type ProductionSummary = { running: number; failed: number; waiting: number; items: { cardId: string; kind: "running" | "failed" | "waiting"; runIds: string[]; count: number; message?: string; failures?: ProductionFailure[]; continuesOriginal?: boolean }[] };
type ImageBatchRecoveryRow = { cardId: string; batchId: string; message?: string; dismissible?: boolean; archiveCount?: number };
export type ProductionDeps = { projectId: string; branchId: string; api: Pick<typeof import("./runtime"), "createImageRun" | "listRuns" | "cancelRun" | "resumeRun"> & Partial<Pick<typeof import("./runtime"), "getRun">> & Partial<{ createImageBatch: typeof createImageBatch; getImageBatch: typeof getImageBatch }>; refresh: () => Promise<void>; ensure: (cardId: string) => Promise<void>; journalOwner?: ImageJournalOwner; storage?: Pick<Storage, "getItem" | "setItem">; batchAtomicSlot?: ImageBatchAtomicSlot; pollMs?: number; slowPollMs?: number };

export type ImageRequest = { goal: string; size: string; referenceAssetIds: string[]; referenceSnapshot?: readonly ProjectReference[]; referenceFence?: ReferenceFence; imageCapabilityId?: ImageCapabilityId; imageProvider?: ImageProviderId; imageEdit?: ImageEditRequest; generationQuote?: GenerationQuote };

const IMAGE_PROVIDER_REFS: Record<ImageProviderId, { min: number; max: number }> = {
  "image-01-live": { min: 1, max: 1 },
  "qwen-image-3.0-pro": { min: 0, max: 3 },
  "qwen-image-3.0": { min: 0, max: 3 },
  "qwen-image-2.1": { min: 0, max: 1 },
};

function imageProviderRefs(id: string) {
  return IMAGE_PROVIDER_REFS[id as ImageProviderId];
}

function imageEditOf(run: { imageEdit?: ImageEditRequest | null }): ImageEditRequest | undefined {
  const edit = run.imageEdit;
  if (!edit?.sourceAssetId || !edit.sourceTakeId || !edit.maskAssetId) return undefined;
  return { sourceAssetId: edit.sourceAssetId, sourceTakeId: edit.sourceTakeId, maskAssetId: edit.maskAssetId };
}

const RUNNING = ["running", "cancel_requested", "pausing"];
export const ACTIVE = ["queued", ...RUNNING];
const FAILED = ["failed", "interrupted", "waiting_input", "waiting_approval", "paused"];
const UNKNOWN = "waiting_external";
export const PROBLEMS = [...FAILED, UNKNOWN];
const MAX_DISMISSED = 200;

const newestFirst = (a: RunRow, b: RunRow) => Date.parse(b.createdAt) - Date.parse(a.createdAt);
const failureOf = (run: RunRow): ProductionFailure => {
  const source = failureSource(run);
  const message = run.state === "interrupted"
    ? "执行已中断。继续原运行；已经发出的请求只核对，不会再发一次。"
    : requiresImageRequestRecovery(run) && run.state === UNKNOWN ? "原图片任务结果待核对。仅会读取原任务，没有自动重派或更换模型。" : describeFailure(run.state === UNKNOWN ? "PROVIDER_OUTCOME_UNKNOWN" : run.reason);
  return { runId: run.id, message, ...(source ? { source } : {}) };
};
const reasonOf = (error: unknown) => (error instanceof OrafoApiError ? `${error.status === 0 ? "network" : error.code}: ` : undefined);

export class ProjectProduction {
  private runs = new Map<string, RunRow>();
  // Runs submitted here that the run list has not shown yet: a list read before the backend stored them must not drop them.
  private unlisted = new Set<string>();
  private creating = new Map<string, Promise<RunRow | null>>();
  private refreshed = new Set<string>();
  private dismissed: Set<string>;
  private seen: Record<string, number>;
  private candidates: Record<string, Candidate[]> = {};
  private timelineTakes: ReplaceCandidate[] = [];
  private speech: Record<string, SpeechOffer[]> = {};
  private captions: Record<string, SpeechCaptionView> = {};
  private refs: ProjectReference[] = [];
  private sourceSnapshot: Snapshot | null = null;
  private takes = new Set<string>();
  // Progress is summed up only for cards on the canvas, so leftovers of a deleted card or a reference image never count.
  private cards: string[] = [];
  private shotLinks = new Map<string, { poster: boolean; characters: string[]; scenes: string[] }>();
  private listeners = new Set<() => void>();
  private timer: ReturnType<typeof setTimeout> | null = null;
  private polling: Promise<void> | null = null;
  private stale = false;
  private disposed = false;
  private changes = 0;
  private batchScope: CacheScope | null = null;
  private batchEpoch = 0;
  private batchReadEpoch = 0;
  private batchJournals = new Map<string, ImageBatchJournal>();
  private batchPending = new Map<string, { batchId: string; message?: string; confirmed?: 'accepted' | 'rejected' }>();
  private batchErrors = new Map<string, string>();
  private batchNotices = new Map<string, { batchId: string; message: string }>();
  private batchTrackingCounts = new Map<string, number>();
  private batchArchiveRequested = new Set<string>();
  private batchChildren = new Set<string>();
  private pendingBatchChildren = new Set<string>();
  private readonly batchChanged = () => { this.restoreImageBatches(); };

  constructor(private readonly deps: ProductionDeps) {
    const dismissed = this.stored("dismissed");
    this.dismissed = new Set(Array.isArray(dismissed) ? dismissed.filter((id): id is string => typeof id === "string") : []);
    const seen = this.stored("seen");
    this.seen = seen && typeof seen === "object" && !Array.isArray(seen) ? (seen as Record<string, number>) : {};
    if (deps.journalOwner && (deps.storage || typeof localStorage !== "undefined")) for (const row of this.readRequestJournal()) {
      // Reload never resumes a POST. A pre-send intent may have crossed the
      // network before the previous tab disappeared, so only read its identity.
      if (!TERMINAL_STATES.includes(row.state)) { this.runs.set(row.id, { ...row, state: UNKNOWN, reason: "PROVIDER_OUTCOME_UNKNOWN: original image request requires inspection" }); this.unlisted.add(row.id); }
    }
    if (typeof window !== 'undefined') { window.addEventListener(IMAGE_BATCH_NOTICE, this.batchChanged); window.addEventListener('storage', this.batchChanged); }
  }

  get version() {
    return this.changes;
  }

  scriptSetterCharacters() {
    if (!this.sourceSnapshot || this.sourceSnapshot.project.id !== this.deps.projectId) return [];
    return this.sourceSnapshot.entities.filter(row => row.type === "character" && Number.isSafeInteger(row.revision) && row.revision > 0)
      .map(row => ({ id: row.id, title: row.title, revision: row.revision }));
  }

  setSnapshot(snapshot: Snapshot) {
    if (this.disposed) return;
    this.sourceSnapshot = structuredClone(snapshot);
    const { project } = snapshotToProject(snapshot);
    this.cards = [project.script, ...project.characters, ...project.scenes, ...project.shots].map((card) => card.id);
    this.shotLinks = new Map(project.shots.map((shot) => [shot.id, { poster: shot.kind === "poster", characters: [...(shot.characters ?? [])], scenes: [...(shot.scenes ?? [])] }]));
    this.candidates = snapshotCandidates(snapshot);
    const captions: Record<string, SpeechCaptionView> = {};
    for (const row of snapshot.captions ?? []) {
      if (!row.id || typeof row.text !== "string" || !Number.isSafeInteger(row.startTick) || !Number.isSafeInteger(row.endTick)) continue;
      captions[row.id] = { text: row.text, startTick: row.startTick, endTick: row.endTick };
    }
    this.captions = captions;
    const soundTracks = new Set(snapshot.tracks?.filter(track => track.kind === "audio").map(track => track.id));
    const usedSoundTakes = new Set(snapshot.clips?.filter(clip => clip.trackId && soundTracks.has(clip.trackId)).map(clip => clip.takeId));
    const audioAssets = new Map(snapshot.assets.filter((asset) => (asset.mimeType ?? "").startsWith("audio/")).map((asset) => [asset.id, asset]));
    const speech: Record<string, (SpeechOffer & { createdAt: number })[]> = {};
    for (const take of snapshot.takes) {
      const asset = audioAssets.get(take.assetId);
      if (!asset || take.status === "rejected") continue;
      const ready = captions[speechCaptionId(take.entityId) ?? ""] != null;
      if ((take.selected || usedSoundTakes.has(take.id)) && ready) continue;
      const createdAt = Date.parse(take.createdAt);
      const durationMs = Number.isSafeInteger(asset.durationMs) && (asset.durationMs ?? 0) > 0 ? asset.durationMs : undefined;
      (speech[take.entityId] ??= []).push({ takeId: take.id, selected: take.selected, adopt: speechWillSelect(snapshot.takes, take.entityId, take), createdAt: Number.isFinite(createdAt) ? createdAt : 0, url: assetUrl(take.assetId), ...(durationMs ? { durationMs } : {}) });
    }
    this.speech = Object.fromEntries(Object.entries(speech).map(([id, offers]) => [id, offers.sort((left, right) => right.createdAt - left.createdAt).map(({ takeId, selected, adopt, url, durationMs }) => ({ takeId, selected, adopt, ...(url ? { url } : {}), ...(durationMs ? { durationMs } : {}) }))]));
    this.refs = snapshotReferences(snapshot);
    this.takes = new Set(snapshot.takes.map((take) => take.id));
    this.timelineTakes = replaceCandidates(snapshot);
    this.restoreImageBatches();
    this.emit();
  }

  timelineCandidates(): ReplaceCandidate[] {
    return this.timelineTakes;
  }

  references(): ProjectReference[] {
    return this.refs;
  }
  planImageReferences(cardId: string, prompt: string, useReferences = true): ImageReferencePlan {
    if (!this.sourceSnapshot || this.disposed) throw new Error("项目参考尚未完整载入，请刷新后重新确认。");
    const adopted = (id: string) => this.candidates[id]?.find(row => row.selected && (!row.mimeType || row.mimeType.startsWith("image/")))?.assetId ?? "";
    const shot = this.shotLinks.get(cardId);
    const requested = useReferences ? recipeReferenceIds({ prompt, ownAssetId: adopted(cardId), linkedAssetIds: [...(shot?.characters ?? []), ...(shot?.scenes ?? [])].map(adopted), base: this.refs.map(row => row.assetId) }) : [];
    const assetIds = this.shotReferenceIds(cardId, requested);
    if (!useReferences && assetIds.length) throw new Error("这个分镜需要已采用的角色、场景或道具参考，请调整引用或到专用制作中确认；本次没有发送。");
    const propSources = shotPropReferences(this.sourceSnapshot, cardId).references;
    const fence = buildReferenceFence(this.sourceSnapshot, assetIds, [...propSources, ...this.refs], cardId);
    return { assetIds: [...assetIds], sourceSnapshot: fence.references.map(row => ({ ...row, url: assetUrl(row.assetId) })) };
  }
  conversationReferenceManifest(cardId: string): ConversationDraftManifest {
    return this.sourceSnapshot ? conversationReferenceManifest(this.sourceSnapshot, cardId) : { kind: 'node', targetId: cardId, targetAvailable: false, references: [], attachments: [] };
  }

  speechOffers(cardId: string): SpeechOffer[] {
    return this.speech[cardId] ?? [];
  }

  captionOf(shotId: string): SpeechCaptionView | null {
    const id = speechCaptionId(shotId);
    return id ? this.captions[id] ?? null : null;
  }

  async start() {
    await this.poll();
  }

  pendingImageRuns(): RunRow[] {
    return [...this.runs.values()].filter(run => !this.batchChildren.has(run.id) && requiresImageRequestRecovery(run) && this.unlisted.has(run.id)).map(run => structuredClone(run));
  }

  setImageBatchScope(scope: CacheScope | null) {
    if (scope && (scope.actorId !== this.deps.journalOwner?.userId || scope.workspaceId !== this.deps.journalOwner?.workspaceId)) scope = null;
    if ((scope ? cacheScopeKey(scope) : null) === (this.batchScope ? cacheScopeKey(this.batchScope) : null)) return;
    this.batchScope = scope ? structuredClone(scope) : null; this.batchEpoch++;
    for (const id of this.batchChildren) { this.runs.delete(id); this.unlisted.delete(id); }
    this.batchChildren.clear(); this.pendingBatchChildren.clear(); this.batchPending.clear(); this.batchErrors.clear(); this.batchNotices.clear(); this.batchTrackingCounts.clear(); this.batchArchiveRequested.clear(); this.batchJournals.clear();
    this.restoreImageBatches(); this.emit();
  }
  imageBatchRecoveries(): ImageBatchRecoveryRow[] {
    const rows: ImageBatchRecoveryRow[] = [...this.batchPending].map(([cardId, item]) => ({ cardId, ...item })).concat([...this.batchErrors].filter(([id]) => !this.batchPending.has(id)).map(([cardId, message]) => ({ cardId, batchId: '', message })), [...this.batchNotices].filter(([id]) => !this.batchPending.has(id) && !this.batchErrors.has(id)).map(([cardId, notice]) => ({ cardId, ...notice, dismissible: true })));
    for (const [cardId, count] of this.batchTrackingCounts) if (count > 0 && (count >= 200 || this.batchArchiveRequested.has(cardId)) && !this.batchErrors.has(cardId)) {
      const row = rows.find(row => row.cardId === cardId);
      if (row) row.archiveCount = count;
      else rows.push({ cardId, batchId: '', message: `本卡已保留${count}批记录。请先下载原记录，再清理已核终态的本机跟踪；运行中、未知和读取失败的批次会保留。`, archiveCount: count });
    }
    return rows;
  }
  dismissImageBatchNotice(cardId: string) { this.batchNotices.delete(cardId); this.emit(); }
  exportImageBatchTracking(cardId: string) { return this.batchJournal(cardId).exportTracking(); }
  retireImageBatchTracking(cardId: string, exported: ImageBatchExport) {
    return this.batchJournal(cardId).retireTracking(exported, async receipt => {
      if (!this.deps.api.getRun) return false;
      try {
        for (const item of receipt.request.items) {
          const run = await this.deps.api.getRun(item.id);
          const expected = { ...run, id: item.id, goal: item.goal, size: item.size, imageCapabilityId: item.imageCapabilityId, imageProvider: item.imageProvider, scope: { projectId: item.projectId, branchId: item.branchId, objectIds: [item.targetObjectId] }, referenceAssetIds: item.referenceAssetIds ?? [], referenceFence: item.referenceFence };
          if (!['succeeded', 'failed', 'cancelled'].includes(run.state) || /PROVIDER_OUTCOME_UNKNOWN|unknown_outcome/i.test(run.reason ?? '') || !this.sameImageRequest(expected, run)) return false;
        }
        return true;
      } catch { return false; }
    }).then(result => { this.batchArchiveRequested.delete(cardId); return result; });
  }
  private batchJournal(cardId: string) {
    let journal = this.batchJournals.get(cardId);
    if (!journal) { journal = new ImageBatchJournal({ projectId: this.deps.projectId, branchId: this.deps.branchId, targetObjectId: cardId, getScope: () => this.disposed ? null : this.batchScope, storage: this.deps.storage, atomicSlot: this.deps.batchAtomicSlot, create: request => { if (!this.deps.api.createImageBatch) throw new Error('整批准入服务尚未接入，没有发送请求。'); return this.deps.api.createImageBatch(request); }, read: (id, project, branch) => { if (!this.deps.api.getImageBatch) throw new Error('原批次查询尚未接入，原编号保留。'); return this.deps.api.getImageBatch(id, project, branch); } }); this.batchJournals.set(cardId, journal); }
    return journal;
  }
  private batchRows(request: ImageBatchRequest, pending: boolean) {
    const at = new Date().toISOString();
    for (const item of request.items) {
      this.batchChildren.add(item.id); if (pending) this.pendingBatchChildren.add(item.id); else this.pendingBatchChildren.delete(item.id);
      if (!this.runs.has(item.id)) { this.runs.set(item.id, { id: item.id, modality: 'image', state: UNKNOWN, reason: pending ? '原图片批次尚未核对，只查询原批次。' : '原图片批次已接受，正在读取原子任务。', planRevision: 0, goal: item.goal, size: item.size, scope: { projectId: item.projectId, branchId: item.branchId, objectIds: [item.targetObjectId] }, referenceAssetIds: item.referenceAssetIds ?? [], ...(item.referenceFence ? { referenceFence: item.referenceFence } : {}), ...(item.imageCapabilityId ? { imageCapabilityId: item.imageCapabilityId } : {}), ...(item.imageProvider ? { imageProvider: item.imageProvider } : {}), result: null, createdAt: at, updatedAt: at }); this.unlisted.add(item.id); }
    }
  }
  private restoreImageBatches() {
    if (!this.batchScope || this.disposed) return;
    const epoch = this.batchEpoch, readEpoch = ++this.batchReadEpoch, generation = getSessionScope().generation;
    const isCurrent = () => !this.disposed && epoch === this.batchEpoch && readEpoch === this.batchReadEpoch && generation === getSessionScope().generation;
    for (const cardId of this.cards) {
      const journal = this.batchJournal(cardId);
      void journal.snapshot().then(async slot => {
        if (!isCurrent()) return;
        this.batchErrors.delete(cardId); this.batchTrackingCounts.set(cardId, slot.tracked.length);
        if (slot.pending) {
          const previous = this.batchPending.get(cardId), retained = previous?.batchId === slot.pending.request.batchId ? previous : { batchId: slot.pending.request.batchId };
          this.batchPending.set(cardId, retained);
          if (retained.confirmed !== 'rejected') this.batchRows(slot.pending.request, retained.confirmed !== 'accepted');
        }
        else {
          const previous = this.batchPending.get(cardId);
          if (previous && !slot.tracked.some(row => row.batchId === previous.batchId)) this.batchErrors.set(cardId, '原批次持久标识已丢失，保留当前原编号；没有新建请求。');
          else this.batchPending.delete(cardId);
        }
        if (slot.tracked.length) {
          const receipts = await journal.verifiedTracked();
          if (!isCurrent()) return;
          for (const receipt of receipts) {
            if (receipt.state === 'accepted') this.batchRows(receipt.request, false);
            else for (const item of receipt.request.items) if (this.pendingBatchChildren.has(item.id)) { this.runs.delete(item.id); this.unlisted.delete(item.id); this.pendingBatchChildren.delete(item.id); }
          }
        }
        this.emit(); this.schedule();
      }).catch(cause => { if (isCurrent()) { this.batchErrors.set(cardId, shownError(cause, '原批次无法核对，没有发送请求。')); this.emit(); } });
    }
  }
  private async finishBatch(cardId: string, result: { receipt: ImageBatchReceipt; localPendingRetained: boolean }) {
    const { receipt, localPendingRetained } = result;
    if (localPendingRetained) this.batchArchiveRequested.add(cardId);
    if (receipt.state === 'rejected') {
      for (const item of receipt.request.items) { this.runs.delete(item.id); this.unlisted.delete(item.id); this.pendingBatchChildren.delete(item.id); }
      if (!localPendingRetained) this.batchPending.delete(cardId);
      const message = `本批未提交任何图片任务：${receipt.message || receipt.code}。原输入保留。`;
      if (localPendingRetained) this.batchPending.set(cardId, { batchId: receipt.batchId, message, confirmed: 'rejected' });
      this.batchNotices.set(cardId, { batchId: receipt.batchId, message });
      this.emit(); throw new Error(message);
    }
    this.batchRows(receipt.request, false);
    if (localPendingRetained) this.batchPending.set(cardId, { batchId: receipt.batchId, message: '整批已接受；本机原标识仍保留，只查询，不再提交。', confirmed: 'accepted' }); else this.batchPending.delete(cardId);
    this.emit(); await this.poll();
    return receipt.children.map(child => this.runs.get(child.runId) ?? null);
  }
  async recoverImageBatch(cardId: string) { return this.finishBatch(cardId, await this.batchJournal(cardId).recover()); }

  /** Freeze an ordinary shot batch only; the original target/reference fence remains authoritative. */
  automationTargetIds() { return this.sourceSnapshot?.entities.filter(entity=>entity.type==='shot').map(entity=>entity.id)??[]; }
  freezeAutomationBatch(input: ImageRequest & { cardId: string; count: number }): ImageBatchRequest {
    if (this.disposed || !this.sourceSnapshot || !this.batchScope || input.count < 2 || input.count > 4 || !Number.isInteger(input.count) || !input.generationQuote || input.imageEdit || input.imageProvider) throw new Error('自动计划只支持已报价的普通分镜图片2至4张，请重新核对。');
    const target = this.sourceSnapshot.entities.find(entity => entity.id === input.cardId);
    if (target?.type !== 'shot') throw new Error('首批自动出图仅支持普通分镜和图像卡，其他对象请使用原制作入口。');
    const references = this.shotReferenceIds(input.cardId, input.referenceAssetIds);
    if (JSON.stringify(references) !== JSON.stringify(input.referenceAssetIds)) throw new Error('实际引用已变化，没有准备自动计划。');
    const referenceFence = buildReferenceFence(this.sourceSnapshot, references, input.referenceSnapshot ?? [...shotPropReferences(this.sourceSnapshot,input.cardId).references,...this.refs],input.cardId);
    if (!referenceFence.target || referenceFence.target.entityRevision !== target.revision) throw new Error('原节点版本尚未核对，未准备自动计划。');
    const { projectId, branchId } = this.deps;
    return validateImageBatchRequest({ schemaVersion:1,batchId:crypto.randomUUID(),projectId,branchId,targetObjectId:input.cardId,executionPolicy:'sequential-v1',expectedQuote:structuredClone(input.generationQuote),items:Array.from({length:input.count},()=>buildImageGenerationRequest({id:crypto.randomUUID(),projectId,branchId,targetObjectId:input.cardId,goal:input.goal,size:input.size,referenceAssetIds:references,referenceFence,...(input.imageCapabilityId?{imageCapabilityId:input.imageCapabilityId}:{})})) });
  }

  async executeAutomationBatch(input: ImageBatchRequest, beforeSend: () => Promise<void>): Promise<void> {
    const request=validateImageBatchRequest(input),cardId=request.targetObjectId;
    if(this.disposed||request.projectId!==this.deps.projectId||request.branchId!==this.deps.branchId)throw new Error('原工程已变化，没有执行自动计划。');
    const epoch=this.batchEpoch,generation=getSessionScope().generation;
    try {
      const result=await this.batchJournal(cardId).execute(request,async()=>{
        this.assertNoPendingSingleImage(cardId);await this.deps.ensure(cardId);await beforeSend();this.assertNoPendingSingleImage(cardId);
        const first=request.items[0],fence=first.referenceFence;
        if(this.disposed||!this.sourceSnapshot||!fence?.target)throw new Error('原目标范围不完整，没有执行自动计划。');
        const current=buildReferenceFence(this.sourceSnapshot,first.referenceAssetIds??[],[...shotPropReferences(this.sourceSnapshot,cardId).references,...this.refs],cardId);
        if(canonicalImageBatchJSON(current)!==canonicalImageBatchJSON(fence))throw new Error('节点或引用版本已变化，没有执行原自动计划。');
      });
      await this.finishBatch(cardId,result);
    }catch(cause){if(!this.disposed&&epoch===this.batchEpoch&&generation===getSessionScope().generation){this.batchArchiveRequested.add(cardId);this.restoreImageBatches();}throw cause;}
  }

  async generate(input: ImageRequest & { cardId: string; count: number }) {
    if (this.disposed || input.count < 1) return [];
    if (!Number.isSafeInteger(input.count) || input.count > 4) throw new Error('普通单卡整批准入只支持2至4张；本次没有提交，不能改为逐项发送。');
    const referenceAssetIds = this.shotReferenceIds(input.cardId, input.referenceAssetIds);
    if (input.imageProvider) {
      const limit = imageProviderRefs(input.imageProvider);
      if (!limit) throw new Error("这个图像模型还没有接上，没有提交请求。");
      if (referenceAssetIds.length < limit.min) throw new Error("这个模型需要一张参考图，没有提交请求。");
      if (referenceAssetIds.length > limit.max) throw new Error(`这个模型一次最多 ${limit.max} 张参考图，没有提交请求。`);
    }
    if ((input.imageCapabilityId || input.referenceSnapshot !== undefined) && (JSON.stringify(referenceAssetIds) !== JSON.stringify(input.referenceAssetIds) || input.referenceSnapshot !== undefined && JSON.stringify(input.referenceSnapshot.map(row => row.assetId)) !== JSON.stringify(input.referenceAssetIds))) throw new Error("实际已采用参考与本批确认的顺序或版本不同，没有提交请求。");
    if (input.imageCapabilityId && (input.imageCapabilityId === "image.generate" && referenceAssetIds.length > 0 || referenceAssetIds.length > 3)) throw new Error("图片制作通道与实际参考不匹配，没有提交请求。");
    const referenceFence = this.sourceSnapshot ? buildReferenceFence(this.sourceSnapshot, referenceAssetIds, input.referenceSnapshot ?? [...shotPropReferences(this.sourceSnapshot, input.cardId).references, ...this.refs], input.cardId) : input.referenceFence;
    return this.launch(input.cardId, { ...input, referenceAssetIds, ...(referenceFence ? { referenceFence } : {}) }, input.count);
  }

  // A shot replaces uploaded references with the adopted pictures of its linked cards. Other cards, posters, and a generate before any snapshot keep the caller's ids.
  private shotReferenceIds(cardId: string, caller: string[]): string[] {
    const shot = this.shotLinks.get(cardId);
    if (!shot || shot.poster) return caller;
    const referenceAssetIds: string[] = [];
    for (const linked of [...shot.characters, ...shot.scenes]) {
      const assetId = this.candidates[linked]?.find((candidate) => candidate.selected && (!candidate.mimeType || candidate.mimeType.startsWith("image/")))?.assetId ?? "";
      if (!assetId || referenceAssetIds.includes(assetId)) continue;
      referenceAssetIds.push(assetId);
    }
    if (this.sourceSnapshot) for (const prop of shotPropReferences(this.sourceSnapshot, cardId).references) {
      if (referenceAssetIds.includes(prop.assetId)) throw new Error('人物、场景和道具不能用同一张图冒充不同参考；请核对本镜引用。');
      referenceAssetIds.push(prop.assetId);
    }
    if (referenceAssetIds.length > 3) throw new Error("本镜采用参考超过3张，请调整真实引用后生成，未发送请求");
    return referenceAssetIds;
  }

  // One repaint is one image on the adopted picture. It never goes through generate, and it does not adopt the result.
  async repaint(input: { cardId: string; goal: string; size: string; capabilities?: Capability[]; imageEdit?: ImageEditRequest | null }): Promise<boolean> {
    const edit = input.imageEdit ? imageEditOf({ imageEdit: input.imageEdit }) : undefined;
    const adopted = (this.candidates[input.cardId] ?? []).find((candidate) => candidate.selected);
    if (this.disposed || imageEditBlocked(input.capabilities) || !input.goal.trim() || !edit || !adopted || adopted.assetId !== edit.sourceAssetId || adopted.takeId !== edit.sourceTakeId) return false;
    const accepted = await this.launch(input.cardId, { goal: input.goal, size: input.size || adopted.size || "", referenceAssetIds: [], imageEdit: edit }, 1);
    return accepted.some((row) => row != null);
  }

  async retry(runId: string) {
    const run = this.runs.get(runId);
    const cardId = run?.scope.objectIds?.[0];
    if (this.disposed || !run || !cardId || !PROBLEMS.includes(run.state)) return;
    if (this.pendingBatchChildren.has(runId)) { await this.recoverImageBatch(cardId); return; }
    if (run.state === "interrupted") {
      await this.deps.api.resumeRun(run);
      await this.poll();
      return;
    }
    if (this.batchChildren.has(runId) && run.state === UNKNOWN) { await this.poll(); return; }
    // Frozen image requests retain their original identity across every retry.
    if (run.state === UNKNOWN && requiresImageRequestRecovery(run)) { await this.poll(); return; }
    if (run.state === UNKNOWN) await this.deps.api.cancelRun(run);
    if (this.disposed) return;
    const edit = imageEditOf(run);
    const launched = this.launch(cardId, { goal: run.goal, size: run.size ?? "", referenceAssetIds: edit ? [] : (run.referenceAssetIds ?? []), ...(run.imageCapabilityId ? { imageCapabilityId: run.imageCapabilityId } : {}), ...(run.imageProvider ? { imageProvider: run.imageProvider } : {}), ...(edit ? { imageEdit: edit } : run.referenceFence ? { referenceFence: run.referenceFence } : {}) }, 1);
    this.dismiss(runId);
    await launched;
  }

  dismiss(runId: string) {
    if (this.disposed || this.dismissed.has(runId)) return;
    this.dismissed = new Set([...this.dismissed, runId].slice(-MAX_DISMISSED));
    this.store("dismissed", [...this.dismissed]);
    this.emit();
  }

  async cancel(cardId: string) {
    if (this.disposed) return;
    if (this.batchPending.has(cardId)) throw new Error('请先查询原图片批次，未按未知结果发送子任务取消。');
    const open = this.runsOf(cardId).filter((run) => !TERMINAL_STATES.includes(run.state) && run.state !== "cancel_requested");
    const results = await Promise.allSettled(
      open.map(async (run) => {
        // A run still being submitted is cancelled as soon as the backend has it, so it cannot start a paid call later.
        const current = this.creating.has(run.id) ? await this.creating.get(run.id) : run;
        if (current && !TERMINAL_STATES.includes(current.state)) await this.deps.api.cancelRun(current);
      }),
    );
    // A list read already on its way may predate the cancel, so the state shown afterwards comes from a fresh one.
    await this.polling;
    await this.poll();
    const failed = results.find((result): result is PromiseRejectedResult => result.status === "rejected");
    if (failed) throw failed.reason;
  }

  markSeen(cardId: string) {
    const newest = this.candidates[cardId]?.[0]?.createdAt ?? 0;
    if (this.disposed || newest <= (this.seen[cardId] ?? 0)) return;
    this.seen = { ...this.seen, [cardId]: newest };
    this.store("seen", this.seen);
    this.emit();
  }

  card(cardId: string): CardView {
    const runs = this.runsOf(cardId);
    const shown = runs.filter((run) => !this.dismissed.has(run.id));
    const running = runs.filter((run) => RUNNING.includes(run.state)).length;
    const queued = runs.filter((run) => run.state === "queued").length;
    const failures = shown.filter((run) => FAILED.includes(run.state)).map(failureOf);
    const unknown = shown.filter((run) => run.state === UNKNOWN).map(failureOf);
    const unseen = this.unseen(cardId);
    const status: CardStatus = running ? "running" : queued ? "queued" : unknown.length ? "unknown" : failures.length ? "failed" : unseen ? "new" : null;
    return { status, active: running + queued, failures, unknown, candidates: this.candidates[cardId] ?? [], unseen, cancelledRunIds: runs.filter((run) => run.state === "cancelled").map((run) => run.id) };
  }

  summary(): ProductionSummary {
    const items: ProductionSummary["items"] = [];
    for (const cardId of this.cards) {
      const runs = this.runsOf(cardId);
      const active = runs.filter((run) => ACTIVE.includes(run.state)).map((run) => run.id);
      const problems = runs.filter((run) => PROBLEMS.includes(run.state) && !this.dismissed.has(run.id));
      const unseen = this.unseen(cardId);
      if (active.length) items.push({ cardId, kind: "running", runIds: active, count: active.length });
      if (problems.length) items.push({ cardId, kind: "failed", runIds: problems.map((run) => run.id), count: problems.length, message: failureOf(problems[0]).message, failures: problems.map(failureOf), ...(problems.every((run) => run.state === "interrupted") ? { continuesOriginal: true } : {}) });
      if (unseen) items.push({ cardId, kind: "waiting", runIds: [], count: unseen });
    }
    const total = (kind: string) => items.reduce((sum, item) => sum + (item.kind === kind ? item.count : 0), 0);
    return { running: total("running"), failed: total("failed"), waiting: total("waiting"), items };
  }

  subscribe(listener: () => void) {
    if (this.disposed) return () => undefined;
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  }

  dispose() {
    this.disposed = true;
    if (this.timer) clearTimeout(this.timer);
    this.timer = null;
    this.listeners.clear();
    this.batchScope = null; this.batchEpoch++;
    if (typeof window !== 'undefined') { window.removeEventListener(IMAGE_BATCH_NOTICE, this.batchChanged); window.removeEventListener('storage', this.batchChanged); }
  }

  private async launch(cardId: string, request: ImageRequest, count: number): Promise<(RunRow | null)[]> {
    if (count > 1) this.assertNoPendingSingleImage(cardId);
    if (this.batchScope) {
      const slot = await this.batchJournal(cardId).admissionSnapshot();
      if (slot.pending) { this.batchPending.set(cardId, { batchId: slot.pending.request.batchId }); this.batchRows(slot.pending.request, true); this.emit(); throw new Error('本卡有原图片批次待核对，没有新建请求。'); }
    }
    if (this.batchPending.has(cardId) || this.batchErrors.has(cardId)) throw new Error('本卡有原图片批次待核对，没有新建请求。');
    if (count > 1) {
      if (request.imageEdit || !request.generationQuote) throw new Error('整批完整报价尚未核对，没有发送请求。');
      const { projectId, branchId } = this.deps;
      const batch: ImageBatchRequest = { schemaVersion: 1, batchId: crypto.randomUUID(), projectId, branchId, targetObjectId: cardId, items: Array.from({ length: count }, () => buildImageGenerationRequest({ id: crypto.randomUUID(), projectId, branchId, targetObjectId: cardId, ...request })), expectedQuote: structuredClone(request.generationQuote), executionPolicy: 'sequential-v1' };
      const epoch = this.batchEpoch, generation = getSessionScope().generation;
      this.batchNotices.delete(cardId);
      try { return await this.finishBatch(cardId, await this.batchJournal(cardId).execute(batch, async () => { this.assertNoPendingSingleImage(cardId); await this.deps.ensure(cardId); this.assertNoPendingSingleImage(cardId); })); }
      catch (cause) { if (!this.disposed && epoch === this.batchEpoch && generation === getSessionScope().generation) { this.batchArchiveRequested.add(cardId); this.restoreImageBatches(); } throw cause; }
    }
    // A reload may not have its snapshot yet. Changing route or losing the
    // target projection cannot bypass an already retained frozen request.
    if ([...this.runs.values()].some(run => requiresImageRequestRecovery(run) && run.scope.objectIds?.includes(cardId) && !TERMINAL_STATES.includes(run.state))) throw new Error("本节点有原图片任务待核对，没有新建生成请求。");
    if (requiresImageRequestRecovery(request)) {
      if (request.imageCapabilityId && !["image.generate", "image.multireference"].includes(request.imageCapabilityId) || request.imageEdit || request.imageCapabilityId === "image.generate" && request.referenceAssetIds.length || request.referenceAssetIds.length > 3) throw new Error("图片制作通道与实际参考不匹配，没有提交请求。");
      if (!this.deps.journalOwner) throw new Error("图片原请求缺少持久身份，没有提交请求。");
      // The lock covers durable admission only, not the supplier request. Other
      // objects in the bounded batch may proceed independently.
      const created = await withImageRequestLock(this.journalScope(), async () => {
        const retained = this.readRequestJournal();
        if (retained.some(run => run.scope.objectIds?.includes(cardId) && !TERMINAL_STATES.includes(run.state))) throw new Error("本节点有原图片任务待核对，没有新建生成请求。");
        return this.prepareLaunch(cardId, request, count, retained);
      });
      return Promise.all(created);
    }
    return Promise.all(this.prepareLaunch(cardId, request, count));
  }

  private assertNoPendingSingleImage(cardId: string) {
    const pending = (run: RunRow) => !this.batchChildren.has(run.id) && requiresImageRequestRecovery(run) && run.scope.objectIds?.includes(cardId) && !TERMINAL_STATES.includes(run.state);
    if ([...this.runs.values()].some(pending)) throw new Error('本节点有原图片任务待核对，没有新建生成请求。');
    // This legacy key has no authority/data/access epoch. Its retained IDs can
    // block a new batch; they never authorize migration, dispatch or a read in
    // the current realm. Re-read metadata for a pointer saved after startup.
    if (this.deps.journalOwner && (this.deps.storage || typeof localStorage !== 'undefined') && this.readRequestJournal().some(pending)) throw new Error('本节点有原图片任务待核对，没有新建生成请求。');
  }

  private prepareLaunch(cardId: string, request: ImageRequest, count: number, retained?: ImageRequestRecord[]) {
    const { projectId, branchId } = this.deps;
    const at = new Date().toISOString();
    const edit = imageEditOf(request);
    const referenceAssetIds = edit ? [] : [...request.referenceAssetIds];
    const fence = request.referenceFence ? structuredClone(request.referenceFence) : undefined;
    const rows: ImageRequestRecord[] = Array.from({ length: count }, () => ({ id: crypto.randomUUID(), state: "queued", planRevision: 0, modality: "image", goal: request.goal, size: request.size, referenceAssetIds, ...(fence ? { referenceFence: fence } : {}), ...(request.imageCapabilityId ? { imageCapabilityId: request.imageCapabilityId } : {}), ...(request.imageProvider ? { imageProvider: request.imageProvider } : {}), ...(edit ? { imageEdit: edit } : {}), scope: { projectId, branchId, objectIds: [cardId] }, result: null, createdAt: at, updatedAt: at }));
    if (requiresImageRequestRecovery(request)) for (const row of rows) { row.imageSubmissionState = "prepared"; row.imageJournalScope = this.journalScope(); row.imageRequest = buildImageGenerationRequest({ id: row.id, projectId, branchId, targetObjectId: cardId, goal: request.goal, size: request.size, ...(request.imageCapabilityId ? { imageCapabilityId: request.imageCapabilityId } : {}), ...(request.imageProvider ? { imageProvider: request.imageProvider } : {}), referenceAssetIds, ...(fence ? { referenceFence: fence } : {}) }); }
    if (retained) writeImageRequestJournal(this.journalScope(), this.requestStorage(), [...retained, ...rows]);
    const ensured = Promise.resolve().then(() => this.deps.ensure(cardId));
    const submitted = rows.map(row => {
      let crossedSubmitBarrier = false;
      const created = ensured
        .then(async () => {
          if (requiresImageRequestRecovery(request)) await this.updateRequestJournal({ ...row, imageSubmissionState: "submitting" }, true);
          crossedSubmitBarrier = true;
          return this.deps.api.createImageRun({ id: row.id, projectId, branchId, targetObjectId: cardId, goal: request.goal, size: request.size, referenceAssetIds, ...(fence ? { referenceFence: fence } : {}), ...(request.imageCapabilityId ? { imageCapabilityId: request.imageCapabilityId } : {}), ...(request.imageProvider ? { imageProvider: request.imageProvider } : {}), ...(edit ? { imageEdit: edit } : {}) });
        })
        .then(
          (server) => this.settle(row, server),
          (error: unknown) => this.settle(row, null, error, crossedSubmitBarrier),
        );
      this.runs.set(row.id, row);
      this.unlisted.add(row.id);
      this.creating.set(row.id, created);
      return created;
    });
    this.emit();
    this.schedule();
    return submitted;
  }

  // The backend never stored a refused submission, so it stays on its card as a local failure until it is retried or dismissed.
  private async settle(row: RunRow, server: RunRow | null, error?: unknown, crossedSubmitBarrier = true): Promise<RunRow | null> {
    if (requiresImageRequestRecovery(row) && server && !this.sameImageRequest(row, server)) return this.settle(row, null, new Error("Original image receipt does not match the frozen request"), true);
    this.creating.delete(row.id);
    if (this.disposed) return server;
    if (this.unlisted.has(row.id)) {
      const imageEdit = (server ? imageEditOf(server) : undefined) ?? imageEditOf(row);
      const frozen = requiresImageRequestRecovery(row);
      const uncertain = frozen && crossedSubmitBarrier && (!(error instanceof OrafoApiError) || error.status === 0 || error.status >= 500);
      const next: ImageRequestRecord = server ? { ...server, ...(frozen ? { referenceAssetIds: server.referenceAssetIds ?? row.referenceAssetIds, imageSubmissionState: "accepted" as const } : {}) } : { ...row, state: uncertain ? UNKNOWN : "failed", reason: uncertain ? "PROVIDER_OUTCOME_UNKNOWN: original image request requires inspection" : !crossedSubmitBarrier && frozen ? "IMAGE_PREPARATION_FAILED: image request was not submitted" : reasonOf(error), ...(frozen ? { imageSubmissionState: uncertain ? "unknown" as const : crossedSubmitBarrier ? "refused" as const : "not_sent" as const } : {}) };
      if (imageEdit) next.imageEdit = imageEdit;
      this.runs.set(row.id, next);
      if (frozen) {
        try { await this.updateRequestJournal(next); }
        catch (journalError) {
          // A failed durable barrier sent nothing. Keep the exact local input
          // as not_sent without replacing a missing or corrupted journal.
          if (crossedSubmitBarrier) throw journalError;
        }
      }
    }
    this.emit();
    this.schedule();
    return server;
  }

  private poll(): Promise<void> {
    if (this.disposed) return Promise.resolve();
    this.polling ??= this.readRuns().finally(() => {
      this.polling = null;
      this.schedule();
    });
    return this.polling;
  }

  private async readRuns() {
    this.stale = false;
    const epoch = this.batchEpoch, generation = getSessionScope().generation;
    const isCurrent = () => !this.disposed && epoch === this.batchEpoch && generation === getSessionScope().generation;
    try {
      const rows = (await this.deps.api.listRuns(this.deps.projectId, this.deps.branchId)).filter((run) => run.modality === "image" && !!run.scope?.objectIds?.[0]);
      if (!isCurrent()) return;
      for (const local of this.pendingImageRuns()) {
        if (rows.some(row => row.id === local.id) || !this.deps.api.getRun) continue;
        try {
          const original = await this.deps.api.getRun(local.id);
          if (this.sameImageRequest(local, original)) rows.push(original);
        } catch { /* A 404 while the original POST settles is not permission to resend. */ }
      }
      for (const id of this.batchChildren) {
        if (this.pendingBatchChildren.has(id) || rows.some(row => row.id === id) || !this.deps.api.getRun) continue;
        const local = this.runs.get(id); if (!local) continue;
        try { const original = await this.deps.api.getRun(id); if (this.sameImageRequest(local, original)) rows.push(original); } catch { /* Accepted children are only queried by their original IDs. */ }
      }
      if (!isCurrent()) return;
      // A finished run's image reaches the candidates only through a refreshed snapshot; one refresh covers every run that
      // finished since the last read, and a run whose image is already in the snapshot needs none.
      const finished = rows.filter((run) => TERMINAL_STATES.includes(run.state) && !this.refreshed.has(run.id) && (run.result?.artifactRefs ?? []).some((ref) => ref.startsWith("take:") && !this.takes.has(ref.slice(5))));
      for (const run of finished) this.refreshed.add(run.id);
      if (finished.length) {
        await this.deps.refresh().catch(() => {
          for (const run of finished) this.refreshed.delete(run.id);
          this.stale = true;
        });
      }
      if (isCurrent()) await this.ingest(rows, isCurrent);
    } catch {
      if (isCurrent()) this.stale = true;
    }
  }

  private async ingest(rows: RunRow[], isCurrent: () => boolean) {
    for (const row of rows) {
      if (!isCurrent()) return;
      const local = this.runs.get(row.id);
      if (local && requiresImageRequestRecovery(local) && !this.sameImageRequest(local, row)) throw new Error("原图片请求内容不匹配，没有采用或重新生成。");
      if (!this.batchChildren.has(row.id) && requiresImageRequestRecovery(row)) await this.updateRequestJournal(row);
    }
    if (!isCurrent()) return;
    const next = new Map(rows.map((run) => {
      const imageEdit = imageEditOf(run) ?? imageEditOf(this.runs.get(run.id) ?? {});
      return [run.id, imageEdit ? { ...run, imageEdit } : run] as [string, RunRow];
    }));
    for (const id of this.unlisted) {
      const local = this.runs.get(id);
      if (next.has(id)) this.unlisted.delete(id);
      else if (local) next.set(id, local);
    }
    this.runs = next;
    this.emit();
  }

  private schedule() {
    if (this.timer) clearTimeout(this.timer);
    this.timer = null;
    if (this.disposed) return;
    const states = [...this.runs.values()].map((run) => run.state);
    const delay = states.some((state) => ACTIVE.includes(state)) ? this.deps.pollMs ?? 1500 : states.includes(UNKNOWN) || this.stale ? this.deps.slowPollMs ?? 15000 : null;
    if (delay !== null)
      this.timer = setTimeout(() => {
        this.timer = null;
        void this.poll();
      }, delay);
  }

  private runsOf(cardId: string) {
    return [...this.runs.values()].filter((run) => run.scope.objectIds?.[0] === cardId).sort(newestFirst);
  }

  private unseen(cardId: string) {
    const seen = this.seen[cardId] ?? 0;
    return (this.candidates[cardId] ?? []).filter((candidate) => !candidate.selected && candidate.createdAt > seen).length;
  }

  private emit() {
    this.changes += 1;
    for (const listener of [...this.listeners]) listener();
  }

  private stored(kind: "dismissed" | "seen"): unknown {
    try {
      return JSON.parse((this.deps.storage ?? localStorage).getItem(`orafo:${kind}:${this.deps.projectId}`) ?? "null");
    } catch {
      return null;
    }
  }

  private journalScope(): ImageJournalScope {
    if (!this.deps.journalOwner) throw new Error("图片原请求缺少身份范围");
    return { ...this.deps.journalOwner, projectId: this.deps.projectId, branchId: this.deps.branchId };
  }

  private requestStorage() {
    if (this.deps.storage) return this.deps.storage;
    if (typeof localStorage === "undefined") throw new Error("图片原请求无法持久保存，没有提交请求。");
    return localStorage;
  }
  private readRequestJournal() { return readImageRequestJournal(this.journalScope(), this.requestStorage()); }
  private async updateRequestJournal(row: ImageRequestRecord, requireOriginal = false) {
    if (!this.deps.journalOwner) {
      if (requireOriginal) throw new Error("图片原请求缺少持久身份，没有提交请求。");
      return;
    }
    await withImageRequestLock(this.journalScope(), async () => {
      const rows = this.readRequestJournal();
      // Preserve immutable complete request and owner scope while updating status.
      const original = rows.find(item => item.id === row.id);
      if (!original) {
        if (requireOriginal) throw new Error("图片原请求记录已丢失，没有提交请求。");
        return;
      }
      if (!this.sameImageRequest(original, row)) throw new Error("原图片请求内容不匹配，没有采用或重新生成。");
      const sameFrozenIntent = (saved: ImageRequestRecord) => this.sameImageRequest(saved, row) && JSON.stringify(saved.imageRequest) === JSON.stringify(row.imageRequest) && JSON.stringify(saved.imageJournalScope) === JSON.stringify(row.imageJournalScope);
      if (requireOriginal && (original.imageSubmissionState !== "prepared" || !sameFrozenIntent(original))) throw new Error("图片原请求持久身份或正文已变化，没有提交请求。");
      writeImageRequestJournal(this.journalScope(), this.requestStorage(), rows.map(item => item.id === row.id ? { ...item, ...row, referenceAssetIds: row.referenceAssetIds ?? [], imageSubmissionState: row.imageSubmissionState ?? "accepted" } : item));
      if (requireOriginal) {
        const confirmed = this.readRequestJournal().find(item => item.id === row.id);
        if (!confirmed || confirmed.imageSubmissionState !== "submitting" || !sameFrozenIntent(confirmed)) throw new Error("图片原请求未能持久保存，没有提交请求。");
      }
    });
  }
  private sameImageRequest(left: RunRow, right: RunRow) {
    return left.id === right.id && right.modality === "image" && left.goal === right.goal && left.size === right.size && left.imageCapabilityId === right.imageCapabilityId && left.imageProvider === right.imageProvider && left.scope.projectId === right.scope?.projectId && left.scope.branchId === right.scope?.branchId && JSON.stringify(left.scope.objectIds ?? []) === JSON.stringify(right.scope?.objectIds ?? []) && JSON.stringify(left.referenceAssetIds ?? []) === JSON.stringify(right.referenceAssetIds ?? []) && JSON.stringify(left.referenceFence ?? null) === JSON.stringify(right.referenceFence ?? null);
  }

  private store(kind: "dismissed" | "seen", value: unknown) {
    try {
      (this.deps.storage ?? localStorage).setItem(`orafo:${kind}:${this.deps.projectId}`, JSON.stringify(value));
    } catch {
      // These marks are a convenience; a full quota must not stop generation, whose state lives on the backend.
    }
  }
}
