import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, createHttp } from "./http";
import { ids, snapshotFixture } from "./fixtures";
import { snapshotToProject } from "./mapping";
import { creationSkillFingerprint } from "./creation-skills";
import { markCreationSkillJob, readCreationSkillJob, requestCreationSkill, type CreationSkillJob } from "./creation-skill-run";

const workspace = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1";
const user = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2";
const scope = `${workspace}:${user}`;
const source = () => { const { project } = snapshotToProject(snapshotFixture()); project.script.prompt = "林岚：我不想让你失望。\n她把信放回桌上。"; return project; };
const originalLine = "我不想让你失望。";
const proposal = { schemaVersion: 1, skillId: "script-rewrite", reply: "保留事件，把话说得更像此刻的林岚。", issues: [], replacements: [{ before: originalLine, after: "我怕你失望。" }] };
type Body = { id: string; sessionId: string; projectId: string; branchId: string; targetObjectId: string; goal: string; budget: Record<string, number>; modality: string; mode: string };
type ServerRun = ReturnType<typeof serverRun>;
function serverRun(body: Body) {
  return { id: body.id, sessionId: body.sessionId, state: "succeeded", planRevision: 1, modality: body.modality, mode: body.mode, goal: body.goal,
    scope: { workspaceId: workspace, actorId: user, projectId: body.projectId, branchId: body.branchId, objectIds: [body.targetObjectId] },
    budget: body.budget, skillRef: "", result: { text: JSON.stringify(proposal) }, createdAt: "2026-10-23T00:00:00Z", updatedAt: "2026-10-23T00:00:00Z" };
}
function exhaustedRun(body: Body) {
  const original = serverRun(body);
  return { ...original, state: "paused", step: 1, reason: "MAX_STEPS_REACHED: existing outputs are preserved",
    result: { ...original.result, text: "", outcome: "confirmed_succeeded", usageCertainty: "reported", inputTokens: 2586, outputTokens: 809 } };
}
class MemoryStorage implements Storage {
  private values = new Map<string, string>();
  get length() { return this.values.size; }
  clear() { this.values.clear(); }
  getItem(name: string) { return this.values.get(name) ?? null; }
  key(index: number) { return [...this.values.keys()][index] ?? null; }
  removeItem(name: string) { this.values.delete(name); }
  setItem(name: string, value: string) { this.values.set(name, value); }
}
let store: MemoryStorage;
let fetchMock: ReturnType<typeof vi.fn<typeof fetch>>;
let body: Body | undefined;
let observed: ServerRun | undefined;
let override: ((url: string, init: RequestInit) => Promise<Response> | Response | undefined) | undefined;
const input = () => ({ project: source(), branchId: ids.branch, skillId: "script-rewrite" as const, instruction: "打磨林岚这一句对白", scope });
const posts = () => fetchMock.mock.calls.filter(([, init]) => init?.method === "POST");
function originalJob(): CreationSkillJob { const job = readCreationSkillJob(scope, ids.project, "script-rewrite"); expect(job).not.toBeNull(); return job!; }

beforeEach(() => {
  store = new MemoryStorage();
  vi.stubGlobal("localStorage", store);
  body = undefined; observed = undefined; override = undefined;
  fetchMock = vi.fn<typeof fetch>(async (url, init = {}) => {
    const path = String(url);
    const special = override?.(path, init);
    if (special) return special;
    if (path.endsWith("/runtime/capabilities")) return Response.json({ capabilities: [{ id: "text.generate", available: true }] });
    if (init.method === "POST") {
      body = JSON.parse(String(init.body)) as Body;
      observed = serverRun(body);
      return Response.json(observed);
    }
    if (path.includes("/runtime/runs/") && observed) return Response.json(observed);
    return Response.json({ code: "not_found", message: "not found" }, { status: 404 });
  });
  vi.spyOn(api, "request").mockImplementation(createHttp({ fetchImpl: fetchMock, retryDelayMs: 0 }).request);
});
afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

describe("creation skill original-run journal", () => {
  it("persists the original identity before one bounded text POST and returns an unapplied typed proposal", async () => {
    const project = source(), before = JSON.stringify(project);
    override = (_url, init) => {
      if (init.method === "POST") {
        const sent = JSON.parse(String(init.body)) as Body;
        expect(originalJob()).toMatchObject({ runId: sent.id, state: "pending", targetObjectId: project.script.id });
        expect([...Array(store.length)].map((_, index) => store.getItem(store.key(index)!)).join(" ")).not.toContain(project.script.prompt);
      }
      return undefined;
    };
    const result = await requestCreationSkill({ ...input(), project });
    expect(result.proposal).toEqual(proposal);
    expect(result.job.state).toBe("succeeded");
    expect(posts()).toHaveLength(1);
    expect(body).toMatchObject({ id: result.job.runId, sessionId: result.job.runId, projectId: project.id, branchId: ids.branch, targetObjectId: project.script.id, modality: "text", mode: "delegate", budget: { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 0, maxOutputTokens: 8192, maxDurationSeconds: 900 } });
    expect(body).not.toHaveProperty("skillRef"); expect(body).not.toHaveProperty("methodSelection");
    expect(result.job.sourceHash).toMatch(/^[a-f0-9]{64}$/);
    expect(result.job.sourceHash).not.toBe(creationSkillFingerprint(project));
    expect(JSON.stringify(project)).toBe(before);
    expect(markCreationSkillJob(scope, result.job, "applied").state).toBe("applied");
    expect(markCreationSkillJob(scope, result.job, "pending").state).toBe("applied");
  });

  it("refresh recovery GETs only the original successful Run without capability checks or new POST", async () => {
    const first = await requestCreationSkill(input()); fetchMock.mockClear();
    const restored = await requestCreationSkill({ ...input(), resume: first.job });
    expect(restored.proposal).toEqual(proposal);
    expect(fetchMock.mock.calls.map(([url, init]) => [String(url), init?.method])).toEqual([[`/api/v1/runtime/runs/${first.job.runId}`, "GET"]]);
  });

  it("does not implicitly replace an undisposed success when the caller omits resume", async () => {
    const first = await requestCreationSkill(input());
    const again = await requestCreationSkill({ ...input(), instruction: "再写一个新版本" });
    expect(again.job.runId).toBe(first.job.runId); expect(posts()).toHaveLength(1);
  });

  it("keeps an unknown POST identity and automatically queries it on the next click even when the typed instruction changes", async () => {
    override = (_url, init) => {
      if (init.method !== "POST") return undefined;
      body = JSON.parse(String(init.body)) as Body; observed = serverRun(body);
      return Promise.reject(new TypeError("private upstream response must not reach the UI"));
    };
    await expect(requestCreationSkill(input())).rejects.toMatchObject({ code: "pending" });
    const pending = originalJob(); expect(pending.state).toBe("pending");
    override = undefined;
    const restored = await requestCreationSkill({ ...input(), instruction: "另写一版" });
    expect(restored.job.runId).toBe(pending.runId); expect(restored.job.instruction).toBe(input().instruction);
    expect(posts()).toHaveLength(1);
  });

  it("keeps a prepared or pending 404 original unresolved rather than resubmitting it", async () => {
    override = (_url, init) => init.method === "POST" ? Promise.reject(new TypeError("lost")) : undefined;
    await expect(requestCreationSkill(input())).rejects.toMatchObject({ code: "pending" });
    const first = originalJob(); override = undefined;
    await expect(requestCreationSkill(input())).rejects.toMatchObject({ code: "pending" });
    expect(originalJob().runId).toBe(first.runId); expect(posts()).toHaveLength(1);
  });

  it("records only local candidate failure after verified confirmed single-step exhaustion and waits for an explicit new submission", async () => {
    const project = source(), before = JSON.stringify(project);
    override = (_url, init) => {
      if (init.method !== "POST") return undefined;
      body = JSON.parse(String(init.body)) as Body; observed = exhaustedRun(body);
      return Response.json(observed);
    };
    await expect(requestCreationSkill({ ...input(), project })).rejects.toMatchObject({ code: "exhausted", message: expect.stringContaining("再次明确生成并单独计费") });
    const original = originalJob(), originalServerReceipt = observed; expect(original.state).toBe("failed"); expect(posts()).toHaveLength(1);
    expect(JSON.stringify(project)).toBe(before);
    expect(() => markCreationSkillJob(scope, original, "dismissed")).toThrow();
    await Promise.resolve(); await Promise.resolve();
    expect(originalJob()).toEqual(original); expect(posts()).toHaveLength(1);
    override = undefined;
    const next = await requestCreationSkill(input());
    expect(next.job.runId).not.toBe(original.runId); expect(posts()).toHaveLength(2);
    expect(originalServerReceipt).toMatchObject({ id: original.runId, state: "paused", step: 1, budget: { maxSteps: 1 }, result: { outcome: "confirmed_succeeded", usageCertainty: "reported" } });
    expect(fetchMock.mock.calls.some(([url, init]) => String(url).includes("/inputs") || init?.method === "DELETE")).toBe(false);
  });

  it.each(["unknown provider outcome", "unreported usage", "missing result", "missing output count", "non-numeric usage", "text present", "different pause", "reason substring", "wrong step", "waiting external"] as const)("does not infer confirmed exhaustion or enable a new admission from %s", async change => {
    override = (_url, init) => {
      if (init.method !== "POST") return undefined;
      body = JSON.parse(String(init.body)) as Body;
      const receipt: Record<string, unknown> = exhaustedRun(body);
      const result = receipt.result as Record<string, unknown>;
      if (change === "unknown provider outcome") result.outcome = "unknown_outcome";
      if (change === "unreported usage") result.usageCertainty = "unreported";
      if (change === "missing result") delete receipt.result;
      if (change === "missing output count") delete result.outputTokens;
      if (change === "non-numeric usage") result.inputTokens = "2586";
      if (change === "text present") result.text = "我先检查一下记忆。";
      if (change === "different pause") receipt.reason = "Paused by user";
      if (change === "reason substring") receipt.reason = "MAX_STEPS_REACHED: existing outputs are preserved extra";
      if (change === "wrong step") receipt.step = 0;
      if (change === "waiting external") receipt.state = "waiting_external";
      observed = receipt as ServerRun;
      return Response.json(observed);
    };
    await expect(requestCreationSkill(input())).rejects.toMatchObject({ code: "pending" });
    const original = originalJob(); expect(original.state).toBe("pending");
    override = undefined;
    await expect(requestCreationSkill({ ...input(), instruction: "再做一份" })).rejects.toMatchObject({ code: "pending" });
    expect(originalJob().runId).toBe(original.runId); expect(posts()).toHaveLength(1);
  });

  it("verifies the original goal and scope before diagnosing an otherwise confirmed exhausted receipt", async () => {
    override = (_url, init) => {
      if (init.method !== "POST") return undefined;
      body = JSON.parse(String(init.body)) as Body;
      const wrong = exhaustedRun(body); wrong.goal += "changed original material";
      observed = wrong; return Response.json(wrong);
    };
    await expect(requestCreationSkill(input())).rejects.toMatchObject({ code: "mismatch" });
    expect(originalJob().state).toBe("pending"); expect(posts()).toHaveLength(1);
  });

  it("recognizes an absent text field as the actual public omitempty representation of a confirmed empty response", async () => {
    override = (_url, init) => {
      if (init.method !== "POST") return undefined;
      body = JSON.parse(String(init.body)) as Body;
      const exhausted = exhaustedRun(body), { text: _empty, ...publicResult } = exhausted.result;
      return Response.json({ ...exhausted, result: publicResult });
    };
    await expect(requestCreationSkill(input())).rejects.toMatchObject({ code: "exhausted" });
    expect(originalJob().state).toBe("failed"); expect(posts()).toHaveLength(1);
  });

  it("rejects a foreign journal passed from another user without reading or submitting any Run", async () => {
    const first = await requestCreationSkill(input()); fetchMock.mockClear();
    await expect(requestCreationSkill({ ...input(), scope: `${workspace}:${ids.run}`, resume: first.job })).rejects.toMatchObject({ code: "mismatch" });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("rejects another branch but still queries the original terminal receipt after source changes without adopting it", async () => {
    const first = await requestCreationSkill(input()); fetchMock.mockClear();
    await expect(requestCreationSkill({ ...input(), branchId: ids.run, resume: first.job })).rejects.toMatchObject({ code: "mismatch" });
    expect(fetchMock).not.toHaveBeenCalled();
    const changed = source(); changed.script.prompt += "新事实";
    await expect(requestCreationSkill({ ...input(), project: changed, resume: first.job })).rejects.toMatchObject({ code: "mismatch" });
    expect(posts()).toHaveLength(0); expect(fetchMock).toHaveBeenCalledTimes(1); expect(originalJob().runId).toBe(first.job.runId);
  });

  it.each(["branch", "actor", "goal", "target", "method", "budget"] as const)("rejects a recovered Run with changed %s", async (field) => {
    const first = await requestCreationSkill(input());
    if (field === "branch") observed!.scope.branchId = ids.run;
    if (field === "actor") observed!.scope.actorId = ids.run;
    if (field === "goal") observed!.goal += "another goal";
    if (field === "target") observed!.scope.objectIds = [ids.char1];
    if (field === "method") observed!.skillRef = "another@1.0.0";
    if (field === "budget") observed!.budget.maxImages = 1;
    await expect(requestCreationSkill({ ...input(), resume: first.job })).rejects.toMatchObject({ code: "mismatch" });
    expect(posts()).toHaveLength(1);
  });

  it("does not POST when durable prepared storage fails", async () => {
    vi.spyOn(store, "setItem").mockImplementation(() => { throw new DOMException("quota", "QuotaExceededError"); });
    await expect(requestCreationSkill(input())).rejects.toMatchObject({ code: "journal" });
    expect(posts()).toHaveLength(0);
  });

  it("blocks malformed journals instead of overwriting a possibly unresolved task", async () => {
    await requestCreationSkill(input()); store.setItem(store.key(0)!, "{}"); fetchMock.mockClear();
    await expect(requestCreationSkill(input())).rejects.toMatchObject({ code: "journal" });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("ignores failing UI callbacks and never applies the model result itself", async () => {
    const project = source(), before = JSON.stringify(project);
    const result = await requestCreationSkill({ ...input(), project, onJob: () => { throw new Error("UI unmounted"); } });
    expect(result.job.state).toBe("succeeded"); expect(posts()).toHaveLength(1); expect(JSON.stringify(project)).toBe(before);
  });

  it("stops waiting on abort while preserving the original ID and ignores the late response", async () => {
    const controller = new AbortController(), onJob = vi.fn();
    let deliver: ((response: Response) => void) | undefined;
    override = (_url, init) => {
      if (init.method !== "POST") return undefined;
      body = JSON.parse(String(init.body)) as Body; observed = serverRun(body);
      const response = new Promise<Response>(resolve => { deliver = resolve; });
      controller.abort(); return response;
    };
    await expect(requestCreationSkill({ ...input(), signal: controller.signal, onJob })).rejects.toMatchObject({ code: "aborted" });
    const pending = originalJob(), count = onJob.mock.calls.length;
    deliver!(Response.json(observed)); await Promise.resolve(); await Promise.resolve();
    expect(originalJob()).toEqual(pending); expect(onJob).toHaveBeenCalledTimes(count); expect(posts()).toHaveLength(1);
    override = undefined;
    expect((await requestCreationSkill({ ...input(), resume: pending })).job.runId).toBe(pending.runId);
    expect(posts()).toHaveLength(1);
  });

  it("does not allow simultaneous new submissions in one journal slot", async () => {
    const first = requestCreationSkill(input());
    await expect(requestCreationSkill(input())).rejects.toMatchObject({ code: "busy" });
    await first; expect(posts()).toHaveLength(1);
  });

  it("keeps the original identity after a timed-out response and only GETs it on recovery", async () => {
    vi.useFakeTimers();
    let posted!: () => void;
    const enteredPost = new Promise<void>(resolve => { posted = resolve; });
    override = (_url, init) => {
      if (init.method !== "POST") return undefined;
      body = JSON.parse(String(init.body)) as Body; observed = serverRun(body); posted();
      return new Promise<Response>(() => undefined);
    };
    const request = requestCreationSkill(input());
    const failure = expect(request).rejects.toMatchObject({ code: "pending" });
    await enteredPost; await vi.advanceTimersByTimeAsync(300_001); await failure;
    const pending = originalJob(); expect(pending.state).toBe("pending");
    vi.useRealTimers(); override = undefined;
    expect((await requestCreationSkill(input())).job.runId).toBe(pending.runId);
    expect(posts()).toHaveLength(1);
  });

  it("rejects oversized full material before any capability call or admission rather than truncating it", async () => {
    const project = source(); project.script.prompt = "甲".repeat(15_000);
    await expect(requestCreationSkill({ ...input(), project })).rejects.toMatchObject({ code: "size" });
    expect(fetchMock).not.toHaveBeenCalled(); expect(store.length).toBe(0);
    expect(project.script.prompt).toHaveLength(15_000);
  });

  it("refuses browser dispatch when cross-tab locking is unavailable", async () => {
    vi.stubGlobal("window", {}); vi.stubGlobal("navigator", {});
    await expect(requestCreationSkill(input())).rejects.toMatchObject({ code: "journal" });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("holds issues for display without adopting and rejects malformed successful results", async () => {
    override = (_url, init) => {
      if (init.method !== "POST") return undefined;
      body = JSON.parse(String(init.body)) as Body; observed = serverRun(body);
      observed.result.text = JSON.stringify({ ...proposal, replacements: [], issues: ["角色此刻的知情范围待确认"] });
      return Response.json(observed);
    };
    const blocked = await requestCreationSkill(input());
    expect(blocked.proposal.issues).toHaveLength(1); expect(blocked.job.state).toBe("succeeded");
    observed!.result.text = "not a typed proposal";
    await expect(requestCreationSkill({ ...input(), resume: blocked.job })).rejects.toMatchObject({ code: "invalid" });
    expect(originalJob().state).toBe("succeeded"); expect(posts()).toHaveLength(1);
  });

  it("allows explicit dismissal of a confirmed success before a new candidate while preserving the old Run on the server", async () => {
    const first = await requestCreationSkill(input());
    const dismissed = markCreationSkillJob(scope, first.job, "dismissed");
    expect(dismissed.state).toBe("dismissed");
    expect(markCreationSkillJob(scope, first.job, "pending").state).toBe("dismissed");
    const next = await requestCreationSkill(input());
    expect(next.job.runId).not.toBe(first.job.runId); expect(posts()).toHaveLength(2);
    expect(fetchMock.mock.calls.some(([url, init]) => String(url).includes("/inputs") || init?.method === "DELETE")).toBe(false);
  });

  it("cannot dismiss an unknown or prepared identity to create another Run", async () => {
    override = (_url, init) => init.method === "POST" ? Promise.reject(new TypeError("lost")) : undefined;
    await expect(requestCreationSkill(input())).rejects.toMatchObject({ code: "pending" });
    const pending = originalJob();
    expect(() => markCreationSkillJob(scope, pending, "dismissed")).toThrow();
    expect(originalJob()).toEqual(pending); expect(posts()).toHaveLength(1);
  });

  it.each([[400, "failed", "rejected"], [503, "pending", "pending"]] as const)("records HTTP %s admission separately from unknown outcomes", async (status, expectedState, code) => {
    override = (_url, init) => init.method === "POST" ? Response.json({ code: "fixture_rejection", message: "private details" }, { status }) : undefined;
    await expect(requestCreationSkill(input())).rejects.toMatchObject({ code });
    expect(originalJob().state).toBe(expectedState); expect(posts()).toHaveLength(1);
  });

  it.each([["CREATION_SKILL_REFERENCE_UNSUPPORTED", "reference", "参考控制"], ["CREATION_SKILL_MATERIAL_REQUIRED", "material", "必需的事实或来源"]] as const)("shows a controlled %s preflight reason and permits only a later explicit new submission", async (serverCode, code, phrase) => {
    const project = source(), before = JSON.stringify(project);
    override = (_url, init) => init.method === "POST" ? Response.json({ error: { code: serverCode, message: "PRIVATE_SERVER_DETAIL_MUST_NOT_BE_SHOWN" } }, { status: 400 }) : undefined;
    const failure = await requestCreationSkill({ ...input(), project }).catch(error => error as Error & { code: string });
    expect(failure).toMatchObject({ code });
    expect((failure as Error).message).toContain(phrase);
    expect((failure as Error).message).toContain("未创建任务或调用模型");
    expect((failure as Error).message).toContain("素材已保留");
    expect((failure as Error).message).not.toContain("PRIVATE_SERVER_DETAIL");
    const rejected = originalJob(); expect(rejected.state).toBe("failed");
    expect(posts()).toHaveLength(1); expect(JSON.stringify(project)).toBe(before);
    expect(fetchMock.mock.calls.some(([url]) => String(url).includes("/runtime/runs/"))).toBe(false);
    override = undefined;
    const next = await requestCreationSkill({ ...input(), project });
    expect(next.job.runId).not.toBe(rejected.runId); expect(posts()).toHaveLength(2);
  });
});
