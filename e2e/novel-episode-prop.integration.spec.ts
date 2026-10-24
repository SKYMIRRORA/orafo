import { createHash, randomUUID } from "node:crypto";
import { readFileSync, readdirSync } from "node:fs";
import { resolve } from "node:path";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { buildNovelChunks, parseNovelSource } from "../web/lib/orafo/novel-source";
import { buildNovelCanon, DEFAULT_NOVEL_SETTINGS, type NovelAnalysis } from "../web/lib/orafo/novel-adaptation";
import { NOVEL_RECORD_TAG, novelRecordId, type NovelScope } from "../web/lib/orafo/novel-store";
import { activateContextItem, card, selectCard, solidPng } from "./helpers";

// Persistence, lineage, file authorization, commands, Runtime and Meter are real.
// Only the isolated image supplier is deterministic loopback HTTP.
const BASE = "http://127.0.0.1:5276";
const EVIDENCE = resolve(".local/integration-verification/g4/browser");
const ACCOUNT = { name: "G4隔离验收", password: "g4-isolated-only-password" };
const sha = (value: string | Buffer) => createHash("sha256").update(value).digest("hex");
const anchors = (page: Page) => page.getByRole("region", { name: "创作参考", exact: true });
const origins = (page: Page) => anchors(page).getByRole("region", { name: "本集原著道具来源", exact: true });
const editor = (page: Page) => anchors(page).getByRole("region", { name: "道具资料", exact: true });
const book = (page: Page) => page.getByRole("region", { name: "小说改编工作区", exact: true });

async function call(api: APIRequestContext, path: string, method = "GET", data?: unknown) {
  const session = await (await api.get("/api/v1/auth/session")).json();
  const response = await api.fetch(`/api/v1${path}`, { method, headers: { Origin: BASE, "X-CSRF-Token": session.csrfToken }, ...(data === undefined ? {} : { data }) });
  const body = await response.json();
  expect(response.ok(), `${method} ${path}: ${response.status()} ${JSON.stringify(body)}`).toBe(true);
  return body;
}
async function command(api: APIRequestContext, project: any, type: string, payload: unknown, entityIds: string[], expectedRevisions: Record<string, number> = {}) {
  const session = await (await api.get("/api/v1/auth/session")).json(), id = randomUUID();
  return call(api, `/projects/${project.id}/commands`, "POST", { schemaVersion: 1, commandId: id, correlationId: id, type, workspaceId: session.workspace.id, projectId: project.id, branchId: project.branchId, actor: { kind: "user", id: session.user.id }, scope: { entityIds }, expectedRevisions, payload });
}
const snapshot = (api: APIRequestContext, id: string) => call(api, `/projects/${id}`);
const sourceView = (api: APIRequestContext, project: any) => call(api, `/projects/${project.id}/novel-episode-props?branchId=${project.branchId}`);
async function imageRuns(api: APIRequestContext, project: any) { return (await call(api, `/runtime/runs?${new URLSearchParams({ projectId: project.id, branchId: project.branchId })}`)).runs.filter((run: any) => run.modality === "image"); }
function wires() { return readdirSync(EVIDENCE).filter(name => /^wire-\d+\.json$/.test(name)).sort((a, b) => Number(a.match(/\d+/)![0]) - Number(b.match(/\d+/)![0])).map(name => ({ name, body: JSON.parse(readFileSync(resolve(EVIDENCE, name), "utf8")) })); }
function imageDigests(value: unknown): string[] {
  if (typeof value === "string") { const data = value.match(/^data:image\/(?:png|jpeg);base64,(.+)$/s); return data ? [sha(Buffer.from(data[1], "base64"))] : []; }
  if (Array.isArray(value)) return value.flatMap(imageDigests);
  return value && typeof value === "object" ? Object.values(value).flatMap(imageDigests) : [];
}

async function seedBook(api: APIRequestContext, project: any, scriptId: string) {
  const scope: NovelScope = { projectId: project.id, branchId: project.branchId, scriptId };
  const source = await parseNovelSource("第一章 送信\n她把棕色信封放在桌上，三角形邮戳朝向门口。", { fileName: "G4原著.txt" });
  const chunks = buildNovelChunks(source, { maxScalars: 1800, maxUtf8Bytes: 7500 });
  const start = source.normalizedText.indexOf("棕色信封"), canonEntityId = `${chunks[0].id}:e:envelope`;
  const analyses: NovelAnalysis[] = [{ sourceHash: source.normalizedHash, chapterRevision: source.chapterRevision, chunkId: chunks[0].id, summary: "送信人放下棕色信封。", entities: [{ id: canonEntityId, kind: "prop", name: "原著棕色信封", aliases: [], description: "棕色信封，三角形邮戳朝向门口。", evidence: [{ start, end: start + 4, quote: "棕色信封" }] }], events: [], questions: [] }];
  const canon = buildNovelCanon(source, chunks, analyses, { summary: "送信人留下带三角形邮戳的信封。", coveredChunkIds: chunks.map(chunk => chunk.id) });
  async function unplace(id: string) {
    const saved = await snapshot(api, project.id);
    for (const item of saved.boardItems.filter((item: any) => item.entityId === id)) await command(api, project, "board.item.delete", { id: item.id }, [id], { [item.id]: item.revision });
  }
  async function note(kind: string, key: string, value: unknown) {
    const id = await novelRecordId(scope, kind, key);
    await command(api, project, "entity.create", { id, type: "note", title: `小说 · ${kind} · ${key}`.slice(0, 120), content: JSON.stringify({ format: NOVEL_RECORD_TAG, scope, kind, key, value }), properties: { tags: [NOVEL_RECORD_TAG] }, x: -100000, y: -100000 }, [id]);
    await unplace(id); return id;
  }
  async function blob(kind: string, value: unknown) {
    const text = JSON.stringify(value), digest = sha(text), key = `${kind}:${digest}:0`;
    await note("blob-part", key, { text, digest });
    return note(kind, "active", { version: 1, digest, parts: [{ key, digest }] });
  }
  const sourceNoteId = await blob("source", source), canonNoteId = await blob("canon", canon);
  const canonHash = sha(JSON.stringify(canon));
  const reviewNoteId = await note("canon-review", "active", { hash: canonHash, reviewedAt: new Date().toISOString() });
  const settings = { ...DEFAULT_NOVEL_SETTINGS, episodeCount: 2 };
  await note("settings", "active", settings);
  const outline = { sourceHash: source.normalizedHash, settingsHash: sha(JSON.stringify(settings)), title: "两封信", logline: "她在两个时刻放下信封。", decisions: [], episodes: [1, 2].map(number => ({ number, title: `信封第${number}集`, summary: "她将棕色信封留在桌上。", hook: "收件人即将出现。", sourceChunkIds: chunks.map(chunk => chunk.id), entityIds: [canonEntityId], continuityIn: "信封在她手中。", continuityOut: "信封在桌面。" })), omissions: [], questions: [] };
  await note("outline", "active", outline); await note("outline-basis", "active", { canonHash });
  const outlineHash = sha(JSON.stringify(outline));
  const episodeDocuments = [];
  for (const item of outline.episodes) {
    const id = randomUUID(), documentId = randomUUID(), blockId = randomUUID();
    const body = `第${item.number}集。她把棕色信封放在木桌中央，三角形邮戳朝向门口。她回头看了一眼门外，又仔细核对收件人的姓名。`.repeat(4);
    await command(api, project, "entity.create", { id, type: "script", title: `第${item.number}集 · ${item.title}`, content: "", properties: { tags: ["orafo:novel-episode:v1", `orafo:novel-parent:${scriptId}`] }, x: -100000, y: -100000 }, [id]);
    const entity = (await snapshot(api, project.id)).entities.find((entity: any) => entity.id === id);
    await command(api, project, "script.initialize", { id: documentId, entityId: id, blocks: [{ id: blockId, kind: "raw", text: body, contentRevision: 1 }], scenes: [] }, [id], { [id]: entity.revision, [documentId]: 0 });
    await unplace(id);
    await note("episode", `${outlineHash}:${item.number}`, { number: item.number, title: item.title, sourceHash: source.normalizedHash, outlineHash, documentRef: { projectId: project.id, branchId: project.branchId, scriptId: id, documentId, contentRevision: 1, bodyHash: sha(body) } });
    episodeDocuments.push({ scriptId: id, documentId, body });
  }
  return { scope, source, canon, canonEntityId, canonHash, sourceNoteId, canonNoteId, reviewNoteId, outlineHash, episodeDocuments };
}

async function openBook(page: Page, f: Parent, stage: "全书资料" | "进入制作" | "全剧分集") {
  await page.goto(`/#editor/${f.project.id}`);
  await page.getByRole("button", { name: f.name, exact: true }).last().click();
  await page.getByRole("button", { name: "小说改编", exact: true }).click();
  await book(page).getByRole("button", { name: new RegExp(`^${stage}`) }).click();
}
async function parentFixture(page: Page, api: APIRequestContext) {
  const name = `G4原著分集-${randomUUID().slice(0, 8)}`;
  const project = await call(api, "/projects", "POST", { name, kind: "blank", description: "原著到分集同源道具隔离验收" });
  const scriptId = randomUUID(), imageId = randomUUID();
  await command(api, project, "entity.create", { id: scriptId, type: "script", title: name, content: "她把信封放在桌上。", properties: {}, x: 80, y: 80 }, [scriptId]);
  await command(api, project, "entity.create", { id: imageId, type: "design", title: "原著原图", content: "原著棕色信封真实PNG。", properties: { width: 1080, height: 1080, background: "#171d1b", elements: [] }, x: 450, y: 80 }, [imageId]);
  const bytes = solidPng(64, 40), session = await (await api.get("/api/v1/auth/session")).json();
  const response = await api.post(`/api/v1/projects/${project.id}/assets`, { headers: { Origin: BASE, "X-CSRF-Token": session.csrfToken, "Idempotency-Key": randomUUID() }, multipart: { file: { name: "g4-parent-original.png", mimeType: "image/png", buffer: bytes }, branchId: project.branchId, entityId: imageId } });
  expect(response.ok(), await response.text()).toBe(true); const uploaded = await response.json(); expect(uploaded.asset.sha256).toBe(sha(bytes));
  const novel = await seedBook(api, project, scriptId);
  const f = { name, project, scriptId, imageId, bytes, novel, asset: uploaded.asset, sourceTake: uploaded.take };
  await openBook(page, f, "全书资料");
  const materials = book(page).getByRole("region", { name: "正史道具与制作参考", exact: true });
  await materials.getByRole("button", { name: "建立正史道具", exact: true }).click();
  await expect(materials).toContainText("已关联道具 原著棕色信封");
  const prop = (await snapshot(api, project.id)).entities.find((entity: any) => entity.type === "prop");
  await materials.getByRole("button", { name: "打开道具参考 原著棕色信封", exact: true }).click();
  await anchors(page).getByLabel("选择已有参考素材", { exact: true }).selectOption(f.sourceTake.id);
  await anchors(page).getByRole("button", { name: "关联为道具候选", exact: true }).click();
  await expect(anchors(page).getByRole("status")).toContainText("同一原件");
  await editor(page).getByRole("button", { name: "采用为参考素材", exact: true }).click();
  await expect(anchors(page).getByRole("status")).toContainText("已采用为当前参考素材");
  const parentTake = (await snapshot(api, project.id)).takes.find((take: any) => take.entityId === prop.id && take.selected);
  expect(parentTake.assetId).toBe(f.asset.id);
  return { ...f, prop, parentTake };
}
type Parent = { name: string; project: any };
type ParentFixture = Awaited<ReturnType<typeof parentFixture>>;

async function createChild(page: Page, api: APIRequestContext, f: ParentFixture, number: number) {
  await openBook(page, f, "进入制作");
  const row = book(page).locator("article").filter({ has: page.getByRole("heading", { name: `第 ${number} 集 · 信封第${number}集`, exact: true }) });
  await row.getByRole("button", { name: "建立本集制作并关联原著", exact: true }).click();
  await expect(page).not.toHaveURL(new RegExp(f.project.id));
  const id = new URL(page.url()).hash.replace("#editor/", ""), saved = await snapshot(api, id), view = await sourceView(api, saved.project);
  expect(view.links).toHaveLength(1); expect(view.links[0]).toMatchObject({ parentProjectId: f.project.id, parentBranchId: f.project.branchId, parentScriptId: f.scriptId, projectId: id, branchId: saved.project.branchId, episodeNumber: number, active: true });
  expect(saved.takes).toEqual([]); expect(saved.entities.filter((entity: any) => entity.type === "prop")).toEqual([]);
  const handoff = (await snapshot(api, f.project.id)).entities.filter((entity: any) => entity.type === "note").flatMap((entity: any) => { try { const value = JSON.parse(entity.content); return value.kind === "handoff" && value.value.number === number ? [{ id: entity.id, ...value.value }] : []; } catch { return []; } });
  expect(handoff).toHaveLength(1); expect(handoff[0]).toMatchObject({ phase: "complete", projectId: id, scriptId: view.links[0].childScriptId });
  return { project: saved.project, scriptId: view.links[0].childScriptId, link: view.links[0], handoff: handoff[0] };
}
type Child = Awaited<ReturnType<typeof createChild>>;
async function openSources(page: Page, child: Child) {
  await page.goto(`/#editor/${child.project.id}`); await page.getByRole("tab", { name: "创作锚点", exact: true }).click();
  // API setup may add entities while this exact hash is already mounted.
  // Use the ordinary refresh action to read them into both canvas and references.
  await anchors(page).getByRole("button", { name: "刷新资料", exact: true }).click();
  await expect(anchors(page).getByRole("status")).toContainText("资料已刷新");
  await expect(origins(page)).toContainText("原著棕色信封");
}

async function reuseChild(page: Page, api: APIRequestContext, f: ParentFixture, child: Child, lost = false) {
  await openSources(page, child);
  const source = origins(page).getByRole("region", { name: "原著道具 原著棕色信封", exact: true });
  await source.getByLabel("原著图片候选 原著棕色信封", { exact: true }).selectOption(f.parentTake.id);
  let original: any, count = 0;
  if (lost) await page.route(`**/projects/${child.project.id}/commands`, async route => {
    const body = route.request().postDataJSON(); if (body?.type !== "novel.episode.prop.reuse") return route.fallback();
    count++; original = body; const response = await route.fetch(); expect(response.ok(), await response.text()).toBe(true); await route.abort("failed");
  });
  await source.getByRole("button", { name: "关联为本集道具候选", exact: true }).click();
  if (lost) {
    await expect(anchors(page).getByRole("alert").filter({ hasText: "结果待核对" })).toBeVisible();
    const operations = anchors(page).locator("details.anchor-operations"); await operations.locator("summary").click();
    const originalRead = page.waitForRequest(request => request.method() === "GET" && request.url().includes(`/commands/${original.commandId}/receipt`));
    await operations.locator("article").filter({ hasText: original.commandId.slice(0, 8) }).getByRole("button", { name: "查询原操作", exact: true }).click();
    await originalRead; await expect(anchors(page).getByRole("status")).toContainText("完整提交回执"); expect(count).toBe(1);
    await page.unroute(`**/projects/${child.project.id}/commands`);
  } else await expect(anchors(page).getByRole("status")).toContainText("本集候选");
  const saved = await snapshot(api, child.project.id), prop = saved.entities.find((entity: any) => entity.type === "prop");
  expect(saved.entities.filter((entity: any) => entity.type === "prop")).toHaveLength(1);
  const candidate = saved.takes.find((take: any) => take.entityId === prop.id && !take.selected);
  expect(candidate.assetId).toBe(f.asset.id); expect(candidate.id).not.toBe(f.parentTake.id); expect(candidate.selected).toBe(false);
  expect(saved.assets.filter((asset: any) => asset.id === f.asset.id)).toHaveLength(1);
  expect(saved.assets.find((asset: any) => asset.id === f.asset.id).projectId).toBe(f.project.id);
  expect(await imageRuns(api, child.project)).toEqual([]);
  await anchors(page).getByRole("navigation", { name: "参考对象", exact: true }).getByRole("button", { name: /道具\s+原著棕色信封/ }).click();
  // The old same-project reuse menu must not accidentally offer a parent Asset.
  await expect(editor(page).getByLabel("选择已有参考素材", { exact: true }).locator(`option[value="${candidate.id}"]`)).toHaveCount(0);
  await editor(page).getByRole("button", { name: "采用为参考素材", exact: true }).click();
  await expect(anchors(page).getByRole("status")).toContainText("已采用为当前参考素材");
  return { prop, candidate, originalCommand: original, reusePostCount: count };
}
async function seedChildShots(api: APIRequestContext, child: Child) {
  const shotA = randomUUID(), shotB = randomUUID(), imageId = randomUUID();
  for (const [id, title, x] of [[shotA, "指定镜头A", 450], [shotB, "不变镜头B", 800]] as const) await command(api, child.project, "entity.create", { id, type: "shot", title, content: title === "指定镜头A" ? "桌面上的棕色信封，保留三角形邮戳。" : "窗边空椅，无道具引用。", properties: { durationSeconds: 4 }, x, y: 100 }, [id]);
  await command(api, child.project, "entity.create", { id: imageId, type: "design", title: "本集画面设置", content: "本集图片制作设置。", properties: { width: 1080, height: 1080, background: "#171d1b", elements: [] }, x: 1150, y: 100 }, [imageId]);
  return { shotA, shotB, imageId };
}
async function bindShot(page: Page, api: APIRequestContext, f: ParentFixture, child: Child, childProp: any, shots: Awaited<ReturnType<typeof seedChildShots>>) {
  await openSources(page, child);
  await anchors(page).getByRole("navigation", { name: "参考对象", exact: true }).getByRole("button", { name: /道具\s+原著棕色信封/ }).click();
  const form = anchors(page).getByRole("region", { name: "版本引用", exact: true });
  await expect(form).toContainText("原著跨工程原件仅用于本集具体镜头");
  await form.getByLabel("参考目标节点", { exact: true }).selectOption(shots.shotA);
  await form.getByLabel("引用名称", { exact: true }).fill("本集A的原著信封");
  await form.getByLabel("用途说明", { exact: true }).fill("人工核对原著原件，固定用于本集镜头A。");
  await form.getByRole("button", { name: "确认保存引用", exact: true }).click();
  await expect(anchors(page).getByRole("status")).toContainText("版本引用已保存");
  const saved = await snapshot(api, child.project.id), binding = saved.referenceBindings.find((binding: any) => binding.spec.name === "本集A的原著信封");
  expect(binding.spec).toMatchObject({ sourceEntityId: childProp.id, targetEntityId: shots.shotA, role: "object", versionPolicy: "fixed", status: "confirmed", polarity: "include", range: { kind: "whole" } });
  expect(binding.sourceSnapshot.asset.id).toBe(f.asset.id); expect(binding.sourceSnapshot.asset.sha256).toBe(sha(f.bytes));
  expect(saved.referenceBindings.some((binding: any) => binding.spec.targetEntityId === shots.shotB)).toBe(false);
  return binding;
}
async function selectShot(page: Page, shotA: string) { await page.getByRole("tab", { name: "工作流", exact: true }).click(); await selectCard(page, shotA); await expect(card(page, shotA)).toHaveClass(/free-node-selected/); }
async function generateOne(page: Page, api: APIRequestContext, child: Child, shots: Awaited<ReturnType<typeof seedChildShots>>) {
  await page.getByRole("tab", { name: "工作流", exact: true }).click(); await selectCard(page, shots.imageId);
  const image = page.locator('section.node-prompt[data-studio="image"]');
  await image.getByRole("button", { name: /^画面设置，/ }).click();
  await page.getByRole("group", { name: "生成数量", exact: true }).getByRole("button", { name: "1张", exact: true }).click(); await page.keyboard.press("Escape");
  await expect(image.getByRole("button", { name: /^发送，本次 / })).toBeEnabled();
  const quote = page.waitForResponse(response => response.request().method() === "POST" && new URL(response.url()).pathname.endsWith("/billing/quote") && response.ok() && response.request().postDataJSON()?.items?.some((item: any) => item.modality === "image" && item.calls === 1 && item.referenceImages === 1));
  await selectShot(page, shots.shotA); const priced = await quote; const items = priced.request().postDataJSON().items; expect((await priced.json()).credits).toBeGreaterThan(0);
  await expect(page.locator('section.node-prompt[data-studio="video"]')).toBeVisible();
  const original = page.waitForRequest(request => request.method() === "POST" && /\/runtime\/runs$/.test(new URL(request.url()).pathname));
  await activateContextItem(page, shots.shotA, "生成"); const sent = (await original).postDataJSON();
  expect(sent.targetObjectId).toBe(shots.shotA);
  try { await expect.poll(async () => (await imageRuns(api, child.project)).filter((run: any) => run.state === "succeeded").length, { timeout: 30_000 }).toBe(1); }
  catch (error) { await test.info().attach("runtime-diagnostics.json", { body: JSON.stringify({ request: sent, runs: await imageRuns(api, child.project), snapshot: await snapshot(api, child.project.id) }), contentType: "application/json" }); throw error; }
  return { sent, quoteItems: items };
}

async function portableCopy(api: APIRequestContext, parent: ParentFixture, child: Child, reused: Awaited<ReturnType<typeof reuseChild>>, shots: Awaited<ReturnType<typeof seedChildShots>>, binding: any, originalOutput: any) {
  const session = await (await api.get("/api/v1/auth/session")).json();
  // Register real, deliberately limited test evidence at the original owner.
  // An unregistered head would correctly remain unknown instead of becoming pending.
  const usePath = `/projects/${parent.project.id}/assets/${parent.asset.id}/use-record`;
  const initialUse = (await call(api, `${usePath}?branchId=${parent.project.branchId}`)).record;
  const useCommandId = randomUUID();
  const values = { ...initialUse.values, sourceName: "G4隔离原件来源", creator: "隔离测试作者", sourceNotes: "仅用于本机隔离回开验收，不构成真实作品对外许可。", purposes: { mode: "only", values: ["internal_review"] } };
  await call(api, `${usePath}/commands`, "POST", { schemaVersion: 1, commandId: useCommandId, correlationId: useCommandId, type: "assetUse.save", workspaceId: session.workspace.id, projectId: parent.project.id, branchId: parent.project.branchId, actor: { kind: "user", id: session.user.id }, scope: { assetIds: [parent.asset.id], entityIds: [] }, expectedRevisions: { [initialUse.id]: initialUse.revision }, payload: { assetId: parent.asset.id, values, reason: "隔离测试登记原件出处，验证便携副本保留历史并重新核对", confirmImported: false } });
  const originalUse = (await call(api, `${usePath}?branchId=${parent.project.branchId}`)).record;
  expect(originalUse.registeredBy).toBe(session.user.id); expect(originalUse.valuesDigest).toBeTruthy();

  // A separate local selection is a preservation sentinel. It is not the cross-
  // project prop adoption, which has already been performed explicitly in the UI.
  const localBytes = solidPng(41, 17);
  const upload = await api.post(`/api/v1/projects/${child.project.id}/assets`, { headers: { Origin: BASE, "X-CSRF-Token": session.csrfToken, "Idempotency-Key": randomUUID() }, multipart: { file: { name: "g4-local-selection-sentinel.png", mimeType: "image/png", buffer: localBytes }, branchId: child.project.branchId, entityId: shots.imageId } });
  expect(upload.ok(), await upload.text()).toBe(true); const local = await upload.json();
  const localState = await snapshot(api, child.project.id), localEntity = localState.entities.find((entity: any) => entity.id === shots.imageId);
  await command(api, child.project, "take.select", { id: local.take.id }, [shots.imageId], { [shots.imageId]: localEntity.revision, [local.take.id]: local.take.revision });
  const before = await snapshot(api, child.project.id), parentBefore = await snapshot(api, parent.project.id), beforeRuns = await imageRuns(api, child.project), beforeWires = wires().length;
  expect(before.takes.find((take: any) => take.id === local.take.id).selected).toBe(true);

  const jsonResponse = await api.get(`/api/v1/projects/${child.project.id}/export?format=json&branchId=${child.project.branchId}`);
  expect(jsonResponse.ok(), await jsonResponse.text()).toBe(true); const portable = await jsonResponse.json();
  const portableAsset = portable.assets.find((asset: any) => asset.id === parent.asset.id), history = portableAsset.metadata.archiveForeignOrigin;
  expect(portableAsset).toMatchObject({ id: parent.asset.id, projectId: child.project.id, sha256: sha(parent.bytes) });
  expect(history).toMatchObject({ schemaVersion: 1, kind: "novel_episode_foreign_archive", sourceProjectId: parent.project.id, sourceAssetId: parent.asset.id, sourceSha256: sha(parent.bytes), fromProjectId: child.project.id, fromBranchId: child.project.branchId, assetUseRecord: { id: originalUse.id, projectId: parent.project.id, valuesDigest: originalUse.valuesDigest } });
  expect(history.novelCanonSources[reused.prop.id]).toEqual(before.entities.find((entity: any) => entity.id === reused.prop.id).properties.novelCanonSources);
  expect(history.references.some((reference: any) => reference.linkId === child.link.id)).toBe(true);
  expect(portable.novelEpisodeLinks ?? []).toEqual([]); expect(portable.propAssetReferences ?? []).toEqual([]);
  expect(portable.takes.find((take: any) => take.id === reused.candidate.id)).toMatchObject({ selected: false, status: "candidate", provenance: { requiresManualReview: true } });
  expect(portable.takes.find((take: any) => take.id === local.take.id).selected).toBe(true);
  expect(portable.takes.find((take: any) => take.id === originalOutput.id).selected).toBe(originalOutput.selected);
  expect(portable.referenceBindings.find((row: any) => row.id === binding.id).spec).toMatchObject({ status: "proposed", origin: "suggestion" });
  await test.info().attach("portable-native-export.json", { body: JSON.stringify(portable), contentType: "application/json" });

  const exported = await api.get(`/api/v1/projects/${child.project.id}/export?format=zip&branchId=${child.project.branchId}`);
  expect(exported.ok(), await exported.text()).toBe(true); expect(exported.headers()["content-type"]).toContain("application/zip");
  const archive = await exported.body(), operationId = randomUUID(), copyName = `${parent.name} · 复制回开`;
  const importInput = { headers: { Origin: BASE, "X-CSRF-Token": session.csrfToken, "Idempotency-Key": operationId }, multipart: { file: { name: "g4-child-original.zip", mimeType: "application/zip", buffer: archive }, name: copyName } };
  const imported = await api.post("/api/v1/projects/import", importInput);
  expect(imported.status(), await imported.text()).toBe(201); const receipt = await imported.json();
  const replay = await api.post("/api/v1/projects/import", importInput);
  expect(replay.status(), await replay.text()).toBe(200); const repeated = await replay.json();
  expect(repeated).toMatchObject({ replayed: true, project: { id: receipt.project.id, branchId: receipt.project.branchId }, idMap: receipt.idMap });
  const recalled = await snapshot(api, receipt.project.id), ids = receipt.idMap;
  expect(recalled.project.name).toBe(copyName);
  const asset = recalled.assets.find((asset: any) => asset.id === ids[parent.asset.id]);
  expect(asset).toMatchObject({ projectId: receipt.project.id, sha256: sha(parent.bytes) }); expect(asset.id).not.toBe(parent.asset.id);
  expect(recalled.assets.some((asset: any) => asset.id === parent.asset.id)).toBe(false);
  const actualFile = await api.get(`/api/v1/assets/${asset.id}/file`); expect(actualFile.ok()).toBe(true); expect(sha(await actualFile.body())).toBe(sha(parent.bytes));
  expect(asset.metadata.archiveForeignOrigin).toMatchObject({ imported: true, importedProjectId: receipt.project.id, importedAssetId: asset.id, sourceProjectId: parent.project.id, sourceAssetId: parent.asset.id, sourceSha256: sha(parent.bytes), assetUseRecord: { id: originalUse.id, projectId: parent.project.id, valuesDigest: originalUse.valuesDigest } });
  expect(asset.metadata.archiveForeignOrigin.novelCanonSources[reused.prop.id]).toEqual(history.novelCanonSources[reused.prop.id]);
  const candidate = recalled.takes.find((take: any) => take.id === ids[reused.candidate.id]);
  expect(candidate).toMatchObject({ entityId: ids[reused.prop.id], assetId: asset.id, selected: false, status: "candidate", provenance: { requiresManualReview: true } });
  expect(recalled.takes.find((take: any) => take.id === ids[local.take.id]).selected).toBe(true);
  expect(recalled.takes.find((take: any) => take.id === ids[originalOutput.id]).selected).toBe(originalOutput.selected);
  const importedBinding = recalled.referenceBindings.find((row: any) => row.id === ids[binding.id]);
  expect(importedBinding.spec).toMatchObject({ sourceEntityId: ids[reused.prop.id], targetEntityId: ids[shots.shotA], takeId: candidate.id, status: "proposed", origin: "suggestion" });
  expect(importedBinding.confirmedBy ?? null).toBeNull();
  expect(importedBinding.sourceSnapshot).not.toHaveProperty("propAssetOrigin"); expect(importedBinding.sourceSnapshot).not.toHaveProperty("propSourceDigest");
  const importedProp = recalled.entities.find((entity: any) => entity.id === ids[reused.prop.id]);
  expect((importedProp.properties.novelCanonSources ?? []).every((source: any) => source.scope.projectId === receipt.project.id && source.scope.branchId === receipt.project.branchId)).toBe(true);
  expect(recalled.novelEpisodeLinks ?? []).toEqual([]); expect(recalled.propAssetReferences ?? []).toEqual([]); expect(await sourceView(api, recalled.project)).toEqual({ links: [], props: [] });
  const importedUse = recalled.assetUseRecords.find((record: any) => record.assetId === asset.id);
  expect(importedUse).toMatchObject({ projectId: receipt.project.id, importedPending: true, values: originalUse.values, valuesDigest: originalUse.valuesDigest });
  expect(importedUse.sourceAudit.at(-1)).toMatchObject({ sourceProjectId: parent.project.id, sourceAssetId: parent.asset.id, sourceRecordId: originalUse.id, sourceSha256: sha(parent.bytes) });
  const originalChild = await snapshot(api, child.project.id), originalParent = await snapshot(api, parent.project.id);
  expect(originalChild.assets).toEqual(before.assets); expect(originalChild.takes).toEqual(before.takes); expect(originalChild.referenceBindings).toEqual(before.referenceBindings);
  expect(originalParent.assets).toEqual(parentBefore.assets); expect(originalParent.takes).toEqual(parentBefore.takes); expect(originalParent.referenceBindings).toEqual(parentBefore.referenceBindings);
  expect((await call(api, `${usePath}?branchId=${parent.project.branchId}`)).record).toEqual(originalUse);
  expect(await imageRuns(api, child.project)).toEqual(beforeRuns); expect(await imageRuns(api, recalled.project)).toEqual([]); expect(wires()).toHaveLength(beforeWires);
  await test.info().attach("portable-child.zip", { body: archive, contentType: "application/zip" });
  await test.info().attach("portable-copy-receipt.json", { body: JSON.stringify({ importOperationId: operationId, archiveSHA256: sha(archive), receipt, importedAssetId: asset.id, originalAssetId: parent.asset.id, originalUseRecordId: originalUse.id, importedUseRecordId: importedUse.id, selectedLocalTakeId: ids[local.take.id], foreignCandidateTakeId: candidate.id, importedBindingId: importedBinding.id, jsonExportOnly: true, jsonNativeImportNotOffered: true, duplicateProjectRemoteUsesThisSameZIPHTTPContract: true, wireCount: beforeWires }), contentType: "application/json" });
  return receipt;
}

test.beforeEach(async ({ context }, info) => {
  test.skip(info.project.use.baseURL !== BASE, "Requires dedicated novel-episode-prop.integration.config.ts and the isolated native fixture.");
  const ready = JSON.parse(readFileSync(resolve(EVIDENCE, "ready.json"), "utf8"));
  expect(ready.api).toBe("http://127.0.0.1:8876"); expect(ready.isolatedSchema).toBe(true); expect(ready.schema).toMatch(/^[a-z][a-z0-9_]+$/);
  const setup = await context.request.post("/api/v1/auth/setup", { headers: { Origin: BASE }, data: ACCOUNT });
  if (setup.status() === 409) expect((await context.request.post("/api/v1/auth/login", { headers: { Origin: BASE }, data: ACCOUNT })).ok()).toBe(true);
  else expect(setup.status()).toBe(201);
});

test("original novel → real child handoff/link → same Asset human adoption → shot-only provider bytes and original IDs after lost responses", async ({ page, context }) => {
  const api = context.request, parent = await parentFixture(page, api), child = await createChild(page, api, parent, 1), sibling = await createChild(page, api, parent, 2);
  const siblingBefore = await snapshot(api, sibling.project.id), parentBefore = await snapshot(api, parent.project.id);
  const reused = await reuseChild(page, api, parent, child, true), shots = await seedChildShots(api, child), binding = await bindShot(page, api, parent, child, reused.prop, shots);
  const before = await snapshot(api, child.project.id), wireCount = wires().length; let posts = 0, original: any; const reads: string[] = [];
  page.on("request", request => { if (request.method() === "GET" && /\/runtime\/runs\/[a-f0-9-]+$/.test(new URL(request.url()).pathname)) reads.push(new URL(request.url()).pathname.split("/").at(-1)!); });
  await page.route("**/runtime/runs", async route => {
    const body = route.request().method() === "POST" ? route.request().postDataJSON() : null; if (body?.modality !== "image") return route.fallback();
    posts++; original = body; const accepted = await route.fetch(); expect(accepted.status(), await accepted.text()).toBe(202); await route.abort("failed");
  });
  const { sent, quoteItems } = await generateOne(page, api, child, shots);
  expect(original.id).toBe(sent.id); expect(posts).toBe(1); await expect.poll(() => reads.includes(sent.id)).toBe(true);
  expect(sent.referenceAssetIds).toEqual([parent.asset.id]); expect(sent.referenceFence.target).toMatchObject({ entityId: shots.shotA, propBindings: [{ bindingId: binding.id, bindingRevision: binding.revision }] });
  await expect.poll(() => wires().length).toBe(wireCount + 1); expect(imageDigests(wires()[wireCount].body)).toEqual([sha(parent.bytes)]);
  const saved = await snapshot(api, child.project.id), output = saved.takes.find((take: any) => take.entityId === shots.shotA);
  expect(output.selected).toBe(false); expect(saved.takes.filter((take: any) => take.entityId === shots.shotB)).toEqual([]);
  expect(saved.entities.find((entity: any) => entity.id === shots.shotB)).toEqual(before.entities.find((entity: any) => entity.id === shots.shotB));
  expect(saved.assets.filter((asset: any) => asset.sha256 === sha(parent.bytes)).map((asset: any) => asset.id)).toEqual([parent.asset.id]);
  expect(saved.takes.find((take: any) => take.id === reused.candidate.id).assetId).toBe(parent.asset.id);
  const currentParent = await snapshot(api, parent.project.id);
  expect(currentParent.takes).toEqual(parentBefore.takes); expect(currentParent.assets).toEqual(parentBefore.assets);
  expect(await snapshot(api, sibling.project.id)).toEqual(siblingBefore);
  await page.getByRole("tab", { name: "项目素材", exact: true }).click(); await expect(page.locator(`img[src*="${output.assetId}"]`).first()).toBeVisible();
  const refreshPosts: { path: string; body: any }[] = [];
  page.on("request", request => { if (request.method() === "POST") refreshPosts.push({ path: new URL(request.url()).pathname, body: request.postDataJSON() }); });
  await page.reload(); await selectShot(page, shots.shotA);
  await expect.poll(() => refreshPosts.some(post => post.path.endsWith("/billing/quote") && JSON.stringify(post.body.items) === JSON.stringify(quoteItems))).toBe(true);
  expect(refreshPosts.filter(post => !post.path.endsWith("/billing/quote"))).toEqual([]);
  const beforeOpen = refreshPosts.length; await page.getByRole("tab", { name: "本镜道具参考", exact: true }).click();
  await expect(anchors(page).getByRole("region", { name: "本镜道具参考", exact: true })).toContainText(reused.candidate.id); await expect(origins(page)).toContainText(parent.project.id);
  expect(refreshPosts).toHaveLength(beforeOpen); expect(wires()).toHaveLength(wireCount + 1); expect(posts).toBe(1);
  const recalled = await snapshot(api, child.project.id); expect(recalled.takes).toEqual(saved.takes); expect(recalled.referenceBindings).toEqual(saved.referenceBindings); expect(recalled.project.revision).toBe(saved.project.revision);
  await page.screenshot({ path: test.info().outputPath("child-original-source-recalled.png"), fullPage: true });
  await page.goto(`/#assets/${child.project.id}`);
  await page.getByRole("button", { name: "预览原著棕色信封，已采用", exact: true }).click();
  await expect(page.getByRole("button", { name: "设为项目参考", exact: true })).toBeDisabled();
  await expect(page.getByRole("link", { name: "打开原著项目", exact: true })).toHaveAttribute("href", `#editor/${parent.project.id}`);
  await expect(page.locator(`img[src*="${parent.asset.id}"]`).last()).toBeVisible();
  expect(wires()).toHaveLength(wireCount + 1); expect(posts).toBe(1);
  await page.screenshot({ path: test.info().outputPath("foreign-original-library-control.png"), fullPage: true });
  const portableReceipt = await portableCopy(api, parent, child, reused, shots, binding, output);
  expect(portableReceipt.project.id).not.toBe(child.project.id); expect(wires()).toHaveLength(wireCount + 1); expect(posts).toBe(1);
  await test.info().attach("cross-project-original-identities.json", { body: JSON.stringify({ parentProjectId: parent.project.id, childProjectId: child.project.id, siblingProjectId: sibling.project.id, link: child.link, originalAssetId: parent.asset.id, parentTakeId: parent.parentTake.id, childPropId: reused.prop.id, childCandidateId: reused.candidate.id, reuseCommand: reused.originalCommand, reusePostCount: reused.reusePostCount, bindingId: binding.id, shotA: shots.shotA, shotB: shots.shotB, outputTakeId: output.id, imageRequest: sent, imagePostCount: posts, clientOriginalRunReads: reads, wire: wires()[wireCount].name, readonlyQuotesAfterReload: refreshPosts }), contentType: "application/json" });
});

test("continued structured child stays read-only in parent; changed original source keeps child draft and requires explicit fresh candidate association", async ({ page, context }) => {
  const api = context.request, parent = await parentFixture(page, api), child = await createChild(page, api, parent, 1), reused = await reuseChild(page, api, parent, child);
  await editor(page).getByRole("textbox", { name: "参考说明", exact: true }).fill("本集已保存的手工说明，不跟随父道具正文覆盖。");
  await editor(page).getByRole("button", { name: "保存说明", exact: true }).click(); await expect(anchors(page).getByRole("status")).toContainText("参考说明已保存");
  const shots = await seedChildShots(api, child);
  const binding = await bindShot(page, api, parent, child, reused.prop, shots), saved = await snapshot(api, child.project.id), entity = saved.entities.find((entity: any) => entity.id === child.scriptId), doc = saved.scripts.find((row: any) => row.entityId === child.scriptId);
  const scene = randomUUID(), heading = doc.document.blocks[0].id;
  const blocks = [{ id: heading, kind: "scene", text: "内景，夜，收件室", sceneId: scene, contentRevision: 1 }, { id: randomUUID(), kind: "action", text: "子工程合法续改：她把原著信封放入证物袋。", sceneId: scene, contentRevision: 1 }, { id: randomUUID(), kind: "raw", text: "", contentRevision: 1 }];
  await command(api, child.project, "script.save", { id: doc.id, blocks, scenes: [{ id: scene, number: "1", headingBlockId: heading }] }, [entity.id], { [entity.id]: entity.revision, [doc.id]: doc.revision });
  const structured = (await snapshot(api, child.project.id)).scripts.find((row: any) => row.id === doc.id);
  await openBook(page, parent, "全剧分集");
  await expect(book(page)).toContainText("本集制作稿已结构化"); await expect(book(page).getByRole("textbox", { name: "改编正文", exact: true })).toHaveAttribute("readonly", "");
  await expect(book(page).getByRole("textbox", { name: "改编正文", exact: true })).toContainText("子工程合法续改"); await expect(book(page).getByRole("button", { name: "保存本集正文", exact: true })).toHaveCount(0);
  await page.screenshot({ path: test.info().outputPath("structured-child-read-only-parent.png"), fullPage: true });
  await book(page).getByRole("button", { name: /^进入制作/ }).click();
  const row = book(page).locator("article").filter({ has: page.getByRole("heading", { name: "第 1 集 · 信封第1集", exact: true }) });
  await row.getByRole("button", { name: "关联本集原著道具来源", exact: true }).click(); await expect(page).toHaveURL(new RegExp(child.project.id));
  expect((await snapshot(api, child.project.id)).scripts.find((value: any) => value.id === doc.id)).toEqual(structured);
  expect((await sourceView(api, child.project)).links[0].id).toBe(child.link.id);
  await openSources(page, child); await anchors(page).getByRole("navigation", { name: "参考对象", exact: true }).getByRole("button", { name: /道具\s+原著棕色信封/ }).click();
  await editor(page).getByRole("textbox", { name: "参考说明", exact: true }).fill("子工程未保存的私有草稿，源改版后仍保留。");
  const sourceNote = (await snapshot(api, parent.project.id)).entities.find((entity: any) => entity.id === parent.novel.sourceNoteId);
  await command(api, parent.project, "entity.update", { id: sourceNote.id, title: `${sourceNote.title} · 原文复核`, content: sourceNote.content }, [sourceNote.id], { [sourceNote.id]: sourceNote.revision });
  const wireCount = wires().length; let runtimePosts = 0;
  page.on("request", request => { if (request.method() === "POST" && /\/runtime\/runs$/.test(new URL(request.url()).pathname)) runtimePosts++; });
  await anchors(page).getByRole("button", { name: "刷新资料", exact: true }).click();
  await expect(origins(page)).toContainText("来源需重新核对");
  await expect(editor(page).getByRole("textbox", { name: "参考说明", exact: true })).toHaveValue("子工程未保存的私有草稿，源改版后仍保留。");
  await expect(origins(page).getByRole("button", { name: "关联为本集道具候选", exact: true })).toBeDisabled();
  await page.screenshot({ path: test.info().outputPath("stale-source-keeps-child-draft.png"), fullPage: true });
  await selectShot(page, shots.shotA); await activateContextItem(page, shots.shotA, "生成");
  await expect(page.getByRole("region", { name: "Notifications alt+T" })).toContainText(/道具|来源|原著|核对/);
  expect(await imageRuns(api, child.project)).toEqual([]); expect(runtimePosts).toBe(0); expect(wires()).toHaveLength(wireCount);
  await openBook(page, parent, "全书资料");
  const materials = book(page).getByRole("region", { name: "正史道具与制作参考", exact: true });
  await materials.getByRole("button", { name: "核对并更新道具来源", exact: true }).click(); await expect(materials).toContainText("已关联道具 原著棕色信封");
  await openSources(page, child);
  const source = origins(page).getByRole("region", { name: "原著道具 原著棕色信封", exact: true });
  await expect(source).toContainText("当前来源已核对");
  await source.getByLabel("原著图片候选 原著棕色信封", { exact: true }).selectOption(parent.parentTake.id);
  await source.getByRole("button", { name: "关联为本集道具候选", exact: true }).click(); await expect(anchors(page).getByRole("status")).toContainText("本集候选");
  const refreshed = await snapshot(api, child.project.id), candidates = refreshed.takes.filter((take: any) => take.entityId === reused.prop.id);
  expect(candidates).toHaveLength(2); expect(candidates.find((take: any) => take.id === reused.candidate.id).selected).toBe(true); expect(candidates.find((take: any) => take.id !== reused.candidate.id)).toMatchObject({ assetId: parent.asset.id, selected: false });
  expect(refreshed.entities.find((entity: any) => entity.id === reused.prop.id).content).toBe("本集已保存的手工说明，不跟随父道具正文覆盖。");
  expect(refreshed.referenceBindings.find((value: any) => value.id === binding.id)).toEqual(binding); expect(refreshed.scripts.find((value: any) => value.id === doc.id)).toEqual(structured);
  expect(runtimePosts).toBe(0); expect(wires()).toHaveLength(wireCount);
  await page.screenshot({ path: test.info().outputPath("explicit-source-refresh-keeps-adoption.png"), fullPage: true });
  await test.info().attach("structured-and-stale-original.json", { body: JSON.stringify({ parentProjectId: parent.project.id, childProjectId: child.project.id, linkId: child.link.id, childDocumentId: doc.id, originalSourceNoteRevision: sourceNote.revision, updatedSourceNoteRevision: sourceNote.revision + 1, childCandidateIds: candidates.map((take: any) => take.id), selectedTakeId: reused.candidate.id, originalBindingId: binding.id, runtimePosts, wireCount }), contentType: "application/json" });
});
