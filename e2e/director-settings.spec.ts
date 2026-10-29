import { mkdir, writeFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { expect, test, type Locator, type Page } from "@playwright/test";
import { projectSnapshot, signIn } from "./helpers";

type Permission = "default" | "granted" | "denied";
type Notice = { title: string; options: { body?: string; silent?: boolean } };
type NoticeState = { permission: Permission; nextPermission: Permission; requests: number; created: Notice[] };
type Settings = { browserNotifications: boolean; notificationSound: boolean };
type Run = { id: string; state: string; modality: string; goal: string; planRevision: number; scope: { projectId: string; branchId: string; objectIds: string[] }; createdAt: string; updatedAt: string };
type Isolation = { apiRequests: number; allApiRequestsTarget8791: boolean; acceptedProjectCreates: number; blockedDevSessions: number; runtimePosts: number; testIdentityConfirmed: boolean };

const KEY = "orafo:director-settings:v1";
const PRIVATE_GOAL = "私密验收材料，不应进入系统通知：雨夜送信与人物设定";
const evidence = fileURLToPath(new URL("../evidence/director-settings-20261018/", import.meta.url));
const assistant = (page: Page) => page.getByRole("complementary", { name: "创作助手", exact: true });
const trigger = (page: Page) => assistant(page).getByRole("button", { name: "创作助手全局设置", exact: true });
const dialog = (page: Page) => page.getByRole("dialog", { name: "创作助手全局设置", exact: true });
const toggle = (page: Page, name: string) => dialog(page).getByRole("switch", { name, exact: true });

async function fakeNotifications(page: Page, nextPermission: Permission) {
  await page.addInitScript(({ nextPermission }) => {
    const permissionKey = "__director-test-notification-permission";
    const requestsKey = "__director-test-notification-requests";
    const noticesKey = "__director-test-notifications";
    const state = {
      permission: (sessionStorage.getItem(permissionKey) ?? "default") as Permission,
      nextPermission,
      requests: Number(sessionStorage.getItem(requestsKey) ?? 0),
      created: JSON.parse(sessionStorage.getItem(noticesKey) ?? "[]") as Notice[],
    };
    class FakeNotification extends EventTarget {
      static get permission() { return state.permission; }
      static async requestPermission(callback?: (permission: Permission) => void) {
        state.requests += 1;
        state.permission = state.nextPermission;
        sessionStorage.setItem(permissionKey, state.permission);
        sessionStorage.setItem(requestsKey, String(state.requests));
        callback?.(state.permission);
        return state.permission;
      }
      constructor(title: string, options: NotificationOptions = {}) {
        super();
        state.created.push({ title, options: { body: options.body, silent: options.silent } });
        sessionStorage.setItem(noticesKey, JSON.stringify(state.created));
      }
      close() { /* This is an isolated fake; no operating-system notice exists. */ }
    }
    Object.defineProperty(window, "Notification", { configurable: true, value: FakeNotification });
    Object.defineProperty(window, "__directorNotices", { configurable: true, value: state });
  }, { nextPermission });
}

async function notices(page: Page) {
  return page.evaluate(() => (window as unknown as { __directorNotices: NoticeState }).__directorNotices);
}

async function storedSettings(page: Page): Promise<Settings | null> {
  return page.evaluate(key => JSON.parse(localStorage.getItem(key) ?? "null"), KEY);
}

async function isolateApi(page: Page): Promise<Isolation> {
  const proof: Isolation = { apiRequests: 0, allApiRequestsTarget8791: true, acceptedProjectCreates: 0, blockedDevSessions: 0, runtimePosts: 0, testIdentityConfirmed: false };
  // Never depend on the reused Vite server's proxy environment. This route is
  // installed before sign-in and forwards every unmocked API request to the
  // independently verified test API, retaining cookies, Origin, CSRF and body.
  await page.route("http://localhost:5174/api/**", async route => {
    const request = route.request();
    const original = new URL(request.url());
    const target = `http://127.0.0.1:8791${original.pathname}${original.search}`;
    proof.apiRequests += 1;
    proof.allApiRequestsTarget8791 &&= new URL(target).origin === "http://127.0.0.1:8791";
    const response = await route.fetch({ url: target, method: request.method(), headers: await request.allHeaders(), postData: request.postDataBuffer() ?? undefined, maxRedirects: 0 });
    if (request.method() === "POST" && original.pathname === "/api/v1/projects" && response.ok()) proof.acceptedProjectCreates += 1;
    await route.fulfill({ response });
  });
  await page.route("http://localhost:5174/__orafo/dev-session", async route => {
    proof.blockedDevSessions += 1;
    await route.fulfill({ status: 404, json: { code: "test_dev_session_blocked" } });
  });
  await page.route(/\/api\/v1\/runtime\/runs(?:\?.*)?$/, async route => {
    if (route.request().method() !== "POST") return route.fallback();
    proof.runtimePosts += 1;
    await route.fulfill({ status: 400, json: { code: "unexpected_model_call", message: "设置验收不发送模型任务" } });
  });
  return proof;
}

async function makeProject(page: Page, title: string) {
  page.setDefaultTimeout(20_000);
  const isolation = await isolateApi(page);
  await signIn(page);
  const identity = await page.evaluate(async () => {
    const response = await fetch("/api/v1/auth/session");
    const value = await response.json();
    return response.ok && value.user?.name === "测试工作室";
  });
  isolation.testIdentityConfirmed = identity;
  expect(identity).toBe(true);
  expect(await page.evaluate(async () => (await fetch("/__orafo/dev-session", { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}" })).status)).toBe(404);
  await page.getByRole("button", { name: "画布工作台：打开空白画布开始创作", exact: true }).click();
  await expect(page).toHaveURL(/#editor\/[0-9a-f-]+$/);
  const projectId = await page.evaluate(() => location.hash.replace("#editor/", ""));
  await expect(assistant(page)).toBeVisible();
  await page.getByRole("textbox", { name: "项目名称", exact: true }).fill(title);
  await page.getByRole("textbox", { name: "项目名称", exact: true }).press("Tab");
  await expect.poll(async () => (await projectSnapshot(page, projectId)).project.name).toBe(title);
  const snapshot = await projectSnapshot(page, projectId);
  expect(snapshot.entities.length).toBeGreaterThan(0);
  expect(isolation.runtimePosts).toBe(0);
  return { projectId, branchId: snapshot.project.branchId as string, isolation };
}

async function assertIsolation(proof: Isolation, name: string) {
  expect(proof.apiRequests).toBeGreaterThan(0);
  expect(proof.allApiRequestsTarget8791).toBe(true);
  expect(proof.acceptedProjectCreates).toBe(1);
  expect(proof.blockedDevSessions).toBeGreaterThan(0);
  expect(proof.testIdentityConfirmed).toBe(true);
  expect(proof.runtimePosts).toBe(0);
  await mkdir(evidence, { recursive: true });
  await writeFile(`${evidence}/${name}-isolation.json`, `${JSON.stringify(proof, null, 2)}\n`);
}

async function openSettings(page: Page) {
  await trigger(page).click();
  await expect(dialog(page)).toBeVisible();
  await expect(dialog(page).getByRole("heading", { name: "创作助手全局设置", exact: true })).toBeVisible();
  return dialog(page);
}

async function assertDisabledCollaboration(page: Page) {
  for (const name of ["自动生成图片/视频/音频/剧本", "积分预算管理"]) {
    await expect(toggle(page, name)).toBeEnabled();
    await expect(toggle(page, name)).not.toBeChecked();
  }
  await expect(dialog(page)).toContainText("1000");
  await expect(dialog(page).getByRole("button", { name: "编辑积分预算阈值", exact: true })).toBeDisabled();
  await expect(dialog(page)).toContainText("可以打开本周期已结算积分提醒");
  await expect(dialog(page)).not.toContainText("仍不可用");
}

async function screenshotAndBounds(page: Page, filename: string) {
  await mkdir(evidence, { recursive: true });
  await expect(page.locator("[data-sonner-toast]")).toHaveCount(0, { timeout: 12_000 });
  await page.screenshot({ path: `${evidence}/${filename}`, fullPage: true, animations: "disabled" });
  const box = await dialog(page).boundingBox();
  const viewport = page.viewportSize()!;
  expect(box).not.toBeNull();
  expect(box!.x).toBeGreaterThanOrEqual(0);
  expect(box!.y).toBeGreaterThanOrEqual(0);
  expect(box!.x + box!.width).toBeLessThanOrEqual(viewport.width);
  expect(box!.y + box!.height).toBeLessThanOrEqual(viewport.height);
  expect(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)).toBe(false);
}

async function assertTouchTarget(target: Locator) {
  const box = await target.boundingBox();
  expect(box).not.toBeNull();
  expect(box!.width).toBeGreaterThanOrEqual(44);
  expect(box!.height).toBeGreaterThanOrEqual(44);
}

async function runProjection(page: Page, projectId: string, branchId: string) {
  let rows: Run[] = [];
  let reads = 0;
  await page.route(/\/api\/v1\/runtime\/runs(?:\?.*)?$/, async route => {
    const url = new URL(route.request().url());
    if (route.request().method() !== "GET" || url.searchParams.get("projectId") !== projectId || url.searchParams.get("branchId") !== branchId) return route.fallback();
    reads += 1;
    await route.fulfill({ status: 200, json: { runs: rows } });
  });
  return {
    replace: (value: Run[]) => { rows = value; },
    reads: () => reads,
    tick: async () => {
      const before = reads;
      await page.clock.fastForward(5000);
      await expect.poll(() => reads).toBeGreaterThan(before);
    },
  };
}

function run(projectId: string, branchId: string, suffix: number, state: string, modality = "image"): Run {
  return { id: `00000000-0000-4000-8000-${String(suffix).padStart(12, "0")}`, state, modality, goal: PRIVATE_GOAL, planRevision: 1, scope: { projectId, branchId, objectIds: [] }, createdAt: "2026-10-18T00:00:00Z", updatedAt: "2026-10-18T00:00:00Z" };
}

test("全局设置可打开自动准备和余额提醒，显式授权通知并仅提醒观察到的完成或失败", async ({ page }) => {
  test.setTimeout(180_000);
  await fakeNotifications(page, "granted");
  await page.setViewportSize({ width: 1685, height: 1226 });
  const { projectId, branchId, isolation } = await makeProject(page, `[验收] 创作设置 ${Date.now()}`);
  const projection = await runProjection(page, projectId, branchId);
  const baseline = run(projectId, branchId, 1, "succeeded");
  projection.replace([baseline]);
  await page.clock.install();

  await openSettings(page);
  await assertDisabledCollaboration(page);
  await toggle(page, "自动生成图片/视频/音频/剧本").click();
  await expect(toggle(page, "自动生成图片/视频/音频/剧本")).toBeChecked();
  await expect(dialog(page)).toContainText("每次仍先显示报价");
  await toggle(page, "自动生成图片/视频/音频/剧本").click();
  await expect(toggle(page, "自动生成图片/视频/音频/剧本")).not.toBeChecked();
  await expect(toggle(page, "浏览器通知")).not.toBeChecked();
  await expect(toggle(page, "通知声音")).toBeDisabled();
  expect((await notices(page)).requests).toBe(0);
  await screenshotAndBounds(page, "desktop-1685.png");
  await toggle(page, "浏览器通知").click();
  await expect(toggle(page, "浏览器通知")).toBeChecked();
  await expect(toggle(page, "通知声音")).toBeEnabled();
  await expect.poll(async () => (await notices(page)).requests).toBe(1);
  await expect.poll(() => projection.reads()).toBeGreaterThan(0);
  expect((await notices(page)).created).toHaveLength(0);
  const soundBefore = await toggle(page, "通知声音").getAttribute("aria-checked") === "true";
  await toggle(page, "通知声音").click();
  await expect.poll(async () => (await storedSettings(page))?.notificationSound).toBe(!soundBefore);
  if (!soundBefore) await toggle(page, "通知声音").click();
  await expect(toggle(page, "通知声音")).not.toBeChecked();
  await expect.poll(async () => (await storedSettings(page))?.browserNotifications).toBe(true);
  await page.setViewportSize({ width: 1440, height: 900 });
  await screenshotAndBounds(page, "desktop-1440.png");
  await dialog(page).getByRole("button", { name: "完成", exact: true }).click();
  await expect(dialog(page)).toHaveCount(0);
  await expect(trigger(page)).toBeFocused();
  await openSettings(page);
  expect((await notices(page)).requests).toBe(1);
  await page.keyboard.press("Escape");
  await expect(dialog(page)).toHaveCount(0);
  await expect(trigger(page)).toBeFocused();

  projection.replace([baseline, run(projectId, branchId, 2, "running"), run(projectId, branchId, 3, "queued", "text"), run(projectId, branchId, 4, "running", "video"), run(projectId, branchId, 5, "running", "speech"), run("another-project", branchId, 6, "running"), run(projectId, "another-branch", 7, "running"), run(projectId, branchId, 8, "running", "speech")]);
  await projection.tick();
  expect((await notices(page)).created).toHaveLength(0);
  projection.replace([baseline, run(projectId, branchId, 2, "succeeded"), run(projectId, branchId, 3, "failed", "text"), run(projectId, branchId, 4, "cancelled", "video"), run(projectId, branchId, 5, "waiting_external", "speech"), run("another-project", branchId, 6, "succeeded"), run(projectId, "another-branch", 7, "succeeded"), run(projectId, branchId, 8, "succeeded", "speech")]);
  await projection.tick();
  await expect.poll(async () => (await notices(page)).created.length).toBe(3);
  const emitted = (await notices(page)).created;
  expect(emitted.map(notice => notice.title).sort()).toEqual(["创作已完成", "创作已完成", "创作需要处理"].sort());
  for (const notice of emitted) {
    expect(JSON.stringify(notice)).not.toContain(PRIVATE_GOAL);
    expect(notice.options.body?.trim()).toBeTruthy();
  }
  await projection.tick();
  expect((await notices(page)).created).toHaveLength(3);
  const freshTime = await page.evaluate(() => new Date().toISOString());
  projection.replace([baseline, { ...run(projectId, branchId, 9, "succeeded", "video"), createdAt: freshTime, updatedAt: freshTime }]);
  await projection.tick();
  await expect.poll(async () => (await notices(page)).created.length).toBe(4);
  const fastNotice = (await notices(page)).created[3];
  expect(fastNotice.title).toBe("创作已完成");
  expect(JSON.stringify(fastNotice)).not.toContain(PRIVATE_GOAL);
  await projection.tick();
  expect((await notices(page)).created).toHaveLength(4);

  await openSettings(page);
  await toggle(page, "浏览器通知").click();
  await expect(toggle(page, "浏览器通知")).not.toBeChecked();
  await expect(toggle(page, "通知声音")).toBeDisabled();
  await expect.poll(async () => (await storedSettings(page))?.browserNotifications).toBe(false);
  await dialog(page).getByRole("button", { name: "关闭全局设置", exact: true }).click();
  await expect(dialog(page)).toHaveCount(0);
  await expect(trigger(page)).toBeFocused();
  await page.clock.resume();
  await page.reload();
  await expect(assistant(page)).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`#editor/${projectId}$`));
  await openSettings(page);
  await expect(toggle(page, "浏览器通知")).not.toBeChecked();
  await expect(toggle(page, "通知声音")).not.toBeChecked();
  await expect(toggle(page, "通知声音")).toBeDisabled();
  expect((await notices(page)).requests).toBe(1);
  expect((await notices(page)).created).toHaveLength(4);
  await assertIsolation(isolation, "desktop");
});

test("拒绝浏览器通知后保持关闭，重新打开设置不再次请求权限", async ({ page }) => {
  await fakeNotifications(page, "denied");
  const { isolation } = await makeProject(page, `[验收] 通知拒绝 ${Date.now()}`);
  await openSettings(page);
  expect((await notices(page)).requests).toBe(0);
  await toggle(page, "浏览器通知").click();
  await expect.poll(async () => (await notices(page)).requests).toBe(1);
  await expect(toggle(page, "浏览器通知")).not.toBeChecked();
  await expect(toggle(page, "通知声音")).toBeDisabled();
  expect((await notices(page)).created).toHaveLength(0);
  expect((await storedSettings(page))?.browserNotifications ?? false).toBe(false);
  await dialog(page).getByRole("button", { name: "完成", exact: true }).click();
  await openSettings(page);
  expect((await notices(page)).requests).toBe(1);
  await assertIsolation(isolation, "denied");
});

test.describe("创作设置触控布局", () => {
  test.use({ hasTouch: true, viewport: { width: 1440, height: 900 } });

  test("390和320窄屏弹窗可滚动，通知开关与完成按钮至少44px", async ({ page }) => {
    await fakeNotifications(page, "granted");
    const { isolation } = await makeProject(page, `[验收] 触控创作设置 ${Date.now()}`);
    for (const viewport of [{ width: 390, height: 844 }, { width: 320, height: 640 }]) {
      await page.setViewportSize(viewport);
      await assertTouchTarget(trigger(page));
      await openSettings(page);
      await assertDisabledCollaboration(page);
      if (viewport.width === 320) expect(await dialog(page).evaluate(element => element.scrollHeight > element.clientHeight)).toBe(true);
      await screenshotAndBounds(page, `touch-${viewport.width}.png`);
      for (const name of ["浏览器通知", "通知声音"]) {
        const control = toggle(page, name);
        await control.scrollIntoViewIfNeeded();
        await assertTouchTarget(control);
      }
      const complete = dialog(page).getByRole("button", { name: "完成", exact: true });
      await complete.scrollIntoViewIfNeeded();
      await assertTouchTarget(complete);
      const completeBox = await complete.boundingBox();
      expect(completeBox!.y).toBeGreaterThanOrEqual(0);
      expect(completeBox!.y + completeBox!.height).toBeLessThanOrEqual(viewport.height);
      await screenshotAndBounds(page, `touch-${viewport.width}-notifications.png`);
      await complete.click();
      await expect(dialog(page)).toHaveCount(0);
      await expect(trigger(page)).toBeFocused();
    }
    expect((await notices(page)).requests).toBe(0);
    expect((await notices(page)).created).toHaveLength(0);
    await assertIsolation(isolation, "touch");
  });
});
