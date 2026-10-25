import type { CapacityUsage } from "./billing";
import { api } from "./http";
import { cancelLibraryUpload, readLibraryUpload, type LibraryUpload, type LibraryUploadListing } from "./media-library";

export type StorageFile = { id: string; name: string; mimeType: string; size: number; createdAt: string; projectId: string; projectName: string; projectStatus: string };
export type StorageFiles = {
  items: StorageFile[]; nextCursor?: string;
  archiveImports?: { operationId: string; name: string; state: string; reservedBytes: number; updatedAt: string }[];
  scope: { workspaceId: string; includesArchived: boolean };
  summary: { usedBytes: number; reservedBytes: number; archiveReservedBytes?: number; limitBytes: number; fileCount: number; asOf: string };
  filtered: { count: number; bytes: number };
};
export type StorageFileFilter = { media: string; query: string; order: "size" | "newest" | "name" };
export function listStorageFiles(filter: StorageFileFilter, cursor = "") {
  const query = new URLSearchParams({ media: filter.media, query: filter.query, order: filter.order, limit: "50" });
  if (cursor) query.set("cursor", cursor);
  return api.request<StorageFiles>("GET", `/storage/files?${query}`);
}

export function validStorageBytes(value: unknown): value is number {
  return typeof value === "number" && Number.isSafeInteger(value) && value >= 0;
}

/** Preserve unknown values: an absent quota is not an empty workspace. */
export function storageCapacity(value?: Partial<CapacityUsage> | null) {
  const used = validStorageBytes(value?.storageUsedBytes) ? value.storageUsedBytes : null;
  const reserved = validStorageBytes(value?.storageReservedBytes) ? value.storageReservedBytes : null;
  const limit = validStorageBytes(value?.storageBytesEffective) ? value.storageBytesEffective : null;
  const nominal = validStorageBytes(value?.storageBytes) ? value.storageBytes : null;
  const known = used !== null && reserved !== null && limit !== null && Number.isSafeInteger(used + reserved);
  const total = known ? used + reserved : null;
  const available = total !== null && limit !== null ? Math.max(0, limit - total) : null;
  const over = total !== null && limit !== null ? Math.max(0, total - limit) : null;
  const percent = total !== null && limit !== null && limit > 0 ? total / limit * 100 : null;
  const usedPercent = used !== null && limit !== null && limit > 0 ? Math.min(100, used / limit * 100) : null;
  const reservedPercent = usedPercent !== null && reserved !== null && limit !== null && limit > 0 ? Math.min(100 - usedPercent, reserved / limit * 100) : null;
  return { used, reserved, limit, nominal, known, total, available, over, percent, usedPercent, reservedPercent };
}

export function storageBytes(value: unknown): string {
  if (!validStorageBytes(value)) return "—";
  if (value === 0) return "0 MiB";
  if (value < 1024 * 1024) return "小于 1 MiB";
  if (value < 1024 * 1024 * 1024) return `${(value / 1024 / 1024).toLocaleString("zh-CN", { maximumFractionDigits: 1 })} MiB`;
  return `${(value / 1024 / 1024 / 1024).toLocaleString("zh-CN", { maximumFractionDigits: 1 })} GiB`;
}

export function storageExactBytes(value: unknown): string {
  return validStorageBytes(value) ? `${value.toLocaleString("zh-CN")} 字节` : "大小未记录";
}

type UploadReader = { read: (id: string) => Promise<LibraryUpload> };
type UploadCanceller = UploadReader & { cancel: (id: string) => Promise<LibraryUpload> };
const originalUploadTransport: UploadCanceller = { read: readLibraryUpload, cancel: cancelLibraryUpload };

export function storageUploadExpired(item: LibraryUpload, now = Date.now()) {
  const expiresAt = (item as LibraryUpload & { expiresAt?: string }).expiresAt;
  return !!expiresAt && Number.isFinite(Date.parse(expiresAt)) && Date.parse(expiresAt) <= now;
}

export function validateStorageUploads(value: LibraryUploadListing, projectId: string, branchId: string) {
  const ids = new Set<string>();
  for (const item of value.items) {
    if (!item.id || item.projectId !== projectId || item.branchId !== branchId || ids.has(item.id)) throw new Error("上传记录的项目或原身份无法核对，请刷新后重试。");
    ids.add(item.id);
  }
  return value;
}

/** Verify the immutable original upload, never substitute a different session. */
export async function readOriginalStorageUpload(original: LibraryUpload, transport: UploadReader = originalUploadTransport) {
  const current = await transport.read(original.id);
  if (current.id !== original.id || current.projectId !== original.projectId || current.branchId !== original.branchId || current.size !== original.size || current.sha256 !== original.sha256 || current.kind !== original.kind || current.name !== original.name) throw new Error("原上传身份无法核对，操作已停止；不会新建上传。");
  return current;
}

/** One explicit cancellation. A lost write response is recovered only by GET. */
export async function cancelOriginalStorageUpload(original: LibraryUpload, transport: UploadCanceller = originalUploadTransport) {
  const before = await readOriginalStorageUpload(original, transport);
  if (!["uploading", "checking"].includes(before.state) || storageUploadExpired(before)) return before;
  let writeError: unknown;
  try { await transport.cancel(original.id); } catch (error) { writeError = error; }
  let after: LibraryUpload;
  try { after = await readOriginalStorageUpload(original, transport); }
  catch (error) {
    if (error instanceof Error && error.message.includes("原上传身份")) throw error;
    throw new Error("取消结果暂未确认，请刷新查看这项原上传；不会自动再次取消或新建上传。");
  }
  if (["uploading", "checking"].includes(after.state) && !storageUploadExpired(after)) {
    if (writeError instanceof Error && "status" in writeError && [401, 403].includes(Number(writeError.status))) throw writeError;
    throw new Error("原上传仍未确认取消，请保留原记录并刷新；不会自动重试取消。");
  }
  return after;
}
