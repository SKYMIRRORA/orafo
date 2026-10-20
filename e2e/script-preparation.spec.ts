import { expect, test, type Page } from "@playwright/test";
import { newStoryProject, projectSnapshot, signIn } from "./helpers";

const DOCUMENT = "# 来信\n\n## 故事大纲\n\n林岚这名修复师在雨夜坐在窗前，拆开老师寄来的旧信。\n\n她先看清纸张上的水印，才确认这封信与老师的手稿有关。\n\n## 人物小传\n\n林岚是一名修复师，尚不知道寄信者如今的位置。";
const categories = ["coverage", "chronology", "characters", "causality", "knowledge", "locations", "props", "voices"];
type Request = { id: string; projectId: string; branchId: string; targetObjectId: string; goal: string; modality: string; budget: Record<string, number> };
type Context = { source: { beats: { id: string; quote: string }[] }; existingShots?: { id: string }[]; sourceHash?: string; proposalHash?: string };

async function transport(page: Page, duplicate = false) {
  const requests: Request[] = [];
  await page.route(/\/api\/v1\/runtime\/runs(?:\?.*)?$/, async (route) => {
    if (route.request().method() !== "POST") return route.continue();
    const request = route.request().postDataJSON() as Request;
    if (!request.goal.includes("[[script-preparation")) return route.continue();
    requests.push(request);
    const context = JSON.parse(request.goal.split("\n").at(-1)!) as Context;
    const evidence = [{ beatId: context.source.beats.at(-1)!.id, quote: context.source.beats.at(-1)!.quote }];
    const result = request.goal.includes("[[script-preparation-audit:")
      ? { version: 1, sourceHash: context.sourceHash, proposalHash: context.proposalHash, checks: categories.map((category) => ({ category, status: category === "voices" ? "not_assessable" : "checked", message: category === "voices" ? "原文没有指定实际声线，只能保留为声音方向待选。" : "已在本章真实原文范围内核对。", evidence: category === "voices" ? [] : evidence })) }
      : { version: 1, title: "雨夜来信章节准备", subjects: [{ key: "person1", kind: "character", title: "林岚（准备对象）", description: "修复师林岚，雨夜在窗前拆开老师寄来的信，先辨认水印再判断来源。", existingId: null, evidence }], segments: [{ shotId: context.existingShots![0].id, beatIds: [...context.source.beats.map((beat) => beat.id), ...(duplicate ? [context.source.beats[0].id] : [])], prompt: "修复师林岚坐在窗前拆开旧信，近景看纸张水印，确认信与手稿的关联。", subjects: ["person1"] }], poses: [], voices: [], questions: [] };
    await route.fulfill({ status: 202, json: { id: request.id, state: "succeeded", planRevision: 1, modality: "text", scope: { projectId: request.projectId, branchId: request.branchId, objectIds: [request.targetObjectId] }, result: { text: JSON.stringify(result) } } });
  });
  return requests;
}

async function prepareProject(page: Page) {
  await signIn(page);
  const id = await newStoryProject(page, `[验收] 章节制作准备 ${Date.now()}`);
  await expect.poll(async () => {
    const snapshot = await projectSnapshot(page, id);
    return snapshot.entities.filter((entity: { type: string; content: string }) => entity.type === "shot" && entity.content.trim()).length;
  }, { timeout: 60_000 }).toBeGreaterThan(0);
  await page.locator("article.graph-script").getByRole("button", { name: "打开剧本", exact: true }).click();
  const editor = page.getByRole("dialog", { name: /^剧本编辑器/ });
  await expect(editor).toBeVisible();
  await editor.getByRole("button", { name: "编辑文稿", exact: true }).click();
  await editor.getByRole("textbox", { name: "编辑完整剧本文稿" }).fill(DOCUMENT);
  await editor.getByRole("button", { name: "阅读文稿", exact: true }).click();
  await editor.getByRole("button", { name: "制作准备", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "剧本制作准备", exact: true });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByText("林岚这名修复师在雨夜", { exact: false }).first()).toBeVisible();
  return { id, dialog };
}

test("章节制作准备经独立复核及作者审阅保存，逐项创建真实对象并更新既有分镜", async ({ page }) => {
  const requests = await transport(page);
  const { id, dialog } = await prepareProject(page);
  const initial = await projectSnapshot(page, id);
  const shotsBefore = initial.entities.filter((entity: { type: string }) => entity.type === "shot");
  await dialog.getByRole("button", { name: "整理制作提案", exact: true }).click();
  await expect(dialog.getByRole("heading", { name: "雨夜来信章节准备", exact: true })).toBeVisible();
  await expect(dialog.getByRole("button", { name: "创建人物对象", exact: true })).toBeDisabled();
  await dialog.getByRole("button", { name: "开始独立复核", exact: true }).click();
  await expect(dialog.getByText("依据不足，无法判断", { exact: true })).toBeVisible();
  await dialog.getByRole("checkbox").check();
  await dialog.getByRole("button", { name: "保存审阅后的准备文档", exact: true }).click();
  await expect(dialog.getByText("审阅已保存", { exact: true })).toBeVisible();
  await dialog.getByRole("button", { name: "创建人物对象", exact: true }).click();
  await expect(dialog.getByText("人物 · 已创建对象", { exact: true })).toBeVisible();
  await dialog.getByRole("button", { name: "采用到这些已有分镜", exact: true }).click();
  await expect(dialog.getByText("已有分镜描述与关联已保存，镜头数和时长没有改动。", { exact: true })).toBeVisible();
  const after = await projectSnapshot(page, id);
  const note = after.entities.find((entity: { properties?: { tags?: string[] } }) => entity.properties?.tags?.includes("orafo:preparation"));
  expect(note).toBeTruthy();
  expect(after.boardItems.some((item: { entityId: string }) => item.entityId === note.id)).toBe(false);
  const saved = JSON.parse(note.content).draft;
  expect(saved.source.quote).toContain("## 故事大纲");
  expect(saved.source.quote).not.toContain("## 人物小传");
  expect(saved.audit.runId).not.toBe(saved.planRunId);
  expect(saved.shotsApplied).toBe(true);
  const character = after.entities.find((entity: { id: string }) => entity.id === saved.materials.person1.entityId);
  expect(character.type).toBe("character");
  expect(after.relations.some((relation: { sourceId: string; targetId: string; type: string }) => relation.sourceId === character.id && relation.targetId === saved.proposal.segments[0].shotId && relation.type === "character_in_shot")).toBe(true);
  const shotsAfter = after.entities.filter((entity: { type: string }) => entity.type === "shot");
  expect(shotsAfter).toHaveLength(shotsBefore.length);
  expect(shotsAfter.map((entity: { id: string; properties: Record<string, unknown> }) => [entity.id, entity.properties.durationSeconds]).sort()).toEqual(shotsBefore.map((entity: { id: string; properties: Record<string, unknown> }) => [entity.id, entity.properties.durationSeconds]).sort());
  expect(requests).toHaveLength(2);
  expect(requests.every((request) => request.modality === "text" && request.budget.maxImages === 0 && request.budget.maxVideos === 0 && request.budget.maxAudio === 0)).toBe(true);
  await page.reload();
  await expect(page.locator("article.graph-script")).toBeVisible();
  await page.locator("article.graph-script").getByRole("button", { name: "打开剧本", exact: true }).click();
  await page.getByRole("dialog", { name: /^剧本编辑器/ }).getByRole("button", { name: "制作准备", exact: true }).click();
  const restored = page.getByRole("dialog", { name: "剧本制作准备", exact: true });
  await restored.getByRole("combobox").selectOption(note.id);
  await expect(restored.getByText("人物 · 已创建对象", { exact: true })).toBeVisible();
  expect(requests).toHaveLength(2);
});

test("重复分配原文的制作提案被确定性拒绝且不创建任何准备对象", async ({ page }) => {
  await transport(page, true);
  const { id, dialog } = await prepareProject(page);
  const before = await projectSnapshot(page, id);
  await dialog.getByRole("button", { name: "整理制作提案", exact: true }).click();
  await expect(dialog.getByRole("alert")).toContainText("遗漏或重复");
  const after = await projectSnapshot(page, id);
  expect(after.entities.filter((entity: { type: string }) => entity.type === "shot")).toHaveLength(before.entities.filter((entity: { type: string }) => entity.type === "shot").length);
  expect(after.entities.some((entity: { properties?: { tags?: string[] } }) => entity.properties?.tags?.includes("orafo:preparation"))).toBe(false);
});
