import { expect, test, type Locator, type Page } from "@playwright/test";

const account = { name: "测试工作室", password: "orafo-test-pass" };

test.beforeEach(({ page }) => {
  page.on("response", async (response) => {
    if (!response.url().includes("/api/v1/") || response.status() < 400 || response.url().endsWith("/auth/session")) return;
    console.log(`[api ${response.status()}] ${response.request().method()} ${new URL(response.url()).pathname} ${(await response.text().catch(() => "")).slice(0, 200)}`);
  });
  page.on("console", (message) => {
    if (message.type() === "error" && !message.text().includes("401")) console.log(`[console] ${message.text().slice(0, 200)}`);
  });
});

async function fillLogin(scope: Page | Locator) {
  await scope.getByLabel("名称", { exact: true }).fill(account.name);
  await scope.getByLabel("密码", { exact: true }).fill(account.password);
  await scope.getByRole("button", { name: "登录" }).click();
}

async function signIn(page: Page, hash = "") {
  await page.goto(`/${hash}`);
  await page.waitForSelector(".auth-card, .dashboard, article.free-node");
  const heading = page.locator(".auth-card h1");
  if (await heading.count()) {
    if ((await heading.textContent()) === "创建本机账号") {
      await page.getByLabel("名称", { exact: true }).fill(account.name);
      await page.getByLabel("密码", { exact: true }).fill(account.password);
      await page.getByLabel("再输一次密码").fill(account.password);
      await page.getByRole("button", { name: "创建并进入" }).click();
    } else {
      await fillLogin(page);
    }
  }
  // Finish the first project-list load before creating a project. A late list
  // refresh replaces the open canvas with the project list.
  await page.waitForLoadState("networkidle", { timeout: 90_000 }).catch(() => undefined);
}

async function newStoryProject(page: Page, title: string, ratio?: string) {
  await page.getByRole("button", { name: "新建创作" }).first().click();
  await page.getByPlaceholder("给你的下一部作品取个名字").fill(title);
  await page.getByPlaceholder(/画面里有谁/).fill("快递员在雨夜送一封没有地址的信");
  if (ratio) {
    await page.getByLabel("新项目画面比例").click();
    await page.getByRole("option", { name: ratio }).click();
  }
  await page.getByRole("button", { name: /进入创作工作台/ }).click();
  await page.getByRole("tab", { name: "工作流", exact: true }).click();
  await page.waitForSelector("article.graph-shot");
  await expect(page.locator('[role="dialog"]')).toHaveCount(0);
  return page.evaluate(() => location.hash.replace("#editor/", ""));
}

async function snapshot(page: Page, projectId: string) {
  return page.evaluate(async (id) => (await fetch(`/api/v1/projects/${id}`)).json(), projectId);
}

async function serverX(page: Page, projectId: string, entityId: string) {
  const item = (await snapshot(page, projectId)).boardItems.find((b: { entityId: string }) => b.entityId === entityId);
  return item ? Math.round(item.x) : null;
}

async function cardBox(page: Page, id: string) {
  return page.locator(`article.free-node[data-node="${id}"]`).evaluate((el: HTMLElement) => ({ x: parseFloat(el.style.left), y: parseFloat(el.style.top) }));
}

// Empty cards put an "add reference" button in their centre that swallows pointer-down, so grab near a corner.
// Mouse clicks on canvas context-menu items currently do not register (open finding for M1); keyboard selection does.
async function removeCard(page: Page, id: string) {
  await page.locator(`article.free-node[data-node="${id}"] .free-frame`).click({ button: "right", position: { x: 12, y: 12 } });
  await page.getByRole("menuitem", { name: /删除/ }).focus();
  await page.keyboard.press("Enter");
}

async function drag(page: Page, id: string, dx: number, dy: number) {
  const box = await page.locator(`article.free-node[data-node="${id}"]`).boundingBox();
  if (!box) throw new Error("card not visible");
  const start = { x: box.x + 16, y: box.y + 28 };
  await page.mouse.move(start.x, start.y);
  await page.mouse.down();
  await page.mouse.move(start.x + dx, start.y + dy, { steps: 12 });
  await page.mouse.up();
}

test("canvas edits are saved to the Go backend and survive a reload", async ({ page }) => {
  await signIn(page);
  await expect(page.locator(".dashboard")).toBeVisible();
  const projectId = await newStoryProject(page, `雨夜送信 ${Date.now()}`);

  const character = page.locator("article.graph-character").first();
  const characterId = (await character.getAttribute("data-node")) as string;
  // The character toolbar sits on the top-left of the frame while the pointer is over it.
  await character.locator(".free-frame").click({ position: { x: 24, y: 88 } });
  await page.getByRole("tab", { name: "Prompt" }).click();
  await page.getByLabel("提示词").fill("白发，灰色毛衣，背着帆布包");
  const shotId = (await page.locator("article.graph-shot").first().getAttribute("data-node")) as string;
  const before = await cardBox(page, shotId);
  await drag(page, shotId, 200, 0);
  const moved = await cardBox(page, shotId);
  expect(moved.x).toBeGreaterThan(before.x + 100);

  await expect.poll(async () => (await snapshot(page, projectId)).entities.find((e: { id: string }) => e.id === characterId)?.content, { timeout: 10_000 }).toBe("白发，灰色毛衣，背着帆布包");
  await expect.poll(() => serverX(page, projectId, shotId), { timeout: 10_000 }).toBe(Math.round(moved.x));
  await page.reload();
  await page.waitForSelector(`article.free-node[data-node="${shotId}"]`);
  const after = await cardBox(page, shotId);
  expect(Math.abs(after.x - moved.x)).toBeLessThanOrEqual(2);
  expect(Math.abs(after.y - moved.y)).toBeLessThanOrEqual(2);
});

test("a drag right before reloading the page is not lost", async ({ page }) => {
  await signIn(page);
  const projectId = await newStoryProject(page, `快速刷新 ${Date.now()}`);
  const shotId = (await page.locator("article.graph-shot").first().getAttribute("data-node")) as string;
  await drag(page, shotId, 180, 0);
  const moved = await cardBox(page, shotId);
  await page.reload();
  await page.waitForSelector(`article.free-node[data-node="${shotId}"]`);
  await expect.poll(() => serverX(page, projectId, shotId), { timeout: 10_000 }).toBe(Math.round(moved.x));
});

test("a widescreen 2.35:1 project is created and keeps its ratio", async ({ page }) => {
  await signIn(page);
  const projectId = await newStoryProject(page, `宽银幕 ${Date.now()}`, "2.35:1");
  expect((await snapshot(page, projectId)).brief.aspectRatio).toBe("2.35:1");
});

test("removing a template shot and undoing it keeps the shot", async ({ page }) => {
  await signIn(page);
  const projectId = await newStoryProject(page, `撤销删除 ${Date.now()}`);
  const shotId = (await page.locator("article.graph-shot").last().getAttribute("data-node")) as string;
  await removeCard(page, shotId);
  await expect(page.locator(`article.free-node[data-node="${shotId}"]`)).toHaveCount(0);
  await expect.poll(() => serverX(page, projectId, shotId), { timeout: 10_000 }).toBeNull();
  await page.getByRole("button", { name: "撤销" }).click();
  await expect(page.locator(`article.free-node[data-node="${shotId}"]`)).toHaveCount(1);
  await expect.poll(() => serverX(page, projectId, shotId), { timeout: 10_000 }).not.toBeNull();
  const kept = (await snapshot(page, projectId)).entities.filter((e: { id: string }) => e.id === shotId);
  expect(kept).toHaveLength(1);
  await page.reload();
  await expect(page.locator(`article.free-node[data-node="${shotId}"]`)).toHaveCount(1);
});

test("a copy of a migrated sample can be edited and a card removed", async ({ page }) => {
  await signIn(page, "#projects");
  const sample = page.locator(".project-card", { has: page.locator("h3", { hasText: /^雾岛春日短片$/ }) }).filter({ hasText: "3 个画面" }).first();
  await sample.getByRole("button", { name: /的项目操作$/ }).click();
  const copies = page.locator(".project-card", { has: page.locator("h3", { hasText: /^雾岛春日短片 副本$/ }) });
  const copiesBefore = await copies.count();
  await page.getByRole("menuitem", { name: "创建副本" }).click();
  await expect(copies).toHaveCount(copiesBefore + 1, { timeout: 20_000 });
  await copies.first().locator(".project-open").click();
  await page.getByRole("tab", { name: "工作流", exact: true }).click();
  await page.waitForSelector("article.graph-shot");
  const projectId = await page.evaluate(() => location.hash.replace("#editor/", ""));
  const withImage = page.locator("article.graph-shot", { has: page.locator("img[src*='/api/v1/assets/']") });
  const editId = (await withImage.first().getAttribute("data-node")) as string;
  const removeId = (await withImage.nth(1).getAttribute("data-node")) as string;
  await page.locator(`article.free-node[data-node="${editId}"] .free-frame`).click({ position: { x: 12, y: 12 } });
  await page.getByRole("tab", { name: "Prompt" }).click();
  await page.getByLabel("提示词").fill("清晨，沿山林小径缓慢向前，雾气更重一些");
  await removeCard(page, removeId);
  await expect.poll(async () => (await snapshot(page, projectId)).entities.find((e: { id: string }) => e.id === editId)?.content, { timeout: 10_000 }).toBe("清晨，沿山林小径缓慢向前，雾气更重一些");
  await expect.poll(() => serverX(page, projectId, removeId), { timeout: 10_000 }).toBeNull();
  await page.reload();
  await page.waitForSelector(`article.free-node[data-node="${editId}"]`);
  await expect(page.locator(`article.free-node[data-node="${removeId}"]`)).toHaveCount(0);
});

test("archiving moves a project to 已归档 and restoring brings it back", async ({ page }) => {
  await signIn(page);
  const title = `归档测试 ${Date.now()}`;
  await newStoryProject(page, title);
  await page.goto("/#projects");
  const card = page.locator(".project-card", { hasText: title });
  await expect(card).toBeVisible();
  await card.getByRole("button", { name: `${title}的项目操作` }).click();
  await page.getByRole("menuitem", { name: "归档项目" }).click();
  await page.getByRole("button", { name: "归档项目" }).click();
  await expect(card).toHaveCount(0);
  await page.getByRole("tab", { name: "已归档" }).click();
  const archivedCard = page.locator(".project-card", { hasText: title });
  await expect(archivedCard).toBeVisible();
  await archivedCard.getByRole("button", { name: `${title}的项目操作` }).click();
  await page.getByRole("menuitem", { name: "恢复项目" }).click();
  await page.getByRole("tab", { name: "全部" }).click();
  await expect(page.locator(".project-card", { hasText: title })).toBeVisible();
});

test("edits made after the session expired are saved after signing in again", async ({ page, context }) => {
  await signIn(page);
  const projectId = await newStoryProject(page, `会话测试 ${Date.now()}`);
  const shotId = (await page.locator("article.graph-shot").nth(1).getAttribute("data-node")) as string;
  await context.clearCookies();
  await drag(page, shotId, 160, 60);
  const moved = await cardBox(page, shotId);
  const relogin = page.getByRole("dialog", { name: "重新登录" });
  await expect(relogin).toBeVisible({ timeout: 10_000 });
  await fillLogin(relogin);
  await expect(relogin).toHaveCount(0);
  await expect.poll(() => serverX(page, projectId, shotId), { timeout: 10_000 }).toBe(Math.round(moved.x));
});
