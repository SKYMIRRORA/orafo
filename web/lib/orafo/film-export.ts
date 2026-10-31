import { speechCaptionId } from "./caption";
import { api, OrafoApiError, type Http } from "./http";
import type { components } from "./generated/api";
import { assertFilm600Plan, type Film600Coverage } from "./film-600-coverage";
import { recordDownloadHandoff } from "./transfers";

export type FilmExportShot = { id: string; duration: number; kind?: string; notes?: string };
export type FilmExportAdopted = { shotId: string; mimeType: string };
export type FilmExportNarration = { shotId: string; durationTick: number };
export type FilmExportCaption = { id: string; endTick: number };
export type FilmExportClip = { id?: string; entityId?: string | null; trackId?: string; startTick?: number; durationTick?: number };
export type FilmExportTrack = { id: string; kind?: string };
export type FilmExportProblem = { shotId: string; kind: "first-frame" | "speech" | "caption"; label: string };

const CUE_TIME = /^(?:\d{2}:){2}\d{2},\d{3} --> (?:\d{2}:){2}\d{2},\d{3}$/;

function tick(value: number) {
  return Number.isSafeInteger(value) && value >= 0 ? value : null;
}

function summedStart(shotId: string, shots: FilmExportShot[]) {
  let ticks = 0;
  for (const shot of shots) {
    if (shot.id === shotId) return tick(ticks);
    if (shot.kind === "poster") continue;
    const part = shot.duration * 1000;
    if (!Number.isFinite(shot.duration) || shot.duration <= 0 || tick(part) == null) return null;
    ticks += part;
    if (tick(ticks) == null) return null;
  }
  return null;
}

function pictureClip(shotId: string, clips: FilmExportClip[] | undefined, tracks: FilmExportTrack[] | undefined) {
  const picture = tracks ? new Set(tracks.filter((track) => track.kind === "video" || track.kind === "image").map((track) => track.id)) : null;
  const found = (clips ?? []).filter((clip) => {
    if (clip.entityId !== shotId) return false;
    if (picture && (!clip.trackId || !picture.has(clip.trackId))) return false;
    return tick(clip.startTick ?? -1) != null && tick(clip.durationTick ?? -1) != null && (clip.durationTick ?? 0) >= 1;
  });
  found.sort((left, right) => (left.startTick ?? 0) - (right.startTick ?? 0) || (left.id ?? "").localeCompare(right.id ?? ""));
  return found[0] ?? null;
}

function shotEnd(shot: FilmExportShot, shots: FilmExportShot[], clip: FilmExportClip | null) {
  if (clip && tick(clip.startTick ?? -1) != null && tick(clip.durationTick ?? -1) != null) {
    return tick((clip.startTick ?? 0) + (clip.durationTick ?? 0));
  }
  const start = summedStart(shot.id, shots);
  if (start == null) return null;
  const part = shot.duration * 1000;
  if (!Number.isFinite(shot.duration) || shot.duration <= 0 || tick(part) == null) return null;
  return tick(start + part);
}

function hasFrame(shotId: string, adopted: FilmExportAdopted[] | undefined) {
  return (adopted ?? []).some((item) => {
    const mime = item.mimeType.toLowerCase();
    return item.shotId === shotId && (mime.startsWith("image/") || mime.startsWith("video/"));
  });
}

function hasNarration(shotId: string, narration: FilmExportNarration[] | undefined) {
  return (narration ?? []).some((item) => item.shotId === shotId && Number.isSafeInteger(item.durationTick) && item.durationTick > 0);
}

export function filmExportProblems(input: {
  shots: FilmExportShot[];
  adopted?: FilmExportAdopted[];
  narration?: FilmExportNarration[];
  captions?: FilmExportCaption[];
  clips?: FilmExportClip[];
  tracks?: FilmExportTrack[];
}): FilmExportProblem[] {
  const problems: FilmExportProblem[] = [];
  for (const shot of input.shots) {
    if (shot.kind === "poster" || !shot.id) continue;
    if (!hasFrame(shot.id, input.adopted)) problems.push({ shotId: shot.id, kind: "first-frame", label: "缺首帧" });
    if ((shot.notes ?? "").trim() !== "" && !hasNarration(shot.id, input.narration)) problems.push({ shotId: shot.id, kind: "speech", label: "缺配音" });
    const captionId = speechCaptionId(shot.id);
    const end = shotEnd(shot, input.shots, pictureClip(shot.id, input.clips, input.tracks));
    const owned = captionId ? (input.captions ?? []).filter((caption) => caption.id === captionId) : [];
    if (end != null && owned.some((caption) => caption.endTick > end)) problems.push({ shotId: shot.id, kind: "caption", label: "字幕超出该镜范围" });
  }
  return problems;
}

export function filmCheckNotice(problems: readonly { shotId: string }[]) {
  return problems.length > 0 ? `${problems.length} 处需要补上` : "校验通过";
}

export function filmExportAction(problems: readonly { shotId: string }[]): { render: boolean; status?: string; format?: "mp4" | "srt" } {
  if (problems.length > 0) return { render: false };
  return { render: true, format: "mp4" };
}

export type FilmRenderSchema = 2 | 3 | 4 | 5;
type FilmRenderPlan = components["schemas"]["RenderPlan"] | components["schemas"]["RenderPlanV3"] | components["schemas"]["RenderPlanV4"] | components["schemas"]["RenderPlanV5"];
type FilmRenderPlanResponse = { scope: { userId: string; workspaceId: string }; checkedAt: string; plan: FilmRenderPlan };
export type FilmRenderRequest = { id: string; schemaVersion: FilmRenderSchema; branchId: string; expectedPlanDigest: string; mode: "final"; width: number; height: number };
// Persist this value before startFilmExport. A lost POST response is resolved by
// getFilmExportStatus with the same ID, never by constructing another export.
export type PreparedFilmExport = { projectId: string; actorId: string; workspaceId: string; checkedAt: string; request: FilmRenderRequest; plan: FilmRenderPlan; coverage?: Film600Coverage };
export type FilmExportReceipt = {
  id: string; status: "queued" | "running" | "succeeded" | "failed" | "cancelled";
  branchId: string; planDigest: string; snapshotRevision: number;
  error?: string; assetId?: string; url?: string;
  report?: { width: number; height: number; durationSeconds: number; renderPlan: { schemaVersion: number; planDigest: string }; output: { sha256: string; size: number; codec: string; container: string } } | null;
};
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
const SHA256 = /^[0-9a-f]{64}$/;
const receiptStates = new Set(["queued", "running", "succeeded", "failed", "cancelled"]);
function exportError(code: string, message: string): never { throw new OrafoApiError(422, { code, message }); }
function requireExportId(value: string) { if (!UUID.test(value)) exportError("invalid_argument", "成片导出需要固定UUID身份"); }

export type FilmExportFeatures = { kind?: string; graphic?: unknown; pictureMotion?: unknown; audioFades?: unknown; visual?: unknown };
export function filmRenderSchema(clips: readonly FilmExportFeatures[] = []): FilmRenderSchema {
  if (clips.some(clip => clip.kind === "graphic" || clip.graphic != null)) exportError("render_plan_unsupported", "当前成片入口不支持包装图层，请使用支持该图层的渲染入口");
  if (clips.some(clip => clip.pictureMotion != null)) return 5;
  if (clips.some(clip => clip.audioFades != null)) return 4;
  return clips.some(clip => clip.visual != null) ? 3 : 2;
}

export function verifyPreparedFilmExport(value: PreparedFilmExport) {
  const { request: r, plan: p } = value;
  if (!r || !p) exportError("render_plan_unsupported", "服务端没有返回完整成片计划");
  [value.projectId, value.actorId, value.workspaceId, r.id, r.branchId].forEach(requireExportId);
  if (![2, 3, 4, 5].includes(r.schemaVersion) || p.schemaVersion !== r.schemaVersion || p.compilerVersion !== `orafo-render-plan-v${r.schemaVersion}` ||
    p.executionProfile?.id !== `ffmpeg-timeline-v${r.schemaVersion}` || p.scope?.projectId !== value.projectId || p.scope?.branchId !== r.branchId || p.scope?.workspaceId !== value.workspaceId ||
    !SHA256.test(r.expectedPlanDigest) || p.planDigest !== r.expectedPlanDigest || p.output?.mode !== "final" || r.mode !== "final" || p.output.width !== r.width || p.output.height !== r.height ||
    p.output.container !== "mp4" || p.output.videoCodec !== "h264" || p.output.timebase !== 1000 || !Number.isSafeInteger(p.output.frameCount) || p.output.frameCount <= 0 ||
    !Number.isSafeInteger(p.output.outputDurationTick) || p.output.outputDurationTick <= 0 || !Number.isSafeInteger(p.output.programDurationTick) || p.output.programDurationTick <= 0 ||
    !Array.isArray(p.captions) || !Array.isArray(p.placeholders) || p.placeholders.length !== 0 || !Array.isArray(p.visuals)) exportError("render_plan_unsupported", "服务端成片计划的版本、来源或输出不匹配");
  assertFilm600Plan(value.coverage, p);
  // A valid duration alone does not prove picture coverage: short sources can
  // leave a hole even when a later clip makes the program end exactly at 30s.
  const ranges = p.visuals.map(v => [v.frameStart, v.frameEndExclusive]).sort((a, b) => a[0] - b[0]);
  let end = 0;
  for (const [start, until] of ranges) {
    if (!Number.isSafeInteger(start) || !Number.isSafeInteger(until) || start < 0 || until <= start || start > end) exportError("render_picture_gap", `成片画面在第${end}帧后有空缺，请修复对应片段`);
    end = Math.max(end, until);
  }
  if (end < p.output.frameCount) exportError("render_picture_gap", `成片画面在第${end}帧后有空缺，请修复对应片段`);
}

export async function prepareFilmExport(input: {
  projectId: string; branchId: string; exportId?: string; width?: number; height?: number;
  clips?: readonly FilmExportFeatures[];
  expectedDurationTick?: number;
  coverage?: Film600Coverage;
  revisions?: { projectRevision?: number; branchHeadRevision?: number; timelineRevision?: number };
}, http: Http = api): Promise<PreparedFilmExport> {
  [input.projectId, input.branchId].forEach(requireExportId);
  const id = input.exportId ?? crypto.randomUUID();
  requireExportId(id);
  const schemaVersion = filmRenderSchema(input.clips);
  const width = input.width ?? 1920, height = input.height ?? 1080;
  const query = new URLSearchParams({ branchId: input.branchId, mode: "final", width: String(width), height: String(height) });
  for (const [key, revision] of Object.entries(input.revisions ?? {})) {
    if (!Number.isSafeInteger(revision) || (revision ?? 0) < 1) exportError("invalid_argument", "导出修订无效");
    query.set(key, String(revision));
  }
  const versionPath = schemaVersion === 2 ? "" : `/v${schemaVersion}`;
  const response = await http.request<FilmRenderPlanResponse>("GET", `/projects/${input.projectId}/render-plan${versionPath}?${query}`);
  const prepared: PreparedFilmExport = {
    projectId: input.projectId, actorId: response.scope?.userId, workspaceId: response.scope?.workspaceId, checkedAt: response.checkedAt,
    request: { id, schemaVersion, branchId: input.branchId, expectedPlanDigest: response.plan?.planDigest, mode: "final", width, height }, plan: response.plan,
    ...(input.coverage ? { coverage: structuredClone(input.coverage) } : {}),
  };
  verifyPreparedFilmExport(prepared);
  if (input.expectedDurationTick != null && prepared.plan.output.programDurationTick !== input.expectedDurationTick) exportError("render_duration_mismatch", "时间线时长与本次交付计划不同，请先修复剪辑");
  return prepared;
}

function verifyReceipt(prepared: PreparedFilmExport, receipt: FilmExportReceipt): FilmExportReceipt {
  if (!receipt || receipt.id !== prepared.request.id || receipt.branchId !== prepared.request.branchId || receipt.planDigest !== prepared.request.expectedPlanDigest || !receiptStates.has(receipt.status)) exportError("render_receipt_mismatch", "导出回执与原请求不一致，请保留原导出身份核对");
  if (receipt.status === "succeeded") {
    const report = receipt.report;
    if (!receipt.assetId || !UUID.test(receipt.assetId) || receipt.url !== `/api/v1/assets/${receipt.assetId}/file` || !report ||
      report.renderPlan?.planDigest !== prepared.plan.planDigest || report.renderPlan.schemaVersion !== prepared.request.schemaVersion ||
      report.width !== prepared.request.width || report.height !== prepared.request.height || !Number.isFinite(report.durationSeconds) || Math.abs(report.durationSeconds * 1000 - prepared.plan.output.outputDurationTick) > 40 ||
      !SHA256.test(report.output?.sha256 ?? "") || !Number.isSafeInteger(report.output?.size) || report.output.size <= 0 || report.output.container !== "mp4" || report.output.codec !== "h264/aac") exportError("render_receipt_mismatch", "成片回执缺少与原计划一致的文件依据");
  }
  return receipt;
}

export async function startFilmExport(prepared: PreparedFilmExport, http: Http = api): Promise<FilmExportReceipt> {
  verifyPreparedFilmExport(prepared);
  const receipt = await http.request<FilmExportReceipt>("POST", `/projects/${prepared.projectId}/render`, prepared.request);
  // The acceptance response is an identity receipt, not a completed file. Read
  // the original status even if the server reports an already finished replay.
  verifyReceipt(prepared, { ...receipt, status: receipt.status === "succeeded" ? "running" : receipt.status });
  return getFilmExportStatus(prepared, http);
}

export async function getFilmExportStatus(prepared: PreparedFilmExport, http: Http = api): Promise<FilmExportReceipt> {
  verifyPreparedFilmExport(prepared);
  return verifyReceipt(prepared, await http.request<FilmExportReceipt>("GET", `/projects/${prepared.projectId}/render/${prepared.request.id}`));
}

export async function cancelFilmExport(prepared: PreparedFilmExport, http: Http = api): Promise<FilmExportReceipt> {
  verifyPreparedFilmExport(prepared);
  const route = prepared.request.schemaVersion === 5 ? "render" : "render-legacy";
  const receipt = await http.request<FilmExportReceipt>("POST", `/projects/${prepared.projectId}/${route}/${prepared.request.id}/cancel`, {
    actorId: prepared.actorId, workspaceId: prepared.workspaceId, branchId: prepared.request.branchId, expectedPlanDigest: prepared.request.expectedPlanDigest,
    ...(prepared.request.schemaVersion === 5 ? {} : { schemaVersion: prepared.request.schemaVersion }),
  });
  verifyReceipt(prepared, { ...receipt, status: receipt.status === "succeeded" ? "running" : receipt.status });
  return getFilmExportStatus(prepared, http);
}

export async function readFilmExportFile(prepared: PreparedFilmExport, http: Http = api): Promise<Blob> {
  const receipt = await getFilmExportStatus(prepared, http);
  if (receipt.status !== "succeeded" || !receipt.url || !receipt.report) exportError("render_not_ready", "成片尚未完成，请继续核对原导出");
  const blob = await http.requestBlob("GET", receipt.url.slice("/api/v1".length));
  if (blob.size !== receipt.report.output.size) exportError("render_file_mismatch", "下载字节数与成片回执不一致");
  const bytes = new Uint8Array(await crypto.subtle.digest("SHA-256", await blob.arrayBuffer()));
  const digest = Array.from(bytes, byte => byte.toString(16).padStart(2, "0")).join("");
  if (digest !== receipt.report.output.sha256) exportError("render_file_mismatch", "下载文件与成片回执摘要不一致");
  return blob;
}

export async function downloadFilmExport(prepared: PreparedFilmExport, filename = "成片.mp4", http: Http = api, isCurrent: () => boolean = () => true) {
  const blob = await readFilmExportFile(prepared, http);
  if (!isCurrent()) throw new Error("页面已切换，未下载旧工程成片。");
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url; link.download = filename; link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
  recordDownloadHandoff({ workspaceId: prepared.workspaceId, userId: prepared.actorId }, { projectId: prepared.projectId, name: filename, size: blob.size, source: "film" });
  return true;
}

export async function readFixedFilmSubtitles(prepared: PreparedFilmExport, http: Http = api): Promise<Blob> {
  const receipt = await getFilmExportStatus(prepared, http);
  if (receipt.status !== "succeeded") exportError("render_not_ready", "成片尚未完成，请继续核对原导出");
  const query = new URLSearchParams({ branchId: prepared.request.branchId, expectedPlanDigest: prepared.request.expectedPlanDigest });
  const blob = await http.requestBlob("GET", `/projects/${prepared.projectId}/render/${prepared.request.id}/subtitles?${query}`);
  if (srtCueCount(await blob.text()) !== prepared.plan.captions.length) exportError("render_subtitles_mismatch", "本版字幕句数与固定成片不一致，未交付");
  return blob;
}

export async function downloadFixedFilmSubtitles(prepared: PreparedFilmExport, filename = "本版字幕.srt", http: Http = api, isCurrent: () => boolean = () => true) {
  const blob = await readFixedFilmSubtitles(prepared, http);
  if (!isCurrent()) throw new Error("页面已切换，未下载旧工程字幕。");
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url; link.download = filename; link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
  recordDownloadHandoff({ workspaceId: prepared.workspaceId, userId: prepared.actorId }, { projectId: prepared.projectId, name: filename, size: blob.size, source: "subtitle" });
  return true;
}

export function filmSubtitleExportRequest(projectId: string, branchId: string) {
  return { method: "POST" as const, path: `/projects/${encodeURIComponent(projectId)}/exports`, body: { format: "srt" as const, branchId } };
}

export function srtCueCount(body: string) {
  if (body === "") return 0;
  return body.split(/\r?\n/).filter((line) => CUE_TIME.test(line)).length;
}

export async function downloadFilmSubtitles(input: { projectId: string; branchId: string; captionCount: number; workspaceId: string; userId: string }, isCurrent: () => boolean = () => true, http: Http = api) {
  if (!isCurrent()) return false;
  const request = filmSubtitleExportRequest(input.projectId, input.branchId);
  const created = await http.request<{ url?: string }>(request.method, request.path, request.body);
  if (!isCurrent()) return false;
  const url = created.url ?? "";
  const marker = `/api/v1/projects/${input.projectId}/export?`;
  if (!url.startsWith(marker)) return false;
  if (new URLSearchParams(url.slice(url.indexOf("?") + 1)).get("format") !== "srt") return false;
  const blob = await http.requestBlob("GET", url.slice("/api/v1".length));
  const text = await blob.text();
  if (!isCurrent()) return false;
  if (srtCueCount(text) !== input.captionCount) return false;
  const delivery = new Blob([text], { type: "text/plain;charset=utf-8" });
  const objectUrl = URL.createObjectURL(delivery);
  const link = document.createElement("a");
  link.href = objectUrl;
  link.download = "字幕.srt";
  link.click();
  setTimeout(() => URL.revokeObjectURL(objectUrl), 1000);
  // A21-N03 residual: already-wired current-SRT handoff must journal byte-backed transfer (sibling Fixed path already did).
  recordDownloadHandoff({ workspaceId: input.workspaceId, userId: input.userId }, { projectId: input.projectId, name: "字幕.srt", size: delivery.size, source: "subtitle" });
  return true;
}
