import { createHash, randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Locator, type Page } from "@playwright/test";

const sha = (body: Buffer) => createHash("sha256").update(body).digest("hex");
const tracing = (page: Page) => page.getByRole("dialog", { name: "原任务去向", exact: true });
const candidateDialog = (page: Page) => page.getByRole("dialog", { name: "候选", exact: true });
const timeline = (page: Page) => page.getByRole("region", { name: "时间线", exact: true });
const node = (page: Page, id: string) => page.locator(`article.free-node[data-node="${id}"]`);
type Project = { id: string; branchId: string };
type Source = { project: Project; entityId: string; take: any; asset: any; runId: string };
async function get(api: APIRequestContext, path: string) {
  const response = await api.get(`/api/v1${path}`);
  expect(response.ok(), `GET ${path}: ${response.status()} ${await response.text()}`).toBe(true);
  return response.json();
}
const snapshot = (api: APIRequestContext, p: Project) => get(api, `/projects/${p.id}?branchId=${p.branchId}`);
const runs = async (api: APIRequestContext, p: Project) => (await get(api, `/runtime/runs?projectId=${p.id}&branchId=${p.branchId}`)).runs;
const attach = (name: string, value: unknown) => test.info().attach(name, { body: JSON.stringify(value, null, 2), contentType: "application/json" });
const tracePath = (source: Source) => `/api/v1/runtime/runs/${source.runId}/trace`;

test.beforeEach(({ page }, info) => {
  test.skip(info.project.use.baseURL !== "http://127.0.0.1:5308", "Dedicated creation trace fixture only; never use a shared development server.");
  page.on("response", async response => {
    if (!response.url().includes("/api/v1/") || response.status() < 400 || response.url().endsWith("/auth/session")) return;
    console.log(`[trace HTTP ${response.status()}] ${response.request().method()} ${new URL(response.url()).pathname} ${(await response.text().catch(() => "")).slice(0, 220)}`);
  });
});

async function signIn(page: Page) {
  await page.goto("/");
  await page.waitForSelector(".auth-card, .dashboard, article.free-node");
  const auth = page.locator(".auth-card");
  if (await auth.count()) {
    const setup = await auth.locator("h1").textContent() === "创建工作室账号";
    if (!setup && await auth.locator("h1").textContent() !== "注册新账号") await auth.getByRole("button", { name: "注册新账号", exact: true }).click();
    const name = `${process.env.ORAFO_TRACE_E2E_ACCOUNT ?? "R04来源互链"}-${randomUUID().slice(0, 8)}`;
    if (!setup) await auth.getByLabel("邀请码（选填）", { exact: true }).fill("");
    await auth.getByLabel("账户名", { exact: true }).fill(name);
    await auth.getByLabel("密码", { exact: true }).fill("creation-trace-isolated-password");
    await auth.getByLabel("再输一次密码", { exact: true }).fill("creation-trace-isolated-password");
    await auth.getByRole("button", { name: setup ? "创建并进入" : "创建账号", exact: true }).click();
    await attach("ordinary-test-account.json", { name, entry: setup ? "setup" : "register-empty-invitation" });
  }
  await expect(page.locator(".dashboard, article.free-node").first()).toBeVisible();
  await page.waitForLoadState("networkidle");
}

async function actualCandidate(page: Page, api: APIRequestContext): Promise<Source> {
  await signIn(page);
  await page.getByRole("button", { name: "新建创作", exact: true }).first().click();
  const dialog = page.getByRole("dialog", { name: "新建", exact: true });
  await dialog.getByRole("tab", { name: "图片", exact: true }).click();
  await dialog.getByLabel("项目名称", { exact: true }).fill(`来源互链-${randomUUID().slice(0, 6)}`);
  await dialog.getByRole("button", { name: "进入创作工作台", exact: true }).click();
  await expect(page).toHaveURL(/#editor\/[a-f0-9-]{36}$/);
  const saved = await get(api, `/projects/${new URL(page.url()).hash.slice("#editor/".length)}`);
  const project = saved.project as Project;
  expect(saved.project.kind).toBe("visual"); expect(await runs(api, project)).toEqual([]);
  const entityId = saved.entities.find((row: any) => row.type === "design")?.id;
  expect(entityId).toBeTruthy();
  await page.getByRole("tab", { name: "工作流", exact: true }).click();
  await node(page, entityId).locator(".free-frame").click({ position: { x: 12, y: 12 } });
  await page.getByRole("textbox", { name: "当前节点描述", exact: true }).fill("TRACE_UI_PRIVATE_PROMPT 合成静态蓝色原件，只验证来源，不自动采用");
  const composer = page.locator("section.node-prompt");
  await composer.getByRole("button", { name: /^选择模型/ }).click();
  await page.getByRole("listbox", { name: "模型", exact: true }).getByRole("option", { name: /^image-01(?!-)/ }).click();
  await composer.getByRole("button", { name: /^画面设置/ }).click();
  await page.getByRole("group", { name: "生成数量", exact: true }).getByRole("button", { name: "1张", exact: true }).click();
  await page.keyboard.press("Escape");
  const send = composer.getByRole("button", { name: /^发送，本次 / });
  await expect(send).toBeEnabled(); await send.click();
  let take: any;
  await expect.poll(async () => {
    const current = await snapshot(api, project), originalRuns = await runs(api, project);
    const failed = originalRuns.find((row: any) => ["failed", "interrupted"].includes(row.state)); expect(failed, failed?.reason).toBeFalsy();
    take = current.takes.find((row: any) => row.entityId === entityId);
    return take && originalRuns.some((row: any) => row.id === take.provenance?.runId && row.state === "succeeded") ? take.id : "";
  }, { timeout: 90_000 }).not.toBe("");
  await expect(node(page, entityId).locator(".node-name-status")).toContainText("候选");
  const current = await snapshot(api, project), asset = current.assets.find((row: any) => row.id === take.assetId);
  expect(take).toMatchObject({ selected: false, status: "candidate" }); expect(asset).toBeTruthy();
  const original = await api.get(`/api/v1/assets/${asset.id}/file`); expect(original.ok()).toBe(true);
  const bytes = await original.body(); expect(sha(bytes)).toBe(asset.sha256); expect(bytes.length).toBe(asset.size);
  await test.info().attach("actual-original-candidate.png", { body: bytes, contentType: "image/png" });
  await attach("actual-original-candidate.json", { projectId: project.id, branchId: project.branchId, take, assetId: asset.id, actualSha256: sha(bytes), bytes: bytes.length, automaticAdoption: false });
  return { project, entityId, take, asset, runId: take.provenance.runId };
}

async function openCandidate(page: Page, source: Source) {
  if (!await candidateDialog(page).count()) await node(page, source.entityId).getByRole("button", { name: "查看候选", exact: true }).click();
  await expect(candidateDialog(page)).toBeVisible(); return candidateDialog(page);
}
function sourceButton(container: Locator, source: Source) {
  return container.getByRole("button", { name: "查看原任务去向", exact: true }).and(container.locator(`[data-trace-run="${source.runId}"]`));
}
async function readByClick(page: Page, source: Source, button: Locator) {
  const original = page.waitForResponse(response => response.request().method() === "GET" && new URL(response.url()).pathname === tracePath(source));
  await button.click(); const response = await original;
  expect(response.ok(), await response.text()).toBe(true); expect(response.headers()["cache-control"]).toContain("no-store");
  const value = await response.json();
  expect(value.identity).toMatchObject({ projectId: source.project.id, branchId: source.project.branchId, runId: source.runId });
  expect(JSON.stringify(value)).not.toContain("TRACE_UI_PRIVATE_PROMPT"); expect(JSON.stringify(value)).not.toContain("storageKey");
  await expect(tracing(page)).toBeVisible(); await expect(tracing(page)).toHaveAttribute("data-run-trace", source.runId);
  await expect(tracing(page).locator(`[data-trace-take="${source.take.id}"][data-trace-asset="${source.asset.id}"]`)).toHaveCount(1);
  return value;
}
async function closeTrace(page: Page) { await tracing(page).getByRole("button", { name: "Close", exact: true }).click(); await expect(tracing(page)).toHaveCount(0); }
async function fromHistory(page: Page, source: Source) {
  await page.getByRole("button", { name: "生成历史", exact: true }).click();
  return readByClick(page, source, sourceButton(page.getByRole("dialog", { name: "生成历史", exact: true }), source));
}
async function place(page: Page, source: Source, start: number) {
  const clip = timeline(page), details = clip.locator("details.film-material-picker");
  if (await details.getAttribute("open") === null) await details.locator("summary").click();
  await clip.getByRole("combobox", { name: "组接素材", exact: true }).selectOption(source.take.id);
  await clip.getByLabel("素材源入点", { exact: true }).fill("0"); await clip.getByLabel("素材源出点", { exact: true }).fill("1");
  await clip.getByLabel("素材时间线开始", { exact: true }).fill(String(start));
  await clip.getByRole("button", { name: "预览覆盖", exact: true }).click(); await clip.getByRole("button", { name: "确认修改", exact: true }).click();
  await expect(clip.getByRole("button", { name: "确认修改", exact: true })).toHaveCount(0); await expect(clip).toHaveAttribute("aria-busy", "false");
}
function watchCreativeWrites(page: Page) {
  const posts: string[] = [];
  const listen = (request: any) => { const path = new URL(request.url()).pathname; if (request.method() === "POST" && /\/(?:runtime\/(?:runs|plans|image-batches)|projects\/[^/]+\/commands|render|invocations|decisions)(?:\/|$)/.test(path)) posts.push(path); };
  page.on("request", listen); return { posts, stop: () => page.off("request", listen) };
}

test("真实候选、采用和两处剪辑沿同一原任务互链，定位只读且不新增执行", async ({ page, context }) => {
  const source = await actualCandidate(page, context.request);
  const preview = await openCandidate(page, source);
  const initial = await readByClick(page, source, sourceButton(preview, source));
  expect(initial.outputs).toHaveLength(1); expect(initial.outputs[0]).toMatchObject({ takeId: source.take.id, assetId: source.asset.id, selected: false, usages: [] });
  expect(initial.outputs[0].adoption).toBeUndefined(); expect(initial.nodeConversation).toBeUndefined(); expect(initial.production).toBeUndefined();
  await expect(tracing(page)).toContainText("当前节点未采用此 Take"); await closeTrace(page);
  const adopt = await openCandidate(page, source); await adopt.getByRole("button", { name: "采用", exact: true }).click();
  await expect.poll(async () => (await snapshot(context.request, source.project)).takes.find((row: any) => row.id === source.take.id)?.selected).toBe(true);
  if (await candidateDialog(page).count()) await candidateDialog(page).getByRole("button", { name: "Close", exact: true }).click();
  await page.getByRole("button", { name: "剪辑时间线", exact: true }).click(); await expect(timeline(page)).toHaveAttribute("aria-busy", "false");
  await place(page, source, 0); await place(page, source, 2);
  const before = await snapshot(context.request, source.project); expect(before.clips).toHaveLength(2);
  const usage = before.clips.find((row: any) => row.startTick === 2000); expect(usage).toBeTruthy();
  const firstUsage = before.clips.find((row: any) => row.startTick === 0); expect(firstUsage).toBeTruthy();
  await timeline(page).locator(`[data-timeline-usage="${firstUsage.id}"]`).click();
  await timeline(page).getByLabel("播放头秒数", { exact: true }).fill("0");
  await expect(timeline(page).locator(`[data-timeline-usage="${firstUsage.id}"]`)).toHaveAttribute("aria-pressed", "true");
  await timeline(page).getByRole("button", { name: "关闭", exact: true }).click();
  const beforeRuns = await runs(context.request, source.project), beforeBilling = await get(context.request, "/billing");
  const writes = watchCreativeWrites(page);
  const historyTrace = await fromHistory(page, source);
  const output = historyTrace.outputs[0]; expect(output).toMatchObject({ takeId: source.take.id, assetId: source.asset.id, sha256: source.asset.sha256, selected: true });
  expect(output.registration).toEqual(initial.outputs[0].registration); expect(output.adoption.commandId).toMatch(/^[a-f0-9-]{36}$/); expect(output.adoption.eventId).toBeGreaterThan(0);
  expect(output.usages).toHaveLength(2);
  expect(output.usages.find((row: any) => row.usageId === usage.id)).toMatchObject({ revision: usage.revision, targetEntityId: usage.entityId, takeId: usage.takeId, trackId: usage.trackId, startTick: usage.startTick, sourceInTick: usage.sourceInTick, durationTick: usage.durationTick, timebase: usage.timebase, sourceTimebase: usage.sourceTimebase, playbackRate: usage.playbackRate });
  const article = tracing(page).locator(`[data-trace-take="${source.take.id}"]`); await article.getByText("原登记与采用回执", { exact: true }).click();
  await expect(article.locator(`[data-trace-command="${output.registration.commandId}"]`)).toBeVisible(); await expect(article.locator(`[data-trace-adoption="${output.adoption.commandId}"]`)).toBeVisible();
  await page.screenshot({ path: test.info().outputPath("original-run-destination-1440.png"), animations: "disabled" });
  await page.setViewportSize({ width: 390, height: 844 }); await expect(tracing(page)).toBeVisible();
  await page.screenshot({ path: test.info().outputPath("original-run-destination-390.png"), animations: "disabled" }); await page.setViewportSize({ width: 1440, height: 950 });
  await tracing(page).locator(`[data-trace-usage="${usage.id}"]`).getByRole("button", { name: "定位这处剪辑", exact: true }).click();
  await expect(tracing(page)).toHaveCount(0); await expect(timeline(page).locator(`[data-timeline-usage="${usage.id}"]`)).toHaveClass(/is-selected/);
  await expect(timeline(page).getByLabel("播放头秒数", { exact: true })).toHaveValue("2");
  expect(await snapshot(context.request, source.project)).toEqual(before); expect(await runs(context.request, source.project)).toEqual(beforeRuns); expect(await get(context.request, "/billing")).toEqual(beforeBilling); expect(writes.posts).toEqual([]); writes.stop();
  await attach("same-original-run-adoption-usage.json", { projectId: source.project.id, branchId: source.project.branchId, runId: source.runId, initial, current: historyTrace, locatedUsage: usage, creativePOSTsDuringReads: writes.posts, newRuns: 0, newBilling: 0 });
});

test("来源读取丢响应后只GET原任务，刷新从历史回读同原ID且不采用或重派", async ({ page, context }) => {
  const source = await actualCandidate(page, context.request), before = await snapshot(context.request, source.project), beforeRuns = await runs(context.request, source.project), beforeBilling = await get(context.request, "/billing");
  const preview = await openCandidate(page, source), reads: string[] = [], losses: { runId: string; url: string }[] = []; let loseInitialReads = true;
  page.on("request", request => { if (request.method() === "GET" && new URL(request.url()).pathname === tracePath(source)) reads.push(request.url()); });
  const writes = watchCreativeWrites(page);
  await page.route(`**${tracePath(source)}?*`, async route => {
    if (route.request().method() !== "GET" || !loseInitialReads) return route.continue();
    const original = await route.fetch(); expect(original.ok(), await original.text()).toBe(true); expect((await original.json()).identity.runId).toBe(source.runId);
    losses.push({ runId: source.runId, url: route.request().url() }); await route.abort("connectionfailed");
  });
  await sourceButton(preview, source).click(); await expect(tracing(page).getByRole("alert")).toBeVisible();
  await expect(tracing(page).locator("[data-trace-take]")).toHaveCount(0); expect(reads).toHaveLength(2); expect(losses).toHaveLength(2);
  loseInitialReads = false;
  const recovered = await readByClick(page, source, tracing(page).getByRole("button", { name: "重新读取原任务去向", exact: true }));
  expect(reads).toHaveLength(3); expect(recovered.outputs[0]).toMatchObject({ takeId: source.take.id, assetId: source.asset.id, selected: false, usages: [] });
  await closeTrace(page); await page.reload(); await expect(node(page, source.entityId)).toBeVisible(); await expect(tracing(page)).toHaveCount(0);
  const refreshed = await fromHistory(page, source); expect(refreshed.identity).toEqual(recovered.identity); expect(refreshed.outputs).toEqual(recovered.outputs); expect(reads).toHaveLength(4);
  expect(await snapshot(context.request, source.project)).toEqual(before); expect(await runs(context.request, source.project)).toEqual(beforeRuns); expect(await get(context.request, "/billing")).toEqual(beforeBilling); expect(writes.posts).toEqual([]); writes.stop();
  await attach("original-trace-GET-only-recovery.json", { projectId: source.project.id, branchId: source.project.branchId, runId: source.runId, lostOriginalRead: losses.length > 0, losses, reads, recovered, refreshed, creativePOSTs: writes.posts, newRuns: 0, newBilling: 0, automaticAdoption: false });
});
