import { createHash, randomUUID } from "node:crypto";
import { existsSync, readFileSync, readdirSync, renameSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { buildNovelChunks, parseNovelSource } from "../web/lib/orafo/novel-source";
import { buildNovelCanon, type NovelAnalysis } from "../web/lib/orafo/novel-adaptation";
import { NOVEL_RECORD_TAG, novelRecordId, type NovelScope } from "../web/lib/orafo/novel-store";
import { activateContextItem, card, selectCard, solidPng } from "./helpers";

// Real isolated PG + HTTP API + Runtime Activities. Only the Seedream HTTP
// supplier is deterministic and local. No business response is fulfilled here.
const BASE = "http://127.0.0.1:5276";
const EVIDENCE = resolve(".local/integration-verification/g3b/browser");
const ACCOUNT = { name: "G3b隔离验收", password: "g3b-isolated-only-password" };
const sha = (value: string | Buffer) => createHash("sha256").update(value).digest("hex");
const panel = (page: Page) => page.getByRole("region", { name: "创作参考", exact: true });
const referenceEditor = (page: Page) => panel(page).getByRole("region", { name: "版本引用", exact: true });
const shotPanel = (page: Page) => panel(page).getByRole("region", { name: "本镜道具参考", exact: true });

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
const snapshot = (api: APIRequestContext, projectId: string) => call(api, `/projects/${projectId}`);
async function imageRuns(api: APIRequestContext, project: any) {
  const result = await call(api, `/runtime/runs?${new URLSearchParams({ projectId: project.id, branchId: project.branchId })}`);
  return result.runs.filter((run: any) => run.modality === "image");
}
function wires(): { name: string; body: unknown }[] {
  return readdirSync(EVIDENCE).filter(name => /^wire-\d+\.json$/.test(name)).sort((a, b) => Number(a.match(/\d+/)![0]) - Number(b.match(/\d+/)![0])).map(name => ({ name, body: JSON.parse(readFileSync(resolve(EVIDENCE, name), "utf8")) }));
}
function imageDigests(value: unknown): string[] {
  if (typeof value === "string") { const data = value.match(/^data:image\/(?:png|jpeg);base64,(.+)$/s); return data ? [sha(Buffer.from(data[1], "base64"))] : []; }
  if (Array.isArray(value)) return value.flatMap(imageDigests);
  return value && typeof value === "object" ? Object.values(value).flatMap(imageDigests) : [];
}

// Persist the real source/canon envelopes through original entity commands.
// Prop entities and all selections/bindings are deliberately left to the UI.
async function seedNovel(api: APIRequestContext, project: any, scriptId: string) {
  const scope: NovelScope = { projectId: project.id, branchId: project.branchId, scriptId };
  const source = await parseNovelSource("第一章 送信\n她把棕色信封放在桌上，三角形邮戳朝向门口。", { fileName: "G3b原著.txt" });
  const chunks = buildNovelChunks(source, { maxScalars: 1800, maxUtf8Bytes: 7500 });
  expect(chunks).toHaveLength(1);
  const start = source.normalizedText.indexOf("棕色信封"), entityId = `${chunks[0].id}:e:envelope`;
  const analyses: NovelAnalysis[] = [{ sourceHash: source.normalizedHash, chapterRevision: source.chapterRevision, chunkId: chunks[0].id, summary: "送信人放下有三角形邮戳的信封。", entities: [{ id: entityId, kind: "prop", name: "正史棕色信封", aliases: [], description: "棕色信封，三角形邮戳朝向门口。", evidence: [{ start, end: start + 4, quote: "棕色信封" }] }], events: [], questions: [] }];
  const canon = buildNovelCanon(source, chunks, analyses, { summary: "送信人把棕色信封留在桌上。", coveredChunkIds: chunks.map(chunk => chunk.id) });
  async function note(kind: string, key: string, value: unknown) {
    const id = await novelRecordId(scope, kind, key);
    await command(api, project, "entity.create", { id, type: "note", title: `小说 · ${kind} · ${key}`.slice(0, 120), content: JSON.stringify({ format: NOVEL_RECORD_TAG, scope, kind, key, value }), properties: { tags: [NOVEL_RECORD_TAG] }, x: -100000, y: -100000 }, [id]);
    const saved = await snapshot(api, project.id);
    for (const item of saved.boardItems.filter((item: any) => item.entityId === id)) await command(api, project, "board.item.delete", { id: item.id }, [id], { [item.id]: item.revision });
    return id;
  }
  async function blob(kind: string, value: unknown) {
    const text = JSON.stringify(value), digest = sha(text), key = `${kind}:${digest}:0`;
    await note("blob-part", key, { text, digest });
    return note(kind, "active", { version: 1, digest, parts: [{ key, digest }] });
  }
  const sourceNoteId = await blob("source", source), canonNoteId = await blob("canon", canon);
  const reviewNoteId = await note("canon-review", "active", { hash: sha(JSON.stringify(canon)), reviewedAt: new Date().toISOString() });
  return { scope, source, canon, canonEntityId: entityId, sourceNoteId, canonNoteId, reviewNoteId };
}

async function newFixture(page: Page, api: APIRequestContext) {
  const name = `G3b道具整合-${randomUUID().slice(0, 8)}`;
  const project = await call(api, "/projects", "POST", { name, kind: "blank", description: "原著道具与指定镜头真实整链" });
  expect((await snapshot(api, project.id)).referenceBindings).toEqual([]);
  const scriptId = randomUUID(), shotA = randomUUID(), shotB = randomUUID(), sourceEntityId = randomUUID();
  await command(api, project, "entity.create", { id: scriptId, type: "script", title: name, content: "她把信封放在桌上。", properties: {}, x: 80, y: 80 }, [scriptId]);
  for (const [id, title, x] of [[shotA, "指定镜头A", 450], [shotB, "未关联镜头B", 800]] as const) await command(api, project, "entity.create", { id, type: "shot", title, content: title === "指定镜头A" ? "桌面上的棕色信封，保留三角形邮戳。" : "窗边空椅，无道具引用。", properties: { durationSeconds: 4 }, x, y: 100 }, [id]);
  await command(api, project, "entity.create", { id: sourceEntityId, type: "design", title: "同工程原件图片", content: "真实本地PNG原件。", properties: { width: 1080, height: 1080, background: "#171d1b", elements: [] }, x: 1150, y: 100 }, [sourceEntityId]);
  const bytes = solidPng(64, 40), session = await (await api.get("/api/v1/auth/session")).json();
  const upload = await api.post(`/api/v1/projects/${project.id}/assets`, { headers: { Origin: BASE, "X-CSRF-Token": session.csrfToken, "Idempotency-Key": randomUUID() }, multipart: { file: { name: "g3b-original-prop.png", mimeType: "image/png", buffer: bytes }, branchId: project.branchId, entityId: sourceEntityId } });
  expect(upload.ok(), await upload.text()).toBe(true);
  const uploaded = await upload.json(); expect(uploaded.take.selected).toBe(false); expect(uploaded.asset.sha256).toBe(sha(bytes));
  const novel = await seedNovel(api, project, scriptId);
  const before = await snapshot(api, project.id);
  expect(before.entities.filter((entity: any) => entity.type === "prop")).toHaveLength(0);
  await page.goto(`/#editor/${project.id}`);
  await page.getByRole("button", { name, exact: true }).last().click();
  await page.getByRole("button", { name: "小说改编", exact: true }).click();
  await page.getByRole("button", { name: /^全书资料/ }).click();
  const materials = page.getByRole("region", { name: "正史道具与制作参考", exact: true });
  await expect(materials).toContainText("正史棕色信封");
  await materials.getByRole("button", { name: "建立正史道具", exact: true }).click();
  await expect(materials).toContainText("已关联道具 正史棕色信封");
  const created = await snapshot(api, project.id), prop = created.entities.find((entity: any) => entity.type === "prop");
  expect(prop.properties.novelCanonSources).toEqual([{ scope: novel.scope, sourceHash: novel.source.normalizedHash, chapterRevision: novel.source.chapterRevision, canonHash: sha(JSON.stringify(novel.canon)), canonEntityId: novel.canonEntityId, evidence: novel.canon.entities[0].evidence, basisRevisions: { [novel.sourceNoteId]: 1, [novel.canonNoteId]: 1, [novel.reviewNoteId]: 1 } }]);
  await materials.getByRole("button", { name: "打开道具参考 正史棕色信封", exact: true }).click();
  await expect(panel(page)).toBeVisible();
  return { project, scriptId, shotA, shotB, sourceEntityId, asset: uploaded.asset, sourceTake: uploaded.take, bytes, novel, prop, before };
}
type Fixture = Awaited<ReturnType<typeof newFixture>>;

async function reuseAndAdopt(page: Page, api: APIRequestContext, f: Fixture, loseResponse = false) {
  let originalCommand: any, posts = 0;
  if (loseResponse) await page.route(`**/projects/${f.project.id}/commands`, async route => {
    const body = route.request().postDataJSON();
    if (body?.type !== "take.reuse") return route.fallback();
    posts++; originalCommand = body;
    const actual = await route.fetch(); expect(actual.ok(), await actual.text()).toBe(true); await route.abort("failed");
  });
  await panel(page).getByLabel("选择已有参考素材", { exact: true }).selectOption(f.sourceTake.id);
  await panel(page).getByRole("button", { name: "关联为道具候选", exact: true }).click();
  if (loseResponse) {
    await expect(panel(page).getByRole("alert")).toContainText("结果待核对");
    const operations = panel(page).locator("details.anchor-operations");
    await operations.locator("summary").click();
    const receipt = page.waitForRequest(request => request.method() === "GET" && request.url().includes(`/commands/${originalCommand.commandId}/receipt`));
    await operations.locator("article").filter({ hasText: originalCommand.commandId.slice(0, 8) }).getByRole("button", { name: "查询原操作", exact: true }).click();
    await receipt; await expect(panel(page).getByRole("status")).toContainText("完整提交回执"); expect(posts).toBe(1);
  } else await expect(panel(page).getByRole("status")).toContainText("同一原件");
  const reused = await snapshot(api, f.project.id), candidate = reused.takes.find((take: any) => take.entityId === f.prop.id && take.assetId === f.asset.id);
  expect(candidate).toBeTruthy(); expect(candidate.id).not.toBe(f.sourceTake.id); expect(candidate.selected).toBe(false);
  expect(reused.assets.map((asset: any) => asset.id).sort()).toEqual(f.before.assets.map((asset: any) => asset.id).sort());
  expect(await imageRuns(api, f.project)).toEqual([]);
  await panel(page).getByRole("button", { name: "采用为参考素材", exact: true }).click();
  await expect(panel(page).getByRole("status")).toContainText("已采用为当前参考素材");
  const adopted = await snapshot(api, f.project.id);
  expect(adopted.takes.filter((take: any) => take.entityId === f.prop.id && take.selected).map((take: any) => take.id)).toEqual([candidate.id]);
  expect(adopted.takes.find((take: any) => take.id === f.sourceTake.id).selected).toBe(false);
  return { candidate, originalCommand };
}
async function bindToA(page: Page, api: APIRequestContext, f: Fixture, takeId: string) {
  const form = referenceEditor(page);
  await form.getByLabel("参考目标节点", { exact: true }).selectOption(f.shotA);
  await form.getByRole("combobox", { name: /^用途/ }).selectOption("object");
  await form.getByRole("combobox", { name: /^版本策略/ }).selectOption("fixed");
  await form.getByLabel("引用名称", { exact: true }).fill("仅镜头A的信封");
  await form.getByLabel("用途说明", { exact: true }).fill("人工核对邮戳与信封方向，用同一原件固定本道具参考。");
  await form.getByRole("button", { name: "确认保存引用", exact: true }).click();
  await expect(panel(page).getByRole("status")).toContainText("版本引用已保存");
  const saved = await snapshot(api, f.project.id), binding = saved.referenceBindings.find((binding: any) => binding.spec.name === "仅镜头A的信封");
  expect(binding.spec).toMatchObject({ sourceEntityId: f.prop.id, targetEntityId: f.shotA, role: "object", versionPolicy: "fixed", takeId, status: "confirmed", polarity: "include", range: { kind: "whole" } });
  expect(binding.sourceSnapshot.asset.id).toBe(f.asset.id); expect(binding.sourceSnapshot.asset.sha256).toBe(sha(f.bytes));
  expect(saved.referenceBindings.some((binding: any) => binding.spec.targetEntityId === f.shotB)).toBe(false);
  return binding;
}
async function selectShot(page: Page, f: Fixture) {
  await page.getByRole("tab", { name: "工作流", exact: true }).click();
  await selectCard(page, f.shotA);
  await expect(card(page, f.shotA)).toHaveClass(/free-node-selected/);
}
async function sendOneQuotedImage(page: Page, api: APIRequestContext, f: Fixture, expectedReferenceCount = 1) {
  await page.getByRole("tab", { name: "工作流", exact: true }).click();
  // The ordinary original image card owns image quantity settings. The target
  // remains a real shot: its bottom composer is intentionally still video.
  await selectCard(page, f.sourceEntityId);
  const imageNode = page.locator('section.node-prompt[data-studio="image"]');
  await imageNode.getByRole("button", { name: /^画面设置，/ }).click();
  await page.getByRole("group", { name: "生成数量", exact: true }).getByRole("button", { name: "1张", exact: true }).click();
  await page.keyboard.press("Escape");
  await expect(imageNode.getByRole("button", { name: /^发送，本次 / })).toBeEnabled();
  const quoted = page.waitForResponse(response => { if (response.request().method() !== "POST" || !new URL(response.url()).pathname.endsWith("/billing/quote") || !response.ok()) return false; const items = response.request().postDataJSON()?.items; return items?.length === 1 && items[0].modality === "image" && items[0].calls === 1 && (items[0].referenceImages ?? 0) === expectedReferenceCount; });
  await selectShot(page, f);
  const quoteResponse = await quoted, quoteItems = quoteResponse.request().postDataJSON().items, quoteResult = await quoteResponse.json();
  expect(quoteResult.credits).toBeGreaterThan(0);
  await expect(page.locator('section.node-prompt[data-studio="video"]')).toBeVisible();
  await page.getByRole("tab", { name: "本镜道具参考", exact: true }).click();
  await expect(shotPanel(page)).toContainText("指定镜头A");
  await selectShot(page, f);
  const original = page.waitForRequest(request => request.method() === "POST" && /\/runtime\/runs$/.test(new URL(request.url()).pathname));
  await activateContextItem(page, f.shotA, "生成");
  const request = await original;
  const body = request.postDataJSON(); expect(body.targetObjectId).toBe(f.shotA);
  try {
    await expect.poll(async () => (await imageRuns(api, f.project)).filter((run: any) => run.state === "succeeded").length, { timeout: 30_000 }).toBe(1);
  } catch (error) {
    await test.info().attach("runtime-wait-diagnostics.json", { body: JSON.stringify({ project: f.project, request: body, runs: await imageRuns(api, f.project), snapshot: await snapshot(api, f.project.id) }), contentType: "application/json" });
    throw error;
  }
  await expect.poll(async () => (await snapshot(api, f.project.id)).takes.filter((take: any) => take.entityId === f.shotA).length).toBe(1);
  return { request: body, quote: { items: quoteItems, result: quoteResult } };
}

test.beforeEach(async ({ context }, info) => {
  test.skip(info.project.use.baseURL !== BASE, "Requires the dedicated prop-reference.integration.config.ts and isolated native fixture.");
  const fixture = JSON.parse(readFileSync(resolve(EVIDENCE, "ready.json"), "utf8"));
  expect(fixture.api).toBe("http://127.0.0.1:8876"); expect(fixture.isolatedSchema).toBe(true); expect(fixture.schema).toMatch(/^[a-z][a-z0-9_]+$/);
  const setup = await context.request.post("/api/v1/auth/setup", { headers: { Origin: BASE }, data: ACCOUNT });
  if (setup.status() === 409) expect((await context.request.post("/api/v1/auth/login", { headers: { Origin: BASE }, data: ACCOUNT })).ok()).toBe(true);
  else expect(setup.status()).toBe(201);
});

test("reviewed novel prop → same original Asset candidate → human adoption → shot-only fixed reference → actual Runtime provider bytes", async ({ page, context }) => {
  const f = await newFixture(page, context.request), { candidate } = await reuseAndAdopt(page, context.request, f);
  const binding = await bindToA(page, context.request, f, candidate.id), beforeWire = wires().length;
  let originalImageRequest: any, imagePosts = 0;
  const clientRunReads: string[] = [];
  page.on("request", request => { if (request.method() === "GET" && /\/runtime\/runs\/[a-f0-9-]+$/.test(new URL(request.url()).pathname)) clientRunReads.push(new URL(request.url()).pathname.split("/").at(-1)!); });
  await page.route("**/runtime/runs", async route => {
    if (route.request().method() !== "POST") return route.fallback();
    const body = route.request().postDataJSON();
    if (body?.modality !== "image") return route.fallback();
    imagePosts++; originalImageRequest = body;
    // The actual API accepts the original Run; only its successful response is
    // lost. No business result is fulfilled or replaced by a browser fixture.
    const accepted = await route.fetch(); expect(accepted.status(), await accepted.text()).toBe(202);
    await route.abort("failed");
  });
  const { request, quote } = await sendOneQuotedImage(page, context.request, f);
  expect(originalImageRequest.id).toBe(request.id);
  await expect.poll(() => clientRunReads.includes(request.id)).toBe(true);
  expect(imagePosts).toBe(1);
  expect(request.referenceAssetIds).toEqual([f.asset.id]);
  expect(request.referenceFence.target).toMatchObject({ entityId: f.shotA, propBindings: [{ bindingId: binding.id, bindingRevision: binding.revision }] });
  await expect.poll(() => wires().length).toBe(beforeWire + 1);
  expect(imageDigests(wires()[beforeWire].body)).toEqual([sha(f.bytes)]);
  const after = await snapshot(context.request, f.project.id), output = after.takes.find((take: any) => take.entityId === f.shotA);
  expect(output.selected).toBe(false); expect(after.takes.filter((take: any) => take.entityId === f.shotB)).toEqual([]);
  expect(after.entities.find((entity: any) => entity.id === f.shotB)).toEqual(f.before.entities.find((entity: any) => entity.id === f.shotB));
  expect(after.assets.filter((asset: any) => asset.id === f.asset.id)).toHaveLength(1);
  expect(after.assets.filter((asset: any) => asset.sha256 === sha(f.bytes))).toHaveLength(1);
  expect(after.takes.find((take: any) => take.id === candidate.id).assetId).toBe(f.asset.id);
  await page.getByRole("tab", { name: "项目素材", exact: true }).click();
  await expect(page.locator(`img[src*="${output.assetId}"]`).first()).toBeVisible();
  const posts: { path: string; body: any }[] = [];
  page.on("request", request => { if (request.method() === "POST") posts.push({ path: new URL(request.url()).pathname, body: request.postDataJSON() }); });
  await page.reload(); await selectShot(page, f);
  await expect.poll(() => posts.some(post => post.path.endsWith("/billing/quote") && JSON.stringify(post.body.items) === JSON.stringify(quote.items))).toBe(true);
  expect(posts.filter(post => !post.path.endsWith("/billing/quote"))).toEqual([]);
  // Startup may quote the temporary default count before the saved count=1
  // is loaded. Every observed POST is still the original read-only quote API;
  // the final selected-shot quote must match the original image/ref plan.
  for (const post of posts) for (const item of post.body.items) {
    expect(item.modality).toBe("image"); expect([1, 2]).toContain(item.calls); expect([0, 1]).toContain(item.referenceImages ?? 0);
    expect(item.model).toBe(quote.items[0].model);
  }
  const postCountBeforeReferences = posts.length;
  await page.getByRole("tab", { name: "本镜道具参考", exact: true }).click();
  await expect(shotPanel(page)).toContainText(candidate.id); await expect(shotPanel(page)).toContainText(f.asset.id); await expect(shotPanel(page)).toContainText(sha(f.bytes));
  expect(posts).toHaveLength(postCountBeforeReferences); expect(wires()).toHaveLength(beforeWire + 1); expect(imagePosts).toBe(1);
  const recalled = await snapshot(context.request, f.project.id);
  expect(recalled.project.revision).toBe(after.project.revision);
  expect(recalled.entities.map((entity: any) => ({ id: entity.id, revision: entity.revision }))).toEqual(after.entities.map((entity: any) => ({ id: entity.id, revision: entity.revision })));
  expect(recalled.takes).toEqual(after.takes); expect(recalled.assets).toEqual(after.assets); expect(recalled.referenceBindings).toEqual(after.referenceBindings);
  await page.screenshot({ path: test.info().outputPath("fixed-prop-reference-recalled.png"), fullPage: true });
  await test.info().attach("original-identities.json", { body: JSON.stringify({ projectId: f.project.id, scriptId: f.scriptId, canonEntityId: f.novel.canonEntityId, propId: f.prop.id, sourceAssetId: f.asset.id, sourceTakeId: f.sourceTake.id, propCandidateTakeId: candidate.id, bindingId: binding.id, shotA: f.shotA, shotB: f.shotB, outputTakeId: output.id, runtimeRequest: request, quoteAtGeneration: quote, readonlyQuotePostsAfterReload: posts, imagePostCount: imagePosts, successfulOriginalResponseLost: true, clientRunReads, supplierWire: wires()[beforeWire].name }), contentType: "application/json" });
});

test("lost reuse response uses original receipt; changed or deleted prop blocks prepare until explicit target-side removal", async ({ page, context }) => {
  const f = await newFixture(page, context.request), { candidate, originalCommand } = await reuseAndAdopt(page, context.request, f, true);
  const binding = await bindToA(page, context.request, f, candidate.id);
  let saved = await snapshot(context.request, f.project.id), prop = saved.entities.find((entity: any) => entity.id === f.prop.id);
  await command(context.request, f.project, "entity.update", { id: prop.id, content: "人工新版本，邮戳方向已经变化。" }, [prop.id], { [prop.id]: prop.revision });
  const writes: string[] = []; page.on("request", request => { if (request.method() === "POST" && /\/runtime\/runs$/.test(new URL(request.url()).pathname)) writes.push(request.url()); });
  await page.reload(); await selectShot(page, f);
  await activateContextItem(page, f.shotA, "生成");
  await expect(page.getByRole("region", { name: "Notifications alt+T" })).toContainText(/道具.*(?:版本|来源|变化|核对)|(?:版本|来源|变化).*道具/);
  expect(await imageRuns(context.request, f.project)).toEqual([]);
  const otherPropId = randomUUID();
  await command(context.request, f.project, "entity.create", { id: otherPropId, type: "prop", title: "另一个道具Q", content: "Q自己的说明，不能借给P。", properties: {}, x: 1400, y: 400 }, [otherPropId]);
  await page.getByRole("tab", { name: "本镜道具参考", exact: true }).click();
  await shotPanel(page).getByRole("button", { name: "核对道具 正史棕色信封", exact: true }).click();
  const heldEditor = panel(page).getByRole("region", { name: "道具资料", exact: true });
  await heldEditor.getByRole("textbox", { name: "参考说明", exact: true }).fill("P未保存的原始草稿必须保留。");
  saved = await snapshot(context.request, f.project.id); prop = saved.entities.find((entity: any) => entity.id === f.prop.id);
  const session = await (await context.request.get("/api/v1/auth/session")).json(), deleteId = randomUUID();
  const protectedDelete = await context.request.post(`/api/v1/projects/${f.project.id}/commands`, { headers: { Origin: BASE, "X-CSRF-Token": session.csrfToken }, data: { schemaVersion: 1, commandId: deleteId, correlationId: deleteId, type: "entity.delete", workspaceId: session.workspace.id, projectId: f.project.id, branchId: f.project.branchId, actor: { kind: "user", id: session.user.id }, scope: { entityIds: [prop.id] }, expectedRevisions: { [prop.id]: prop.revision }, payload: { id: prop.id } } });
  expect(protectedDelete.status()).toBe(409); expect(JSON.stringify(await protectedDelete.json())).toContain("resource_in_use");
  saved = await snapshot(context.request, f.project.id); prop = saved.entities.find((entity: any) => entity.id === f.prop.id);
  // Explicit opt-in storage-fault injection, not the normal protected delete
  // path. The isolated fixture removes only P's rows, preserving the original
  // image Asset/source Take and the target binding for missing-source recovery.
  const fault = { id: randomUUID(), workspaceId: session.workspace.id, projectId: f.project.id, branchId: f.project.branchId, entityId: prop.id, expectedRevision: prop.revision };
  const stagedFault = resolve(EVIDENCE, `remove-prop-fault-${fault.id}.tmp`);
  writeFileSync(stagedFault, JSON.stringify(fault), "utf8");
  renameSync(stagedFault, resolve(EVIDENCE, "remove-prop-fault.json"));
  const faultPath = resolve(EVIDENCE, `remove-prop-fault-${fault.id}.json`);
  await expect.poll(() => { if (!existsSync(faultPath)) return false; try { const acknowledgement = JSON.parse(readFileSync(faultPath, "utf8")); return acknowledgement.storageFaultApplied === true && acknowledgement.id === fault.id && acknowledgement.entityId === prop.id; } catch { return false; } }).toBe(true);
  await panel(page).getByRole("button", { name: "刷新资料", exact: true }).click();
  await expect(panel(page).getByRole("alert").filter({ hasText: "已选参考来源不可用" })).toBeVisible();
  await expect(heldEditor.getByRole("heading", { name: "正史棕色信封", exact: true })).toBeVisible();
  await expect(heldEditor.getByRole("textbox", { name: "参考说明", exact: true })).toHaveValue("P未保存的原始草稿必须保留。");
  await expect(heldEditor.getByRole("textbox", { name: "参考说明", exact: true })).toBeDisabled();
  await expect(heldEditor.getByRole("button", { name: "保存说明", exact: true })).toBeDisabled();
  await expect(shotPanel(page)).toContainText("原道具来源已移除"); await expect(shotPanel(page)).toContainText(candidate.id);
  await shotPanel(page).getByRole("button", { name: "解除本镜引用 正史棕色信封", exact: true }).click();
  await expect(panel(page).getByRole("status")).toContainText("已解除本镜道具引用");
  saved = await snapshot(context.request, f.project.id);
  expect(saved.referenceBindings.find((item: any) => item.id === binding.id).spec.status).toBe("removed");
  expect(saved.entities.some((entity: any) => entity.id === f.prop.id)).toBe(false);
  expect(saved.assets.find((asset: any) => asset.id === f.asset.id).sha256).toBe(sha(f.bytes));
  expect(saved.takes.find((take: any) => take.id === f.sourceTake.id).assetId).toBe(f.asset.id);
  expect(writes).toEqual([]); expect(await imageRuns(context.request, f.project)).toEqual([]);
  await panel(page).getByRole("navigation", { name: "参考对象", exact: true }).getByRole("button", { name: /另一个道具Q/ }).click();
  await expect(heldEditor.getByRole("heading", { name: "另一个道具Q", exact: true })).toBeVisible();
  await expect(heldEditor.getByRole("textbox", { name: "参考说明", exact: true })).toHaveValue("Q自己的说明，不能借给P。");
  await expect(heldEditor.getByRole("textbox", { name: "参考说明", exact: true })).toBeEnabled();
  const beforeWire = wires().length;
  const { request: fresh } = await sendOneQuotedImage(page, context.request, f, 0);
  expect(fresh.referenceAssetIds ?? []).toEqual([]); expect(fresh.referenceFence.target.propBindings).toEqual([]);
  await expect.poll(() => wires().length).toBe(beforeWire + 1); expect(imageDigests(wires()[beforeWire].body)).toEqual([]);
  await test.info().attach("unknown-and-removal.json", { body: JSON.stringify({ projectId: f.project.id, originalReuseCommandId: originalCommand.commandId, originalTakeId: candidate.id, originalAssetId: f.asset.id, removedBindingId: binding.id, normalDeleteProtected: true, missingSourceWasExplicitStorageFault: fault, freshRuntimeRequest: fresh }), contentType: "application/json" });
});
