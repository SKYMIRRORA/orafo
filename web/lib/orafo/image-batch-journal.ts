import { z } from 'zod';
import { requireBrowserSlotLock, BrowserSlotLockUnavailable } from './browser-slot-lock';
import { cacheScopeKey, cacheScopeNamespace, parseCacheScope, type CacheScope } from './cache/scope';
import { getSessionScope } from './session-scope';
import { shownError } from './shown-error';
import { canonicalImageBatchJSON, imageBatchRequestDigest, validateImageBatchReceipt, validateImageBatchRequest, type ImageBatchReceipt, type ImageBatchRequest } from './runtime-image-batch';
import { readBrowserOperationSlot, compareAndSetBrowserOperationSlot, BrowserOperationSlotUnavailable } from './browser-operation-slots';

export const IMAGE_BATCH_NOTICE = 'orafo:image-batch-changed:v1';
type StorageLike = Pick<Storage, 'getItem' | 'setItem'>;
export type ImageBatchAtomicSlot = { read: typeof readBrowserOperationSlot; compareAndSet: typeof compareAndSetBrowserOperationSlot };
export type ImageBatchPending = { request: ImageBatchRequest; requestDigest: string; preparedAt: string };
export type ImageBatchSlot = { schemaVersion: 1; namespace: string; cacheKey: string; projectId: string; branchId: string; targetObjectId: string; pending: ImageBatchPending | null; tracked: ImageBatchReceipt[] };
export type ImageBatchExport = { schemaVersion: 1; kind: 'orafo.image-batch-local-receipts'; exportedAt: string; slot: ImageBatchSlot };
export class ImageBatchPersistenceError extends Error { constructor() { super('原图片批次未能安全保存或回读，请保留原输入与原编号；没有自动重发。'); } }
export class ImageBatchNotSentError extends Error {}
const pendingError = () => new Error('本卡有原图片批次待核对，只能查询原批次；没有换号或再次提交。');
const scopeError = () => new Error('当前账号、数据服务或页面已变化，原图片批次保持隔离；没有发送或清除。');
export const imageBatchStorageKey = (scope: CacheScope, projectId: string, branchId: string, targetObjectId: string) => `orafo:image-batch:v1:${cacheScopeNamespace(scope)}:${projectId}:${branchId}:${targetObjectId}`;
export const imageBatchProjectionKey = (key: string) => `${key}:idb-projection:v1`;

export class ImageBatchJournal {
  constructor(private readonly deps: { projectId: string; branchId: string; targetObjectId: string; getScope: () => CacheScope | null; storage?: StorageLike; atomicSlot?: ImageBatchAtomicSlot; create: (request: ImageBatchRequest) => Promise<unknown>; read: (batchId: string, projectId: string, branchId: string) => Promise<unknown> }) {}
  private storage() { return this.deps.storage ?? localStorage; }
  private binding() {
    const scope = this.deps.getScope(), session = getSessionScope();
    if (!scope || session.phase !== 'active' || session.identity !== `${scope.workspaceId}:${scope.actorId}`) throw scopeError();
    const verified = parseCacheScope(scope, { workspaceId: scope.workspaceId, userId: scope.actorId });
    return { scope: verified, key: cacheScopeKey(verified), generation: session.generation, storageKey: imageBatchStorageKey(verified, this.deps.projectId, this.deps.branchId, this.deps.targetObjectId), primary: undefined as { initialized: boolean; raw: string | null } | undefined };
  }
  private current(binding: ReturnType<ImageBatchJournal['binding']>) { const now = this.binding(); if (now.key !== binding.key || now.generation !== binding.generation || now.storageKey !== binding.storageKey) throw scopeError(); }
  private notify() { if (typeof window !== 'undefined') window.dispatchEvent(new Event(IMAGE_BATCH_NOTICE)); }
  private empty(binding: ReturnType<ImageBatchJournal['binding']>): ImageBatchSlot { return { schemaVersion: 1, namespace: cacheScopeNamespace(binding.scope), cacheKey: binding.key, projectId: this.deps.projectId, branchId: this.deps.branchId, targetObjectId: this.deps.targetObjectId, pending: null, tracked: [] }; }
  private parse(binding: ReturnType<ImageBatchJournal['binding']>, raw: string | null): ImageBatchSlot {
    this.current(binding);
    if (raw === null) return this.empty(binding);
    let slot: ImageBatchSlot;
    try {
      slot = JSON.parse(raw) as ImageBatchSlot;
      const expected = this.empty(binding);
      if (!slot || slot.schemaVersion !== 1 || slot.namespace !== expected.namespace || slot.cacheKey !== expected.cacheKey || slot.projectId !== expected.projectId || slot.branchId !== expected.branchId || slot.targetObjectId !== expected.targetObjectId || !Array.isArray(slot.tracked) || slot.tracked.length > 200 || !Object.hasOwn(slot, 'pending') || Object.keys(slot).some(key => !Object.hasOwn(expected, key))) throw pendingError();
      if (slot.pending !== null && (!slot.pending || typeof slot.pending !== 'object' || !slot.pending.request)) throw pendingError();
      for (const request of [slot.pending?.request, ...slot.tracked.map(receipt => receipt.request)].filter(Boolean)) {
        const parsed = validateImageBatchRequest(request);
        if (parsed.projectId !== expected.projectId || parsed.branchId !== expected.branchId || parsed.targetObjectId !== expected.targetObjectId) throw pendingError();
      }
      if (slot.pending && (!/^[0-9a-f]{64}$/.test(slot.pending.requestDigest) || !Number.isFinite(Date.parse(slot.pending.preparedAt)) || Object.keys(slot.pending).some(key => !['request', 'requestDigest', 'preparedAt'].includes(key)))) throw pendingError();
    } catch { throw pendingError(); }
    return slot;
  }
  private load(binding: ReturnType<ImageBatchJournal['binding']>): ImageBatchSlot {
    let legacy: string | null, projection: string | null;
    try { legacy = this.storage().getItem(binding.storageKey); projection = this.storage().getItem(imageBatchProjectionKey(binding.storageKey)); } catch { throw new ImageBatchPersistenceError(); }
    const original = legacy === null ? null : this.parse(binding, legacy), mirrored = projection === null ? null : this.parse(binding, projection);
    if (original && mirrored && canonicalImageBatchJSON(original) !== canonicalImageBatchJSON(mirrored)) throw new Error('本机原批次与投影记录不一致，两份原记录均已保留；请恢复权威存储后核对，没有重新提交或清理。');
    return mirrored ?? original ?? this.empty(binding);
  }
  private atomic() { return this.deps.atomicSlot ?? { read: readBrowserOperationSlot, compareAndSet: compareAndSetBrowserOperationSlot }; }
  private mirror(binding: ReturnType<ImageBatchJournal['binding']>, slot: ImageBatchSlot) {
    this.current(binding);
    // IndexedDB is the durable authority. A failed optional projection cannot
    // erase a committed original ID or turn a confirmed receipt into absence.
    try { this.storage().setItem(imageBatchProjectionKey(binding.storageKey), JSON.stringify(slot)); } catch { /* Authoritative DB remains readable. Legacy key is read-only. */ }
  }
  private async authoritative(binding: ReturnType<ImageBatchJournal['binding']>, initialize = true) {
    const atomic = this.atomic(), assertCurrent = () => this.current(binding);
    let primary = await atomic.read(binding.storageKey, assertCurrent); this.current(binding);
    if (!primary.initialized) {
      if (!initialize) { binding.primary = primary; return this.load(binding); }
      const legacy = this.load(binding), raw = JSON.stringify(legacy);
      if (!await atomic.compareAndSet(binding.storageKey, primary, raw, assertCurrent)) primary = await atomic.read(binding.storageKey, assertCurrent);
      else primary = { initialized: true, raw };
    }
    this.current(binding);
    if (!primary.initialized) throw new BrowserOperationSlotUnavailable();
    const slot = this.parse(binding, primary.raw); binding.primary = primary;
    this.mirror(binding, slot); return slot;
  }
  private bound(binding: ReturnType<ImageBatchJournal['binding']>) { if (!binding.primary) throw new BrowserOperationSlotUnavailable(); return binding.primary.initialized ? this.parse(binding, binding.primary.raw) : this.load(binding); }
  read(): ImageBatchSlot { return structuredClone(this.load(this.binding())); }
  async admissionSnapshot() { return this.authoritative(this.binding(), false); }
  async snapshot() {
    const binding = this.binding();
    try { return await this.locked(binding, async () => this.bound(binding), false); }
    catch (cause) {
      if (cause instanceof BrowserSlotLockUnavailable) {
        try { return await this.authoritative(binding, false); }
        catch (readError) { if (readError instanceof BrowserOperationSlotUnavailable) return this.load(binding); throw readError; }
      }
      if (cause instanceof BrowserOperationSlotUnavailable) return this.load(binding);
      throw cause;
    }
  }
  private async save(binding: ReturnType<ImageBatchJournal['binding']>, slot: ImageBatchSlot) {
    this.current(binding); const raw = JSON.stringify(slot), atomic = this.atomic();
    if (!binding.primary || !await atomic.compareAndSet(binding.storageKey, binding.primary, raw, () => this.current(binding))) throw pendingError();
    this.current(binding);
    const observed = await atomic.read(binding.storageKey, () => this.current(binding));
    if (!observed.initialized || observed.raw !== raw) throw new ImageBatchPersistenceError();
    binding.primary = observed; this.mirror(binding, slot);
  }
  private async locked<T>(binding: ReturnType<ImageBatchJournal['binding']>, action: () => Promise<T>, initialize = true): Promise<T> {
    const locks = requireBrowserSlotLock(); let entered = false;
    try { return await locks.request(binding.storageKey, { mode: 'exclusive' }, async lock => { entered = true; if (!lock || lock.name !== binding.storageKey || lock.mode !== 'exclusive') throw new BrowserSlotLockUnavailable(); this.current(binding); await this.authoritative(binding, initialize); return action(); }); }
    catch (cause) { if (!entered) throw new BrowserSlotLockUnavailable(); throw cause; }
  }
  private async settle(binding: ReturnType<ImageBatchJournal['binding']>, original: ImageBatchPending, value: unknown) {
    const digest = await imageBatchRequestDigest(original.request); this.current(binding);
    if (digest !== original.requestDigest) throw pendingError();
    const receipt = await validateImageBatchReceipt(value, original.request, digest); this.current(binding);
    let localPendingRetained = false;
    try {
      await this.locked(binding, async () => {
        const slot = this.bound(binding);
        if (canonicalImageBatchJSON(slot.pending) !== canonicalImageBatchJSON(original)) throw pendingError();
        const existing = slot.tracked.find(row => row.batchId === receipt.batchId);
        if (existing && canonicalImageBatchJSON(existing) !== canonicalImageBatchJSON(receipt)) throw pendingError();
        // Persist and read back all child IDs plus the full frozen request and
        // quote while the original pointer still exists. Only then consume it.
        const tracked = existing ? slot.tracked : [...slot.tracked, receipt];
        const retained = { ...slot, tracked };
        await this.save(binding, retained);
        const current = this.bound(binding);
        if (canonicalImageBatchJSON(current) !== canonicalImageBatchJSON(retained)) throw pendingError();
        await this.save(binding, { ...retained, pending: null });
      });
    } catch (cause) { this.current(binding); if (cause instanceof BrowserSlotLockUnavailable || cause instanceof BrowserOperationSlotUnavailable || cause instanceof ImageBatchPersistenceError) localPendingRetained = true; else throw cause; }
    this.current(binding); this.notify(); return { receipt, localPendingRetained };
  }
  async execute(input: ImageBatchRequest, prepareTarget: () => Promise<void>) {
    let prepared: { binding: ReturnType<ImageBatchJournal['binding']>; original: ImageBatchPending };
    try {
      const binding = this.binding(); requireBrowserSlotLock();
      const previousTracking = await this.verifiedTracked(); this.current(binding);
      if (previousTracking.some(receipt => receipt.batchId === input.batchId)) throw new Error('原批次已有固定回执，只能核对原编号，没有再次发送。');
      const previous = await this.locked(binding, async () => this.bound(binding), false);
      if (previous.pending) throw pendingError();
      if (previous.tracked.length >= 200) throw new Error('本卡已保留200批记录，请先导出，再清理已核终态的本机跟踪；未完成与未知批次不会删除，本次未发送。');
      // Target persistence is not a runtime submission. Finish it outside the
      // native lock, before claiming an otherwise recover-only batch pointer.
      await prepareTarget(); this.current(binding);
      const request = structuredClone(validateImageBatchRequest(input));
      if (request.projectId !== this.deps.projectId || request.branchId !== this.deps.branchId || request.targetObjectId !== this.deps.targetObjectId) throw scopeError();
      const requestDigest = await imageBatchRequestDigest(request); this.current(binding);
      const original = { request, requestDigest, preparedAt: new Date().toISOString() };
      await this.locked(binding, async () => { const slot = this.bound(binding); if (slot.pending || canonicalImageBatchJSON(slot.tracked) !== canonicalImageBatchJSON(previousTracking)) throw pendingError(); if (slot.tracked.length >= 200) throw new Error('本卡已保留200批记录，请先导出，再清理已核终态的本机跟踪；未完成与未知批次不会删除，本次未发送。'); await this.save(binding, { ...slot, pending: original }); });
      prepared = { binding, original };
    } catch (cause) { throw new ImageBatchNotSentError(cause instanceof z.ZodError ? '整批普通图像正文或报价无法核对，没有发送请求。' : shownError(cause, '原批次无法持久保存，没有发送请求。')); }
    const { binding, original } = prepared;
    this.notify();
    await this.locked(binding, async () => { if (canonicalImageBatchJSON(this.bound(binding).pending) !== canonicalImageBatchJSON(original)) throw pendingError(); });
    this.current(binding);
    // Every failure, including 403/404/409, preserves the frozen original. A
    // response cannot prove that a previous same-ID attempt never happened.
    const response = await this.deps.create(original.request); this.current(binding);
    return this.settle(binding, original, response);
  }
  async recover() {
    const binding = this.binding(), original = (await this.snapshot()).pending; if (!original) throw pendingError();
    const response = await this.deps.read(original.request.batchId, this.deps.projectId, this.deps.branchId); this.current(binding);
    return this.settle(binding, original, response);
  }
  async verifiedTracked() {
    const binding = this.binding(), slot = await this.locked(binding, async () => this.bound(binding), false), receipts: ImageBatchReceipt[] = [];
    for (const receipt of slot.tracked) { receipts.push(await validateImageBatchReceipt(receipt, receipt.request)); this.current(binding); }
    return receipts;
  }
  async exportTracking(): Promise<ImageBatchExport> {
    const binding = this.binding(), slot = await this.snapshot();
    await this.verifiedTracked(); this.current(binding);
    if (slot.pending && await imageBatchRequestDigest(slot.pending.request) !== slot.pending.requestDigest) throw pendingError();
    this.current(binding);
    if (canonicalImageBatchJSON(slot) !== canonicalImageBatchJSON(await this.snapshot())) throw pendingError();
    return { schemaVersion: 1, kind: 'orafo.image-batch-local-receipts', exportedAt: new Date().toISOString(), slot: structuredClone(slot) };
  }
  async retireTracking(exported: ImageBatchExport, terminal: (receipt: ImageBatchReceipt) => Promise<boolean>) {
    const binding = this.binding(), original = await this.locked(binding, async () => this.bound(binding));
    if (exported.schemaVersion !== 1 || exported.kind !== 'orafo.image-batch-local-receipts' || canonicalImageBatchJSON(exported.slot) !== canonicalImageBatchJSON(original)) throw pendingError();
    const verified = await this.verifiedTracked(); this.current(binding);
    const retired = new Set<string>();
    for (const receipt of verified) {
      try {
        // Local JSON is not signed. Re-read every original parent receipt,
        // including rejections, before using it as retirement evidence.
        const value = await this.deps.read(receipt.batchId, this.deps.projectId, this.deps.branchId); this.current(binding);
        const originalReceipt = await validateImageBatchReceipt(value, receipt.request, receipt.requestDigest); this.current(binding);
        if (canonicalImageBatchJSON(originalReceipt) !== canonicalImageBatchJSON(receipt)) continue;
        if (originalReceipt.state === 'rejected' || await terminal(originalReceipt)) retired.add(receipt.batchId);
      } catch { this.current(binding); /* Unknown or inaccessible parents stay indexed. */ }
      this.current(binding);
    }
    if (!retired.size) throw new Error('没有可安全清理的已核终态批次；运行中、未知或读取失败的原批次全部保留，请稍后查询。');
    await this.locked(binding, async () => {
      const slot = this.bound(binding);
      if (canonicalImageBatchJSON(slot) !== canonicalImageBatchJSON(original)) throw pendingError();
      // The current pending pointer is never consumed by history retirement.
      await this.save(binding, { ...slot, tracked: slot.tracked.filter(receipt => !retired.has(receipt.batchId)) });
    });
    this.notify(); return { retired: retired.size, remaining: original.tracked.length - retired.size };
  }
}
