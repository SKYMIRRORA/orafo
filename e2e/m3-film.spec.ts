import { expect, test, type Page, type Request } from "@playwright/test";
import { activateContextItem, adopted, card, chooseCount, projectSnapshot, readMock, resetMock, selectCard, signIn, type MockLog } from "./helpers";

const PROMPTS = ["模拟画面1", "模拟画面2", "模拟画面3", "模拟画面4", "模拟画面5", "模拟画面6"];

type RunHit = { modality: string };

const runHits: RunHit[] = [];
const videoInterfaceHits: string[] = [];

test.beforeEach(({ page }) => {
  runHits.length = 0;
  videoInterfaceHits.length = 0;
  page.on("request", (request) => noteRequest(request));
  page.on("response", async (response) => {
    if (!response.url().includes("/api/v1/") || response.status() < 400 || response.url().endsWith("/auth/session")) return;
    const text = await response.text().catch(() => "");
    const snippet = /postgres:\/\/|api[_-]?key|password|bearer\s|secret/i.test(text) ? "" : text.slice(0, 180);
    console.log(`[api ${response.status()}] ${response.request().method()} ${new URL(response.url()).pathname} ${snippet}`);
  });
  page.on("console", (message) => {
    if (message.type() === "error" && !message.text().includes("401")) console.log(`[console] ${message.text().slice(0, 200)}`);
  });
});

test.afterEach(async ({}, info) => {
  try {
    const log = await readMock();
    console.log(`[m3-meter] ${info.title} text=${log.text.length} image=${imageCount(log)} video=${videoCallCount()} film=${filmCalls(log).length}`);
  } catch {
    console.log(`[m3-meter] ${info.title} unread video=${videoCallCount()}`);
  }
});

function filmCalls(log: MockLog) {
  return log.text.filter((item) => item.prompt.includes("[[film-plan:story:6]]"));
}

function imageCount(log: MockLog) {
  return log.minimax.length + log.seedream.length;
}

function videoCallCount() {
  return videoInterfaceHits.length;
}

function noteRequest(request: Request) {
  let path = "";
  try {
    path = new URL(request.url()).pathname;
  } catch {
    return;
  }
  if (request.method() === "POST" && path === "/api/v1/runtime/runs") {
    let modality = "";
    try {
      const body = request.postDataJSON() as { modality?: unknown };
      if (typeof body?.modality === "string") modality = body.modality;
    } catch { /* 正文不是 JSON。 */ }
    runHits.push({ modality });
    if (modality === "video") videoInterfaceHits.push("POST /api/v1/runtime/runs");
    return;
  }
  if (/\/video_generation|\/text2video|\/image2video|\/videos?(?:\/|$)/i.test(path)) {
    videoInterfaceHits.push(`${request.method()} ${path}`);
  }
}

async function openHome(page: Page) {
  await signIn(page);
  const tab = page.getByRole("tab", { name: "设计 / 故事" });
  if (!(await tab.isVisible())) await page.evaluate(() => { location.hash = "home"; });
  await expect(tab).toBeVisible();
  await tab.click();
  await expect(page.getByLabel("取消技能")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "时长" })).toBeVisible();
}

async function chooseDuration(page: Page, duration: number) {
  await page.getByRole("tab", { name: "设计 / 故事" }).click();
  const trigger = page.getByRole("button", { name: "时长" });
  const label = `时长 ${duration}`;
  await trigger.click();
  const item = page.getByRole("menuitem", { name: String(duration), exact: true });
  await item.click({ timeout: 3_000 }).catch(() => undefined);
  if (!((await trigger.textContent()) ?? "").includes(label)) {
    if (!(await item.isVisible().catch(() => false))) await trigger.click();
    await item.focus();
    await page.keyboard.press("Enter");
  }
  await expect(trigger).toContainText(label);
}

async function currentProjectId(page: Page) {
  await expect.poll(() => page.evaluate(() => (location.hash.startsWith("#editor/") ? location.hash.slice("#editor/".length) : ""))).not.toBe("");
  return page.evaluate(() => location.hash.slice("#editor/".length));
}

async function shotNotes(page: Page, projectId: string, entityId: string) {
  const snapshot = await projectSnapshot(page, projectId);
  const entities = (snapshot.entities ?? []) as { id?: string; properties?: { notes?: unknown } | null }[];
  const notes = entities.find((entity) => entity.id === entityId)?.properties?.notes;
  return typeof notes === "string" ? notes : "";
}

async function videoModalities(page: Page, projectId: string) {
  return page.evaluate(async (id) => {
    const project = await (await fetch(`/api/v1/projects/${id}`)).json() as { project?: { branchId?: string } };
    const branchId = project.project?.branchId;
    if (!branchId) return [] as string[];
    const body = await (await fetch(`/api/v1/runtime/runs?${new URLSearchParams({ projectId: id, branchId })}`)).json() as { runs?: { modality?: string }[] };
    return (body.runs ?? []).filter((run) => run.modality === "video").map(() => "video");
  }, projectId);
}

async function videoGenerateState(page: Page) {
  return page.evaluate(async () => {
    const response = await fetch("/api/v1/runtime/capabilities");
    if (!response.ok) return "unread";
    const body = await response.json() as { capabilities?: { id?: string; available?: boolean }[] };
    const row = (body.capabilities ?? []).find((item) => item.id === "video.generate");
    if (!row) return "absent";
    return row.available ? "available" : "unavailable";
  });
}

test("设计 / 故事 30 秒写出六张分镜，改台词和静帧都不出视频", async ({ page }) => {
  await resetMock();
  await openHome(page);
  await chooseDuration(page, 30);
  const sentence = `黄昏的渡口只停着一条空船 ${Date.now()}`;
  await page.getByLabel("你的创作想法").fill(sentence);
  await page.getByRole("button", { name: "开始创作" }).click();
  await page.getByRole("tab", { name: "工作流", exact: true }).click();
  await page.waitForSelector("article.graph-shot", { timeout: 60_000 });
  const projectId = await currentProjectId(page);

  // 叙事模板可能留下不在画布上的分镜实体。只认这一支短片写上的六句画面。
  await expect.poll(async () => {
    const texts = await page.locator("article.graph-shot").allInnerTexts();
    return PROMPTS.filter((prompt) => texts.some((text) => text.includes(prompt))).length;
  }, { timeout: 90_000 }).toBe(6);

  const ids: string[] = [];
  for (const prompt of PROMPTS) {
    const node = page.locator("article.graph-shot").filter({ hasText: prompt });
    await expect(node).toHaveCount(1);
    await expect(node).toBeVisible();
    const id = await node.getAttribute("data-node");
    if (!id) throw new Error(`${prompt} 不在这支短片的画布上`);
    ids.push(id);
  }
  expect(new Set(ids).size).toBe(6);
  await expect.poll(async () => filmCalls(await readMock()).length, { timeout: 15_000 }).toBe(1);

  const shotId = ids[0];
  await selectCard(page, shotId);
  await page.getByRole("tab", { name: "Prompt" }).click();
  const line = page.getByLabel("台词");
  await expect(line).toBeVisible();
  const spoken = `风停了一下 ${Date.now()}`;
  const runsBeforeLine = runHits.length;
  await line.fill(spoken);
  await expect(line).toHaveValue(spoken);
  await expect.poll(() => shotNotes(page, projectId, shotId), { timeout: 20_000 }).toBe(spoken);
  await page.waitForTimeout(2_000);
  expect(runHits.slice(runsBeforeLine).filter((item) => item.modality === "video")).toEqual([]);
  expect(videoInterfaceHits).toEqual([]);

  const video = await videoGenerateState(page);
  if (video === "available" || video === "unread") {
    throw new Error(`测试档的 video.generate 是 ${video}，已停止，没有发出视频运行，也没有去点静帧`);
  }

  await chooseCount(page, 1);
  await card(page, shotId).scrollIntoViewIfNeeded();
  await card(page, shotId).getByRole("button", { name: "生成", exact: true }).click();
  await expect(card(page, shotId).locator(".node-candidate")).toHaveCount(1, { timeout: 45_000 });
  await expect.poll(async () => imageCount(await readMock()), { timeout: 20_000 }).toBe(1);
  await card(page, shotId).getByRole("button", { name: "查看候选" }).click();
  const adopt = page.getByRole("dialog", { name: "候选" }).getByRole("button", { name: "采用", exact: true });
  await expect(adopt).toBeVisible();
  await adopt.evaluate((button: HTMLButtonElement) => button.click());
  await expect(page.getByRole("dialog", { name: "候选" }).getByRole("button", { name: "已采用" })).toBeVisible({ timeout: 15_000 });
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog", { name: "候选" })).toHaveCount(0);
  await expect.poll(() => adopted(page, projectId, shotId), { timeout: 15_000 }).toBe(true);

  const runsBeforeStill = runHits.length;
  const videoBeforeStill = videoInterfaceHits.length;
  await activateContextItem(page, shotId, "静帧");
  await expect(page.getByText("已放上静帧")).toBeVisible({ timeout: 20_000 });
  await expect.poll(async () => {
    const snapshot = await projectSnapshot(page, projectId);
    const clips = (snapshot.clips ?? []) as { entityId?: string | null; pictureMotion?: { end?: { scaleBP?: number } } }[];
    return clips.some((clip) => clip.entityId === shotId && clip.pictureMotion?.end?.scaleBP === 12500);
  }, { timeout: 20_000 }).toBe(true);
  await page.waitForTimeout(2_000);
  expect(runHits.slice(runsBeforeStill).filter((item) => item.modality === "video")).toEqual([]);
  expect(videoInterfaceHits.slice(videoBeforeStill)).toEqual([]);
  expect(await videoModalities(page, projectId)).toEqual([]);
  expect(videoCallCount()).toBe(0);
  expect(filmCalls(await readMock())).toHaveLength(1);
  expect(imageCount(await readMock())).toBe(1);
});
