import { expect, test } from "@playwright/test";
import { activateContextItem, adopted, callsFor, card, chooseCount, frameImage, imageRuns, newStoryProject, readMock, selectCard, setPrompt, shotId, signIn, solidPng } from "./helpers";

test.beforeEach(({ page }) => {
  page.on("response", async (response) => {
    if (!response.url().includes("/api/v1/") || response.status() < 400 || response.url().endsWith("/auth/session")) return;
    console.log(`[api ${response.status()}] ${response.request().method()} ${new URL(response.url()).pathname} ${(await response.text().catch(() => "")).slice(0, 200)}`);
  });
  page.on("console", (message) => {
    if (message.type() === "error" && !message.text().includes("401")) console.log(`[console] ${message.text().slice(0, 200)}`);
  });
});

test("场景1 模板分镜生成两张、采用一张，清空后候选仍在", async ({ page }) => {
  await signIn(page);
  const projectId = await newStoryProject(page, `单卡采用 ${Date.now()}`);
  const id = await shotId(page, 0);

  await card(page, id).getByRole("button", { name: "生成", exact: true }).click();
  await expect(card(page, id).locator(".node-candidate")).toHaveCount(2, { timeout: 45_000 });
  // 缩略图上的「采用」在没有悬停时不接收点击。打开候选后用按钮自己的 click。
  await card(page, id).getByRole("button", { name: "查看候选" }).first().click();
  const adopt = page.getByRole("dialog", { name: "候选" }).getByRole("button", { name: "采用", exact: true });
  await expect(adopt).toBeVisible();
  await adopt.evaluate((button: HTMLButtonElement) => button.click());
  await expect(page.getByRole("dialog", { name: "候选" }).getByRole("button", { name: "已采用" })).toBeVisible({ timeout: 15_000 });
  await page.keyboard.press("Escape");
  await expect(frameImage(page, id)).toHaveCount(1);
  await expect(card(page, id).locator(".node-candidate-state")).toHaveText("已采用");
  await expect.poll(() => adopted(page, projectId, id), { timeout: 15_000 }).toBe(true);

  await page.reload();
  await expect(frameImage(page, id)).toHaveCount(1, { timeout: 20_000 });
  await expect(card(page, id).locator(".node-candidate-state")).toHaveText("已采用");
  await expect(card(page, id).locator(".node-candidate")).toHaveCount(2);

  // 刷新后顶栏「撤销」只记得这一页里的编辑，栈是空的，点不掉已经保存的采用。
  // 清空画面走「去掉画面」，对应 take.clear。
  await expect(page.getByRole("button", { name: "撤销" })).toBeDisabled();
  await page.getByRole("tab", { name: "Prompt" }).click();
  await page.getByRole("button", { name: "去掉画面" }).click();
  await expect(frameImage(page, id)).toHaveCount(0);
  await expect.poll(() => adopted(page, projectId, id), { timeout: 15_000 }).toBe(false);

  await page.reload();
  await expect(frameImage(page, id)).toHaveCount(0, { timeout: 20_000 });
  await expect(card(page, id).locator(".node-candidate")).toHaveCount(2, { timeout: 20_000 });
  await expect(card(page, id).locator(".node-candidate-state")).toHaveCount(0);
});

test("场景2 失败一次后重试，描述一共三次请求、两张候选", async ({ page }) => {
  await signIn(page);
  await newStoryProject(page, `失败重试 ${Date.now()}`);
  const id = await shotId(page, 0);
  const marker = `[[fail-once]] 重试 ${Date.now()}`;
  await setPrompt(page, id, marker);
  await card(page, id).getByRole("button", { name: "生成", exact: true }).click();
  await expect(card(page, id).locator(".node-candidate")).toHaveCount(1, { timeout: 45_000 });
  await expect(card(page, id).locator(".node-status")).toHaveText("失败");

  // 右键菜单的鼠标点击不会落到菜单项上，用键盘 Enter 激活「重试失败的」。
  await activateContextItem(page, id, "重试失败的");
  await expect(card(page, id).locator(".node-candidate")).toHaveCount(2, { timeout: 45_000 });
  await expect.poll(async () => callsFor(await readMock(), marker).length, { timeout: 15_000 }).toBe(3);
});

test("场景3 生成中刷新仍是生成中，完成后只请求了两次", async ({ page }) => {
  await signIn(page);
  await newStoryProject(page, `生成中刷新 ${Date.now()}`);
  const id = await shotId(page, 0);
  const marker = `[[slow]] 刷新 ${Date.now()}`;
  await setPrompt(page, id, marker);
  await card(page, id).getByRole("button", { name: "生成", exact: true }).click();
  await expect(card(page, id).locator(".node-status")).toHaveText("生成中", { timeout: 20_000 });
  await page.reload();
  await expect(card(page, id).locator(".node-status")).toHaveText("生成中", { timeout: 15_000 });
  await expect(card(page, id).locator(".node-candidate")).toHaveCount(2, { timeout: 30_000 });
  expect(callsFor(await readMock(), marker)).toHaveLength(2);
});

test("场景4 取消慢生成后，请求数不再增加", async ({ page }) => {
  await signIn(page);
  const projectId = await newStoryProject(page, `取消生成 ${Date.now()}`);
  const id = await shotId(page, 0);
  const marker = `[[slow]] 取消 ${Date.now()}`;
  await setPrompt(page, id, marker);
  await card(page, id).getByRole("button", { name: "生成", exact: true }).click();
  await expect(card(page, id).locator(".node-status")).toHaveText(/排队中|生成中/, { timeout: 20_000 });
  // 「取消生成」同样在右键菜单里，用键盘 Enter。
  await activateContextItem(page, id, "取消生成");
  await expect.poll(async () => {
    const states = (await imageRuns(page, projectId)).filter((run) => run.goal.includes(marker)).map((run) => run.state).sort();
    return states.join(",");
  }, { timeout: 20_000 }).toBe("cancelled,cancelled");

  const stopped = callsFor(await readMock(), marker).length;
  await page.waitForTimeout(8_000);
  expect(callsFor(await readMock(), marker)).toHaveLength(stopped);
});

test("场景5 制作进度里的失败行会打开那张卡片", async ({ page }) => {
  await signIn(page);
  await newStoryProject(page, `制作进度 ${Date.now()}`);
  const failedId = await shotId(page, 1);
  const otherId = await shotId(page, 0);
  const marker = `[[fail]] 进度 ${Date.now()}`;
  await setPrompt(page, failedId, marker);
  await chooseCount(page, 1);
  await card(page, failedId).getByRole("button", { name: "生成", exact: true }).click();
  await selectCard(page, otherId);
  const pill = page.locator(".canvas-progress-pill");
  await expect(pill).toContainText("1 个失败", { timeout: 90_000 });
  await pill.click();
  await expect(page.getByRole("heading", { name: "制作进度" })).toBeVisible();
  const title = (await card(page, failedId).locator(".node-foot strong").textContent())?.trim() ?? "";
  await page.locator(".progress-row-open", { hasText: title }).click();
  await expect(card(page, failedId)).toHaveClass(/free-node-selected/);
  await expect(card(page, otherId)).not.toHaveClass(/free-node-selected/);
});

test("场景6 空分镜上传 PNG 后刷新仍在", async ({ page }) => {
  await signIn(page);
  await newStoryProject(page, `上传画面 ${Date.now()}`);
  const id = await shotId(page, 2);
  // 空分镜中间的「上传画面」被画面按钮挡住。右键菜单同一项可以用键盘打开。
  await activateContextItem(page, id, "上传画面");
  await expect(page.getByRole("dialog", { name: "画面" })).toBeVisible();
  await page.locator('.free-workspace input[type="file"][accept*="image/png"]').setInputFiles({ name: "shot.png", mimeType: "image/png", buffer: solidPng() });
  await expect(frameImage(page, id)).toHaveCount(1, { timeout: 20_000 });
  await page.reload();
  await expect(frameImage(page, id)).toHaveCount(1, { timeout: 20_000 });
});

test("场景7 带一张参考图生成时，seedream 收到一张参考", async ({ page }) => {
  await signIn(page);
  await newStoryProject(page, `参考图 ${Date.now()}`);
  const id = await shotId(page, 0);
  const marker = `参考图出图 ${Date.now()}`;
  await setPrompt(page, id, marker);
  await chooseCount(page, 1);
  const reference = page.getByRole("button", { name: "参考图", exact: true });
  await reference.click();
  await page.locator(".reference-popover input[type=file]").setInputFiles({ name: "ref.png", mimeType: "image/png", buffer: solidPng() });
  await expect(reference).toContainText("1", { timeout: 20_000 });
  await card(page, id).getByRole("button", { name: "生成", exact: true }).click();
  await expect(card(page, id).locator(".node-candidate")).toHaveCount(1, { timeout: 45_000 });
  await expect.poll(async () => {
    const log = await readMock();
    return log.seedream.filter((item) => item.prompt.includes(marker)).map((item) => item.images);
  }, { timeout: 15_000 }).toEqual([1]);
  expect((await readMock()).minimax.filter((item) => item.prompt.includes(marker))).toHaveLength(0);
});

test("场景8 设置里图片可用、视频未配置", async ({ page }) => {
  await signIn(page);
  await newStoryProject(page, `模型状态 ${Date.now()}`);
  // 画布把侧栏藏起来了。模型能力在项目列表的设置里。
  await page.goto("/#projects");
  await expect(page.locator(".dashboard")).toBeVisible();
  await page.getByRole("button", { name: "设置", exact: true }).click();
  const dialog = page.getByRole("dialog").filter({ has: page.getByRole("heading", { name: "测试工作室" }) });
  await expect(dialog.locator(".model-status-row", { hasText: /^图片/ })).toContainText("已配置", { timeout: 15_000 });
  await expect(dialog.locator(".model-status-row", { hasText: /^视频/ })).toContainText("未就绪");
});

test("场景9 三张分镜各两张时先确认，取消后没有新请求", async ({ page }) => {
  await signIn(page);
  await newStoryProject(page, `批量确认 ${Date.now()}`);
  await page.locator("article.graph-shot").nth(1).locator(".free-frame").click({ modifiers: ["Shift"], position: { x: 12, y: 12 } });
  await page.locator("article.graph-shot").nth(2).locator(".free-frame").click({ modifiers: ["Shift"], position: { x: 12, y: 12 } });
  await expect(page.locator(".composer-subject small")).toHaveText("3 个节点");
  const watermark = Math.max(0, ...(await readMock()).minimax.map((item) => item.at), ...(await readMock()).seedream.map((item) => item.at));
  await page.locator("article.graph-shot").nth(2).locator(".free-frame").press("g");
  const dialog = page.getByRole("alertdialog");
  await expect(dialog).toContainText("共 6 张图片");
  await dialog.getByRole("button", { name: "取消" }).click();
  await expect(dialog).toHaveCount(0);
  await page.waitForTimeout(2_000);
  const log = await readMock();
  expect([...log.minimax, ...log.seedream].filter((item) => item.at > watermark)).toEqual([]);
});
