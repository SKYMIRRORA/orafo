import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Project } from "@/lib/studio";
import { api, OrafoApiError } from "./http";
import { pinScriptSource, preparationHash, preparationId, type ScriptSourcePin } from "./script-source";
import { applyPreparationSubject, AUDIT_CATEGORIES, auditPreparation, cancelPreparationJob, loadPreparationRecords, parsePreparationAudit, parsePreparationProposal, preparationCurrent, preparationReviewable, preparationShotChanges, proposePreparation, readOriginalPreparationRun, resumePreparationJob, saveReviewedPreparation, verifiedPreparationShotChanges, type PreparationDraft, type PreparationProposal } from "./script-preparation";
import { snapshotFixture, ids } from "./fixtures";
import { snapshotToProject } from "./mapping";
import type { Snapshot } from "./types";

vi.mock("./http", async (importOriginal) => {
  const original = await importOriginal<typeof import("./http")>();
  return { ...original, api: { ...original.api, request: vi.fn() } };
});

let snap: Snapshot;
let project: Project;
let source: ScriptSourcePin;
let draft: PreparationDraft;
const account = { workspace: { id: "77777777-7777-4777-8777-777777777777" }, user: { id: "88888888-8888-4888-8888-888888888888" }, csrfToken: "test-csrf", role: "owner" };
const runId = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const auditId = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb";
const request = vi.mocked(api.request);
const evidence = () => [{ beatId: source.beats.at(-1)!.id, quote: source.beats.at(-1)!.quote }];
const proposal = (): PreparationProposal => ({ version: 1, title: "来信制作准备", subjects: [{ key: "person1", kind: "character", title: "修复师", description: "林岚是一名修复师", existingId: null, evidence: evidence() }], segments: [{ shotId: ids.shot1, beatIds: source.beats.map((beat) => beat.id), prompt: "林岚坐在窗前拆开来信。", subjects: ["person1"] }], poses: [], voices: [], questions: [] });
const auditBody = () => ({ version: 1 as const, sourceHash: source.documentHash, proposalHash: draft.proposalHash, checks: AUDIT_CATEGORIES.map((category) => ({ category, status: "checked" as const, message: "本章原文范围内检查，没有发现这一项的矛盾。", evidence: evidence() })) });
const run = (id: string, text: string) => ({ id, state: "succeeded", planRevision: 1, modality: "text", goal: "", scope: { projectId: project.id, branchId: ids.branch, objectIds: [project.script.id] }, result: { text }, createdAt: "2026-10-16T00:00:00Z", updatedAt: "2026-10-16T00:00:00Z" });

beforeEach(async () => {
  const disk = new Map<string, string>();
  vi.stubGlobal("localStorage", { getItem: (key: string) => disk.get(key) ?? null, setItem: (key: string, value: string) => disk.set(key, value), removeItem: (key: string) => disk.delete(key) });
  snap = snapshotFixture();
  project = snapshotToProject(snap).project;
  project = { ...project, script: { ...project.script, prompt: "## 故事大纲\n\n来信抵达。\n\n林岚这名修复师坐在窗前拆信。" } };
  snap.entities.find((entity) => entity.id === project.script.id)!.content = project.script.prompt;
  source = await pinScriptSource(project, ids.branch, "outline");
  draft = { id: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", source, proposal: proposal(), proposalHash: await preparationHash(JSON.stringify(proposal())), planRunId: runId, shotSources: [{ id: ids.shot1, promptHash: await preparationHash(String(snap.entities.find((entity) => entity.id === ids.shot1)!.content)) }], audit: null, materials: {} };
  draft.audit = parsePreparationAudit(JSON.stringify(auditBody()), draft, auditId);
  request.mockReset();
  request.mockImplementation((async (method: string, path: string, body?: unknown) => {
    if (path === "/auth/session") return account;
    if (path.startsWith(`/projects/${project.id}?`)) return structuredClone(snap);
    if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
    if (method === "GET" && path.startsWith("/runtime/runs?")) return { runs: [] };
    if (path === "/runtime/runs") {
      const sent = body as { id: string; goal: string };
      return run(sent.id, sent.goal.includes("[[script-preparation-audit:") ? JSON.stringify(auditBody()) : JSON.stringify(proposal()));
    }
    if (method === "POST" && path.endsWith("/commands")) {
      const sent = body as { type: string; payload: Record<string, unknown> };
      const payload = sent.payload;
      if (sent.type === "entity.create") {
        snap.entities.push({ id: payload.id as string, type: payload.type as string, title: payload.title as string, content: payload.content, properties: payload.properties as Record<string, unknown>, revision: 1 });
        snap.boardItems.push({ id: `board-${payload.id}`, entityId: payload.id as string, x: Number(payload.x), y: Number(payload.y), revision: 1 });
      }
      if (sent.type === "entity.update") {
        const entity = snap.entities.find((item) => item.id === payload.id)!;
        Object.assign(entity, { title: payload.title, content: payload.content, revision: entity.revision + 1 });
      }
      if (sent.type === "board.item.delete") snap.boardItems = snap.boardItems.filter((item) => item.id !== payload.id);
      return { revisions: {}, changes: [], projectRevision: 1, commandId: "command" };
    }
    return {};
  }) as typeof api.request);
});

describe("preparation proposal and audit contracts", () => {
  it("accepts existing-shot allocation with exact source paragraph coverage", () => {
    expect(parsePreparationProposal(JSON.stringify(proposal()), source, snap.entities, project.shots.map((shot) => shot.id))).toEqual(proposal());
  });
  it.each(["invented-shot", "duplicate-beat", "missing-beat", "invented-subject", "fake-evidence", "timeline-field", "wrong-existing-type", "inherited-key"])("rejects %s before any mutation", (kind) => {
    const value = proposal();
    if (kind === "invented-shot") value.segments[0].shotId = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee";
    if (kind === "duplicate-beat") value.segments[0].beatIds.push(value.segments[0].beatIds[0]);
    if (kind === "missing-beat") value.segments[0].beatIds.pop();
    if (kind === "invented-subject") value.segments[0].subjects.push("not_found");
    if (kind === "fake-evidence") value.subjects[0].evidence[0].quote = "原文从未出现过这句话";
    if (kind === "timeline-field") Object.assign(value.segments[0], { durationSeconds: 30 });
    if (kind === "wrong-existing-type") value.subjects[0].existingId = ids.shot1;
    if (kind === "inherited-key") { value.subjects[0].key = "constructor"; value.segments[0].subjects = ["constructor"]; }
    expect(() => parsePreparationProposal(JSON.stringify(value), source, snap.entities, project.shots.map((shot) => shot.id))).toThrow();
    expect(request).not.toHaveBeenCalled();
  });
  it("requires a separate audit run, all categories and real quote evidence", () => {
    expect(preparationReviewable(draft)).toBe(true);
    expect(() => parsePreparationAudit(JSON.stringify(auditBody()), draft, runId)).toThrow();
    const partial = auditBody(); partial.checks.pop();
    expect(() => parsePreparationAudit(JSON.stringify(partial), draft, auditId)).toThrow();
    const forged = auditBody(); forged.checks[0].evidence[0].quote = "伪造引文";
    expect(() => parsePreparationAudit(JSON.stringify(forged), draft, auditId)).toThrow("真实原文不符");
    const noEvidence = auditBody(); noEvidence.checks[0].evidence = [];
    expect(() => parsePreparationAudit(JSON.stringify(noEvidence), draft, auditId)).toThrow("缺少原文依据");
  });
  it("keeps insufficient evidence explicit and blocks review on real issues", () => {
    const value = auditBody() as { checks: { category: typeof AUDIT_CATEGORIES[number]; status: "checked" | "not_assessable" | "issue"; message: string; evidence: { beatId: string; quote: string }[] }[] } & ReturnType<typeof auditBody>;
    Object.assign(value.checks[0], { status: "not_assessable", evidence: [], message: "原文没有明确声音设定，无法核定声线。" });
    const parsed = parsePreparationAudit(JSON.stringify(value), draft, auditId);
    expect(parsed.checks[0].status).toBe("not_assessable");
    expect(preparationReviewable({ ...draft, audit: parsed })).toBe(true);
    Object.assign(value.checks[1], { status: "issue", message: "方案与原文人物知识存在矛盾。" });
    expect(preparationReviewable({ ...draft, audit: parsePreparationAudit(JSON.stringify(value), draft, auditId) })).toBe(false);
  });
  it("expires on source or proposal changes", async () => {
    expect(await preparationCurrent(project, ids.branch, draft)).toBe(true);
    expect(await preparationCurrent({ ...project, script: { ...project.script, prompt: "新稿" } }, ids.branch, draft)).toBe(false);
    expect(await preparationCurrent(project, ids.branch, { ...draft, proposal: { ...draft.proposal, title: "改过的方案" } })).toBe(false);
  });
});

describe("real ordinary runs and resumable preparation records", () => {
  it("uses separate text requests for proposal and audit without media budgets", async () => {
    const planned = await proposePreparation(project, ids.branch, "outline", new AbortController().signal);
    draft = planned;
    const audited = await auditPreparation(project, ids.branch, planned, new AbortController().signal);
    expect(audited.audit?.runId).not.toBe(audited.planRunId);
    const calls = request.mock.calls.filter(([method, path]) => method === "POST" && path === "/runtime/runs");
    expect(calls).toHaveLength(2);
    expect(calls[0][2]).toMatchObject({ modality: "text", targetObjectId: project.script.id, budget: { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 0 } });
    expect((calls[0][2] as { goal: string }).goal).toContain("[[script-preparation:v1]]");
    expect((calls[1][2] as { goal: string }).goal).toContain("[[script-preparation-audit:v1]]");
    expect(request.mock.calls.some(([, path]) => path.endsWith("/commands"))).toBe(false);
  });
  it("queries an original run after reload without another POST", async () => {
    const planned = await proposePreparation(project, ids.branch, "outline", new AbortController().signal);
    const loaded = await loadPreparationRecords(project.id, ids.branch);
    expect(loaded.jobs).toHaveLength(1);
    request.mockResolvedValueOnce(account).mockResolvedValueOnce(structuredClone(snap)).mockResolvedValueOnce(run(planned.planRunId, JSON.stringify(planned.proposal)));
    const posts = request.mock.calls.filter(([method]) => method === "POST").length;
    const recovered = await resumePreparationJob(project, ids.branch, loaded.jobs[0], new AbortController().signal);
    expect(recovered.id).toBe(planned.id);
    expect(recovered.shotSources).toEqual(planned.shotSources);
    expect(request.mock.calls.filter(([method]) => method === "POST")).toHaveLength(posts);
  });
  it("saves a real tagged note, then removes only its placement", async () => {
    const note = await saveReviewedPreparation(project, ids.branch, draft);
    expect(note.draft.reviewedAt).toBeTruthy();
    expect(snap.entities.find((entity) => entity.id === draft.id)).toMatchObject({ type: "note", properties: { tags: ["orafo:preparation"] } });
    expect(snap.boardItems.some((item) => item.entityId === draft.id)).toBe(false);
    expect(snap.entities.find((entity) => entity.id === project.script.id)!.content).toBe(project.script.prompt);
    expect((await loadPreparationRecords(project.id, ids.branch)).notes[0].draft.id).toBe(draft.id);
  });
  it("cancels an original pending task against its real plan revision without a new model run", async () => {
    await proposePreparation(project, ids.branch, "outline", new AbortController().signal);
    const { jobs } = await loadPreparationRecords(project.id, ids.branch);
    request.mockResolvedValueOnce(account).mockResolvedValueOnce({ ...run(jobs[0].runId, ""), state: "waiting_external", planRevision: 7 }).mockResolvedValueOnce({ receipt: "accepted" });
    const posts = request.mock.calls.filter(([, path]) => path === "/runtime/runs").length;
    expect(await cancelPreparationJob(jobs[0])).toBe(true);
    expect(request.mock.calls.at(-1)).toEqual(["POST", `/runtime/runs/${jobs[0].runId}/inputs`, { messageId: expect.any(String), kind: "cancel", expectedPlanRevision: 7 }]);
    expect(request.mock.calls.filter(([, path]) => path === "/runtime/runs")).toHaveLength(posts);
  });
  it("does not send a cancellation to a different object's run", async () => {
    await proposePreparation(project, ids.branch, "outline", new AbortController().signal);
    const { jobs } = await loadPreparationRecords(project.id, ids.branch);
    request.mockResolvedValueOnce(account).mockResolvedValueOnce({ ...run(jobs[0].runId, ""), scope: { projectId: project.id, branchId: ids.branch, objectIds: [ids.shot1] } });
    await expect(cancelPreparationJob(jobs[0])).rejects.toThrow("对象身份无法核对");
    expect(request.mock.calls.some(([, path]) => path.endsWith("/inputs"))).toBe(false);
  });
  it("requires saved author review before creating any subject", async () => {
    await expect(applyPreparationSubject(project, ids.branch, draft, "person1", "create")).rejects.toThrow("请先保存");
    expect(request.mock.calls.filter(([, path]) => path.endsWith("/commands"))).toHaveLength(0);
  });
  it("creates one stable real subject and records its actual ID without a media request", async () => {
    draft = (await saveReviewedPreparation(project, ids.branch, draft)).draft;
    const note = await applyPreparationSubject(project, ids.branch, draft, "person1", "create");
    const actual = note.draft.materials.person1;
    expect(actual.entityId).toBe(await preparationId(`preparation-subject:${draft.id}:person1`));
    expect(snap.entities.find((entity) => entity.id === actual.entityId)).toMatchObject({ type: "character", title: "修复师", content: "林岚是一名修复师" });
    const repeated = await applyPreparationSubject(project, ids.branch, note.draft, "person1", "create");
    expect(repeated.draft.materials.person1.entityId).toBe(actual.entityId);
    const creates = request.mock.calls.filter(([, path, body]) => path.endsWith("/commands") && (body as { type: string; payload: { type: string } }).type === "entity.create" && (body as { payload: { type: string } }).payload.type === "character");
    expect(creates).toHaveLength(1);
    expect(request.mock.calls.some(([, path]) => path === "/runtime/runs")).toBe(false);
  });
  it("marks a suggested material as skipped without creating anything (D4-06)", async () => {
    draft = (await saveReviewedPreparation(project, ids.branch, draft)).draft;
    const note = await applyPreparationSubject(project, ids.branch, draft, "person1", "skip");
    expect(note.draft.materials.person1).toEqual({ entityId: "", state: "skipped", revision: 0 });
    const creates = request.mock.calls.filter(([, path, body]) => path.endsWith("/commands") && (body as { type: string; payload: { type: string } }).type === "entity.create" && (body as { payload: { type: string } }).payload.type === "character");
    expect(creates).toHaveLength(0);
    const parsed = (await loadPreparationRecords(project.id, ids.branch)).notes.find((item) => item.draft.id === note.draft.id)?.draft;
    expect(parsed?.materials.person1?.state).toBe("skipped");
  });
  it("recovers creation completed before its progress receipt was saved", async () => {
    draft = (await saveReviewedPreparation(project, ids.branch, draft)).draft;
    const original = request.getMockImplementation()!;
    let loseResponse = true;
    request.mockImplementation((async (...args: Parameters<typeof api.request>) => {
      const result = await original(...args);
      const body = args[2] as { type?: string; payload?: { type?: string } } | undefined;
      if (loseResponse && body?.type === "entity.create" && body.payload?.type === "character") { loseResponse = false; throw new OrafoApiError(0, { code: "network", message: "lost" }); }
      return result;
    }) as typeof api.request);
    await expect(applyPreparationSubject(project, ids.branch, draft, "person1", "create")).rejects.toThrow("暂时连不上本机服务");
    const recovered = await applyPreparationSubject(project, ids.branch, draft, "person1", "create");
    expect(recovered.draft.materials.person1.state).toBe("created");
    expect(snap.entities.filter((entity) => entity.type === "character" && entity.title === "修复师")).toHaveLength(1);
  });
  it("rejects source changes and does not overwrite modified existing shot prompts", async () => {
    draft = (await saveReviewedPreparation(project, ids.branch, draft)).draft;
    draft = (await applyPreparationSubject(project, ids.branch, draft, "person1", "create")).draft;
    const verified = await verifiedPreparationShotChanges(project, ids.branch, draft);
    expect(verified.map(({ expectedPromptHash, ...change }) => change)).toEqual(preparationShotChanges(draft));
    expect(verified[0].expectedPromptHash).toBe(await preparationHash(String(snap.entities.find(entity => entity.id === ids.shot1)!.content)));
    snap.entities.find((entity) => entity.id === ids.shot1)!.content = "用户刚写的新分镜";
    await expect(verifiedPreparationShotChanges(project, ids.branch, draft)).rejects.toThrow("原描述已经改变");
    snap.entities.find((entity) => entity.id === project.script.id)!.content = "另一份新稿";
    await expect(saveReviewedPreparation(project, ids.branch, draft)).rejects.toThrow("章节原文已经变化");
  });
});

describe("A20-N05 cross-browser discover via loadPreparationRecords", () => {
  it("finds unfinished server RunID when local recent-12 is empty without POST", async () => {
    const remoteId = "cccccccc-cccc-4ccc-8ccc-cccccccccccc";
    request.mockImplementation(async (method: string, path: string, body?: unknown) => {
      if (path === "/auth/session") return account;
      if (path.startsWith(`/projects/${project.id}?`)) return structuredClone(snap);
      if (method === "GET" && path.startsWith("/runtime/runs?")) {
        return {
          runs: [{
            id: remoteId,
            state: "running",
            planRevision: 1,
            modality: "text",
            goal: "[[script-preparation:v1]]\n" + JSON.stringify({ source: { title: "来信" } }),
            scope: { projectId: project.id, branchId: ids.branch, objectIds: [project.script.id] },
            createdAt: "2026-10-30T00:00:00Z",
            updatedAt: "2026-10-30T00:00:00Z",
          }],
        };
      }
      if (method === "GET" && path === `/runtime/runs/${remoteId}`) {
        return {
          id: remoteId,
          state: "running",
          planRevision: 1,
          modality: "text",
          goal: "[[script-preparation:v1]]",
          scope: { projectId: project.id, branchId: ids.branch, objectIds: [project.script.id] },
          createdAt: "2026-10-30T00:00:00Z",
          updatedAt: "2026-10-30T00:00:00Z",
        };
      }
      throw new Error(`unexpected ${method} ${path}`);
    });
    const postsBefore = request.mock.calls.filter(([method]) => method === "POST").length;
    const loaded = await loadPreparationRecords(project.id, ids.branch);
    expect(loaded.jobs).toHaveLength(0);
    expect(loaded.discovered).toHaveLength(1);
    expect(loaded.discovered[0].runId).toBe(remoteId);
    expect(loaded.discovered[0].localIndexMiss).toBe(true);
    expect(loaded.discovery.localMissNotLost).toBe(true);
    expect(loaded.discovery.kind).toBe("ready");
    expect(loaded.discovery.message).toMatch(/不判定任务丢失/);
    const original = await readOriginalPreparationRun(remoteId);
    expect(original.id).toBe(remoteId);
    expect(request.mock.calls.filter(([method]) => method === "POST")).toHaveLength(postsBefore);
    expect(request.mock.calls.some(([method, path]) => method === "POST" && path === "/runtime/runs")).toBe(false);
  });
});

