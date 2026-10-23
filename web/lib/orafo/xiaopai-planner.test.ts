import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Project } from "@/lib/studio";
import { api, OrafoApiError } from "./http";
import type { RunRow } from "./runtime";
import { requestXiaopaiReply, type XiaopaiPlannerInput } from "./xiaopai-planner";
import type { XiaopaiContext, XiaopaiReply } from "./xiaopai-protocol";

vi.mock("./http", async (importOriginal) => {
  const original = await importOriginal<typeof import("./http")>();
  return { ...original, api: { ...original.api, request: vi.fn() } };
});
const project: Project = {
  id: "11111111-1111-4111-8111-111111111111", title: "雨夜来信", kind: "agent", style: "电影写实", ratio: "16:9", prompt: "收到来信", cover: "", updatedAt: 0, favorite: false,
  script: { id: "44444444-4444-4444-8444-444444444441", title: "故事", prompt: "林岚不知道寄信者的身份", image: "", messages: [{ role: "agent", text: "不应把另一套剧本聊天混入" }] },
  characters: [], scenes: [],
  shots: [{ id: "44444444-4444-4444-8444-444444444444", title: "来信", prompt: "雨夜拆信", image: "/api/private-image", takeId: "adopted-take", duration: 5, movement: "固定" }],
};
const context: XiaopaiContext = { page: "editor", project, selectedId: project.shots[0].id, projects: [{ id: project.id, title: project.title }], candidateIds: { [project.shots[0].id]: ["take-a"] }, runIds: ["run-a"] };
const posterContext: XiaopaiContext = {
  ...context, project: { ...project, shots: [{ ...project.shots[0], kind: "poster" }] },
  posterEditor: { projectId: project.id, cardId: project.shots[0].id, revision: "poster-session:7", selection: { projectId: project.id, cardId: project.shots[0].id, layerId: "headline", ratio: null, text: "  海边来信\n等一个答复  ", revision: "poster-session:7" } },
};
const posterReply: XiaopaiReply = { reply: "请审阅这段文字，尚未应用。", steps: [], proposal: { kind: "poster_text", cardId: project.shots[0].id, layerId: "headline", text: "  等风来\n也等你来信  " }, issues: [] };
const layoutContext: XiaopaiContext = { ...posterContext, posterEditor: { ...posterContext.posterEditor!, layoutSource: {
  projectId: project.id, cardId: project.shots[0].id, revision: "poster-session:7", ratio: null, width: 1080, height: 1080, background: "#141414", selectedLayerId: "headline",
  layers: [{ id: "headline", type: "text", x: 80, y: 100, width: 900, height: 200, text: "当前本地标题", fontSize: 72 }, { id: "block", type: "rect", x: 80, y: 700, width: 300, height: 100, color: "#333333" }],
} } };
const layoutReply: XiaopaiReply = { reply: "请审阅排版，尚未应用。", steps: [], proposal: { kind: "poster_layout", cardId: project.shots[0].id, changes: [{ layerId: "headline", patch: { fontSize: 64, textAlign: "center" } }, { layerId: "block", patch: { color: "#aabbcc" } }], background: "#223344" }, issues: [] };
const answer: XiaopaiReply = { reply: "可以先定位这一镜。", steps: [{ action: "select_card", cardId: project.shots[0].id }], proposal: null, issues: [] };
const request = vi.mocked(api.request);
let acceptedId = "";
const row = (patch: Partial<RunRow> = {}): RunRow => ({ id: acceptedId, state: "succeeded", planRevision: 3, modality: "text", goal: "", scope: { projectId: project.id, objectIds: [project.shots[0].id] }, result: { text: JSON.stringify(answer) }, createdAt: "2026-10-15T00:00:00Z", updatedAt: "2026-10-15T00:00:00Z", ...patch });
const input = (patch: Partial<XiaopaiPlannerInput> = {}): XiaopaiPlannerInput => ({ context, instruction: "先帮我看看这一镜的描述", messages: [], signal: new AbortController().signal, ...patch });
const posts = () => request.mock.calls.filter(([method, path]) => method === "POST" && path === "/runtime/runs");

describe("poster placement wording", () => {
  it.each(["把标题放在中间，正文放在下面", "把标题挪到上方", "把色块摆在底部"])("allows a visual proposal for %s", async (instruction) => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(layoutReply) } }));
    await expect(requestXiaopaiReply(input({ context: layoutContext, instruction }))).resolves.toEqual(layoutReply);
    const sent = JSON.parse((posts()[0][2] as { goal: string }).goal.split("\n").at(-1)!);
    expect(sent).toMatchObject({ allowsPosterTextProposal: false, allowsPosterLayoutProposal: true });
  });
  it.each(["不要把标题放在中间", "先讨论把标题挪到上方", "你觉得把色块摆在底部合适吗"])("keeps a discussion or refusal free of proposals: %s", async (instruction) => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(layoutReply) } }));
    await expect(requestXiaopaiReply(input({ context: layoutContext, instruction }))).resolves.toMatchObject({ proposal: null });
  });
});

beforeEach(() => {
  request.mockReset(); acceptedId = "";
  request.mockImplementation((async (method: string, path: string, body?: unknown) => {
    if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
    if (method === "POST" && path === "/runtime/runs") acceptedId = (body as { id: string }).id;
    return row();
  }) as typeof api.request);
});
afterEach(() => vi.useRealTimers());

describe("xiaopai ordinary Go text planner", () => {
  it('binds the poster request to its original durable thread and keeps model context at eight messages', async () => {
    const threadId = '33333333-3333-4333-8333-333333333333', branchId = '55555555-5555-4555-8555-555555555555';
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === '/runtime/capabilities') return { capabilities: [{ id: 'text.generate', available: true }] };
      if (method === 'POST') { acceptedId = (body as { id: string }).id; return { ...row({ result: { text: JSON.stringify(posterReply) } }), scope: { projectId: project.id, branchId, objectIds: [project.shots[0].id] }, nodeConversation: { threadId, turnId: acceptedId } }; }
      throw new Error('unexpected request');
    }) as typeof api.request);
    const onRunCreated = vi.fn(async (_id: string) => undefined), onRunAccepted = vi.fn(), messages = Array.from({ length: 11 }, (_, i) => ({ role: 'user' as const, text: `历史${i}` }));
    await expect(requestXiaopaiReply(input({ context: posterContext, instruction: '润色当前文字', messages, branchId, nodeConversation: { threadId, baseHead: '19' }, onRunCreated, onRunAccepted }))).resolves.toEqual(posterReply);
    const call = posts()[0], body = call[2] as { id: string; goal: string };
    expect(body).toMatchObject({ branchId, nodeConversation: { threadId, baseHead: '19', instruction: '润色当前文字', creativeMode: 'general', section: 'poster' } });
    expect(JSON.parse(body.goal.split('\n').at(-1)!).recentMessages).toEqual(messages.slice(-8));
    expect(onRunCreated).toHaveBeenCalledWith(body.id); expect(call[4]).toEqual({ keepalive: true });
    expect(onRunAccepted).toHaveBeenCalledWith(body.id); expect(onRunCreated.mock.invocationCallOrder[0]).toBeLessThan(onRunAccepted.mock.invocationCallOrder[0]);
  });

  it('rejects a poster response bound to another thread without creating a replacement request', async () => {
    const threadId = '33333333-3333-4333-8333-333333333333', branchId = '55555555-5555-4555-8555-555555555555';
    request.mockResolvedValueOnce({ capabilities: [{ id: 'text.generate', available: true }] }).mockResolvedValueOnce({ ...row(), nodeConversation: { threadId: 'another-thread', turnId: acceptedId } });
    const onRunAccepted = vi.fn();
    await expect(requestXiaopaiReply(input({ context: posterContext, branchId, nodeConversation: { threadId, baseHead: '0' }, onRunAccepted }))).rejects.toThrow('原图文任务与对话范围无法核对');
    expect(onRunAccepted).not.toHaveBeenCalled();
    expect(posts()).toHaveLength(1);
  });
  it('acknowledges saved poster input even when its already admitted model Run fails', async () => {
    const onRunAccepted = vi.fn();
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === '/runtime/capabilities') return { capabilities: [{ id: 'text.generate', available: true }] };
      if (method === 'POST') acceptedId = (body as { id: string }).id;
      return row({ state: 'failed', reason: 'PROVIDER_RESPONSE_INVALID' });
    }) as typeof api.request);
    await expect(requestXiaopaiReply(input({ context: posterContext, onRunAccepted }))).rejects.toThrow();
    expect(onRunAccepted).toHaveBeenCalledWith(acceptedId); expect(posts()).toHaveLength(1);
  });

  it('clears a prepared poster pointer only after a definite admission refusal', async () => {
    const onRunRejected = vi.fn(); request.mockResolvedValueOnce({ capabilities: [{ id: 'text.generate', available: true }] }).mockRejectedValueOnce(new OrafoApiError(409, { code: 'NODE_CONVERSATION_HEAD_CONFLICT', message: 'conflict' }));
    await expect(requestXiaopaiReply(input({ context: posterContext, onRunRejected }))).rejects.toThrow(); expect(onRunRejected).toHaveBeenCalledTimes(1); expect(posts()).toHaveLength(1);
  });

  it("persists the original run id before admission and refuses dispatch when the journal fails", async () => {
    const onRunCreated = vi.fn(async (_id: string) => { throw new Error("journal unavailable"); });
    await expect(requestXiaopaiReply(input({ onRunCreated }))).rejects.toThrow();
    expect(onRunCreated).toHaveBeenCalledTimes(1);
    expect(onRunCreated.mock.calls[0][0]).toMatch(/^[0-9a-f-]{36}$/);
    expect(posts()).toHaveLength(0);
  });

  it("waits for the journal receipt and respects stop before sending a model request", async () => {
    const controller = new AbortController();
    await expect(requestXiaopaiReply(input({ signal: controller.signal, onRunCreated: async () => { expect(posts()).toHaveLength(0); controller.abort(); } }))).rejects.toMatchObject({ name: "AbortError" });
    expect(posts()).toHaveLength(0);
  });

  it("uses one existing target and a text-only budget, with no business writes", async () => {
    await expect(requestXiaopaiReply(input())).resolves.toEqual(answer);
    const body = posts()[0][2] as { goal: string };
    expect(body).toMatchObject({ projectId: project.id, targetObjectId: project.shots[0].id, modality: "text", mode: "delegate", budget: { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 0 } });
    expect(body.goal).toContain("[[xiaopai-assistant:v1]]");
    expect(body.goal).toContain("林岚不知道寄信者的身份");
    expect(body.goal).not.toContain("不应把另一套剧本聊天混入");
    expect(body.goal).not.toContain("/api/private-image");
    expect(body).not.toHaveProperty("skillRef");
    expect(body).not.toHaveProperty("referenceAssetIds");
    expect(request.mock.calls.some(([, path]) => path.includes("commands"))).toBe(false);
    expect(posts()).toHaveLength(1);
  });

  it("binds an existing script when no card is selected", async () => {
    await requestXiaopaiReply(input({ context: { ...context, selectedId: undefined } }));
    expect(posts()[0][2]).toMatchObject({ targetObjectId: project.script.id });
  });

  it.each([
    { page: "home", projects: [] } as XiaopaiContext,
    { ...context, selectedId: "virtual-card" },
    { ...context, selectedId: "44444444-4444-4444-8444-444444444499" },
    { ...context, project: { ...project, id: "virtual-project" } },
  ])("rejects missing or illegal scope before any network request %#", async (scope) => {
    await expect(requestXiaopaiReply(input({ context: scope }))).rejects.toThrow("请先打开一个已保存的项目");
    expect(request).not.toHaveBeenCalled();
  });

  it("refuses unavailable text capability without attempting a model run", async () => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: false }, { id: "image.generate", available: true }] });
    await expect(requestXiaopaiReply(input())).rejects.toThrow("文字模型还没有配置");
    expect(posts()).toHaveLength(0);
  });

  it("rejects oversized UTF-8 canon before dispatch rather than truncating it", async () => {
    const large = { ...context, project: { ...project, script: { ...project.script, prompt: "汉".repeat(11_000) } } };
    await expect(requestXiaopaiReply(input({ context: large }))).rejects.toThrow("当前卡、剧本或对话超出本次处理范围");
    expect(request).not.toHaveBeenCalled();
  });

  it("uses only the documented last twelve complete messages", async () => {
    const messages = Array.from({ length: 14 }, (_, number) => ({ role: "user" as const, text: `消息-${number}` }));
    await requestXiaopaiReply(input({ messages }));
    const body = posts()[0][2] as { goal: string };
    const sent = JSON.parse(body.goal.split("\n").at(-1)!);
    expect(sent.recentMessages).toEqual(messages.slice(-12));
  });

  it("projects only id/title for the current or explicitly named project and excludes other project content", async () => {
    // A real Project[] is structurally assignable to the small directory type.
    // Do not let those extra fields become provider context by accident.
    const detailedProjects = [
      { ...project, prompt: "CURRENT-DIRECTORY-ONLY-SECRET", image: "https://private.invalid/current?token=secret" },
      { ...project, id: "named-project", title: "晨雾项目", prompt: "NAMED-PROJECT-PRIVATE-PROMPT", image: "https://private.invalid/named?token=secret", script: { ...project.script, prompt: "NAMED-PROJECT-PRIVATE-SCRIPT" } },
      { ...project, id: "unrelated-project", title: "完全无关的隐私项目", prompt: "OTHER-PROJECT-PRIVATE-PROMPT", image: "https://private.invalid/other?token=secret" },
    ];
    await requestXiaopaiReply(input({ context: { ...context, projects: detailedProjects }, instruction: "请打开晨雾项目，并解释入口" }));
    const body = posts()[0][2] as { goal: string };
    const sent = JSON.parse(body.goal.split("\n").at(-1)!);
    expect(sent.projects).toEqual([{ id: project.id, title: project.title }, { id: "named-project", title: "晨雾项目" }]);
    expect(body.goal).not.toContain("CURRENT-DIRECTORY-ONLY-SECRET");
    expect(body.goal).not.toContain("NAMED-PROJECT-PRIVATE-PROMPT");
    expect(body.goal).not.toContain("NAMED-PROJECT-PRIVATE-SCRIPT");
    expect(body.goal).not.toContain("OTHER-PROJECT-PRIVATE-PROMPT");
    expect(body.goal).not.toContain("完全无关的隐私项目");
    expect(body.goal).not.toContain("https://private.invalid/");
  });

  it("keeps a current-card request within the UTF-8 cap with a thousand unrelated directory entries", async () => {
    const unrelated = Array.from({ length: 1000 }, (_, number) => ({
      id: `unrelated-project-${number}`, title: `与当前无关的项目-${number}-${"名".repeat(32)}`,
      prompt: `绝不发送的项目正文-${number}-${"文".repeat(100)}`, image: `https://private.invalid/${number}?token=secret`,
    }));
    await expect(requestXiaopaiReply(input({ context: { ...context, projects: [project, ...unrelated] } }))).resolves.toEqual(answer);
    const body = posts()[0][2] as { goal: string };
    const sent = JSON.parse(body.goal.split("\n").at(-1)!);
    expect(sent.projects).toEqual([{ id: project.id, title: project.title }]);
    expect(new TextEncoder().encode(body.goal).length).toBeLessThanOrEqual(32_000);
    expect(body.goal).not.toContain("与当前无关的项目-");
    expect(body.goal).not.toContain("绝不发送的项目正文-");
    expect(body.goal).not.toContain("https://private.invalid/");
    expect(posts()).toHaveLength(1);
  });

  it("polls result.text only and never downloads the worker's candidate", async () => {
    vi.useFakeTimers();
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (method === "POST") { acceptedId = (body as { id: string }).id; return row({ state: "running", result: null }); }
      return row({ result: { text: JSON.stringify(answer), artifactRefs: ["take:text-result"] } });
    }) as typeof api.request);
    const pending = requestXiaopaiReply(input());
    await vi.advanceTimersByTimeAsync(500);
    await expect(pending).resolves.toEqual(answer);
    expect(request.mock.calls.map(([method, path]) => [method, path])).toEqual([["GET", "/runtime/capabilities"], ["POST", "/runtime/runs"], ["GET", `/runtime/runs/${acceptedId}`]]);
  });

  it("queries a lost admission with the same id without repeating the POST", async () => {
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (method === "POST") { acceptedId = (body as { id: string }).id; throw new OrafoApiError(0, { code: "network", message: "private endpoint" }); }
      return row();
    }) as typeof api.request);
    await expect(requestXiaopaiReply(input())).resolves.toEqual(answer);
    expect(posts()).toHaveLength(1);
    expect(request.mock.calls.at(-1)?.[1]).toBe(`/runtime/runs/${acceptedId}`);
  });

  it("reports an unresolved admission with its original run id", async () => {
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (method === "POST") acceptedId = (body as { id: string }).id;
      throw new OrafoApiError(0, { code: "network", message: "private endpoint" });
    }) as typeof api.request);
    await expect(requestXiaopaiReply(input())).rejects.toMatchObject({ runId: expect.any(String), message: expect.stringContaining("结果未知") });
    expect(posts()).toHaveLength(1);
  });

  it("treats a failed poll of an admitted run as unknown rather than suggesting a new paid request", async () => {
    vi.useFakeTimers();
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (method === "POST") { acceptedId = (body as { id: string }).id; return row({ state: "running" }); }
      throw new OrafoApiError(0, { code: "network", message: "private endpoint" });
    }) as typeof api.request);
    const pending = requestXiaopaiReply(input());
    const rejected = expect(pending).rejects.toMatchObject({ runId: expect.any(String), message: expect.stringContaining("结果未知") });
    await vi.advanceTimersByTimeAsync(500);
    await rejected;
    expect(posts()).toHaveLength(1);
  });

  it("parses against the submitted scope when the caller changes selection or candidate ids", async () => {
    let accept!: (run: RunRow) => void;
    const created = new Promise<RunRow>((resolve) => { accept = resolve; });
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (method === "POST") { acceptedId = (body as { id: string }).id; return created; }
      return row();
    }) as typeof api.request);
    const mutable = structuredClone(context);
    const pending = requestXiaopaiReply(input({ context: mutable }));
    await vi.waitFor(() => expect(posts()).toHaveLength(1));
    mutable.project!.shots = [];
    mutable.candidateIds = {};
    const preview: XiaopaiReply = { ...answer, steps: [{ action: "preview_candidate", cardId: project.shots[0].id, takeId: "take-a" }] };
    accept(row({ result: { text: JSON.stringify(preview) } }));
    await expect(pending).resolves.toEqual(preview);
  });

  it("stops on waiting_external and exposes the run for later checking", async () => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ state: "waiting_external" }));
    await expect(requestXiaopaiReply(input())).rejects.toMatchObject({ runId: expect.any(String), message: expect.stringContaining("结果未知") });
    expect(posts()).toHaveLength(1);
  });

  it("does not dispatch an already aborted request", async () => {
    const controller = new AbortController(); controller.abort();
    await expect(requestXiaopaiReply(input({ signal: controller.signal }))).rejects.toMatchObject({ name: "AbortError" });
    expect(request).not.toHaveBeenCalled();
  });

  it("waits for late admission before cancelling that exact run", async () => {
    let accept!: (run: RunRow) => void;
    const created = new Promise<RunRow>((resolve) => { accept = resolve; });
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (path.endsWith("/inputs")) return {};
      if (method === "POST") { acceptedId = (body as { id: string }).id; return created; }
      return row();
    }) as typeof api.request);
    const controller = new AbortController();
    const pending = requestXiaopaiReply(input({ signal: controller.signal }));
    const rejection = expect(pending).rejects.toMatchObject({ name: "AbortError" });
    await vi.waitFor(() => expect(posts()).toHaveLength(1));
    controller.abort();
    expect(request.mock.calls.some(([, path]) => path.endsWith("/inputs"))).toBe(false);
    accept(row({ state: "queued", planRevision: 7 }));
    await rejection;
    expect(request.mock.calls.at(-1)).toEqual(["POST", `/runtime/runs/${acceptedId}/inputs`, { messageId: expect.any(String), kind: "cancel", expectedPlanRevision: 7 }]);
  });

  it("returns only a fixed safe cancellation failure", async () => {
    vi.useFakeTimers();
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (path.endsWith("/inputs")) throw new Error("private token=secret");
      if (method === "POST") acceptedId = (body as { id: string }).id;
      return row({ state: "running" });
    }) as typeof api.request);
    const controller = new AbortController();
    const pending = requestXiaopaiReply(input({ signal: controller.signal }));
    const rejected = expect(pending).rejects.toThrow("取消没有发出，可以再试一次");
    await vi.advanceTimersByTimeAsync(0); controller.abort();
    await rejected;
    expect(vi.getTimerCount()).toBe(0);
  });

  it("refuses malformed model JSON without using artifact refs as fallback", async () => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: "完成啦", artifactRefs: ["asset:private"] } }));
    await expect(requestXiaopaiReply(input())).rejects.toThrow("小拍返回的操作无法核对");
    expect(request.mock.calls.some(([, path]) => path.includes("assets"))).toBe(false);
  });
});

describe("xiaopai local poster layout planning", () => {
  it("keeps a pure text request scoped to its selected source even on a huge local board", async () => {
    const scope = structuredClone(layoutContext);
    scope.posterEditor!.layoutSource!.layers[0].text = "不相关整页材料".repeat(11000);
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(posterReply) } }));
    await expect(requestXiaopaiReply(input({ context: scope, instruction: "润色选中文字，不要改字号和位置" }))).resolves.toEqual(posterReply);
    const body = posts()[0][2] as { goal: string };
    const sent = JSON.parse(body.goal.split("\n").at(-1)!);
    expect(sent.source.posterEditor).toEqual(posterContext.posterEditor);
    expect(sent.source.posterEditor).not.toHaveProperty("layoutSource");
    expect(body.goal).not.toContain("不相关整页材料");
    expect(scope.posterEditor!.layoutSource!.layers[0].text).toHaveLength(77000);
  });

  it.each([
    "把选中的标题改得更凝练，保留原来的字体、颜色、位置和对齐",
    "把选中的标题改得更简洁，保持原来的字号和颜色不变",
    "把选中的标题改得更温柔，保留位置和对齐",
    "只润色选中文字，不改变卡片描述、不出图、不改变样式，第1次",
  ])("keeps a text edit with preservation clauses out of the layout channel: %s", async (instruction) => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(posterReply) } }));
    await expect(requestXiaopaiReply(input({ context: layoutContext, instruction }))).resolves.toEqual(posterReply);
    const sent = JSON.parse((posts()[0][2] as { goal: string }).goal.split("\n").at(-1)!);
    expect(sent).toMatchObject({ allowsPosterTextProposal: true, allowsPosterLayoutProposal: false, mixedPosterRequest: false });
    expect(sent.source.posterEditor).not.toHaveProperty("layoutSource");
  });

  it.each([
    "把标题居中，但别改字号", "把标题居中，但别改字号/颜色/位置", "把标题居中，字号、颜色和位置保持不变",
    "别把字号改小，只将标题居中", "把标题居中，保留原来的字体、颜色和位置", "把标题居中，背景颜色不变",
  ])("allows an explicit layout change while preserving concrete fields: %s", async (instruction) => {
    const safeReply: XiaopaiReply = { ...layoutReply, proposal: { kind: "poster_layout", cardId: project.shots[0].id, changes: [{ layerId: "headline", patch: { textAlign: "center" } }] } };
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(safeReply) } }));
    await expect(requestXiaopaiReply(input({ context: layoutContext, instruction }))).resolves.toEqual(safeReply);
    const sent = JSON.parse((posts()[0][2] as { goal: string }).goal.split("\n").at(-1)!);
    expect(sent).toMatchObject({ allowsPosterTextProposal: false, allowsPosterLayoutProposal: true });
    expect(sent.protectedPosterLayoutFields.length).toBeGreaterThan(0);
  });

  it.each(["调整字距但颜色不变", "颜色不要变，只把字距调大一点", "调整字距，保留颜色"])("allows spacing changes with a color preservation constraint: %s", async (instruction) => {
    const safeReply: XiaopaiReply = { ...layoutReply, proposal: { kind: "poster_layout", cardId: project.shots[0].id, changes: [{ layerId: "headline", patch: { letterSpacing: 2 } }] } };
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(safeReply) } }));
    await expect(requestXiaopaiReply(input({ context: layoutContext, instruction }))).resolves.toEqual(safeReply);
  });

  it.each([
    ["字号", { fontSize: 64 }], ["字体", { fontFamily: "serif" }], ["字重", { fontWeight: 700 }],
    ["字距", { letterSpacing: 3 }], ["行距", { lineHeight: 1.8 }], ["行高", { lineHeight: 1.8 }],
    ["颜色", { color: "#aabbcc" }], ["位置", { x: 90 }], ["尺寸", { width: 850 }],
    ["透明度", { opacity: 0.5 }], ["旋转", { rotation: 5 }],
  ] as const)("rejects the complete proposal when it changes protected %s", async (label, patch) => {
    const violating: XiaopaiReply = { ...layoutReply, proposal: { kind: "poster_layout", cardId: project.shots[0].id, changes: [{ layerId: "headline", patch: { textAlign: "center", ...patch } }] } };
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(violating) } }));
    await expect(requestXiaopaiReply(input({ context: layoutContext, instruction: `把标题居中，但别改${label}` }))).resolves.toMatchObject({ proposal: null, steps: [], issues: [expect.stringContaining("保持不变")], reply: expect.stringContaining("整份提案已取消") });
  });

  it("rejects background and alignment violations rather than partially applying other allowed changes", async () => {
    const wrongBackground: XiaopaiReply = { ...layoutReply, proposal: { kind: "poster_layout", cardId: project.shots[0].id, changes: [{ layerId: "headline", patch: { textAlign: "center" } }], background: "#aabbcc" } };
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(wrongBackground) } }));
    await expect(requestXiaopaiReply(input({ context: layoutContext, instruction: "把标题居中，但背景颜色不变" }))).resolves.toMatchObject({ proposal: null, reply: expect.stringContaining("整份提案已取消") });
    request.mockReset();
    const wrongAlignment: XiaopaiReply = { ...layoutReply, proposal: { kind: "poster_layout", cardId: project.shots[0].id, changes: [{ layerId: "headline", patch: { fontSize: 64, textAlign: "center" } }] } };
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(wrongAlignment) } }));
    await expect(requestXiaopaiReply(input({ context: layoutContext, instruction: "把标题字号改为64，但对齐方式不变" }))).resolves.toMatchObject({ proposal: null, reply: expect.stringContaining("整份提案已取消") });
  });

  it("allows echoed protected values that are unchanged, including hexadecimal color case", async () => {
    const scope = structuredClone(layoutContext);
    Object.assign(scope.posterEditor!.layoutSource!.layers[0], { color: "#aabbcc", fontFamily: "sans-serif", fontWeight: 400, letterSpacing: 0, lineHeight: 1.3, opacity: 1, rotation: 0 });
    const echoed: XiaopaiReply = { ...layoutReply, proposal: { kind: "poster_layout", cardId: project.shots[0].id, changes: [{ layerId: "headline", patch: { textAlign: "center", fontSize: 72, color: "#AABBCC", fontFamily: "sans-serif", fontWeight: 400, letterSpacing: 0, lineHeight: 1.3, x: 80, y: 100, width: 900, height: 200, opacity: 1, rotation: 0 } }], background: "#141414" } };
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(echoed) } }));
    await expect(requestXiaopaiReply(input({ context: scope, instruction: "把标题居中，字号、字体、字重、字距、行高、颜色、位置、尺寸、透明度、旋转和背景都保持不变" }))).resolves.toEqual(echoed);
  });

  it.each(["把标题居中，但别改样式", "把标题居中，但不要改排版", "把标题居中，但不要有任何修改", "先解释怎么居中，字号不要变"])("keeps a generic prohibition or discussion out of the layout channel: %s", async (instruction) => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(layoutReply) } }));
    await expect(requestXiaopaiReply(input({ context: layoutContext, instruction }))).resolves.toMatchObject({ proposal: null });
  });

  it("recognizes a real mixed copy and style request even when the style verb is 加大", async () => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(layoutReply) } }));
    await expect(requestXiaopaiReply(input({ context: layoutContext, instruction: "润色标题并加大字号" }))).resolves.toMatchObject({ reply: expect.stringContaining("分两次修改"), proposal: null });
  });

  it("sends only current draft safe geometry/styles and uses a text-only run", async () => {
    const scope = structuredClone(layoutContext);
    scope.project!.shots[0].prompt = "CARD-PROMPT-PRIVATE";
    Object.assign(scope.posterEditor!.layoutSource!, { layouts: "OTHER-LAYOUT-PRIVATE", image: "https://private.invalid/image" });
    Object.assign(scope.posterEditor!.layoutSource!.layers[0], { assetId: "PRIVATE-ASSET", url: "PRIVATE-LAYER-URL", brandRef: "PRIVATE-BRAND" });
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(layoutReply) } }));
    await expect(requestXiaopaiReply(input({ context: scope, instruction: "把标题字号改为64，居中，色块换色并调整背景" }))).resolves.toEqual(layoutReply);
    const body = posts()[0][2] as { goal: string };
    const sent = JSON.parse(body.goal.split("\n").at(-1)!);
    expect(sent.source.posterEditor.layoutSource).toEqual(layoutContext.posterEditor!.layoutSource);
    expect(sent.allowsPosterLayoutProposal).toBe(true);
    expect(sent.allowsPosterTextProposal).toBe(false);
    for (const secret of ["CARD-PROMPT-PRIVATE", "OTHER-LAYOUT-PRIVATE", "https://private.invalid", "PRIVATE-ASSET", "PRIVATE-LAYER-URL", "PRIVATE-BRAND"]) expect(body.goal).not.toContain(secret);
    expect(body).toMatchObject({ targetObjectId: project.shots[0].id, modality: "text", budget: { maxImages: 0, maxAudio: 0, maxVideos: 0 } });
    expect(posts()).toHaveLength(1);
  });

  it.each(["调整当前图文排版", "把标题放大并居中", "标题字号改为64", "把背景换成薄荷绿", "将色块上移20像素", "优化排版但不要改文字", "不要改文字，只调整布局", "不要解释，直接调整文字颜色", "把标题字重设为700，行距改为1.4", "把文字的字体改成serif", "把字体改成“serif”", "把背景换成“#ffffff”", "标题加粗", "标题调大一点", "把正文行距拉开"])("allows an explicit layout command without authorizing copy replacement: %s", async (instruction) => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(layoutReply) } }));
    await expect(requestXiaopaiReply(input({ context: layoutContext, instruction }))).resolves.toEqual(layoutReply);
    const sent = JSON.parse((posts()[0][2] as { goal: string }).goal.split("\n").at(-1)!);
    expect(sent.allowsPosterTextProposal).toBe(false); expect(sent.allowsPosterLayoutProposal).toBe(true);
  });

  it.each(["怎么优化排版？", "先讨论标题居中的优缺点", "给我一些布局建议", "不要修改样式", "先不要改，只解释排版", "不要把背景改成绿色", "不要调整文字的字号", "暂时不修改排版", "请分析布局，不要改文字", "不要有任何修改"])("keeps unsolicited layout proposals out of discussion or prohibition: %s", async (instruction) => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(layoutReply) } }));
    await expect(requestXiaopaiReply(input({ context: layoutContext, instruction }))).resolves.toEqual({ ...layoutReply, proposal: null });
  });

  it("does not let a style-only request replace copy or a copy-only request alter style", async () => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(posterReply) } }));
    await expect(requestXiaopaiReply(input({ context: layoutContext, instruction: "把标题字号改大并居中" }))).resolves.toEqual({ ...posterReply, proposal: null });
    request.mockReset();
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(layoutReply) } }));
    await expect(requestXiaopaiReply(input({ context: layoutContext, instruction: "润色选中的文字" }))).resolves.toEqual({ ...layoutReply, proposal: null });
  });

  it("keeps mixed copy and layout requests reviewable as two separate operations", async () => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(layoutReply) } }));
    await expect(requestXiaopaiReply(input({ context: layoutContext, instruction: "缩短选中的文案，再把标题居中" }))).resolves.toMatchObject({ reply: expect.stringContaining("分两次修改"), proposal: null });
    const sent = JSON.parse((posts()[0][2] as { goal: string }).goal.split("\n").at(-1)!);
    expect(sent).toMatchObject({ mixedPosterRequest: true, allowsPosterTextProposal: false, allowsPosterLayoutProposal: false });
  });

  it("refuses a layout source that exceeds the UTF-8 budget without silently omitting layers", async () => {
    const scope = structuredClone(layoutContext);
    scope.posterEditor!.layoutSource!.layers[0].text = "汉".repeat(11000);
    await expect(requestXiaopaiReply(input({ context: scope, instruction: "调整当前图文排版" }))).rejects.toThrow("当前卡、剧本或对话超出本次处理范围");
    expect(request).not.toHaveBeenCalled();
  });
});

describe("xiaopai local poster text planning", () => {
  it("sends only the explicit selected-layer scope, excluding card prompt, other layouts, media and runtime extra fields", async () => {
    const scope = structuredClone(posterContext);
    scope.project!.script.prompt = "SCRIPT-NOT-POSTER-SOURCE";
    scope.project!.shots[0].prompt = "CARD-PROMPT-NOT-POSTER-SOURCE";
    scope.project!.shots[0].layout = { width: 1080, height: 1080, elements: [{ id: "other-layer", type: "text", text: "UNRELATED-LAYER-TEXT", x: 0, y: 0, width: 100, height: 100 }] };
    scope.project!.shots[0].layouts = { "9:16": { width: 1080, height: 1920, elements: [{ id: "other-layout", type: "text", text: "UNRELATED-RATIO-TEXT", x: 0, y: 0, width: 100, height: 100 }] } };
    Object.assign(scope.posterEditor!, { layout: "RUNTIME-LAYOUT-SECRET", media: "https://private.invalid/signed-media" });
    Object.assign(scope.posterEditor!.selection!, { style: "RUNTIME-STYLE-SECRET", elements: "RUNTIME-ELEMENTS-SECRET" });
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(posterReply) } }));
    await expect(requestXiaopaiReply(input({ context: scope, instruction: "把选中的文字改成更温柔的两行" }))).resolves.toEqual(posterReply);
    const body = posts()[0][2] as { goal: string };
    const sent = JSON.parse(body.goal.split("\n").at(-1)!);
    expect(sent.source).toEqual({ projectId: project.id, selectedId: project.shots[0].id, posterEditor: posterContext.posterEditor });
    expect(sent.allowsPosterTextProposal).toBe(true);
    expect(body.goal).toContain("poster_text");
    expect(body.goal).not.toContain("SCRIPT-NOT-POSTER-SOURCE");
    expect(body.goal).not.toContain("CARD-PROMPT-NOT-POSTER-SOURCE");
    expect(body.goal).not.toContain("UNRELATED-LAYER-TEXT");
    expect(body.goal).not.toContain("UNRELATED-RATIO-TEXT");
    expect(body.goal).not.toContain("RUNTIME-LAYOUT-SECRET");
    expect(body.goal).not.toContain("RUNTIME-STYLE-SECRET");
    expect(body.goal).not.toContain("RUNTIME-ELEMENTS-SECRET");
    expect(body.goal).not.toContain("https://private.invalid/");
    expect(body.goal).not.toContain("/api/private-image");
    expect(body).toMatchObject({ targetObjectId: project.shots[0].id, modality: "text", budget: { maxImages: 0, maxAudio: 0, maxVideos: 0 } });
    expect(posts()).toHaveLength(1);
    expect(scope.posterEditor!.selection!.text).toBe("  海边来信\n等一个答复  ");
  });

  it.each([
    "先讨论这段文案的修改方向", "给这段文案的优化建议", "缩短这段文案是否更好？", "先不要改，只解释这段文案", "你觉得翻译成英文怎么样",
    "先讨论，不要改文字", "请分析这段文案，不要修改文字", "不要把当前文字改成「明天出发」", "不要改成“为什么出发？”",
    "润色选中的文字，但不要改文字", "润色选中文字，不要改字号也不要改文字", "你觉得改成“为什么出发？”怎么样", "不要改字号和位置", "不要有任何修改",
    "暂不修改选中文字", "不想修改这段文案", "不要对文字进行修改", "别给我修改当前文字",
  ])("keeps an unsolicited valid replacement out of discussion: %s", async (instruction) => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(posterReply) } }));
    await expect(requestXiaopaiReply(input({ context: posterContext, instruction }))).resolves.toEqual({ ...posterReply, proposal: null });
    expect(posterContext.posterEditor!.selection!.text).toBe("  海边来信\n等一个答复  ");
    const sent = JSON.parse((posts()[0][2] as { goal: string }).goal.split("\n").at(-1)!);
    expect(sent.allowsPosterTextProposal).toBe(false);
  });

  it.each([
    "修订选中的文案", "把选中文字改成雨夜来信", "润色这段文字", "缩短选中的文字", "翻译当前选中的文字为英文",
    "润色选中的文字，不要改字号和位置", "改成“为什么出发？”", "请改成「我不要离开」", '请改成"Why leave?"',
    "缩短这段文字，不要改原意", "翻译选中文字，不要修改其他图层", "不要改字号和位置，只润色文字", "不要解释，直接润色选中文字",
    "不要把字号改小，只缩短选中的文字", "润色当前文字，不要修改文字的颜色和位置", "把“不要离开？”改成“明天出发”",
  ])("allows a reviewable replacement for explicit editing: %s", async (instruction) => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(posterReply) } }));
    await expect(requestXiaopaiReply(input({ context: posterContext, instruction }))).resolves.toEqual(posterReply);
  });

  it("treats an empty selected text layer as a valid local target", async () => {
    const scope = structuredClone(posterContext);
    scope.posterEditor!.selection!.text = "";
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(posterReply) } }));
    await expect(requestXiaopaiReply(input({ context: scope, instruction: "把选中的空文字层改成两行宣传语" }))).resolves.toEqual(posterReply);
    const sent = JSON.parse((posts()[0][2] as { goal: string }).goal.split("\n").at(-1)!);
    expect(sent.source.posterEditor.selection.text).toBe("");
  });

  it("sends null selection explicitly and refuses a fabricated local layer", async () => {
    const scope = { ...posterContext, posterEditor: { ...posterContext.posterEditor!, selection: null } };
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(posterReply) } }));
    await expect(requestXiaopaiReply(input({ context: scope, instruction: "润色这段文字" }))).rejects.toThrow("小拍返回的操作无法核对");
    const body = posts()[0][2] as { goal: string };
    const sent = JSON.parse(body.goal.split("\n").at(-1)!);
    expect(sent.source.posterEditor.selection).toBeNull();
    expect(body.goal).toContain("先在编辑器选择文字层");
  });

  it.each([
    { kind: "edit", cardId: project.shots[0].id, title: "不能改卡标题", prompt: "不能改卡描述" },
    { kind: "generate", cardId: project.shots[0].id, count: 1 },
    { kind: "poster_text", cardId: project.shots[0].id, layerId: "unselected-layer", text: "不能改别的层" },
    { kind: "poster_text", cardId: project.shots[0].id, layerId: "headline", text: "不能带样式", style: "bold" },
  ])("refuses a malicious response that writes outside the selected text contract %#", async (proposal) => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify({ ...posterReply, proposal }) } }));
    await expect(requestXiaopaiReply(input({ context: posterContext, instruction: "润色选中文字" }))).rejects.toThrow("小拍返回的操作无法核对");
    expect(request.mock.calls.some(([, path]) => path.includes("commands"))).toBe(false);
    expect(posts()).toHaveLength(1);
  });

  it("keeps prior ordinary-card chat as history rather than selected-layer source", async () => {
    const messages = [{ role: "user" as const, text: "以前卡片描述是森林，不能当作当前文字层" }, { role: "agent" as const, text: "以前的文字提案也不是当前原文" }];
    await requestXiaopaiReply(input({ context: posterContext, instruction: "讨论当前文字的语气", messages }));
    const sent = JSON.parse((posts()[0][2] as { goal: string }).goal.split("\n").at(-1)!);
    expect(sent.source.posterEditor.selection.text).toBe(posterContext.posterEditor!.selection!.text);
    expect(sent.source).not.toHaveProperty("recentMessages");
    expect(sent.recentMessages).toEqual(messages);
  });

  it("does not truncate the selected local text to fit the Go UTF-8 budget", async () => {
    const scope = structuredClone(posterContext);
    scope.posterEditor!.selection!.text = "汉".repeat(11_000);
    await expect(requestXiaopaiReply(input({ context: scope, instruction: "润色选中文字" }))).rejects.toThrow("当前卡、剧本或对话超出本次处理范围");
    expect(request).not.toHaveBeenCalled();
  });

  it("keeps a four-thousand-character replacement and selected source complete within the budget", async () => {
    const scope = structuredClone(posterContext);
    scope.posterEditor!.selection!.text = "原".repeat(4000);
    const result: XiaopaiReply = { ...posterReply, proposal: { kind: "poster_text", cardId: project.shots[0].id, layerId: "headline", text: "新".repeat(4000) } };
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockResolvedValueOnce(row({ result: { text: JSON.stringify(result) } }));
    await expect(requestXiaopaiReply(input({ context: scope, instruction: "润色选中文字" }))).resolves.toEqual(result);
    const body = posts()[0][2] as { goal: string };
    const sent = JSON.parse(body.goal.split("\n").at(-1)!);
    expect(sent.source.posterEditor.selection.text).toBe("原".repeat(4000));
    expect(new TextEncoder().encode(body.goal).length).toBeLessThanOrEqual(32_000);
  });
});
