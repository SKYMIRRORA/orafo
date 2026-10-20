import { expect, test, type Locator, type Page } from "@playwright/test";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { existsSync } from "node:fs";
import { createHash, randomBytes } from "node:crypto";
import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
import type { Snapshot } from "../web/lib/orafo/types";

const directory = resolve("evidence/creation-chain-20261018");
const identityFile = resolve(".local/creation-chain-20261018/ui-identity.json");
const idea = "做一部30秒二维手绘漫剧，16:9。暴雨停电的老街，送货机器人带迷路女孩回家，女孩为它点亮一盏灯。无旁白，仅三句对白。";
type MockLog = { simulated: boolean; text: unknown[]; images: { at: number; operationId?: string; references: unknown[] }[]; videos: { at: number; operationId?: string; duration: number; firstFrame: { sha256: string } }[]; speech: { at: number; operationId?: string; text: string }[] };
const snapshots: Record<string, Snapshot> = {};
const runtimePosts: Record<string, unknown>[] = [];
const apiErrors: { status: number; method: string; path: string; code?: string }[] = [];
let currentProjectId: string | undefined;

async function record(name: string, value: unknown) { await mkdir(directory, { recursive: true }); await writeFile(resolve(directory, name), JSON.stringify(value, null, 2)); }
async function readSnapshot(page: Page, id: string): Promise<Snapshot> {
  return page.evaluate(async id => {
    const response = await fetch(`/api/v1/projects/${id}`);
    if (!response.ok) throw new Error(`snapshot HTTP ${response.status}`);
    return response.json();
  }, id);
}
async function mockLog(): Promise<MockLog> {
  const response = await fetch("http://127.0.0.1:8809/__mock/requests");
  if (!response.ok) throw new Error(`isolated fixture log HTTP ${response.status}`);
  return response.json() as Promise<MockLog>;
}
async function signIn(page: Page) {
  let identity: { name: string; password: string };
  if (existsSync(identityFile)) identity = JSON.parse(await readFile(identityFile, "utf8"));
  else {
    identity = { name: "创作链验收工作室", password: `creation-test-${randomBytes(18).toString("base64url")}` };
    await mkdir(resolve(".local/creation-chain-20261018"), { recursive: true });
    await writeFile(identityFile, JSON.stringify(identity), { mode: 0o600 });
  }
  await page.goto("/");
  await expect(page.locator(".auth-card, .dashboard").first()).toBeVisible();
  if (await page.locator(".auth-card").count()) {
    await page.getByLabel("名称", { exact: true }).fill(identity.name);
    await page.getByLabel("密码", { exact: true }).fill(identity.password);
    const setup = page.getByLabel("再输一次密码");
    if (await setup.count()) {
      await setup.fill(identity.password);
      await page.getByRole("button", { name: "创建并进入", exact: true }).click();
    } else await page.getByRole("button", { name: "登录", exact: true }).click();
  }
  await expect(page.getByLabel("你的创作想法")).toBeVisible();
  await page.waitForLoadState("networkidle");
}
function shots(snapshot: Snapshot) { return snapshot.entities.filter(e => e.type === "shot" && snapshot.boardItems.some(item => item.entityId === e.id)).sort((a, b) => Number(a.properties?.shotNumber) - Number(b.properties?.shotNumber)); }
async function waitForPlan(page: Page, projectId: string) {
  const deadline = Date.now() + 90_000;
  while (Date.now() < deadline) {
    const failure = apiErrors.find(error => error.method === "POST" && error.path.endsWith("/commands"));
    if (failure) throw new Error(`Real domain write failed: HTTP ${failure.status} ${failure.code ?? "unknown"}; see api-errors.json`);
    const snapshot = await readSnapshot(page, projectId);
    snapshots.lastPlanRead = snapshot;
    const filmShots = shots(snapshot);
    const count = { shots: filmShots.filter(s => typeof s.content === "string" && s.content.startsWith("S")).length, characters: snapshot.entities.filter(e => e.type === "character" && (e.title === "送货机器人" || e.title === "女孩")).length, lines: filmShots.filter(s => !!s.properties?.notes).length };
    const links = snapshot.relations.filter(relation => ["character_in_shot", "location_in_shot"].includes(relation.type) && filmShots.some(shot => shot.id === relation.targetId));
    const completeLinks = links.length === 18 && filmShots.every(shot => links.filter(link => link.targetId === shot.id && link.type === "character_in_shot").length === 2 && links.filter(link => link.targetId === shot.id && link.type === "location_in_shot").length === 1);
    if (count.shots === 6 && count.characters === 2 && count.lines === 3 && completeLinks) return;
    await page.waitForTimeout(500); // Poll a real saved result, never substitute a project fixture.
  }
  throw new Error("The saved domain plan did not reach 2 characters, 6 shot prompts and 3 dialogue lines; see snapshots.json");
}
async function openProduction(page: Page) {
  await page.getByRole("button", { name: "制作短剧", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "短剧制作", exact: true });
  await expect(dialog).toBeVisible();
  return dialog;
}
async function waitForAssembly(page: Page, projectId: string): Promise<Snapshot> {
  const deadline = Date.now() + 90_000;
  while (Date.now() < deadline) {
    const snapshot = await readSnapshot(page, projectId);
    const kind = (trackId: string) => snapshot.tracks?.find(track => track.id === trackId)?.kind;
    const pictures = snapshot.clips?.filter(clip => kind(clip.trackId) === "video") ?? [];
    const sounds = snapshot.clips?.filter(clip => kind(clip.trackId) === "audio") ?? [];
    if (pictures.length === 6 && sounds.length === 3 && snapshot.captions?.length === 3 && pictures.every(clip => !!clip.takeId && clip.kind === "media") && sounds.every(clip => !!clip.takeId && clip.kind === "media")) return snapshot;
    const error = apiErrors.find(error => error.method === "POST" && error.path.endsWith("/commands"));
    if (error) throw new Error(`Timeline domain write HTTP ${error.status} ${error.code}`);
    await page.waitForTimeout(500);
  }
  throw new Error("Actual timeline did not reach 6 visual usages, 3 audio usages and 3 captions");
}
async function waitForClipTake(page: Page, projectId: string, clipId: string, takeId: string): Promise<Snapshot> {
  const deadline = Date.now() + 30_000;
  while (Date.now() < deadline) {
    const snapshot = await readSnapshot(page, projectId);
    if (snapshot.clips?.find(clip => clip.id === clipId)?.takeId === takeId) return snapshot;
    const error = apiErrors.find(error => error.method === "POST" && error.path.endsWith("/commands"));
    if (error) throw new Error(`Clip replacement HTTP ${error.status} ${error.code}`);
    await page.waitForTimeout(500);
  }
  throw new Error(`Original clip ${clipId} did not persist explicitly adopted take ${takeId}`);
}

async function recordOnlyThirdDifference(before: Snapshot, after: Snapshot, thirdId: string) {
  const pictureTrack = before.tracks!.find(track => track.kind === "video")!.id;
  const original = before.clips!.find(clip => clip.trackId === pictureTrack && clip.entityId === thirdId)!;
  const next = after.clips!.find(clip => clip.id === original.id)!;
  const otherPictures = (snapshot: Snapshot) => snapshot.clips!.filter(clip => clip.trackId === pictureTrack && clip.id !== original.id).sort((a, b) => a.id.localeCompare(b.id));
  const sounds = (snapshot: Snapshot) => snapshot.clips!.filter(clip => snapshot.tracks!.find(track => track.id === clip.trackId)?.kind === "audio").sort((a, b) => a.id.localeCompare(b.id));
  expect(otherPictures(after)).toEqual(otherPictures(before));
  expect(sounds(after)).toEqual(sounds(before));
  expect(after.captions).toEqual(before.captions);
  expect(next.takeId).not.toBe(original.takeId);
  await record("only-third-diff.json", { evidence: "actual authenticated snapshots; complete row equality for unaffected usages and captions", shotId: thirdId, clipId: original.id, oldTakeId: original.takeId, newTakeId: next.takeId, originalClip: original, replacedClip: next, unchangedPictures: otherPictures(after), unchangedAudio: sounds(after), unchangedCaptions: after.captions, counts: { unchangedPictures: otherPictures(after).length, unchangedAudio: sounds(after).length, unchangedCaptions: after.captions!.length } });
}
async function stage(dialog: Locator, name: string) {
  await dialog.getByRole("button", { name: new RegExp(`^${name} `) }).click();
}
async function waitForCandidates(page: Page, dialog: Locator, stageName: string, count: number, after: number, recovering: boolean) {
  const modality = stageName === "视频片段" ? "video" : stageName === "逐句配音" ? "speech" : "image";
  const targets = new Set(await dialog.locator("[data-film-item]").evaluateAll(items => items.map(item => item.getAttribute("data-film-item"))));
  const deadline = Date.now() + 180_000;
  while (Date.now() < deadline) {
    if (await dialog.locator('[data-film-item] input[type="radio"]').count() === count) return;
    const runs = await page.evaluate(async projectId => {
      const response = await fetch(`/api/v1/runtime/runs?${new URLSearchParams({ projectId: projectId! })}`);
      if (!response.ok) throw new Error(`runs HTTP ${response.status}`);
      return (await response.json()).runs as { id: string; state: string; reason?: string; modality: string; createdAt: string; scope: { objectIds?: string[] } }[];
    }, currentProjectId);
    const latest = new Map<string, typeof runs[number]>();
    for (const run of runs.filter(run => run.modality === modality).sort((a, b) => b.createdAt.localeCompare(a.createdAt))) {
      const target = run.scope.objectIds?.[0];
      if (target && targets.has(target) && !latest.has(target)) latest.set(target, run);
    }
    const failure = [...latest.values()].find(run => (recovering || Date.parse(run.createdAt) >= after) && (["failed", "cancelled", "interrupted"].includes(run.state) || Date.now() - after > 10_000 && run.state === "waiting_input" && !run.reason?.startsWith("PROVIDER_RETRIEVAL_PENDING:")));
    if (failure) throw new Error(`${stageName} original Run ${failure.id}: ${failure.state} ${failure.reason ?? ""}; see runtime-runs-and-inputs.json`);
    await page.waitForTimeout(500);
  }
  throw new Error(`${stageName} did not produce ${count} real candidates; see runtime-runs-and-inputs.json`);
}
async function generateAndChoose(page: Page, dialog: Locator, stageName: string, count: number, recovering = false) {
  const startedAt = Date.now();
  await stage(dialog, stageName);
  await expect(dialog.locator("[data-film-item]")).toHaveCount(count);
  const stageButton = dialog.getByRole("button", { name: new RegExp(`^${stageName} `) });
  if (recovering && (await stageButton.innerText()).includes(`${count}/${count}`)) {
    await expect(stageButton).toContainText(`${count}/${count}`);
    await page.screenshot({ path: resolve(directory, `stage-${stageName}.png`), fullPage: true });
    console.log(`[creation-chain] ${stageName}: retained ${count} existing explicitly adopted items`);
    return;
  }
  if (recovering && ["视频片段", "逐句配音"].includes(stageName)) {
    const retrieve = dialog.getByRole("button", { name: stageName === "视频片段" ? "继续取回原结果" : "输入修复后继续原任务", exact: true });
    await retrieve.click();
    await expect(dialog.getByRole("status").filter({ hasText: `已核对${count}个原任务` })).toBeVisible();
  } else {
    await dialog.getByRole("button", { name: `生成缺少的${stageName}`, exact: true }).click();
    const confirm = dialog.getByRole("region", { name: "确认制作数量" });
    await expect(confirm).toContainText(`本次制作${count}`);
    await confirm.getByRole("button", { name: "确认本批制作", exact: true }).click();
    await expect(confirm).toHaveCount(0);
  }
  await waitForCandidates(page, dialog, stageName, count, startedAt, recovering);
  const cards = dialog.locator("[data-film-item]");
  for (let i = 0; i < count; i++) await cards.nth(i).getByRole("radio").first().check();
  await dialog.getByRole("button", { name: "采用所选候选", exact: true }).click();
  await expect(dialog.getByRole("status").filter({ hasText: `已明确采用${count}项` })).toBeVisible();
  await expect(stageButton).toContainText(`${count}/${count}`);
  await page.screenshot({ path: resolve(directory, `stage-${stageName}.png`), fullPage: true });
  console.log(`[creation-chain] ${stageName}: ${count} real candidates explicitly adopted`);
}
async function downloadExport(page: Page, version: number) {
  const timeline = page.getByRole("region", { name: "时间线", exact: true });
  await timeline.getByRole("button", { name: "校验", exact: true }).click();
  await timeline.getByRole("button", { name: "导出", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "成片导出", exact: true });
  await expect(dialog).toBeVisible();
  const original = dialog.getByRole("button", { name: "核对原导出", exact: true });
  if (version === 1 && await original.count()) await original.click();
  else {
    const start = version === 1 ? dialog.getByRole("button", { name: "开始导出MP4", exact: true }) : dialog.getByRole("button", { name: "导出当前剪辑的新版本", exact: true });
    await expect(start).toBeEnabled();
    await start.click();
  }
  const deadline = Date.now() + 240_000;
  let serverReadyAt: number | undefined;
  while (Date.now() < deadline) {
    const uiState = (await dialog.getByRole("status").allTextContents())[0];
    if (uiState === "成片已完成，文件已核验") break;
    const server = await page.evaluate(async projectId => {
      const key = Object.keys(localStorage).find(key => key.startsWith("orafo:film-export:v1:") && key.includes(`:${projectId}:`));
      if (!key) return null;
      const original = JSON.parse(localStorage.getItem(key)!) as { projectId: string; request: { id: string } };
      if (original.projectId !== projectId) throw new Error("foreign export identity");
      const response = await fetch(`/api/v1/projects/${projectId}/render/${original.request.id}`);
      return response.ok ? await response.json() as { id: string; status: string; error?: string } : null;
    }, currentProjectId);
    if (server?.status === "failed" || server?.status === "cancelled") throw new Error(`Original export ${server.id}: ${server.status} ${server.error ?? ""}`);
    if (server?.status === "succeeded") serverReadyAt ??= Date.now();
    if (serverReadyAt && Date.now() - serverReadyAt > 15_000) throw new Error(`Server export ${server!.id} succeeded but UI did not accept its receipt: ${await dialog.getByRole("alert").allTextContents()}`);
    await page.waitForTimeout(500);
  }
  await expect(dialog.getByRole("status")).toHaveText("成片已完成，文件已核验");
  const downloadEvent = page.waitForEvent("download");
  await dialog.getByRole("button", { name: "下载MP4", exact: true }).click();
  const download = await downloadEvent;
  const filename = resolve(directory, `point-light-v${version}.mp4`);
  await download.saveAs(filename);
  const raw = await readFile(filename);
  const probe = JSON.parse(execFileSync("ffprobe", ["-v", "error", "-show_streams", "-show_format", "-of", "json", filename], { windowsHide: true, encoding: "utf8" }));
  expect(Number(probe.format.duration)).toBeGreaterThanOrEqual(29.95);
  expect(Number(probe.format.duration)).toBeLessThanOrEqual(30.05);
  expect(probe.streams.find((s: { codec_type: string }) => s.codec_type === "video")).toMatchObject({ codec_name: "h264", width: 1920, height: 1080 });
  expect(probe.streams.find((s: { codec_type: string }) => s.codec_type === "audio")).toMatchObject({ codec_name: "aac" });
  await record(`export-v${version}.json`, { simulatedVisualAndSpeech: true, bytes: raw.length, sha256: createHash("sha256").update(raw).digest("hex"), probe });
  const subtitleEvent = page.waitForEvent("download");
  await dialog.getByRole("button", { name: "下载本版字幕SRT", exact: true }).click();
  const subtitle = await subtitleEvent;
  const subtitlePath = resolve(directory, `point-light-v${version}.srt`);
  await subtitle.saveAs(subtitlePath);
  const srt = await readFile(subtitlePath, "utf8");
  expect(srt.match(/\d{2}:\d{2}:\d{2},\d{3} --> /g)).toHaveLength(3);
  for (const line of ["我找不到家了。", "跟着我。", "这次，我给你照亮。"]) expect(srt).toContain(line);
  await page.screenshot({ path: resolve(directory, `export-v${version}.png`), fullPage: true });
  await page.keyboard.press("Escape");
  await expect(timeline).toBeVisible();
}

test("一句话漫剧实际制作、交付、只重做第三镜及二次交付（模拟供应商媒体）", async ({ page }) => {
  runtimePosts.length = 0; apiErrors.length = 0;
  page.on("request", req => { if (req.method() === "POST" && new URL(req.url()).pathname === "/api/v1/runtime/runs") runtimePosts.push(req.postDataJSON()); });
  page.on("response", async response => {
    const path = new URL(response.url()).pathname;
    if (path.startsWith("/api/v1/") && response.status() >= 400 && !path.endsWith("/auth/session")) {
      const body = await response.json().catch(() => ({}));
      apiErrors.push({ status: response.status(), method: response.request().method(), path, code: body.code });
    }
  });
  let baseline = await mockLog();
  const resumedProject = process.env.CREATION_QA_PROJECT_ID;
  if (resumedProject) {
    const priorPosts: Record<string, unknown>[] = JSON.parse(await readFile(resolve(directory, "runtime-posts.json"), "utf8"));
    runtimePosts.push(...priorPosts.filter(post => post.projectId === resumedProject));
    const priorSnapshots: Record<string, Snapshot> = JSON.parse(await readFile(resolve(directory, "snapshots.json"), "utf8"));
    if (priorSnapshots.planned?.project.id !== resumedProject) throw new Error("Resume requires the original captured UI-created project");
    Object.assign(snapshots, priorSnapshots);
    // Some production adapters do not forward Idempotency-Key to the mock.
    // This suite owns the isolated supplier environment; retain its historical
    // window from the real project's server-created Run timestamps, rather
    // than treating absent provider headers as an unrelated generation.
    const runtimeEvidence = JSON.parse(await readFile(resolve(directory, "runtime-runs-and-inputs.json"), "utf8")) as { runs: { createdAt: string; scope: { projectId: string } }[] };
    const projectStarted = Math.min(...runtimeEvidence.runs.filter(run => run.scope.projectId === resumedProject).map(run => Date.parse(run.createdAt)));
    if (!Number.isFinite(projectStarted)) throw new Error("No original server Run timestamp available for isolated supplier baseline");
    const isPrior = (call: { at: number }) => call.at < projectStarted;
    baseline = { ...baseline, images: baseline.images.filter(isPrior), videos: baseline.videos.filter(isPrior), speech: baseline.speech.filter(isPrior) };
    await record("supplier-baseline.json", { source: "isolated environment; original scoped server Run creation boundary", projectId: resumedProject, projectStarted: new Date(projectStarted).toISOString(), baseline });
  }
  try {
    await signIn(page);
    if (resumedProject) await page.goto(`/#editor/${resumedProject}`);
    else {
      await page.getByLabel("你的创作想法").fill(idea);
      await expect(page.getByText("将开始30 秒短剧")).toBeVisible();
      await page.getByRole("button", { name: "开始创作", exact: true }).click();
    }
    await expect.poll(() => page.evaluate(() => location.hash.startsWith("#editor/") ? location.hash.slice(8) : "")).not.toBe("");
    const projectId = await page.evaluate(() => location.hash.slice(8));
    currentProjectId = projectId;
    await waitForPlan(page, projectId);
    if (process.env.CREATION_QA_FINISH_SECOND === "1") {
      const original = snapshots.assembled;
      const redone = snapshots.redone;
      if (!original || !redone) throw new Error("The captured original assembly and explicitly adopted redo are required");
      const third = shots(original)[2];
      const selected = redone.takes.find(take => take.entityId === third.id && take.selected)!;
      const oldClip = original.clips!.find(clip => clip.entityId === third.id && original.tracks!.find(track => track.id === clip.trackId)?.kind === "video")!;
      await page.getByRole("tab", { name: "工作流", exact: true }).click();
      const dialog = await openProduction(page);
      await dialog.getByRole("button", { name: "进入时间线与导出", exact: true }).click();
      snapshots.replaced = await waitForClipTake(page, projectId, oldClip.id, selected.id);
      await recordOnlyThirdDifference(original, snapshots.replaced, third.id);
      const beforeExport = await mockLog();
      expect(beforeExport.images.length - baseline.images.length).toBe(10);
      expect(beforeExport.videos.length - baseline.videos.length).toBe(7);
      expect(beforeExport.speech.length - baseline.speech.length).toBe(3);
      await page.screenshot({ path: resolve(directory, "timeline-after-third.png"), fullPage: true });
      await downloadExport(page, 2);
      expect(await mockLog()).toEqual(beforeExport);
      console.log("[creation-chain] second MP4 and fixed SRT downloaded; reused exact seventh video and persisted third-only replacement");
      await record("request-counts.json", { simulatedSuppliers: true, countsMeaning: "accepted requests in isolated supplier environment; confirmed HTTP404 TTS failures remain in runtime evidence", first: { images: 10, videos: 6, speech: 3 }, afterOnlyThird: { images: 10, videos: 7, speech: 3 }, projectId, thirdId: third.id, resumedFromPersistedReplacement: true });
      return;
    }
    snapshots.planned = await readSnapshot(page, projectId);
    console.log(`[creation-chain] project=${projectId}: domain plan saved`);
    const planShots = shots(snapshots.planned);
    const thirdId = planShots[2].id;
    expect(planShots.reduce((sum, shot) => sum + Number(shot.properties?.durationSeconds), 0)).toBe(30);
    expect(snapshots.planned.entities.filter(e => e.type === "location" && ["老街", "门廊"].includes(e.title))).toHaveLength(2);
    expect(snapshots.planned.relations.filter(r => ["character_in_shot", "location_in_shot"].includes(r.type) && planShots.some(s => s.id === r.targetId))).toHaveLength(18);
    expect(planShots.filter(s => !!s.properties?.notes).every(s => typeof s.properties?.dialogueSpeakerId === "string")).toBe(true);
    await page.getByRole("tab", { name: "工作流", exact: true }).click();
    let dialog = await openProduction(page);
    await generateAndChoose(page, dialog, "人物与场景", 4, !!resumedProject);
    await generateAndChoose(page, dialog, "逐镜首帧", 6, !!resumedProject);
    snapshots.keyframes = await readSnapshot(page, projectId);
    await generateAndChoose(page, dialog, "视频片段", 6, !!resumedProject);
    await generateAndChoose(page, dialog, "逐句配音", 3, !!resumedProject && process.env.CREATION_QA_RETRY_SPEECH !== "1");
    snapshots.media = await readSnapshot(page, projectId);
    expect(snapshots.media.takes.filter(t => t.selected && planShots.some(s => s.id === t.entityId))).toHaveLength(6);
    expect(snapshots.media.assets.filter(a => a.mimeType?.startsWith("audio/"))).toHaveLength(3);
    await dialog.getByRole("button", { name: "进入时间线与导出", exact: true }).click();
    await expect(page.getByRole("region", { name: "时间线", exact: true })).toBeVisible();
    snapshots.assembled = await waitForAssembly(page, projectId);
    const firstLog = await mockLog();
    expect(firstLog.images.length - baseline.images.length).toBe(10);
    expect(firstLog.videos.length - baseline.videos.length).toBe(6);
    expect(firstLog.speech.length - baseline.speech.length).toBe(3);
    expect(firstLog.images.slice(baseline.images.length + 4).map(call => call.references.length)).toEqual([3, 3, 3, 3, 3, 3]);
    expect(firstLog.videos.slice(baseline.videos.length).every(call => call.duration === 5 && /^[a-f0-9]{64}$/.test(call.firstFrame.sha256))).toBe(true);
    expect(firstLog.speech.slice(baseline.speech.length).map(call => call.text).sort()).toEqual(["我找不到家了。", "跟着我。", "这次，我给你照亮。"].sort());
    await downloadExport(page, 1);
    console.log("[creation-chain] first MP4 and fixed SRT downloaded and probed");
    const firstSnapshot = await readSnapshot(page, projectId);
    const openTimeline = page.getByRole("region", { name: "时间线", exact: true });
    if (await openTimeline.count()) await openTimeline.getByRole("button", { name: "关闭", exact: true }).click();
    dialog = await openProduction(page);
    await stage(dialog, "视频片段");
    await dialog.getByRole("button", { name: "刷新原运行", exact: true }).click();
    const third = dialog.locator(`[data-film-item="${thirdId}"]`);
    await third.getByRole("button", { name: "定位节点", exact: true }).click();
    await expect(dialog).toHaveCount(0);
    await record("third-focus.json", await page.evaluate(() => ({ selectedIds: [...document.querySelectorAll("article.free-node.free-node-selected")].map(node => node.getAttribute("data-node")), title: document.querySelector(".node-prompt header > strong")?.textContent, value: document.querySelector<HTMLTextAreaElement>('textarea[aria-label="当前节点描述"]')?.value })));
    await expect(page.locator(`article.free-node[data-node="${thirdId}"]`)).toHaveClass(/free-node-selected/);
    const field = page.getByRole("textbox", { name: "当前节点描述", exact: true });
    await expect(field).toBeVisible();
    await expect(page.locator(".node-prompt header > strong")).toHaveText(planShots[2].title);
    await expect(field).toHaveValue(String(planShots[2].content));
    const previousMovement = String(planShots[2].properties?.movement ?? "固定镜头");
    const movement = page.getByRole("button", { name: "镜头运动", exact: true });
    await expect(movement).toHaveText(previousMovement);
    await movement.click();
    await page.getByRole("menuitem", { name: "按描述", exact: true }).click();
    await expect(movement).toHaveText("按描述");
    await field.fill(`${String(planShots[2].content)} 镜头走慢些，机器人回头等女孩，保留原首帧和其他镜头。`);
    await page.keyboard.press("Control+s");
    await expect.poll(async () => (await readSnapshot(page, projectId)).entities.find(entity => entity.id === thirdId)?.properties?.movement).toBe("按描述");
    dialog = await openProduction(page);
    await stage(dialog, "视频片段");
    const redo = dialog.locator(`[data-film-item="${thirdId}"]`);
    await redo.getByRole("checkbox").check();
    await dialog.getByRole("button", { name: "只重做所选1项", exact: true }).click();
    await dialog.getByRole("region", { name: "确认制作数量" }).getByRole("button", { name: "确认本批制作", exact: true }).click();
    await expect(redo.getByRole("radio")).toHaveCount(2, { timeout: 180_000 });
    const afterRedo = await readSnapshot(page, projectId);
    const newVideoTake = afterRedo.takes.find(take => take.entityId === thirdId && !firstSnapshot.takes.some(old => old.id === take.id) && afterRedo.assets.find(asset => asset.id === take.assetId)?.mimeType?.startsWith("video/"));
    expect(newVideoTake).toBeDefined();
    await redo.getByRole("radio", { name: new RegExp(`${newVideoTake!.id}$`) }).check();
    await dialog.getByRole("button", { name: "采用所选候选", exact: true }).click();
    await expect(dialog.getByRole("status").filter({ hasText: "已明确采用1项" })).toBeVisible();
    await expect(dialog.getByRole("button", { name: /^视频片段 / })).toContainText("6/6");
    snapshots.redone = await readSnapshot(page, projectId);
    const secondLog = await mockLog();
    expect(secondLog.images.length).toBe(firstLog.images.length);
    expect(secondLog.speech.length).toBe(firstLog.speech.length);
    expect(secondLog.videos.length).toBe(firstLog.videos.length + 1);
    expect(secondLog.videos.at(-1)).toMatchObject({ duration: 5 });
    const lastVideo = secondLog.videos.at(-1) as unknown as { prompt: string };
    expect(lastVideo.prompt).toContain("镜头走慢些，机器人回头等女孩");
    expect(lastVideo.prompt).not.toContain("镜头运动：");
    expect(runtimePosts.filter(post => post.modality === "video").at(-1)).toMatchObject({ targetObjectId: thirdId });
    const unaffected = (snapshot: Snapshot) => snapshot.takes.filter(take => take.entityId !== thirdId).map(take => ({ id: take.id, assetId: take.assetId, selected: take.selected })).sort((a, b) => a.id.localeCompare(b.id));
    expect(unaffected(snapshots.redone)).toEqual(unaffected(firstSnapshot));
    await dialog.getByRole("button", { name: "进入时间线与导出", exact: true }).click();
    const timeline = page.getByRole("region", { name: "时间线", exact: true });
    await timeline.getByRole("button", { name: planShots[2].title, exact: true }).click();
    const newlyAdopted = snapshots.redone.takes.find(take => take.entityId === thirdId && take.selected)!;
    expect(newlyAdopted.id).toBe(newVideoTake!.id);
    const originalClip = firstSnapshot.clips!.find(c => c.entityId === thirdId && c.trackId === firstSnapshot.tracks!.find(t => t.kind === "video")!.id)!;
    await timeline.locator(`[data-replacement-take="${newlyAdopted.id}"]`).getByRole("button", { name: "换成这条候选", exact: true }).click();
    snapshots.replaced = await waitForClipTake(page, projectId, originalClip.id, newlyAdopted.id);
    const nextClip = snapshots.replaced.clips!.find(c => c.id === originalClip.id)!;
    expect(nextClip.takeId).not.toBe(originalClip.takeId);
    const otherClips = (snapshot: Snapshot) => snapshot.clips!.filter(c => c.id !== originalClip.id).sort((a, b) => a.id.localeCompare(b.id));
    expect(otherClips(snapshots.replaced)).toEqual(otherClips(firstSnapshot));
    expect(snapshots.replaced.captions).toEqual(firstSnapshot.captions);
    await recordOnlyThirdDifference(firstSnapshot, snapshots.replaced, thirdId);
    await downloadExport(page, 2);
    console.log("[creation-chain] second MP4 and fixed SRT downloaded; only shot 3 was regenerated");
    await record("request-counts.json", { simulatedSuppliers: true, countsMeaning: "accepted generation requests recorded by isolated mock; rejected route HTTP 404 attempts are retained separately in runtime-runs-and-inputs.json", first: { images: 10, videos: 6, speech: 3 }, afterOnlyThird: { images: 10, videos: 7, speech: 3 }, projectId, thirdId });
  } finally {
    await page.context().storageState({ path: resolve(".local/creation-chain-20261018/ui-browser-state.json") });
    if (currentProjectId) {
      const runtimeEvidence = await page.evaluate(async projectId => {
        const response = await fetch(`/api/v1/runtime/runs?${new URLSearchParams({ projectId })}`);
        if (!response.ok) return { error: `runs HTTP ${response.status}` };
        const body = await response.json() as { runs: { id: string }[] };
        const inputs = await Promise.all(body.runs.map(async run => {
          const result = await fetch(`/api/v1/runtime/runs/${run.id}/inputs`);
          return { runId: run.id, status: result.status, ...(result.ok ? await result.json() : {}) };
        }));
        return { source: "authenticated-read-only-runtime-api", ...body, inputs };
      }, currentProjectId).catch(error => ({ error: String(error) }));
      await record("runtime-runs-and-inputs.json", runtimeEvidence);
    }
    await writeFile(resolve(directory, "last-ui.txt"), await page.locator("body").innerText().catch(() => "page closed"));
    await record("snapshots.json", snapshots);
    await record("runtime-posts.json", runtimePosts);
    await record("api-errors.json", apiErrors);
    await record("mock-requests.json", await mockLog());
  }
});
