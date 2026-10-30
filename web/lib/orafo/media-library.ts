import { api, OrafoApiError, type Http } from "./http";
import { assetUrl, snapshotToProject, TAG } from "./mapping";
import { getSnapshot, sendCommand } from "./projects";
import type { AssetRow, Session, Snapshot, TakeRow } from "./types";

export type LibraryMedia = "text" | "image" | "audio" | "video";
export type LibraryAssetRow = AssetRow & { sha256?: string; size?: number; createdAt?: string; metadata?: Record<string, unknown> };
/** Reads the owning aggregate from an actual server Asset row, never Take provenance. */
export function libraryAssetSourceProject(snapshot: Pick<Snapshot, "assets"> | null, assetId?: string): string | undefined {
  const value = (snapshot?.assets.find(asset => asset.id === assetId) as (AssetRow & { projectId?: unknown }) | undefined)?.projectId;
  return typeof value === "string" && /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(value) ? value : undefined;
}
export type LibrarySnapshot = Omit<Snapshot, "assets"> & { assets: LibraryAssetRow[]; assetMetadata?: { assetId?: string; displayName?: string; purpose?: string; tags?: string[] }[] };
export type LibraryUpload = {
  id: string; projectId: string; branchId: string; entityId?: string; name: string; kind: LibraryMedia; mimeType: string;
  size: number; sha256: string; chunkSize: number; state: "uploading" | "checking" | "completed" | "failed" | "cancelled" | "expired";
  receivedBytes: number; parts: { part: number; size: number; sha256: string }[];
  result?: { asset: LibraryAssetRow; take: TakeRow }; errorCode?: string; errorMessage?: string;
};
export type LibraryUploadListing = { items: LibraryUpload[]; quota: { limits: Record<string, number>; usedBytes: number; reservedBytes: number; limitBytes: number } };

export function formatLibraryBytes(value?: number) {
  if (value === undefined || !Number.isFinite(value) || value < 0) return "大小未记录";
  if (value < 1024) return `${Math.round(value)} B`;
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KB`;
  if (value < 1024 * 1024 * 1024) return `${(value / 1024 / 1024).toFixed(1)} MB`;
  return `${(value / 1024 / 1024 / 1024).toFixed(1)} GB`;
}

const quotaMediaNames: Record<string, string> = { image: "图片", audio: "音频", video: "视频", text: "文字" };

/** Surfaces the upload listing quota the API already returns. */
export function formatLibraryUploadQuota(quota: LibraryUploadListing["quota"] | null | undefined) {
  if (!quota) return null;
  const kinds = (["image", "audio", "video", "text"] as const)
    .filter(kind => Number.isFinite(quota.limits?.[kind]))
    .map(kind => `${quotaMediaNames[kind]} ${formatLibraryBytes(quota.limits[kind])}`);
  if (!kinds.length && !Number.isFinite(quota.usedBytes) && !Number.isFinite(quota.limitBytes)) return null;
  const limits = kinds.length ? `单文件上限：${kinds.join(" / ")}` : "单文件上限未记录";
  return `${limits}。已用 ${formatLibraryBytes(quota.usedBytes)}，空间上限 ${formatLibraryBytes(quota.limitBytes)}。`;
}

export type LibraryUploadProgress = { phase: "hashing" | "uploading" | "checking"; bytes: number; total: number; session?: LibraryUpload };
export type LibraryUsage = {
  items: { key: string; kind: string; category: string; status: string; project: { id: string; name: string }; entity?: { id: string; title: string }; take?: { id: string; selected: boolean }; clip?: { trackName: string; startTick: number; durationTick: number; timebase: number } }[];
  counts: { complete: boolean; items: number; locations: number; dependencies: number }; coverage: { complete: boolean }; nextCursor?: string;
};
type Transport = Pick<Http, "request">;
const CHUNK_BYTES = 8 * 1024 * 1024;
const HASH_K = new Uint32Array([0x428a2f98,0x71374491,0xb5c0fbcf,0xe9b5dba5,0x3956c25b,0x59f111f1,0x923f82a4,0xab1c5ed5,0xd807aa98,0x12835b01,0x243185be,0x550c7dc3,0x72be5d74,0x80deb1fe,0x9bdc06a7,0xc19bf174,0xe49b69c1,0xefbe4786,0x0fc19dc6,0x240ca1cc,0x2de92c6f,0x4a7484aa,0x5cb0a9dc,0x76f988da,0x983e5152,0xa831c66d,0xb00327c8,0xbf597fc7,0xc6e00bf3,0xd5a79147,0x06ca6351,0x14292967,0x27b70a85,0x2e1b2138,0x4d2c6dfc,0x53380d13,0x650a7354,0x766a0abb,0x81c2c92e,0x92722c85,0xa2bfe8a1,0xa81a664b,0xc24b8b70,0xc76c51a3,0xd192e819,0xd6990624,0xf40e3585,0x106aa070,0x19a4c116,0x1e376c08,0x2748774c,0x34b0bcb5,0x391c0cb3,0x4ed8aa4a,0x5b9cca4f,0x682e6ff3,0x748f82ee,0x78a5636f,0x84c87814,0x8cc70208,0x90befffa,0xa4506ceb,0xbef9a3f7,0xc67178f2]);
const rotate = (n: number, bits: number) => (n >>> bits) | (n << (32 - bits));

// Streaming SHA-256 keeps large source videos out of one giant ArrayBuffer.
class FileHash {
  private state = new Uint32Array([0x6a09e667,0xbb67ae85,0x3c6ef372,0xa54ff53a,0x510e527f,0x9b05688c,0x1f83d9ab,0x5be0cd19]);
  private buffer = new Uint8Array(64);
  private used = 0;
  private bytes = 0;
  private words = new Uint32Array(64);
  update(data: Uint8Array) {
    this.bytes += data.length;
    let offset = 0;
    while (offset < data.length) {
      const count = Math.min(64 - this.used, data.length - offset);
      this.buffer.set(data.subarray(offset, offset + count), this.used);
      this.used += count; offset += count;
      if (this.used === 64) { this.block(this.buffer); this.used = 0; }
    }
  }
  private block(data: Uint8Array) {
    const w = this.words;
    const view = new DataView(data.buffer, data.byteOffset, data.byteLength);
    for (let i = 0; i < 16; i++) w[i] = view.getUint32(i * 4);
    for (let i = 16; i < 64; i++) {
      const a = w[i - 15], b = w[i - 2];
      w[i] = (w[i - 16] + (rotate(a,7) ^ rotate(a,18) ^ (a >>> 3)) + w[i - 7] + (rotate(b,17) ^ rotate(b,19) ^ (b >>> 10))) >>> 0;
    }
    let [a,b,c,d,e,f,g,h] = this.state;
    for (let i = 0; i < 64; i++) {
      const t1 = (h + (rotate(e,6) ^ rotate(e,11) ^ rotate(e,25)) + ((e & f) ^ (~e & g)) + HASH_K[i] + w[i]) >>> 0;
      const t2 = ((rotate(a,2) ^ rotate(a,13) ^ rotate(a,22)) + ((a & b) ^ (a & c) ^ (b & c))) >>> 0;
      h=g; g=f; f=e; e=(d+t1)>>>0; d=c; c=b; b=a; a=(t1+t2)>>>0;
    }
    for (const [i, value] of [a,b,c,d,e,f,g,h].entries()) this.state[i] = (this.state[i] + value) >>> 0;
  }
  digest() {
    const bits = this.bytes * 8;
    const padding = new Uint8Array(this.used < 56 ? 64 - this.used : 128 - this.used);
    padding[0] = 0x80;
    const view = new DataView(padding.buffer);
    view.setUint32(padding.length - 8, Math.floor(bits / 0x100000000));
    view.setUint32(padding.length - 4, bits >>> 0);
    this.update(padding);
    return Array.from(this.state, (part) => part.toString(16).padStart(8, "0")).join("");
  }
}

function checkAbort(signal?: AbortSignal) { if (signal?.aborted) throw new DOMException("已暂停，确认过的分片会保留", "AbortError"); }
export async function hashMediaFile(file: Blob, signal?: AbortSignal, progress?: (bytes: number) => void): Promise<string> {
  const hash = new FileHash();
  for (let offset = 0; offset < file.size; offset += CHUNK_BYTES) {
    checkAbort(signal);
    const end = Math.min(file.size, offset + CHUNK_BYTES);
    hash.update(new Uint8Array(await file.slice(offset, end).arrayBuffer()));
    progress?.(end);
    await new Promise<void>((resolve) => setTimeout(resolve, 0));
  }
  checkAbort(signal);
  return hash.digest();
}

export function libraryMedia(mime: string): LibraryMedia | null {
  if (mime.startsWith("image/")) return "image";
  if (mime.startsWith("audio/")) return "audio";
  if (mime.startsWith("video/")) return "video";
  if (mime.startsWith("text/")) return "text";
  return null;
}
export function uploadMediaType(file: Pick<File, "name" | "type">): { kind: LibraryMedia; mimeType: string } | null {
  if (file.type === "image/svg+xml") return null;
  const direct = libraryMedia(file.type);
  if (direct && file.type !== "image/svg+xml") return { kind: direct, mimeType: file.type };
  const extension = file.name.split(".").at(-1)?.toLowerCase();
  const known: Record<string, string> = { png:"image/png", jpg:"image/jpeg", jpeg:"image/jpeg", gif:"image/gif", mp3:"audio/mpeg", wav:"audio/wav", m4a:"audio/mp4", aac:"audio/aac", ogg:"audio/ogg", flac:"audio/flac", mp4:"video/mp4", mov:"video/quicktime", webm:"video/webm", txt:"text/plain", md:"text/plain" };
  const mimeType = known[extension ?? ""];
  const kind = mimeType ? libraryMedia(mimeType) : null;
  return kind ? { kind, mimeType } : null;
}
export async function loadLibrarySnapshot(projectId: string): Promise<LibrarySnapshot> { return getSnapshot(projectId) as Promise<LibrarySnapshot>; }
export function listLibraryUploads(projectId: string, branchId: string, transport: Transport = api) {
  return transport.request<LibraryUploadListing>("GET", `/uploads?${new URLSearchParams({ projectId, branchId })}`);
}
export function cancelLibraryUpload(id: string, transport: Transport = api) { return transport.request<LibraryUpload>("POST", `/uploads/${encodeURIComponent(id)}/cancel`); }
export function readLibraryUpload(id: string, transport: Transport = api) { return transport.request<LibraryUpload>("GET", `/uploads/${encodeURIComponent(id)}`); }
export async function finishLibraryUpload(id: string, transport: Transport = api) {
  try { return await transport.request<LibraryUpload>("POST", `/uploads/${encodeURIComponent(id)}/complete`); }
  catch (error) {
    const recovered = await readLibraryUpload(id, transport).catch(() => null);
    if (recovered?.state === "completed") return recovered;
    throw error;
  }
}

export async function uploadLibraryFile(input: {
  file: File; projectId: string; branchId: string; session: Session; entityId?: string; resume?: LibraryUpload; signal?: AbortSignal;
  onProgress?: (progress: LibraryUploadProgress) => void; transport?: Transport;
}): Promise<LibraryUpload> {
  const { file, projectId, branchId, signal, onProgress } = input;
  const transport = input.transport ?? api;
  const media = uploadMediaType(file);
  if (!media || file.size === 0) throw new Error("请选择非空的图片、音频、视频或纯文字文件");
  const listing = await listLibraryUploads(projectId, branchId, transport);
  const maximum = listing.quota?.limits?.[media.kind];
  if (!Number.isSafeInteger(maximum) || maximum < 1) throw new Error("上传大小限制暂时无法读取，请刷新后重试");
  if (file.size > maximum) throw new Error(`这个文件超过${media.kind === "video" ? "视频" : media.kind === "audio" ? "音频" : media.kind === "image" ? "图片" : "文字"}上传上限（${Math.floor(maximum / 1024 / 1024)} MB）`);
  const sha256 = await hashMediaFile(file, signal, (bytes) => onProgress?.({ phase: "hashing", bytes, total: file.size }));
  let current: LibraryUpload;
  if (input.resume) {
    current = await readLibraryUpload(input.resume.id, transport);
    if (current.projectId !== projectId || current.branchId !== branchId || input.entityId !== undefined && current.entityId !== input.entityId || current.sha256 !== sha256 || current.size !== file.size || current.name !== file.name || current.kind !== media.kind) throw new Error("文件与这项上传的原件不一致，请重新选择同一个文件");
  } else {
    const id = crypto.randomUUID();
    let entityId = input.entityId;
    // Plain imported text is a reference document, not a replacement story script.
    if (media.kind === "text" && !entityId) {
      const snapshot = await loadLibrarySnapshot(projectId);
      checkAbort(signal);
      if (snapshot.project.branchId !== branchId) throw new Error("当前方案已变化，请刷新后重新上传");
      entityId = crypto.randomUUID();
      const right = Math.max(0, ...snapshot.boardItems.filter((item) => Number.isFinite(item.x) && Math.abs(item.x) < 10000).map((item) => item.x + (item.width || 280)));
      await sendCommand(input.session, snapshotToProject(snapshot).index, { type: "entity.create", payload: { id: entityId, type: "reference", title: file.name, properties: { tags: [TAG.reference] }, x: right + 80, y: 120 }, entityIds: [entityId], expected: {}, refetchAfter: true });
    }
    // A dispatched reference command keeps its original result. Pausing only
    // prevents the next write; it never rolls that command back or replays it.
    checkAbort(signal);
    const body = { id, projectId, branchId, ...(entityId ? { entityId } : {}), name: file.name, ...media, size: file.size, sha256 };
    try { current = await transport.request<LibraryUpload>("POST", "/uploads", body); }
    catch (error) {
      const recovered = await readLibraryUpload(id, transport).catch(() => null);
      if (!recovered) throw error;
      current = recovered;
    }
  }
  checkAbort(signal);
  if (current.state === "completed") {
    if (!current.result?.asset?.id || !current.result.take?.id) throw new Error("上传完成记录无法核对，请刷新原件列表");
    return current;
  }
  if (current.state !== "uploading" && current.state !== "checking") throw new Error("这项上传已取消、过期或校验失败，请重新上传");
  const chunkSize = current.chunkSize;
  if (!Number.isSafeInteger(chunkSize) || chunkSize < 1 || chunkSize > CHUNK_BYTES) throw new Error("上传分片大小无法核对，请刷新上传状态");
  onProgress?.({ phase: "uploading", bytes: current.receivedBytes, total: file.size, session: current });
  if (current.state === "uploading") for (let part = 0, offset = 0; offset < file.size; part++, offset += chunkSize) {
    checkAbort(signal);
    const chunk = file.slice(offset, Math.min(file.size, offset + chunkSize));
    const sum = await hashMediaFile(chunk, signal);
    const accepted = (current.parts ?? []).find((entry) => entry.part === part);
    if (accepted) {
      if (accepted.sha256 !== sum || accepted.size !== chunk.size) throw new Error("已确认的分片与本地原件不一致，上传已停止");
      continue;
    }
    try { current = await transport.request<LibraryUpload>("PUT", `/uploads/${encodeURIComponent(current.id)}/parts/${part}?sha256=${sum}`, chunk, { "Content-Type": "application/octet-stream" }); }
    catch (error) {
      const recovered = await readLibraryUpload(current.id, transport).catch(() => null);
      const confirmed = recovered?.parts?.find((entry) => entry.part === part && entry.sha256 === sum && entry.size === chunk.size);
      if (!recovered || !confirmed) throw error;
      current = recovered;
    }
    onProgress?.({ phase: "uploading", bytes: current.receivedBytes, total: file.size, session: current });
  }
  checkAbort(signal);
  onProgress?.({ phase: "checking", bytes: file.size, total: file.size, session: current });
  checkAbort(signal);
  current = await finishLibraryUpload(current.id, transport);
  if (current.state !== "completed" || !current.result?.asset?.id || !current.result.take?.id) throw new Error("素材仍在校验，请刷新上传状态后继续");
  return current;
}

export async function readLibraryText(assetId: string) {
  const blob = await api.requestBlob("GET", `/assets/${encodeURIComponent(assetId)}/file`);
  const preview = await blob.slice(0, 256_000).text();
  return { text: preview, truncated: blob.size > 256_000 };
}
export function loadLibraryUsage(assetId: string) { return api.request<LibraryUsage>("GET", `/assets/${encodeURIComponent(assetId)}/usage-impact?scope=workspace&limit=100`); }
export type LibraryPurpose = "general" | "voice" | "prop" | "blocking";
export async function setLibraryPurpose(session: Session, projectId: string, entityId: string, purpose: LibraryPurpose) {
  const snapshot = await loadLibrarySnapshot(projectId);
  const entity = snapshot.entities.find((row) => row.id === entityId);
  if (!entity) throw new Error("素材所属对象已变化，请刷新后重试");
  const tags = Array.isArray(entity.properties?.tags) ? entity.properties.tags.filter((tag): tag is string => typeof tag === "string") : [];
  const next = tags.filter((tag) => !["voice", "prop", "blocking"].includes(tag));
  if (purpose !== "general") next.push(purpose);
  await sendCommand(session, snapshotToProject(snapshot).index, { type: "entity.update", payload: { id: entityId, properties: { ...(entity.properties ?? {}), tags: next } }, entityIds: [entityId], expected: { [entityId]: entity.revision }, refetchAfter: true });
}
export function libraryFileUrl(assetId: string) { return assetUrl(assetId); }
export function libraryError(error: unknown) {
  if (error instanceof OrafoApiError) {
    const messages: Record<string, string> = { network: "上传连接中断，已确认的分片仍会保留。可以重新选择原文件继续。", media_probe_failed: "文件已传输，但音视频探测失败；请检查原件和本机 FFmpeg。", storage_quota_exceeded: "工作室可用空间不足，请减少待上传文件。", unsupported_format: "文件实际格式无法识别，未登记为可用素材。", checksum_mismatch: "文件校验不符，未登记为可用素材。", upload_not_writable: "这项上传已停止接收内容，请刷新状态。" };
    return messages[error.code] ?? "素材操作没有完成，请刷新状态后重试。";
  }
  return error instanceof Error ? error.message : "素材操作没有完成，请重试。";
}
