import { createHash, randomUUID } from "node:crypto";
import { readFileSync, readdirSync } from "node:fs";
import { readFile } from "node:fs/promises";
import { resolve } from "node:path";
import { crc32, inflateRawSync } from "node:zlib";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { solidPng } from "./helpers";

// Ordinary creator UI, original PG/HTTP/Meter/Canvas, and real PNG/ZIP bytes.
// The only substituted boundary is the isolated loopback image supplier.
const BASE = "http://127.0.0.1:5278";
const EVIDENCE = resolve(process.env.ORAFO_PRODUCT_VISUAL_BROWSER_EVIDENCE ?? ".local/integration-verification/product-visual/browser");
const ACCOUNT = { name: "商品视觉隔离验收", password: "product-visual-isolated-only-password" };
const COPY = "杯中有光，留住此刻";
const CAPACITY = "350 mL";
const sha = (value: Buffer | string) => createHash("sha256").update(value).digest("hex");
const work = (page: Page) => page.getByRole("dialog", { name: "商品视觉包", exact: true });
const source = (page: Page) => work(page).getByRole("region", { name: "商品原件与事实", exact: true });
const section = (page: Page, title: string) => work(page).locator("section.pv-section").filter({ has: page.getByRole("heading", { name: title, exact: true }) });
const confirm = (page: Page) => work(page).getByRole("region", { name: "本次原操作确认", exact: true });
const sizes = [ { key: "square", label: "方图 · 1080 × 1080", width: 1080, height: 1080 }, { key: "portrait", label: "竖图 · 1080 × 1350", width: 1080, height: 1350 }, { key: "landscape", label: "横图 · 1920 × 1080", width: 1920, height: 1080 } ];
async function get(api: APIRequestContext, path: string) {
  const response = await api.get(`/api/v1${path}`);
  expect(response.ok(), `GET ${path}: ${response.status()} ${await response.text()}`).toBe(true);
  return response.json();
}
const snapshot = (api: APIRequestContext, project: any) => get(api, `/projects/${project.id}?branchId=${project.branchId}`);
const history = (api: APIRequestContext, project: any) => get(api, `/projects/${project.id}/product-visual-methods/invocations?branchId=${project.branchId}`);
const view = (api: APIRequestContext, project: any, id: string) => get(api, `/projects/${project.id}/product-visual-methods/invocations/${id}?branchId=${project.branchId}`);
const runs = async (api: APIRequestContext, project: any) => (await get(api, `/runtime/runs?projectId=${project.id}&branchId=${project.branchId}`)).runs;
async function credits(api: APIRequestContext) {
  const account = await get(api, "/billing");
  return { balance: account.balance, subscriptionCredits: account.subscriptionCredits, topupCredits: account.topupCredits, allowanceCredits: account.allowanceCredits, orders: account.orders };
}
function wires() {
  return readdirSync(EVIDENCE).filter(name => /^wire-\d+\.json$/.test(name)).sort((a, b) => Number(a.match(/\d+/)![0]) - Number(b.match(/\d+/)![0])).map(name => ({ name, body: JSON.parse(readFileSync(resolve(EVIDENCE, name), "utf8")) }));
}
function pngSize(bytes: Buffer) {
  expect(bytes.subarray(0, 8)).toEqual(Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]));
  expect(bytes.toString("ascii", 12, 16)).toBe("IHDR");
  return { width: bytes.readUInt32BE(16), height: bytes.readUInt32BE(20) };
}
/** Read real central-directory entries, including streaming ZIP data descriptors. */
function unzip(bytes: Buffer): Map<string, Buffer> {
  const end = bytes.lastIndexOf(Buffer.from([0x50, 0x4b, 0x05, 0x06]));
  expect(end).toBeGreaterThanOrEqual(0); expect(end + 22).toBeLessThanOrEqual(bytes.length);
  const count = bytes.readUInt16LE(end + 10); expect(count).toBeGreaterThan(0); expect(count).toBeLessThan(1000);
  let offset = bytes.readUInt32LE(end + 16), total = 0;
  const entries = new Map<string, Buffer>();
  for (let index = 0; index < count; index++) {
    expect(bytes.readUInt32LE(offset)).toBe(0x02014b50);
    const method = bytes.readUInt16LE(offset + 10), checksum = bytes.readUInt32LE(offset + 16), compressed = bytes.readUInt32LE(offset + 20), length = bytes.readUInt32LE(offset + 24);
    const nameLength = bytes.readUInt16LE(offset + 28), extraLength = bytes.readUInt16LE(offset + 30), commentLength = bytes.readUInt16LE(offset + 32), local = bytes.readUInt32LE(offset + 42);
    const name = bytes.toString("utf8", offset + 46, offset + 46 + nameLength);
    expect(name).not.toMatch(/(^\/|\\|(?:^|\/)\.\.(?:\/|$))/); expect(entries.has(name)).toBe(false);
    expect(length).toBeLessThanOrEqual(100_000_000); total += length; expect(total).toBeLessThanOrEqual(128_000_000);
    expect(bytes.readUInt32LE(local)).toBe(0x04034b50);
    const start = local + 30 + bytes.readUInt16LE(local + 26) + bytes.readUInt16LE(local + 28);
    expect(start + compressed).toBeLessThanOrEqual(bytes.length);
    const packed = bytes.subarray(start, start + compressed);
    expect([0, 8]).toContain(method);
    const raw = method === 0 ? Buffer.from(packed) : inflateRawSync(packed, { maxOutputLength: Math.max(1, length) });
    expect(raw.length).toBe(length); expect(crc32(raw)).toBe(checksum);
    entries.set(name, raw); offset += 46 + nameLength + extraLength + commentLength;
  }
  return entries;
}
async function newImageProject(page: Page, api: APIRequestContext, title: string) {
  await page.goto("/");
  await page.getByRole("button", { name: "新建创作", exact: true }).first().click();
  const dialog = page.getByRole("dialog", { name: "新建", exact: true });
  await dialog.getByRole("tab", { name: "图片", exact: true }).click();
  await dialog.getByLabel("项目名称", { exact: true }).fill(title);
  await dialog.getByRole("button", { name: "进入创作工作台", exact: true }).click();
  await expect(page).toHaveURL(/#editor\/[a-f0-9-]{36}$/);
  const id = new URL(page.url()).hash.replace("#editor/", "");
  const saved = await get(api, `/projects/${id}`);
  expect(saved.project.kind).toBe("visual");
  expect(await runs(api, saved.project)).toHaveLength(0);
  return saved.project;
}
async function openSkill(page: Page, project: any, purpose: string) {
  await page.goto("/#skill/product-ad");
  await expect(page.getByRole("heading", { name: "商品展示", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "使用此 Skill", exact: true }).click();
  const use = page.getByRole("dialog", { name: "用于你的创作", exact: true });
  await use.locator("textarea").fill(purpose);
  await use.getByRole("button", { name: "选择工程并使用", exact: true }).click();
  const choice = page.getByRole("dialog", { name: "选择商品视觉工程", exact: true });
  await expect(choice.getByRole("combobox").locator(`option[value="${project.id}"]`)).toHaveCount(1);
  await choice.getByRole("combobox").selectOption(project.id);
  await choice.getByRole("button", { name: "打开商品视觉工作区", exact: true }).click();
  await expect(work(page)).toBeVisible();
  await expect(work(page)).toContainText("固定画板：可用");
  await expect(work(page).getByRole("button", { name: "刷新制作记录", exact: true })).toBeEnabled();
}
async function reopen(page: Page, project: any) {
  await page.goto(`/#editor/${project.id}`);
  await page.getByRole("button", { name: "商品视觉包", exact: true }).click();
  await expect(work(page)).toBeVisible();
  await expect(work(page).getByRole("button", { name: "刷新制作记录", exact: true })).toBeEnabled();
}
async function refresh(page: Page) {
  await work(page).getByRole("button", { name: "刷新制作记录", exact: true }).click();
  await expect(work(page).getByRole("button", { name: "刷新制作记录", exact: true })).toBeEnabled();
}
async function installed(page: Page) {
  const method = section(page, "原方法与固定版本");
  for (const action of ["预览安装", "预览启用"]) {
    await method.getByRole("button", { name: action, exact: true }).click();
    await expect(confirm(page)).toBeVisible();
    await expect(confirm(page)).toContainText("orafo.product-visual@1.0.0");
    await confirm(page).getByRole("button", { name: "明确确认方法变更", exact: true }).click();
    await expect(confirm(page)).toHaveCount(0);
  }
  await expect(method.getByRole("button", { name: "预览停用", exact: true })).toBeEnabled();
}
async function productSource(page: Page, api: APIRequestContext, project: any, reuseIntoAnotherProduct = false, existing?: { takeId: string; assetId: string; productId: string; original: Buffer }): Promise<{ productId: string; title: string; original: Buffer; takeId: string; assetId: string; originalSha256: string }> {
  const panel = source(page), title = `合成原件杯子-${randomUUID().slice(0, 7)}`, original = existing?.original ?? solidPng(64, 40);
  await panel.getByLabel("新商品名称", { exact: true }).fill(title);
  await panel.getByRole("button", { name: "建立原生商品", exact: true }).click();
  await expect(panel.getByRole("combobox", { name: "已有原生商品", exact: true })).not.toHaveValue("");
  if (existing) await expect(panel.getByRole("combobox", { name: "已有原生商品", exact: true })).not.toHaveValue(existing.productId);
  const productId = await panel.getByRole("combobox", { name: "已有原生商品", exact: true }).inputValue();
  let beforeReuseAssets: unknown;
  if (existing) {
    beforeReuseAssets = (await snapshot(api, project)).assets;
    await panel.getByRole("combobox", { name: "项目内原件", exact: true }).selectOption(existing.takeId);
    await panel.getByRole("button", { name: "关联为商品候选", exact: true }).click();
    await expect(panel).toContainText("已关联同一原件为商品候选，仍需你明确采用");
  } else {
    await panel.getByLabel("上传这件商品的实际原图", { exact: true }).setInputFiles({ name: "product-original.png", mimeType: "image/png", buffer: original });
    await expect(panel).toContainText("原图已成为候选");
  }
  let saved = await snapshot(api, project);
  const candidate = saved.takes.find((row: any) => row.entityId === productId);
  expect(candidate.selected).toBe(false); expect(candidate.status).not.toBe("accepted");
  const asset = saved.assets.find((row: any) => row.id === candidate.assetId);
  expect(asset.sha256).toBe(sha(original));
  if (existing) {
    expect(saved.assets).toEqual(beforeReuseAssets); expect(asset.id).toBe(existing.assetId); expect(candidate.id).not.toBe(existing.takeId);
    expect(candidate.provenance).toMatchObject({ origin: "existing_asset_reuse", sourceEntityId: existing.productId, sourceTakeId: existing.takeId, sourceAssetId: existing.assetId, sourceSha256: sha(original) });
    for (const key of ["runId", "approved", "filmImageReviews", "filmProjectionVersion"]) expect(candidate.provenance).not.toHaveProperty(key);
    expect(saved.takes.find((row: any) => row.id === existing.takeId).selected).toBe(true);
    await test.info().attach("same-asset-unadopted-product-candidate.json", { body: JSON.stringify({ source: existing, targetProductId: productId, candidate, asset, assetCount: saved.assets.length, newAssetCount: 0 }, (_key, value) => value?.type === "Buffer" ? "original PNG attached separately" : value), contentType: "application/json" });
  }
  await panel.getByRole("button", { name: "明确采用这张原件", exact: true }).click();
  await expect(panel).toContainText("已人工采用的原件");
  const identity = panel.getByRole("group", { name: "商品身份与功能事实", exact: true });
  await identity.getByRole("combobox").nth(1).selectOption("known"); // Original identity definitions: model, capacity, shape, dimensions, function.
  await identity.getByLabel("具体事实", { exact: true }).fill(CAPACITY);
  await identity.getByRole("combobox").last().selectOption("recorded");
  await identity.getByRole("textbox", { name: "依据说明", exact: true }).fill("合成用例明确记录容量；没有把未知型号、形体、功能或尺寸补成事实。");
  await panel.getByLabel("本次资料确认说明", { exact: true }).fill("逐项查看固定原件后明确确认，仅用于隔离验收");
  await identity.getByRole("button", { name: "保存商品身份与功能事实", exact: true }).click();
  await expect(identity.getByRole("button", { name: "明确确认商品身份与功能事实", exact: true })).toBeEnabled();
  let details = await get(api, `/projects/${project.id}/entity-details/${productId}?branchId=${project.branchId}`);
  expect(details.decisions).toHaveLength(0); // Saving never confirms.
  await identity.getByRole("button", { name: "明确确认商品身份与功能事实", exact: true }).click();
  await expect(identity).toContainText("已有明确确认版本");
  const variant = panel.getByRole("group", { name: "材质与包装文字", exact: true });
  await variant.getByRole("combobox").nth(2).selectOption("none"); // Explicit human declaration, not a fixture/server default.
  await variant.getByRole("combobox").last().selectOption("recorded");
  await variant.getByRole("textbox", { name: "依据说明", exact: true }).fill("此合成原图是无文字矩形色块，明确没有包装文字；材质与表面保持未知。");
  await variant.getByRole("button", { name: "保存材质与包装文字", exact: true }).click();
  await expect(variant.getByRole("button", { name: "明确确认材质与包装文字", exact: true })).toBeEnabled();
  await variant.getByRole("button", { name: "明确确认材质与包装文字", exact: true }).click();
  await expect(variant).toContainText("已有明确确认版本");
  await panel.getByRole("button", { name: "核对这份商品来源", exact: true }).click();
  await expect(panel).toContainText("已核对真实商品原件与已确认资料版本");
  saved = await snapshot(api, project); details = await get(api, `/projects/${project.id}/entity-details/${productId}?branchId=${project.branchId}`);
  const identityVersion = details.versions.find((row: any) => row.id === details.documents.find((row: any) => row.kind === "identity").confirmedVersionId);
  const variantVersion = details.versions.find((row: any) => row.id === details.documents.find((row: any) => row.kind === "productVariant").confirmedVersionId);
  expect(identityVersion.body.fields.capacity).toEqual({ knowledge: "known", value: CAPACITY });
  expect(identityVersion.body.fields.model).toEqual({ knowledge: "unknown", value: "" });
  expect(variantVersion.body.fields.packagingText).toEqual({ knowledge: "none", value: "" });
  expect(saved.takes.find((row: any) => row.id === candidate.id).selected).toBe(true);
  expect(await runs(api, project)).toHaveLength(0);
  await test.info().attach("confirmed-original-facts.json", { body: JSON.stringify(details), contentType: "application/json" });
  if (reuseIntoAnotherProduct) {
    const sourceEntity = saved.entities.find((row: any) => row.id === productId), sourceTake = saved.takes.find((row: any) => row.id === candidate.id);
    const reused = await productSource(page, api, project, false, { productId, takeId: candidate.id, assetId: asset.id, original });
    const after = await snapshot(api, project), originalDetails = await get(api, `/projects/${project.id}/entity-details/${productId}?branchId=${project.branchId}`);
    expect(after.entities.find((row: any) => row.id === productId)).toEqual(sourceEntity);
    expect(after.takes.find((row: any) => row.id === candidate.id)).toEqual(sourceTake);
    expect(originalDetails).toEqual(details); expect(after.assets).toEqual(saved.assets);
    await test.info().attach("source-A-facts-and-adoption-preserved.json", { body: JSON.stringify({ productId, sourceEntity, sourceTake, details: originalDetails, targetProductId: reused.productId, sameAssetId: asset.id, originalSha256: sha(original), originalAssetCount: saved.assets.length, finalAssetCount: after.assets.length }), contentType: "application/json" });
    return reused;
  }
  return { productId, title, original, takeId: candidate.id, assetId: asset.id, originalSha256: sha(original) };
}
async function preparePlan(page: Page, purpose: string) {
  await work(page).getByRole("textbox", { name: "用途", exact: true }).fill(purpose);
  await work(page).getByLabel("外置文案 · 可留空", { exact: true }).fill(COPY);
  await work(page).getByRole("checkbox", { name: "我已核对原图矩形边界与保留范围", exact: true }).check();
  await work(page).getByRole("button", { name: "预览商品视觉计划", exact: true }).click();
  await expect(confirm(page)).toContainText("两个背景方向，三种尺寸");
}
async function admitted(page: Page, api: APIRequestContext, project: any) {
  await confirm(page).getByRole("button", { name: "明确建立本次制作", exact: true }).click();
  await expect(confirm(page)).toHaveCount(0);
  let original: any;
  await expect.poll(async () => { const h = await history(api, project); original = h.items[0]; return h.items.length; }).toBe(1);
  const state = await view(api, project, original.invocationId);
  expect(state.record.plan.input.outputs).toEqual(["square", "portrait", "landscape"]);
  expect(state.backgrounds).toEqual([]); expect(state.renders).toEqual([]);
  return state;
}
async function generate(page: Page, api: APIRequestContext, project: any, id: string, title: string, generation = 1) {
  const group = section(page, "背景比较与单张返工").getByRole("group", { name: title, exact: true });
  await group.getByRole("button", { name: generation === 1 ? "预览这张背景与费用" : "预览本张背景返工", exact: true }).click();
  await expect(confirm(page)).toContainText("固定 1024 × 1024，一张背景");
  await confirm(page).getByRole("button", { name: "确认费用并生成这张背景", exact: true }).click();
  await expect(confirm(page)).toHaveCount(0);
  let current: any;
  await expect.poll(async () => {
    current = await view(api, project, id);
    const direction = current.record.plan.input.directions.find((row: any) => row.title === title);
    return current.backgrounds.some((row: any) => row.itemId === direction.id && row.generation === generation && row.state === "succeeded" && !!row.candidate);
  }, { timeout: 45_000 }).toBe(true);
  await refresh(page);
  return current;
}
async function actualReview(page: Page, api: APIRequestContext, project: any, current: any, size: typeof sizes[number]) {
  const article = section(page, "原画板构图与实际 PNG").locator(".pv-gallery > article").filter({ has: page.getByRole("heading", { name: size.label, exact: true }) });
  await article.getByRole("button", { name: "检查这张实际成图", exact: true }).click();
  const review = section(page, "逐项人工检查");
  await review.getByRole("checkbox", { name: "我已对照指定商品原图与这张实际 PNG", exact: true }).check();
  for (const [index, required] of current.requiredChecks.entries()) {
    let state = "pass", visibility = "visible";
    if (["no-copy", "no-brand", "confirmed-author-fact"].includes(required.basis)) { state = "not_applicable"; visibility = "not_visual"; }
    if (required.basis === "confirmed-packaging-fact") { expect(required.knowledge).toBe("none"); state = "not_applicable"; visibility = "not_visible"; }
    const group = review.locator("fieldset").nth(index);
    await group.getByRole("combobox", { name: "检查结论", exact: true }).selectOption(state);
    await group.getByRole("combobox", { name: "可见性", exact: true }).selectOption(visibility);
    await group.getByRole("textbox", { name: "具体依据或不适用理由", exact: true }).fill(required.basis === "confirmed-author-fact" ? "容量是作者资料，不能靠这张图片证明真实性。" : required.basis === "confirmed-packaging-fact" ? "已明确固定合成原件没有包装文字；没有将未知推为通过。" : required.basis === "no-brand" ? "本次没有选择品牌母版，明确不适用。" : "合成用例人工逐项对照固定原件与实际 PNG；不声称商业商品质量。");
  }
  const output = current.renders.find((row: any) => row.outputSize === size.key && row.currentDesign).output;
  await review.getByRole("combobox", { name: "本张决定", exact: true }).selectOption("accepted");
  await review.getByRole("button", { name: "保存这张人工检查", exact: true }).click();
  await expect.poll(async () => (await view(api, project, current.record.invocationId)).renders.find((row: any) => row.renderId === output.renderId)?.reviews?.some((row: any) => row.decision === "accepted")).toBe(true);
}
async function contained(page: Page) {
  await expect.poll(() => work(page).evaluate(el => { const box = el.getBoundingClientRect(), content = el.querySelector(".pv-scroll")!; return { page: document.documentElement.scrollWidth <= innerWidth + 1, box: box.left >= -1 && box.right <= innerWidth + 1, content: content.scrollWidth <= content.clientWidth + 1 }; })).toEqual({ page: true, box: true, content: true });
}

test.beforeEach(async ({ context }, info) => {
  test.skip(info.project.use.baseURL !== BASE, "Dedicated product-visual.integration.config.ts and original isolated fixture required.");
  const ready = JSON.parse(readFileSync(resolve(EVIDENCE, "ready.json"), "utf8"));
  expect(ready.api).toBe("http://127.0.0.1:8878"); expect(ready.isolatedSchema).toBe(true); expect(ready.rendererProfileDigest).toBe("1dff2502592694e44cb55b00792515686942403363f2684a54a2fa685f14fd02");
  const response = await context.request.post("/api/v1/auth/setup", { headers: { Origin: BASE }, data: ACCOUNT });
  if (response.status() === 409) expect((await context.request.post("/api/v1/auth/login", { headers: { Origin: BASE }, data: ACCOUNT })).ok()).toBe(true);
  else expect(response.status(), await response.text()).toBe(201);
});

test("ordinary product method keeps original facts, compares two backgrounds, reworks one and delivers three actual PNGs with editable ZIP reopen", async ({ page, context }) => {
  const errors: string[] = []; page.on("pageerror", error => errors.push(error.message));
  const beforeWire = wires().length, project = await newImageProject(page, context.request, `商品视觉整链-${randomUUID().slice(0, 7)}`), purpose = "保留原件与原事实，制作三尺寸商品展示";
  await openSkill(page, project, purpose);
  expect(await history(context.request, project)).toMatchObject({ items: [] });
  await installed(page); const original = await productSource(page, context.request, project, true);
  await source(page).scrollIntoViewIfNeeded(); await contained(page); await page.screenshot({ path: test.info().outputPath("product-source-facts-1440.png"), fullPage: true });
  await preparePlan(page, purpose); let current = await admitted(page, context.request, project), id = current.record.invocationId;
  current = await generate(page, context.request, project, id, "浅色留白");
  current = await generate(page, context.request, project, id, "深色层次");
  const firstDirection = current.record.plan.input.directions[0].id, second = structuredClone(current.backgrounds.find((row: any) => row.itemId !== firstDirection));
  expect(current.record.selectedBackground).toBeUndefined();
  await work(page).getByLabel("人工选择或否决的理由", { exact: true }).fill("只否决浅色第一张的背景层次；深色候选与商品原图保持。");
  const first = section(page, "背景比较与单张返工").getByRole("group", { name: "浅色留白", exact: true });
  await first.getByRole("button", { name: "不使用这张", exact: true }).click();
  await expect(work(page).getByRole("button", { name: "刷新制作记录", exact: true })).toBeEnabled();
  await first.getByRole("textbox", { name: "只重做本方向的说明", exact: true }).fill("仅浅色背景改为更柔和的边缘光，保留干净留白，不绘制任何商品和文字。");
  current = await generate(page, context.request, project, id, "浅色留白", 2);
  expect(current.backgrounds.find((row: any) => row.itemId !== firstDirection)).toEqual(second);
  const regenerated = current.backgrounds.find((row: any) => row.itemId === firstDirection && row.generation === 2);
  expect(regenerated.candidate.sha256).not.toBe(second.candidate.sha256);
  await first.locator("article").filter({ hasText: "第 2 代" }).getByRole("button", { name: "选择这张背景", exact: true }).click();
  await expect(first).toContainText("当前已人工选择");
  current = await view(context.request, project, id);
  expect(current.record.selectedBackground).toEqual(regenerated.candidate); expect(current.imageOperationsUsed).toBe(3);
  const sourceSaved = await snapshot(context.request, project);
  expect(sourceSaved.takes.filter((row: any) => row.entityId === original.productId && row.selected).map((row: any) => row.id)).toEqual([original.takeId]);
  for (const size of sizes) {
    const row = section(page, "原画板构图与实际 PNG").locator(":scope > .pv-actions > div").filter({ hasText: size.label });
    await row.getByRole("button", { name: "准备本尺寸构图", exact: true }).click();
    await work(page).getByRole("button", { name: "预览原构图保存", exact: true }).click();
    await confirm(page).getByRole("button", { name: "明确保存原构图", exact: true }).click();
    await expect(confirm(page)).toHaveCount(0);
    await expect(row.getByRole("button", { name: "编辑原构图", exact: true })).toBeEnabled();
    await row.getByRole("button", { name: "预览本尺寸 PNG 制作", exact: true }).click();
    await expect(confirm(page)).toContainText(`本次外部模型操作 0 次`);
    await confirm(page).getByRole("button", { name: "明确制作本张 PNG", exact: true }).click();
    await expect(confirm(page)).toHaveCount(0);
    await expect.poll(async () => { current = await view(context.request, project, id); return current.renders.some((r: any) => r.outputSize === size.key && !!r.output); }, { timeout: 60_000 }).toBe(true);
    await refresh(page);
    const output = current.renders.find((r: any) => r.outputSize === size.key).output;
    const downloadPromise = page.waitForEvent("download");
    await section(page, "原画板构图与实际 PNG").locator(".pv-gallery > article").filter({ has: page.getByRole("heading", { name: size.label, exact: true }) }).getByRole("button", { name: "下载实际 PNG", exact: true }).click();
    const pngDownload = await downloadPromise, png = await readFile((await pngDownload.path())!);
    expect(pngSize(png)).toEqual({ width: size.width, height: size.height }); expect(sha(png)).toBe(output.png.sha256); expect(png.length).toBe(output.png.bytes);
    await test.info().attach(`${size.key}-actual.png`, { body: png, contentType: "image/png" });
    await actualReview(page, context.request, project, current, size); await refresh(page);
  }
  const packagePreview = section(page, "真实工程包");
  await packagePreview.getByRole("button", { name: "预览通过检查的 PNG 与源工程包", exact: true }).click();
  await confirm(page).getByRole("button", { name: "明确登记真实工程包", exact: true }).click();
  await expect(confirm(page)).toHaveCount(0);
  await expect(packagePreview.getByRole("button", { name: "下载真实 PNG 与工程 ZIP", exact: true })).toBeVisible();
  await expect.poll(async () => { current = await view(context.request, project, id); return current.state; }).toBe("succeeded");
  expect(current.packages).toHaveLength(1); expect(current.canAct).toBe(false);
  const packageDownloadPromise = page.waitForEvent("download");
  await packagePreview.getByRole("button", { name: "下载真实 PNG 与工程 ZIP", exact: true }).click();
  const packageDownload = await packageDownloadPromise, packed = await readFile((await packageDownload.path())!);
  expect(sha(packed)).toBe(current.packages[0].sha256); expect(packed.length).toBe(current.packages[0].bytes);
  const outer = unzip(packed); expect([...outer.keys()].sort()).toEqual(["manifest.json", "png/landscape.png", "png/portrait.png", "png/square.png", "source.orafo.zip"]);
  const manifest = JSON.parse(outer.get("manifest.json")!.toString("utf8"));
  expect(manifest).toMatchObject({ kind: "product-visual-package", invocationId: id, scope: { projectId: project.id, branchId: project.branchId }, sourceDigest: current.record.source.digest, planDigest: current.record.plan.digest });
  for (const size of sizes) {
    const bytes = outer.get(`png/${size.key}.png`)!, output = manifest.outputs.find((row: any) => row.output.size === size.key).output;
    expect(pngSize(bytes)).toEqual({ width: size.width, height: size.height }); expect(sha(bytes)).toBe(output.png.sha256);
  }
  const sourceZip = outer.get("source.orafo.zip")!;
  expect(sha(sourceZip)).toBe(manifest.sourceArchive.sha256);
  const inner = unzip(sourceZip), archived = JSON.parse(inner.get("project.orafo.json")!.toString("utf8")), archiveManifest = JSON.parse(inner.get("manifest.json")!.toString("utf8"));
  expect(archived.project.id).toBe(project.id); expect(archived.entities.filter((row: any) => row.type === "design")).toHaveLength(3);
  const sourceFile = archiveManifest.assets.find((row: any) => row.id === original.assetId);
  expect(sourceFile.sha256).toBe(original.originalSha256); expect(inner.get(sourceFile.path)).toEqual(original.original);
  for (const design of archived.entities.filter((row: any) => row.type === "design")) {
    expect(design.properties.elements.some((row: any) => row.assetId === original.assetId)).toBe(true);
    expect(design.properties.elements.some((row: any) => row.type === "text" && row.text === COPY)).toBe(true);
  }
  const newWires = wires().slice(beforeWire); expect(newWires).toHaveLength(3);
  for (const wire of newWires) { const text = JSON.stringify(wire.body); expect(text).not.toContain(original.title); expect(text).not.toContain(CAPACITY); expect(text).not.toContain(COPY); expect(text).not.toContain(original.originalSha256); expect(text).not.toContain("data:image/"); }
  const originalRuns = (await runs(context.request, project)).map((row: any) => row.id).sort();
  expect((await runs(context.request, project)).filter((row: any) => row.modality === "image")).toHaveLength(3);
  await work(page).getByRole("button", { name: "返回画布", exact: true }).click();
  await page.goto("/#projects");
  await page.getByRole("button", { name: "导入完整工程", exact: true }).click();
  const importer = page.getByRole("dialog", { name: "导入完整工程", exact: true });
  await importer.getByLabel("选择完整工程 ZIP", { exact: true }).setInputFiles({ name: "source.orafo.zip", mimeType: "application/zip", buffer: sourceZip });
  await importer.getByLabel("工程名称", { exact: true }).fill(`回开商品-${randomUUID().slice(0, 6)}`);
  await importer.getByRole("button", { name: "确认导入", exact: true }).click();
  await expect(importer).toContainText("工程已导入");
  await importer.getByRole("button", { name: "打开工程", exact: true }).click();
  await expect(importer).toHaveCount(0); await expect(page).toHaveURL(/#editor\/[a-f0-9-]{36}$/);
  const reopenedId = new URL(page.url()).hash.replace("#editor/", ""); expect(reopenedId).not.toBe(project.id);
  const reopened = await get(context.request, `/projects/${reopenedId}`), mappedAsset = reopened.assets.find((row: any) => row.sha256 === original.originalSha256);
  expect(mappedAsset.id).not.toBe(original.assetId);
  const originalResponse = await context.request.get(`/api/v1/assets/${mappedAsset.id}/file`); expect(originalResponse.ok()).toBe(true); expect(await originalResponse.body()).toEqual(original.original);
  const designs = reopened.entities.filter((row: any) => row.type === "design"); expect(designs).toHaveLength(3);
  for (const design of designs) { expect(design.properties.elements.some((row: any) => row.assetId === mappedAsset.id)).toBe(true); expect(design.properties.elements.some((row: any) => row.text === COPY)).toBe(true); }
  expect(await runs(context.request, reopened.project)).toHaveLength(0); expect((await history(context.request, reopened.project)).items).toEqual([]);
  expect((await runs(context.request, project)).map((row: any) => row.id).sort()).toEqual(originalRuns); expect(wires()).toHaveLength(beforeWire + 3);
  await reopen(page, project);
  await section(page, "制作记录").getByRole("button", { name: new RegExp(purpose) }).click();
  await expect(work(page)).toContainText(current.packages[0].sha256);
  for (const width of [1440, 390]) { await page.setViewportSize({ width, height: 900 }); await contained(page); await section(page, "制作记录").scrollIntoViewIfNeeded(); await page.screenshot({ path: test.info().outputPath(`product-history-${width}.png`), fullPage: true }); }
  expect(errors).toEqual([]);
  await test.info().attach("product-visual-complete.zip", { body: packed, contentType: "application/zip" });
  await test.info().attach("original-source.orafo.zip", { body: sourceZip, contentType: "application/zip" });
  await test.info().attach("original-product-final-history.json", { body: JSON.stringify({ original, project, invocationId: id, current, reopenedProjectId: reopenedId, originalRuns, providerWires: newWires, commercialProviderCalls: 0, quality: "synthetic images and explicit human declarations only" }), contentType: "application/json" });
});

test("successful admission with lost acknowledgement reloads and resolves only its original GET identity without another POST, image, adoption or fee", async ({ page, context }) => {
  const beforeWire = wires().length, project = await newImageProject(page, context.request, `原ID恢复-${randomUUID().slice(0, 7)}`), purpose = "丢响应后只核对本次原制作身份";
  await openSkill(page, project, purpose); await installed(page); const original = await productSource(page, context.request, project);
  await preparePlan(page, purpose);
  const beforeCredits = await credits(context.request);
  const path = `/api/v1/projects/${project.id}/product-visual-methods/invocations`;
  let posts = 0, request: any;
  await page.route(`**${path}`, async route => {
    if (route.request().method() !== "POST") return route.fallback();
    posts++; request = route.request().postDataJSON();
    const response = await route.fetch(); expect(response.ok(), await response.text()).toBe(true); expect((await response.json()).state).toBe("accepted");
    await route.abort("failed"); // The actual server committed; no fake success response is supplied.
  });
  await confirm(page).getByRole("button", { name: "明确建立本次制作", exact: true }).click();
  await expect(work(page).getByRole("alert")).toContainText("原操作结果尚待核对");
  expect(posts).toBe(1); const id = request.request.invocationId;
  const accepted = await get(context.request, `/projects/${project.id}/product-visual-methods/invocations/${id}/admission?branchId=${project.branchId}`);
  expect(accepted.state).toBe("accepted"); expect(accepted.request).toEqual(request);
  const before = await snapshot(context.request, project), originalRuns = (await runs(context.request, project)).map((row: any) => row.id).sort();
  expect(originalRuns).toHaveLength(1); expect(wires()).toHaveLength(beforeWire);
  await page.reload(); await reopen(page, project);
  const operations = section(page, "原操作与恢复"), operation = operations.locator(".pv-operation").filter({ hasText: id });
  await expect(operation).toContainText("待核对");
  await expect(section(page, "制作记录").getByRole("button", { name: new RegExp(purpose) })).toBeVisible();
  const getOriginal = page.waitForRequest(r => r.method() === "GET" && r.url().includes(`/invocations/${id}/admission?`));
  await operation.getByRole("button", { name: "查询原操作", exact: true }).click();
  await getOriginal; await expect(operation).toContainText("已受理");
  await expect(work(page)).toContainText("已核对原操作回执，没有重新发送");
  expect(posts).toBe(1); expect((await history(context.request, project)).items.map((row: any) => row.invocationId)).toEqual([id]);
  const after = await snapshot(context.request, project);
  expect(after.project.revision).toBe(before.project.revision); expect(after.entities).toEqual(before.entities); expect(after.takes).toEqual(before.takes); expect(after.assets).toEqual(before.assets);
  expect(after.takes.filter((row: any) => row.entityId === original.productId && row.selected).map((row: any) => row.id)).toEqual([original.takeId]);
  expect((await runs(context.request, project)).map((row: any) => row.id).sort()).toEqual(originalRuns); expect(wires()).toHaveLength(beforeWire);
  const current = await view(context.request, project, id); expect(current.backgrounds).toEqual([]); expect(current.renders).toEqual([]); expect(current.packages).toEqual([]); expect(current.imageOperationsUsed).toBe(0);
  expect(await credits(context.request)).toEqual(beforeCredits);
  await page.unroute(`**${path}`);
  await contained(page); await page.screenshot({ path: test.info().outputPath("original-admission-recovered-1440.png"), fullPage: true });
  await page.setViewportSize({ width: 390, height: 900 }); await contained(page); await operations.scrollIntoViewIfNeeded(); await page.screenshot({ path: test.info().outputPath("original-admission-recovered-390.png"), fullPage: true });
  await test.info().attach("original-admission-recovery.json", { body: JSON.stringify({ project, invocationId: id, originalRequest: request, receipt: accepted, posts, originalRuns, providerPosts: 0, selectedTakeId: original.takeId, beforeCredits, afterCredits: await credits(context.request), current, commercialProviderCalls: 0 }), contentType: "application/json" });
});
