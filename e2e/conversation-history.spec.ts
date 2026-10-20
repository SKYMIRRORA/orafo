import { mkdir } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { expect, test, type Page } from "@playwright/test";
import { card, newStoryProject, projectSnapshot, selectCard, shotId, signIn } from "./helpers";

type Reply = { reply: string; issues: string[]; proposal?: { title: string; prompt: string } | null; document?: string | null };
type Request = { id: string; projectId: string; targetObjectId: string; modality: string; goal: string; budget: { maxImages: number; maxVideos: number; maxAudio: number } };
type Fixture = { kind: "canvas" | "script"; answer: Reply; wait?: Promise<void> };
type Session = { messages: { role: string; text: string }[]; issues: string[]; proposal?: { title: string; prompt: string } };
type Script = { text: string; messages: { role: string; text: string }[]; studio?: { nodeSessions?: Record<string, Session> } };

const evidence = fileURLToPath(new URL("../evidence/conversation-history-20261018/", import.meta.url));
const assistant = (page: Page) => page.getByRole("complementary", { name: "创作助手", exact: true });
const history = (page: Page) => page.getByRole("dialog", { name: "历史对话", exact: true });
const items = (page: Page) => history(page).locator("button.workspace-history-item");
const TOPIC_A = "讨论雨巷的光线，不要修改节点";
const TOPIC_B = "讨论渡口的声音，不要修改节点";
const SCRIPT_TOPIC = "讨论人物为什么坚持送信，不要修改剧本";

async function textReplies(page: Page, fixtures: Fixture[]) {
  const requests: Request[] = [];
  const media: Request[] = [];
  const runs = new Map<string, { request: Request; fixture: Fixture }>();
  // Supply only this page's strict assistant text response. Project creation,
  // film planning, capabilities and all persistence use the isolated Go profile.
  // The generic mock text provider returns plain `ok`, which is intentionally
  // rejected by the assistant JSON parser and cannot represent this UI flow.
  await page.route(/\/api\/v1\/runtime\/runs(?:\?.*)?$/, async route => {
    if (route.request().method() !== "POST") return route.continue();
    const request = route.request().postDataJSON() as Request;
    if (request.modality !== "text") { media.push(request); return route.continue(); }
    const kind = request.goal.includes("[[canvas-assistant:v1]]") ? "canvas" : request.goal.includes("[[script-assistant:v1]]") ? "script" : null;
    if (!kind) return route.continue();
    const fixture = fixtures[requests.length];
    requests.push(request);
    if (!fixture || fixture.kind !== kind) return route.fulfill({ status: 400, json: { code: "unexpected_history_test_request" } });
    runs.set(request.id, { request, fixture });
    await route.fulfill({ status: 202, json: { id: request.id, state: "queued", modality: "text", planRevision: 1, scope: { projectId: request.projectId, objectIds: [request.targetObjectId] } } });
  });
  await page.route(/\/api\/v1\/runtime\/runs\/[^/?]+$/, async route => {
    const id = new URL(route.request().url()).pathname.split("/").at(-1)!;
    const run = runs.get(id);
    if (!run || route.request().method() !== "GET") return route.continue();
    await run.fixture.wait;
    await route.fulfill({ status: 200, json: { id, state: "succeeded", modality: "text", planRevision: 1, scope: { projectId: run.request.projectId, objectIds: [run.request.targetObjectId] }, result: { text: JSON.stringify(run.fixture.answer) } } });
  });
  return { requests, media };
}

async function savedEntity(page: Page, projectId: string, id: string) {
  const snapshot = await projectSnapshot(page, projectId);
  return snapshot.entities.find((entity: { id: string }) => entity.id === id) as { id: string; title: string; content: string } | undefined;
}

async function savedScript(page: Page, projectId: string, scriptId: string): Promise<Script> {
  const entity = await savedEntity(page, projectId, scriptId);
  try {
    const envelope = JSON.parse(entity?.content ?? "");
    if (envelope.format === "orafo-script-v1") return envelope as Script;
  } catch { /* A new script may still be plain text before its first chat. */ }
  return { text: entity?.content ?? "", messages: [] };
}

async function makeProject(page: Page, title: string) {
  page.setDefaultTimeout(20_000);
  await signIn(page);
  const projectId = await newStoryProject(page, title);
  const id = await shotId(page, 0);
  await expect.poll(async () => (await savedEntity(page, projectId, id))?.content.trim() ?? "", { timeout: 60_000 }).not.toBe("");
  const scriptId = await page.locator("article.graph-script").getAttribute("data-node");
  expect(scriptId).toBeTruthy();
  return { projectId, id, scriptId: scriptId! };
}

async function send(page: Page, instruction: string) {
  await assistant(page).getByRole("textbox", { name: "给创作助手的要求" }).fill(instruction);
  await assistant(page).getByRole("button", { name: "发送创作要求", exact: true }).click();
}

async function openHistory(page: Page) {
  await assistant(page).getByRole("button", { name: "历史对话", exact: true }).click();
  await expect(history(page)).toBeVisible();
  await expect(history(page).getByPlaceholder("搜索历史对话")).toBeFocused();
  return history(page);
}

async function assertHistoryGeometry(page: Page, filename: string) {
  await mkdir(evidence, { recursive: true });
  await page.screenshot({ path: `${evidence}/${filename}`, fullPage: true, animations: "disabled" });
  const bounds = await history(page).boundingBox();
  const viewport = page.viewportSize()!;
  expect(bounds).not.toBeNull();
  expect(bounds!.x).toBeGreaterThanOrEqual(0);
  expect(bounds!.y).toBeGreaterThanOrEqual(0);
  expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(viewport.width);
  expect(bounds!.y + bounds!.height).toBeLessThanOrEqual(viewport.height);
  if (viewport.width >= 800) expect(bounds!.width).toBe(400);
  for (const row of await items(page).all()) {
    const box = await row.boundingBox();
    expect(box!.height).toBeGreaterThanOrEqual(44);
  }
  const horizontalOverflow = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth);
  expect(horizontalOverflow).toBe(false);
}

test("历史对话保留节点与剧本主题，搜索恢复和刷新不丢消息或改原稿", async ({ page }) => {
  test.setTimeout(180_000);
  let release!: () => void;
  const gate = new Promise<void>(resolve => { release = resolve; });
  const transport = await textReplies(page, [
    { kind: "script", answer: { reply: "人物送信的动机可以继续讨论，现有文稿保持原样。", document: null, issues: [] } },
    { kind: "canvas", answer: { reply: "让暖窗照亮信封，雨巷保留冷光，铜灯的层次留待现场核对。", proposal: null, issues: [] } },
    { kind: "canvas", answer: { reply: "这份护信动作提案等待你确认。", proposal: { title: "未采用的护信动作", prompt: "这份提案只供审阅，历史恢复不能把它重新变成可采用的修改。" }, issues: [] } },
    { kind: "canvas", answer: { reply: "渡口的汽笛可以用来提示空间，需要先核对停航时刻。", proposal: null, issues: ["历史讨论中的停航时刻尚未核对。"] } },
    { kind: "canvas", answer: { reply: "新主题的雨声讨论已经完成。", proposal: null, issues: [] }, wait: gate },
  ]);
  try {
    const { projectId, id, scriptId } = await makeProject(page, `[验收] 历史对话 ${Date.now()}`);
    const original = await savedEntity(page, projectId, id);
    const originalScript = (await savedScript(page, projectId, scriptId)).text;

    const launch = page.locator("article.graph-script").getByRole("button", { name: "打开剧本", exact: true });
    await launch.focus();
    await page.keyboard.press("Enter");
    const scriptEditor = page.getByRole("dialog", { name: /^剧本编辑器/ });
    await scriptEditor.getByRole("textbox", { name: "剧本创作指令" }).fill(SCRIPT_TOPIC);
    await scriptEditor.getByRole("button", { name: "发送创作指令", exact: true }).click();
    await expect(scriptEditor.locator(".script-chat-turns")).toContainText("人物送信的动机可以继续讨论");
    await scriptEditor.getByRole("button", { name: "返回画布", exact: true }).click();
    await selectCard(page, id);
    await send(page, TOPIC_A);
    await expect(assistant(page).getByRole("log")).toContainText("铜灯的层次留待现场核对");
    await send(page, "请修改当前分镜的护信动作，给我一份完整描述供审阅");
    await expect(assistant(page).getByRole("region", { name: "待确认的修改建议" })).toContainText("未采用的护信动作");
    await expect.poll(async () => (await savedScript(page, projectId, scriptId)).studio?.nodeSessions?.[id]?.messages.length).toBe(4);
    await assistant(page).getByRole("button", { name: "新建对话", exact: true }).click();
    await expect(assistant(page).getByRole("log")).not.toContainText(TOPIC_A);
    await expect(assistant(page).getByRole("region", { name: "待确认的修改建议" })).toHaveCount(0);
    await send(page, TOPIC_B);
    await expect(assistant(page).getByRole("log")).toContainText("渡口的汽笛");
    await expect(assistant(page).getByRole("status")).toContainText("停航时刻尚未核对");

    await openHistory(page);
    await expect(items(page)).toHaveCount(3);
    await expect(items(page).filter({ hasText: TOPIC_B })).toHaveAttribute("aria-current", "true");
    await expect(items(page).filter({ hasText: SCRIPT_TOPIC })).toContainText("剧本");
    await assertHistoryGeometry(page, "desktop-history.png");
    const search = history(page).getByPlaceholder("搜索历史对话");
    await search.fill("铜灯");
    await expect(items(page)).toHaveCount(1);
    await expect(items(page)).toContainText(TOPIC_A);
    await search.fill("没有这个历史主题");
    await expect(items(page)).toHaveCount(0);
    await expect(history(page).getByRole("status")).toHaveText("没有找到相关对话");
    await search.fill(TOPIC_A);
    await expect(items(page)).toHaveCount(1);
    await page.keyboard.press("Escape");
    await expect(history(page)).toHaveCount(0);
    await expect(assistant(page).getByRole("button", { name: "历史对话", exact: true })).toBeFocused();

    await openHistory(page);
    await expect(history(page).getByPlaceholder("搜索历史对话")).toHaveValue("");
    await items(page).filter({ hasText: TOPIC_A }).click();
    await expect(history(page)).toHaveCount(0);
    await expect(assistant(page).getByRole("log")).toContainText("铜灯的层次留待现场核对");
    await expect(assistant(page).getByRole("log")).toContainText("这份护信动作提案等待你确认");
    await expect(assistant(page).getByRole("region", { name: "待确认的修改建议" })).toHaveCount(0);
    await expect(assistant(page).locator(".workspace-proposal-issues")).toHaveCount(0);
    await expect.poll(async () => (await savedScript(page, projectId, scriptId)).studio?.nodeSessions?.[id]?.issues).toEqual([]);
    expect((await savedScript(page, projectId, scriptId)).studio?.nodeSessions?.[id]?.proposal).toBeUndefined();
    expect((await savedEntity(page, projectId, id))?.content).toBe(original?.content);
    expect((await savedEntity(page, projectId, id))?.title).toBe(original?.title);
    expect((await savedScript(page, projectId, scriptId)).text).toBe(originalScript);

    await page.reload();
    await expect(card(page, id)).toBeVisible();
    await selectCard(page, id);
    await expect(assistant(page).getByRole("log")).toContainText("铜灯的层次留待现场核对");
    await expect(assistant(page).getByRole("region", { name: "待确认的修改建议" })).toHaveCount(0);
    await openHistory(page);
    await expect(items(page)).toHaveCount(3);
    await expect(items(page).filter({ hasText: TOPIC_A })).toHaveAttribute("aria-current", "true");
    await items(page).filter({ hasText: SCRIPT_TOPIC }).click();
    await expect(assistant(page).getByRole("log")).toContainText("人物送信的动机可以继续讨论");
    await openHistory(page);
    await items(page).filter({ hasText: TOPIC_A }).click();
    await assistant(page).getByRole("button", { name: "新建对话", exact: true }).click();
    await expect(assistant(page).getByRole("log")).not.toContainText(TOPIC_A);
    await openHistory(page);
    await expect(items(page)).toHaveCount(3);
    await expect(items(page).filter({ hasText: TOPIC_A })).toHaveCount(1);
    await expect(items(page).filter({ hasText: TOPIC_B })).toHaveCount(1);
    await page.keyboard.press("Escape");

    await send(page, "讨论新主题里的雨声，不要修改节点");
    await expect(assistant(page).getByRole("button", { name: "停止创作", exact: true })).toBeVisible();
    await expect(assistant(page).getByRole("button", { name: "新建对话", exact: true })).toBeDisabled();
    await openHistory(page);
    await expect(items(page).filter({ hasText: TOPIC_A })).toBeDisabled();
    await expect(items(page).filter({ hasText: TOPIC_B })).toBeDisabled();
    await expect(items(page).filter({ hasText: SCRIPT_TOPIC })).toBeEnabled();
    await page.keyboard.press("Escape");
    release();
    await expect(assistant(page).getByRole("log")).toContainText("新主题的雨声讨论已经完成");
    expect(transport.requests).toHaveLength(5);
    expect(transport.media).toHaveLength(0);
    for (const request of transport.requests) expect(request.budget).toMatchObject({ maxImages: 0, maxVideos: 0, maxAudio: 0 });
    expect((await savedEntity(page, projectId, id))?.content).toBe(original?.content);
    expect((await savedScript(page, projectId, scriptId)).text).toBe(originalScript);
  } finally { release(); }
});

test.describe("历史对话窄屏触控", () => {
  test.use({ hasTouch: true, viewport: { width: 390, height: 844 } });

  test("390 和 320 宽度搜索浮层不溢出，历史行保留 44px 点击高度", async ({ page }) => {
    test.setTimeout(150_000);
    const transport = await textReplies(page, [{ kind: "canvas", answer: { reply: "手机主题只讨论光线，保持当前节点原稿。", proposal: null, issues: [] } }]);
    // The shared new-project helper uses the desktop navigation button. Keep
    // setup at that size, then exercise history in this same touch context.
    await page.setViewportSize({ width: 1440, height: 900 });
    const { id } = await makeProject(page, `[验收] 触控历史 ${Date.now()}`);
    await selectCard(page, id);
    await send(page, TOPIC_A);
    await expect(assistant(page).getByRole("log")).toContainText("手机主题只讨论光线");
    for (const viewport of [{ width: 390, height: 844 }, { width: 320, height: 640 }]) {
      await page.setViewportSize(viewport);
      const trigger = assistant(page).getByRole("button", { name: "历史对话", exact: true });
      const triggerBounds = await trigger.boundingBox();
      expect(triggerBounds).not.toBeNull();
      expect(triggerBounds!.width).toBeGreaterThanOrEqual(44);
      expect(triggerBounds!.height).toBeGreaterThanOrEqual(44);
      expect(triggerBounds!.x).toBeGreaterThanOrEqual(0);
      expect(triggerBounds!.y).toBeGreaterThanOrEqual(0);
      expect(triggerBounds!.x + triggerBounds!.width).toBeLessThanOrEqual(viewport.width);
      expect(triggerBounds!.y + triggerBounds!.height).toBeLessThanOrEqual(viewport.height);
      await openHistory(page);
      await expect(items(page)).toHaveCount(1);
      await expect(items(page)).toHaveAttribute("aria-current", "true");
      await assertHistoryGeometry(page, `touch-${viewport.width}-history.png`);
      await history(page).getByPlaceholder("搜索历史对话").fill("手机主题");
      await expect(items(page)).toHaveCount(1);
      await items(page).click();
      await expect(history(page)).toHaveCount(0);
      await expect(assistant(page).getByRole("log")).toContainText("手机主题只讨论光线");
    }
    expect(transport.requests).toHaveLength(1);
    expect(transport.media).toHaveLength(0);
  });
});
