import { z } from "zod";
import { api, OrafoApiError, type Http } from "./http";
import {
  SCRIPT_SETTER_CATALOG_VERSION, scriptSetterSelectionSchema, scriptSetterSemanticKey,
  type ScriptSetterBrief, type ScriptSetterCatalog, type ScriptSetterPreview,
  type ScriptSetterScope, type ScriptSetterSelectionV2, type ScriptSetterBriefRef,
} from "./script-setter-v2";

export const SCRIPT_SETTER_API = "/runtime/script-setter/v2";
const uuid = z.string().uuid();
const digest = z.string().regex(/^[a-f0-9]{64}$/);
const revision = z.number().int().min(1).max(Number.MAX_SAFE_INTEGER);
const scopeSchema = z.object({ projectId: uuid, branchId: uuid, scriptEntityId: uuid }).strict();
const choice = z.object({ id: z.string().min(1).max(80), name: z.string().max(120), line: z.string().max(2000), dimension: z.string().max(80), still: z.string().max(500).optional() }).strict();
const catalogSchema = z.object({
  schemaVersion: z.literal(2), version: z.literal(SCRIPT_SETTER_CATALOG_VERSION), compilerVersion: z.string().min(1).max(100),
  groups: z.array(z.object({ id: z.string().min(1), label: z.string().max(100), limit: z.number().int().min(1).max(100), choices: z.array(choice).max(100) }).strict()).max(12),
  directions: z.array(z.object({ id: z.string().min(1), name: z.string(), audience: z.string(), opening: z.string(), keywords: z.array(z.string()).max(30) }).strict()).min(1).max(20),
  presets: z.array(z.object({ id: z.string(), name: z.string(), revision, primaryDirection: z.string(), tagIds: z.array(z.string()).max(30), defaults: scriptSetterSelectionSchema.optional() }).strict()).max(30),
}).strict();
const constraint = z.object({ id: z.string(), scope: z.string(), rule: z.string(), check: z.string(), status: z.enum(["needs_review", "deferred"]) }).strict();
const pin = z.object({ kind: z.enum(["script", "character"]), id: uuid, revision, digest }).strict();
const previewSchema = z.object({
  selection: scriptSetterSelectionSchema, digest, compilerVersion: z.string().min(1).max(100), compiledText: z.string().min(1).max(100_000),
  constraints: z.array(constraint).max(200), sourcePins: z.array(pin).max(6),
}).strict();
const briefSchema = previewSchema.extend({
  ...scopeSchema.shape, id: uuid, revision, commandId: uuid, actorId: uuid,
  authorityId: uuid.optional(), dataEpoch: z.string().regex(/^(0|[1-9][0-9]*)$/).optional(),
  updatedAt: z.string().refine(value => Number.isFinite(Date.parse(value))),
}).strict();
export type ScriptSetterSavedBrief = z.infer<typeof briefSchema>;
export type ScriptSetterSaveInput = { commandId: string; expectedRevision: number; selection: ScriptSetterSelectionV2; previewDigest: string; expectedId?: string; actorId?: string; assertCurrent?: () => void };
export type ScriptSetterApplyInput = ScriptSetterScope & { commandId: string; runId: string; briefRef: ScriptSetterBriefRef };
const briefRefSchema = z.object({ id: uuid, revision, digest }).strict();
const applicationSchema = scopeSchema.extend({
  commandId: uuid, actorId: uuid, runId: uuid, briefRef: briefRefSchema,
  result: z.object({ commandId: uuid, projectRevision: revision, revisions: z.record(z.string(), z.number().int().min(0).max(Number.MAX_SAFE_INTEGER)), changes: z.array(z.unknown()).max(50), eventId: z.number().int().min(0), branchId: uuid.optional(), branchHeadRevision: revision.optional(), replayed: z.boolean().optional() }).strict(),
}).strict();
export type ScriptSetterApplication = z.infer<typeof applicationSchema>;
type Transport = Pick<Http, "request">;

export class ScriptSetterProtocolError extends Error {
  constructor(message = "设定回执无法核对，已保留原输入。请读取原请求，不要重复生成。") { super(message); this.name = "ScriptSetterProtocolError"; }
}
function verifiedScope(scope: ScriptSetterScope) { if (!scopeSchema.safeParse(scope).success) throw new ScriptSetterProtocolError("工程、方案和脚本还没有核对完成，请先保存再试。"); }
const query = (scope: ScriptSetterScope, extra?: Record<string, string>) => new URLSearchParams({ ...scope, ...extra }).toString();
function requireScope(value: ScriptSetterScope, scope: ScriptSetterScope) {
  if (value.projectId !== scope.projectId || value.branchId !== scope.branchId || value.scriptEntityId !== scope.scriptEntityId) throw new ScriptSetterProtocolError();
}
function requirePins(value: ScriptSetterPreview, scope: ScriptSetterScope) {
  if (!value.sourcePins.some(p => (p as z.infer<typeof pin>).kind === "script" && (p as z.infer<typeof pin>).id === scope.scriptEntityId)) throw new ScriptSetterProtocolError();
}
function parseBrief(raw: unknown, scope: ScriptSetterScope): ScriptSetterSavedBrief {
  const parsed = briefSchema.safeParse(raw); if (!parsed.success) throw new ScriptSetterProtocolError();
  requireScope(parsed.data, scope); requirePins(parsed.data, scope); return parsed.data;
}
export async function getScriptSetterCatalog(http: Transport = api): Promise<ScriptSetterCatalog> {
  const parsed = catalogSchema.safeParse(await http.request("GET", `${SCRIPT_SETTER_API}/catalog`));
  if (!parsed.success) throw new ScriptSetterProtocolError("设定目录无法核对，请刷新读取。输入仍保留。");
  return parsed.data;
}
export async function previewScriptSetter(scope: ScriptSetterScope, selection: ScriptSetterSelectionV2, http: Transport = api): Promise<ScriptSetterPreview> {
  verifiedScope(scope);
  const parsed = previewSchema.safeParse(await http.request("POST", `${SCRIPT_SETTER_API}/preview`, { ...scope, selection }));
  if (!parsed.success || scriptSetterSemanticKey(parsed.data.selection) !== scriptSetterSemanticKey(selection)) throw new ScriptSetterProtocolError();
  requirePins(parsed.data, scope); return parsed.data;
}
export async function readScriptSetterBrief(scope: ScriptSetterScope, http: Transport = api): Promise<ScriptSetterSavedBrief | null> {
  verifiedScope(scope);
  const raw = await http.request<{ brief: unknown }>("GET", `${SCRIPT_SETTER_API}/brief?${query(scope)}`);
  if (!raw || !Object.hasOwn(raw, "brief")) throw new ScriptSetterProtocolError();
  return raw.brief === null ? null : parseBrief(raw.brief, scope);
}
export async function readScriptSetterOperation(scope: ScriptSetterScope, commandId: string, kind: "brief" | "draft" = "brief", http: Transport = api): Promise<ScriptSetterSavedBrief> {
  verifiedScope(scope); if (!uuid.safeParse(commandId).success) throw new ScriptSetterProtocolError();
  const raw = await http.request<{ brief?: unknown; draft?: unknown }>("GET", `${SCRIPT_SETTER_API}/operations/${encodeURIComponent(commandId)}?${query(scope, { kind })}`);
  const value = parseBrief(kind === "brief" ? raw?.brief : raw?.draft, scope);
  if (value.commandId !== commandId) throw new ScriptSetterProtocolError();
  return value;
}
export async function saveScriptSetterBrief(scope: ScriptSetterScope, input: ScriptSetterSaveInput, http: Transport = api): Promise<ScriptSetterSavedBrief> {
  verifiedScope(scope);
  if (!uuid.safeParse(input.commandId).success || !Number.isSafeInteger(input.expectedRevision) || input.expectedRevision < 0 || !digest.safeParse(input.previewDigest).success) throw new ScriptSetterProtocolError();
  const check = (value: ScriptSetterSavedBrief) => {
    if (value.commandId !== input.commandId || value.revision !== input.expectedRevision + 1 || value.digest !== input.previewDigest || input.expectedId && value.id !== input.expectedId || input.actorId && value.actorId !== input.actorId || scriptSetterSemanticKey(value.selection) !== scriptSetterSemanticKey(input.selection)) throw new ScriptSetterProtocolError();
    return value;
  };
  try {
    const raw = await http.request<{ brief: unknown }>("POST", `${SCRIPT_SETTER_API}/brief`, {
      ...scope, commandId: input.commandId, expectedRevision: input.expectedRevision, selection: input.selection, previewDigest: input.previewDigest,
    }, {}, { keepalive: true, ...(input.assertCurrent ? { assertCurrent: input.assertCurrent } : {}) });
    return check(parseBrief(raw?.brief, scope));
  } catch (error) {
    if (isScriptSetterDefiniteRejection(error)) throw error;
    // A request may already have committed. Recovery is read-only, including a
    // malformed success receipt; never repeat the POST or invent another ID.
    try { return check(await readScriptSetterOperation(scope, input.commandId, "brief", http)); } catch { /* Preserve the caller's durable marker. */ }
    throw error;
  }
}

function parseApplication(raw: unknown, expected: ScriptSetterApplyInput, actorId: string): ScriptSetterApplication {
  const parsed = applicationSchema.safeParse(raw);
  if (!parsed.success) throw new ScriptSetterProtocolError();
  const value = parsed.data;
  requireScope(value, expected);
  if (value.commandId !== expected.commandId || value.result.commandId !== expected.commandId || value.result.branchId !== undefined && value.result.branchId !== expected.branchId || value.runId !== expected.runId || value.actorId !== actorId || value.briefRef.id !== expected.briefRef.id || value.briefRef.revision !== expected.briefRef.revision || value.briefRef.digest !== expected.briefRef.digest || !Number.isSafeInteger(value.result.revisions[expected.scriptEntityId]) || value.result.revisions[expected.scriptEntityId] < 1) throw new ScriptSetterProtocolError();
  return value;
}
export async function readScriptSetterApplication(input: ScriptSetterApplyInput, actorId: string, http: Transport = api): Promise<ScriptSetterApplication> {
  verifiedScope({ projectId: input.projectId, branchId: input.branchId, scriptEntityId: input.scriptEntityId });
  const raw = await http.request<{ application: unknown }>("GET", `${SCRIPT_SETTER_API}/operations/${encodeURIComponent(input.commandId)}?${query({ projectId: input.projectId, branchId: input.branchId, scriptEntityId: input.scriptEntityId }, { kind: "apply" })}`);
  return parseApplication(raw?.application, input, actorId);
}
/** The caller must persist this exact command before calling. This function
 * performs at most one write, then queries only that original operation. */
export async function applyScriptSetterDocument(input: ScriptSetterApplyInput, actorId: string, http: Transport = api, assertCurrent?: () => void): Promise<ScriptSetterApplication> {
  verifiedScope({ projectId: input.projectId, branchId: input.branchId, scriptEntityId: input.scriptEntityId });
  if (!uuid.safeParse(input.commandId).success || !uuid.safeParse(input.runId).success || !briefRefSchema.safeParse(input.briefRef).success) throw new ScriptSetterProtocolError();
  try {
    const raw = await http.request<{ application: unknown }>("POST", `${SCRIPT_SETTER_API}/apply`, input, {}, { keepalive: true, ...(assertCurrent ? { assertCurrent } : {}) });
    return parseApplication(raw?.application, input, actorId);
  } catch (error) {
    if (isScriptSetterDefiniteRejection(error)) throw error;
    try { return await readScriptSetterApplication(input, actorId, http); } catch { /* Preserve the exact pending application. */ }
    throw error;
  }
}

/** A post-response session guard is local uncertainty, even though its status is 401. */
export function isScriptSetterDefiniteRejection(error: unknown): error is OrafoApiError {
  return error instanceof OrafoApiError && error.status >= 400 && error.status < 500 && error.code !== "auth_scope_changed";
}

export function scriptSetterErrorMessage(error: unknown): string {
  if (error instanceof ScriptSetterProtocolError) return error.message;
  if (error instanceof OrafoApiError && error.code.startsWith("SCRIPT_SETTER_") && error.message.length <= 1000) return error.message;
  if (error instanceof OrafoApiError && error.status === 404) return "当前服务尚未提供剧本设定器，请保留输入并等待页面与服务一并更新。";
  if (error instanceof OrafoApiError && [401, 403].includes(error.status)) return "当前账号权限需要重新核对，设定仍保留。";
  if (error instanceof OrafoApiError && error.status >= 500) {
    const detail = `${error.code} ${error.message}`.toLowerCase();
    if (detail.includes("does not exist") || detail.includes("undefined_table") || detail.includes("migration") || detail.includes("relation") || detail.includes("schema")) {
      return "剧本设定服务依赖的数据表尚未迁移完成（需 migration ≥141）。请保留草稿，升级数据库后再重新读取目录。";
    }
    return "设定服务暂时异常，草稿已保留。请稍后重新读取目录或查询原请求。";
  }
  if (error instanceof TypeError || (error instanceof Error && /failed to fetch|networkerror|load failed/i.test(error.message))) {
    return "无法连接设定服务，草稿已保留。请确认本机 API 已启动后重新读取。";
  }
  return "设定请求结果待核对，输入仍保留；请先查询原请求。";
}
