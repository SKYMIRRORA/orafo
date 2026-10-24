import { IMAGE_PROVIDER_IDS, requiresImageRequestRecovery, type ImageGenerationBody, type RunRow } from "./runtime";

export type ImageJournalOwner = { userId: string; workspaceId: string };
export type ImageJournalScope = ImageJournalOwner & { projectId: string; branchId: string };
export type ImageRequestRecord = RunRow & { imageSubmissionState?: "prepared" | "submitting" | "accepted" | "unknown" | "refused" | "not_sent"; imageRequest?: ImageGenerationBody; imageJournalScope?: ImageJournalScope };
type StorageLike = Pick<Storage, "getItem" | "setItem">;
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
const queues = new Map<string, Promise<void>>();

export function imageRequestJournalKey(scope: ImageJournalScope): string {
  if (Object.values(scope).some(value => typeof value !== "string" || !uuid.test(value))) throw new Error("图片原请求的身份范围不完整，没有提交请求。");
  return `orafo:image-requests:v1:${scope.userId}:${scope.workspaceId}:${scope.projectId}:${scope.branchId}`;
}

export function readImageRequestJournal(scope: ImageJournalScope, storage: StorageLike): ImageRequestRecord[] {
  const raw = storage.getItem(imageRequestJournalKey(scope));
  if (raw === null) return [];
  const data: unknown = JSON.parse(raw);
  if (!Array.isArray(data) || data.length > 200) throw new Error("图片原请求记录无法核对，请保留记录；没有重新生成。");
  const ids = new Set<string>();
  for (const value of data) {
    const run = value as ImageRequestRecord;
    if (!run || !uuid.test(run.id) || ids.has(run.id) || run.modality !== "image" || !requiresImageRequestRecovery(run) || run.imageCapabilityId !== undefined && !["image.generate", "image.multireference"].includes(run.imageCapabilityId) || run.imageProvider !== undefined && (!IMAGE_PROVIDER_IDS.includes(run.imageProvider) || !!run.imageCapabilityId) || run.scope?.projectId !== scope.projectId || run.scope?.branchId !== scope.branchId || run.scope.objectIds?.length !== 1 || !uuid.test(run.scope.objectIds[0]) || typeof run.goal !== "string" || !run.goal.trim() || typeof run.size !== "string" || run.imageEdit || !Array.isArray(run.referenceAssetIds) || run.referenceAssetIds.length > 3 || new Set(run.referenceAssetIds).size !== run.referenceAssetIds.length || run.referenceAssetIds.some(id => !uuid.test(id)) || run.imageCapabilityId === "image.generate" && run.referenceAssetIds.length > 0) throw new Error("图片原请求身份或通道不一致，没有重新生成。");
    const request = run.imageRequest, owner = run.imageJournalScope;
    if (!owner || owner.userId !== scope.userId || owner.workspaceId !== scope.workspaceId || owner.projectId !== scope.projectId || owner.branchId !== scope.branchId || !request || request.id !== run.id || request.projectId !== scope.projectId || request.branchId !== scope.branchId || request.targetObjectId !== run.scope.objectIds[0] || request.goal !== run.goal || request.size !== run.size || request.modality !== "image" || request.mode !== "delegate" || request.budget?.maxSteps !== 1 || request.budget.maxImages !== 1 || request.imageCapabilityId !== run.imageCapabilityId || request.imageProvider !== run.imageProvider || JSON.stringify(request.referenceAssetIds ?? []) !== JSON.stringify(run.referenceAssetIds) || JSON.stringify(request.referenceFence ?? null) !== JSON.stringify(run.referenceFence ?? null) || !["prepared", "submitting", "accepted", "unknown", "refused", "not_sent"].includes(run.imageSubmissionState ?? "")) throw new Error("图片原请求正文或提交阶段无法核对，没有重新生成。");
    ids.add(run.id);
  }
  return data as ImageRequestRecord[];
}

export function writeImageRequestJournal(scope: ImageJournalScope, storage: StorageLike, rows: ImageRequestRecord[]) {
  if (rows.length > 200) throw new Error("图片原请求记录已满，请先核对已有任务，没有提交请求。");
  const key = imageRequestJournalKey(scope), serialized = JSON.stringify(rows);
  storage.setItem(key, serialized);
  if (storage.getItem(key) !== serialized) throw new Error("图片原请求未能持久保存，没有提交请求。");
}

export async function withImageRequestLock<T>(scope: ImageJournalScope, task: () => Promise<T>): Promise<T> {
  const key = imageRequestJournalKey(scope);
  const previous = queues.get(key) ?? Promise.resolve();
  let release!: () => void;
  const current = new Promise<void>(resolve => { release = resolve; });
  const tail = previous.catch(() => undefined).then(() => current);
  queues.set(key, tail);
  await previous.catch(() => undefined);
  try {
    return typeof navigator !== "undefined" && navigator.locks?.request ? await navigator.locks.request(key, task) : await task();
  } finally {
    release();
    if (queues.get(key) === tail) queues.delete(key);
  }
}
