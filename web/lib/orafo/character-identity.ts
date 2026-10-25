import { z } from "zod";
import { api, OrafoApiError } from "./http";
import { CreativeToolNotSubmittedError, type CreativeToolReceipt } from "./creative-tools";
import { confirmCreativeToolImage, createCreativeToolImagePending, quoteCreativeToolImage, readCreativeToolImage, type CreativeToolImageQuote, type CreativeToolImagePending } from "./creative-tool-generation";
import { getCapabilities, type Capability, type RunRow } from "./runtime";

const uuid = z.string().uuid();
const invariants = z.object({ face: z.string().trim().min(1).max(1000), hair: z.string().trim().min(1).max(1000), body: z.string().trim().min(1).max(1000), marks: z.string().trim().min(1).max(1000) }).strict();
const source = z.object({ projectId: uuid, branchId: uuid, entityId: uuid, takeId: uuid, assetId: uuid, sha256: z.string().regex(/^[a-f0-9]{64}$/), mime: z.enum(["image/png", "image/jpeg"]), size: z.number().int().positive().max(10_000_000), width: z.number().int().positive(), height: z.number().int().positive() });
const version = z.object({ id: uuid, identityId: uuid, number: z.number().int().positive(), name: z.string().min(1).max(100), invariants, source, reviewNote: z.string().min(1).max(1000), createdAt: z.string().datetime({ offset: true }) });
const identity = z.object({ id: uuid, name: z.string().min(1), revision: z.number().int().positive(), latestVersionId: uuid, versions: z.array(version).min(1) });
const save = z.object({ requestId: uuid, identityId: uuid, expectedRevision: z.number().int().nonnegative(), name: z.string().trim().min(1).max(100), sourceProjectId: uuid, sourceBranchId: uuid, sourceEntityId: uuid, sourceTakeId: uuid, invariants, reviewConfirmed: z.literal(true), reviewNote: z.string().trim().min(1).max(1000) }).strict();
const bind = z.object({ requestId: uuid, versionId: uuid, projectId: uuid, branchId: uuid, targetEntityId: uuid, expectedBindingId: uuid.optional() }).strict();
const binding = z.object({ id: uuid, identityId: uuid, versionId: uuid, projectId: uuid, branchId: uuid, targetEntityId: uuid, number: z.number().int().positive(), referenceAssetId: uuid, referenceTakeId: uuid, reuseRequestId: uuid.optional(), registeredBytes: z.number().int().nonnegative(), generationPrefix: z.string().min(1), version, createdAt: z.string().datetime({ offset: true }) }).superRefine((value, ctx) => {
  if (value.versionId !== value.version.id || value.identityId !== value.version.identityId) ctx.addIssue({ code: z.ZodIssueCode.custom, message: "人物绑定与固定版本不一致" });
});
export type CharacterIdentityInvariants = z.infer<typeof invariants>;
export type CharacterIdentitySource = z.infer<typeof source>;
export type CharacterIdentityVersion = z.infer<typeof version>;
export type CharacterIdentity = z.infer<typeof identity>;
export type CharacterIdentitySaveRequest = z.infer<typeof save>;
export type CharacterIdentityBindingRequest = z.infer<typeof bind>;
export type CharacterIdentityBinding = z.infer<typeof binding>;
type Transport = Pick<typeof api, "request">;
export function validateCharacterIdentitySave(value: unknown): CharacterIdentitySaveRequest { return save.parse(value); }
export function validateCharacterIdentityBindingRequest(value: unknown): CharacterIdentityBindingRequest { return bind.parse(value); }
export class CharacterIdentityUnknownError extends Error {
  constructor(readonly requestId: string) { super("原人物操作结果待核对，请读取原请求，不会自动再次保存、复用或生成。"); this.name = "CharacterIdentityUnknownError"; }
}
export function isCharacterIdentityNotSubmitted(error: unknown): error is CreativeToolNotSubmittedError { return error instanceof CreativeToolNotSubmittedError; }
function matchSave(value: unknown, request: CharacterIdentitySaveRequest) {
  const out = identity.parse(value), v = out.versions.find(v => v.number === request.expectedRevision + 1);
  if (out.id !== request.identityId || out.revision !== request.expectedRevision + 1 || !v || v.id !== out.latestVersionId || v.name !== request.name || v.reviewNote !== request.reviewNote || JSON.stringify(v.invariants) !== JSON.stringify(request.invariants) || v.source.projectId !== request.sourceProjectId || v.source.branchId !== request.sourceBranchId || v.source.entityId !== request.sourceEntityId || v.source.takeId !== request.sourceTakeId) throw new CharacterIdentityUnknownError(request.requestId);
  return out;
}
function matchBind(value: unknown, identityId: string, request: CharacterIdentityBindingRequest) {
  const out = binding.parse(value);
  if (out.id !== request.requestId || out.identityId !== identityId || out.versionId !== request.versionId || out.version.id !== out.versionId || out.version.identityId !== identityId || out.projectId !== request.projectId || out.branchId !== request.branchId || out.targetEntityId !== request.targetEntityId) throw new CharacterIdentityUnknownError(request.requestId);
  return out;
}
export async function getCharacterIdentities(transport: Transport = api): Promise<{ items: CharacterIdentity[]; limit: number }> { return z.object({ items: z.array(identity), limit: z.literal(200) }).parse(await transport.request("GET", "/character-identities")); }
export async function getCharacterIdentity(id: string, transport: Transport = api): Promise<CharacterIdentity> {
  const expected = uuid.parse(id), out = identity.parse(await transport.request("GET", `/character-identities/${expected}`));
  if (out.id !== expected) throw new Error("返回的人物身份与读取目标不一致");
  return out;
}
export async function readCharacterIdentitySave(requestId: string, transport?: Transport): Promise<CharacterIdentity>;
export async function readCharacterIdentitySave(request: CharacterIdentitySaveRequest, transport?: Transport): Promise<CharacterIdentity>;
export async function readCharacterIdentitySave(request: string | CharacterIdentitySaveRequest, transport: Transport = api): Promise<CharacterIdentity> {
  const id = typeof request === "string" ? uuid.parse(request) : validateCharacterIdentitySave(request).requestId;
  const out = await transport.request("GET", `/character-identities/saves/${id}`);
  return typeof request === "string" ? identity.parse(out) : matchSave(out, request);
}
export async function saveCharacterIdentity(input: CharacterIdentitySaveRequest, transport: Transport = api): Promise<CharacterIdentity> {
  const request = validateCharacterIdentitySave(input);
  try { return matchSave(await transport.request("POST", "/character-identities", request), request); }
  catch (error) { try { return await readCharacterIdentitySave(request, transport); } catch (readError) { if (error instanceof OrafoApiError && error.status >= 400 && error.status < 500 && ![408,429].includes(error.status) && readError instanceof OrafoApiError && readError.status === 404) throw new CreativeToolNotSubmittedError(request.requestId, "prepare", error); throw new CharacterIdentityUnknownError(request.requestId); } }
}
export async function readCharacterIdentityBinding(requestId: string, transport?: Transport): Promise<CharacterIdentityBinding>;
export async function readCharacterIdentityBinding(identityId: string, request: CharacterIdentityBindingRequest, transport?: Transport): Promise<CharacterIdentityBinding>;
export async function readCharacterIdentityBinding(first: string, second: CharacterIdentityBindingRequest | Transport = api, third: Transport = api): Promise<CharacterIdentityBinding> {
  if ("request" in second) return binding.parse(await second.request("GET", `/character-identities/bindings/${uuid.parse(first)}`));
  const request = validateCharacterIdentityBindingRequest(second);
  return matchBind(await third.request("GET", `/character-identities/bindings/${request.requestId}`), uuid.parse(first), request);
}
export async function getCharacterIdentityBinding(projectId: string, branchId: string, targetEntityId: string, transport: Transport = api): Promise<CharacterIdentityBinding> {
  const out = binding.parse(await transport.request("GET", `/projects/${uuid.parse(projectId)}/character-identities/${uuid.parse(targetEntityId)}?branchId=${uuid.parse(branchId)}`));
  if (out.projectId !== projectId || out.branchId !== branchId || out.targetEntityId !== targetEntityId) throw new Error("返回的人物绑定与读取的工程角色不一致");
  return out;
}
export async function bindCharacterIdentity(identityId: string, input: CharacterIdentityBindingRequest, transport: Transport = api): Promise<CharacterIdentityBinding> {
  const request = validateCharacterIdentityBindingRequest(input); uuid.parse(identityId);
  try { return matchBind(await transport.request("POST", `/character-identities/${identityId}/bindings`, request), identityId, request); }
  catch (error) { try { return await readCharacterIdentityBinding(identityId, request, transport); } catch (readError) {
    const proof = z.object({ characterIdentity: z.object({ state: z.literal("not_submitted"), requestId: uuid }) }).safeParse(error instanceof OrafoApiError ? error.details : undefined);
    if (proof.success && proof.data.characterIdentity.requestId === request.requestId && readError instanceof OrafoApiError && readError.status === 404) throw new CreativeToolNotSubmittedError(request.requestId, "prepare", error);
    // Reuse may already be durable before a later admission fails. Only the
    // explicit server preflight proof above releases a newly rejected journal.
    throw new CharacterIdentityUnknownError(request.requestId);
  } }
}
export const readCharacterIdentityBind = (requestId: string, transport: Transport = api) => readCharacterIdentityBinding(requestId, transport);

export type CharacterIdentityImageQuote = Omit<CreativeToolImageQuote, "profile"> & { binding: CharacterIdentityBinding };
export type CharacterIdentityImagePending = CharacterIdentityImageQuote & { runId: string };
function originalQuote(value: CharacterIdentityImageQuote): CreativeToolImageQuote { const { binding: _binding, ...quote } = value; return { ...quote, profile: "image-to-anime" }; }
function assertIdentityGoalBytes(goal: string) {
  if (new TextEncoder().encode(goal).byteLength > 32000) throw new Error("完整人物基准与本作品要求超过32000 UTF-8字节，请缩短后重新读取报价；原输入未截断，尚未提交制作。");
}
function validateImageBinding(value: CharacterIdentityImageQuote) {
  const b = binding.parse(value.binding);
  if (value.operationId !== b.id || value.projectId !== b.projectId || value.branchId !== b.branchId || value.targetObjectId !== b.targetEntityId || value.imageCapabilityId !== "image.multireference" || JSON.stringify(value.referenceAssetIds) !== JSON.stringify([b.referenceAssetId]) || !value.goal.startsWith(b.generationPrefix) || !value.goal.slice(b.generationPrefix.length).trim()) throw new Error("原人物图像请求与固定版本不一致");
  assertIdentityGoalBytes(value.goal);
  return b;
}
export async function quoteCharacterIdentityImage(b: CharacterIdentityBinding, scenePrompt: string, capabilities?: readonly Capability[], ratio = "1:1"): Promise<CharacterIdentityImageQuote> {
  const fixed = binding.parse(b); if (!scenePrompt.trim() || scenePrompt.length > 12000) throw new Error("请填写本作品的服装、表演或场景要求，最多12000字符");
  const goal = fixed.generationPrefix + scenePrompt;
  assertIdentityGoalBytes(goal);
  const receipt: CreativeToolReceipt = { schemaVersion: 1, operationId: fixed.id, profile: "image-to-anime", projectId: fixed.projectId, branchId: fixed.branchId, targetEntityId: fixed.targetEntityId, state: "prepared", generationPrompt: goal, referenceAssetId: fixed.referenceAssetId, request: { ratio }, steps: [] };
  const { profile: _profile, ...quoted } = await quoteCreativeToolImage(receipt, capabilities ?? await getCapabilities());
  return { ...quoted, binding: fixed };
}
export function createCharacterIdentityImagePending(quote: CharacterIdentityImageQuote, runId: string): CharacterIdentityImagePending { validateImageBinding(quote); const { profile: _profile, ...pending } = createCreativeToolImagePending(originalQuote(quote), runId); return { ...pending, binding: quote.binding }; }
export function parseCharacterIdentityImagePending(value: unknown): CharacterIdentityImagePending { const candidate = value as CharacterIdentityImagePending; return createCharacterIdentityImagePending(candidate, uuid.parse(candidate?.runId)); }
function originalPending(value: CharacterIdentityImagePending): CreativeToolImagePending { return { ...originalQuote(value), runId: value.runId }; }
export async function readCharacterIdentityImage(value: CharacterIdentityImagePending): Promise<RunRow> { const p = parseCharacterIdentityImagePending(value); return readCreativeToolImage(originalPending(p)); }
export async function confirmCharacterIdentityImage(value: CharacterIdentityImagePending): Promise<{ state: "submitted"; run: RunRow } | { state: "quote_changed"; quote: CharacterIdentityImageQuote }> {
  const p = parseCharacterIdentityImagePending(value), out = await confirmCreativeToolImage(originalPending(p));
  if (out.state === "submitted") return out;
  const { profile: _profile, ...quote } = out.quote;
  return { state: "quote_changed", quote: { ...quote, binding: p.binding } };
}
