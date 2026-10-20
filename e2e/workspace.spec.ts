import { mkdir } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { expect, test, type Page } from "@playwright/test";
import { adopted, card, frameImage, newStoryProject, projectSnapshot, readMock, selectCard, shotId, signIn, solidPng } from "./helpers";

type CanvasReply = { reply: string; proposal: { title: string; prompt: string } | null; issues: string[] };
type RuntimeRequest = { id: string; projectId: string; targetObjectId: string; modality: string; mode: string; goal: string; budget: { maxImages: number; maxVideos: number; maxAudio: number } };
type StoredSession = { messages: { role: string; text: string }[]; issues: string[]; proposal?: { title: string; prompt: string; sourceHash: string } };

const assistant = (page: Page) => page.getByRole("complementary", { name: "创作助手" });
const materials = (page: Page) => page.getByRole("region", { name: "项目素材" });
const evidence = fileURLToPath(new URL("../evidence/workspace-20261015/", import.meta.url));

async function send(page: Page, instruction: string) {
  await assistant(page).getByRole("textbox", { name: "给创作助手的要求" }).fill(instruction);
  await assistant(page).getByRole("button", { name: "发送创作要求" }).click();
}

async function storedEntity(page: Page, projectId: string, cardId: string) {
  const snapshot = await projectSnapshot(page, projectId);
  return snapshot.entities.find((entity: { id: string }) => entity.id === cardId) as { id: string; title: string; content: string } | undefined;
}

async function settledProject(page: Page, name: string) {
  const projectId = await newStoryProject(page, name);
  const id = await shotId(page, 0);
  // New stories now receive an asynchronous film plan. Let that initial plan
  // populate the node before comparing an assistant reply with the original.
  await expect.poll(async () => (await storedEntity(page, projectId, id))?.content?.trim() ?? "", { timeout: 60_000 }).not.toBe("");
  return { projectId, id };
}

async function storedSession(page: Page, projectId: string, scriptId: string, cardId: string): Promise<StoredSession | null> {
  const entity = await storedEntity(page, projectId, scriptId);
  try {
    const envelope = JSON.parse(entity?.content ?? "");
    return envelope.format === "orafo-script-v1" ? envelope.studio?.nodeSessions?.[cardId] ?? null : null;
  } catch { return null; }
}

async function canvasTransport(page: Page, answers: CanvasReply[]) {
  const requests: RuntimeRequest[] = [];
  const runs = new Map<string, { request: RuntimeRequest; answer: CanvasReply }>();
  // Only the assistant text result is a fixture. Capabilities, project commands,
  // candidate adoption and conversation persistence use the test Go backend.
  await page.route(/\/api\/v1\/runtime\/runs(?:\?.*)?$/, async (route) => {
    if (route.request().method() !== "POST") return route.continue();
    const request = route.request().postDataJSON() as RuntimeRequest;
    if (request.modality !== "text" || !request.goal.includes("[[canvas-assistant:v1]]")) return route.continue();
    const answer = answers[requests.length];
    requests.push(request);
    if (!answer) return route.fulfill({ status: 400, json: { code: "unexpected_test_request" } });
    runs.set(request.id, { request, answer });
    await route.fulfill({ status: 202, json: { id: request.id, state: "queued", modality: "text", planRevision: 1, scope: { projectId: request.projectId, objectIds: [request.targetObjectId] } } });
  });
  await page.route(/\/api\/v1\/runtime\/runs\/[^/?]+$/, async (route) => {
    const id = new URL(route.request().url()).pathname.split("/").at(-1)!;
    const run = runs.get(id);
    if (!run || route.request().method() !== "GET") return route.continue();
    await route.fulfill({ status: 200, json: { id, state: "succeeded", planRevision: 1, modality: "text", scope: { projectId: run.request.projectId, objectIds: [run.request.targetObjectId] }, result: { text: JSON.stringify(run.answer) } } });
  });
  return requests;
}

test("固定助手讨论不改节点，跨视图保留对话，采用提案后刷新仍在", async ({ page }) => {
  const revision = { title: "雨巷的最后一封信", prompt: "中景，雨夜。快递员在邮局门前停步，把没有地址的信护在衣襟内，抬头看见渡口仅剩的一盏灯。" };
  const requests = await canvasTransport(page, [
    { reply: "可以先让邮局的暖光与雨巷的冷光形成层次，保持快递员护信的动作。", proposal: { title: "不应写入的讨论建议", prompt: "讨论回复即使返回提案，也不能改动节点。" }, issues: [] },
    { reply: "已整理为待确认的镜头描述，采用后才会写入当前节点。", proposal: revision, issues: [] },
  ]);
  await signIn(page);
  const { projectId, id } = await settledProject(page, `[验收] 工作台对话与提案 ${Date.now()}`);
  const scriptId = await page.locator("article.graph-script").getAttribute("data-node");
  expect(scriptId).toBeTruthy();
  await selectCard(page, id);
  await expect(assistant(page)).toBeVisible();
  const original = await storedEntity(page, projectId, id);
  expect(original).toBeTruthy();
  await send(page, "先讨论这个镜头的光线，不要修改节点");
  await expect(assistant(page).getByRole("log")).toContainText("邮局的暖光与雨巷的冷光");
  await expect(assistant(page).getByRole("region", { name: "待确认的修改建议" })).toHaveCount(0);
  expect((await storedEntity(page, projectId, id))?.content).toBe(original?.content);
  expect((await storedEntity(page, projectId, id))?.title).toBe(original?.title);
  expect(requests).toHaveLength(1);
  expect(requests[0]).toMatchObject({ projectId, targetObjectId: id, modality: "text", mode: "delegate", budget: { maxImages: 0, maxVideos: 0, maxAudio: 0 } });

  await page.getByRole("tab", { name: "项目素材", exact: true }).click();
  await expect(materials(page)).toBeVisible();
  await expect(assistant(page).getByRole("log")).toContainText("邮局的暖光与雨巷的冷光");
  await page.getByRole("tab", { name: "工作流", exact: true }).click();
  await expect(card(page, id)).toHaveClass(/free-node-selected/);
  await send(page, "请修改当前分镜的名称和完整描述，补充护信的动作");
  const proposal = assistant(page).getByRole("region", { name: "待确认的修改建议" });
  await expect(proposal).toContainText(revision.prompt);
  expect((await storedEntity(page, projectId, id))?.content).toBe(original?.content);
  await proposal.getByRole("button", { name: "采用修改", exact: true }).click();
  await expect(proposal).toHaveCount(0);
  await expect.poll(async () => (await storedEntity(page, projectId, id))?.content).toBe(revision.prompt);
  await expect.poll(async () => (await storedEntity(page, projectId, id))?.title).toBe(revision.title);
  await expect.poll(async () => (await storedSession(page, projectId, scriptId!, id))?.messages.length).toBeGreaterThanOrEqual(4);
  expect(requests).toHaveLength(2);

  await page.reload();
  await expect(card(page, id)).toBeVisible();
  await selectCard(page, id);
  await expect(assistant(page).getByRole("log")).toContainText("邮局的暖光与雨巷的冷光");
  await expect(assistant(page).getByRole("log")).toContainText("待确认的镜头描述");
  await expect(assistant(page).getByRole("region", { name: "待确认的修改建议" })).toHaveCount(0);
  expect((await storedEntity(page, projectId, id))?.content).toBe(revision.prompt);
  await expect(assistant(page).locator(".workspace-context-copy")).toContainText(revision.title);

  await assistant(page).getByRole("button", { name: "新建对话", exact: true }).click();
  await expect(assistant(page).getByRole("log")).not.toContainText("邮局的暖光与雨巷的冷光");
  await expect(assistant(page).getByRole("log")).not.toContainText("待确认的镜头描述");
  await expect.poll(async () => (await storedSession(page, projectId, scriptId!, id))?.messages.length).toBe(0);
  expect((await storedEntity(page, projectId, id))?.content).toBe(revision.prompt);
  await page.getByRole("button", { name: "撤销", exact: true }).click();
  await expect(assistant(page).getByRole("log")).toContainText("邮局的暖光与雨巷的冷光");
  await expect(assistant(page).getByRole("log")).toContainText("待确认的镜头描述");
  await expect.poll(async () => (await storedSession(page, projectId, scriptId!, id))?.messages.length).toBeGreaterThanOrEqual(4);
  expect((await storedEntity(page, projectId, id))?.content).toBe(revision.prompt);
});

test("保留原稿会移除提案，设定冲突不能提供可采用的修改", async ({ page }) => {
  await canvasTransport(page, [
    { reply: "这是一份可以审阅的替代描述。", proposal: { title: "临时替代名称", prompt: "快递员把信放在门外，准备离开。" }, issues: [] },
    { reply: "需要先确认渡口停航时间，暂时保留当前描述。", proposal: { title: "不可采用的冲突稿", prompt: "渡船停航后仍正常发船。" }, issues: ["渡口十点停航，人物十点半到达后无法乘上末班船。"] },
  ]);
  await signIn(page);
  const { projectId, id } = await settledProject(page, `[验收] 工作台保留原稿 ${Date.now()}`);
  const scriptId = await page.locator("article.graph-script").getAttribute("data-node");
  expect(scriptId).toBeTruthy();
  await selectCard(page, id);
  const original = await storedEntity(page, projectId, id);
  await send(page, "请改写当前分镜，补充离开邮局前的动作");
  const proposal = assistant(page).getByRole("region", { name: "待确认的修改建议" });
  await expect(proposal).toContainText("快递员把信放在门外");
  await proposal.getByRole("button", { name: "保留原稿", exact: true }).click();
  await expect(proposal).toHaveCount(0);
  await expect.poll(async () => (await storedSession(page, projectId, scriptId!, id))?.proposal).toBeUndefined();
  expect((await storedEntity(page, projectId, id))?.content).toBe(original?.content);
  expect((await storedEntity(page, projectId, id))?.title).toBe(original?.title);

  await send(page, "请补充末班船的镜头，保持停航时间与人物到达时间一致");
  await expect(assistant(page).getByRole("status")).toContainText("人物十点半到达后无法乘上末班船");
  await expect(assistant(page).getByRole("button", { name: "采用修改", exact: true })).toHaveCount(0);
  await expect.poll(async () => (await storedSession(page, projectId, scriptId!, id))?.issues).toEqual(["渡口十点停航，人物十点半到达后无法乘上末班船。"]);
  await page.reload();
  await expect(card(page, id)).toBeVisible();
  await selectCard(page, id);
  await expect(assistant(page).getByRole("status")).toContainText("人物十点半到达后无法乘上末班船");
  await expect(assistant(page).getByRole("button", { name: "采用修改", exact: true })).toHaveCount(0);
  expect((await storedEntity(page, projectId, id))?.content).toBe(original?.content);
});

test("素材视图筛选真实候选，预览采用并定位画布，刷新保留采用结果", async ({ page }) => {
  await signIn(page);
  const { projectId, id } = await settledProject(page, `[验收] 工作台项目素材 ${Date.now()}`);
  const title = (await storedEntity(page, projectId, id))?.title;
  expect(title).toBeTruthy();
  // Import a synthetic image into this new project. This test makes no model calls.
  await card(page, id).locator(".free-frame").click({ button: "right", position: { x: 12, y: 12 } });
  await page.getByRole("menuitem", { name: "上传画面", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "画面", exact: true })).toBeVisible();
  await page.locator('.free-workspace input[type="file"][accept*="image/png"]').setInputFiles({ name: "workspace-proof.png", mimeType: "image/png", buffer: solidPng(64, 40) });
  await expect(frameImage(page, id)).toHaveCount(1, { timeout: 20_000 });
  await card(page, id).locator(".free-frame").click({ button: "right", position: { x: 12, y: 12 } });
  await page.getByRole("menuitem", { name: "去掉画面", exact: true }).click();
  await expect(frameImage(page, id)).toHaveCount(0);
  await expect.poll(() => adopted(page, projectId, id)).toBe(false);

  await page.getByRole("tab", { name: "项目素材", exact: true }).click();
  const library = materials(page);
  await expect(library).toBeVisible();
  await library.getByRole("navigation", { name: "素材类型" }).getByRole("button", { name: /^分镜/ }).click();
  await expect(library.locator(".workspace-asset-card")).toHaveCount(1);
  await library.getByRole("group", { name: "采用状态" }).getByRole("button", { name: "未采用", exact: true }).click();
  await expect(library.locator(".workspace-asset-card")).toHaveCount(1);
  await library.getByRole("group", { name: "采用状态" }).getByRole("button", { name: "已采用", exact: true }).click();
  await expect(library.getByRole("heading", { name: "还没有已采用的分镜", exact: true })).toBeVisible();
  await library.getByRole("group", { name: "采用状态" }).getByRole("button", { name: "全部候选", exact: true }).click();
  await library.getByRole("textbox", { name: "搜索项目素材" }).fill("不会出现的素材名称");
  await expect(library.getByRole("heading", { name: "没有找到匹配素材", exact: true })).toBeVisible();
  await library.getByRole("button", { name: "清除搜索", exact: true }).click();
  await expect(page.locator("[data-sonner-toast]")).toHaveCount(0, { timeout: 12_000 });
  await mkdir(evidence, { recursive: true });
  await page.screenshot({ path: `${evidence}/desktop-materials.png`, fullPage: true, animations: "disabled" });
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(assistant(page)).toBeVisible();
  await page.screenshot({ path: `${evidence}/mobile-materials.png`, fullPage: true, animations: "disabled" });
  await page.setViewportSize({ width: 1440, height: 900 });
  await library.getByRole("button", { name: `预览${title}，候选`, exact: true }).click();
  const preview = page.getByRole("dialog", { name: title!, exact: true });
  await expect(preview.getByText("候选 · 尚未采用", { exact: true })).toBeVisible();
  await expect(preview.getByRole("img")).toBeVisible();
  await expect(preview.getByRole("paragraph").filter({ hasText: "64 × 40 像素" })).toBeVisible();
  await expect(preview.getByRole("region", { name: "素材来源" })).toContainText("上传图片");
  await expect(preview.getByRole("region", { name: "素材来源" })).toContainText("参考图来源未记录");
  await page.screenshot({ path: `${evidence}/desktop-preview.png`, fullPage: true, animations: "disabled" });
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(preview).toBeVisible();
  await page.screenshot({ path: `${evidence}/mobile-preview.png`, fullPage: true, animations: "disabled" });
  await page.setViewportSize({ width: 1440, height: 900 });
  await preview.getByRole("button", { name: "采用这张图片", exact: true }).click();
  await expect(preview.getByRole("button", { name: "已采用", exact: true })).toBeDisabled();
  await expect.poll(() => adopted(page, projectId, id)).toBe(true);
  await preview.getByRole("button", { name: "定位画布", exact: true }).click();
  await expect(page.getByRole("tab", { name: "工作流", exact: true })).toHaveAttribute("aria-selected", "true");
  await expect(card(page, id)).toHaveClass(/free-node-selected/);
  await expect(assistant(page)).toBeVisible();
  await expect(frameImage(page, id)).toHaveCount(1);

  await page.reload();
  await expect(frameImage(page, id)).toHaveCount(1);
  await page.getByRole("tab", { name: "项目素材", exact: true }).click();
  await materials(page).getByRole("navigation", { name: "素材类型" }).getByRole("button", { name: /^分镜/ }).click();
  await expect(materials(page).getByRole("button", { name: `预览${title}，已采用`, exact: true })).toBeVisible();
  await page.getByRole("tab", { name: "工作流", exact: true }).click();
  await card(page, id).getByRole("button", { name: "查看候选", exact: true }).click();
  const nodePreview = page.getByRole("dialog", { name: "候选", exact: true });
  await expect(nodePreview).toBeVisible();
  await nodePreview.getByRole("button", { name: "Close", exact: true }).click();
  await expect(nodePreview).toHaveCount(0);
  await card(page, id).locator(".free-frame").click({ button: "right", position: { x: 12, y: 12 } });
  await page.getByRole("menuitem", { name: "Prompt", exact: true }).click();
  await expect(page.getByRole("textbox", { name: "提示词", exact: true })).toBeVisible();
  await page.getByRole("tab", { name: "Agent", exact: true }).click();
  await expect(assistant(page)).toBeVisible();
});

test("待审提案刷新后仍可采用，手改描述或切换创作模式后旧提案不可覆盖", async ({ page }) => {
  const persisted = { title: "邮局门前", prompt: "中景。快递员在邮局门前护住信封，等待最后一盏灯亮起。" };
  const manual = "手动确认的描述：快递员九点半离开邮局，沿雨巷走向尚未停航的渡口。";
  await canvasTransport(page, [
    { reply: "第一份修改建议已整理，请审阅后决定。", proposal: persisted, issues: [] },
    { reply: "第二份建议供你对照当前描述。", proposal: { title: "手改前的旧提案", prompt: "这份旧描述不能覆盖后来的手动修改。" }, issues: [] },
    { reply: "全能创作模式下的第三份建议。", proposal: { title: "旧模式的提案", prompt: "切换创作模式之后，这份旧提案不能直接覆盖节点。" }, issues: [] },
  ]);
  await signIn(page);
  const { projectId, id } = await settledProject(page, `[验收] 待审提案与旧稿保护 ${Date.now()}`);
  const scriptId = await page.locator("article.graph-script").getAttribute("data-node");
  expect(scriptId).toBeTruthy();
  await selectCard(page, id);
  await send(page, "请改写当前分镜，补充在邮局门前等待的动作");
  await expect(assistant(page).getByRole("region", { name: "待确认的修改建议" })).toContainText(persisted.prompt);
  await expect.poll(async () => (await storedSession(page, projectId, scriptId!, id))?.proposal?.prompt).toBe(persisted.prompt);

  await page.reload();
  await expect(card(page, id)).toBeVisible();
  await selectCard(page, id);
  const proposal = assistant(page).getByRole("region", { name: "待确认的修改建议" });
  await expect(proposal).toContainText(persisted.prompt);
  await proposal.getByRole("button", { name: "采用修改", exact: true }).click();
  await expect.poll(async () => (await storedEntity(page, projectId, id))?.content).toBe(persisted.prompt);
  await expect(proposal).toHaveCount(0);

  await send(page, "请调整当前分镜的完整描述，写出离开邮局的动作");
  await expect(proposal).toContainText("手改前的旧提案");
  await assistant(page).getByRole("tab", { name: "Prompt", exact: true }).click();
  await page.getByRole("textbox", { name: "提示词", exact: true }).fill(manual);
  await page.getByRole("tab", { name: "Agent", exact: true }).click();
  await expect(assistant(page)).toBeVisible();
  await expect.poll(async () => (await storedEntity(page, projectId, id))?.content).toBe(manual);
  await proposal.getByRole("button", { name: "采用修改", exact: true }).click();
  await expect(page.getByText("相关内容已修改，请按新稿重新提出修改要求", { exact: true })).toBeVisible();
  expect((await storedEntity(page, projectId, id))?.content).toBe(manual);
  await proposal.getByRole("button", { name: "保留原稿", exact: true }).click();

  await send(page, "请完善当前节点描述，补充前后镜头的动作承接");
  await expect(proposal).toContainText("旧模式的提案");
  const mode = assistant(page).getByRole("button", { name: "创作模式", exact: true });
  await mode.click();
  const director = page.getByRole("menuitem", { name: /^导演执导/ });
  await director.focus();
  await page.keyboard.press("Enter");
  await expect(mode).toContainText("导演执导");
  await expect(page.locator("[data-sonner-toast]")).toHaveCount(0, { timeout: 12_000 });
  await proposal.getByRole("button", { name: "采用修改", exact: true }).click();
  await expect(page.getByText("相关内容已修改，请按新稿重新提出修改要求", { exact: true })).toBeVisible();
  expect((await storedEntity(page, projectId, id))?.content).toBe(manual);
  expect((await storedEntity(page, projectId, id))?.title).toBe(persisted.title);
});

test("真实测试供应商的非结构化回复显示固定错误并保留节点", async ({ page }) => {
  // No runtime route interception: exercise the local test Go API, worker and
  // the mock provider at 127.0.0.1:8799, with no real provider credentials.
  await signIn(page);
  expect(new URL(page.url()).port).toBe("5174");
  const { projectId, id } = await settledProject(page, `[验收] 工作台真实文字链路 ${Date.now()}`);
  await selectCard(page, id);
  const initial = await projectSnapshot(page, projectId);
  const original = initial.entities.find((entity: { id: string }) => entity.id === id) as { title: string; content: string };
  const entityIds = initial.entities.map((entity: { id: string }) => entity.id).sort();
  const submittedModalities: string[] = [];
  page.on("request", (request) => {
    if (request.method() !== "POST" || new URL(request.url()).pathname !== "/api/v1/runtime/runs") return;
    const body = request.postDataJSON() as { modality?: string };
    submittedModalities.push(body.modality ?? "missing");
  });
  const textForProject = (log: Awaited<ReturnType<typeof readMock>>) => log.text.filter((call) => call.prompt.includes(projectId) && call.prompt.includes("[[canvas-assistant:v1]]")).length;
  const before = await readMock();
  await send(page, "先讨论这场雨夜戏的情绪与光线，不要修改任何节点");
  await expect(assistant(page).getByRole("alert")).toHaveText("助手返回的内容无法核对，节点没有改动，可以重试。", { timeout: 60_000 });
  await expect(assistant(page).getByRole("region", { name: "待确认的修改建议" })).toHaveCount(0);
  await expect(assistant(page).getByRole("button", { name: "采用修改", exact: true })).toHaveCount(0);
  const saved = await projectSnapshot(page, projectId);
  const current = saved.entities.find((entity: { id: string }) => entity.id === id) as { title: string; content: string };
  expect(current.content).toBe(original.content);
  expect(current.title).toBe(original.title);
  expect(saved.entities.map((entity: { id: string }) => entity.id).sort()).toEqual(entityIds);
  const after = await readMock();
  expect(textForProject(after)).toBe(textForProject(before) + 1);
  expect(submittedModalities).toEqual(["text"]);
});
