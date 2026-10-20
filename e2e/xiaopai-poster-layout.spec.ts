import { mkdir } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { expect, test, type Locator, type Page } from "@playwright/test";
import { activateContextItem, card, frameImage, projectSnapshot, selectCard, shotId, signIn, solidPng } from "./helpers";

type Layer = { id: string; type: "text" | "rect" | "image"; text?: string; [key: string]: unknown };
type Properties = { elements: Layer[]; layouts?: Record<string, unknown>; [key: string]: unknown };
type Entity = { id: string; title: string; content: string; properties: Properties };
type LayoutSource = { projectId: string; cardId: string; revision: string; ratio: string; width: number; height: number; background?: string; selectedLayerId: string | null; layers: Layer[] };
type GoalContext = { source: { posterEditor?: { projectId: string; cardId: string; revision: string; layoutSource?: LayoutSource } } };
type RuntimeRequest = { id: string; projectId: string; targetObjectId?: string; modality: string; mode: string; goal: string; budget: { maxImages: number; maxVideos: number; maxAudio: number } };
type Change = { layerId: string; patch: Record<string, unknown> };
type Proposal = { kind: "poster_layout"; cardId: string; changes: Change[]; background?: string };
type Fixture = { answer: (context: GoalContext) => unknown; wait?: Promise<void> };

const editor = (page: Page) => page.getByRole("dialog", { name: "图文", exact: true });
const assistant = (page: Page) => page.getByRole("region", { name: "小拍页面助手", exact: true });
const textField = (page: Page) => editor(page).getByRole("textbox", { name: "文字", exact: true });
const layer = (page: Page, text: string) => editor(page).locator(".poster-board").getByRole("button", { name: text, exact: true });
const evidence = fileURLToPath(new URL("../evidence/xiaopai-poster-layout-20261016/", import.meta.url));

function deferred() {
  let release!: () => void;
  const wait = new Promise<void>(resolve => { release = resolve; });
  return { wait, release };
}

function localSource(context: GoalContext): LayoutSource {
  const source = context.source.posterEditor?.layoutSource;
  expect(source).toBeTruthy();
  expect(source!.cardId).toBe(context.source.posterEditor!.cardId);
  expect(source!.projectId).toBe(context.source.posterEditor!.projectId);
  expect(source!.revision).toBe(context.source.posterEditor!.revision);
  expect(source!.layers.every(item => item.type === "text" || item.type === "rect")).toBe(true);
  return source!;
}

function reply(proposal: unknown) {
  return { reply: "已准备当前尺寸的排版与样式差异，确认后只放入图文草稿。", steps: [], proposal, issues: [] };
}

function proposal(context: GoalContext, changes: Change[], background?: string): Proposal {
  return { kind: "poster_layout", cardId: localSource(context).cardId, changes, ...(background === undefined ? {} : { background }) };
}

function simplePlan(context: GoalContext) {
  const source = localSource(context);
  const target = source.layers.find(item => item.type === "text")!;
  expect(target).toBeTruthy();
  return proposal(context, [{ layerId: target.id, patch: { color: "#c3f2d0" } }], "#17251e");
}

async function transport(page: Page, fixtures: Fixture[]) {
  const requests: { request: RuntimeRequest; context: GoalContext }[] = [];
  const posts: RuntimeRequest[] = [];
  const runs = new Map<string, { request: RuntimeRequest; answer: unknown; wait?: Promise<void> }>();
  page.on("request", request => {
    if (request.method() === "POST" && /\/api\/v1\/runtime\/runs$/.test(new URL(request.url()).pathname)) posts.push(request.postDataJSON() as RuntimeRequest);
  });
  await page.route(/\/api\/v1\/runtime\/runs(?:\?.*)?$/, async route => {
    if (route.request().method() !== "POST") return route.continue();
    const request = route.request().postDataJSON() as RuntimeRequest;
    if (request.modality !== "text" || !request.goal.includes("[[xiaopai-assistant:v1]]")) return route.continue();
    const context = JSON.parse(request.goal.slice(request.goal.lastIndexOf("\n") + 1)) as GoalContext;
    const fixture = fixtures[requests.length];
    requests.push({ request, context });
    if (!fixture) return route.fulfill({ status: 400, json: { code: "unexpected_test_request" } });
    runs.set(request.id, { request, answer: fixture.answer(context), wait: fixture.wait });
    await route.fulfill({ status: 202, json: { id: request.id, state: "queued", modality: "text", planRevision: 1, scope: { projectId: request.projectId, objectIds: request.targetObjectId ? [request.targetObjectId] : [] } } });
  });
  await page.route(/\/api\/v1\/runtime\/runs\/[^/?]+$/, async route => {
    const id = new URL(route.request().url()).pathname.split("/").at(-1)!;
    const run = runs.get(id);
    if (!run || route.request().method() !== "GET") return route.continue();
    await run.wait;
    await route.fulfill({ status: 200, json: { id, state: "succeeded", modality: "text", planRevision: 1, scope: { projectId: run.request.projectId, objectIds: run.request.targetObjectId ? [run.request.targetObjectId] : [] }, result: { text: JSON.stringify(run.answer) } } });
  });
  return { requests, posts };
}

function onlyLocalText(run: Awaited<ReturnType<typeof transport>>, expectedCount: number) {
  expect(run.requests).toHaveLength(expectedCount);
  expect(run.posts).toHaveLength(expectedCount);
  for (const request of run.posts) expect(request).toMatchObject({ modality: "text", mode: "delegate", budget: { maxImages: 0, maxVideos: 0, maxAudio: 0 } });
}

async function stored(page: Page, projectId: string, cardId: string): Promise<Entity> {
  const entity = (await projectSnapshot(page, projectId)).entities.find((entry: { id: string }) => entry.id === cardId);
  expect(entity).toBeTruthy();
  return entity as Entity;
}

async function openEditor(page: Page, cardId: string) {
  await card(page, cardId).scrollIntoViewIfNeeded();
  await card(page, cardId).dblclick({ position: { x: 40, y: 40 } });
  await expect(editor(page)).toBeVisible();
}

async function newPoster(page: Page, purpose: string, withImage = false) {
  await signIn(page);
  if (!(await page.getByRole("tab", { name: "图像", exact: true }).isVisible())) await page.evaluate(() => { location.hash = "home"; });
  await page.getByRole("tab", { name: "图像", exact: true }).click();
  await expect(page.getByRole("button", { name: "张数", exact: true })).toContainText("张数 1");
  const sentence = `[验收] 小拍排版${purpose} ${Date.now()}，深色港口海报，保留原画面与文案。`;
  await page.getByLabel("你的创作想法", { exact: true }).fill(sentence);
  await page.getByRole("button", { name: "开始创作", exact: true }).click();
  await page.getByRole("tab", { name: "工作流", exact: true }).click();
  await expect(page.locator("article.graph-shot")).toHaveCount(1, { timeout: 60_000 });
  const cardId = await shotId(page, 0);
  const projectId = await page.evaluate(() => location.hash.replace("#editor/", ""));
  expect(new URL(page.url()).port).toBe("5174");
  await expect.poll(async () => (await stored(page, projectId, cardId)).content).toBe(sentence);
  await selectCard(page, cardId);
  if (withImage) {
    // A local synthetic upload gives the test a real adopted picture to protect.
    // It uses the ordinary asset API and never submits any generation request.
    await activateContextItem(page, cardId, "上传画面");
    await expect(page.getByRole("dialog", { name: "画面", exact: true })).toBeVisible();
    await page.locator('.free-workspace input[type="file"][accept*="image/png"]').setInputFiles({ name: "layout-source.png", mimeType: "image/png", buffer: solidPng(64, 40) });
    await expect(frameImage(page, cardId)).toHaveCount(1, { timeout: 20_000 });
    await expect.poll(async () => (await projectSnapshot(page, projectId)).takes.some((take: { entityId: string; selected: boolean }) => take.entityId === cardId && take.selected)).toBe(true);
  }
  await openEditor(page, cardId);
  return { projectId, cardId, sentence };
}

async function addText(page: Page, kind: "标题" | "正文", text: string) {
  await editor(page).locator(".poster-add").getByRole("button", { name: kind, exact: true }).click();
  await textField(page).fill(text);
  await expect(layer(page, text)).toBeVisible();
}

async function addLayers(page: Page) {
  await editor(page).locator(".poster-sizes").getByRole("button", { name: "1:1", exact: true }).click();
  await addText(page, "标题", "旧港口的夜航");
  await addText(page, "正文", "当最后一盏灯亮起，沿着海风找到归途。");
  await editor(page).locator(".poster-add").getByRole("button", { name: "色块", exact: true }).click();
}

async function save(page: Page) {
  const apply = editor(page).locator(".poster-editor-actions").getByRole("button", { name: "应用", exact: true });
  await expect(apply).toBeEnabled();
  await apply.click();
  await expect(apply).toBeDisabled();
}

async function openAssistant(page: Page) {
  await editor(page).getByRole("button", { name: "让小拍改排版与样式", exact: true }).click();
  await expect(assistant(page)).toBeVisible();
}

async function closeAssistant(page: Page) {
  if (await assistant(page).isVisible()) await assistant(page).getByRole("button", { name: "收起小拍", exact: true }).click();
  else {
    const expanded = editor(page).locator('button.xiaopai-launcher[aria-label="收起小拍"]');
    if (await expanded.isVisible()) await expanded.click();
  }
  await expect(assistant(page)).toHaveCount(0);
  await expect(editor(page).getByRole("button", { name: "打开小拍", exact: true })).toHaveAttribute("aria-expanded", "false");
}

async function send(page: Page, instruction: string) {
  await assistant(page).getByRole("textbox", { name: "给小拍的请求", exact: true }).fill(instruction);
  await assistant(page).getByRole("button", { name: "发送给小拍", exact: true }).click();
}

async function insideViewport(page: Page, target: Locator) {
  await expect(target).toBeVisible();
  const box = await target.boundingBox();
  const viewport = page.viewportSize();
  expect(box).toBeTruthy();
  expect(viewport).toBeTruthy();
  expect(box!.x).toBeGreaterThanOrEqual(-1);
  expect(box!.y).toBeGreaterThanOrEqual(-1);
  expect(box!.x + box!.width).toBeLessThanOrEqual(viewport!.width + 1);
  expect(box!.y + box!.height).toBeLessThanOrEqual(viewport!.height + 1);
}

async function collapsedAboveSide(page: Page) {
  const launcher = editor(page).getByRole("button", { name: "打开小拍", exact: true });
  await insideViewport(page, launcher);
  await expect.poll(async () => {
    const [button, side] = await Promise.all([launcher.boundingBox(), editor(page).locator(".poster-side").boundingBox()]);
    return button && side ? side.y - (button.y + button.height) : -1;
  }).toBeGreaterThanOrEqual(12);
}

test("当前尺寸多层排版与样式先预览再入草稿，保存刷新仅改变指定字段", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const { projectId, cardId, sentence } = await newPoster(page, "多层样式与背景", true);
  await addLayers(page);
  await save(page);
  await expect.poll(async () => (await stored(page, projectId, cardId)).properties.elements.length).toBe(3);
  await editor(page).locator(".poster-sizes").getByRole("button", { name: "9:16", exact: true }).click();
  await addText(page, "正文", "只属于竖版的原文");
  await save(page);
  await expect.poll(async () => (await stored(page, projectId, cardId)).properties.elements.length).toBe(4);
  await editor(page).locator(".poster-sizes").getByRole("button", { name: "1:1", exact: true }).click();
  await save(page);
  await expect.poll(async () => (await stored(page, projectId, cardId)).properties.elements.length).toBe(3);
  const initial = await stored(page, projectId, cardId);
  const initialSnapshot = await projectSnapshot(page, projectId);
  expect(initial.properties.layouts).toHaveProperty("9:16");
  let plan: Proposal | undefined;
  const run = await transport(page, [{ answer: context => {
    const source = localSource(context);
    expect(source.selectedLayerId).toBeNull();
    const texts = source.layers.filter(item => item.type === "text");
    const block = source.layers.find(item => item.type === "rect")!;
    expect(texts).toHaveLength(2);
    expect(block).toBeTruthy();
    plan = proposal(context, [
      { layerId: texts[0].id, patch: { x: 96, y: 80, width: 840, height: 200, fontSize: 82, fontFamily: "serif", fontWeight: 700, lineHeight: 1.25, letterSpacing: 2, color: "#f4e2b6", textAlign: "center", opacity: 0.95, rotation: -2 } },
      { layerId: texts[1].id, patch: { x: 100, y: 370, width: 820, height: 250, fontSize: 44, fontFamily: "monospace", fontWeight: 500, lineHeight: 1.6, letterSpacing: 1, color: "#d1e7dd", textAlign: "left", opacity: 0.9, rotation: 0 } },
      { layerId: block.id, patch: { x: 84, y: 760, width: 880, height: 140, color: "#27483a", opacity: 0.6, rotation: 3 } },
    ], "#14231c");
    return reply(plan);
  } }]);
  await openAssistant(page);
  await send(page, "优化当前尺寸的排版与样式，调整标题正文位置、字号和色块，配上深绿背景，保留文字与图片");
  const put = assistant(page).getByRole("button", { name: "放入图文草稿", exact: true });
  await expect(put).toBeVisible();
  await expect(assistant(page).getByLabel("排版改前预览", { exact: true })).toBeVisible();
  await expect(assistant(page).getByLabel("排版改后预览", { exact: true })).toBeVisible();
  await expect(assistant(page)).toContainText("改前");
  await expect(assistant(page)).toContainText("改后");
  await expect(assistant(page)).toContainText("82");
  await expect(assistant(page)).toContainText("#14231c");
  expect((await stored(page, projectId, cardId)).properties).toEqual(initial.properties);
  await expect(editor(page).locator(".poster-editor-actions").getByRole("button", { name: "应用", exact: true })).toBeDisabled();
  await mkdir(evidence, { recursive: true });
  await assistant(page).getByLabel("排版改前预览", { exact: true }).scrollIntoViewIfNeeded();
  await insideViewport(page, assistant(page));
  await page.screenshot({ path: `${evidence}/desktop-preview.png`, fullPage: true, animations: "disabled" });
  await page.setViewportSize({ width: 390, height: 844 });
  await insideViewport(page, assistant(page));
  await assistant(page).getByLabel("排版改前预览", { exact: true }).scrollIntoViewIfNeeded();
  await page.screenshot({ path: `${evidence}/narrow-preview.png`, fullPage: true, animations: "disabled" });
  await put.click();
  await closeAssistant(page);
  await layer(page, "旧港口的夜航").click();
  await expect(textField(page)).toHaveValue("旧港口的夜航");
  await expect(editor(page).getByLabel("字号", { exact: true })).toHaveValue("82");
  await expect(layer(page, "旧港口的夜航")).toHaveCSS("font-weight", "700");
  await expect(layer(page, "旧港口的夜航")).toHaveCSS("font-family", "serif");
  await expect(layer(page, "旧港口的夜航")).toHaveCSS("letter-spacing", "2px");
  await expect(layer(page, "旧港口的夜航")).toHaveCSS("line-height", "102.5px");
  await textField(page).scrollIntoViewIfNeeded();
  await collapsedAboveSide(page);
  await insideViewport(page, textField(page));
  await textField(page).click();
  await textField(page).fill("旧港口的夜航");
  expect((await stored(page, projectId, cardId)).properties).toEqual(initial.properties);
  await page.screenshot({ path: `${evidence}/narrow-draft.png`, fullPage: true, animations: "disabled" });
  await page.setViewportSize({ width: 1440, height: 900 });
  await save(page);
  expect(plan).toBeTruthy();
  const expected = { ...initial.properties, background: plan!.background, elements: initial.properties.elements.map(item => ({ ...item, ...(plan!.changes.find(change => change.layerId === item.id)?.patch ?? {}) })) };
  await expect.poll(async () => (await stored(page, projectId, cardId)).properties).toEqual(expected);
  const saved = await projectSnapshot(page, projectId);
  expect((await stored(page, projectId, cardId)).content).toBe(sentence);
  expect(saved.assets ?? []).toEqual(initialSnapshot.assets ?? []);
  expect(saved.takes ?? []).toEqual(initialSnapshot.takes ?? []);
  onlyLocalText(run, 1);
  await page.reload();
  await expect(frameImage(page, cardId)).toHaveCount(1);
  await openEditor(page, cardId);
  expect((await stored(page, projectId, cardId)).properties).toEqual(expected);
  await layer(page, "旧港口的夜航").click();
  await expect(textField(page)).toHaveValue("旧港口的夜航");
  await expect(editor(page).getByLabel("字号", { exact: true })).toHaveValue("82");
  onlyLocalText(run, 1);
});

test("排版提案在手改、切层、切尺寸与关闭重开后失效，迟到结果不能覆盖草稿", async ({ page }) => {
  const { projectId, cardId } = await newPoster(page, "来源修订保护");
  await addLayers(page);
  await save(page);
  await expect.poll(async () => (await stored(page, projectId, cardId)).properties.elements.length).toBe(3);
  const initial = await stored(page, projectId, cardId);
  const initialSnapshot = await projectSnapshot(page, projectId);
  const gate = deferred();
  const run = await transport(page, [
    { answer: context => reply(simplePlan(context)), wait: gate.wait },
    { answer: context => reply(simplePlan(context)) },
    { answer: context => reply(simplePlan(context)) },
    { answer: context => reply(simplePlan(context)) },
  ]);
  try {
    await layer(page, "旧港口的夜航").click();
    await openAssistant(page);
    await send(page, "优化当前尺寸排版与文字样式，保留文案和图片");
    await expect.poll(() => run.requests.length).toBe(1);
    await expect(assistant(page).getByRole("button", { name: "停止后续步骤", exact: true })).toBeVisible();
    await closeAssistant(page);
    await textField(page).fill("手动确认的标题");
    await openAssistant(page);
    gate.release();
    await expect(assistant(page).getByRole("alert")).toBeVisible();
    await expect(assistant(page).getByRole("button", { name: "放入图文草稿", exact: true })).toHaveCount(0);
    await expect(textField(page)).toHaveValue("手动确认的标题");

    await send(page, "调整当前标题的样式和当前位置，保留文案");
    await expect(assistant(page).getByRole("button", { name: "放入图文草稿", exact: true })).toBeVisible();
    await closeAssistant(page);
    await layer(page, "当最后一盏灯亮起，沿着海风找到归途。").click();
    await layer(page, "手动确认的标题").click();
    await openAssistant(page);
    await expect(assistant(page).getByRole("button", { name: "放入图文草稿", exact: true })).toHaveCount(0);
    await expect(textField(page)).toHaveValue("手动确认的标题");

    await send(page, "优化当前尺寸的标题排版与背景颜色");
    await expect(assistant(page).getByRole("button", { name: "放入图文草稿", exact: true })).toBeVisible();
    await closeAssistant(page);
    await editor(page).locator(".poster-sizes").getByRole("button", { name: "9:16", exact: true }).click();
    await openAssistant(page);
    await expect(assistant(page).getByRole("button", { name: "放入图文草稿", exact: true })).toHaveCount(0);
    await expect(layer(page, "手动确认的标题")).toBeVisible();

    await send(page, "改善当前竖版尺寸的排版与颜色层次");
    await expect(assistant(page).getByRole("button", { name: "放入图文草稿", exact: true })).toBeVisible();
    await editor(page).locator(".poster-editor-actions").getByRole("button", { name: "关闭", exact: true }).click();
    await expect(editor(page)).toHaveCount(0);
    await openEditor(page, cardId);
    await openAssistant(page);
    await expect(assistant(page).getByRole("button", { name: "放入图文草稿", exact: true })).toHaveCount(0);
    expect((await stored(page, projectId, cardId)).properties).toEqual(initial.properties);
    expect((await projectSnapshot(page, projectId)).takes ?? []).toEqual(initialSnapshot.takes ?? []);
    onlyLocalText(run, 4);
  } finally { gate.release(); }
});

test("排版严格拒绝文字媒体字段、出界、重复或未知图层，整份提案无副作用", async ({ page }) => {
  const { projectId, cardId } = await newPoster(page, "非法排版保护");
  await addLayers(page);
  await save(page);
  await expect.poll(async () => (await stored(page, projectId, cardId)).properties.elements.length).toBe(3);
  const initial = await stored(page, projectId, cardId);
  const initialSnapshot = await projectSnapshot(page, projectId);
  const invalid: ((context: GoalContext) => Proposal)[] = [
    context => proposal(context, [{ layerId: localSource(context).layers[0].id, patch: { x: 40, text: "不得修改的文案" } }]),
    context => proposal(context, [{ layerId: localSource(context).layers[0].id, patch: { color: "#c3f2d0", url: "https://invalid.example/forbidden.png" } }]),
    context => { const source = localSource(context); return proposal(context, [{ layerId: source.layers[0].id, patch: { color: "#ff0000" } }, { layerId: source.layers[1].id, patch: { x: source.width + 1 } }]); },
    context => { const id = localSource(context).layers[0].id; return proposal(context, [{ layerId: id, patch: { x: 40 } }, { layerId: id, patch: { y: 40 } }]); },
    context => proposal(context, [{ layerId: "unknown-layer-from-model", patch: { x: 40 } }]),
  ];
  const run = await transport(page, invalid.map(make => ({ answer: context => reply(make(context)) })));
  await openAssistant(page);
  for (let index = 0; index < invalid.length; index += 1) {
    await send(page, `调整当前尺寸排版并优化样式，保留全部正文与图片，第${index + 1}次`);
    await expect.poll(() => run.requests.length).toBe(index + 1);
    await expect(assistant(page).getByRole("alert")).toHaveText("小拍返回的操作无法核对，页面没有改动，可以重新说明要做什么。");
    await expect(assistant(page).getByRole("button", { name: "放入图文草稿", exact: true })).toHaveCount(0);
    await expect(editor(page).locator(".poster-editor-actions").getByRole("button", { name: "应用", exact: true })).toBeDisabled();
    expect((await stored(page, projectId, cardId)).properties).toEqual(initial.properties);
    await expect(layer(page, "旧港口的夜航")).toBeVisible();
    await expect(layer(page, "当最后一盏灯亮起，沿着海风找到归途。")).toBeVisible();
  }
  const saved = await projectSnapshot(page, projectId);
  expect((await stored(page, projectId, cardId)).content).toBe(initial.content);
  expect(saved.assets ?? []).toEqual(initialSnapshot.assets ?? []);
  expect(saved.takes ?? []).toEqual(initialSnapshot.takes ?? []);
  onlyLocalText(run, invalid.length);
});
