import { z } from "zod";
import { api, OrafoApiError, type Http } from "./http";
import { CreativeToolNotSubmittedError, CreativeToolOutcomeUnknownError } from "./creative-tools";

const id = z.string().uuid();
const hash = z.string().regex(/^[a-f0-9]{64}$/);
const source = z.object({ actorId: id, workspaceId: id, projectId: id, branchId: id, entityId: id, entityRevision: z.number().int().positive().max(Number.MAX_SAFE_INTEGER), takeId: id, takeRevision: z.number().int().positive().max(Number.MAX_SAFE_INTEGER), assetId: id, sha256: hash, size: z.number().int().positive().max(100 * 1024 * 1024), mimeType: z.string() });
const videoSource = source.extend({ mimeType: z.enum(["video/mp4", "video/webm", "video/quicktime"]) });
const audioSource = source.extend({ mimeType: z.enum(["audio/wav", "audio/x-wav", "audio/mpeg", "audio/mp4", "audio/aac", "audio/ogg"]) });
const facts = z.object({ width: z.number().int().positive(), height: z.number().int().positive(), frames: z.number().int().positive(), fpsNumerator: z.number().int().positive(), fpsDenominator: z.number().int().positive(), durationMs: z.number().int().positive(), audioStreams: z.number().int().nonnegative() });
const preparation = z.object({ operationId: id, branchId: id, videoAssetId: id, audioAssetId: id }).strict().refine(v => v.videoAssetId !== v.audioAssetId, "画面与声音必须分别选择真实原件");
const receipt = z.object({ id, projectId: id, branchId: id, actorId: id, workspaceId: id, state: z.enum(["prepared", "running", "unknown", "succeeded", "failed", "cancelled"]), digest: hash, video: videoSource, audio: audioSource, videoFacts: facts, audioFacts: z.object({ durationMs: z.number().int().positive().max(10000), sampleRate: z.number().int().min(8000).max(192000), channels: z.number().int().min(1).max(2) }), engine: z.string().min(1), profileDigest: hash, createdAt: z.string().datetime(), updatedAt: z.string().datetime(), error: z.string().optional(), output: z.object({ assetId: id, takeId: id, sha256: hash, size: z.number().int().positive().max(100 * 1024 * 1024), url: z.string(), facts }).optional() });
export type UgcLipsyncSource = z.infer<typeof source>;
export type UgcLipsyncPrepareInput = z.infer<typeof preparation>;
export type UgcLipsyncOperation = z.infer<typeof receipt>;
export type UgcLipsyncCapabilities = { available: boolean; reason: string; engine: string; limits: Record<string, number>; execution: "local-media-operation" };
type Transport = Pick<Http, "request">;
export function validateUgcLipsyncPreparation(value: unknown): UgcLipsyncPrepareInput { return preparation.parse(value); }

function path(projectId: string, operationId: string) { return `/projects/${id.parse(projectId)}/ugc-lipsync/${id.parse(operationId)}`; }
export function matchUgcLipsyncReceipt(value: unknown, projectId: string, branchId: string, operationId: string, pending?: UgcLipsyncPrepareInput, expectedDigest?: string): UgcLipsyncOperation {
  const parsed = receipt.safeParse(value);
  if (!parsed.success) throw new CreativeToolOutcomeUnknownError(operationId);
  const op = parsed.data;
  if (op.id !== operationId || op.projectId !== projectId || op.branchId !== branchId || [op.video, op.audio].some(s => s.actorId !== op.actorId || s.workspaceId !== op.workspaceId || s.projectId !== projectId || s.branchId !== branchId) || pending && (op.video.assetId !== pending.videoAssetId || op.audio.assetId !== pending.audioAssetId) || expectedDigest && op.digest !== expectedDigest || op.state === "succeeded" && !op.output || op.output && op.output.url !== `/api/v1/assets/${op.output.assetId}/file`) throw new CreativeToolOutcomeUnknownError(operationId);
  const f = op.videoFacts;
  if (op.video.assetId === op.audio.assetId || f.width * f.height > 921600 || f.frames < 2 || f.frames > 300 || f.fpsDenominator !== 1 || f.fpsNumerator > 30 || f.durationMs < 100 || f.durationMs > 10000 || f.audioStreams > 1 || Math.abs(f.durationMs - op.audioFacts.durationMs) > 100) throw new CreativeToolOutcomeUnknownError(operationId);
  if (op.output) {
    const out = op.output.facts;
    if (op.state !== "succeeded" || out.width !== f.width || out.height !== f.height || out.frames !== f.frames || out.fpsNumerator * f.fpsDenominator !== f.fpsNumerator * out.fpsDenominator || out.durationMs !== f.durationMs || out.audioStreams !== 1) throw new CreativeToolOutcomeUnknownError(operationId);
  }
  return op;
}
export async function getUgcLipsyncCapabilities(transport: Transport = api): Promise<UgcLipsyncCapabilities> {
  return z.object({ available: z.boolean(), reason: z.string(), engine: z.string(), limits: z.record(z.string(), z.number()), execution: z.literal("local-media-operation") }).parse(await transport.request("GET", "/ugc-lipsync/capabilities"));
}
export async function getUgcLipsync(projectId: string, branchId: string, operationId: string, transport: Transport = api): Promise<UgcLipsyncOperation> {
  return matchUgcLipsyncReceipt(await transport.request("GET", `${path(projectId, operationId)}?${new URLSearchParams({ branchId: id.parse(branchId) })}`), projectId, branchId, operationId);
}
export async function prepareUgcLipsync(projectId: string, input: UgcLipsyncPrepareInput, transport: Transport = api): Promise<UgcLipsyncOperation> {
  const pending = preparation.parse(input);
  id.parse(projectId);
  try { return matchUgcLipsyncReceipt(await transport.request("POST", `/projects/${projectId}/ugc-lipsync/prepare`, pending), projectId, pending.branchId, pending.operationId, pending); }
  catch (error) {
    try { return matchUgcLipsyncReceipt(await getUgcLipsync(projectId, pending.branchId, pending.operationId, transport), projectId, pending.branchId, pending.operationId, pending); }
    catch (readError) {
      if (error instanceof OrafoApiError && error.status >= 400 && error.status < 500 && ![408, 429].includes(error.status) && readError instanceof OrafoApiError && readError.status === 404) throw new CreativeToolNotSubmittedError(pending.operationId, "prepare", error);
      throw new CreativeToolOutcomeUnknownError(pending.operationId);
    }
  }
}
export async function executeUgcLipsync(projectId: string, branchId: string, operationId: string, expectedDigest: string, transport: Transport = api): Promise<UgcLipsyncOperation> {
  id.parse(branchId); hash.parse(expectedDigest);
  try { return matchUgcLipsyncReceipt(await transport.request("POST", `${path(projectId, operationId)}/execute`, { branchId, expectedDigest }), projectId, branchId, operationId, undefined, expectedDigest); }
  catch (error) {
    // A known server refusal permits the same prepared operation to be reviewed;
    // uncertainty only reads the original identity and never repeats the POST.
    if (error instanceof OrafoApiError && error.status >= 400 && error.status < 500 && ![408, 429].includes(error.status)) throw error;
    try { return matchUgcLipsyncReceipt(await getUgcLipsync(projectId, branchId, operationId, transport), projectId, branchId, operationId, undefined, expectedDigest); }
    catch { throw new CreativeToolOutcomeUnknownError(operationId); }
  }
}
export async function cancelUgcLipsync(projectId: string, branchId: string, operationId: string, transport: Transport = api): Promise<UgcLipsyncOperation> {
  id.parse(branchId);
  try { return matchUgcLipsyncReceipt(await transport.request("POST", `${path(projectId, operationId)}/cancel`, { branchId }), projectId, branchId, operationId); }
  catch { return getUgcLipsync(projectId, branchId, operationId, transport); }
}
