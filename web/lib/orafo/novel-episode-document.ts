import { z } from "zod";
import { currentSession } from "./auth";
import { api } from "./http";
import { loadNovelRecords, novelRecordId, novelStoreHash, saveNovelRecord, NovelStoreError, type NovelRecord, type NovelScope } from "./novel-store";
import type { Session, Snapshot } from "./types";

export type EpisodeDocRef = { projectId: string; branchId: string; scriptId: string; documentId: string; contentRevision: number; bodyHash: string };
export type NovelEpisodeDocumentInput = { number: number; title: string; body: string; sourceHash: string; outlineHash: string };
type Block = { id: string; kind: string; text: string; contentRevision: number; [key: string]: unknown };
type DocumentRow = { id: string; entityId: string; revision: number; document: { schemaVersion: number; blocks: Block[]; scenes: unknown[] } };
type DocumentSnapshot = Omit<Snapshot, "scripts"> & { scripts?: DocumentRow[] };
const hash = z.string().regex(/^[a-f0-9]{64}$/);
const refSchema = z.object({ projectId: z.string().uuid(), branchId: z.string().uuid(), scriptId: z.string().uuid(), documentId: z.string().uuid(), contentRevision: z.number().int().positive(), bodyHash: hash }).strict();
const intentSchema = z.object({
  version: z.literal(1), number: z.number().int().min(1).max(100), title: z.string(), sourceHash: hash, outlineHash: hash, bodyHash: hash,
  scriptId: z.string().uuid(), documentId: z.string().uuid(), blockId: z.string().uuid(), createCommandId: z.string().uuid(), initializeCommandId: z.string().uuid(),
  phase: z.enum(["create-pending", "entity-ready", "initialize-pending", "complete"]),
}).strict();
type Intent = z.infer<typeof intentSchema>;
type IntentRecord = NovelRecord<Intent>;
const TAG = "orafo:novel-episode:v1";

async function session(): Promise<Session> {
  const value = await currentSession();
  if (!value) throw new NovelStoreError("请重新登录后保存分集正文。", "unauthenticated");
  return value;
}
async function snapshot(projectId: string, branchId?: string): Promise<DocumentSnapshot> {
  const value = await api.request<DocumentSnapshot>("GET", `/projects/${encodeURIComponent(projectId)}${branchId ? `?branchId=${encodeURIComponent(branchId)}` : ""}`);
  if (value.project.id !== projectId || branchId && value.project.branchId !== branchId) throw new NovelStoreError("分集正文来源身份已变化。", "episode_document_scope");
  return value;
}
function plainRaw(row: DocumentRow) {
  return row.document.blocks?.length === 1 && row.document.blocks[0].kind === "raw" && row.document.scenes?.length === 0 && !Object.entries(row.document).some(([key, value]) => !["schemaVersion", "blocks", "scenes"].includes(key) && value != null && (!Array.isArray(value) || value.length > 0));
}
function document(snap: DocumentSnapshot, scriptId: string, documentId?: string): DocumentRow {
  const entity = snap.entities.find((entry) => entry.id === scriptId && entry.type === "script");
  const rows = snap.scripts?.filter((entry) => entry.entityId === scriptId) ?? [];
  const row = rows[0];
  if (!entity || rows.length !== 1 || !row || documentId && row.id !== documentId || !Number.isSafeInteger(row.revision) || row.revision < 1 || row.document?.schemaVersion !== 1 || !plainRaw(row) || typeof row.document.blocks[0].text !== "string" || !Number.isSafeInteger(row.document.blocks[0].contentRevision) || row.document.blocks[0].contentRevision < 1 || entity.content !== row.document.blocks[0].text) throw new NovelStoreError("分集的唯一原文块或ScriptDocument无法核对，请从原工程检查。", "episode_document_invalid");
  return row;
}
async function current(snap: DocumentSnapshot, scriptId: string, documentId?: string): Promise<{ body: string; ref: EpisodeDocRef }> {
  const row = document(snap, scriptId, documentId);
  const body = row.document.blocks[0].text;
  return { body, ref: { projectId: snap.project.id, branchId: snap.project.branchId, scriptId, documentId: row.id, contentRevision: row.revision, bodyHash: await novelStoreHash(body) } };
}
/** The production view is read-only. Its joined text must never be saved as a raw block. */
export async function readNovelEpisodeDocument(ref: EpisodeDocRef, productionView = false): Promise<{ body: string; ref: EpisodeDocRef; readOnly?: true }> {
  refSchema.parse(ref);
  const snap = await snapshot(ref.projectId, ref.branchId);
  if (!productionView) return current(snap, ref.scriptId, ref.documentId);
  const entity = snap.entities.find(entry => entry.id === ref.scriptId && entry.type === "script");
  const rows = snap.scripts?.filter(entry => entry.entityId === ref.scriptId) ?? [];
  const row = rows[0];
  const kinds = new Set(["scene", "action", "character", "dialogue", "parenthetical", "transition", "raw"]);
  if (!entity || rows.length !== 1 || !row || row.id !== ref.documentId || !Number.isSafeInteger(row.revision) || row.revision < 1 || row.document?.schemaVersion !== 1 || !Array.isArray(row.document.blocks) || row.document.blocks.length > 5000 || !Array.isArray(row.document.scenes) || row.document.scenes.length > 1000 || row.document.blocks.some(block => !z.string().uuid().safeParse(block.id).success || !kinds.has(block.kind) || typeof block.text !== "string" || !Number.isSafeInteger(block.contentRevision) || block.contentRevision < 1) || new Set(row.document.blocks.map(block => block.id)).size !== row.document.blocks.length) throw new NovelStoreError("制作稿的原文档身份或结构无法核对，请从本集工程检查。", "episode_document_invalid");
  const body = row.document.blocks.map(block => block.text).join("\n\n");
  if (entity.content !== body) throw new NovelStoreError("制作稿与原文档的正文投影不一致，请从本集工程检查。", "episode_document_invalid");
  const raw = plainRaw(row);
  return { body, ref: { ...ref, contentRevision: row.revision, bodyHash: await novelStoreHash(body) }, ...(raw ? {} : { readOnly: true as const }) };
}
export async function resolveNovelEpisodeDocument(projectId: string, scriptId: string): Promise<EpisodeDocRef> {
  z.string().uuid().parse(projectId); z.string().uuid().parse(scriptId);
  return (await current(await snapshot(projectId), scriptId)).ref;
}
async function command(account: Session, projectId: string, branchId: string, id: string, type: string, payload: Record<string, unknown>, entityIds: string[], expectedRevisions: Record<string, number>) {
  const body = { schemaVersion: 1, commandId: id, correlationId: id, type, workspaceId: account.workspace.id, projectId, branchId, actor: { kind: "user", id: account.user.id }, scope: { entityIds }, expectedRevisions, payload };
  if (new TextEncoder().encode(JSON.stringify(body)).length >= 2 * 1024 * 1024) throw new NovelStoreError("分集保存请求过大，请缩小单集正文。", "episode_document_too_large");
  await api.request("POST", `/projects/${projectId}/commands`, body);
}
async function unplace(scope: NovelScope, account: Session, scriptId: string) {
  const snap = await snapshot(scope.projectId, scope.branchId);
  for (const item of snap.boardItems.filter((value) => value.entityId === scriptId)) {
    try { await command(account, scope.projectId, scope.branchId, await novelRecordId(scope, "episode-unplace", item.id), "board.item.delete", { id: item.id }, [scriptId], { [item.id]: item.revision }); }
    catch { /* The following read establishes whether the projection was removed. */ }
  }
  const checked = await snapshot(scope.projectId, scope.branchId);
  if (checked.boardItems.some((value) => value.entityId === scriptId)) throw new NovelStoreError("分集原稿已保存，但隐藏投影尚未确认，请稍后读取。", "episode_unplace_pending");
}
async function updateIntent(scope: NovelScope, record: IntentRecord, phase: Intent["phase"]): Promise<IntentRecord> {
  return saveNovelRecord(scope, record.kind, record.key, { ...record.value, phase }, record.revision);
}

async function editDocument(scope: NovelScope, input: NovelEpisodeDocumentInput, expected: EpisodeDocRef, account: Session, bodyHash: string): Promise<EpisodeDocRef> {
  refSchema.parse(expected);
  let snap = await snapshot(expected.projectId, expected.branchId);
  let saved = await current(snap, expected.scriptId, expected.documentId);
  // Returning an already committed identical body never rewrites it or advances
  // the canonical revision a second time after a lost acknowledgement.
  if (saved.ref.bodyHash === bodyHash) return saved.ref;
  if (saved.ref.contentRevision !== expected.contentRevision || saved.ref.bodyHash !== expected.bodyHash) throw new NovelStoreError("分集正文已在别处更新，请重新读取后编辑。", "episode_document_conflict");
  const key = `edit-${expected.documentId}-${expected.contentRevision}-${bodyHash}`;
  const old = (await loadNovelRecords(scope)).find((entry) => entry.kind === "episode-edit" && entry.key === key);
  if (old) throw new NovelStoreError("这次分集保存尚未确认，请读取原文档；不会重复提交。", "episode_document_pending");
  const commandId = await novelRecordId(scope, "episode-save", key);
  // The intent contains identities and hashes, never another copy of the body.
  await saveNovelRecord(scope, "episode-edit", key, { version: 1, commandId, expected, bodyHash, sourceHash: input.sourceHash, outlineHash: input.outlineHash }, null);
  const row = document(snap, expected.scriptId, expected.documentId);
  const entity = snap.entities.find((value) => value.id === expected.scriptId)!;
  try { await command(account, expected.projectId, expected.branchId, commandId, "script.save", { id: expected.documentId, blocks: [{ ...row.document.blocks[0], text: input.body }], scenes: [] }, [expected.scriptId], { [entity.id]: entity.revision, [row.id]: row.revision }); }
  catch { /* Read the original canonical document; never resend this save. */ }
  snap = await snapshot(expected.projectId, expected.branchId);
  saved = await current(snap, expected.scriptId, expected.documentId);
  if (saved.ref.bodyHash !== bodyHash) throw new NovelStoreError("分集正文保存尚未确认或遇到并发修改，请读取原文档，不会覆盖。", "episode_document_pending");
  return saved.ref;
}

export async function writeNovelEpisodeDocument(scope: NovelScope, input: NovelEpisodeDocumentInput, expected?: EpisodeDocRef): Promise<EpisodeDocRef> {
  if (!Number.isSafeInteger(input.number) || input.number < 1 || input.number > 100 || !input.title.trim() || Array.from(input.title).length > 200 || !input.body.trim() || input.body.includes("\u0000") || Array.from(input.body).length > 100000 || !/^[a-f0-9]{64}$/.test(input.sourceHash) || !/^[a-f0-9]{64}$/.test(input.outlineHash)) throw new NovelStoreError("分集正文、集号或来源信息不完整。", "episode_document_input");
  const account = await session();
  const bodyHash = await novelStoreHash(input.body);
  if (expected) return editDocument(scope, input, expected, account, bodyHash);
  const key = `source-${input.sourceHash}:outline-${input.outlineHash}:episode-${input.number}`;
  const existing = (await loadNovelRecords(scope)).find((entry) => entry.kind === "episode-document-intent" && entry.key === key);
  let record: IntentRecord;
  let mayCreate = false;
  if (existing) {
    const parsed = intentSchema.safeParse(existing.value);
    if (!parsed.success) throw new NovelStoreError("原分集建稿记录无法核对。", "episode_document_intent");
    record = { ...existing, value: parsed.data };
    if (record.value.bodyHash !== bodyHash || record.value.sourceHash !== input.sourceHash || record.value.outlineHash !== input.outlineHash) throw new NovelStoreError("这集已有另一份原稿，请先读取其ScriptDocument再明确修改。", "episode_document_conflict");
  } else {
    const intent: Intent = { version: 1, number: input.number, title: input.title, sourceHash: input.sourceHash, outlineHash: input.outlineHash, bodyHash, scriptId: await novelRecordId(scope, "episode-script", key), documentId: await novelRecordId(scope, "episode-source-document", key), blockId: await novelRecordId(scope, "episode-source-block", key), createCommandId: await novelRecordId(scope, "episode-create", key), initializeCommandId: await novelRecordId(scope, "episode-initialize", key), phase: "create-pending" };
    record = await saveNovelRecord(scope, "episode-document-intent", key, intent, null);
    mayCreate = true;
  }
  let snap = await snapshot(scope.projectId, scope.branchId);
  let entity = snap.entities.find((entry) => entry.id === record.value.scriptId);
  if (!entity && mayCreate) {
    try { await command(account, scope.projectId, scope.branchId, record.value.createCommandId, "entity.create", { id: record.value.scriptId, type: "script", title: `第${input.number}集 · ${input.title}`, content: "", properties: { tags: [TAG, `orafo:novel-parent:${scope.scriptId}`] }, x: -100000, y: -100000 }, [record.value.scriptId], { [record.value.scriptId]: 0 }); }
    catch { /* Only the following snapshot may establish that creation happened. */ }
    snap = await snapshot(scope.projectId, scope.branchId);
    entity = snap.entities.find((entry) => entry.id === record.value.scriptId);
  }
  if (!entity) throw new NovelStoreError("原分集建稿尚未确认，保留原身份稍后读取，不会新建第二份。", "episode_document_pending");
  if (entity.type !== "script" || !Array.isArray(entity.properties?.tags) || !entity.properties.tags.includes(TAG) || !entity.properties.tags.includes(`orafo:novel-parent:${scope.scriptId}`)) throw new NovelStoreError("分集原稿身份已被其他对象占用，没有覆盖。", "episode_document_identity");
  await unplace(scope, account, entity.id);
  if (record.value.phase === "create-pending") record = await updateIntent(scope, record, "entity-ready");
  snap = await snapshot(scope.projectId, scope.branchId);
  if (!snap.scripts?.some((row) => row.entityId === entity!.id)) {
    const currentEntity = snap.entities.find((entry) => entry.id === entity!.id);
    if (record.value.phase !== "entity-ready" || !currentEntity || currentEntity.content !== "") throw new NovelStoreError("原分集初始化尚未确认或稿件已编辑，请读取原文档。", "episode_document_pending");
    record = await updateIntent(scope, record, "initialize-pending");
    try { await command(account, scope.projectId, scope.branchId, record.value.initializeCommandId, "script.initialize", { id: record.value.documentId, entityId: entity.id, blocks: [{ id: record.value.blockId, kind: "raw", text: input.body, contentRevision: 1 }], scenes: [] }, [entity.id], { [entity.id]: currentEntity.revision, [record.value.documentId]: 0 }); }
    catch { /* A late original initialization is observed, never blindly repeated. */ }
    snap = await snapshot(scope.projectId, scope.branchId);
  }
  if (!snap.scripts?.some((row) => row.entityId === entity!.id)) throw new NovelStoreError("分集文档初始化尚未确认，请稍后读取原文档。", "episode_document_pending");
  const saved = await current(snap, entity.id, record.value.documentId);
  if (saved.ref.bodyHash !== bodyHash) throw new NovelStoreError("分集原文已被修改，不会覆盖现有正文。", "episode_document_conflict");
  if (record.value.phase !== "complete") await updateIntent(scope, record, "complete");
  return saved.ref;
}
