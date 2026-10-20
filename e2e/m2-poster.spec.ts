import { expect, test, type Page, type Response } from "@playwright/test";
import { activateContextItem, adopted, card, chooseCount, frameImage, projectSnapshot, readMock, resetMock, selectCard, shotId, signIn, type MockLog } from "./helpers";

const PROMPTS = ["模拟画面1", "模拟画面2", "模拟画面3", "模拟画面4"];

test.beforeEach(({ page }) => {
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
    console.log(`[m2-meter] ${info.title} text=${planCalls(log).length} image=${imageCount(log)} minimax=${log.minimax.length} seedream=${log.seedream.length}`);
  } catch {
    console.log(`[m2-meter] ${info.title} unread`);
  }
});

function planCalls(log: MockLog) {
  return log.text.filter((item) => item.prompt.includes("[[poster-plan:"));
}

function imageCount(log: MockLog) {
  return log.minimax.length + log.seedream.length;
}

async function openHome(page: Page) {
  await signIn(page);
  const tab = page.getByRole("tab", { name: "图像" });
  if (!(await tab.isVisible())) await page.evaluate(() => { location.hash = "home"; });
  await expect(tab).toBeVisible();
  await tab.click();
  await expect(page.getByLabel("取消技能")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "张数" })).toContainText("张数 1");
}

async function choosePosterCount(page: Page, count: number) {
  await page.getByRole("tab", { name: "图像" }).click();
  const trigger = page.getByRole("button", { name: "张数" });
  const label = `张数 ${count}`;
  await trigger.click();
  const item = page.getByRole("menuitem", { name: String(count), exact: true });
  await item.click({ timeout: 3_000 }).catch(() => undefined);
  if (!((await trigger.textContent()) ?? "").includes(label)) {
    if (!(await item.isVisible().catch(() => false))) await trigger.click();
    await item.focus();
    await page.keyboard.press("Enter");
  }
  await expect(trigger).toContainText(label);
}

async function startPoster(page: Page, sentence: string) {
  await page.getByLabel("你的创作想法").fill(sentence);
  await page.getByRole("button", { name: "开始创作" }).click();
  await page.getByRole("tab", { name: "工作流", exact: true }).click();
  await page.waitForSelector("article.graph-shot", { timeout: 60_000 });
}

async function currentProjectId(page: Page) {
  await expect.poll(() => page.evaluate(() => (location.hash.startsWith("#editor/") ? location.hash.slice("#editor/".length) : ""))).not.toBe("");
  return page.evaluate(() => location.hash.slice("#editor/".length));
}

// 双击是第一次尝试。beginNode 会在 500 毫秒内的第二次 pointerdown 打开图文编辑。
async function openPoster(page: Page, id: string) {
  const node = card(page, id);
  const editor = page.getByRole("dialog", { name: "图文" });
  await node.scrollIntoViewIfNeeded();
  await node.dblclick({ position: { x: 40, y: 40 } }).catch(() => undefined);
  if (await editor.isVisible()) return;
  const box = await node.boundingBox();
  if (!box) throw new Error("图文卡不在画面里");
  const x = box.x + Math.min(40, box.width / 2);
  const y = box.y + Math.min(40, box.height / 2);
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.up();
  await page.mouse.down();
  await page.mouse.up();
  await expect(editor).toBeVisible();
}

function zipEntryNames(body: Buffer) {
  const end = body.lastIndexOf(Buffer.from([0x50, 0x4b, 0x05, 0x06]));
  if (end < 0 || end + 22 > body.length) return [];
  const count = body.readUInt16LE(end + 10);
  let offset = body.readUInt32LE(end + 16);
  const names: string[] = [];
  for (let index = 0; index < count && offset + 46 <= body.length; index += 1) {
    if (body.readUInt32LE(offset) !== 0x02014b50) break;
    const nameLen = body.readUInt16LE(offset + 28);
    const extraLen = body.readUInt16LE(offset + 30);
    const commentLen = body.readUInt16LE(offset + 32);
    names.push(body.subarray(offset + 46, offset + 46 + nameLen).toString("utf8"));
    offset += 46 + nameLen + extraLen + commentLen;
  }
  return names;
}

async function errorCode(response: Response) {
  try {
    const body = await response.json() as { code?: unknown; error?: { code?: unknown } };
    if (typeof body.error?.code === "string") return body.error.code;
    if (typeof body.code === "string") return body.code;
  } catch { /* 响应不是 JSON。 */ }
  return `http_${response.status()}`;
}

async function exportFromEditor(page: Page) {
  const editor = page.getByRole("dialog", { name: "图文" });
  const responsePromise = page.waitForResponse(
    (response) => response.request().method() === "POST" && new URL(response.url()).pathname.endsWith("/poster-export"),
    { timeout: 60_000 },
  );
  let downloadName = "";
  page.once("download", (download) => { downloadName = download.suggestedFilename(); });
  await editor.getByRole("button", { name: "导出", exact: true }).click();
  const response = await responsePromise;
  const status = response.status();
  const body = await response.body();
  const zip = body.length > 4 && body[0] === 0x50 && body[1] === 0x4b;
  const names = zip ? zipEntryNames(body) : [];
  let code = "";
  if (!zip) {
    try {
      const data = JSON.parse(body.toString("utf8")) as { code?: unknown; error?: { code?: unknown } };
      if (typeof data.error?.code === "string") code = data.error.code;
      else if (typeof data.code === "string") code = data.code;
    } catch { /* 失败响应不是 JSON。 */ }
  }
  if (zip) expect(names.slice().sort()).toEqual(["01.png", "02.png", "03.png", "04.png"]);
  console.log(`[m2-export] status=${status} zip=${zip} code=${code} download=${downloadName || "none"} names=${names.join(",")}`);
}

async function latestImageProblem(page: Page, projectId: string) {
  return page.evaluate(async (id) => {
    const project = await (await fetch(`/api/v1/projects/${id}`)).json();
    const branchId = project.project?.branchId;
    if (!branchId) return "";
    const body = await (await fetch(`/api/v1/runtime/runs?${new URLSearchParams({ projectId: id, branchId })}`)).json();
    const runs = ((body.runs ?? []) as { modality?: string; state?: string; reason?: string; createdAt?: string }[])
      .filter((run) => run.modality === "image")
      .sort((a, b) => (b.createdAt ?? "").localeCompare(a.createdAt ?? ""));
    const problem = runs.find((run) => run.state && !["succeeded", "running", "queued", "cancel_requested"].includes(run.state));
    return /^[A-Za-z0-9_]+/.exec(problem?.reason ?? "")?.[0] ?? "";
  }, projectId);
}

test("张数 4 写出四张可改图文，改文字不出图", async ({ page }) => {
  await resetMock();
  await openHome(page);
  await choosePosterCount(page, 4);
  const sentence = `雨夜橱窗里有一束黄玫瑰 ${Date.now()}`;
  await startPoster(page, sentence);
  const projectId = await currentProjectId(page);
  // 虚拟故事卡如果出现，类名是 graph-script，不计入图文页。
  const posters = page.locator("article.graph-shot");
  await expect(posters).toHaveCount(4);
  const ids: Record<string, string> = {};
  for (const prompt of PROMPTS) {
    const node = posters.filter({ hasText: prompt });
    await expect(node).toHaveCount(1, { timeout: 60_000 });
    const id = await node.getAttribute("data-node");
    if (!id) throw new Error(`${prompt} 不在图文卡上`);
    ids[prompt] = id;
    await selectCard(page, id);
    await page.getByRole("tab", { name: "Prompt" }).click();
    await expect(page.getByLabel("提示词")).toHaveValue(prompt);
  }
  await expect.poll(async () => planCalls(await readMock()).length, { timeout: 15_000 }).toBe(1);
  expect(imageCount(await readMock())).toBe(0);

  const coverId = ids["模拟画面1"];
  await selectCard(page, coverId);
  await page.getByRole("tab", { name: "Prompt" }).click();
  const field = page.getByLabel("提示词");
  await field.fill("模拟画面1，玻璃上有水汽");
  await expect(field).toHaveValue("模拟画面1，玻璃上有水汽");
  await expect(card(page, coverId)).toContainText("玻璃上有水汽");
  await page.waitForTimeout(2_000);
  expect(imageCount(await readMock())).toBe(0);

  await openPoster(page, coverId);
  const editor = page.getByRole("dialog", { name: "图文" });
  await editor.getByRole("button", { name: "标题", exact: true }).click();
  const text = editor.getByLabel("文字");
  await expect(text).toHaveValue("标题");
  await text.fill("雨夜封面");
  await expect(text).toHaveValue("雨夜封面");
  // 新加的文字层还没有已保存的原文，前后差异只比较已经存在的文字。
  await expect(editor.getByRole("button", { name: "雨夜封面" })).toBeVisible();
  await expect(editor.getByRole("button", { name: "应用" })).toBeEnabled();
  await editor.getByRole("button", { name: "应用" }).click();
  await expect.poll(async () => JSON.stringify(await projectSnapshot(page, projectId)).includes("雨夜封面"), { timeout: 20_000 }).toBe(true);
  await page.waitForTimeout(2_000);
  expect(imageCount(await readMock())).toBe(0);

  await exportFromEditor(page);
  await editor.getByRole("button", { name: "关闭" }).click();
  await expect(editor).toHaveCount(0);
  await page.waitForTimeout(1_000);
  expect(imageCount(await readMock())).toBe(0);
  expect(planCalls(await readMock())).toHaveLength(1);
});

test("张数 1 不请求文本方案", async ({ page }) => {
  await resetMock();
  await openHome(page);
  await choosePosterCount(page, 1);
  const sentence = `一只猫坐在窗台上看雨 ${Date.now()}`;
  await startPoster(page, sentence);
  await expect(page.locator("article.graph-shot")).toHaveCount(1);
  const id = await shotId(page, 0);
  await selectCard(page, id);
  await page.getByRole("tab", { name: "Prompt" }).click();
  await expect(page.getByLabel("提示词")).toHaveValue(sentence);
  await page.waitForTimeout(2_000);
  const log = await readMock();
  expect(planCalls(log)).toEqual([]);
  expect(log.text).toEqual([]);
  expect(imageCount(log)).toBe(0);
});

test("已采用的图文涂抹后多一张未采用候选", async ({ page }) => {
  await resetMock();
  await openHome(page);
  await choosePosterCount(page, 1);
  const sentence = `码头边亮着一盏红灯笼 ${Date.now()}`;
  await startPoster(page, sentence);
  const projectId = await currentProjectId(page);
  await expect(page.locator("article.graph-shot")).toHaveCount(1);
  const id = await shotId(page, 0);
  await chooseCount(page, 1);
  await expect(page.getByLabel("提示词")).toHaveValue(sentence);
  await card(page, id).getByRole("button", { name: "生成", exact: true }).click();
  await expect(card(page, id).locator(".node-candidate")).toHaveCount(1, { timeout: 45_000 });
  await expect.poll(async () => imageCount(await readMock()), { timeout: 20_000 }).toBe(1);
  // 缩略图上的「采用」在没有悬停时不接收点击。打开候选后用按钮自己的 click。
  await card(page, id).getByRole("button", { name: "查看候选" }).click();
  const adopt = page.getByRole("dialog", { name: "候选" }).getByRole("button", { name: "采用", exact: true });
  await expect(adopt).toBeVisible();
  await adopt.evaluate((button: HTMLButtonElement) => button.click());
  await expect(page.getByRole("dialog", { name: "候选" }).getByRole("button", { name: "已采用" })).toBeVisible({ timeout: 15_000 });
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog", { name: "候选" })).toHaveCount(0);
  await expect(frameImage(page, id)).toHaveCount(1);
  await expect.poll(() => adopted(page, projectId, id), { timeout: 15_000 }).toBe(true);

  const repaint = page.getByRole("dialog", { name: "局部重绘" });
  for (let attempt = 0; attempt < 2 && !(await repaint.isVisible()); attempt += 1) {
    try {
      await activateContextItem(page, id, "局部重绘", 8_000);
    } catch (error) {
      if (await repaint.isVisible()) break;
      throw error;
    }
  }
  await expect(repaint).toBeVisible();
  const paint = repaint.getByLabel("涂抹区域");
  await expect(paint).toBeVisible({ timeout: 20_000 });
  const box = await paint.boundingBox();
  if (!box || box.width < 8 || box.height < 8) throw new Error("涂抹区域没有尺寸");
  const startX = box.x + box.width * 0.35;
  const startY = box.y + box.height * 0.4;
  await page.mouse.move(startX, startY);
  await page.mouse.down();
  await page.mouse.move(startX + Math.min(80, box.width * 0.25), startY + Math.min(48, box.height * 0.2), { steps: 8 });
  await page.mouse.up();

  const imagesBefore = imageCount(await readMock());
  const runResponse = page.waitForResponse(
    (response) => response.request().method() === "POST" && new URL(response.url()).pathname === "/api/v1/runtime/runs",
    { timeout: 45_000 },
  );
  await repaint.getByRole("button", { name: "开始重绘" }).click();
  const created = await runResponse;
  if (!created.ok()) {
    const code = await errorCode(created);
    console.log(`[m2-repaint] failed code=${code} http=${created.status()}`);
    throw new Error(`局部重绘失败 ${code}`);
  }

  let outcome = "pending";
  try {
    await expect.poll(async () => {
      const count = await card(page, id).locator(".node-candidate").count();
      if (count >= 2) {
        outcome = "candidate";
        return "candidate";
      }
      const status = ((await card(page, id).locator(".node-status").textContent()) ?? "").trim();
      if (status === "失败" || status === "结果未知") {
        outcome = status;
        return status;
      }
      return "pending";
    }, { timeout: 90_000 }).not.toBe("pending");
  } catch {
    const code = await latestImageProblem(page, projectId);
    console.log(`[m2-repaint] failed code=${code || "timeout"}`);
    throw new Error(`局部重绘失败 ${code || "timeout"}`);
  }
  if (outcome !== "candidate") {
    const code = await latestImageProblem(page, projectId);
    console.log(`[m2-repaint] failed code=${code || outcome}`);
    throw new Error(`局部重绘失败 ${code || outcome}`);
  }

  const fresh = card(page, id).locator(".node-candidate").first();
  await expect(fresh).not.toHaveClass(/is-adopted/);
  await expect(fresh.getByRole("button", { name: "采用", exact: true })).toBeVisible();
  await expect(card(page, id).locator(".node-candidate.is-adopted")).toHaveCount(1);
  await expect.poll(async () => imageCount(await readMock())).toBe(imagesBefore + 1);
});
