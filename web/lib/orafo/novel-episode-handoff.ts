import { z } from "zod";
import { currentSession } from "./auth";
import { api, OrafoApiError } from "./http";
import type { NovelSettings } from "./novel-adaptation";
import { loadNovelRecords, novelRecordId, novelStoreHash, saveNovelRecord, NovelStoreError, type NovelScope, type NovelRecord } from "./novel-store";
import type { ProjectRow, Session, Snapshot } from "./types";

export type NovelEpisodeHandoffInput = { number: number; title: string; body: string; sourceHash: string; outlineHash: string; settings: NovelSettings; ratio?: "9:16" | "16:9" };
export type NovelEpisodeProject = { projectId: string; scriptId: string };
const journalSchema = z.object({
  version: z.literal(1), operationId: z.string().uuid(), actorId: z.string().uuid(), workspaceId: z.string().uuid(),
  number: z.number().int().positive(), sourceHash: z.string(), outlineHash: z.string(), bodyHash: z.string(), inputHash: z.string(),
  request: z.object({ name: z.string(), kind: z.literal("narrative"), description: z.string() }).strict(),
  phase: z.enum(["project-pending", "created", "brief-pending", "brief-ready", "script-pending", "complete"]),
  projectId: z.string().uuid().optional(), branchId: z.string().uuid().optional(), scriptId: z.string().uuid().optional(), documentId: z.string().uuid(),
  briefCommandId: z.string().uuid(), scriptCommandId: z.string().uuid(),
}).strict();
type Handoff = z.infer<typeof journalSchema>;
type Journal = NovelRecord<Handoff>;
type ScriptSnapshot = Omit<Snapshot, "scripts"> & { scripts?: { id: string; entityId?: string | null; revision?: number; document?: { blocks?: { text?: string }[] } }[] };
type CreationReceipt = { operationId: string; actorId: string; workspaceId: string; projectId: string; request: Handoff["request"]; project: ProjectRow };

async function update(scope: NovelScope, record: Journal, patch: Partial<Handoff>): Promise<Journal> {
  return saveNovelRecord(scope, "handoff", record.key, { ...record.value, ...patch }, record.revision);
}
async function childSnapshot(record: Journal): Promise<ScriptSnapshot> {
  const snap = await api.request<ScriptSnapshot>("GET", `/projects/${record.value.projectId}?branchId=${record.value.branchId}`);
  if (snap.project.id !== record.value.projectId || snap.project.branchId !== record.value.branchId) throw new NovelStoreError("分集工程的身份已变化，没有写入。", "handoff_scope_mismatch");
  return snap;
}
async function command(session: Session, record: Journal, commandId: string, type: string, payload: Record<string, unknown>, entityIds: string[], expectedRevisions: Record<string, number>) {
  const body = { schemaVersion: 1, commandId, correlationId: commandId, type, workspaceId: session.workspace.id, projectId: record.value.projectId, branchId: record.value.branchId, actor: { kind: "user", id: session.user.id }, scope: { entityIds }, expectedRevisions, payload };
  if (new TextEncoder().encode(JSON.stringify(body)).length >= 2 * 1024 * 1024) throw new NovelStoreError("分集正文超出单次保存请求，请先缩小单集。", "handoff_too_large");
  await api.request("POST", `/projects/${record.value.projectId}/commands`, body);
}
function briefMatches(snap: Snapshot, input: NovelEpisodeHandoffInput) { return snap.brief.style === input.settings.style && snap.brief.aspectRatio === (input.ratio ?? "9:16") && snap.brief.durationSeconds === input.settings.secondsPerEpisode; }
async function scriptMatches(snap: ScriptSnapshot, record: Journal): Promise<boolean> {
  const entity = snap.entities.find((value) => value.id === record.value.scriptId && value.type === "script");
  const document = snap.scripts?.find((value) => value.id === record.value.documentId && value.entityId === record.value.scriptId);
  if (!entity || typeof entity.content !== "string" || !document?.document?.blocks) return false;
  return await novelStoreHash(entity.content) === record.value.bodyHash && await novelStoreHash(document.document.blocks.map((block) => block.text ?? "").join("\n\n")) === record.value.bodyHash;
}
async function originalCreation(record: Journal): Promise<CreationReceipt> {
  let receipt: CreationReceipt;
  try { receipt = await api.request<CreationReceipt>("GET", `/project-creation-requests/${record.value.operationId}`); }
  catch (error) {
    if (error instanceof OrafoApiError && error.status === 404) throw new NovelStoreError("分集工程创建尚未确认，保留原创建编号并稍后查询，不会新建第二个工程。", "handoff_creation_pending");
    throw error;
  }
  if (receipt.operationId !== record.value.operationId || receipt.actorId !== record.value.actorId || receipt.workspaceId !== record.value.workspaceId || receipt.projectId !== receipt.project?.id || receipt.project.kind !== "narrative" || receipt.request?.name !== record.value.request.name || receipt.request.kind !== record.value.request.kind || receipt.request.description !== record.value.request.description) throw new NovelStoreError("分集工程原创建回执无法核对，没有继续写入。", "handoff_receipt_invalid");
  return receipt;
}

// Each episode owns one existing ScriptDocument in an independent narrative
// project. The parent holds identities/hashes only; it is not another script head.
export async function ensureNovelEpisodeProject(scope: NovelScope, input: NovelEpisodeHandoffInput): Promise<NovelEpisodeProject> {
  if (!Number.isSafeInteger(input.number) || input.number < 1 || input.number > 100 || !input.title.trim() || !input.body.trim() || Array.from(input.body).length > 100000 || !/^[a-f0-9]{64}$/.test(input.sourceHash) || !/^[a-f0-9]{64}$/.test(input.outlineHash) || ![30, 60, 90].includes(input.settings.secondsPerEpisode) || !input.settings.style.trim() || input.ratio !== undefined && !["9:16", "16:9"].includes(input.ratio)) throw new NovelStoreError("分集交接需要完整正文、来源、总纲与制作设定。", "handoff_input_invalid");
  const session = await currentSession();
  if (!session) throw new NovelStoreError("请重新登录后交接分集。", "unauthenticated");
  const key = `source-${input.sourceHash}:outline-${input.outlineHash}:episode-${input.number}`;
  const bodyHash = await novelStoreHash(input.body);
  const inputHash = await novelStoreHash(JSON.stringify({ number: input.number, title: input.title, bodyHash, sourceHash: input.sourceHash, outlineHash: input.outlineHash, settings: input.settings, ratio: input.ratio ?? "9:16" }));
  const old = (await loadNovelRecords(scope)).find((entry) => entry.kind === "handoff" && entry.key === key);
  let record: Journal;
  let mayCreate = false;
  if (old) {
    const parsed = journalSchema.safeParse(old.value);
    if (!parsed.success) throw new NovelStoreError("原分集交接记录损坏，请保留编号核对。", "handoff_invalid");
    record = { ...old, value: parsed.data };
    if (record.value.actorId !== session.user.id || record.value.workspaceId !== session.workspace.id || record.value.inputHash !== inputHash) throw new NovelStoreError("这集已交接另一份正文或由其他作者提交，不会覆盖已编辑工程。", "handoff_input_conflict");
  } else {
    const name = `第${input.number}集 · ${input.title}`;
    if (new TextEncoder().encode(name).length > 300) throw new NovelStoreError("分集工程名称超过300字节，请缩短标题。");
    const prepared: Handoff = { version: 1, number: input.number, operationId: crypto.randomUUID(), actorId: session.user.id, workspaceId: session.workspace.id, sourceHash: input.sourceHash, outlineHash: input.outlineHash, bodyHash, inputHash, request: { name, kind: "narrative", description: `小说改编第${input.number}集；来源工程 ${scope.projectId}；全文来源 ${input.sourceHash}。正文保存于本集剧本。` }, phase: "project-pending", documentId: await novelRecordId(scope, "episode-document", key), briefCommandId: crypto.randomUUID(), scriptCommandId: crypto.randomUUID() };
    record = await saveNovelRecord(scope, "handoff", key, prepared, null);
    mayCreate = true;
  }
  if (!record.value.projectId) {
    if (mayCreate) {
      try { await api.request("POST", "/projects", { ...record.value.request, actorId: session.user.id, workspaceId: session.workspace.id }, { "Idempotency-Key": record.value.operationId }); }
      catch { /* Only the original receipt can establish whether creation committed. */ }
    }
    const receipt = await originalCreation(record);
    record = await update(scope, record, { projectId: receipt.project.id, branchId: receipt.project.branchId, phase: "created" });
  }
  let snap = await childSnapshot(record);
  if (!briefMatches(snap, input)) {
    if (record.value.phase !== "created") throw new NovelStoreError("分集制作设定已变化或原保存尚未确认，不会覆盖，请检查原工程。", "handoff_brief_changed");
    record = await update(scope, record, { phase: "brief-pending" });
    try { await command(session, record, record.value.briefCommandId, "brief.revise", { id: snap.brief.id, style: input.settings.style, aspectRatio: input.ratio ?? "9:16", durationSeconds: input.settings.secondsPerEpisode }, [], { [snap.brief.id]: snap.brief.revision }); }
    catch { /* Verify the exact saved fields instead of repeating this write. */ }
    snap = await childSnapshot(record);
    if (!briefMatches(snap, input)) throw new NovelStoreError("分集设定保存尚未确认，请检查原工程，不会重复提交。", "handoff_brief_pending");
  }
  if (["created", "brief-pending"].includes(record.value.phase)) record = await update(scope, record, { phase: "brief-ready" });
  const scripts = snap.entities.filter((entity) => entity.type === "script");
  if (scripts.length !== 1) throw new NovelStoreError("分集工程需要唯一剧本，请先核对原工程中的稿件。", "handoff_script_ambiguous");
  if (record.value.scriptId && record.value.scriptId !== scripts[0].id) throw new NovelStoreError("分集剧本身份已变化，没有覆盖。", "handoff_script_changed");
  if (!record.value.scriptId) record = await update(scope, record, { scriptId: scripts[0].id });
  if (!await scriptMatches(snap, record)) {
    if (record.value.phase !== "brief-ready" || scripts[0].content !== "" || snap.scripts?.some((value) => value.entityId === scripts[0].id)) throw new NovelStoreError("本集正文已有编辑或原保存尚未确认，不会覆盖，请检查原工程。", "handoff_script_changed");
    record = await update(scope, record, { phase: "script-pending" });
    try {
      await command(session, record, record.value.scriptCommandId, "script.initialize", { id: record.value.documentId, entityId: scripts[0].id, blocks: [{ id: await novelRecordId(scope, "episode-block", key), kind: "raw", text: input.body, contentRevision: 1 }], scenes: [] }, [scripts[0].id], { [scripts[0].id]: scripts[0].revision, [record.value.documentId]: 0 });
    } catch { /* Recover through the existing canonical document only. */ }
    snap = await childSnapshot(record);
    if (!await scriptMatches(snap, record)) throw new NovelStoreError("分集剧本保存尚未确认，请检查原工程，不会重新写入正文。", "handoff_script_pending");
  }
  if (record.value.phase !== "complete") record = await update(scope, record, { phase: "complete" });
  return { projectId: record.value.projectId!, scriptId: record.value.scriptId! };
}
