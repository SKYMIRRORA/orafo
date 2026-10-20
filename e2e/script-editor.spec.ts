import { mkdir } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { expect, test, type Locator, type Page } from "@playwright/test";
import { newStoryProject, projectSnapshot, readMock, signIn } from "./helpers";

type ScriptReply = { reply: string; document: string | null; issues: string[] };
type RuntimeRequest = { id: string; projectId: string; targetObjectId: string; modality: string; mode: string; goal: string; budget: { maxImages: number; maxVideos: number; maxAudio: number } };
type ReplyFixture = { answer: ScriptReply; wait?: Promise<void> };

const DOCUMENT = [
  "# 故事大纲", "", "## 概要设计", "",
  "快递员林舟在雨夜送出一封没有地址的信，沿途听见的旧事让他重新认识父亲。故事始终围绕一封信展开，人物的选择推动每一次相遇。", "",
  "## 故事简述", "",
  "临近停航的渡口只剩一盏灯。林舟循着信封上的旧邮戳找到守灯人，终于明白父亲曾在这里等过一个约定。", "",
  "# 人物小传", "", "## 林舟", "",
  "二十八岁的快递员，做事谨慎，不愿向陌生人求助。他误以为父亲从未关心自己，这次送信迫使他听完曾经被打断的往事。", "",
  "# 背景设定", "",
  "故事发生在秋季的沿海小城。旧渡口每晚十点停航，守灯人的值班记录和邮戳日期构成时间线，人物无法提前知道信件内容。", "",
  "# 场景设计", "", "渡口、邮局与狭长的雨巷。", "",
  "# 道具设计", "", "没有地址的信、旧邮戳与铜制台灯。", "",
  "# 分集剧本", "", "## 第一集", "", "林舟走进邮局，接到最后一封信。",
].join("\n");

const editor = (page: Page) => page.getByRole("dialog", { name: /^剧本编辑器/ });

async function settledStory(page: Page, title: string) {
  const id = await newStoryProject(page, title);
  const shot = await page.locator("article.graph-shot").first().getAttribute("data-node");
  await expect.poll(async () => {
    const snapshot = await projectSnapshot(page, id);
    return String(snapshot.entities.find((entity: { id: string }) => entity.id === shot)?.content ?? "").trim();
  }, { timeout: 60_000 }).not.toBe("");
  return id;
}

async function openScript(page: Page) {
  const launch = page.locator("article.graph-script").getByRole("button", { name: "打开剧本", exact: true });
  await launch.focus();
  await page.keyboard.press("Enter");
  await expect(editor(page)).toBeVisible();
  return editor(page);
}

async function chooseMode(page: Page, mode: "全能创作" | "剧本编导" | "导演执导") {
  const trigger = editor(page).getByRole("button", { name: "选择创作模式" });
  await trigger.click();
  const item = page.getByRole("menuitem", { name: new RegExp(`^${mode}`) });
  await item.focus();
  await page.keyboard.press("Enter");
  await expect(trigger).toContainText(mode);
}

async function sendInstruction(dialog: Locator, instruction: string) {
  await dialog.getByRole("textbox", { name: "剧本创作指令" }).fill(instruction);
  await dialog.getByRole("button", { name: "发送创作指令" }).click();
}

async function storedScript(page: Page, projectId: string, scriptId: string) {
  const snapshot = await projectSnapshot(page, projectId);
  const content = snapshot.entities.find((entity: { id: string }) => entity.id === scriptId)?.content;
  if (typeof content !== "string") return null;
  try {
    const envelope = JSON.parse(content);
    return envelope.format === "orafo-script-v1" ? envelope as { text: string; messages: { role: string; text: string }[]; studio?: { mode: string; section: string; issues: string[] } } : null;
  } catch { return null; }
}

async function scriptTransport(page: Page, fixtures: ReplyFixture[]) {
  const requests: RuntimeRequest[] = [];
  const runs = new Map<string, { request: RuntimeRequest; fixture: ReplyFixture }>();
  // The application still uses the real capabilities endpoint and commands API.
  // Only this page's ordinary text request and its result are supplied locally.
  await page.route(/\/api\/v1\/runtime\/runs(?:\?.*)?$/, async (route) => {
    if (route.request().method() !== "POST") return route.continue();
    const request = route.request().postDataJSON() as RuntimeRequest;
    if (request.modality !== "text" || !request.goal.includes("[[script-assistant:v1]]")) return route.continue();
    const fixture = fixtures[requests.length];
    requests.push(request);
    if (!fixture) return route.fulfill({ status: 400, json: { code: "unexpected_test_request" } });
    runs.set(request.id, { request, fixture });
    await route.fulfill({ status: 202, json: { id: request.id, state: "queued", modality: "text", planRevision: 1, scope: { projectId: request.projectId, objectIds: [request.targetObjectId] } } });
  });
  await page.route(/\/api\/v1\/runtime\/runs\/[^/?]+$/, async (route) => {
    const id = new URL(route.request().url()).pathname.split("/").at(-1)!;
    const run = runs.get(id);
    if (!run || route.request().method() !== "GET") return route.continue();
    await run.fixture.wait;
    await route.fulfill({ status: 200, json: { id, state: "succeeded", planRevision: 1, modality: "text", scope: { projectId: run.request.projectId, objectIds: [run.request.targetObjectId] }, result: { text: JSON.stringify(run.fixture.answer) } } });
  });
  return requests;
}

test("剧本节点打开全屏编辑器，三种模式对话并保存文稿和历史", async ({ page }) => {
  const requests = await scriptTransport(page, [
    { answer: { reply: "已按当前想法建立大纲、人物和背景，并保留一封信作为主线。", document: DOCUMENT, issues: [] } },
    { answer: { reply: "可以把主题放在听见与理解上，先讨论，不改动当前文稿。", document: null, issues: [] } },
  ]);
  await signIn(page);
  const projectId = await settledStory(page, `[验收] 剧本编辑与对话 ${Date.now()}`);
  const projectName = (await projectSnapshot(page, projectId)).project.name as string;
  const before = await readMock();
  const scriptId = await page.locator("article.graph-script").getAttribute("data-node");
  expect(scriptId).toBeTruthy();
  let dialog = await openScript(page);
  const box = await dialog.boundingBox();
  expect(box?.x).toBe(0);
  expect(box?.y).toBe(0);
  expect(box?.width).toBeGreaterThanOrEqual(1438);
  expect(box?.height).toBeGreaterThanOrEqual(898);
  const toc = dialog.getByRole("navigation", { name: "剧本目录" });
  for (const name of ["故事大纲", "人物小传", "背景设定", "场景设计", "道具设计", "分集剧本"]) {
    await expect(toc.getByRole("button", { name: new RegExp(`^${name}`) })).toBeVisible();
  }
  await chooseMode(page, "导演执导");
  await chooseMode(page, "全能创作");
  await expect(dialog.getByRole("button", { name: "到画布出图" })).toBeVisible();
  await expect(dialog.getByRole("button", { name: "到画布制作视频" })).toBeVisible();
  await chooseMode(page, "剧本编导");
  await sendInstruction(dialog, "按现有想法建立故事大纲、人物小传和背景设定");
  await expect(dialog.locator(".script-chat-turns")).toContainText("已按当前想法建立大纲");
  await expect(dialog.locator(".script-document-prose")).toContainText("人物的选择推动每一次相遇");
  expect(requests).toHaveLength(1);
  expect(requests[0]).toMatchObject({ projectId, targetObjectId: scriptId, modality: "text", mode: "delegate", budget: { maxImages: 0, maxVideos: 0, maxAudio: 0 } });
  expect(requests[0].goal).toContain("剧本编导");
  await toc.getByRole("button", { name: "人物小传", exact: true }).click();
  await expect(toc.getByRole("button", { name: "人物小传", exact: true })).toHaveAttribute("aria-current", "location");
  await chooseMode(page, "全能创作");
  await sendInstruction(dialog, "先讨论主题，不要修改剧本");
  await expect(dialog.locator(".script-chat-turns")).toContainText("可以把主题放在听见与理解上");
  await expect(dialog.locator(".script-document-prose")).toContainText("人物的选择推动每一次相遇");
  await expect.poll(async () => (await storedScript(page, projectId, scriptId!))?.messages.length).toBe(4);
  await expect.poll(async () => (await storedScript(page, projectId, scriptId!))?.studio?.mode).toBe("general");
  expect((await storedScript(page, projectId, scriptId!))?.text).toBe(DOCUMENT);
  expect(requests).toHaveLength(2);
  expect(requests[1].goal).toContain("全能创作");

  await page.reload();
  await expect(page.locator("article.graph-script")).toBeVisible();
  dialog = await openScript(page);
  await expect(dialog.getByRole("button", { name: "选择创作模式" })).toContainText("全能创作");
  await expect(dialog.locator(".script-chat-turns")).toContainText("可以把主题放在听见与理解上");
  await expect(dialog.locator(".script-document-prose")).toContainText("人物的选择推动每一次相遇");
  await dialog.getByRole("navigation", { name: "剧本目录" }).getByRole("button", { name: "故事大纲", exact: true }).click();
  const evidence = fileURLToPath(new URL("../evidence/script-editor-20261015/", import.meta.url));
  await mkdir(evidence, { recursive: true });
  await page.screenshot({ path: `${evidence}/desktop.png`, fullPage: true, animations: "disabled" });
  await dialog.getByRole("button", { name: "选择创作模式" }).click();
  await expect(page.getByRole("menuitem", { name: /^剧本编导/ })).toBeVisible();
  await expect(page.getByRole("menu")).toHaveCSS("opacity", "1");
  await page.screenshot({ path: `${evidence}/modes.png`, fullPage: true, animations: "disabled" });
  await page.keyboard.press("Escape");
  const after = await readMock();
  const ownText = (log: typeof after) => log.text.filter(call => call.prompt.includes('[[script-assistant:v1]]') && call.prompt.includes(projectName)).length;
  expect(ownText(after)).toBe(ownText(before));
});

test("一致性问题保留原稿，手改后迟到结果不能覆盖", async ({ page }) => {
  let release!: () => void;
  const gate = new Promise<void>((resolve) => { release = resolve; });
  const requests = await scriptTransport(page, [
    { answer: { reply: "父亲的到达时间与停航时间冲突，需要先确认。", document: "这份有冲突的稿子不能覆盖原稿", issues: ["父亲十点半到达，但渡船十点已经停航。"] } },
    { answer: { reply: "迟到的生成结果", document: "迟到的正文不能覆盖手动修改", issues: [] }, wait: gate },
  ]);
  await signIn(page);
  const projectId = await settledStory(page, `[验收] 剧本一致性保护 ${Date.now()}`);
  const scriptId = await page.locator("article.graph-script").getAttribute("data-node");
  expect(scriptId).toBeTruthy();
  let dialog = await openScript(page);
  await dialog.getByRole("button", { name: "编辑文稿", exact: true }).click();
  await dialog.getByRole("textbox", { name: "编辑完整剧本文稿" }).fill(DOCUMENT);
  await dialog.getByRole("button", { name: "阅读文稿", exact: true }).click();
  await sendInstruction(dialog, "请核对停航时间与父亲到达时间，再修订故事");
  await expect(dialog.getByRole("status")).toContainText("父亲十点半到达");
  await expect(dialog.locator(".script-document-prose")).toContainText("人物的选择推动每一次相遇");
  await expect.poll(async () => (await storedScript(page, projectId, scriptId!))?.studio?.issues).toEqual(["父亲十点半到达，但渡船十点已经停航。"]);
  expect((await storedScript(page, projectId, scriptId!))?.text).toBe(DOCUMENT);

  await sendInstruction(dialog, "保持既有设定，补充人物的行动动机");
  await expect.poll(() => requests.length).toBe(2);
  await expect(dialog.getByRole("button", { name: "停止创作" })).toBeVisible();
  const manual = `${DOCUMENT}\n\n手动确认：父亲九点半就已经到达渡口。`;
  await dialog.getByRole("button", { name: "编辑文稿", exact: true }).click();
  await dialog.getByRole("textbox", { name: "编辑完整剧本文稿" }).fill(manual);
  await dialog.getByRole("button", { name: "阅读文稿", exact: true }).click();
  release();
  await expect(dialog.getByRole("alert")).toContainText("正文已修改，这次结果没有写入");
  await expect(dialog.locator(".script-document-prose")).toContainText("父亲九点半就已经到达渡口");
  await expect(dialog.locator(".script-document-prose")).not.toContainText("迟到的正文");
  await expect.poll(async () => (await storedScript(page, projectId, scriptId!))?.text).toBe(manual);
  expect((await storedScript(page, projectId, scriptId!))?.messages).toHaveLength(2);
  await page.reload();
  await expect(page.locator("article.graph-script")).toBeVisible();
  dialog = await openScript(page);
  await expect(dialog.locator(".script-document-prose")).toContainText("父亲九点半就已经到达渡口");
  await expect(dialog.getByRole("status")).toContainText("父亲十点半到达");
});

test("真实测试后端的非结构化模型回复显示固定错误并保留原稿", async ({ page }) => {
  await signIn(page);
  const projectId = await settledStory(page, `[验收] 剧本模型回复校验 ${Date.now()}`);
  const projectName = (await projectSnapshot(page, projectId)).project.name as string;
  const before = await readMock();
  const modalities: string[] = [];
  page.on('request', request => {
    if (request.method() === 'POST' && /\/api\/v1\/runtime\/runs$/.test(new URL(request.url()).pathname)) modalities.push(request.postDataJSON().modality);
  });
  const scriptId = await page.locator("article.graph-script").getAttribute("data-node");
  expect(scriptId).toBeTruthy();
  const initial = await projectSnapshot(page, projectId);
  const original = initial.entities.find((entity: { id: string }) => entity.id === scriptId)?.content;
  const entityIds = initial.entities.map((entity: { id: string }) => entity.id).sort();
  const dialog = await openScript(page);
  await sendInstruction(dialog, "先讨论父子关系的主题，不要改动文稿");
  await expect(dialog.getByRole("alert")).toHaveText("助手返回的内容无法核对，剧本没有改动，可以重试。", { timeout: 60_000 });
  await expect(dialog.locator(".script-document-prose")).toContainText(String(original));
  const saved = await projectSnapshot(page, projectId);
  expect(saved.entities.find((entity: { id: string }) => entity.id === scriptId)?.content).toBe(original);
  expect(saved.entities.map((entity: { id: string }) => entity.id).sort()).toEqual(entityIds);
  await expect(page.locator("article.graph-script")).toHaveCount(1);
  const after = await readMock();
  const ownText = (log: typeof after) => log.text.filter(call => call.prompt.includes('[[script-assistant:v1]]') && call.prompt.includes(projectName)).length;
  expect(ownText(after)).toBe(ownText(before) + 1);
  expect(modalities).toEqual(['text']);
});
