import { mkdir } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { expect, test, type Locator, type Page } from "@playwright/test";
import { adopted, card, frameImage, projectSnapshot, readMock, selectCard, shotId, signIn, type MockLog } from "./helpers";

type RuntimeRequest = {
  id: string;
  projectId: string;
  targetObjectId?: string;
  modality: string;
  mode: string;
  goal: string;
  budget: { maxImages: number; maxVideos: number; maxAudio: number };
};
type XiaopaiReply = {
  reply: string;
  steps: unknown[];
  proposal: { kind: "edit"; cardId: string; title: string; prompt: string } | { kind: "generate"; cardId: string; count: number } | null;
  issues: string[];
};
type StoredEntity = { id: string; title: string; content: string };
type ReplyFixture = { answer: XiaopaiReply; wait?: Promise<void> };

const panel = (page: Page) => page.getByRole("region", { name: "小拍页面助手", exact: true });
const editor = (page: Page) => page.getByRole("dialog", { name: /^剧本编辑器/ });
const visualEvidence = fileURLToPath(new URL("../evidence/xiaopai-20261015/visual-v2/", import.meta.url));

function providerCounts(log: MockLog) {
  return { text: log.text.length, minimax: log.minimax.length, seedream: log.seedream.length };
}

function runtimePosts(page: Page) {
  const requests: RuntimeRequest[] = [];
  page.on("request", request => {
    if (request.method() === "POST" && /\/api\/v1\/runtime\/runs$/.test(new URL(request.url()).pathname)) {
      requests.push(request.postDataJSON() as RuntimeRequest);
    }
  });
  return requests;
}

async function home(page: Page) {
  await signIn(page);
  if (!(await page.getByRole("tab", { name: "图像", exact: true }).isVisible())) {
    await page.evaluate(() => { location.hash = "home"; });
  }
  await expect(page.getByRole("tab", { name: "图像", exact: true })).toBeVisible();
}

async function openXiaopai(page: Page) {
  if (!(await panel(page).isVisible())) await page.getByRole("button", { name: "打开小拍", exact: true }).click();
  await expect(panel(page)).toBeVisible();
  return panel(page);
}

async function newPoster(page: Page, purpose: string) {
  await home(page);
  await page.getByRole("tab", { name: "图像", exact: true }).click();
  await expect(page.getByRole("button", { name: "张数", exact: true })).toContainText("张数 1");
  const sentence = `[验收] 小拍${purpose} ${Date.now()}：旧港口的傍晚，人物走向码头。`;
  await page.getByLabel("你的创作想法", { exact: true }).fill(sentence);
  await page.getByRole("button", { name: "开始创作", exact: true }).click();
  await page.getByRole("tab", { name: "工作流", exact: true }).click();
  await expect(page.locator("article.graph-shot")).toHaveCount(1, { timeout: 60_000 });
  const id = await shotId(page, 0);
  const projectId = await page.evaluate(() => location.hash.replace("#editor/", ""));
  // A single poster copies the input without a text plan or image generation.
  // Each test owns this new project and never changes shared migrated samples.
  await expect.poll(async () => (await storedEntity(page, projectId, id))?.content).toBe(sentence);
  await selectCard(page, id);
  return { projectId, id, sentence };
}

async function storedEntity(page: Page, projectId: string, entityId: string): Promise<StoredEntity | undefined> {
  return (await projectSnapshot(page, projectId)).entities.find((entity: StoredEntity) => entity.id === entityId);
}

async function send(page: Page, instruction: string) {
  await panel(page).getByRole("textbox", { name: "给小拍的请求", exact: true }).fill(instruction);
  await panel(page).getByRole("button", { name: "发送给小拍", exact: true }).click();
}

async function insideViewport(page: Page, target: Locator) {
  await expect(target).toBeVisible();
  const viewport = page.viewportSize();
  const box = await target.boundingBox();
  expect(viewport).toBeTruthy();
  expect(box).toBeTruthy();
  expect(box!.x).toBeGreaterThanOrEqual(-1);
  expect(box!.y).toBeGreaterThanOrEqual(-1);
  expect(box!.x + box!.width).toBeLessThanOrEqual(viewport!.width + 1);
  expect(box!.y + box!.height).toBeLessThanOrEqual(viewport!.height + 1);
}

async function xiaopaiTransport(page: Page, answers: (XiaopaiReply | ReplyFixture)[]) {
  const requests: RuntimeRequest[] = [];
  const runs = new Map<string, { request: RuntimeRequest; fixture: ReplyFixture }>();
  // Only the structured text reply is local. Capabilities, commands and saved
  // project state still use the test Go API; no real model is requested.
  await page.route(/\/api\/v1\/runtime\/runs(?:\?.*)?$/, async route => {
    if (route.request().method() !== "POST") return route.continue();
    const request = route.request().postDataJSON() as RuntimeRequest;
    if (request.modality !== "text" || !request.goal.includes("[[xiaopai-assistant:v1]]")) return route.continue();
    const supplied = answers[requests.length];
    requests.push(request);
    if (!supplied) return route.fulfill({ status: 400, json: { code: "unexpected_test_request" } });
    const fixture = "answer" in supplied ? supplied : { answer: supplied };
    runs.set(request.id, { request, fixture });
    await route.fulfill({ status: 202, json: { id: request.id, state: "queued", modality: "text", planRevision: 1, scope: { projectId: request.projectId, objectIds: request.targetObjectId ? [request.targetObjectId] : [] } } });
  });
  await page.route(/\/api\/v1\/runtime\/runs\/[^/?]+$/, async route => {
    const id = new URL(route.request().url()).pathname.split("/").at(-1)!;
    const run = runs.get(id);
    if (!run || route.request().method() !== "GET") return route.continue();
    await run.fixture.wait;
    await route.fulfill({ status: 200, json: { id, state: "succeeded", modality: "text", planRevision: 1, scope: { projectId: run.request.projectId, objectIds: run.request.targetObjectId ? [run.request.targetObjectId] : [] }, result: { text: JSON.stringify(run.fixture.answer) } } });
  });
  return requests;
}

test("小拍默认收起，矢量角色可识别，展开与收起偏好刷新后保留", async ({ page }) => {
  await home(page);
  const requests = runtimePosts(page);
  const before = providerCounts(await readMock());
  const launch = page.getByRole("button", { name: "打开小拍", exact: true });
  await expect(launch).toBeVisible();
  await expect(panel(page)).toHaveCount(0);
  await expect(launch.locator('.xiaopai-avatar[data-size="56"]')).toBeVisible();
  await expect(launch.locator("svg")).toHaveAttribute("aria-hidden", "true");
  await launch.click();
  await expect(panel(page)).toBeVisible();
  await expect(panel(page).getByRole("textbox", { name: "给小拍的请求", exact: true })).toBeVisible();
  await page.reload();
  await expect(panel(page)).toBeVisible();
  await panel(page).getByRole("button", { name: "收起小拍", exact: true }).click();
  await expect(panel(page)).toHaveCount(0);
  await expect(page.getByRole("button", { name: "打开小拍", exact: true })).toBeFocused();
  await page.reload();
  await expect(page.getByRole("button", { name: "打开小拍", exact: true })).toBeVisible();
  await expect(panel(page)).toHaveCount(0);
  expect(requests).toHaveLength(0);
  expect(providerCounts(await readMock())).toEqual(before);
});

test("首页小拍的模型设置快捷打开真实设置且不调用模型", async ({ page }) => {
  await home(page);
  const requests = runtimePosts(page);
  const before = providerCounts(await readMock());
  await openXiaopai(page);
  await panel(page).getByRole("button", { name: "模型设置", exact: true }).click();
  await expect(page.getByRole("dialog").getByRole("heading", { name: "模型能力", exact: true })).toBeVisible();
  expect(requests).toHaveLength(0);
  expect(providerCounts(await readMock())).toEqual(before);
});

test("隔离图文项目的小拍快捷打开剧本并保留原文，不发模型请求", async ({ page }) => {
  const { projectId, id } = await newPoster(page, "页面快捷");
  const original = await storedEntity(page, projectId, id);
  const requests = runtimePosts(page);
  const before = providerCounts(await readMock());
  await openXiaopai(page);
  await expect(panel(page)).toContainText(original!.title);
  await panel(page).getByRole("button", { name: "打开剧本", exact: true }).click();
  await expect(editor(page)).toBeVisible();
  expect(await storedEntity(page, projectId, id)).toMatchObject({ title: original!.title, content: original!.content });
  expect(requests).toHaveLength(0);
  expect(providerCounts(await readMock())).toEqual(before);
});

test("剧本右栏在创作对话与小拍间切换，始终只有一个可见对话输入框", async ({ page }) => {
  await newPoster(page, "剧本单右栏");
  const launch = page.locator("article.graph-script").getByRole("button", { name: "打开剧本", exact: true });
  await launch.focus();
  await page.keyboard.press("Enter");
  await expect(editor(page)).toBeVisible();
  const tabs = editor(page).getByRole("tablist", { name: "剧本右栏", exact: true });
  await expect(tabs.getByRole("tab", { name: "创作对话", exact: true })).toHaveAttribute("aria-selected", "true");
  await expect(editor(page).getByRole("textbox", { name: "剧本创作指令", exact: true })).toBeVisible();
  await tabs.getByRole("tab", { name: "小拍", exact: true }).click();
  await expect(tabs.getByRole("tab", { name: "小拍", exact: true })).toHaveAttribute("aria-selected", "true");
  await expect(panel(page)).toHaveCount(1);
  await expect(panel(page)).toBeVisible();
  await expect(editor(page).getByRole("textbox", { name: "剧本创作指令", exact: true })).toHaveCount(0);
  await expect(editor(page).getByRole("textbox", { name: "给小拍的请求", exact: true })).toBeVisible();
  await tabs.getByRole("tab", { name: "创作对话", exact: true }).click();
  await expect(tabs.getByRole("tab", { name: "创作对话", exact: true })).toHaveAttribute("aria-selected", "true");
  await expect(editor(page).getByRole("textbox", { name: "剧本创作指令", exact: true })).toBeVisible();
  await expect(editor(page).getByRole("textbox", { name: "给小拍的请求", exact: true })).toHaveCount(0);
});

test("小拍文字修改先显示原文与新文，手动应用后保存且刷新不重复执行", async ({ page }) => {
  const { projectId, id } = await newPoster(page, "文字提案");
  const original = (await storedEntity(page, projectId, id))!;
  const revised = { title: "雨夜抵达旧港口", prompt: "雨夜的旧港口，人物撑伞走向码头，灯光映在潮湿的木板上。" };
  const requests = await xiaopaiTransport(page, [{ reply: "已准备当前卡的文字差异，应用后才会保存。", steps: [], proposal: { kind: "edit", cardId: id, ...revised }, issues: [] }]);
  const before = providerCounts(await readMock());
  await openXiaopai(page);
  await send(page, "请把当前卡的画面描述改成雨夜，保留人物走向码头的动作，并调整标题");
  await expect(panel(page)).toContainText("已准备当前卡的文字差异");
  await expect(panel(page)).toContainText("原文");
  await expect(panel(page)).toContainText("新文");
  await expect(panel(page)).toContainText(original.content);
  await expect(panel(page)).toContainText(revised.prompt);
  expect(await storedEntity(page, projectId, id)).toMatchObject({ title: original.title, content: original.content });
  await panel(page).getByRole("button", { name: "应用修改", exact: true }).click();
  await expect.poll(async () => (await storedEntity(page, projectId, id))?.content).toBe(revised.prompt);
  await expect.poll(async () => (await storedEntity(page, projectId, id))?.title).toBe(revised.title);
  await expect(panel(page).getByRole("button", { name: "应用修改", exact: true })).toHaveCount(0);
  expect(requests).toHaveLength(1);
  expect(requests[0]).toMatchObject({ projectId, modality: "text", mode: "delegate", budget: { maxImages: 0, maxVideos: 0, maxAudio: 0 } });
  await page.reload();
  await expect(card(page, id)).toBeVisible();
  expect(await storedEntity(page, projectId, id)).toMatchObject({ title: revised.title, content: revised.prompt });
  expect(requests).toHaveLength(1);
  expect(providerCounts(await readMock())).toEqual(before);
});

test("小拍严格拒绝未登记动作，整份回复不能修改节点或启动媒体", async ({ page }) => {
  const { projectId, id } = await newPoster(page, "非法动作");
  const original = (await storedEntity(page, projectId, id))!;
  const initial = await projectSnapshot(page, projectId);
  const requests = await xiaopaiTransport(page, [{ reply: "这份带有未登记动作的回复不能执行。", steps: [{ action: "invented" }], proposal: { kind: "edit", cardId: id, title: "不得写入的标题", prompt: "不得写入的画面描述。" }, issues: [] }]);
  const posts = runtimePosts(page);
  const before = providerCounts(await readMock());
  await openXiaopai(page);
  await send(page, "检查当前卡并提出可审阅的文字调整");
  await expect(panel(page).getByRole("alert")).toBeVisible();
  await expect(panel(page).getByRole("button", { name: "应用修改", exact: true })).toHaveCount(0);
  const current = await projectSnapshot(page, projectId);
  expect(current.entities.find((entity: StoredEntity) => entity.id === id)).toMatchObject({ title: original.title, content: original.content });
  expect(current.entities.map((entity: StoredEntity) => entity.id).sort()).toEqual(initial.entities.map((entity: StoredEntity) => entity.id).sort());
  expect(current.takes ?? []).toEqual(initial.takes ?? []);
  expect(requests).toHaveLength(1);
  expect(posts).toHaveLength(1);
  expect(posts[0].modality).toBe("text");
  expect(providerCounts(await readMock())).toEqual(before);
});

test("明确当前卡出两张走真实测试图片链路，解释失败的提问不会自动出图", async ({ page }) => {
  const { projectId, id } = await newPoster(page, "两张图片与讨论保护");
  expect(new URL(page.url()).port).toBe("5174");
  const requests = await xiaopaiTransport(page, [
    { reply: "为当前卡制作两张图，新结果仅进入候选。", steps: [], proposal: { kind: "generate", cardId: id, count: 2 }, issues: [] },
    { reply: "先核对上次运行与错误信息；这份重新制作建议需要你决定。", steps: [], proposal: { kind: "generate", cardId: id, count: 1 }, issues: [] },
  ]);
  const posts = runtimePosts(page);
  const before = providerCounts(await readMock());
  await openXiaopai(page);
  await send(page, "给当前卡出2张");
  // Only interpretation is intercepted. These two image submissions go through
  // the real local Go API and worker to the test-profile image provider.
  await expect(card(page, id).locator(".node-candidate")).toHaveCount(2, { timeout: 60_000 });
  await expect.poll(async () => (await projectSnapshot(page, projectId)).takes.filter((take: { entityId: string }) => take.entityId === id).length).toBe(2);
  await expect(frameImage(page, id)).toHaveCount(0);
  expect(await adopted(page, projectId, id)).toBe(false);
  await expect(page.locator(".xiaopai-badge")).toContainText("有结果");
  await expect(page.getByRole("alertdialog")).toHaveCount(0);
  await expect(panel(page).getByRole("button", { name: "开始制作", exact: true })).toHaveCount(0);
  expect(posts.filter(request => request.modality === "image")).toHaveLength(2);
  const made = providerCounts(await readMock());
  expect(made.text).toBe(before.text);
  expect(made.minimax + made.seedream).toBe(before.minimax + before.seedream + 2);

  const candidates = (await projectSnapshot(page, projectId)).takes;
  await send(page, "解释为什么上次生成1张失败");
  await expect(panel(page)).toContainText("先核对上次运行与错误信息");
  await expect(panel(page).getByRole("button", { name: "开始制作", exact: true })).toBeVisible();
  expect(requests).toHaveLength(2);
  expect(posts.filter(request => request.modality === "image")).toHaveLength(2);
  expect((await projectSnapshot(page, projectId)).takes).toEqual(candidates);
  expect(providerCounts(await readMock())).toEqual(made);
  expect(await adopted(page, projectId, id)).toBe(false);
});

test("当前卡出八张只打开现有数量确认，取消后没有图片提交", async ({ page }) => {
  const { projectId, id } = await newPoster(page, "八张确认取消");
  const requests = await xiaopaiTransport(page, [{ reply: "当前卡将制作八张图，先由原有数量确认核对。", steps: [], proposal: { kind: "generate", cardId: id, count: 8 }, issues: [] }]);
  const posts = runtimePosts(page);
  const before = providerCounts(await readMock());
  const initial = await projectSnapshot(page, projectId);
  await openXiaopai(page);
  await send(page, "给当前卡出8张");
  const confirmation = page.getByRole("alertdialog");
  await expect(confirmation).toHaveCount(1);
  await expect(confirmation.getByRole("heading", { name: "确认生成数量", exact: true })).toBeVisible();
  await expect(confirmation).toContainText("共 8 张图片");
  expect(posts.filter(request => request.modality === "image")).toHaveLength(0);
  await confirmation.getByRole("button", { name: "取消", exact: true }).click();
  await expect(confirmation).toHaveCount(0);
  await expect(card(page, id).locator(".node-candidate")).toHaveCount(0);
  expect(requests).toHaveLength(1);
  expect(posts).toHaveLength(1);
  expect(posts[0].modality).toBe("text");
  expect((await projectSnapshot(page, projectId)).takes ?? []).toEqual(initial.takes ?? []);
  expect(providerCounts(await readMock())).toEqual(before);
});

test("连续 Enter 只发起一次小拍文字请求", async ({ page }) => {
  await newPoster(page, "重复发送保护");
  let release!: () => void;
  const gate = new Promise<void>(resolve => { release = resolve; });
  const requests = await xiaopaiTransport(page, [{ answer: { reply: "可以先保留人物走向码头的动作，再讨论雨夜的光线。", steps: [], proposal: null, issues: [] }, wait: gate }]);
  const posts = runtimePosts(page);
  const before = providerCounts(await readMock());
  await openXiaopai(page);
  const input = panel(page).getByRole("textbox", { name: "给小拍的请求", exact: true });
  await input.fill("先讨论雨夜的光线，不要改文字或开始制作");
  try {
    // Both key events occur before React can replace this event-handler closure.
    // The synchronous request guard must prevent the second Enter from sending.
    await input.evaluate(element => {
      for (let index = 0; index < 2; index += 1) {
        element.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", code: "Enter", bubbles: true, cancelable: true }));
      }
    });
    await expect.poll(() => requests.length).toBe(1);
    await expect(panel(page).getByRole("button", { name: "停止后续步骤", exact: true })).toBeVisible();
    release();
    await expect(panel(page)).toContainText("可以先保留人物走向码头的动作");
    await expect(panel(page).getByRole("button", { name: "停止后续步骤", exact: true })).toHaveCount(0);
    expect(requests).toHaveLength(1);
    expect(posts).toHaveLength(1);
    expect(posts[0].modality).toBe("text");
    expect(providerCounts(await readMock())).toEqual(before);
  } finally { release(); }
});

test("桌面、窄窗口与剧本右栏的真实小拍面板留在视口内并保存视觉证据", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const { id } = await newPoster(page, "视觉验收");
  await xiaopaiTransport(page, [{ reply: "只调整当前图文卡的画面描述。原文保留，应用前可以逐项比较。", steps: [], proposal: { kind: "edit", cardId: id, title: "雨夜的旧港口", prompt: "雨夜的旧港口，人物撑伞走向码头，灯光倒映在水面。" }, issues: [] }]);
  const before = providerCounts(await readMock());
  await mkdir(visualEvidence, { recursive: true });
  await openXiaopai(page);
  await send(page, "把当前卡的画面改成雨夜，保留走向码头的动作");
  await expect(panel(page).getByRole("button", { name: "应用修改", exact: true })).toBeVisible();
  await insideViewport(page, panel(page));
  await insideViewport(page, panel(page).getByRole("textbox", { name: "给小拍的请求", exact: true }));
  await page.screenshot({ path: `${visualEvidence}/desktop.png`, fullPage: true, animations: "disabled" });

  await page.setViewportSize({ width: 390, height: 844 });
  await insideViewport(page, panel(page));
  await insideViewport(page, panel(page).getByRole("textbox", { name: "给小拍的请求", exact: true }));
  await expect(panel(page).getByRole("button", { name: "收起小拍", exact: true })).toBeVisible();
  await page.screenshot({ path: `${visualEvidence}/narrow.png`, fullPage: true, animations: "disabled" });

  await page.setViewportSize({ width: 1440, height: 900 });
  await panel(page).getByRole("button", { name: "收起小拍", exact: true }).click();
  const openScript = page.locator("article.graph-script").getByRole("button", { name: "打开剧本", exact: true });
  await openScript.focus();
  await page.keyboard.press("Enter");
  await expect(editor(page)).toBeVisible();
  await editor(page).getByRole("tablist", { name: "剧本右栏", exact: true }).getByRole("tab", { name: "小拍", exact: true }).click();
  await expect(panel(page)).toHaveCount(1);
  await insideViewport(page, panel(page));
  await expect(editor(page).getByRole("textbox", { name: "剧本创作指令", exact: true })).toHaveCount(0);
  await expect(editor(page).getByRole("textbox", { name: "给小拍的请求", exact: true })).toHaveCount(1);
  await insideViewport(page, editor(page).getByRole("textbox", { name: "给小拍的请求", exact: true }));
  await page.screenshot({ path: `${visualEvidence}/script.png`, fullPage: true, animations: "disabled" });
  expect(providerCounts(await readMock())).toEqual(before);
});

test("真实测试文字链路的非结构化回复显示固定错误，正文和媒体均不改动", async ({ page }) => {
  // No runtime route fixture: the request reaches the test Go API, worker and
  // local mock text provider. Its plain "ok" reply must fail strict parsing.
  const { projectId, id } = await newPoster(page, "真实文字回复保护");
  expect(new URL(page.url()).port).toBe("5174");
  const initial = await projectSnapshot(page, projectId);
  const entityText = (snapshot: typeof initial) => snapshot.entities.map((entity: StoredEntity) => ({ id: entity.id, title: entity.title, content: entity.content })).sort((a: StoredEntity, b: StoredEntity) => a.id.localeCompare(b.id));
  const mediaIds = (snapshot: typeof initial) => (snapshot.assets ?? []).filter((asset: { mimeType?: string }) => /^(image|video|audio)\//.test(asset.mimeType ?? "")).map((asset: { id: string }) => asset.id).sort();
  const posts = runtimePosts(page);
  const before = providerCounts(await readMock());
  await openXiaopai(page);
  await send(page, "先讨论当前画面的情绪与光线，不要修改文字或开始制作");
  await expect(panel(page).getByRole("alert")).toHaveText("小拍返回的操作无法核对，页面没有改动，可以重新说明要做什么。", { timeout: 60_000 });
  await expect(panel(page).getByRole("button", { name: "应用修改", exact: true })).toHaveCount(0);
  await expect(panel(page).getByRole("button", { name: "开始制作", exact: true })).toHaveCount(0);
  await expect(card(page, id).locator(".node-candidate")).toHaveCount(0);
  await expect(frameImage(page, id)).toHaveCount(0);
  const saved = await projectSnapshot(page, projectId);
  expect(entityText(saved)).toEqual(entityText(initial));
  expect(mediaIds(saved)).toEqual(mediaIds(initial));
  expect(posts).toHaveLength(1);
  expect(posts[0]).toMatchObject({ projectId, modality: "text", mode: "delegate", budget: { maxImages: 0, maxVideos: 0, maxAudio: 0 } });
  const after = providerCounts(await readMock());
  expect(after.text).toBe(before.text + 1);
  expect(after.minimax).toBe(before.minimax);
  expect(after.seedream).toBe(before.seedream);
});
