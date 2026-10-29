import { api, OrafoApiError } from './http';
import { getSessionScope } from './session-scope';
import { shownError } from './shown-error';

export type DesignLayer = { id: string; type: 'rect' | 'text' | 'image'; x: number; y: number; width: number; height: number; opacity: number; rotation: number; text?: string; fontSize?: number; fontFamily?: string; fontWeight?: number; color?: string; lineHeight?: number; letterSpacing?: number; hidden?: boolean; brandRef?: unknown; url?: string; assetId?: string };
export type AnimationDesign = { entityId: string; title: string; revision: number; digest?: string; document?: { width: number; height: number; background: string; elements: DesignLayer[] }; available: boolean; reason: string };
export type AnimationKeyframe = { tick: number; x: number; y: number; rotation: number; opacity: number };
export type AnimationTrack = { layerId: string; keyframes: AnimationKeyframe[] };
export type LayerAnimationRequest = { schemaVersion: 1; operationId: string; branchId: string; designEntityId: string; designRevision: number; designDigest: string; durationTick: number; fps: 12 | 24; tracks: AnimationTrack[] };
export type LayerAnimationRun = { id: string; projectId: string; branchId: string; workspaceId: string; actorId: string; state: string; digest: string; spec: { request: LayerAnimationRequest; design: NonNullable<AnimationDesign['document']> }; error?: string; output?: { assetId: string; takeId: string; sha256: string; bytes: number; url: string; width: number; height: number; frames: number; fps: number } };
export type AnimationCapability = { available: boolean; reason: string; engine: string; execution: string; limits: { maxDurationTick: number; maxPixels: number; maxLayers: number; maxTracks: number; fps: number[] } };
export type AnimationIntent = { version: 1; identity: string; projectId: string; request: LayerAnimationRequest; stage: 'preparing' | 'prepared' | 'executing' | 'cancelling'; digest?: string; prepareRejected?: string };
export type AnimationJournal = { read(): string | null; write(value: string): void };
export class AnimationNotSubmittedError extends Error {}
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i, hash = /^[0-9a-f]{64}$/;
const same = (a: unknown, b: unknown): boolean => {
  if (Array.isArray(a) || Array.isArray(b)) return Array.isArray(a) && Array.isArray(b) && a.length === b.length && a.every((v, i) => same(v, b[i]));
  if (a && b && typeof a === 'object' && typeof b === 'object') { const x = a as Record<string, unknown>, y = b as Record<string, unknown>; return Object.keys(x).length === Object.keys(y).length && Object.keys(x).every(k => same(x[k], y[k])); }
  return a === b;
};
function scope(identity: string) { const now = getSessionScope(); if (now.phase !== 'active' || now.identity !== identity) throw new Error('账号或工作室已变化，请在原账号读取原动画。'); }
function captureScope(identity: string) { const generation = getSessionScope().generation; const current = () => { scope(identity); if (getSessionScope().generation !== generation) throw new Error('原会话已改变，请在当前会话读取原动画；没有继续原发送。'); }; current(); return current; }
export function animationError(error: unknown) {
  if (error instanceof OrafoApiError && error.status === 404) return '当前服务尚未提供动画入口，或原任务暂未找到。请保留原编号并核对部署版本（图层动画需 migration ≥145）。';
  if (error instanceof OrafoApiError && error.status >= 500) {
    const detail = `${error.code} ${error.message}`.toLowerCase();
    if (detail.includes('does not exist') || detail.includes('undefined_table') || detail.includes('migration') || detail.includes('relation') || detail.includes('schema')) {
      return '图层动画数据表尚未迁移完成（需 migration ≥145）。请升级数据库后再进入本页。';
    }
  }
  return shownError(error, '动画结果尚未确认，请保留原编号并读取原任务。');
}
export function sampleAnimationFrame(document: NonNullable<AnimationDesign['document']>, request: Pick<LayerAnimationRequest, 'durationTick' | 'fps' | 'tracks'>, frame: number) {
  if (!Number.isInteger(frame) || frame < 0 || frame >= request.durationTick * request.fps / 1000) throw new Error('动画帧序号越界。');
  const tick = frame * 1000 / request.fps;
  const tracks = new Map(request.tracks.map(track => [track.layerId, track]));
  return { ...document, elements: document.elements.map(layer => {
    const track = tracks.get(layer.id); if (!track) return { ...layer };
    let a = track.keyframes[0], b = track.keyframes.at(-1)!;
    for (let i = 1; i < track.keyframes.length; i++) if (track.keyframes[i].tick >= tick) { a = track.keyframes[i - 1]; b = track.keyframes[i]; break; }
    const t = Math.max(0, Math.min(1, (tick - a.tick) / (b.tick - a.tick)));
    return { ...layer, x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t, rotation: a.rotation + (b.rotation - a.rotation) * t, opacity: a.opacity + (b.opacity - a.opacity) * t };
  }) };
}
export function buildAnimationRequest(design: AnimationDesign, branchId: string, durationTick: number, fps: 12 | 24, tracks: AnimationTrack[]): LayerAnimationRequest {
  const doc = design.document;
  if (!design.available || !doc || !design.digest || !hash.test(design.digest) || !uuid.test(design.entityId) || !uuid.test(branchId) || !Number.isInteger(design.revision) || design.revision < 1 || !Number.isInteger(durationTick) || durationTick < 100 || durationTick > 5000 || ![12, 24].includes(fps) || durationTick * fps % 1000 !== 0 || tracks.length < 1 || tracks.length > 16) throw new Error('请选可用的原设计、完整时长和至少一条动画轨道。');
  const ids = new Set<string>();
  for (const track of tracks) {
    const layer = doc.elements.find(row => row.id === track.layerId);
    if (!layer || layer.brandRef || ids.has(track.layerId) || track.keyframes.length < 2 || track.keyframes.length > 32 || track.keyframes[0].tick !== 0 || track.keyframes.at(-1)!.tick !== durationTick) throw new Error('动画图层或关键帧不完整，品牌引用层保持静止。');
    ids.add(track.layerId);
    for (const [i, key] of track.keyframes.entries()) if (![key.x, key.y, key.rotation, key.opacity].every(Number.isFinite) || Math.abs(key.x) > 12800 || Math.abs(key.y) > 12800 || Math.abs(key.rotation) > 3600 || key.opacity < 0 || key.opacity > 1 || !Number.isInteger(key.tick) || key.tick < 0 || key.tick > durationTick || i > 0 && key.tick <= track.keyframes[i - 1].tick) throw new Error('关键帧位置、旋转、透明度或时点无效。');
  }
  return { schemaVersion: 1, operationId: crypto.randomUUID(), branchId, designEntityId: design.entityId, designRevision: design.revision, designDigest: design.digest, durationTick, fps, tracks: structuredClone(tracks) };
}
export function parseAnimationIntent(raw: string): AnimationIntent {
  const value = JSON.parse(raw) as AnimationIntent;
  if (!value || value.version !== 1 || typeof value.identity !== 'string' || value.identity.split(':').length !== 2 || !value.identity.split(':').every(part => uuid.test(part)) || !uuid.test(value.projectId) || !value.request || !uuid.test(value.request.operationId) || !uuid.test(value.request.branchId) || !uuid.test(value.request.designEntityId) || !hash.test(value.request.designDigest) || value.request.schemaVersion !== 1 || !Number.isInteger(value.request.designRevision) || value.request.designRevision < 1 || ![12, 24].includes(value.request.fps) || !Number.isInteger(value.request.durationTick) || value.request.durationTick < 100 || value.request.durationTick > 5000 || value.request.durationTick * value.request.fps % 1000 !== 0 || !Array.isArray(value.request.tracks) || value.request.tracks.length < 1 || value.request.tracks.length > 16 || !['preparing', 'prepared', 'executing', 'cancelling'].includes(value.stage) || value.stage !== 'preparing' && (!value.digest || !hash.test(value.digest))) throw new Error('原动画请求无法完整读取，请保留原记录。');
  const ids = new Set<string>();
  for (const track of value.request.tracks) {
    if (!track || typeof track.layerId !== 'string' || ids.has(track.layerId) || !Array.isArray(track.keyframes) || track.keyframes.length < 2 || track.keyframes.length > 32 || track.keyframes[0]?.tick !== 0 || track.keyframes.at(-1)?.tick !== value.request.durationTick) throw new Error('原动画关键帧记录不完整。');
    ids.add(track.layerId);
    for (const [i, key] of track.keyframes.entries()) if (!key || ![key.x, key.y, key.rotation, key.opacity].every(Number.isFinite) || Math.abs(key.x) > 12800 || Math.abs(key.y) > 12800 || Math.abs(key.rotation) > 3600 || key.opacity < 0 || key.opacity > 1 || !Number.isInteger(key.tick) || key.tick < 0 || key.tick > value.request.durationTick || i > 0 && key.tick <= track.keyframes[i - 1].tick) throw new Error('原动画关键帧记录无效。');
  }
  return value;
}
function base(intent: AnimationIntent) { return `/projects/${encodeURIComponent(intent.projectId)}/layer-animations`; }
function checkRun(intent: AnimationIntent, run: LayerAnimationRun) {
  const [workspace, actor] = intent.identity.split(':');
  if (run?.id !== intent.request.operationId || run.projectId !== intent.projectId || run.branchId !== intent.request.branchId || run.workspaceId !== workspace || run.actorId !== actor || !hash.test(run.digest) || !same(run.spec?.request, intent.request) || intent.digest && run.digest !== intent.digest) throw new Error('读取的动画与原请求不一致，没有重新提交。');
  const doc = run.spec.design;
  if (!['prepared', 'running', 'succeeded', 'failed', 'unknown', 'cancelled'].includes(run.state) || !doc || !Number.isInteger(doc.width) || !Number.isInteger(doc.height) || doc.width < 16 || doc.height < 16 || doc.width > 1920 || doc.height > 1920 || doc.width * doc.height > 2073600 || typeof doc.background !== 'string' || !Array.isArray(doc.elements) || doc.elements.length > 64) throw new Error('动画状态或原画板回执无法核对，请保留原编号。');
  const output = run.output;
  if (run.state === 'succeeded' && !output || output && (run.state !== 'succeeded' || !uuid.test(output.assetId) || !uuid.test(output.takeId) || !hash.test(output.sha256) || !Number.isSafeInteger(output.bytes) || output.bytes < 1 || output.bytes > 100 * 1024 * 1024 || output.url !== `/api/v1/assets/${output.assetId}/file` || output.width !== doc.width || output.height !== doc.height || output.frames !== intent.request.durationTick * intent.request.fps / 1000 || output.fps !== intent.request.fps)) throw new Error('动画候选原件、尺寸或帧数回执无法核对，请只读取原任务。');
  return run;
}
export async function readLayerAnimation(intent: AnimationIntent, assertCurrent = captureScope(intent.identity)) {
  assertCurrent();
  const run = await api.request<LayerAnimationRun>('GET', `${base(intent)}/${intent.request.operationId}?branchId=${encodeURIComponent(intent.request.branchId)}`, undefined, undefined, { assertCurrent });
  assertCurrent(); return checkRun(intent, run);
}
export function retainAnimationReceipt(intent: AnimationIntent, run: LayerAnimationRun, journal: AnimationJournal): AnimationIntent {
  checkRun(intent, run);
  const raw = journal.read(); if (!raw) throw new Error('原动画请求记录缺失，请保留原编号。');
  const latest = parseAnimationIntent(raw);
  if (!same(latest.request, intent.request) || latest.identity !== intent.identity) throw new Error('原动画请求记录已变化，请读取原任务。');
  if (latest.stage !== 'preparing') return latest;
  const next: AnimationIntent = { ...latest, stage: 'prepared', digest: run.digest };
  persist(journal, next); return next;
}
async function locked<T>(intent: AnimationIntent, action: () => Promise<T>, assertCurrent = captureScope(intent.identity)) {
  assertCurrent();
  if (typeof navigator === 'undefined' || !navigator.locks) throw new AnimationNotSubmittedError('当前浏览器无法锁定动画请求，本次没有发送。');
  // The journal stores one pending operation per identity, so the coordination
  // key has exactly that same scope, including requests from different projects.
  return navigator.locks.request(`orafo-layer-animation:${intent.identity}`, { mode: 'exclusive', ifAvailable: true }, lock => {
    assertCurrent();
    if (!lock) throw new AnimationNotSubmittedError('另一个标签页正在处理原动画请求，本次没有发送。');
    return action();
  });
}
function persist(journal: AnimationJournal, intent: AnimationIntent) { try { const raw = JSON.stringify(intent); journal.write(raw); if (journal.read() !== raw) throw new Error('journal mismatch'); } catch { throw new AnimationNotSubmittedError('无法保存原动画请求，本次没有发送。'); } }
export async function prepareLayerAnimation(intent: AnimationIntent, journal: AnimationJournal) {
  const assertCurrent = captureScope(intent.identity);
  return locked(intent, async () => {
    const previous = journal.read();
    if (previous) {
      const saved = parseAnimationIntent(previous);
      if (!same(saved.request, intent.request) || saved.identity !== intent.identity) throw new Error('已有另一份动画请求待核对，请先读取原任务。');
      return readLayerAnimation(saved, assertCurrent);
    }
    persist(journal, intent); assertCurrent();
    try {
      const run = await api.request<LayerAnimationRun>('POST', base(intent), intent.request, undefined, { assertCurrent }); assertCurrent();
      return checkRun(intent, run);
    } catch (error) {
      assertCurrent();
      if (error instanceof OrafoApiError && error.status > 0 && error.status < 500) {
        if (![408, 429].includes(error.status) && error.code !== 'bad_response') persist(journal, { ...intent, prepareRejected: error.code });
        throw error;
      }
      return readLayerAnimation(intent, assertCurrent);
    }
  }, assertCurrent);
}
export async function executeLayerAnimation(intent: AnimationIntent, journal: AnimationJournal, cancel = false) {
  const assertCurrent = captureScope(intent.identity);
  const claim = await locked(intent, async () => {
    const raw = journal.read(); if (!raw) throw new Error('原动画请求未保存，本次没有发送。');
    const old = parseAnimationIntent(raw);
    if (!same(old.request, intent.request) || old.identity !== intent.identity || !intent.digest || old.digest !== intent.digest) throw new Error('原动画准备回执不一致，没有执行。');
    if (old.stage === 'cancelling' || !cancel && old.stage === 'executing') return { intent: old, send: false };
    if (old.stage !== 'prepared' && !(cancel && old.stage === 'executing')) throw new Error('请先读取原动画准备回执。');
    const next: AnimationIntent = { ...intent, stage: cancel ? 'cancelling' : 'executing' };
    persist(journal, next); assertCurrent();
    return { intent: next, send: true };
  }, assertCurrent);
  assertCurrent();
  if (!claim.send) return readLayerAnimation(claim.intent, assertCurrent);
  // Release the journal lock before the long local render. An explicit cancel
  // can now claim its own marker while execute is still awaiting its response.
  try {
    const run = await api.request<LayerAnimationRun>('POST', `${base(intent)}/${intent.request.operationId}/${cancel ? 'cancel' : 'execute'}`, { branchId: intent.request.branchId, expectedDigest: intent.digest }, undefined, { assertCurrent }); assertCurrent();
    return checkRun(intent, run);
  } catch (error) {
    assertCurrent();
    if (!cancel && error instanceof OrafoApiError && error.status === 409 && error.code === 'animation_busy') {
      // Only this server refusal proves the original operation never started.
      // Restore the confirmation under the same journal lock, and preserve a
      // cancellation claimed while the execute response was still pending.
      await navigator.locks.request(`orafo-layer-animation:${intent.identity}`, { mode: 'exclusive' }, () => {
        assertCurrent();
        const raw = journal.read(); if (!raw) throw new Error('原动画请求记录缺失，请保留原编号。');
        const latest = parseAnimationIntent(raw);
        if (!same(latest.request, intent.request) || latest.identity !== intent.identity || latest.digest !== intent.digest) throw new Error('原动画请求记录已变化，请读取原任务。');
        if (latest.stage === 'executing') persist(journal, { ...latest, stage: 'prepared' });
      });
    }
    if (error instanceof OrafoApiError && error.status > 0 && error.status < 500) throw error;
    return readLayerAnimation(claim.intent, assertCurrent);
  }
}
