import { expect, test, type Locator, type Page } from "@playwright/test";
import { card, newStoryProject, projectSnapshot, selectCard, shotId, signIn } from "./helpers";

type TextReply = { reply: string; issues: string[]; proposal?: { title: string; prompt: string } | null; document?: string | null };
type RuntimeRequest = { id: string; projectId: string; targetObjectId: string; modality: string; goal: string };
type Fixture = { kind: "canvas" | "script"; state: string; answer: TextReply; wait?: Promise<void> };
type StoredTask = { runId: string; projectId: string; cardId: string; state: string; sourceHash: string };
type ScriptContent = { text: string; messages: { role: string; text: string }[]; studio?: { mode?: string; section?: string } };

const HISTORY_KEY = "orafo:private:text-task-history:v1";
const assistant = (page: Page) => page.getByRole("complementary", { name: "创作助手" });
const editor = (page: Page) => page.getByRole("dialog", { name: /^剧本编辑器/ });

async function storedEntity(page: Page, projectId: string, entityId: string) {
  const snapshot = await projectSnapshot(page, projectId);
  return snapshot.entities.find((entity: { id: string }) => entity.id === entityId) as { id: string; title: string; content: string } | undefined;
}

async function storedScript(page: Page, projectId: string, scriptId: string): Promise<ScriptContent | null> {
  const entity = await storedEntity(page, projectId, scriptId);
  if (!entity) return null;
  try {
    const value = JSON.parse(entity.content);
    return value.format === "orafo-script-v1" ? value as ScriptContent : null;
  } catch { return { text: entity.content, messages: [] }; }
}

async function savedTasks(page: Page, projectId: string): Promise<StoredTask[]> {
  return page.evaluate(({ key, id }) => {
    const value = JSON.parse(localStorage.getItem(key) ?? "null");
    return (value?.tasks ?? []).filter((task: StoredTask) => task.projectId === id);
  }, { key: HISTORY_KEY, id: projectId });
}

async function settledStory(page: Page, title: string) {
  const projectId = await newStoryProject(page, title);
  const id = await shotId(page, 0);
  await expect.poll(async () => (await storedEntity(page, projectId, id))?.content?.trim() ?? "", { timeout: 60_000 }).not.toBe("");
  const scriptId = await page.locator("article.graph-script").getAttribute("data-node");
  expect(scriptId).toBeTruthy();
  return { projectId, id, scriptId: scriptId! };
}

async function sendNode(page: Page, instruction: string) {
  await assistant(page).getByRole("textbox", { name: "给创作助手的要求" }).fill(instruction);
  await assistant(page).getByRole("button", { name: "发送创作要求", exact: true }).click();
}

async function openHistory(page: Page, scope?: Locator) {
  const history = (scope ?? page).locator("details.workspace-text-tasks:visible").first();
  await expect(history).toBeVisible();
  if (await history.getAttribute("open") === null) await history.locator("summary").click();
  await expect(history.getByRole("button", { name: "刷新", exact: true })).toBeVisible();
  return history;
}

async function openScript(page: Page) {
  const launch = page.locator("article.graph-script").getByRole("button", { name: "打开剧本", exact: true });
  await launch.focus();
  await page.keyboard.press("Enter");
  await expect(editor(page)).toBeVisible();
  return editor(page);
}

async function sendScript(dialog: Locator, instruction: string) {
  await dialog.getByRole("textbox", { name: "剧本创作指令" }).fill(instruction);
  await dialog.getByRole("button", { name: "发送创作指令", exact: true }).click();
}

async function textTransport(page: Page, fixtures: Fixture[]) {
  const requests: RuntimeRequest[] = [];
  const gets: string[] = [];
  const cancellations: { runId: string; body: { kind?: string; expectedPlanRevision?: number } }[] = [];
  const runs = new Map<string, { request: RuntimeRequest; fixture: Fixture }>();
  // Only this page's assistant runs are fixtures. Capabilities, film planning,
  // project reads and commands still go to the local test Go backend.
  await page.route(/\/api\/v1\/runtime\/runs(?:\?.*)?$/, async route => {
    if (route.request().method() !== "POST") return route.continue();
    const request = route.request().postDataJSON() as RuntimeRequest;
    const kind = request.goal?.includes("[[canvas-assistant:v1]]") ? "canvas" : request.goal?.includes("[[script-assistant:v1]]") ? "script" : null;
    if (request.modality !== "text" || !kind) return route.continue();
    const fixture = fixtures[requests.length];
    requests.push(request);
    if (!fixture || fixture.kind !== kind) return route.fulfill({ status: 400, json: { code: "unexpected_test_request" } });
    runs.set(request.id, { request, fixture });
    await route.fulfill({ status: 202, json: { id: request.id, state: "queued", modality: "text", planRevision: 1, scope: { projectId: request.projectId, objectIds: [request.targetObjectId] } } });
  });
  await page.route(/\/api\/v1\/runtime\/runs\/[^/?]+$/, async route => {
    const id = new URL(route.request().url()).pathname.split("/").at(-1)!;
    const run = runs.get(id);
    if (!run || route.request().method() !== "GET") return route.continue();
    gets.push(id);
    // Capture the response before a gate: a success already in flight may
    // arrive after cancellation, just as a provider result may race a stop.
    const json = { id, state: run.fixture.state, modality: "text", planRevision: 1, scope: { projectId: run.request.projectId, objectIds: [run.request.targetObjectId] }, result: run.fixture.state === "succeeded" ? { text: JSON.stringify(run.fixture.answer) } : null, createdAt: "2026-10-15T00:00:00Z", updatedAt: "2026-10-15T00:00:00Z" };
    if (run.fixture.wait) {
      await run.fixture.wait;
      // The caller deliberately aborts the gated fetch in the cancellation test.
      await route.fulfill({ status: 200, json }).catch(() => undefined);
    } else await route.fulfill({ status: 200, json });
  });
  await page.route(/\/api\/v1\/runtime\/runs\/[^/?]+\/inputs$/, async route => {
    const id = new URL(route.request().url()).pathname.split("/").at(-2)!;
    const run = runs.get(id);
    if (!run || route.request().method() !== "POST") return route.continue();
    const body = route.request().postDataJSON() as { kind?: string; expectedPlanRevision?: number };
    cancellations.push({ runId: id, body });
    if (body.kind === "cancel") run.fixture.state = "cancelled";
    await route.fulfill({ status: 202, json: { receipt: "accepted" } });
  });
  return { requests, gets, cancellations };
}

test("文字任务刷新后只查询原回复，明确恢复并采用后由真实命令保存", async ({ page }) => {
  const revision = { title: "邮局门前的来信", prompt: "雨夜中景。快递员在邮局门前护住信封，先核对旧邮戳，再抬头看向渡口的灯。" };
  const fixture: Fixture = { kind: "canvas", state: "running", answer: { reply: "这份镜头描述可以审阅后采用。", proposal: revision, issues: [] } };
  const transport = await textTransport(page, [fixture]);
  await signIn(page);
  const { projectId, id } = await settledStory(page, `[验收] 文字记录刷新恢复 ${Date.now()}`);
  const original = await storedEntity(page, projectId, id);
  expect(original).toBeTruthy();
  const commands: string[] = [];
  page.on("request", request => { if (request.method() === "POST" && new URL(request.url()).pathname === `/api/v1/projects/${projectId}/commands`) commands.push(request.postData() ?? ""); });
  await selectCard(page, id);
  await sendNode(page, "请修改当前分镜名称和完整描述，补充核对邮戳的动作");
  await expect.poll(() => transport.requests.length).toBe(1);
  await expect.poll(async () => (await savedTasks(page, projectId))[0]?.runId).toBe(transport.requests[0].id);
  await expect.poll(() => transport.gets.length).toBeGreaterThan(0);
  expect((await savedTasks(page, projectId))[0]).toMatchObject({ cardId: id, projectId });
  expect((await savedTasks(page, projectId))[0].sourceHash).toMatch(/^[a-f0-9]{64}$/);
  await page.reload();
  await expect(card(page, id)).toBeVisible();
  await selectCard(page, id);
  fixture.state = "succeeded";
  const history = await openHistory(page);
  await history.getByRole("button", { name: "刷新", exact: true }).click();
  await expect(history.locator(".workspace-text-task-state")).toHaveText("已完成");
  await history.getByRole("button", { name: "查看回复", exact: true }).click();
  const review = page.getByRole("dialog", { name: "文字创作回复", exact: true });
  await expect(review).toContainText(fixture.answer.reply);
  expect((await storedEntity(page, projectId, id))?.content).toBe(original!.content);
  await expect(assistant(page).getByRole("region", { name: "待确认的修改建议" })).toHaveCount(0);
  await review.getByRole("button", { name: "恢复到当前对话", exact: true }).click();
  const proposal = assistant(page).getByRole("region", { name: "待确认的修改建议" });
  await expect(proposal).toContainText(revision.prompt);
  expect((await storedEntity(page, projectId, id))?.content).toBe(original!.content);
  expect(transport.requests).toHaveLength(1);
  await proposal.getByRole("button", { name: "采用修改", exact: true }).click();
  await expect.poll(async () => (await storedEntity(page, projectId, id))?.content).toBe(revision.prompt);
  await expect.poll(async () => (await storedEntity(page, projectId, id))?.title).toBe(revision.title);
  expect(commands.some(body => body.includes(revision.prompt))).toBe(true);
  await page.reload();
  await expect(card(page, id)).toBeVisible();
  expect((await storedEntity(page, projectId, id))?.content).toBe(revision.prompt);
  expect(transport.requests).toHaveLength(1);
});

test("旧上下文的文字回复刷新后可只读查看，不能恢复覆盖手改描述", async ({ page }) => {
  const fixture: Fixture = { kind: "canvas", state: "running", answer: { reply: "这份原回复只适用于修改前的镜头。", proposal: { title: "不应采用的旧镜头", prompt: "旧方案不能覆盖后来手动确认的描述。" }, issues: [] } };
  const transport = await textTransport(page, [fixture]);
  await signIn(page);
  const { projectId, id } = await settledStory(page, `[验收] 文字记录旧上下文 ${Date.now()}`);
  await selectCard(page, id);
  await sendNode(page, "请修改当前镜头，补充邮局门前的等待动作");
  await expect.poll(async () => (await savedTasks(page, projectId)).length).toBe(1);
  await page.reload();
  await expect(card(page, id)).toBeVisible();
  await selectCard(page, id);
  const manual = "手动确认：快递员九点半已经离开邮局，沿雨巷走向渡口，信仍完好地藏在衣襟里。";
  await assistant(page).getByRole("tab", { name: "Prompt", exact: true }).click();
  await page.getByRole("textbox", { name: "提示词", exact: true }).fill(manual);
  await page.getByRole("tab", { name: "Agent", exact: true }).click();
  await expect.poll(async () => (await storedEntity(page, projectId, id))?.content).toBe(manual);
  fixture.state = "succeeded";
  const history = await openHistory(page);
  await history.getByRole("button", { name: "刷新", exact: true }).click();
  await expect(history.locator(".workspace-text-task-state")).toHaveText("已完成");
  await history.getByRole("button", { name: "查看回复", exact: true }).click();
  const review = page.getByRole("dialog", { name: "文字创作回复", exact: true });
  await expect(review).toContainText(fixture.answer.reply);
  await expect(review).toContainText("仅查看，不会覆盖当前内容");
  await expect(review.getByRole("button", { name: "恢复到当前对话", exact: true })).toHaveCount(0);
  expect((await storedEntity(page, projectId, id))?.content).toBe(manual);
  expect(transport.requests).toHaveLength(1);
});

test("剧本讨论中的合法篡改文稿被拦截，切换章节后迟到稿也不覆盖", async ({ page }) => {
  const document = "# 故事大纲\n\n快递员在雨夜收到一封信，决定先核对邮戳，再去渡口寻找守灯人。\n\n# 人物小传\n\n林舟是一名谨慎的快递员，尚不知道寄信者是谁。\n\n# 背景设定\n\n旧渡口每晚十点停航，人物只能通过实际调查得知旧事。";
  let release!: () => void;
  const gate = new Promise<void>(resolve => { release = resolve; });
  const fixtures: Fixture[] = [
    { kind: "script", state: "succeeded", answer: { reply: "先讨论雨夜开场的情绪，正文保持原样。", document: document.replace("收到一封信", "收到一张空白纸"), issues: [] } },
    { kind: "script", state: "succeeded", wait: gate, answer: { reply: "这份迟到的旧章节回复不应进入对话。", document: document.replace("收到一封信", "收到一份迟到的旧稿"), issues: [] } },
  ];
  const transport = await textTransport(page, fixtures);
  await signIn(page);
  const { projectId, scriptId } = await settledStory(page, `[验收] 剧本讨论与章节保护 ${Date.now()}`);
  const dialog = await openScript(page);
  await dialog.getByRole("button", { name: "编辑文稿", exact: true }).click();
  await dialog.getByRole("textbox", { name: "编辑完整剧本文稿" }).fill(document);
  await dialog.getByRole("button", { name: "阅读文稿", exact: true }).click();
  await expect.poll(async () => (await storedScript(page, projectId, scriptId))?.text).toBe(document);
  await sendScript(dialog, "先讨论开场情绪，不要修改文稿");
  await expect(dialog.locator(".script-chat-turns")).toContainText(fixtures[0].answer.reply);
  await expect.poll(async () => (await storedScript(page, projectId, scriptId))?.messages.length).toBe(2);
  expect((await storedScript(page, projectId, scriptId))?.text).toBe(document);
  await expect(dialog.locator(".script-document-prose")).not.toContainText("空白纸");
  try {
    await sendScript(dialog, "修改故事大纲，补充雨夜的转折");
    await expect.poll(() => transport.requests.length).toBe(2);
    await expect.poll(() => transport.gets.filter(id => id === transport.requests[1].id).length).toBeGreaterThan(0);
    await dialog.getByRole("navigation", { name: "剧本目录" }).getByRole("button", { name: "人物小传", exact: true }).click();
    await expect.poll(() => transport.cancellations.length).toBe(1);
    expect(transport.cancellations[0]).toMatchObject({ runId: transport.requests[1].id, body: { kind: "cancel", expectedPlanRevision: 1 } });
    release();
    await expect(dialog.locator(".script-document-prose")).toContainText("一封信");
    await expect(dialog.locator(".script-document-prose")).not.toContainText("迟到的旧稿");
    await expect(dialog.locator(".script-chat-turns")).not.toContainText(fixtures[1].answer.reply);
    await expect.poll(async () => (await storedScript(page, projectId, scriptId))?.studio?.section).toBe("characters");
    expect((await storedScript(page, projectId, scriptId))?.text).toBe(document);
    expect((await storedScript(page, projectId, scriptId))?.messages).toHaveLength(2);
    expect(transport.requests).toHaveLength(2);
  } finally { release(); }
});

test("剧本文字任务刷新后可鼠标查看再恢复，写入正文与对话且不重发模型", async ({ page }) => {
  const document = [
    "# 故事大纲", "", "林舟在雨夜送出一封没有地址的信。他先核对旧邮戳，再去渡口寻找守灯人，故事围绕他对父亲的误解逐步展开。", "",
    "# 人物小传", "", "林舟是一名二十八岁的快递员，做事谨慎，随身携带防水信袋。他尚不知道寄信者是谁，希望通过实际调查找到线索，无法提前得知信中内容。", "",
    "# 背景设定", "", "故事发生在沿海旧城的秋季雨夜，旧渡口每晚十点停航，邮局和渡口之间只连接着一条雨巷。人物行动与调查必须遵守现实时间和空间关系。", "",
    "# 场景设计", "", "邮局门前、雨巷和渡口。", "",
    "# 分集剧本", "", "第一集尚未起草。",
  ].join("\n");
  const addition = "转折发生在渡口灯熄灭的一刻：林舟发现守灯人的登记簿里，留着父亲多年以前的签名。";
  const revision = document.replace("故事围绕他对父亲的误解逐步展开。", `故事围绕他对父亲的误解逐步展开。\n\n${addition}`);
  const fixture: Fixture = { kind: "script", state: "running", answer: { reply: "已补充渡口停灯与登记簿带来的故事转折，其他章节保持原样。", document: revision, issues: [] } };
  const transport = await textTransport(page, [fixture]);
  await signIn(page);
  const { projectId, scriptId } = await settledStory(page, `[验收] 剧本记录刷新恢复 ${Date.now()}`);
  const commands: string[] = [];
  page.on("request", request => { if (request.method() === "POST" && new URL(request.url()).pathname === `/api/v1/projects/${projectId}/commands`) commands.push(request.postData() ?? ""); });
  let dialog = await openScript(page);
  await dialog.getByRole("button", { name: "编辑文稿", exact: true }).click();
  await dialog.getByRole("textbox", { name: "编辑完整剧本文稿" }).fill(document);
  await dialog.getByRole("button", { name: "阅读文稿", exact: true }).click();
  await dialog.getByRole("button", { name: "选择创作模式", exact: true }).click();
  const screenwriter = page.getByRole("menuitem", { name: /^剧本编导/ });
  await screenwriter.focus();
  await page.keyboard.press("Enter");
  await dialog.getByRole("navigation", { name: "剧本目录" }).getByRole("button", { name: "故事大纲", exact: true }).click();
  await expect.poll(async () => (await storedScript(page, projectId, scriptId))?.text).toBe(document);
  await expect.poll(async () => (await storedScript(page, projectId, scriptId))?.studio?.mode).toBe("screenwriter");
  await expect.poll(async () => (await storedScript(page, projectId, scriptId))?.studio?.section).toBe("outline");
  await sendScript(dialog, "修改故事大纲，补充渡口灯熄灭时的新转折，保留人物与背景章节");
  await expect.poll(() => transport.requests.length).toBe(1);
  await expect.poll(async () => (await savedTasks(page, projectId))[0]?.runId).toBe(transport.requests[0].id);
  await expect.poll(() => transport.gets.length).toBeGreaterThan(0);
  expect(transport.requests[0]).toMatchObject({ projectId, targetObjectId: scriptId, modality: "text" });
  await page.reload();
  await expect(page.locator("article.graph-script")).toBeVisible();
  dialog = await openScript(page);
  await expect(dialog.getByRole("button", { name: "选择创作模式", exact: true })).toContainText("剧本编导");
  fixture.state = "succeeded";
  const history = await openHistory(page, dialog);
  await history.getByRole("button", { name: "刷新", exact: true }).click();
  await expect(history.locator(".workspace-text-task-state")).toHaveText("已完成");
  await history.getByRole("button", { name: "查看回复", exact: true }).click();
  const review = page.getByRole("dialog", { name: "文字创作回复", exact: true });
  await expect(review).toContainText(fixture.answer.reply);
  expect((await storedScript(page, projectId, scriptId))?.text).toBe(document);
  expect((await storedScript(page, projectId, scriptId))?.messages).toHaveLength(0);
  await review.getByRole("button", { name: "Close", exact: true }).click();
  await expect(review).toHaveCount(0);
  await expect(dialog).toBeVisible();
  await history.getByRole("button", { name: "查看回复", exact: true }).click();
  await expect(review).toContainText(fixture.answer.reply);
  expect((await storedScript(page, projectId, scriptId))?.text).toBe(document);
  await review.getByRole("button", { name: "恢复到当前对话", exact: true }).click();
  await expect.poll(async () => (await storedScript(page, projectId, scriptId))?.text).toBe(revision);
  await expect(dialog.locator(".script-document-prose")).toContainText(addition);
  await expect(dialog.locator(".script-chat-turns")).toContainText(fixture.answer.reply);
  await expect.poll(async () => (await storedScript(page, projectId, scriptId))?.messages.length).toBe(2);
  expect(commands.some(body => body.includes(addition))).toBe(true);
  expect(transport.requests).toHaveLength(1);
  await page.reload();
  await expect(page.locator("article.graph-script")).toBeVisible();
  dialog = await openScript(page);
  await expect(dialog.locator(".script-document-prose")).toContainText(addition);
  await expect(dialog.locator(".script-chat-turns")).toContainText(fixture.answer.reply);
  expect((await storedScript(page, projectId, scriptId))?.text).toBe(revision);
  expect(transport.requests).toHaveLength(1);
});
