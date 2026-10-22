import { expect, test, type Page } from "@playwright/test";
import { writeFile } from "node:fs/promises";
import { projectSnapshot, signIn } from "./helpers";

const first = "深夜，母亲又把旧信放回抽屉。\r\n😀小雨误以为她从不想念父亲。\r母亲说：「邮票背后有他的字。」";
const second = "小雨翻到邮票背面，读见父亲留给她的祝福。她终于把那封信带回家。";
const tag = "orafo:emotion-design:v1";
type Scope = { projectId: string; branchId: string; entityId: string; scriptId: string };
const workspace = (page: Page) => page.getByRole("region", { name: "情绪创作工作区" });
async function enter(page: Page) {
  const projects = page.waitForResponse(response => new URL(response.url()).pathname === "/api/v1/projects/page" && response.request().method() === "GET", { timeout: 30000 });
  await Promise.all([signIn(page, { waitForIdle: false }), projects]);
}

async function command(page: Page, scope: Scope, type: string, payload: object, entityIds: string[], expectedRevisions: Record<string, number>, allowNoChange = false) {
  return page.evaluate(async input => {
    const session = await (await fetch("/api/v1/auth/session")).json();
    const response = await fetch(`/api/v1/projects/${input.scope.projectId}/commands`, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": session.csrfToken }, body: JSON.stringify({ schemaVersion: 1, commandId: crypto.randomUUID(), correlationId: crypto.randomUUID(), type: input.type, workspaceId: session.workspace.id, projectId: input.scope.projectId, branchId: input.scope.branchId, actor: { kind: "user", id: session.user.id }, scope: { entityIds: input.entityIds }, expectedRevisions: input.expectedRevisions, payload: input.payload }) });
    const result = await response.json();
    if (!response.ok && !(input.allowNoChange && result.code === "no_change")) throw new Error(`${input.type} ${response.status} ${JSON.stringify(result)}`);
    return { httpStatus: response.status, ...result };
  }, { scope, type, payload, entityIds, expectedRevisions, allowNoChange });
}
async function createFixture(page: Page): Promise<Scope> {
  return page.evaluate(async ({ first, second }) => {
    const session = await (await fetch("/api/v1/auth/session")).json(), headers = { "Content-Type": "application/json", "X-CSRF-Token": session.csrfToken };
    const response = await fetch("/api/v1/projects", { method: "POST", headers: { ...headers, "Idempotency-Key": crypto.randomUUID() }, body: JSON.stringify({ name: `情绪创作验收 · ${Date.now()}`, kind: "narrative", description: "手工原稿与结构审校，不派模型" }) });
    if (!response.ok) throw new Error(`create ${response.status}`);
    const project = await response.json(), snapshot = await (await fetch(`/api/v1/projects/${project.id}`)).json();
    const target = snapshot.entities.find((entity: { type: string }) => entity.type === "script");
    if (!target) throw new Error("Narrative template manuscript missing");
    const entityId = target.id, scriptId = crypto.randomUUID();
    async function send(type: string, payload: object, expectedRevisions: Record<string, number>) {
      const result = await fetch(`/api/v1/projects/${project.id}/commands`, { method: "POST", headers, body: JSON.stringify({ schemaVersion: 1, commandId: crypto.randomUUID(), correlationId: crypto.randomUUID(), type, workspaceId: session.workspace.id, projectId: project.id, branchId: snapshot.project.branchId, actor: { kind: "user", id: session.user.id }, scope: { entityIds: [entityId] }, expectedRevisions, payload }) });
      if (!result.ok) throw new Error(`${type} ${result.status} ${await result.text()}`);
    }
    await send("entity.update", { id: entityId, title: "邮票背面的信", content: first + "\n\n" + second }, { [entityId]: target.revision });
    await send("script.initialize", { id: scriptId, entityId, blocks: [{ id: crypto.randomUUID(), kind: "raw", text: first }, { id: crypto.randomUUID(), kind: "raw", text: second }], scenes: [] }, { [entityId]: target.revision + 1 });
    return { projectId: project.id, branchId: snapshot.project.branchId, entityId, scriptId };
  }, { first, second });
}
async function open(page: Page, scope: Scope, inPage = false) {
  if (inPage) await page.evaluate(id => { location.hash = `#editor/${id}`; }, scope.projectId);
  else await page.goto(`/#editor/${scope.projectId}`);
  const projectName = (await projectSnapshot(page, scope.projectId)).project.name;
  await expect(page.getByRole("textbox", { name: "项目名称", exact: true })).toHaveValue(projectName);
  const tab = page.getByRole("tab", { name: "工作流", exact: true }); await tab.click();
  if (scope.entityId) {
    const launch = page.locator(`article.graph-script[data-node="${scope.entityId}"]`);
    await expect(launch).toBeVisible({ timeout: 15000 }); await launch.focus(); await page.keyboard.press("Enter");
  } else {
    await page.getByRole("button", { name: "更多创作入口", exact: true }).click();
    const item = page.getByRole("menuitem", { name: "打开剧本", exact: true }); await item.focus(); await page.keyboard.press("Enter");
  }
  await page.getByRole("dialog", { name: /^剧本编辑器/ }).getByRole("button", { name: "创作意图", exact: true }).click();
  // The real entry first awaits manuscript saving and a fresh source read.
  await expect(workspace(page).getByLabel("目标受众", { exact: true })).toBeVisible({ timeout: 15000 });
}
async function mark(page: Page, quote: string, replace?: number) {
  const box = workspace(page).getByLabel("用于标记的原文", { exact: true });
  await expect(box).toBeEnabled();
  await box.evaluate((element, quote) => {
    const textarea = element as HTMLTextAreaElement, normalized = quote.replace(/\r\n?/g, "\n"), start = textarea.value.indexOf(normalized);
    if (start < 0) throw new Error("Quote missing from real textarea");
    textarea.blur(); textarea.focus(); textarea.setSelectionRange(start, start + normalized.length);
    textarea.dispatchEvent(new MouseEvent("mouseup", { bubbles: true })); document.dispatchEvent(new Event("selectionchange"));
  }, quote);
  await box.press("Shift");
  const button = workspace(page).getByRole("button", { name: replace ? `用当前选段重新定位节拍${replace}` : "标记所选文字为关键节拍", exact: true });
  await expect(button).toBeEnabled({ timeout: 5000 }); await button.click();
}
async function saved(page: Page, scope: Scope) {
  const snap = await projectSnapshot(page, scope.projectId), note = snap.entities.find((e: { properties?: { tags?: string[] } }) => e.properties?.tags?.includes(tag));
  return { snap, note, design: note ? JSON.parse(note.content) : undefined };
}
async function save(page: Page) { await workspace(page).getByRole("button", { name: "保存创作意图", exact: true }).click(); await expect(workspace(page).locator(".emotion-notice")).toContainText("已保存并回读核对"); }

test("四项真实保存、刷新回读、局部审校和原稿改版；手机可达末尾", async ({ page }) => {
  const geometry: object[] = [];
  const runtime: string[] = []; page.on("request", request => { if (request.method() === "POST" && request.url().includes("/runtime/")) runtime.push(request.url()); });
  await enter(page); const scope = await createFixture(page); console.info("emotion fixture", scope.projectId); await open(page, scope); console.info("emotion actual manuscript loaded");
  await workspace(page).getByLabel("目标受众", { exact: true }).fill("正在学着理解父母的年轻人");
  await workspace(page).getByLabel("体验情境", { exact: true }).fill("夜晚独自阅读，先误解再醒悟");
  await workspace(page).getByLabel("主感受温柔一刀", { exact: true }).check();
  await workspace(page).getByLabel("结尾余韵", { exact: true }).fill("遗憾中保留继续生活的力量");
  const quote = first.slice(0, first.indexOf("😀") + 2); await mark(page, quote);
  await workspace(page).getByLabel("节拍1发生的事", { exact: true }).fill("母亲收起信，小雨误解了沉默");
  await workspace(page).getByLabel("节拍1人物选择", { exact: true }).fill("不追问");
  await workspace(page).getByLabel("节拍1代价或后果", { exact: true }).fill("误解继续累积");
  await workspace(page).getByLabel("节拍1观众感受或理解", { exact: true }).fill("以为母亲冷漠");
  await mark(page, "母亲说：「邮票背后有他的字。」");
  await workspace(page).getByLabel("节拍2发生的事", { exact: true }).fill("母亲指出邮票背面的字");
  await workspace(page).getByLabel("选择原文块", { exact: true }).selectOption("1");
  await mark(page, second); await workspace(page).getByLabel("节拍3发生的事", { exact: true }).fill("小雨读到祝福，带信回家");
  await workspace(page).getByRole("button", { name: "添加信息揭示", exact: true }).click();
  await workspace(page).getByLabel("揭示1事实", { exact: true }).fill("父亲一直在信里留下祝福");
  const beforeSaveBeats = await workspace(page).getByLabel("揭示1发生节拍", { exact: true }).locator("option").evaluateAll(options => options.map(o => (o as HTMLOptionElement).value));
  await workspace(page).getByLabel("揭示1发生节拍", { exact: true }).selectOption(beforeSaveBeats[1]);
  await workspace(page).getByLabel("揭示1铺垫节拍1", { exact: true }).check(); await workspace(page).getByLabel("揭示1回收节拍3", { exact: true }).check();
  await workspace(page).getByLabel("揭示1先前理解", { exact: true }).fill("父母彼此遗忘"); await workspace(page).getByLabel("揭示1随后理解", { exact: true }).fill("沉默仍有想念");
  await save(page); const actual = await saved(page, scope);
  expect(actual.design.beats).toHaveLength(3); expect(actual.design.reveals).toHaveLength(1); expect(actual.design.beats[0].anchor.quote).toBe(quote);
  expect(actual.design.beats[0].anchor.start).toBe(0); expect(actual.design.beats[0].anchor.end).toBe(Array.from(quote).length); expect(actual.design.source.kind).toBe("script");
  expect(actual.snap.scripts.find((s: { id: string }) => s.id === scope.scriptId).document.blocks.map((b: { text: string }) => b.text)).toEqual([first, second]);
  const identical = await command(page, scope, "emotion.design.save", { entityId: scope.entityId, recordId: actual.note.id, source: actual.design.source, intent: actual.design.intent, beats: actual.design.beats, reveals: actual.design.reveals, rebind: false }, [scope.entityId, actual.note.id], { [scope.entityId]: actual.snap.entities.find((e: { id: string }) => e.id === scope.entityId).revision, [scope.scriptId]: actual.design.source.revision, [actual.note.id]: actual.note.revision }, true);
  expect(identical.code).toBe("no_change"); expect(identical.httpStatus).toBeGreaterThanOrEqual(400); expect(identical.httpStatus).toBeLessThan(500);
  console.info("verified no_change HTTP", identical.httpStatus);
  await page.reload(); await open(page, scope); await expect(workspace(page).getByLabel("目标受众", { exact: true })).toHaveValue("正在学着理解父母的年轻人");
  await workspace(page).getByLabel("审校节拍2", { exact: true }).uncheck(); await workspace(page).getByLabel("审校节拍3", { exact: true }).uncheck();
  await workspace(page).getByRole("button", { name: "审校选中节拍", exact: true }).click(); await expect(workspace(page).locator(".emotion-notice")).toContainText("局部结构审校已保存");
  const reviewed = await saved(page, scope); expect(reviewed.design.review.beatIds).toEqual([reviewed.design.beats[0].id]); expect(reviewed.design.review.method).toBe("deterministic");
  await workspace(page).getByRole("heading", { name: "创作意图", exact: true }).scrollIntoViewIfNeeded();
  geometry.push(await page.locator(".emotion-workspace-dialog").evaluate(element => ({ innerWidth, innerHeight, scrollWidth: element.scrollWidth, clientWidth: element.clientWidth, bounds: element.getBoundingClientRect().toJSON() })));
  await page.screenshot({ path: test.info().outputPath("desktop.png"), animations: "disabled" });
  for (const width of [390, 320]) {
    await page.setViewportSize({ width, height: 740 });
    const footer = workspace(page).getByRole("button", { name: "保存创作意图", exact: true }); await footer.scrollIntoViewIfNeeded();
    expect(await page.evaluate(() => ({ width: innerWidth, overflow: document.documentElement.scrollWidth > innerWidth }))).toEqual({ width, overflow: false });
    const box = await footer.boundingBox(); expect(box!.x).toBeGreaterThanOrEqual(0); expect(box!.x + box!.width).toBeLessThanOrEqual(width);
    geometry.push({ width, button: box, dialog: await page.locator(".emotion-workspace-dialog").evaluate(element => ({ innerWidth, innerHeight, scrollWidth: element.scrollWidth, clientWidth: element.clientWidth, bounds: element.getBoundingClientRect().toJSON() })) });
    expect(await page.locator(".emotion-workspace-dialog").evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
    await page.screenshot({ path: test.info().outputPath(`phone-${width}-footer.png`), animations: "disabled" });
  }
  const script = reviewed.snap.scripts.find((s: { id: string }) => s.id === scope.scriptId); const blocks = structuredClone(script.document.blocks); blocks[0].text = "后来。" + blocks[0].text;
  await command(page, scope, "script.save", { id: scope.scriptId, blocks, scenes: script.document.scenes }, [scope.entityId], { [scope.scriptId]: script.revision, [scope.entityId]: reviewed.snap.entities.find((e: { id: string }) => e.id === scope.entityId).revision });
  await workspace(page).getByRole("button", { name: "重新读取", exact: true }).click(); await expect(workspace(page).getByText("原稿已更新，旧标记需要核对", { exact: true })).toBeVisible();
  await workspace(page).getByRole("button", { name: "连接当前原稿并保留旧标记", exact: true }).click(); await save(page);
  await workspace(page).getByRole("button", { name: "审校选中节拍", exact: true }).click(); await expect(workspace(page).locator(".emotion-notice")).toContainText("局部结构审校已保存");
  const stale = await saved(page, scope); expect(stale.design.review.findings.some((f: { code: string }) => f.code === "anchor_stale")).toBe(true); expect(stale.design.beats[0].anchor.quote).toBe(quote);
  console.info("changed manuscript stale review verified");
  const beforeClear = stale.snap.scripts.find((s: { id: string }) => s.id === scope.scriptId);
  await command(page, scope, "script.save", { id: scope.scriptId, blocks: [{ ...beforeClear.document.blocks[0], text: "" }], scenes: [] }, [scope.entityId], { [scope.scriptId]: beforeClear.revision, [scope.entityId]: stale.snap.entities.find((e: { id: string }) => e.id === scope.entityId).revision });
  await workspace(page).getByRole("button", { name: "重新读取", exact: true }).click();
  await workspace(page).getByRole("button", { name: "连接当前原稿并保留旧标记", exact: true }).click();
  await workspace(page).getByLabel("结尾余韵", { exact: true }).fill("正文暂时清空，继续保留设计记录"); await save(page);
  await workspace(page).getByRole("button", { name: "审校选中节拍", exact: true }).click(); await expect(workspace(page).locator(".emotion-notice")).toContainText("局部结构审校已保存");
  const empty = await saved(page, scope); expect(empty.design.review.findings.some((f: { code: string }) => f.code === "anchor_stale")).toBe(true);
  console.info("empty manuscript save and review verified");
  // Leave the reusable example readable after testing the empty-source case.
  const emptyScript = empty.snap.scripts.find((s: { id: string }) => s.id === scope.scriptId);
  await command(page, scope, "script.save", { id: scope.scriptId, blocks: [{ ...emptyScript.document.blocks[0], text: first }, { id: crypto.randomUUID(), kind: "raw", text: second }], scenes: [] }, [scope.entityId], { [scope.scriptId]: emptyScript.revision, [scope.entityId]: empty.snap.entities.find((e: { id: string }) => e.id === scope.entityId).revision });
  await workspace(page).getByRole("button", { name: "重新读取", exact: true }).click();
  await workspace(page).getByRole("button", { name: "连接当前原稿并保留旧标记", exact: true }).click();
  console.info("restored manuscript connected");
  await mark(page, quote, 1); await mark(page, "母亲说：「邮票背后有他的字。」", 2);
  await workspace(page).getByLabel("选择原文块", { exact: true }).selectOption("1"); await mark(page, second, 3);
  await workspace(page).getByLabel("结尾余韵", { exact: true }).fill("遗憾中保留继续生活的力量"); await save(page);
  await workspace(page).getByLabel("审校节拍2", { exact: true }).uncheck(); await workspace(page).getByLabel("审校节拍3", { exact: true }).uncheck();
  await workspace(page).getByRole("button", { name: "审校选中节拍", exact: true }).click(); await expect(workspace(page).locator(".emotion-notice")).toContainText("局部结构审校已保存");
  const final = await saved(page, scope);
  expect(runtime).toEqual([]);
  await writeFile(test.info().outputPath("verified-project.json"), JSON.stringify({ scope, url: `${new URL(page.url()).origin}/#editor/${scope.projectId}`, noteId: final.note.id, noteRevision: final.note.revision, source: final.design.source, reviewedBeatIds: final.design.review.beatIds, runtimePostCount: runtime.length, geometry }, null, 2));
});

test("没有原文的普通占位剧本可保存情绪意图，来源明确为空", async ({ page }) => {
  const runtime: string[] = []; page.on("request", request => { if (request.method() === "POST" && request.url().includes("/runtime/")) runtime.push(request.url()); });
  await enter(page);
  const scope = await page.evaluate(async () => {
    const session = await (await fetch("/api/v1/auth/session")).json();
    const response = await fetch("/api/v1/projects", { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": session.csrfToken, "Idempotency-Key": crypto.randomUUID() }, body: JSON.stringify({ name: `空稿意图验收 · ${Date.now()}`, kind: "narrative", description: "" }) });
    if (!response.ok) throw new Error(`create ${response.status}`);
    const project = await response.json(), snap = await (await fetch(`/api/v1/projects/${project.id}`)).json();
    const template = snap.entities.find((entity: { type: string }) => entity.type === "script");
    // Remove only this newly created fixture's empty template manuscript, so
    // the normal narrative canvas exercises its virtual manuscript entry.
    if (template) {
      const removed = await fetch(`/api/v1/projects/${project.id}/commands`, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": session.csrfToken }, body: JSON.stringify({ schemaVersion: 1, commandId: crypto.randomUUID(), correlationId: crypto.randomUUID(), type: "entity.delete", workspaceId: session.workspace.id, projectId: project.id, branchId: snap.project.branchId, actor: { kind: "user", id: session.user.id }, scope: { entityIds: [template.id] }, expectedRevisions: { [template.id]: template.revision }, payload: { id: template.id } }) });
      if (!removed.ok) throw new Error(`fixture remove ${removed.status} ${await removed.text()}`);
    }
    return { projectId: project.id, branchId: snap.project.branchId, entityId: "", scriptId: "" };
  });
  await open(page, scope); await workspace(page).getByLabel("目标受众", { exact: true }).fill("还没落笔的创作者");
  await workspace(page).getByLabel("主感受治愈", { exact: true }).check(); await save(page);
  const current = await saved(page, scope); expect(current.design.source).toBeNull(); expect(current.design.beats).toEqual([]); expect(current.design.reveals).toEqual([]);
  expect(current.snap.entities.some((e: { id: string }) => e.id === current.design.ownerEntityId)).toBe(true); expect(runtime).toEqual([]);
});

test("并发保存连续两次拒绝覆盖，未保存填写和服务端新版本都保留", async ({ page }) => {
  await enter(page); const scope = await createFixture(page); await open(page, scope);
  await workspace(page).getByLabel("目标受众", { exact: true }).fill("原保存受众"); await save(page);
  await workspace(page).getByLabel("目标受众", { exact: true }).fill("本地未保存受众");
  const current = await saved(page, scope), remote = { source: current.design.source, intent: { ...current.design.intent, audience: "另一位作者的新版" }, beats: current.design.beats, reveals: current.design.reveals };
  const script = current.snap.scripts.find((s: { id: string }) => s.id === scope.scriptId), entity = current.snap.entities.find((e: { id: string }) => e.id === scope.entityId);
  await command(page, scope, "emotion.design.save", { entityId: scope.entityId, recordId: current.note.id, ...remote, rebind: false }, [scope.entityId, current.note.id], { [scope.entityId]: entity.revision, [scope.scriptId]: script.revision, [current.note.id]: current.note.revision });
  for (let attempt = 0; attempt < 2; attempt++) {
    await workspace(page).getByRole("button", { name: "保存创作意图", exact: true }).click(); await expect(workspace(page).getByRole("alert")).toContainText("设计已由其他操作更新");
    await expect(workspace(page).getByLabel("目标受众", { exact: true })).toHaveValue("本地未保存受众");
    expect((await saved(page, scope)).design.intent.audience).toBe("另一位作者的新版");
  }
  await workspace(page).getByRole("button", { name: "返回剧本", exact: true }).click(); await expect(workspace(page).getByRole("button", { name: "继续编辑", exact: true })).toBeVisible();
  await page.keyboard.press("Escape"); await expect(workspace(page)).toBeVisible();
});

async function cancelReload(page: Page) {
  const dialog = page.waitForEvent("dialog", { timeout: 5000 });
  const navigation = page.reload({ timeout: 5000 }).catch(() => null);
  const confirmation = await dialog; expect(confirmation.type()).toBe("beforeunload"); await confirmation.dismiss(); await navigation;
}

test("未保存填写在hash后退和切工程后恢复，旧保存版本不前移，放弃与关闭保护完整", async ({ page }) => {
  await enter(page); const scope = await createFixture(page); await open(page, scope);
  // Opening a pristine new record does not itself create a dirty draft.
  const initialDialogs: string[] = [], initialHandler = async (dialog: import("@playwright/test").Dialog) => { initialDialogs.push(dialog.type()); await dialog.dismiss(); };
  page.on("dialog", initialHandler); await page.reload(); page.off("dialog", initialHandler); expect(initialDialogs).toEqual([]); await open(page, scope);
  await workspace(page).getByLabel("目标受众", { exact: true }).fill("保存基线A");
  await mark(page, "深夜，母亲又把旧信放回抽屉。"); await mark(page, "母亲说：「邮票背后有他的字。」"); await save(page);
  await workspace(page).getByLabel("审校节拍2", { exact: true }).uncheck();
  await workspace(page).getByLabel("目标受众", { exact: true }).fill("未保存的本地填写B");
  await workspace(page).getByLabel("主感受温柔一刀", { exact: true }).check(); await workspace(page).getByLabel("主感受治愈", { exact: true }).check();
  await workspace(page).getByLabel("自定义感受", { exact: true }).fill("尚未加入的犹豫");
  await workspace(page).getByRole("button", { name: "加入主感受", exact: true }).click();
  await expect(workspace(page).getByLabel("自定义感受", { exact: true })).toHaveValue("尚未加入的犹豫");
  await workspace(page).getByRole("button", { name: "保存创作意图", exact: true }).click(); await expect(workspace(page).getByRole("alert")).toContainText("请先加入自定义感受");
  await cancelReload(page); await expect(workspace(page).getByLabel("目标受众", { exact: true })).toHaveValue("未保存的本地填写B");
  await page.evaluate(() => { location.hash = "#projects"; }); await expect(workspace(page)).toHaveCount(0);
  // The page-level guard remains active while the editor is unmounted.
  await cancelReload(page); expect(new URL(page.url()).hash).toBe("#projects");
  await page.goBack(); await open(page, scope, true);
  await expect(workspace(page).getByLabel("目标受众", { exact: true })).toHaveValue("未保存的本地填写B");
  await expect(workspace(page).getByLabel("自定义感受", { exact: true })).toHaveValue("尚未加入的犹豫"); await expect(workspace(page).getByLabel("审校节拍2", { exact: true })).not.toBeChecked();
  const other = await createFixture(page); await open(page, other, true); await expect(workspace(page).getByLabel("目标受众", { exact: true })).toHaveValue("");
  await open(page, scope, true); await expect(workspace(page).getByLabel("目标受众", { exact: true })).toHaveValue("未保存的本地填写B");
  const sourceURL = new RegExp(`/api/v1/projects/${scope.projectId}(?:\\?|$)`);
  await page.route(sourceURL, async route => route.request().method() === "GET" ? route.fulfill({ status: 503, json: { code: "unavailable", message: "isolated read failure" } }) : route.fallback());
  await workspace(page).getByRole("button", { name: "重新读取", exact: true }).click(); await workspace(page).getByRole("button", { name: "放弃填写并重新读取", exact: true }).click();
  await expect(workspace(page)).toHaveAttribute("aria-busy", "false"); await expect(workspace(page).getByLabel("目标受众", { exact: true })).toHaveValue("未保存的本地填写B"); await expect(workspace(page).getByLabel("自定义感受", { exact: true })).toHaveValue("尚未加入的犹豫");
  await page.unroute(sourceURL);
  await page.evaluate(() => { location.hash = "#projects"; }); await expect(workspace(page)).toHaveCount(0);
  const current = await saved(page, scope), script = current.snap.scripts.find((s: { id: string }) => s.id === scope.scriptId), entity = current.snap.entities.find((e: { id: string }) => e.id === scope.entityId);
  await command(page, scope, "emotion.design.save", { entityId: scope.entityId, recordId: current.note.id, source: current.design.source, intent: { ...current.design.intent, audience: "服务端另存的新版C" }, beats: current.design.beats, reveals: current.design.reveals, rebind: false }, [scope.entityId, current.note.id], { [scope.entityId]: entity.revision, [scope.scriptId]: script.revision, [current.note.id]: current.note.revision });
  await open(page, scope, true); await expect(workspace(page).getByRole("alert")).toContainText("服务端设计已有新版");
  await workspace(page).getByLabel("自定义感受", { exact: true }).fill("");
  for (let attempt = 0; attempt < 2; attempt++) {
    await workspace(page).getByRole("button", { name: "保存创作意图", exact: true }).click(); await expect(workspace(page).getByRole("alert")).toContainText("设计已由其他操作更新");
    await expect(workspace(page).getByLabel("目标受众", { exact: true })).toHaveValue("未保存的本地填写B"); expect((await saved(page, scope)).design.intent.audience).toBe("服务端另存的新版C");
  }
  await workspace(page).getByRole("button", { name: "返回剧本", exact: true }).click(); await workspace(page).getByRole("button", { name: "放弃填写并返回", exact: true }).click();
  await page.evaluate(() => { location.hash = "#projects"; }); await open(page, scope, true);
  await expect(workspace(page).getByLabel("目标受众", { exact: true })).toHaveValue("服务端另存的新版C"); await expect(workspace(page).getByLabel("自定义感受", { exact: true })).toHaveValue("");
  await workspace(page).getByLabel("目标受众", { exact: true }).fill("临时可撤回D"); await page.evaluate(() => { location.hash = "#projects"; }); await open(page, scope, true);
  await expect(workspace(page).getByLabel("目标受众", { exact: true })).toHaveValue("临时可撤回D"); await workspace(page).getByLabel("目标受众", { exact: true }).fill("服务端另存的新版C");
  await page.evaluate(() => { location.hash = "#projects"; }); await open(page, scope, true); await expect(workspace(page).getByLabel("目标受众", { exact: true })).toHaveValue("服务端另存的新版C");
  page.on("dialog", initialHandler); await page.reload(); page.off("dialog", initialHandler); expect(initialDialogs).toEqual([]);
});
