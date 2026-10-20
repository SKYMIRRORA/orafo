import { mkdir } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { expect, test, type Locator, type Page } from "@playwright/test";
import { card, projectSnapshot, readMock, selectCard, shotId, signIn, type MockLog } from "./helpers";

type Layer = { id: string; type: string; text?: string; [key: string]: unknown };
type PosterEntity = { id: string; title: string; content: string; properties: { elements: Layer[]; layouts?: Record<string, unknown>; [key: string]: unknown } };
type Selection = { projectId: string; cardId: string; layerId: string; ratio: string; text: string; revision: string };
type GoalContext = { source: { posterEditor?: { projectId: string; cardId: string; revision: string; selection: Selection | null } } };
type RuntimeRequest = { id: string; projectId: string; targetObjectId?: string; modality: string; mode: string; goal: string; budget: { maxImages: number; maxVideos: number; maxAudio: number } };
type Fixture = { answer: (context: GoalContext, request: RuntimeRequest) => unknown; wait?: Promise<void> };

const poster = (page: Page) => page.getByRole("dialog", { name: "图文", exact: true });
const assistant = (page: Page) => page.getByRole("region", { name: "小拍页面助手", exact: true });
const textField = (page: Page) => poster(page).getByRole("textbox", { name: "文字", exact: true });
const layerButton = (page: Page, text: string) => poster(page).locator(".poster-board").getByRole("button", { name: text, exact: true });
const evidence = fileURLToPath(new URL("../evidence/xiaopai-poster-text-20261016/", import.meta.url));

function providerCounts(log: MockLog) {
  return { text: log.text.length, minimax: log.minimax.length, seedream: log.seedream.length };
}

function deferred() {
  let release!: () => void;
  const wait = new Promise<void>(resolve => { release = resolve; });
  return { wait, release };
}

function contextFromGoal(goal: string): GoalContext {
  // The final line is the planner's user-material JSON. Local unsaved layer IDs
  // come from this source, never from a persisted project or fabricated UUID.
  return JSON.parse(goal.slice(goal.lastIndexOf("\n") + 1)) as GoalContext;
}

function selected(context: GoalContext): Selection {
  const selection = context.source.posterEditor?.selection;
  expect(selection).toBeTruthy();
  expect(selection!.projectId).toBe(context.source.posterEditor!.projectId);
  expect(selection!.cardId).toBe(context.source.posterEditor!.cardId);
  return selection!;
}

function textReply(context: GoalContext, text: string) {
  const selection = selected(context);
  return { reply: "只修改当前选中文字层，放入草稿后仍需在图文顶部应用保存。", steps: [], proposal: { kind: "poster_text", cardId: selection.cardId, layerId: selection.layerId, text }, issues: [] };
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
    const context = contextFromGoal(request.goal);
    const fixture = fixtures[requests.length];
    requests.push({ request, context });
    if (!fixture) return route.fulfill({ status: 400, json: { code: "unexpected_test_request" } });
    runs.set(request.id, { request, answer: fixture.answer(context, request), wait: fixture.wait });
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

async function stored(page: Page, projectId: string, cardId: string): Promise<PosterEntity> {
  const entity = (await projectSnapshot(page, projectId)).entities.find((item: { id: string }) => item.id === cardId);
  expect(entity).toBeTruthy();
  return entity as PosterEntity;
}

async function newPoster(page: Page, purpose: string) {
  await signIn(page);
  if (!(await page.getByRole("tab", { name: "图像", exact: true }).isVisible())) await page.evaluate(() => { location.hash = "home"; });
  await page.getByRole("tab", { name: "图像", exact: true }).click();
  await expect(page.getByRole("button", { name: "张数", exact: true })).toContainText("张数 1");
  const sentence = `[验收] 小拍文字层${purpose} ${Date.now()}，旧港口的傍晚，人物走向码头。`;
  await page.getByLabel("你的创作想法", { exact: true }).fill(sentence);
  await page.getByRole("button", { name: "开始创作", exact: true }).click();
  await page.getByRole("tab", { name: "工作流", exact: true }).click();
  await expect(page.locator("article.graph-shot")).toHaveCount(1, { timeout: 60_000 });
  const cardId = await shotId(page, 0);
  const projectId = await page.evaluate(() => location.hash.replace("#editor/", ""));
  expect(new URL(page.url()).port).toBe("5174");
  await expect.poll(async () => (await stored(page, projectId, cardId)).content).toBe(sentence);
  await selectCard(page, cardId);
  await openPoster(page, cardId);
  return { projectId, cardId, sentence };
}

async function openPoster(page: Page, id: string) {
  await card(page, id).scrollIntoViewIfNeeded();
  await card(page, id).dblclick({ position: { x: 40, y: 40 } });
  await expect(poster(page)).toBeVisible();
}

async function addText(page: Page, kind: "标题" | "正文" | "标签", text: string) {
  await poster(page).locator(".poster-add").getByRole("button", { name: kind, exact: true }).click();
  await textField(page).fill(text);
  await expect(layerButton(page, text)).toBeVisible();
}

async function setColor(page: Page, color: string) {
  const field = poster(page).getByLabel("颜色", { exact: true });
  await field.evaluate((element, value) => {
    const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!;
    setter.call(element, value);
    element.dispatchEvent(new Event("input", { bubbles: true }));
    element.dispatchEvent(new Event("change", { bubbles: true }));
  }, color);
  await expect(field).toHaveValue(color);
}

async function openAssistant(page: Page, fromSelection = false) {
  if (fromSelection) await poster(page).getByRole("button", { name: "让小拍改文字", exact: true }).click();
  else if (!(await assistant(page).isVisible())) await poster(page).getByRole("button", { name: "打开小拍", exact: true }).click();
  await expect(assistant(page)).toBeVisible();
}

async function closeAssistant(page: Page) {
  if (await assistant(page).isVisible()) await assistant(page).getByRole("button", { name: "收起小拍", exact: true }).click();
  else {
    // A real action may briefly hide the expanded panel to reveal its target.
    // Collapse that launcher explicitly; temporary absence is not a preference.
    const expandedLauncher = poster(page).locator('button.xiaopai-launcher[aria-label="收起小拍"]');
    if (await expandedLauncher.isVisible()) await expandedLauncher.click();
  }
  await expect(assistant(page)).toHaveCount(0);
  await expect(poster(page).getByRole("button", { name: "打开小拍", exact: true })).toHaveAttribute("aria-expanded", "false");
}

async function send(page: Page, instruction: string) {
  await assistant(page).getByRole("textbox", { name: "给小拍的请求", exact: true }).fill(instruction);
  await assistant(page).getByRole("button", { name: "发送给小拍", exact: true }).click();
}

async function save(page: Page) {
  const apply = poster(page).locator(".poster-editor-actions").getByRole("button", { name: "应用", exact: true });
  await expect(apply).toBeEnabled();
  await apply.click();
  await expect(apply).toBeDisabled();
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
  const launcher = poster(page).getByRole("button", { name: "打开小拍", exact: true });
  await insideViewport(page, launcher);
  await expect.poll(async () => {
    const [button, side] = await Promise.all([launcher.boundingBox(), poster(page).locator(".poster-side").boundingBox()]);
    return button && side ? side.y - (button.y + button.height) : -1;
  }).toBeGreaterThanOrEqual(12);
}

test("选中文字层先比较差异并放入本地草稿，应用保存刷新只改变该层文字", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const { projectId, cardId, sentence } = await newPoster(page, "单层修改保存");
  await poster(page).locator(".poster-sizes").getByRole("button", { name: "1:1", exact: true }).click();
  await addText(page, "标题", "港口的傍晚");
  await poster(page).getByLabel("字号", { exact: true }).fill("68");
  await setColor(page, "#d7b86a");
  await poster(page).locator(".poster-align").getByRole("button", { name: "右", exact: true }).click();
  await addText(page, "正文", "人物走向码头，海风从身后吹来。");
  await poster(page).locator(".poster-add").getByRole("button", { name: "色块", exact: true }).click();
  await setColor(page, "#334455");
  await save(page);
  await expect.poll(async () => (await stored(page, projectId, cardId)).properties.elements.length).toBe(3);
  await poster(page).locator(".poster-sizes").getByRole("button", { name: "9:16", exact: true }).click();
  await addText(page, "标签", "竖版保留的标签");
  await save(page);
  await expect.poll(async () => (await stored(page, projectId, cardId)).properties.elements.length).toBe(4);
  await poster(page).locator(".poster-sizes").getByRole("button", { name: "1:1", exact: true }).click();
  await save(page);
  await expect.poll(async () => (await stored(page, projectId, cardId)).properties.elements.length).toBe(3);

  const original = await stored(page, projectId, cardId);
  const originalSnapshot = await projectSnapshot(page, projectId);
  const titleLayer = original.properties.elements.find(element => element.text === "港口的傍晚")!;
  expect(titleLayer).toMatchObject({ type: "text", fontSize: 68, color: "#d7b86a", textAlign: "right" });
  expect(original.properties.layouts).toHaveProperty("9:16");
  const revised = "雨夜的旧港口";
  const run = await transport(page, [{ answer: context => textReply(context, revised) }]);
  const before = providerCounts(await readMock());
  await layerButton(page, "港口的傍晚").click();
  await openAssistant(page, true);
  await send(page, "把选中的标题改得更凝练，保留原来的字体、颜色、位置和对齐");
  const draftButton = assistant(page).getByRole("button", { name: "放入图文草稿", exact: true });
  await expect(draftButton).toBeVisible();
  await expect(assistant(page)).toContainText("港口的傍晚");
  await expect(assistant(page)).toContainText(revised);
  await expect(textField(page)).toHaveValue("港口的傍晚");
  expect((await stored(page, projectId, cardId)).properties).toEqual(original.properties);
  expect(selected(run.requests[0].context)).toMatchObject({ projectId, cardId, layerId: titleLayer.id, ratio: "1:1", text: "港口的傍晚" });
  await mkdir(evidence, { recursive: true });
  await insideViewport(page, assistant(page));
  await insideViewport(page, assistant(page).getByRole("textbox", { name: "给小拍的请求", exact: true }));
  await page.screenshot({ path: `${evidence}/desktop.png`, fullPage: true, animations: "disabled" });

  await page.setViewportSize({ width: 390, height: 844 });
  await insideViewport(page, assistant(page));
  await insideViewport(page, draftButton);
  await page.screenshot({ path: `${evidence}/narrow-proposal.png`, fullPage: true, animations: "disabled" });
  await draftButton.click();
  await closeAssistant(page);
  await textField(page).scrollIntoViewIfNeeded();
  await insideViewport(page, textField(page));
  await expect(textField(page)).toHaveValue(revised);
  await expect(textField(page)).toBeEditable();
  await collapsedAboveSide(page);
  await textField(page).click();
  await textField(page).fill(revised);
  expect((await stored(page, projectId, cardId)).properties).toEqual(original.properties);
  await page.screenshot({ path: `${evidence}/narrow-draft.png`, fullPage: true, animations: "disabled" });

  await page.setViewportSize({ width: 320, height: 720 });
  await collapsedAboveSide(page);
  await textField(page).scrollIntoViewIfNeeded();
  await textField(page).click();
  await textField(page).fill(revised);
  await page.screenshot({ path: `${evidence}/narrow-320-launcher.png`, fullPage: true, animations: "disabled" });

  await page.setViewportSize({ width: 1440, height: 900 });
  await save(page);
  const expected = { ...original.properties, elements: original.properties.elements.map(element => element.id === titleLayer.id ? { ...element, text: revised } : element) };
  await expect.poll(async () => (await stored(page, projectId, cardId)).properties).toEqual(expected);
  const saved = await projectSnapshot(page, projectId);
  expect((await stored(page, projectId, cardId)).content).toBe(sentence);
  expect(saved.takes ?? []).toEqual(originalSnapshot.takes ?? []);
  expect(run.requests).toHaveLength(1);
  expect(run.posts).toHaveLength(1);
  expect(run.posts[0]).toMatchObject({ modality: "text", budget: { maxImages: 0, maxVideos: 0, maxAudio: 0 } });
  await page.reload();
  await expect(card(page, cardId)).toBeVisible();
  await openPoster(page, cardId);
  await layerButton(page, revised).click();
  await expect(textField(page)).toHaveValue(revised);
  expect((await stored(page, projectId, cardId)).properties).toEqual(expected);
  expect(providerCounts(await readMock())).toEqual(before);
});

test("未保存文字层的等待回复在手改、切层或切尺寸后失效，不覆盖本地草稿", async ({ page }) => {
  const { projectId, cardId } = await newPoster(page, "本地修订保护");
  await poster(page).locator(".poster-sizes").getByRole("button", { name: "1:1", exact: true }).click();
  await addText(page, "标题", "尚未保存的标题");
  await addText(page, "正文", "另一层保留的正文");
  const initial = await stored(page, projectId, cardId);
  const gates = [deferred(), deferred(), deferred()];
  const run = await transport(page, gates.map((gate, index) => ({ answer: context => textReply(context, `不应覆盖的迟到建议${index + 1}`), wait: gate.wait })));
  const before = providerCounts(await readMock());
  try {
    for (let index = 0; index < gates.length; index += 1) {
      await closeAssistant(page);
      await layerButton(page, index === 0 ? "尚未保存的标题" : "手动确认的新标题").click();
      await openAssistant(page, true);
      await send(page, `请润色当前选中的文字，保留样式，第${index + 1}次`);
      await expect.poll(() => run.requests.length).toBe(index + 1);
      const source = selected(run.requests[index].context);
      expect(initial.properties.elements.some(element => element.id === source.layerId)).toBe(false);
      await expect(assistant(page).getByRole("button", { name: "停止后续步骤", exact: true })).toBeVisible();
      await closeAssistant(page);
      if (index === 0) await textField(page).fill("手动确认的新标题");
      else if (index === 1) await layerButton(page, "另一层保留的正文").click();
      else await poster(page).locator(".poster-sizes").getByRole("button", { name: "9:16", exact: true }).click();
      await openAssistant(page);
      gates[index].release();
      await expect(assistant(page).getByRole("alert")).toBeVisible();
      await expect(assistant(page).getByRole("button", { name: "放入图文草稿", exact: true })).toHaveCount(0);
      if (index < 2) await expect(textField(page)).toHaveValue(index === 0 ? "手动确认的新标题" : "另一层保留的正文");
      else await expect(textField(page)).toHaveCount(0);
      await expect(layerButton(page, "手动确认的新标题")).toBeVisible();
      await expect(layerButton(page, "另一层保留的正文")).toBeVisible();
      expect((await stored(page, projectId, cardId)).properties).toEqual(initial.properties);
    }
    expect(run.requests).toHaveLength(3);
    expect(run.posts).toHaveLength(3);
    expect(run.posts.every(request => request.modality === "text")).toBe(true);
    expect(providerCounts(await readMock())).toEqual(before);
  } finally { gates.forEach(gate => gate.release()); }
});

test("非文字层没有可用文字提案，编辑、生成或样式额外字段均被整份拒绝", async ({ page }) => {
  const { projectId, cardId } = await newPoster(page, "协议越界保护");
  await addText(page, "标题", "保持原文和原有样式");
  await poster(page).locator(".poster-add").getByRole("button", { name: "色块", exact: true }).click();
  await expect(poster(page).getByRole("button", { name: "让小拍改文字", exact: true })).toHaveCount(0);
  const initial = await stored(page, projectId, cardId);
  const snapshot = await projectSnapshot(page, projectId);
  const run = await transport(page, [
    { answer: context => { expect(context.source.posterEditor?.selection).toBeNull(); return { reply: "请先选择要修改的文字层。", steps: [], proposal: null, issues: ["当前选择不是文字层。"] }; } },
    { answer: context => ({ reply: "不能通过普通描述修改绕过文字层草稿。", steps: [], proposal: { kind: "edit", cardId: selected(context).cardId, title: "不得写入的标题", prompt: "不得写入的描述" }, issues: [] }) },
    { answer: context => ({ reply: "文字层上下文不能提交出图。", steps: [], proposal: { kind: "generate", cardId: selected(context).cardId, count: 1 }, issues: [] }) },
    { answer: context => { const selection = selected(context); return { reply: "额外样式字段必须拒绝。", steps: [], proposal: { kind: "poster_text", cardId: selection.cardId, layerId: selection.layerId, text: "不得放入的文字", style: { color: "#ff0000", fontSize: 200 } }, issues: [] }; } },
  ]);
  const before = providerCounts(await readMock());
  await openAssistant(page);
  await send(page, "请检查当前所选对象是否能修改文字");
  await expect(assistant(page)).toContainText("当前选择不是文字层");
  await expect(assistant(page).getByRole("button", { name: "放入图文草稿", exact: true })).toHaveCount(0);
  await closeAssistant(page);
  await layerButton(page, "保持原文和原有样式").click();
  await openAssistant(page, true);
  for (let index = 1; index <= 3; index += 1) {
    await send(page, `只润色选中文字，不改变卡片描述、不出图、不改变样式，第${index}次`);
    await expect.poll(() => run.requests.length).toBe(index + 1);
    await expect(assistant(page).getByRole("alert")).toHaveText("小拍返回的操作无法核对，页面没有改动，可以重新说明要做什么。");
    await expect(assistant(page).getByRole("button", { name: "放入图文草稿", exact: true })).toHaveCount(0);
    await expect(assistant(page).getByRole("button", { name: "应用修改", exact: true })).toHaveCount(0);
    await expect(assistant(page).getByRole("button", { name: "开始制作", exact: true })).toHaveCount(0);
    await expect(textField(page)).toHaveValue("保持原文和原有样式");
    expect(await stored(page, projectId, cardId)).toEqual(initial);
  }
  expect((await projectSnapshot(page, projectId)).takes ?? []).toEqual(snapshot.takes ?? []);
  expect(run.requests).toHaveLength(4);
  expect(run.posts).toHaveLength(4);
  expect(run.posts.every(request => request.modality === "text")).toBe(true);
  expect(providerCounts(await readMock())).toEqual(before);
});

test("已就绪提案在切层再切回或重开图文后失效，Escape只收起小拍", async ({ page }) => {
  const { projectId, cardId } = await newPoster(page, "已就绪提案保护");
  await addText(page, "标题", "保存过的主标题");
  await addText(page, "正文", "保存过的另一层正文");
  await save(page);
  await expect.poll(async () => (await stored(page, projectId, cardId)).properties.elements.length).toBe(2);
  const initial = await stored(page, projectId, cardId);
  const run = await transport(page, [
    { answer: context => textReply(context, "切层后不能应用的旧建议") },
    { answer: context => textReply(context, "重开图文后不能复活的旧建议") },
  ]);
  const before = providerCounts(await readMock());
  await layerButton(page, "保存过的主标题").click();
  await openAssistant(page, true);
  await send(page, "请精简当前标题，保留原样式");
  await expect(assistant(page).getByRole("button", { name: "放入图文草稿", exact: true })).toBeVisible();

  const input = assistant(page).getByRole("textbox", { name: "给小拍的请求", exact: true });
  await input.focus();
  await input.press("Escape");
  await expect(assistant(page)).toHaveCount(0);
  await expect(poster(page)).toBeVisible();
  await expect(textField(page)).toHaveValue("保存过的主标题");
  await layerButton(page, "保存过的另一层正文").click();
  await layerButton(page, "保存过的主标题").click();
  await openAssistant(page, true);
  await expect(assistant(page).getByRole("button", { name: "放入图文草稿", exact: true })).toHaveCount(0);
  await expect(textField(page)).toHaveValue("保存过的主标题");
  expect((await stored(page, projectId, cardId)).properties).toEqual(initial.properties);

  await send(page, "请重新润色当前标题，保留文字层其他设置");
  await expect(assistant(page).getByRole("button", { name: "放入图文草稿", exact: true })).toBeVisible();
  await poster(page).locator(".poster-editor-actions").getByRole("button", { name: "关闭", exact: true }).click();
  await expect(poster(page)).toHaveCount(0);
  await openPoster(page, cardId);
  await layerButton(page, "保存过的主标题").click();
  await openAssistant(page, true);
  await expect(assistant(page).getByRole("button", { name: "放入图文草稿", exact: true })).toHaveCount(0);
  await expect(textField(page)).toHaveValue("保存过的主标题");
  expect((await stored(page, projectId, cardId)).properties).toEqual(initial.properties);
  expect(run.requests).toHaveLength(2);
  expect(run.posts).toHaveLength(2);
  expect(run.posts.every(request => request.modality === "text")).toBe(true);
  expect(providerCounts(await readMock())).toEqual(before);
});
