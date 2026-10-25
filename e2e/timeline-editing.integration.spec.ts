import { createHash, randomUUID } from "node:crypto";
import { execFileSync } from "node:child_process";
import { readFile, writeFile } from "node:fs/promises";
import { crc32, inflateRawSync } from "node:zlib";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";

// Original creator UI and original authenticated HTTP. The fixture substitutes
// only the media supplier; generation uses Activities/Sink and export real
// Temporal production workers. No mocked success, SQL-seeded clips or output.
const ACCOUNT = { name: process.env.ORAFO_TIMELINE_EDITING_E2E_ACCOUNT ?? "时间线隔离验收", password: "timeline-editing-isolated-password" };
const sha = (body: Buffer) => createHash("sha256").update(body).digest("hex");
const timeline = (page: Page) => page.getByRole("region", { name: "时间线", exact: true });
const production = (page: Page) => page.getByRole("dialog", { name: "短剧制作", exact: true });
const exporting = (page: Page) => page.getByRole("dialog", { name: "成片导出", exact: true });
const node = (page: Page, id: string) => page.locator(`article.free-node[data-node="${id}"]`);
type NativeProject = { id: string; branchId: string };

async function get(api: APIRequestContext, path: string) {
  const response = await api.get(`/api/v1${path}`);
  expect(response.ok(), `GET ${path}: ${response.status()} ${await response.text()}`).toBe(true);
  return response.json();
}
const snapshot = (api: APIRequestContext, project: NativeProject) => get(api, `/projects/${project.id}?branchId=${project.branchId}`);
const runs = async (api: APIRequestContext, project: NativeProject) => (await get(api, `/runtime/runs?projectId=${project.id}&branchId=${project.branchId}`)).runs;
const plainClips = (value: any) => [...value.clips].sort((a: any, b: any) => a.id.localeCompare(b.id));
async function attach(name: string, body: unknown) { await test.info().attach(name, { body: JSON.stringify(body, null, 2), contentType: "application/json" }); }

test.beforeEach(({ page }, info) => {
  test.skip(info.project.use.baseURL !== "http://127.0.0.1:5280", "Dedicated Timeline fixture/config required; never use the shared development server.");
  page.on("response", async response => {
    if (!response.url().includes("/api/v1/") || response.status() < 400 || response.url().endsWith("/auth/session")) return;
    const text = await response.text().catch(() => "");
    console.log(`[timeline HTTP ${response.status()}] ${response.request().method()} ${new URL(response.url()).pathname} ${text.slice(0, 220)}`);
  });
});

function decodedPixel(path: string, seconds: string) {
  return [...execFileSync(process.env.ORAFO_E2E_FFMPEG ?? "ffmpeg", ["-nostdin", "-v", "error", "-ss", seconds, "-i", path, "-frames:v", "1", "-vf", "crop=2:2:iw/2:ih/2,scale=1:1", "-pix_fmt", "rgb24", "-f", "rawvideo", "pipe:1"], { windowsHide: true })];
}

async function signIn(page: Page) {
  await page.goto("/");
  await page.waitForSelector(".auth-card, .dashboard, article.free-node");
  const auth = page.locator(".auth-card");
  if (await auth.count()) {
    const creating = (await auth.locator("h1").textContent()) === "创建工作室账号";
    const freshAccount = process.env.ORAFO_TIMELINE_EDITING_E2E_REGISTER === "1";
    if (freshAccount && !creating && (await auth.locator("h1").textContent()) !== "注册新账号") {
      await auth.getByRole("button", { name: "注册新账号", exact: true }).click();
    }
    const registering = (await auth.locator("h1").textContent()) === "注册新账号";
    // Every explicitly fresh case has its own ordinary trial workspace. Never
    // refill an old ledger or retry the failed Run after a prior round's spend.
    const name = freshAccount ? `${ACCOUNT.name}-${sha(Buffer.from(test.info().title)).slice(0, 6)}` : ACCOUNT.name;
    if (registering) await auth.getByLabel("邀请码（选填）", { exact: true }).fill("");
    await auth.getByLabel("账户名", { exact: true }).fill(name);
    await auth.getByLabel("密码", { exact: true }).fill(ACCOUNT.password);
    if (creating || registering) await auth.getByLabel("再输一次密码", { exact: true }).fill(ACCOUNT.password);
    await auth.getByRole("button", { name: creating ? "创建并进入" : registering ? "创建账号" : "登录", exact: true }).click();
    await attach("ordinary-test-account.json", { name, entry: creating ? "setup" : registering ? "register-empty-invitation" : "login" });
  }
  await expect(page.locator(".dashboard, article.free-node").first()).toBeVisible();
  await page.waitForLoadState("networkidle");
}

async function newImageProject(page: Page, api: APIRequestContext, title: string) {
  await page.getByRole("button", { name: "新建创作", exact: true }).first().click();
  const dialog = page.getByRole("dialog", { name: "新建", exact: true });
  await dialog.getByRole("tab", { name: "图片", exact: true }).click();
  await dialog.getByLabel("项目名称", { exact: true }).fill(title);
  await dialog.getByRole("button", { name: "进入创作工作台", exact: true }).click();
  await expect(page).toHaveURL(/#editor\/[a-f0-9-]{36}$/);
  const saved = await get(api, `/projects/${new URL(page.url()).hash.slice("#editor/".length)}`);
  expect(saved.project.kind).toBe("visual");
  expect(await runs(api, saved.project)).toEqual([]);
  await page.getByRole("tab", { name: "工作流", exact: true }).click();
  const picture = saved.entities.find((row: any) => row.type === "design");
  expect(picture).toBeTruthy();
  return { project: saved.project as NativeProject, picture: picture.id as string };
}

async function selectNode(page: Page, id: string) {
  await node(page, id).scrollIntoViewIfNeeded();
  await node(page, id).locator(".free-frame").click({ position: { x: 12, y: 12 } });
  await expect(node(page, id)).toHaveAttribute("aria-selected", "true");
}
async function describe(page: Page, id: string, text: string) {
  await selectNode(page, id);
  // The node's floating media composer is already present on selection. The
  // context-menu Prompt opens the separate legacy description editor.
  await page.getByRole("textbox", { name: "当前节点描述", exact: true }).fill(text);
}
async function model(page: Page, name: RegExp) {
  const composer = page.locator("section.node-prompt");
  await composer.getByRole("button", { name: /^选择模型/ }).click();
  await page.getByRole("listbox", { name: "模型", exact: true }).getByRole("option", { name }).click();
  if (name.source.startsWith("^image-01")) {
    await composer.getByRole("button", { name: /^画面设置/ }).click();
    await page.getByRole("group", { name: "生成数量", exact: true }).getByRole("button", { name: "1张", exact: true }).click();
    await page.keyboard.press("Escape");
  }
}
async function waitCandidate(api: APIRequestContext, project: NativeProject, entityId: string, modality: "image" | "video", previous: string[]) {
  let saved: any;
  await expect.poll(async () => {
    saved = await snapshot(api, project);
    const assetIds = new Set(saved.assets.filter((row: any) => row.mimeType.startsWith(`${modality}/`)).map((row: any) => row.id));
    const candidate = saved.takes.find((row: any) => row.entityId === entityId && assetIds.has(row.assetId) && !previous.includes(row.id));
    const originalRuns = await runs(api, project);
    const failed = originalRuns.find((run: any) => run.scope.objectIds?.includes(entityId) && ["failed", "interrupted"].includes(run.state));
    expect(failed, failed?.reason).toBeFalsy();
    const original = candidate && originalRuns.find((run: any) => run.id === candidate.provenance?.runId);
    return original?.state === "succeeded" ? candidate.id : "";
  }, { timeout: 120_000 }).not.toBe("");
  const assetIds = new Set(saved.assets.filter((row: any) => row.mimeType.startsWith(`${modality}/`)).map((row: any) => row.id));
  const candidate = saved.takes.find((row: any) => row.entityId === entityId && assetIds.has(row.assetId) && !previous.includes(row.id));
  expect(candidate.selected).toBe(false); expect(candidate.status).not.toBe("accepted");
  const asset = saved.assets.find((row: any) => row.id === candidate.assetId);
  const file = await api.get(`/api/v1/assets/${asset.id}/file`); expect(file.ok()).toBe(true);
  const bytes = await file.body(); expect(sha(bytes)).toBe(asset.sha256);
  expect(candidate.provenance.runId).toMatch(/^[a-f0-9-]{36}$/);
  await attach(`actual-${modality}-candidate-${candidate.id}.json`, { candidate, asset, actualSha256: sha(bytes), byteLength: bytes.length, automaticAdoption: false });
  return { candidate, asset };
}
async function generateImage(page: Page, api: APIRequestContext, project: NativeProject, entityId: string, previous: string[]) {
  const composer = page.locator("section.node-prompt[data-studio='image']");
  await expect(composer).toBeVisible();
  await expect(composer.getByRole("button", { name: /^发送，本次 / })).toBeEnabled();
  await composer.getByRole("button", { name: /^发送，本次 / }).click();
  const result = await waitCandidate(api, project, entityId, "image", previous);
  // A committed Take can appear before the next UI poll settles the original
  // request journal. Wait for that original state; never re-click a retained Run.
  await expect(node(page, entityId).locator(".node-name-status")).toContainText("候选");
  return result;
}
async function firstFrameVideo(page: Page, api: APIRequestContext, project: NativeProject) {
  const before = await snapshot(api, project);
  await page.getByRole("button", { name: "添加节点", exact: true }).click();
  await page.getByRole("menu", { name: "添加节点", exact: true }).getByRole("menuitem", { name: "视频", exact: true }).click();
  await expect(page.locator("article.free-node[aria-selected=true]")).toHaveCount(1);
  const id = await page.locator("article.free-node[aria-selected=true]").getAttribute("data-node"); expect(id).toBeTruthy();
  await describe(page, id!, "合成青绿色画面，镜头固定四秒；仅隔离技术验收");
  await model(page, /^Minimax[ -]H3(?![ -]Max)/i);
  await page.locator("section.node-prompt").getByRole("button", { name: /^视频设置/ }).click();
  await page.getByRole("group", { name: "镜头时长", exact: true }).getByRole("button", { name: "4秒", exact: true }).click();
  await page.keyboard.press("Escape");
  await page.locator("section.node-prompt").getByRole("button", { name: "发送节点描述", exact: true }).click();
  await expect(production(page)).toBeVisible();
  // The first-frame and video stages retain their separate explicit price,
  // candidate and adoption controls. Changing stage clears the batch selection.
  await production(page).getByRole("navigation", { name: "制作阶段", exact: true }).getByRole("button", { name: /^逐镜首帧 / }).click();
  await production(page).getByRole("combobox", { name: "图片模型", exact: true }).selectOption("image.generate");
  await production(page).getByRole("button", { name: "生成缺少的逐镜首帧", exact: true }).click();
  const frameConfirm = production(page).getByRole("region", { name: "确认制作数量", exact: true });
  await expect(frameConfirm).toContainText("本批制作1张图片");
  await expect(frameConfirm.getByRole("button", { name: "确认本批制作", exact: true })).toBeEnabled();
  await frameConfirm.getByRole("button", { name: "确认本批制作", exact: true }).click();
  const frame = await waitCandidate(api, project, id!, "image", before.takes.map((row: any) => row.id));
  await production(page).locator(`[data-film-take="${frame.candidate.id}"]`).getByRole("radio").check();
  await production(page).getByRole("button", { name: "采用所选候选", exact: true }).click();
  await expect.poll(async () => (await snapshot(api, project)).takes.find((row: any) => row.id === frame.candidate.id)?.selected).toBe(true);
  await production(page).getByRole("navigation", { name: "制作阶段", exact: true }).getByRole("button", { name: /^视频片段 / }).click();
  await production(page).getByRole("button", { name: "生成缺少的视频片段", exact: true }).click();
  const confirm = production(page).getByRole("region", { name: "确认制作数量", exact: true });
  await expect(confirm.locator(`img[src$="/${frame.asset.id}/file"]`)).toHaveCount(1);
  await expect(confirm).toContainText("本批制作1段视频");
  await expect(confirm.getByRole("button", { name: "确认本批制作", exact: true })).toBeEnabled();
  await confirm.getByRole("button", { name: "确认本批制作", exact: true }).click();
  const video = await waitCandidate(api, project, id!, "video", []);
  const retained = await snapshot(api, project);
  const originalVideoRun = (await runs(api, project)).find((row: any) => row.id === video.candidate.provenance.runId);
  expect(originalVideoRun.video.model).toBe("MiniMax-H3");
  expect(originalVideoRun.referenceInputs).toHaveLength(1);
  expect(originalVideoRun.referenceInputs[0]).toMatchObject({ role: "firstFrame", versionPolicy: "fixed", sourceEntityId: id, takeId: frame.candidate.id, assetId: frame.asset.id, sha256: frame.asset.sha256 });
  expect(retained.takes.find((row: any) => row.id === frame.candidate.id).selected).toBe(true);
  expect(retained.referenceBindings.some((row: any) => row.spec.role === "firstFrame" && row.spec.takeId === frame.candidate.id && row.spec.status === "confirmed")).toBe(true);
  await production(page).getByRole("button", { name: "进入时间线与导出", exact: true }).click();
  await expect(timeline(page)).toBeVisible();
  return { ...video, frame, entityId: id! };
}
async function openTimeline(page: Page) {
  await page.getByRole("button", { name: "剪辑时间线", exact: true }).click();
  await expect(timeline(page)).toBeVisible();
  await expect(timeline(page)).toHaveAttribute("aria-busy", "false");
}
async function place(page: Page, takeId: string, duration: number, start: number, operation: "insert" | "overwrite" = "insert") {
  const clip = timeline(page), details = clip.locator("details.film-material-picker");
  if ((await details.getAttribute("open")) === null) await details.locator("summary").click();
  await clip.getByRole("combobox", { name: "组接素材", exact: true }).selectOption(takeId);
  await clip.getByLabel("素材源入点", { exact: true }).fill("0");
  await clip.getByLabel("素材源出点", { exact: true }).fill(String(duration));
  await clip.getByLabel("素材时间线开始", { exact: true }).fill(String(start));
  await clip.getByRole("button", { name: operation === "overwrite" ? "预览覆盖" : "预览插入", exact: true }).click();
  await clip.getByRole("button", { name: "确认修改", exact: true }).click();
  await expect(clip.getByRole("button", { name: "确认修改", exact: true })).toHaveCount(0);
  await expect(clip).toHaveAttribute("aria-busy", "false");
}
async function screenshot(page: Page, name: string) {
  await page.screenshot({ path: test.info().outputPath(`${name}-1440.png`), fullPage: false, animations: "disabled" });
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(timeline(page)).toBeVisible();
  await page.screenshot({ path: test.info().outputPath(`${name}-390.png`), fullPage: false, animations: "disabled" });
  await page.setViewportSize({ width: 1440, height: 950 });
}
function unzip(bytes: Buffer): Map<string, Buffer> {
  const end = bytes.lastIndexOf(Buffer.from([0x50, 0x4b, 0x05, 0x06])); expect(end).toBeGreaterThanOrEqual(0);
  const count = bytes.readUInt16LE(end + 10); expect(count).toBeGreaterThan(0); expect(count).toBeLessThan(1000);
  const entries = new Map<string, Buffer>(); let offset = bytes.readUInt32LE(end + 16), total = 0;
  for (let i = 0; i < count; i++) {
    expect(bytes.readUInt32LE(offset)).toBe(0x02014b50);
    const method = bytes.readUInt16LE(offset + 10), checksum = bytes.readUInt32LE(offset + 16), packedSize = bytes.readUInt32LE(offset + 20), size = bytes.readUInt32LE(offset + 24);
    const length = bytes.readUInt16LE(offset + 28), extra = bytes.readUInt16LE(offset + 30), comment = bytes.readUInt16LE(offset + 32), local = bytes.readUInt32LE(offset + 42);
    const name = bytes.toString("utf8", offset + 46, offset + 46 + length);
    expect(name).not.toMatch(/(^\/|\\|(?:^|\/)\.\.(?:\/|$))/); expect(entries.has(name)).toBe(false);
    total += size; expect(total).toBeLessThan(128_000_000); expect(bytes.readUInt32LE(local)).toBe(0x04034b50);
    const start = local + 30 + bytes.readUInt16LE(local + 26) + bytes.readUInt16LE(local + 28);
    expect(start + packedSize).toBeLessThanOrEqual(bytes.length); expect([0, 8]).toContain(method);
    const packed = bytes.subarray(start, start + packedSize), raw = method === 0 ? Buffer.from(packed) : inflateRawSync(packed, { maxOutputLength: Math.max(1, size) });
    expect(raw.length).toBe(size); expect(crc32(raw)).toBe(checksum); entries.set(name, raw); offset += 46 + length + extra + comment;
  }
  return entries;
}
async function importedArchive(page: Page, api: APIRequestContext, project: NativeProject, original: any) {
  const exported = await api.get(`/api/v1/projects/${project.id}/export?format=zip&branchId=${project.branchId}`);
  expect(exported.ok(), await exported.text().catch(() => "ZIP")).toBe(true);
  const zip = await exported.body(), entries = unzip(zip), manifest = JSON.parse(entries.get("manifest.json")!.toString("utf8")), archived = JSON.parse(entries.get("project.orafo.json")!.toString("utf8"));
  expect(archived.project.id).toBe(project.id); expect(plainClips(archived)).toEqual(plainClips(original));
  for (const row of manifest.assets) expect(sha(entries.get(row.path)!)).toBe(row.sha256);
  await test.info().attach("actual-original-timeline.orafo.zip", { body: zip, contentType: "application/zip" });
  await page.goto("/#projects");
  await page.getByRole("button", { name: "导入完整工程", exact: true }).click();
  const importer = page.getByRole("dialog", { name: "导入完整工程", exact: true });
  await importer.getByLabel("选择完整工程 ZIP", { exact: true }).setInputFiles({ name: "timeline.orafo.zip", mimeType: "application/zip", buffer: zip });
  await importer.getByLabel("工程名称", { exact: true }).fill(`原剪辑回开-${randomUUID().slice(0, 6)}`);
  await importer.getByRole("button", { name: "确认导入", exact: true }).click();
  await expect(importer).toContainText("工程已导入");
  await importer.getByRole("button", { name: "打开工程", exact: true }).click();
  await expect(importer).toHaveCount(0);
  const reopenedId = new URL(page.url()).hash.slice("#editor/".length); expect(reopenedId).not.toBe(project.id);
  const reopened = await get(api, `/projects/${reopenedId}`);
  expect(reopened.clips).toHaveLength(original.clips.length); expect(await runs(api, reopened.project)).toEqual([]);
  const sourceIdentity = (s: any, clip: any) => {
    const take = s.takes.find((row: any) => row.id === clip.takeId), asset = s.assets.find((row: any) => row.id === take.assetId);
    return { sha256: asset.sha256, startTick: clip.startTick, sourceInTick: clip.sourceInTick, durationTick: clip.durationTick, timebase: clip.timebase, kind: clip.kind, volume: clip.volume };
  };
  const sort = (a: any, b: any) => a.startTick - b.startTick || a.sha256.localeCompare(b.sha256);
  expect(reopened.clips.map((clip: any) => sourceIdentity(reopened, clip)).sort(sort)).toEqual(original.clips.map((clip: any) => sourceIdentity(original, clip)).sort(sort));
  await openTimeline(page);
  await expect(timeline(page).locator("[data-timeline-usage]")).toHaveCount(original.clips.length);
  expect(plainClips(await snapshot(api, project))).toEqual(plainClips(original));
  await attach("ordinary-ZIP-reopen.json", { originalProjectId: project.id, reopenedProjectId: reopened.project.id, zipSha256: sha(zip), entries: [...entries.keys()], sourceClips: original.clips, reopenedClips: reopened.clips, copiedRuntimeRuns: 0 });
}

test("原图与原视频候选进入同一时间线，精剪仅改U1，真实1080p成片与ZIP回开", async ({ page, context }) => {
  await signIn(page);
  const { project, picture } = await newImageProject(page, context.request, `真实时间线-${randomUUID().slice(0, 6)}`);
  await describe(page, picture, "合成色彩图；复用同一原件制作两个候选，不自动采用");
  await model(page, /^image-01(?!-)/);
  const imageA = await generateImage(page, context.request, project, picture, []);
  const imageB = await generateImage(page, context.request, project, picture, [imageA.candidate.id]);
  let saved = await snapshot(context.request, project);
  expect(saved.takes.filter((row: any) => row.entityId === picture).every((row: any) => row.selected === false)).toBe(true);
  const video = await firstFrameVideo(page, context.request, project);
  // Empty timeline opening reads original state; it does not assemble usages.
  expect((await snapshot(context.request, project)).clips).toEqual([]);
  await place(page, imageA.candidate.id, 3, 0);
  await place(page, video.candidate.id, 1, 3);
  saved = await snapshot(context.request, project);
  const u1 = saved.clips.find((row: any) => row.takeId === imageA.candidate.id), u2 = saved.clips.find((row: any) => row.takeId === video.candidate.id);
  expect(u1).toBeTruthy(); expect(u2).toBeTruthy();
  expect(saved.takes.find((row: any) => row.id === video.candidate.id).selected).toBe(false);
  await timeline(page).locator(`[data-timeline-usage="${u1.id}"]`).click();
  await timeline(page).getByLabel("结束", { exact: true }).fill("2");
  await timeline(page).getByRole("button", { name: "裁剪", exact: true }).click();
  await expect.poll(async () => (await snapshot(context.request, project)).clips.find((row: any) => row.id === u1.id)?.durationTick).toBe(2000);
  expect((await snapshot(context.request, project)).clips.find((row: any) => row.id === u2.id)).toEqual(u2);
  await timeline(page).getByLabel("播放头秒数", { exact: true }).fill("1");
  await timeline(page).getByRole("button", { name: "拆分", exact: true }).click();
  await expect.poll(async () => (await snapshot(context.request, project)).clips.length).toBe(3);
  const beforeReplace = await snapshot(context.request, project);
  const left = beforeReplace.clips.find((row: any) => row.id === u1.id);
  expect(left.durationTick).toBe(1000);
  await timeline(page).locator(`[data-timeline-usage="${left.id}"]`).click();
  await timeline(page).locator(`[data-replacement-take="${imageB.candidate.id}"]`).getByRole("button", { name: "换成这条候选", exact: true }).click();
  await expect.poll(async () => (await snapshot(context.request, project)).clips.find((row: any) => row.id === left.id)?.takeId).toBe(imageB.candidate.id);
  const edited = await snapshot(context.request, project), currentLeft = edited.clips.find((row: any) => row.id === left.id);
  expect(edited.clips.filter((row: any) => row.id !== left.id).sort((a: any, b: any) => a.id.localeCompare(b.id))).toEqual(beforeReplace.clips.filter((row: any) => row.id !== left.id).sort((a: any, b: any) => a.id.localeCompare(b.id)));
  for (const key of ["trackId", "entityId", "startTick", "durationTick", "volume"]) expect(currentLeft[key]).toEqual(left[key]);
  expect(edited.takes.find((row: any) => row.id === imageB.candidate.id).selected).toBe(false);
  await attach("only-U1-difference.json", { u1Before: left, u1After: currentLeft, u2Before: u2, u2After: edited.clips.find((row: any) => row.id === u2.id), allBefore: beforeReplace.clips, allAfter: edited.clips, candidateSelected: false });
  // Trim intentionally leaves 2–3s empty while U2 stays at its original 3s.
  // Final render requires continuous pictures. A separate explicit overwrite
  // fills this empty range without ripple-moving U2, generating or adopting.
  await place(page, imageA.candidate.id, 1, 2, "overwrite");
  const finalTimeline = await snapshot(context.request, project);
  expect(finalTimeline.clips).toHaveLength(4);
  expect(plainClips({ clips: finalTimeline.clips.filter((row: any) => edited.clips.some((prior: any) => prior.id === row.id)) })).toEqual(plainClips(edited));
  const filler = finalTimeline.clips.find((row: any) => !edited.clips.some((prior: any) => prior.id === row.id));
  expect(filler).toMatchObject({ takeId: imageA.candidate.id, startTick: 2000, durationTick: 1000 });
  expect(finalTimeline.takes.find((row: any) => row.id === imageA.candidate.id).selected).toBe(false);
  await attach("explicit-existing-take-gap-fill.json", { filler, u2Before: u2, u2After: finalTimeline.clips.find((row: any) => row.id === u2.id), newSupplierRuns: 0, nodeAdoption: false });
  await screenshot(page, "actual-edited-timeline");
  await page.reload(); await openTimeline(page);
  expect(plainClips(await snapshot(context.request, project))).toEqual(plainClips(finalTimeline));
  const exportButton = timeline(page).getByRole("button", { name: "导出", exact: true });
  await exportButton.scrollIntoViewIfNeeded();
  expect(await exportButton.evaluate(element => { const box = element.getBoundingClientRect(), hit = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2); return !!hit && (hit === element || element.contains(hit)); })).toBe(true);
  await page.screenshot({ path: test.info().outputPath("reloaded-export-controls-1440.png"), animations: "disabled" });
  await exportButton.click();
  await exporting(page).getByRole("button", { name: "开始导出MP4", exact: true }).click();
  await expect(exporting(page)).toContainText("成片已完成，文件已核验", { timeout: 120_000 });
  const download = page.waitForEvent("download");
  await exporting(page).getByRole("button", { name: "下载MP4", exact: true }).click();
  const movie = await readFile((await (await download).path())!);
  const journal = await page.evaluate(() => Object.entries(localStorage).find(([key]) => key.startsWith("orafo:film-export:v1:"))?.[1]);
  expect(journal).toBeTruthy(); const prepared = JSON.parse(journal!);
  const receipt = await get(context.request, `/projects/${project.id}/render/${prepared.request.id}`);
  expect(prepared.request).toMatchObject({ width: 1920, height: 1080, mode: "final" });
  expect(receipt.report.output.sha256).toBe(sha(movie)); expect(receipt.report.output.size).toBe(movie.length);
  const path = test.info().outputPath("actual-default-1080p.mp4"); await writeFile(path, movie);
  const probe = JSON.parse(execFileSync(process.env.ORAFO_E2E_FFPROBE ?? "ffprobe", ["-v", "error", "-show_streams", "-show_format", "-of", "json", path], { windowsHide: true }).toString());
  expect(probe.streams.find((row: any) => row.codec_type === "video")).toMatchObject({ codec_name: "h264", width: 1920, height: 1080 });
  expect(probe.streams.find((row: any) => row.codec_type === "audio").codec_name).toBe("aac");
  expect(Math.abs(Number(probe.format.duration) - 4)).toBeLessThanOrEqual(0.04);
  execFileSync(process.env.ORAFO_E2E_FFMPEG ?? "ffmpeg", ["-nostdin", "-v", "error", "-i", path, "-f", "null", "-"], { windowsHide: true });
  const sourcePixels = await page.evaluate(async ids => {
    const out: number[][] = [];
    for (const id of ids) {
      const image = await createImageBitmap(await (await fetch(`/api/v1/assets/${id}/file`)).blob());
      const canvas = document.createElement("canvas"); canvas.width = image.width; canvas.height = image.height;
      const context = canvas.getContext("2d")!; context.drawImage(image, 0, 0);
      out.push([...context.getImageData(Math.floor(image.width / 2), Math.floor(image.height / 2), 1, 1).data].slice(0, 3)); image.close();
    }
    return out;
  }, [imageB.asset.id, imageA.asset.id]);
  const finalPixels = [decodedPixel(path, "0.5"), decodedPixel(path, "1.5"), decodedPixel(path, "3.5")];
  const sourceVideo = await context.request.get(`/api/v1/assets/${video.asset.id}/file`); expect(sourceVideo.ok()).toBe(true);
  const sourceVideoPath = test.info().outputPath("actual-original-video.mp4"); await writeFile(sourceVideoPath, await sourceVideo.body());
  sourcePixels.push(decodedPixel(sourceVideoPath, "0.5"));
  for (let frame = 0; frame < 3; frame++) for (let channel = 0; channel < 3; channel++) expect(Math.abs(finalPixels[frame][channel] - sourcePixels[frame][channel])).toBeLessThanOrEqual(8);
  expect(sourcePixels[0]).not.toEqual(sourcePixels[1]);
  await attach("actual-final-MP4.json", { receipt, probe, sha256: sha(movie), request: prepared.request, decodedFinalPixelsAtSeconds: { "0.5": finalPixels[0], "1.5": finalPixels[1], "3.5": finalPixels[2] }, actualSourcePixels: sourcePixels, completeDecodePassed: true });
  const subtitleDownload = page.waitForEvent("download");
  await exporting(page).getByRole("button", { name: "下载本版字幕SRT", exact: true }).click();
  const subtitles = await readFile((await (await subtitleDownload).path())!);
  expect(subtitles.toString("utf8")).toBe(""); expect(prepared.plan.captions).toEqual([]);
  await test.info().attach("fixed-zero-cue-subtitles.srt", { body: subtitles, contentType: "application/x-subrip" });
  const after = await snapshot(context.request, project);
  expect(plainClips(after)).toEqual(plainClips(finalTimeline));
  expect(after.takes.find((row: any) => row.id === video.candidate.id).selected).toBe(false);
  const originalRuns = await runs(context.request, project); expect(originalRuns).toHaveLength(4);
  expect(originalRuns.filter((row: any) => row.modality === "video")).toHaveLength(1);
  await exporting(page).getByRole("button", { name: "Close", exact: true }).click();
  await importedArchive(page, context.request, project, after);
  expect((await runs(context.request, project)).map((row: any) => row.id).sort()).toEqual(originalRuns.map((row: any) => row.id).sort());
});

test("剪辑成功响应丢失，刷新后只GET原command回执且不重派或增加供应商费用", async ({ page, context }) => {
  await signIn(page);
  const { project, picture } = await newImageProject(page, context.request, `原ID恢复-${randomUUID().slice(0, 6)}`);
  await describe(page, picture, "原剪辑身份恢复专用合成图"); await model(page, /^image-01(?!-)/);
  const original = await generateImage(page, context.request, project, picture, []);
  await openTimeline(page); await place(page, original.candidate.id, 3, 0);
  let saved = await snapshot(context.request, project), usage = saved.clips[0];
  await timeline(page).locator(`[data-timeline-usage="${usage.id}"]`).click();
  const beforeBilling = await get(context.request, "/billing"), beforeRuns = await runs(context.request, project);
  const posts: string[] = [], reads: string[] = []; let lost: any;
  await page.route(/\/api\/v1\/projects\/[^/]+\/commands$/, async route => {
    if (route.request().method() !== "POST") return route.continue();
    const body = route.request().postDataJSON();
    if (body.type !== "timeline.edit") return route.continue();
    posts.push(body.commandId);
    if (lost) return route.continue();
    const response = await route.fetch(); expect(response.ok(), await response.text()).toBe(true);
    lost = { request: body, result: await response.json() };
    await route.abort("connectionfailed");
  });
  page.on("request", request => { if (request.method() === "GET" && /\/commands\/[^/]+\/receipt/.test(request.url())) reads.push(request.url()); });
  await timeline(page).getByLabel("结束", { exact: true }).fill("2");
  await timeline(page).getByRole("button", { name: "裁剪", exact: true }).click();
  await expect.poll(() => lost?.request?.commandId ?? "").not.toBe("");
  await expect.poll(async () => (await snapshot(context.request, project)).clips[0]?.durationTick).toBe(2000);
  expect(posts).toEqual([lost.request.commandId]);
  await page.reload(); await openTimeline(page);
  // Native details has no implicit region role: use its actual accessible
  // label without inventing a second recovery control.
  const history = timeline(page).locator("details[aria-label='剪辑原操作与恢复']");
  if ((await history.getAttribute("open")) === null) await history.locator("summary").click();
  const row = history.locator(`[data-timeline-command="${lost.request.commandId}"]`);
  await expect(row).toBeVisible();
  await row.getByRole("button", { name: "查询原剪辑操作", exact: true }).click();
  await expect(row).toContainText("原修改已保存");
  expect(reads.some(url => url.includes(`/commands/${lost.request.commandId}/receipt?branchId=${project.branchId}`))).toBe(true);
  expect(posts).toEqual([lost.request.commandId]);
  saved = await snapshot(context.request, project); expect(saved.clips).toHaveLength(1); expect(saved.clips[0]).toMatchObject({ id: usage.id, durationTick: 2000, takeId: original.candidate.id });
  expect(saved.takes.find((row: any) => row.id === original.candidate.id).selected).toBe(false);
  expect((await runs(context.request, project)).map((row: any) => row.id)).toEqual(beforeRuns.map((row: any) => row.id));
  expect(await get(context.request, "/billing")).toEqual(beforeBilling);
  await screenshot(page, "original-command-restored");
  await attach("original-command-GET-only.json", { projectId: project.id, branchId: project.branchId, commandId: lost.request.commandId, postCount: posts.length, receiptGETs: reads, originalRequest: lost.request, originalResult: lost.result, currentClip: saved.clips[0], newSupplierRuns: 0, newBilling: 0 });
  // Undo is another explicit command, after recovery of the original receipt.
  // Merely looking up the lost response above must never trigger this write.
  // Reload changes the presence client. The old client's original 60-second
  // lease remains valid until its actual server expiry; never steal or shorten it.
  const leasePath = `/projects/${project.id}/edit-leases/timeline/${saved.project.timelineId}`;
  const oldLease = await get(context.request, leasePath);
  const remaining = oldLease.expiresAt ? Math.max(0, Date.parse(oldLease.expiresAt) - Date.now()) : 0;
  expect(remaining).toBeLessThanOrEqual(61_000);
  let rejectedUndoId: string | undefined;
  if (oldLease.status === "held" && remaining > 2000) {
    // A first explicit attempt proves the current lease gate rejects before
    // command dispatch. The user must choose a fresh action after expiry.
    if ((await history.getAttribute("open")) === null) await history.locator("summary").click();
    const heldResponse = page.waitForResponse(response => response.request().method() === "POST" && new URL(response.url()).pathname === `/api/v1${leasePath}`);
    await row.getByRole("button", { name: "撤销这次剪辑", exact: true }).click();
    const held = await heldResponse; expect(held.status()).toBe(409); expect((await held.json()).code).toBe("lease_held");
    const unsent = history.locator("[data-timeline-command]").filter({ hasText: "command.undo · 本机已确认未派发" });
    await expect(unsent).toHaveCount(1); rejectedUndoId = (await unsent.getAttribute("data-timeline-command"))!;
    expect((await get(context.request, `/projects/${project.id}/commands/${rejectedUndoId}/receipt?branchId=${project.branchId}`)).state).toBe("not_found");
    expect((await snapshot(context.request, project)).clips[0].durationTick).toBe(2000);
    expect((await get(context.request, `/projects/${project.id}/commands/${lost.request.commandId}/receipt?branchId=${project.branchId}`)).undoneBy).toBeNull();
  }
  await expect.poll(async () => (await get(context.request, leasePath)).status, { timeout: Math.max(5000, remaining + 5000), intervals: [1000, 2000, 5000] }).not.toBe("held");
  const expiredLease = await get(context.request, leasePath);
  await attach("original-client-lease-expiry.json", { originalLease: oldLease, observedBeforeExplicitUndo: expiredLease, originalCommandId: lost.request.commandId, takeoverRequestsSent: 0 });
  const undoResponse = page.waitForResponse(response => response.request().method() === "POST" && /\/commands$/.test(new URL(response.url()).pathname) && response.request().postDataJSON()?.type === "command.undo");
  if ((await history.getAttribute("open")) === null) await history.locator("summary").click();
  await row.getByRole("button", { name: "撤销这次剪辑", exact: true }).click();
  const undone = await undoResponse; expect(undone.ok(), await undone.text()).toBe(true);
  const undoRequest = undone.request().postDataJSON(); expect(undoRequest.commandId).not.toBe(lost.request.commandId); expect(undoRequest.commandId).not.toBe(rejectedUndoId);
  await expect.poll(async () => (await snapshot(context.request, project)).clips[0]?.durationTick).toBe(3000);
  await expect(row).toContainText("原修改已撤销");
  const receipt = await get(context.request, `/projects/${project.id}/commands/${lost.request.commandId}/receipt?branchId=${project.branchId}`);
  expect(receipt.undoneBy).toBe(undoRequest.commandId); expect(posts).toEqual([lost.request.commandId]);
  expect((await snapshot(context.request, project)).clips[0].takeId).toBe(original.candidate.id);
  expect(await get(context.request, "/billing")).toEqual(beforeBilling);
  await attach("explicit-original-undo.json", { originalCommandId: lost.request.commandId, rejectedBeforeDispatchId: rejectedUndoId, undoRequest, originalReceipt: receipt, currentClips: (await snapshot(context.request, project)).clips });
});
