import { mkdir } from "node:fs/promises";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test, type Locator, type Page } from "@playwright/test";
import { newStoryProject, projectSnapshot, shotId, signIn, solidPng } from "./helpers";

const evidence = fileURLToPath(new URL("../evidence/workspace-anchors-20261016/", import.meta.url));
const panel = (page: Page) => page.getByRole("region", { name: "创作参考", exact: true });
const references = (page: Page) => panel(page).getByRole("region", { name: "版本引用", exact: true });
type NativeSnapshot = Awaited<ReturnType<typeof projectSnapshot>>;

// These are local test originals. No model result, catalog or project command
// is replaced by a page fixture in either acceptance case.
function wav() {
  const dataBytes = 64_000;
  const bytes = Buffer.alloc(44 + dataBytes);
  bytes.write("RIFF", 0); bytes.writeUInt32LE(36 + dataBytes, 4); bytes.write("WAVEfmt ", 8); bytes.writeUInt32LE(16, 16);
  bytes.writeUInt16LE(1, 20); bytes.writeUInt16LE(1, 22); bytes.writeUInt32LE(8000, 24); bytes.writeUInt32LE(16000, 28); bytes.writeUInt16LE(2, 32); bytes.writeUInt16LE(16, 34);
  bytes.write("data", 36); bytes.writeUInt32LE(dataBytes, 40);
  for (let i = 0; i < dataBytes / 2; i++) bytes.writeInt16LE(Math.round(Math.sin(i * 2 * Math.PI * 220 / 8000) * 2000), 44 + i * 2);
  return bytes;
}

async function openPanel(page: Page) {
  await page.getByRole("tab", { name: "创作锚点", exact: true }).click();
  await expect(panel(page).getByRole("button", { name: "刷新资料", exact: true })).toBeVisible();
}
async function newProject(page: Page, label: string) {
  await signIn(page);
  const projectId = await newStoryProject(page, `[验收] ${label} ${Date.now()}`);
  const targetId = await shotId(page, 0);
  // The story's initial plan uses the configured test provider, never a real
  // model. Finish it before preserving unrelated entities for this acceptance.
  await expect.poll(async () => (await projectSnapshot(page, projectId)).entities.find((entity: { id: string }) => entity.id === targetId)?.content?.trim() ?? "", { timeout: 60_000 }).not.toBe("");
  await openPanel(page);
  return { projectId, targetId };
}
async function createAnchor(page: Page, projectId: string, kind: "prop" | "pose" | "voice", title: string, content: string) {
  const create = panel(page).locator("details.anchors-create");
  if (await create.getAttribute("open") === null) await create.locator("summary").click();
  await create.getByRole("combobox", { name: /^类型/ }).selectOption(kind);
  await create.getByLabel("新参考名称", { exact: true }).fill(title);
  await create.getByLabel("新参考说明", { exact: true }).fill(content);
  await create.getByRole("button", { name: "建立参考对象", exact: true }).click();
  await expect(panel(page).getByRole("status")).toContainText("参考对象已建立");
  const snapshot = await projectSnapshot(page, projectId);
  const entity = snapshot.entities.find((row: { title: string }) => row.title === title);
  expect(entity).toBeTruthy();
  expect(entity.type).toBe({ prop: "prop", pose: "reference", voice: "audio" }[kind]);
  expect(entity.properties.tags).toContain("orafo:anchor");
  const placement = snapshot.boardItems.find((row: { entityId: string }) => row.entityId === entity.id);
  expect(placement).toBeTruthy(); expect(Math.abs(placement.x)).toBeLessThan(50_000); expect(placement.x).toBeGreaterThan(0);
  return entity.id as string;
}
async function upload(page: Page, projectId: string, anchorId: string, file: { name: string; mimeType: string; buffer: Buffer }) {
  const chooser = page.waitForEvent("filechooser");
  await panel(page).getByLabel("上传参考素材", { exact: true }).click();
  await (await chooser).setFiles(file);
  await expect(panel(page).getByRole("status")).toContainText("素材已上传为候选");
  const snapshot = await projectSnapshot(page, projectId);
  const asset = snapshot.assets.find((row: { name: string }) => row.name === file.name);
  const take = snapshot.takes.find((row: { entityId: string; assetId: string }) => row.entityId === anchorId && row.assetId === asset?.id);
  expect(asset).toBeTruthy(); expect(take).toBeTruthy(); expect(take.selected).toBe(false);
  return { asset, take };
}
function candidate(page: Page, name: string) {
  return panel(page).locator(".anchor-editor .anchor-media-grid article").filter({ has: page.getByText(name, { exact: true }) });
}
async function adopt(page: Page, projectId: string, anchorId: string, name: string, takeId: string) {
  await candidate(page, name).getByRole("button", { name: "采用为参考素材", exact: true }).click();
  await expect(panel(page).getByRole("status")).toContainText("已采用为当前参考素材");
  await expect.poll(async () => (await projectSnapshot(page, projectId)).takes.filter((row: { entityId: string; selected: boolean }) => row.entityId === anchorId && row.selected).map((row: { id: string }) => row.id)).toEqual([takeId]);
}
async function bind(page: Page, projectId: string, sourceId: string, targetId: string, role: "object" | "composition" | "audio", name: string) {
  const form = references(page);
  await form.getByLabel("参考目标节点", { exact: true }).selectOption(targetId);
  await form.getByRole("combobox", { name: /^用途/ }).selectOption(role);
  await form.getByRole("combobox", { name: /^版本策略/ }).selectOption("fixed");
  await form.getByLabel("引用名称", { exact: true }).fill(name);
  await form.getByLabel("用途说明", { exact: true }).fill("人工核对的连续性参考，不自动触发媒体生成。");
  await form.getByRole("button", { name: "确认保存引用", exact: true }).click();
  await expect(panel(page).getByRole("status")).toContainText("版本引用已保存");
  const snapshot = await projectSnapshot(page, projectId);
  const binding = snapshot.referenceBindings.find((row: { spec: { name: string } }) => row.spec.name === name);
  expect(binding.spec).toMatchObject({ sourceEntityId: sourceId, targetEntityId: targetId, role, versionPolicy: "fixed", status: "confirmed", origin: "manual" });
  await expect(bindingCard(page, name)).toContainText("来源有效");
  return binding;
}
function bindingCard(page: Page, name: string): Locator {
  return references(page).locator(".anchor-bindings article").filter({ has: page.getByText(name, { exact: true }) });
}
function selectedElsewhere(snapshot: NativeSnapshot, ids: string[]) {
  return snapshot.takes.filter((row: { entityId: string; selected: boolean }) => !ids.includes(row.entityId) && row.selected).map((row: { id: string }) => row.id).sort();
}
async function assertNoRuntime(page: Page, posts: string[]) {
  // Only explicitly created native anchors are under examination. The startup
  // story plan ran before this guard was registered.
  page.on("request", request => { if (request.method() === "POST" && /\/api\/v1\/runtime\/runs(?:\?|$)/.test(request.url())) posts.push(request.url()); });
}

test("真实道具上传与采用，固定旧版本、跟随当前和解除引用刷新后仍准确", async ({ page }) => {
  test.setTimeout(180_000);
  const { projectId, targetId } = await newProject(page, "道具版本引用");
  const runtimePosts: string[] = []; await assertNoRuntime(page, runtimePosts);
  const before = await projectSnapshot(page, projectId);
  const anchorId = await createAnchor(page, projectId, "prop", "验收邮包", "棕色邮包，正面保留三角形旧邮戳。");
  const first = await upload(page, projectId, anchorId, { name: "prop-reference-v1.png", mimeType: "image/png", buffer: solidPng(64, 40) });
  await candidate(page, "prop-reference-v1.png").scrollIntoViewIfNeeded();
  await expect.poll(() => candidate(page, "prop-reference-v1.png").locator("img").evaluate((image: HTMLImageElement) => image.complete && image.naturalWidth)).toBe(64);
  await adopt(page, projectId, anchorId, "prop-reference-v1.png", first.take.id);
  expect(selectedElsewhere(await projectSnapshot(page, projectId), [anchorId])).toEqual(selectedElsewhere(before, [anchorId]));
  const fixed = await bind(page, projectId, anchorId, targetId, "object", "邮包固定版本");
  expect(fixed.spec.takeId).toBe(first.take.id);
  await page.reload(); await openPanel(page);
  await expect(bindingCard(page, "邮包固定版本")).toContainText("来源有效");
  expect((await projectSnapshot(page, projectId)).referenceBindings.find((row: { id: string }) => row.id === fixed.id).spec.takeId).toBe(first.take.id);

  const editor = panel(page).getByRole("region", { name: "道具资料", exact: true });
  await editor.getByLabel("参考说明", { exact: true }).fill("棕色邮包改用圆形邮戳；这是后续修订，旧图保持原版本。");
  await editor.getByRole("button", { name: "保存说明", exact: true }).click();
  await expect(panel(page).getByRole("status")).toContainText("参考说明已保存");
  const second = await upload(page, projectId, anchorId, { name: "prop-reference-v2.png", mimeType: "image/png", buffer: solidPng(80, 50) });
  await adopt(page, projectId, anchorId, "prop-reference-v2.png", second.take.id);
  await expect(bindingCard(page, "邮包固定版本")).toContainText("固定沿用旧版本");
  const frozen = (await projectSnapshot(page, projectId)).referenceBindings.find((row: { id: string }) => row.id === fixed.id);
  expect(frozen.spec.takeId).toBe(first.take.id); expect(frozen.sourceSnapshot.takeId).toBe(first.take.id);
  await mkdir(evidence, { recursive: true });
  await bindingCard(page, "邮包固定版本").scrollIntoViewIfNeeded();
  await page.screenshot({ path: join(evidence, "prop-fixed-historical.png"), fullPage: true, animations: "disabled" });

  await bindingCard(page, "邮包固定版本").getByRole("button", { name: "核对并编辑引用", exact: true }).click();
  await references(page).getByRole("combobox", { name: /^版本策略/ }).selectOption("current");
  await references(page).getByRole("button", { name: "确认更新此引用", exact: true }).click();
  await expect(panel(page).getByRole("status")).toContainText("版本引用已更新");
  await page.reload(); await openPanel(page);
  await expect(bindingCard(page, "邮包固定版本")).toContainText("跟随当前版本");
  const current = (await projectSnapshot(page, projectId)).referenceBindings.find((row: { id: string }) => row.id === fixed.id);
  expect(current.spec.versionPolicy).toBe("current"); expect(current.spec.takeId).toBeUndefined();
  expect(current.sourceSnapshot.takeId).toBe(second.take.id);
  await bindingCard(page, "邮包固定版本").getByRole("button", { name: "解除引用", exact: true }).click();
  await expect(panel(page).getByRole("status")).toContainText("引用已解除");
  await page.reload(); await openPanel(page);
  await expect(bindingCard(page, "邮包固定版本")).toContainText("已解除");
  const final = await projectSnapshot(page, projectId);
  expect(final.entities.some((row: { id: string }) => row.id === anchorId)).toBe(true);
  expect(final.takes.filter((row: { entityId: string }) => row.entityId === anchorId)).toHaveLength(2);
  expect(selectedElsewhere(final, [anchorId])).toEqual(selectedElsewhere(before, [anchorId]));
  expect(final.clips ?? []).toEqual(before.clips ?? []); expect(runtimePosts).toEqual([]);
  await bindingCard(page, "邮包固定版本").scrollIntoViewIfNeeded();
  await page.screenshot({ path: join(evidence, "prop-reference-removed.png"), fullPage: true, animations: "disabled" });
});

test("真实站位图和声音原件可采用引用，实际目录关闭时声线配置与试听禁用", async ({ page }) => {
  test.setTimeout(180_000);
  const { projectId, targetId } = await newProject(page, "站位声音参考");
  const runtimePosts: string[] = []; await assertNoRuntime(page, runtimePosts);
  const before = await projectSnapshot(page, projectId);
  const poseId = await createAnchor(page, projectId, "pose", "验收两人站位", "甲靠门，乙在台阶下；这是一张参考图加说明。");
  const pose = await upload(page, projectId, poseId, { name: "pose-reference.png", mimeType: "image/png", buffer: solidPng(90, 60) });
  await adopt(page, projectId, poseId, "pose-reference.png", pose.take.id);
  await bind(page, projectId, poseId, targetId, "composition", "门边站位参考");
  const voiceId = await createAnchor(page, projectId, "voice", "验收送信人声音", "本地录音原件，供声音方向核对，不是系统音色克隆。");
  const voice = await upload(page, projectId, voiceId, { name: "voice-reference.wav", mimeType: "audio/wav", buffer: wav() });
  const audio = candidate(page, "voice-reference.wav").locator("audio");
  await audio.click({ position: { x: 18, y: 17 } });
  await expect.poll(() => audio.evaluate((element: HTMLAudioElement) => !element.paused && element.currentTime > 0)).toBe(true);
  await adopt(page, projectId, voiceId, "voice-reference.wav", voice.take.id);
  await bind(page, projectId, voiceId, targetId, "audio", "送信人声音参考");
  await expect(references(page).getByRole("combobox", { name: /^用途/ }).locator('option[value="text"]')).toHaveCount(0);
  const voiceEditor = panel(page).getByRole("region", { name: "系统声线配置", exact: true });
  await expect(voiceEditor).toContainText("当前逐句声线尚未配置");
  await voiceEditor.getByRole("button", { name: "建立逐句声线文档", exact: true }).click();
  await expect(panel(page).getByRole("status")).toContainText("逐句文档已建立");
  await expect(voiceEditor.getByRole("button", { name: "保存为新声线版本", exact: true })).toBeDisabled();
  await expect(voiceEditor.getByRole("button", { name: "开始本句试听", exact: true })).toBeDisabled();
  const native = await projectSnapshot(page, projectId);
  const profile = await page.evaluate(async args => (await fetch(`/api/v1/runtime/speech-documents?${new URLSearchParams(args)}`)).json(), { projectId, branchId: native.project.branchId, entityId: voiceId });
  expect(profile.catalog.available).toBe(false); expect(profile.speechDocument.entityId).toBe(voiceId);
  expect(profile.speechDocument.document.voices).toEqual([]); expect(profile.speechDocument.document.segments).toEqual([]);
  await page.reload(); await openPanel(page);
  await panel(page).getByRole("navigation", { name: "参考对象", exact: true }).getByRole("button", { name: /验收送信人声音/ }).click();
  await expect(bindingCard(page, "送信人声音参考")).toContainText("来源有效");
  await expect(voiceEditor.getByRole("button", { name: "开始本句试听", exact: true })).toBeDisabled();
  await mkdir(evidence, { recursive: true });
  await voiceEditor.locator("h3").scrollIntoViewIfNeeded();
  await page.screenshot({ path: join(evidence, "voice-catalog-unavailable.png"), fullPage: true, animations: "disabled" });
  await panel(page).getByRole("navigation", { name: "参考对象", exact: true }).getByRole("button", { name: /验收两人站位/ }).click();
  await expect(bindingCard(page, "门边站位参考")).toContainText("来源有效");
  const final = await projectSnapshot(page, projectId);
  expect(final.entities.find((row: { id: string }) => row.id === poseId).type).toBe("reference");
  expect(final.entities.find((row: { id: string }) => row.id === voiceId).type).toBe("audio");
  expect(selectedElsewhere(final, [poseId, voiceId])).toEqual(selectedElsewhere(before, [poseId, voiceId]));
  expect(final.clips ?? []).toEqual(before.clips ?? []); expect(runtimePosts).toEqual([]);
  await bindingCard(page, "门边站位参考").scrollIntoViewIfNeeded();
  await page.screenshot({ path: join(evidence, "pose-composition-reference.png"), fullPage: true, animations: "disabled" });
});
