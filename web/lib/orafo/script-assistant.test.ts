import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Project } from "@/lib/studio";
import { api, OrafoApiError } from "./http";
import { parseScriptReply, requestScriptReply, type ScriptReplyInput } from "./script-assistant";
import { screenwriterBrief } from "./script-classification";
import type { RunRow } from "./runtime";

vi.mock("./http", async (importOriginal) => {
  const original = await importOriginal<typeof import("./http")>();
  return { ...original, api: { ...original.api, request: vi.fn() } };
});

const project: Project = {
  id: "11111111-1111-4111-8111-111111111111", title: "雨夜来信", kind: "agent", style: "电影写实", ratio: "16:9", prompt: "一个修复师在雨夜收到来信", cover: "", updatedAt: 0, favorite: false,
  script: { id: "44444444-4444-4444-8444-444444444441", title: "故事", prompt: "# 雨夜来信\n\n林岚独自守着修复室。", image: "", messages: [{ role: "user", text: "保留女主的修复师身份" }, { role: "agent", text: "已经记下。" }] },
  characters: [{ id: "44444444-4444-4444-8444-444444444442", title: "林岚", prompt: "三十岁的修复师，不知道寄信者是谁", image: "" }],
  scenes: [{ id: "44444444-4444-4444-8444-444444444443", title: "修复室", prompt: "旧楼三层，只有一扇窗", image: "" }],
  shots: [{ id: "44444444-4444-4444-8444-444444444444", title: "来信", prompt: "林岚在修复室拆开信封", image: "", duration: 5, movement: "固定", characters: ["44444444-4444-4444-8444-444444444442"], scenes: ["44444444-4444-4444-8444-444444444443"] }],
};
const answer = { reply: "可以先讨论这封信的来历。", document: null, issues: [] };
const request = vi.mocked(api.request);
let acceptedId = "";
const row = (patch: Partial<RunRow> = {}): RunRow => ({ id: acceptedId, state: "succeeded", planRevision: 3, modality: "text", goal: "", scope: { projectId: project.id, objectIds: [project.script.id] }, result: { text: JSON.stringify(answer) }, createdAt: "2026-10-15T00:00:00Z", updatedAt: "2026-10-15T00:00:00Z", ...patch });
const input = (patch: Partial<ScriptReplyInput> = {}): ScriptReplyInput => ({ project, instruction: "先聊聊这封信", mode: "screenwriter", section: "故事大纲", signal: new AbortController().signal, ...patch });
const postCalls = () => request.mock.calls.filter(([method, path]) => method === "POST" && path === "/runtime/runs");
const resumedId = "55555555-5555-4555-8555-555555555551";

beforeEach(() => {
  acceptedId = "";
  request.mockReset();
  request.mockImplementation((async (method: string, path: string, body?: unknown) => {
    if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
    if (method === "POST" && path === "/runtime/runs") acceptedId = (body as { id: string }).id;
    return row();
  }) as typeof api.request);
});

afterEach(() => vi.useRealTimers());

describe("parseScriptReply", () => {
  it("accepts strict conversational and full-document responses", () => {
    expect(parseScriptReply(JSON.stringify(answer))).toEqual(answer);
    const edited = { reply: "已调整开场。", document: "# 雨夜来信\n\n林岚先听到敲门声。\n", issues: [] };
    expect(parseScriptReply(JSON.stringify(edited))).toEqual(edited);
  });

  it("holds a proposed document whenever a continuity issue remains", () => {
    expect(parseScriptReply(JSON.stringify({ reply: "寄信者的身份有冲突。", document: "# 被拒绝的修改", issues: ["第二集与大纲对寄信者的身份描述相反。"] })))
      .toEqual({ reply: "寄信者的身份有冲突。", document: null, issues: ["第二集与大纲对寄信者的身份描述相反。"] });
  });

  it.each([
    "# 剧本\n这段 Markdown 不能被当作结构化结果。",
    "```json\n{}\n```",
    JSON.stringify({ ...answer, extra: "unexpected" }),
    JSON.stringify({ ...answer, document: " " }),
    JSON.stringify({ ...answer, reply: "" }),
    JSON.stringify({ ...answer, document: "字".repeat(24_001) }),
    JSON.stringify({ ...answer, issues: Array(21).fill("矛盾") }),
    JSON.stringify({ reply: "缺少 issues", document: null }),
  ])("rejects malformed or oversized output without exposing its contents", (raw) => {
    expect(() => parseScriptReply(raw)).toThrow("助手返回的内容无法核对，剧本没有改动，可以重试。");
  });
});

describe('node thread script binding', () => {
  it('stops before POST when the original Run journal cannot be persisted', async () => {
    const onRunPrepared = vi.fn(async () => { throw new Error('quota'); });
    await expect(requestScriptReply(input({ onRunPrepared }))).rejects.toMatchObject({ name: 'ScriptAssistantError' });
    expect(onRunPrepared).toHaveBeenCalledOnce(); expect(postCalls()).toEqual([]);
  });
  it('sends independent user instruction, creative metadata and decimal baseHead with the existing compiled goal', async () => {
    const threadId = '77777777-7777-4777-8777-777777777777', branchId = '88888888-8888-4888-8888-888888888888';
    request.mockImplementation((async (method, path, body) => {
      if (path === '/runtime/capabilities') return { capabilities: [{ id: 'text.generate', available: true }] };
      if (method === 'POST') acceptedId = (body as { id: string }).id;
      return { ...row(), scope: { projectId: project.id, branchId, objectIds: [project.script.id] }, nodeConversation: { threadId, turnId: acceptedId } };
    }) as typeof api.request);
    await requestScriptReply(input({ branchId, nodeConversation: { threadId, baseHead: '9007199254740993' }, instruction: '  先聊人物动机  ', mode: 'director', section: 'characters' }));
    expect(postCalls()[0][2]).toMatchObject({ branchId, nodeConversation: { threadId, baseHead: '9007199254740993', instruction: '  先聊人物动机  ', creativeMode: 'director', section: 'characters' } });
    expect((postCalls()[0][2] as { goal: string }).goal).toContain('[[script-assistant:v1]]');
  });

  it('recovers an admitted original Run with GET even when its instruction would now match local scoring', async () => {
    acceptedId = resumedId;
    await expect(requestScriptReply(input({ resumeId: resumedId, instruction: '给剧本评分', project: { ...project, script: { ...project.script, prompt: '长'.repeat(30000) } } }))).resolves.toEqual(answer);
    expect(request.mock.calls).toHaveLength(1); expect(request.mock.calls[0].slice(0, 2)).toEqual(['GET', `/runtime/runs/${resumedId}`]);
  });
});

describe("requestScriptReply", () => {
  it("writes a script from a one-sentence premise that itself contains a question", async () => {
    const premise = "他不知道为什么会回到故乡？";
    const document = "# 回乡\n\n## 背景设定\n沿海旧镇，轮渡停了三年。\n\n## 人物小传\n阿禾三十岁，带着一封没有署名的信。\n\n## 故事大纲\n阿禾在雨夜回到旧镇，发现信是父亲留下的。";
    const draft = { reply: "已按这句话写出大纲。", document, issues: [] };
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(draft) } }));
    const script = { ...project.script, prompt: premise };
    const result = await requestScriptReply(input({
      project: { ...project, prompt: premise, script },
      instruction: "请写一部原创剧本。先完成背景设定、人物小传和故事大纲。",
      task: "original",
      section: "outline",
    }));
    expect(result.document).toBe(document);
    const context = JSON.parse((postCalls()[0][2] as { goal: string }).goal.split("\n").at(-1)!);
    expect(context.allowsDocument).toBe(true);
    expect(context.document).toBe(premise);
  });

  it("tells an adaptation apart from an original script", async () => {
    await requestScriptReply(input({ instruction: "请把下面的故事改写成可拍摄剧本", task: "adaptation" }));
    expect(String((postCalls()[0][2] as { goal: string }).goal)).toContain("故事改编");
    await requestScriptReply(input({ instruction: "请写一部原创剧本", task: "original" }));
    expect(String((postCalls()[1][2] as { goal: string }).goal)).toContain("原创剧本");
  });

  it("records the prepared id before an unsettled create request and the started id only after admission", async () => {
    let accept!: (run: RunRow) => void;
    const created = new Promise<RunRow>(resolve => { accept = resolve; });
    const order: string[] = [];
    const onRunPrepared = vi.fn(() => { order.push("prepared"); });
    const onRunStarted = vi.fn(() => { order.push("started"); });
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (method === "POST" && path === "/runtime/runs") { acceptedId = (body as { id: string }).id; order.push("post"); return created; }
      return row();
    }) as typeof api.request);
    const pending = requestScriptReply(input({ onRunPrepared, onRunStarted }));
    await vi.waitFor(() => expect(postCalls()).toHaveLength(1));
    expect(onRunPrepared).toHaveBeenCalledExactlyOnceWith(acceptedId);
    expect(onRunStarted).not.toHaveBeenCalled();
    expect(order).toEqual(["prepared", "post"]);
    accept(row());
    await expect(pending).resolves.toEqual(answer);
    expect(order).toEqual(["prepared", "post", "started"]);
  });

  it.each([400, 401, 403, 404, 409, 422])("marks only a definite HTTP %s creation rejection as rejected", async status => {
    const onRunPrepared = vi.fn();
    const onRunRejected = vi.fn(() => { throw new Error("record callback failed"); });
    const onRunStarted = vi.fn();
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockRejectedValueOnce(new OrafoApiError(status, { code: "REQUEST_INVALID", message: "private detail" }));
    await expect(requestScriptReply(input({ onRunPrepared, onRunRejected, onRunStarted }))).rejects.toMatchObject({ name: "ScriptAssistantError" });
    const id = (postCalls()[0][2] as { id: string }).id;
    expect(onRunPrepared).toHaveBeenCalledExactlyOnceWith(id);
    expect(onRunRejected).toHaveBeenCalledExactlyOnceWith(id);
    expect(onRunStarted).not.toHaveBeenCalled();
    expect(postCalls()).toHaveLength(1);
  });

  it.each([0, 500, 502, 503])("keeps a prepared id after an uncertain HTTP %s create outcome without resubmitting", async status => {
    const onRunPrepared = vi.fn(async () => undefined);
    const onRunRejected = vi.fn();
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockRejectedValueOnce(new OrafoApiError(status, { code: status ? "UPSTREAM_ERROR" : "network", message: "private detail" }));
    await expect(requestScriptReply(input({ onRunPrepared, onRunRejected }))).rejects.toMatchObject({ name: "ScriptAssistantError" });
    expect(onRunPrepared).toHaveBeenCalledExactlyOnceWith((postCalls()[0][2] as { id: string }).id);
    expect(onRunRejected).not.toHaveBeenCalled();
    expect(postCalls()).toHaveLength(1);
  });

  it("does not reject an accepted run when its result fails parsing", async () => {
    const onRunRejected = vi.fn();
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: "invalid JSON" } }));
    await expect(requestScriptReply(input({ onRunRejected }))).rejects.toThrow("助手返回的内容无法核对");
    expect(onRunRejected).not.toHaveBeenCalled();
    expect(postCalls()).toHaveLength(1);
  });

  it("notifies the accepted run id without letting a persistence hook interrupt the run", async () => {
    const onRunStarted = vi.fn(() => { throw new Error("local persistence unavailable"); });
    await expect(requestScriptReply(input({ onRunStarted }))).resolves.toEqual(answer);
    expect(onRunStarted).toHaveBeenCalledExactlyOnceWith(acceptedId);
    expect(postCalls()).toHaveLength(1);
  });

  it("resumes a successful text run by GET without checking capabilities or creating a run", async () => {
    const original = "# 雨夜来信\n\n## 故事大纲\n林岚在雨夜收到来信。";
    const edited = { reply: "已修改大纲。", document: `${original}\n来信带来新的线索。`, issues: [] };
    request.mockResolvedValueOnce(row({ id: resumedId, result: { text: JSON.stringify(edited) } }));
    const onRunStarted = vi.fn();
    const onRunPrepared = vi.fn();
    const onRunRejected = vi.fn();
    await expect(requestScriptReply(input({ project: { ...project, script: { ...project.script, prompt: original } }, instruction: "修改大纲", section: "outline", resumeId: resumedId, onRunStarted, onRunPrepared, onRunRejected }))).resolves.toEqual(edited);
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${resumedId}`]]);
    expect(onRunStarted).not.toHaveBeenCalled();
    expect(onRunPrepared).not.toHaveBeenCalled();
    expect(onRunRejected).not.toHaveBeenCalled();
  });

  it("keeps a resumed discussion conversational even if its saved output includes a document", async () => {
    const original = "# 雨夜来信\n\n## 故事大纲\n林岚在雨夜收到来信。";
    const unsolicited = { reply: "可以讨论来信的时机。", document: `${original}\n林岚决定离开旧城。`, issues: [] };
    request.mockResolvedValueOnce(row({ id: resumedId, result: { text: JSON.stringify(unsolicited) } }));
    await expect(requestScriptReply(input({ project: { ...project, script: { ...project.script, prompt: original } }, instruction: "先讨论，不要修改大纲", section: "outline", resumeId: resumedId }))).resolves.toEqual({ ...unsolicited, document: null });
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${resumedId}`]]);
  });

  it("still protects unselected sections when recovering a successful saved draft", async () => {
    const original = "# 雨夜来信\n\n## 背景设定\n旧城雨季。\n\n## 故事大纲\n林岚收到来信。";
    request.mockResolvedValueOnce(row({ id: resumedId, result: { text: JSON.stringify({ reply: "已修改。", document: original.replace("旧城雨季。", "未来太空城。"), issues: [] }) } }));
    const result = await requestScriptReply(input({ project: { ...project, script: { ...project.script, prompt: original } }, instruction: "修改大纲", section: "outline", resumeId: resumedId }));
    expect(result.document).toBeNull();
    expect(result.issues.join(" ")).toContain("背景设定");
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${resumedId}`]]);
  });

  it.each([
    { scope: { projectId: "another-project", objectIds: [project.script.id] } },
    { scope: { projectId: project.id, objectIds: [project.shots[0].id] } },
    { scope: { projectId: project.id, objectIds: [project.script.id, project.shots[0].id] } },
    { scope: { projectId: project.id } },
    { modality: "image" },
    { id: "55555555-5555-4555-8555-555555555552" },
  ])("refuses a saved run outside the current script's exact text scope: %j", async (patch) => {
    request.mockResolvedValueOnce(row({ id: resumedId, ...patch }));
    await expect(requestScriptReply(input({ resumeId: resumedId }))).rejects.toThrow("这条文字创作记录与当前剧本不一致，已保留原稿。");
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${resumedId}`]]);
  });

  it("uses one ordinary text run attached to the existing script and preserves full canon", async () => {
    await expect(requestScriptReply(input())).resolves.toEqual(answer);
    const body = postCalls()[0][2] as Record<string, unknown>;
    expect(body).toMatchObject({ projectId: project.id, targetObjectId: project.script.id, modality: "text", mode: "delegate", budget: { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 0, maxOutputTokens: 12_000 } });
    expect(body).not.toHaveProperty("skillRef");
    expect(body).not.toHaveProperty("methodSelection");
    const goal = body.goal as string;
    const context = JSON.parse(goal.split("\n").at(-1)!);
    expect(context.document).toBe(project.script.prompt);
    expect(context.recentMessages).toEqual(project.script.messages);
    expect(context.characters[0].name).toBe("林岚");
    expect(context.scenes[0].name).toBe("修复室");
    expect(context.shots[0].characters).toEqual(["林岚"]);
    expect(goal).toContain("伏笔与回收");
    expect(goal).toContain("其他未选章节须与当前稿按既有章节切分核对一致");
    expect(goal).not.toContain("逐字保留");
    expect(postCalls()).toHaveLength(1);
  });

  it("polls the run and reads result.text without selecting its candidate", async () => {
    vi.useFakeTimers();
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (method === "POST") { acceptedId = (body as { id: string }).id; return row({ state: "queued", result: null }); }
      return row({ result: { text: JSON.stringify(answer), artifactRefs: ["take:unselected"] } });
    }) as typeof api.request);
    const pending = requestScriptReply(input());
    await vi.advanceTimersByTimeAsync(500);
    await expect(pending).resolves.toEqual(answer);
    expect(request.mock.calls.map(([method, path]) => [method, path])).toEqual([
      ["GET", "/runtime/capabilities"], ["POST", "/runtime/runs"], ["GET", `/runtime/runs/${acceptedId}`],
    ]);
  });

  it("keeps general creative mode as text planning across media", async () => {
    await requestScriptReply(input({ mode: "general", instruction: "规划这段故事的图片、视频和旁白" }));
    expect((postCalls()[0][2] as { goal: string }).goal).toContain("不能调用媒体生成");
    expect(postCalls()).toHaveLength(1);
    expect(postCalls()[0][2]).toMatchObject({ modality: "text", budget: { maxImages: 0, maxAudio: 0, maxVideos: 0 } });
  });

  it.each([
    "先聊聊这个故事的开场",
    "先讨论大纲，不要修改文稿",
    "分析故事大纲的问题",
    "你觉得怎样修改大纲更好？",
    "先不要起草，只解释人物动机",
    "先阅读当前画布内容，帮我梳理接下来可以推进的创作方向。",
    "先讨论如何建立人物、背景和故事大纲，不写文稿",
    "Explain how to revise the opening",
  ])("holds an unsolicited full document during discussion: %s", async (instruction) => {
    const original = "# 雨夜来信\n\n## 故事大纲\n林岚在雨夜收到来信。";
    const unsolicited = { reply: "可以讨论信件抵达的时机。", document: original.replace("在雨夜收到来信", "第二天离开旧城"), issues: [] };
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(unsolicited) } }));
    const result = await requestScriptReply(input({ project: { ...project, script: { ...project.script, prompt: original } }, instruction, section: "outline" }));
    expect(result).toEqual({ ...unsolicited, document: null });
    const context = JSON.parse((postCalls()[0][2] as { goal: string }).goal.split("\n").at(-1)!);
    expect(context.allowsDocument).toBe(false);
    expect(request.mock.calls.some(([, path]) => path.includes("commands"))).toBe(false);
  });

  it.each(["写第一个转折", "按现有想法建立故事大纲、人物小传和背景设定", "请核对停航时间与父亲到达时间，再修订故事"])("still accepts an explicitly requested draft in the selected section: %s", async (instruction) => {
    const original = "# 雨夜来信\n\n## 故事大纲\n林岚在雨夜收到来信。";
    const draft = { reply: "已起草转折。", document: `${original}\n信中夹着失踪老师的手稿碎片。`, issues: [] };
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(draft) } }));
    await expect(requestScriptReply(input({ project: { ...project, script: { ...project.script, prompt: original } }, instruction, section: "outline" }))).resolves.toEqual(draft);
    const context = JSON.parse((postCalls()[0][2] as { goal: string }).goal.split("\n").at(-1)!);
    expect(context.allowsDocument).toBe(true);
  });

  it("allows revisions inside the selected section and its own subheadings", async () => {
    const original = "# 雨夜来信\n\n## 背景设定\n旧城雨季。\n\n## 故事大纲\n来信抵达。\n\n### 开端\n林岚开门。\n\n## 人物小传\n林岚是修复师。";
    const document = original.replace("来信抵达。", "来信夹在老师的书里抵达。").replace("林岚开门。", "林岚先辨认信上的字迹。");
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify({ reply: "已调整大纲。", document, issues: [] }) } }));
    const result = await requestScriptReply(input({ project: { ...project, script: { ...project.script, prompt: original } }, instruction: "修改大纲的开端", section: "outline" }));
    expect(result.document).toBe(document);
    expect(result.issues).toEqual([]);
  });

  it.each(["change", "delete", "add"])("holds a proposal that attempts to %s an unrelated section", async (action) => {
    const original = "# 雨夜来信\n\n## 背景设定\n旧城雨季。\n\n## 故事大纲\n来信抵达。\n\n## 人物小传\n林岚是修复师。";
    const document = action === "change" ? original.replace("林岚是修复师。", "林岚是侦探。") : action === "delete" ? original.replace("\n\n## 人物小传\n林岚是修复师。", "") : `${original}\n\n## 道具设计\n一把红伞。`;
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify({ reply: "已调整。", document, issues: [] }) } }));
    const result = await requestScriptReply(input({ project: { ...project, script: { ...project.script, prompt: original } }, instruction: "只修改大纲", section: "故事大纲" }));
    expect(result.document).toBeNull();
    expect(result.issues.length).toBeGreaterThan(0);
    expect(project.script.prompt).not.toBe(document);
  });

  it("does not treat CRLF-only unselected edits as chapter-split mismatches, and goal omits 逐字", async () => {
    // Same object+version manuscript; unselected 背景设定 differs only by CRLF→LF.
    // documentSegments rewrites line endings before compare, so the guard accepts.
    // Goal copy must therefore not promise character-verbatim 逐字 for those chapters.
    const original = "# 雨夜来信\r\n\r\n## 背景设定\r\n旧城雨季。\r\n\r\n## 故事大纲\r\n来信抵达。";
    const document = "# 雨夜来信\n\n## 背景设定\n旧城雨季。\n\n## 故事大纲\n来信已改写。";
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify({ reply: "已改大纲。", document, issues: [] }) } }));
    const result = await requestScriptReply(input({ project: { ...project, script: { ...project.script, prompt: original } }, instruction: "只修改大纲", section: "故事大纲" }));
    expect(result.document).toBe(document);
    expect(result.issues).toEqual([]);
    const goal = (postCalls()[0][2] as { goal: string }).goal;
    expect(goal).toContain("其他未选章节须与当前稿按既有章节切分核对一致");
    expect(goal).not.toMatch(/其他章节逐字|逐字保留/);
  });

  it("protects a different canonical section even if nested below the selected heading", async () => {
    const original = "# 故事大纲\n开头发生在雨夜。\n\n## 背景设定\n普通现实世界。\n\n## 人物小传\n林岚是修复师。";
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify({ reply: "已修改。", document: original.replace("普通现实世界。", "可以穿越时间。"), issues: [] }) } }));
    const result = await requestScriptReply(input({ project: { ...project, script: { ...project.script, prompt: original } }, instruction: "修改故事大纲", section: "故事大纲" }));
    expect(result.document).toBeNull();
    expect(result.issues.join(" ")).toContain("背景设定");
  });

  it("recognizes pasted heading aliases when protecting the selected section", async () => {
    const original = "# 雨夜来信\n\n## 世界观\n旧城雨季。\n\n## 人物设定\n林岚是修复师。\n\n## 故事简述\n来信抵达。";
    const document = original.replace("林岚是修复师。", "林岚是三十岁的修复师，擅长辨认纸张。");
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify({ reply: "已补充人物。", document, issues: [] }) } }));
    const result = await requestScriptReply(input({ project: { ...project, script: { ...project.script, prompt: original } }, instruction: "补充人物职业细节", section: "characters" }));
    expect(result.document).toBe(document);
    expect(result.issues).toEqual([]);
  });

  it("sends a category brief instead of stopping at the episode gate", async () => {
    const brief = screenwriterBrief("female-relation", ["甜宠"]);
    const empty = { ...project, script: { ...project.script, prompt: "" } };
    await requestScriptReply(input({ project: empty, instruction: brief ?? "", section: "outline", task: "original" }));
    expect(postCalls()).toHaveLength(1);
    const goal = (postCalls()[0]?.[2] as { goal?: string } | undefined)?.goal ?? "";
    expect(goal).toContain('"allowsDocument":true');
  });

  it("does not treat a same-sentence refusal to write episodes as an episode draft", async () => {
    const empty = { ...project, script: { ...project.script, prompt: "" } };
    await requestScriptReply(input({ project: empty, instruction: "请写故事大纲。不要写分集剧本。", section: "outline" }));
    expect(postCalls()).toHaveLength(1);
  });

  it("stops episode drafting before spending tokens when prerequisite sections are missing", async () => {
    const reply = await requestScriptReply(input({ instruction: "起草第一集正文", section: "分集剧本" }));
    expect(reply.document).toBeNull();
    expect(reply.issues).toHaveLength(3);
    expect(reply.issues.join(" ")).toContain("人物小传");
    expect(request).not.toHaveBeenCalled();
  });

  it("requires substantial section content and ignores placeholder headings", async () => {
    const bare = { ...project, script: { ...project.script, prompt: "# 故事\n## 背景设定\n待补充\n## 人物小传\nTODO\n## 故事大纲\nTBD" } };
    expect((await requestScriptReply(input({ project: bare, instruction: "写第一集", section: "第一集" }))).issues).toHaveLength(3);
    expect(request).not.toHaveBeenCalled();
  });

  it("allows episode drafting with established setting, personas and outline", async () => {
    const canon = ["# 雨夜来信", "## 背景设定", "故事发生在临江旧城的雨季，修复室位于一座即将拆迁的旧楼三层，信件只能通过楼下的老信箱送达，城市的规则与现实一致。", "## 人物小传", "林岚是一名三十岁的修复师，她希望找到失踪老师留下的手稿，同时害怕再次失去信任。她习惯先核对纸张年代，再判断一封信是否可信。", "## 故事大纲", "第一集林岚收到一封没有署名的信，并在信封里发现老师手稿的碎片。第二集她循着水印找到旧印刷厂，确认寄信者希望她修复完整手稿。"].join("\n\n");
    await expect(requestScriptReply(input({ project: { ...project, script: { ...project.script, prompt: canon } }, instruction: "起草第一集正文", section: "分集剧本" }))).resolves.toEqual(answer);
    expect(postCalls()).toHaveLength(1);
  });

  it("still allows discussion of episodes before the prerequisites exist", async () => {
    await expect(requestScriptReply(input({ instruction: "先讨论分集结构怎么安排", section: "分集剧本" }))).resolves.toEqual(answer);
    expect(postCalls()).toHaveLength(1);
  });

  it("does not let a remembered episode tab block general cross-media creation", async () => {
    await expect(requestScriptReply(input({ instruction: "写一段海报文案", mode: "general", section: "episodes" }))).resolves.toEqual(answer);
    expect(postCalls()).toHaveLength(1);
    const result = await requestScriptReply(input({ instruction: "写第一集正文", mode: "general", section: "episodes" }));
    expect(result.document).toBeNull();
    expect(result.issues).toHaveLength(3);
    expect(postCalls()).toHaveLength(1);
  });

  it("rejects oversized UTF-8 context without silently trimming canon", async () => {
    const large = { ...project, script: { ...project.script, prompt: "汉".repeat(11_000) } };
    await expect(requestScriptReply(input({ project: large }))).rejects.toThrow("剧本和对话内容超出本次处理范围，请缩短内容或分成独立项目后重试。");
    expect(request).not.toHaveBeenCalled();
  });

  it("does not dispatch when the signal is already aborted or text capability is absent", async () => {
    const controller = new AbortController();
    controller.abort();
    await expect(requestScriptReply(input({ signal: controller.signal }))).rejects.toMatchObject({ name: "AbortError" });
    expect(request).not.toHaveBeenCalled();
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: false }] });
    await expect(requestScriptReply(input())).rejects.toThrow("文字模型还没有配置，在 backend/.env.local 填好文本生成相关配置后重新运行 npm run dev。");
    expect(postCalls()).toHaveLength(0);
  });

  it("cancels the original run with its current plan revision when aborted while polling", async () => {
    vi.useFakeTimers();
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (path.endsWith("/inputs")) return { receipt: "accepted" };
      if (method === "POST") acceptedId = (body as { id: string }).id;
      return row({ state: "running", result: null });
    }) as typeof api.request);
    const controller = new AbortController();
    const pending = requestScriptReply(input({ signal: controller.signal }));
    const rejected = expect(pending).rejects.toMatchObject({ name: "AbortError" });
    await vi.advanceTimersByTimeAsync(0);
    controller.abort();
    await rejected;
    const cancel = request.mock.calls.find(([, path]) => path.endsWith("/inputs"));
    expect(cancel).toEqual(["POST", `/runtime/runs/${acceptedId}/inputs`, { messageId: expect.any(String), kind: "cancel", expectedPlanRevision: 3 }]);
    expect(postCalls()).toHaveLength(1);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("waits for admission before cancelling an abort during the create request", async () => {
    let accept!: (run: RunRow) => void;
    const created = new Promise<RunRow>((resolve) => { accept = resolve; });
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (path.endsWith("/inputs")) return { receipt: "accepted" };
      if (method === "POST") { acceptedId = (body as { id: string }).id; return created; }
      return row();
    }) as typeof api.request);
    const controller = new AbortController();
    const pending = requestScriptReply(input({ signal: controller.signal }));
    const rejected = expect(pending).rejects.toMatchObject({ name: "AbortError" });
    await vi.waitFor(() => expect(postCalls()).toHaveLength(1));
    controller.abort();
    expect(request.mock.calls.some(([, path]) => path.endsWith("/inputs"))).toBe(false);
    accept(row({ state: "queued", planRevision: 1, result: null }));
    await rejected;
    expect(request.mock.calls.find(([, path]) => path.endsWith("/inputs"))?.[2]).toMatchObject({ expectedPlanRevision: 1, kind: "cancel" });
  });

  it("reports cancellation failure instead of falsely confirming cancellation", async () => {
    vi.useFakeTimers();
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (path.endsWith("/inputs")) throw new Error("http://private-provider.example/token=secret");
      if (method === "POST") acceptedId = (body as { id: string }).id;
      return row({ state: "running", result: null });
    }) as typeof api.request);
    const controller = new AbortController();
    const pending = requestScriptReply(input({ signal: controller.signal }));
    const rejected = expect(pending).rejects.toThrow("取消没有发出，可以再试一次");
    await vi.advanceTimersByTimeAsync(0);
    controller.abort();
    await rejected;
  });

  it("scores the current script without calling the model", async () => {
    const result = await requestScriptReply(input({
      instruction: "给这份剧本打分，摸清受众爽点，给改进建议",
      project: {
        ...project,
        script: {
          ...project.script,
          prompt: "# 远嫁\n\n## 故事大纲\n林婉怡远嫁八年。婆婆说给娘家一百块。她把一百块推回桌上，否则就继续当王家的人。\n\n## 人物小传\n林婉怡三十二岁，要在弟弟婚礼前回到父亲身边，婆婆用一百块给她的娘家定价。\n",
        },
      },
    }));
    expect(result.document).toBeNull();
    expect(result.reply).toContain("被婚约或亲缘定过价");
    expect(result.reply).toContain("可拍检查");
    expect(postCalls()).toHaveLength(0);
  });

  it("does not ask the model to film a script that has no outline or characters", async () => {
    const result = await requestScriptReply(input({
      mode: "general",
      instruction: "根据当前剧本做画面",
      project: { ...project, script: { ...project.script, prompt: "# 只有标题" } },
    }));
    expect(result.document).toBeNull();
    expect(result.issues[0]).toContain("故事大纲和人物小传");
    expect(postCalls()).toHaveLength(0);
  });

  it("does not leak provider messages or retry an unknown outcome", async () => {
    request.mockRejectedValueOnce(new OrafoApiError(400, { code: "PROVIDER_OUTCOME_UNKNOWN", message: "http://private-provider.example/key=secret" }));
    await expect(requestScriptReply(input())).rejects.toThrow("模型没有明确回应，结果未知。为避免重复计费没有自动重试，请在文字创作记录中查询原任务。");
    expect(postCalls()).toHaveLength(0);
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ state: "failed", reason: "PROVIDER_NOT_CONFIGURED: http://private-provider.example/key=secret" }));
    await expect(requestScriptReply(input())).rejects.toThrow("文字模型还没有配置，在 backend/.env.local 填好文本生成相关配置后重新运行 npm run dev。");
    expect(postCalls()).toHaveLength(1);
  });
});
