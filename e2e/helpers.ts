import { crc32, deflateSync } from "node:zlib";
import { stat } from 'node:fs/promises';
import { resolve, sep } from 'node:path';
import { expect, type Locator, type Page } from "@playwright/test";

const account = { name: "测试工作室", password: "orafo-test-pass" };
const mockURL = "http://127.0.0.1:8799";
const frozenPages = new WeakSet<Page>();

// Optional immutable build acceptance while other local sessions edit Vite
// sources. API and model fixtures still follow their original page routes.
async function useFrozenBuild(page: Page) {
  const directory = process.env.ORAFO_E2E_DIST_DIR;
  if (!directory || frozenPages.has(page)) return;
  frozenPages.add(page);
  const root = resolve(directory);
  await page.route('http://localhost:5174/**', async route => {
    const url = new URL(route.request().url());
    if (route.request().method() !== 'GET' || url.pathname.startsWith('/api/') || url.pathname.startsWith('/__')) return route.fallback();
    const target = resolve(root, `.${decodeURIComponent(url.pathname === '/' ? '/index.html' : url.pathname)}`);
    if (!target.startsWith(`${root}${sep}`)) return route.fallback();
    if (!(await stat(target).catch(() => null))?.isFile()) return route.fallback();
    const mime = target.endsWith('.html') ? 'text/html' : target.endsWith('.js') ? 'text/javascript' : target.endsWith('.css') ? 'text/css' : undefined;
    await route.fulfill({ path: target, ...(mime ? { contentType: mime } : {}) });
  });
}

export type MockCall = { prompt: string; at: number; width?: number; height?: number; size?: string; images?: number };
export type MockLog = { minimax: MockCall[]; seedream: MockCall[]; text: MockCall[] };

export async function fillLogin(scope: Page | Locator) {
  await scope.getByLabel("名称", { exact: true }).fill(account.name);
  await scope.getByLabel("密码", { exact: true }).fill(account.password);
  await scope.getByRole("button", { name: "登录" }).click();
}

export async function signIn(page: Page, options: { waitForIdle?: boolean } = {}) {
  await useFrozenBuild(page);
  await page.goto("/");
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
  await expect(page.locator(".dashboard, article.free-node").first()).toBeVisible();
  // The first project list can finish after a new project opens and send the
  // canvas back to the project list. Wait it out before creating anything.
  if (options.waitForIdle !== false) await page.waitForLoadState("networkidle", { timeout: 90_000 }).catch(() => undefined);
}

export async function newStoryProject(page: Page, title: string) {
  await page.getByRole("button", { name: "新建创作" }).first().click();
  await page.getByPlaceholder("给你的下一部作品取个名字").fill(title);
  await page.getByPlaceholder(/画面里有谁/).fill("快递员在雨夜送一封没有地址的信");
  await page.getByRole("button", { name: /进入创作工作台/ }).click();
  await page.getByRole("tab", { name: "工作流", exact: true }).click();
  await page.waitForSelector("article.graph-shot");
  await expect(page.locator('[role="dialog"]')).toHaveCount(0);
  return page.evaluate(() => location.hash.replace("#editor/", ""));
}

export function card(page: Page, id: string) {
  return page.locator(`article.free-node[data-node="${id}"]`);
}

export function frameImage(page: Page, id: string) {
  return card(page, id).locator(".free-frame img");
}

export async function selectCard(page: Page, id: string) {
  await card(page, id).locator(".free-frame").click({ position: { x: 12, y: 12 } });
}

export async function setPrompt(page: Page, id: string, text: string) {
  await selectCard(page, id);
  await page.getByRole("tab", { name: "Prompt" }).click();
  await page.getByLabel("提示词").fill(text);
}

export async function chooseCount(page: Page, count: number) {
  await page.getByRole("tab", { name: "Prompt" }).click();
  await page.locator("button.picker-pill").filter({ hasText: /^\d 张$/ }).click();
  const item = page.getByRole("menuitem", { name: `${count} 张`, exact: true });
  await item.focus();
  await page.keyboard.press("Enter");
}

// Mouse clicks on the canvas context menu do not register. Focusing the item and pressing Enter does.
export async function activateContextItem(page: Page, id: string, name: string | RegExp, timeout = 0) {
  await card(page, id).locator(".free-frame").click({ button: "right", position: { x: 12, y: 12 }, ...(timeout > 0 ? { timeout } : {}) });
  const item = page.getByRole("menuitem", { name });
  await item.focus();
  await page.keyboard.press("Enter");
}

export async function shotId(page: Page, index: number) {
  const id = await page.locator("article.graph-shot").nth(index).getAttribute("data-node");
  if (!id) throw new Error(`shot ${index} is missing`);
  return id;
}

export async function readMock(): Promise<MockLog> {
  const response = await fetch(`${mockURL}/__mock/requests`);
  if (!response.ok) throw new Error(`mock read ${response.status}`);
  return response.json() as Promise<MockLog>;
}

export async function resetMock() {
  const response = await fetch(`${mockURL}/__mock/reset`, { method: "POST" });
  if (!response.ok) throw new Error(`mock reset ${response.status}`);
}

export function callsFor(log: MockLog, marker: string) {
  const hit = (item: MockCall) => item.prompt.includes(marker);
  return [...log.minimax.filter(hit), ...log.seedream.filter(hit)];
}

export async function projectSnapshot(page: Page, projectId: string) {
  return page.evaluate(async (id) => {
    const response = await fetch(`/api/v1/projects/${id}`);
    if (!response.ok) throw new Error(`snapshot ${response.status}`);
    return response.json();
  }, projectId);
}

export async function adopted(page: Page, projectId: string, entityId: string) {
  const snapshot = await projectSnapshot(page, projectId);
  return (snapshot.takes ?? []).some((take: { entityId: string; selected: boolean }) => take.entityId === entityId && take.selected);
}

export async function imageRuns(page: Page, projectId: string) {
  return page.evaluate(async (id) => {
    const project = await (await fetch(`/api/v1/projects/${id}`)).json();
    const branchId = project.project.branchId as string;
    const body = await (await fetch(`/api/v1/runtime/runs?${new URLSearchParams({ projectId: id, branchId })}`)).json();
    return ((body.runs ?? []) as { id: string; state: string; goal?: string; modality?: string }[])
      .filter((run) => run.modality === "image")
      .map((run) => ({ id: run.id, state: run.state, goal: run.goal ?? "" }));
  }, projectId);
}

function pngChunk(type: string, data: Buffer) {
  const name = Buffer.from(type);
  const length = Buffer.alloc(4);
  length.writeUInt32BE(data.length);
  const checksum = Buffer.alloc(4);
  checksum.writeUInt32BE(crc32(Buffer.concat([name, data])) >>> 0);
  return Buffer.concat([length, name, data, checksum]);
}

export function solidPng(width = 32, height = 32) {
  const header = Buffer.alloc(13);
  header.writeUInt32BE(width, 0);
  header.writeUInt32BE(height, 4);
  header[8] = 8;
  header[9] = 2;
  const raw = Buffer.alloc(height * (1 + width * 3));
  for (let y = 0; y < height; y += 1) {
    const row = y * (1 + width * 3);
    raw[row] = 0;
    for (let x = 0; x < width; x += 1) {
      const offset = row + 1 + x * 3;
      raw[offset] = 180;
      raw[offset + 1] = 90;
      raw[offset + 2] = 40;
    }
  }
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    pngChunk("IHDR", header),
    pngChunk("IDAT", deflateSync(raw)),
    pngChunk("IEND", Buffer.alloc(0)),
  ]);
}
