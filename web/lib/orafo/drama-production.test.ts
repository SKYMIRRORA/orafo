import { describe, expect, it, vi } from "vitest";
import { DramaProductionClient, dramaAdoptionProblem, dramaAdoptionReadbackMatches, dramaArtifactCurrent, dramaExecutionForPolicy, dramaTaskBudget, dramaLimits, dramaPurgedCandidateRoute, dramaScope, dramaShotAdoptionProblem, type DramaArtifact, type DramaCandidateRead, type DramaFinding, type DramaPlan, type DramaPrepared, type DramaPreparePolicy, type DramaScope, type DramaShotCandidate } from "./drama-production";
import { createHttp, OrafoApiError } from "./http";
import writingPlanRecheckPrepared from './writing-plan-recheck-prepared.fixture.json';
import { ids, snapshotFixture } from "./fixtures";
import type { Snapshot } from "./types";
import { projectMemoryGoalKey } from "./drama-project-memory";
import { projectKnowledgeGoalKey } from "./drama-project-knowledge";

const id = (n: number) => `91000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const sha = (letter: string) => letter.repeat(64);
const knowledgeRef = { knowledgeId: id(90), revision: 3, documentDigest: sha('a'), permissionRevision: 2, permissionDigest: sha('b') };
const scope: DramaScope = { workspaceId: id(1), userId: id(2), projectId: ids.project, branchId: ids.branch, targetId: ids.story };

it('keeps a writing plan provenance pin from expanding a reviewer or professional budget', () => {
  for (const [taskType, expected] of [['episode.revise', 6], ['script.recheck', 3], ['script.audit', 3], ['professional.episode_writer', 4], ['professional.script_reviewer', 4], ['shot.plan', 6]] as const) expect(dramaTaskBudget(taskType, true).maxSteps).toBe(expected);
});

it('recovers the real ordinary recheck DTO by original GET and keeps its native candidate handoff', async () => {
  // Captured from the isolated real HTTP/PG loopback chain; contains only fictional
  // work and immutable scope IDs, without a session, cookie or credentials.
  const raw = structuredClone(writingPlanRecheckPrepared), localScope = { ...scope, projectId: raw.preparationPolicy.projectId, branchId: raw.preparationPolicy.branchId, targetId: raw.frozen.objectId };
  const identity = [localScope.workspaceId, localScope.userId, localScope.projectId, localScope.branchId, localScope.targetId].join(':'), values = new Map<string, string>();
  const original = { id: raw.commandId, kind: 'prepare', state: 'pending', request: raw.request, planId: raw.request.planId, createdAt: '2026-10-28T08:21:28.993Z' };
  values.set(`orafo:drama-production:v1:${identity}`, JSON.stringify({ version: 1, scope: identity, operations: [original] }));
  const calls: { method: string; path: string }[] = [];
  const fetcher = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => { calls.push({ method: init?.method ?? 'GET', path: String(input) }); return new Response(JSON.stringify(raw), { headers: { 'Content-Type': 'application/json' } }); });
  const client = new DramaProductionClient(localScope, { http: createHttp({ fetchImpl: fetcher }), storage: { getItem: key => values.get(key) ?? null, setItem: (key, value) => { values.set(key, value); } } });
  const result = await client.recover(client.operations()[0]);
  expect(result.prepared?.request.budget.maxSteps).toBe(3); expect(result.prepared?.request.limits?.maxModelSteps).toBe(3);
  expect(result.prepared?.writingPlan).toEqual(raw.writingPlan);
  expect(calls).toEqual([{ method: 'GET', path: `/api/v1/runtime/drama-agents/v1/prepares/${raw.commandId}?projectId=${localScope.projectId}&branchId=${localScope.branchId}` }]);
  expect(client.operations()[0].receipt?.writingPlanContext).toEqual({ schemaVersion: 1, artifactId: raw.writingPlan.artifactId, reviewArtifactId: raw.writingPlan.reviewArtifactId });
  const base = data(), recipient = { ...base.task, id: id(70), generation: 1, state: 'queued', spec: { ...base.task.spec, roleId: 'script_reviewer', localId: 'reviewer', targetObjectId: localScope.targetId } };
  const plan: DramaPlan = { ...base.plan, id: raw.request.planId, scope: { ...localScope, actorId: localScope.userId, objectIds: [localScope.targetId], allowGeneration: false, allowedTools: [] }, tasks: [recipient], artifacts: [{ ...base.artifact, id: raw.request.candidateArtifactId }] };
  const admission = { id: id(71), kind: 'admit', state: 'accepted', request: { prepareCommandId: raw.commandId }, planId: plan.id, receipt: { taskId: recipient.id, generation: recipient.generation, planId: plan.id, inputDigest: raw.inputDigest }, createdAt: '2026-10-28T08:22:00.000Z' };
  values.set(`orafo:drama-production:v1:${identity}`, JSON.stringify({ version: 1, scope: identity, operations: [...client.operations(), admission] }));
  expect(client.pendingHandoff(plan)).toMatchObject({ purpose: 'candidate_for_review', artifact: { id: raw.request.candidateArtifactId }, recipient: { id: recipient.id } });
  expect(calls).toHaveLength(1);
});
function data() {
  const basis = snapshotFixture();
  basis.scripts = [{ id: id(3), entityId: ids.story, revision: 7, document: { schemaVersion: 1, blocks: [{ id: id(4), kind: "action", text: "原文", contentRevision: 3, metadata: "保留" }], scenes: [] } } as never];
  const task = { id: id(5), planId: id(6), generation: 2, revision: 4, runId: id(7), state: "succeeded", spec: { localId: "writer", roleId: "screenwriter", targetObjectId: ids.story, goal: "只改一块" }, frozen: { objectId: ids.story, objectRevision: 1 }, createdAt: "2026-10-23T00:00:00Z" };
  const artifact = { id: id(8), taskId: task.id, generation: 2, runId: task.runId, kind: "drama.role.result", report: { schemaVersion: 1, taskType: "episode.revise", inputDigest: sha("a"), payload: { mode: "patch" } }, refs: [], checks: [], contractPassed: true, sourceRevision: 1, disposition: "delivered", createdAt: "2026-10-23T00:00:00Z" } as unknown as DramaArtifact;
  const reviewTask = { ...task, id: id(9), runId: id(10), generation: 1, spec: { ...task.spec, localId: "reviewer", roleId: "script_reviewer", goal: "独立复验" } };
  const reviewArtifact = { ...artifact, id: id(11), taskId: reviewTask.id, generation: 1, runId: reviewTask.runId, report: { schemaVersion: 1, taskType: "script.recheck", inputDigest: sha("r"), payload: { verdict: "passed", findings: [] } } };
  const plan = { id: id(6), runId: id(12), revision: 8, scope: { ...scope, actorId: scope.userId, objectIds: [ids.story] }, domainProfile: { kind: "drama-agents-v1" }, spec: { goal: "同一原计划", tasks: [task.spec, reviewTask.spec] }, tasks: [task, reviewTask], artifacts: [artifact, reviewArtifact], state: "succeeded", handoffs: [], inputs: [] } as unknown as DramaPlan;
  const before = { blockId: id(4), kind: "action", sceneId: "scene-1", speakerId: null, text: "原文\r\n原标点。" };
  const after = { ...before, text: "改后原文。" };
  const read: DramaCandidateRead = { candidate: { artifactId: artifact.id, taskId: task.id, generation: 2, runId: task.runId, inputDigest: sha("a"), artifactDigest: sha("b"), baseRefId: "script-source", baseSource: { kind: "script", id: id(3), revision: 7, digest: sha("c") }, baseDocumentDigest: sha("d"), contentDigest: sha("e"), mode: "patch", baseView: { blocks: [before] }, view: { scriptRefId: "candidate-script", scriptRevision: 2, documentDigest: sha("e"), blocks: [after] }, patches: [{ op: "replace_block", blockId: id(4), expectedContentRevision: 7, newBlocks: [after] }], changes: [{ op: "replace_block", blockId: id(4), resultBlockIds: [id(4)] }], retiredBlockIds: [], findingIds: [id(13)] }, reviews: [{ artifactId: reviewArtifact.id, taskId: reviewTask.id, generation: 1, runId: reviewTask.runId, candidateArtifactId: artifact.id, eligible: true, reason: "全部原问题已独立复验", report: reviewArtifact.report! }], adoption: null };
  const finding: DramaFinding = { id: id(13), taskId: reviewTask.id, generation: 1, artifactId: reviewArtifact.id, finding: { code: "SCRIPT_NOT_VISIBLE", expectedChange: "写成可见行动" }, resolved: false, targetTaskId: task.id, targetGeneration: 2, targetInputDigest: sha("a") };
  const shotRead: DramaShotCandidate = { planId: plan.id, artifactId: artifact.id, taskId: task.id, generation: task.generation, runId: task.runId, sourceEntityId: scope.targetId, sourceDocumentId: id(3), expectedEntityRevision: basis.entities.find(value => value.id === scope.targetId)!.revision, expectedDocumentRevision: 7, expectedDocumentDigest: sha("d"), requirementChoices: [{ id: id(50), revision: 1, text: "信封场面", disposition: "active", anchor: { blockId: id(4), quote: "原文" } }], payload: { kind: "shot_plan", shots: [{ shotId: "shot-local-a", executionBlockers: ["视频能力未确认"] }], openDecisions: ["等待用户选择音乐"] }, shots: [{ shotId: "shot-local-a", proposalId: id(51), title: "封口特写", description: "手停住。\n人物视线落向破损封口，保留停顿。", durationSeconds: 4 }], adoptable: true, blockers: [], adoption: null };
  return { basis, plan, task: plan.tasks![0], artifact, read, finding, shotRead };
}
function harness() {
  const fixture = data(), values = new Map<string, string>(), prepares = new Map<string, DramaPrepared>(), receipts = new Map<string, { method: string; receipt: unknown }>();
  const storage = { getItem: (key: string) => values.get(key) ?? null, setItem: vi.fn((key: string, value: string) => { values.set(key, value); }) };
  let unknown = "";
  const policy: DramaPreparePolicy = { projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.targetId, taskType: "episode.revise", roleId: "episode_writer", roleRevision: 1, available: true, policyDigest: sha("f"), definitionSource: "legacy_builtin", limits: { ...dramaLimits } };
  const currentPolicy = (taskType: string) => ({ ...policy, taskType, roleId: taskType.startsWith("shot.") ? "director" : taskType.startsWith("script.") ? "script_reviewer" : "episode_writer", limits: { ...policy.limits } });
  const calls: { method: string; path: string; body?: Record<string, unknown> }[] = [];
  const request = vi.fn(async (method: string, path: string, input?: unknown): Promise<unknown> => {
    const body = input as Record<string, unknown> | undefined;
    calls.push({ method, path, ...(body ? { body } : {}) });
    if (method === "GET") {
      if (path.includes("/prepare-policy?")) return currentPolicy(new URL(path, "http://fixture").searchParams.get("taskType")!);
      if (path.startsWith("/runtime/plans?")) return { plans: [fixture.plan] };
      if (path === `/projects/${ids.project}`) return fixture.basis;
      if (path.endsWith(`/plans/${fixture.plan.id}`)) return fixture.plan;
      if (path.endsWith("/findings")) return { findings: [fixture.finding] };
      if (path.includes("/prepares/")) { const saved = prepares.get(path.split("/prepares/")[1].split("?")[0]); if (!saved) throw new OrafoApiError(404, { code: "not_found", message: "不存在" }); return saved; }
      if (path.includes("/commands/")) { const saved = receipts.get(path.split("/commands/")[1].split("?")[0]); if (!saved) throw new OrafoApiError(404, { code: "not_found", message: "不存在" }); return saved; }
      if (path.includes("/adoptions/")) return receipts.get(path.split("/adoptions/")[1].split("?")[0])?.receipt;
      if (path.includes(`/shot-candidates/${fixture.artifact.id}?`)) return { candidate: fixture.shotRead };
      if (path.endsWith(`/candidates/${fixture.artifact.id}`)) { const { findingIds, retiredBlockIds: _retired, ...candidate } = fixture.read.candidate; return { candidate, reviews: fixture.read.reviews, findingIds, adoption: fixture.read.adoption }; }
    }
    if (method === "POST" && body) {
      expect([...values.values()].some(value => value.includes(String(body.commandId)) && value.includes('"state":"pending"'))).toBe(true);
      if (unknown === "before") throw new OrafoApiError(0, { code: "network", message: "原请求未知" });
      let result: unknown;
      if (path.endsWith("/plans/prepare")) {
        result = { commandId: body.commandId, inputDigest: sha("a"), configurationId: "text-config", roleId: currentPolicy(String(body.taskType)).roleId, request: { ...body }, preparationPolicy: currentPolicy(String(body.taskType)), resources: [], frozen: { objectId: ids.story, objectRevision: body.expectedObjectRevision }, inputVector: {}, approvalRequired: "text", ...(body.memoryRetrieval ? { memorySelections: [{ schemaVersion: 1, pin: body.memoryRetrieval, scopeDigest: sha("e"), entries: [], inherited: false }] } : {}), ...(body.knowledgePreview ? { knowledgeSelections: [{ schemaVersion: 1, pin: body.knowledgePreview, entries: [knowledgeRef], inherited: false }] } : {}) };
        prepares.set(String(body.commandId), result as DramaPrepared);
      } else if (path.endsWith("/plans")) {
        const prepare = prepares.get(String(body.prepareCommandId))!;
        result = { commandId: body.commandId, planId: prepare.request.planId || body.commandId, taskId: id(30), generation: 1, runId: id(31), inputDigest: sha("a") };
        receipts.set(String(body.commandId), { method: "admit", receipt: result });
      } else if (path.endsWith("/reworks/prepare")) {
        result = { id: id(32), targetTaskId: body.targetTaskId, generation: body.generation, inputDigest: body.inputDigest, targetTaskType: "episode.revise", findingIds: body.findingIds, retainTaskIds: [], invalidateTaskIds: [], requiresAdmission: true, reason: body.reason };
        receipts.set(String(body.commandId), { method: "rework.prepare", receipt: result });
      } else if (path.endsWith("/handoffs")) {
        result = { offerId: id(33), action: body.action, purpose: body.purpose, artifactId: body.artifactId, artifactDigest: sha("b"), recipientTaskId: body.recipientTaskId, recipientGeneration: body.recipientGeneration, inputDigest: body.expectedInputDigest, validationPassed: body.action !== "offer" };
        receipts.set(String(body.commandId), { method: "handoff", receipt: result });
      } else if (path.endsWith("/adopt") || path.includes("/shot-candidates/") && path.includes("/adopt?")) {
        result = { commandId: body.commandId, projectRevision: 10, revisions: path.includes("/shot-candidates/") ? { [id(3)]: 8, [id(80)]: 1 } : { [ids.story]: 2, [id(3)]: 8 } };
        receipts.set(String(body.commandId), { method: "adopt", receipt: result });
      }
      if (unknown === "after") throw new OrafoApiError(0, { code: "network", message: "回执丢失" });
      return result;
    }
    throw new Error(`unexpected ${method} ${path}`);
  });
  const client = () => new DramaProductionClient(scope, { http: { request } as never, storage });
  return { ...fixture, values, storage, request, calls, prepares, receipts, policy, client, fail: (mode: string) => { unknown = mode; } };
}

describe("original drama Production client", () => {
  it("prepares only a confirmed current goal/task memory pin and preserves actual body-free references", async () => {
    const h = harness(); h.policy.memoryPolicy = { mode: "confirmed_project", maxEntries: 20, maxCharacters: 8000 };
    const selection = { schemaVersion: 1 as const, pin: { id: id(70), digest: sha("a") }, scopeDigest: sha("e"), entries: [], inherited: false }, goal = "明确要求";
    const originalRequest = h.request.getMockImplementation()!;
    h.request.mockImplementation(async (method, path, input) => { const result = await originalRequest(method, path, input) as Record<string, unknown>; if (method === "POST" && path.endsWith("/plans/prepare")) { const returnedRequest = result.request as Record<string, unknown>, pin = returnedRequest.memoryRetrieval as { id: string; digest: string }; returnedRequest.memoryRetrieval = { digest: pin.digest, id: pin.id }; } return result; });
    const prepared = await h.client().prepare({ taskType: "episode.revise", goal, basis: h.basis, memory: { key: projectMemoryGoalKey("episode.revise", goal), selection } });
    expect(prepared.request.memoryRetrieval).toEqual(selection.pin); expect(prepared.memorySelections).toEqual([selection]);
    expect(h.calls.find(value => value.method === "POST")?.body).not.toHaveProperty("memorySelections");
    const stale = harness(); stale.policy.memoryPolicy = { mode: "confirmed_project" };
    await expect(stale.client().prepare({ taskType: "shot.plan", goal, basis: stale.basis, memory: { key: projectMemoryGoalKey("episode.revise", goal), selection } })).rejects.toMatchObject({ code: "stale" }); expect(stale.calls.filter(value => value.method === "POST")).toEqual([]);
    const disabled = harness(); disabled.policy.memoryPolicy = { mode: "disabled" };
    await expect(disabled.client().prepare({ taskType: "episode.revise", goal, basis: disabled.basis, memory: { key: projectMemoryGoalKey("episode.revise", goal), selection } })).rejects.toMatchObject({ code: "stale" });
  });
  it("normalizes public nil memory-reference arrays while retaining strict pin and entry validation", async () => {
    const h = harness(); h.policy.memoryPolicy = { mode: "confirmed_project" };
    const request = h.request.getMockImplementation()!;
    h.request.mockImplementation(async (method, path, input) => { const raw = await request(method, path, input) as Record<string, unknown>; if (method === "POST" && path.endsWith("/plans/prepare")) raw.memorySelections = [{ schemaVersion: 1, pin: { id: id(70), digest: sha("a") }, scopeDigest: sha("e"), entries: null, inherited: false }]; return raw; });
    const prepared = await h.client().prepare({ taskType: "episode.revise", goal: "空组旧回执", basis: h.basis });
    expect(prepared.memorySelections?.[0].entries).toEqual([]);
    const bad = harness(), original = bad.request.getMockImplementation()!;
    bad.request.mockImplementation(async (method, path, input) => { const raw = await original(method, path, input) as Record<string, unknown>; if (method === "POST" && path.endsWith("/plans/prepare")) raw.memorySelections = [{ schemaVersion: 1, pin: { id: id(70), digest: sha("a") }, scopeDigest: sha("e"), entries: [{ memoryId: id(71), revision: 1, valueSHA256: "tampered" }], inherited: false }]; return raw; });
    await expect(bad.client().prepare({ taskType: "episode.revise", goal: "坏引用", basis: bad.basis })).rejects.toMatchObject({ code: "pending" });
  });
  it.each(["writer", "director"])("recognizes purged %s candidate metadata without reconstituting missing bodies or posting", async kind => {
    const h = harness(); h.artifact.report!.taskType = kind === "writer" ? "episode.revise" : "shot.plan";
    const metadata = { artifactId: h.artifact.id, taskId: h.artifact.taskId, generation: h.artifact.generation, runId: h.artifact.runId, sourceEntityId: scope.targetId, memoryInvalidated: true, memoryPayloadDeleted: true };
    h.request.mockResolvedValueOnce({ candidate: metadata, memoryPayloadDeleted: true, reviews: [], findingIds: [], adoption: null });
    await expect(kind === "writer" ? h.client().readCandidate(h.plan, h.artifact) : h.client().readShotCandidate(h.plan, h.artifact)).rejects.toMatchObject({ name: "DramaPayloadDeletedError", metadata: { ...metadata, planId: h.plan.id } });
    expect(h.calls).toEqual([]); expect(h.request).toHaveBeenCalledTimes(1); expect(h.request.mock.calls[0][0]).toBe("GET");
  });
  it.each(["episode_writer", "director"])("maps a purged %s artifact with no taskType only to its original read-only identity route", async role => {
    const h = harness(); h.task.spec.roleId = role; h.artifact.report = { memoryPayloadDeleted: true, payloadDeleted: true };
    const route = role === "director" ? "shot-candidates" : "candidates";
    expect(dramaPurgedCandidateRoute(scope, h.plan, h.artifact)).toBe(route);
    const metadata = { artifactId: h.artifact.id, taskId: h.artifact.taskId, generation: h.artifact.generation, runId: h.artifact.runId, sourceEntityId: scope.targetId, memoryInvalidated: true, memoryPayloadDeleted: true };
    h.request.mockResolvedValueOnce({ candidate: metadata });
    expect(await h.client().readPurgedCandidate(h.plan, h.artifact)).toMatchObject(metadata); expect(h.request.mock.calls[0][0]).toBe("GET"); expect(h.request.mock.calls[0][1]).toContain(`/${route}/${h.artifact.id}?`); expect(h.request).toHaveBeenCalledTimes(1);
    expect(dramaPurgedCandidateRoute(scope, h.plan, { ...h.artifact, runId: id(96) })).toBeNull();
    expect(dramaPurgedCandidateRoute({ ...scope, targetId: id(97) }, h.plan, h.artifact)).toBeNull();
    expect(dramaPurgedCandidateRoute(scope, h.plan, { ...h.artifact, kind: "image" })).toBeNull();
    h.task.spec.roleId = "script_reviewer"; expect(dramaPurgedCandidateRoute(scope, h.plan, h.artifact)).toBeNull();
  });
  it("refuses to turn a purged identity response into restored full body or borrow another source", async () => {
    const h = harness(); h.task.spec.roleId = "episode_writer"; h.artifact.report = { memoryPayloadDeleted: true };
    h.request.mockResolvedValueOnce({ candidate: h.read.candidate }); await expect(h.client().readPurgedCandidate(h.plan, h.artifact)).rejects.toMatchObject({ code: "invalid" });
    h.request.mockResolvedValueOnce({ candidate: { artifactId: h.artifact.id, taskId: h.artifact.taskId, generation: h.artifact.generation, runId: h.artifact.runId, sourceEntityId: id(98), memoryInvalidated: true, memoryPayloadDeleted: true } }); await expect(h.client().readPurgedCandidate(h.plan, h.artifact)).rejects.toMatchObject({ code: "scope" });
    expect(h.request.mock.calls.every(call => call[0] === "GET")).toBe(true);
  });
  it("cleans historical adoption changes from the browser journal and never uses that copy as current canonical content", async () => {
    const h = harness(); await h.client().prepare({ taskType: "episode.revise", goal: "原要求", basis: h.basis });
    const [slot, saved] = [...h.values.entries()][0], data = JSON.parse(saved); data.operations.push({ id: id(95), kind: "adopt", state: "accepted", createdAt: "2026-10-24T00:00:00Z", request: { commandId: id(95) }, receipt: { commandId: id(95), projectRevision: 2, revisions: { [ids.story]: 2 }, changes: [{ content: "应移除的派生正文" }] } }); h.values.set(slot, JSON.stringify(data));
    expect(h.client().operations().at(-1)?.receipt).not.toHaveProperty("changes"); expect(h.values.get(slot)).not.toContain("应移除的派生正文");
  });
  it("blocks adoption and subsequent dispatch after original memory invalidation", async () => {
    const h = harness(); h.read.candidate.memoryInvalidated = true; h.shotRead.memoryInvalidated = true;
    expect(dramaAdoptionProblem(scope, h.basis, h.read.candidate, h.read.reviews[0])).toContain("失效"); expect(dramaShotAdoptionProblem(scope, h.basis, h.shotRead, id(50))).toContain("失效");
    await expect(h.client().prepare({ taskType: "script.recheck", goal: "复验", basis: h.basis, plan: h.plan, candidate: h.read.candidate })).rejects.toMatchObject({ code: "stale" }); expect(h.calls).toHaveLength(0);
  });
  it("shows an actionable explicit source precondition failure without creating a command or changing its identity journal", async () => {
    const h = harness(); h.request.mockRejectedValueOnce(new OrafoApiError(409, { code: "drama_script_document_required", message: "请先开启完整结构化剧本，并把非空正文分配到真实场景。" }));
    await expect(h.client().prepare({ taskType: "shot.plan", goal: "规划", basis: h.basis })).rejects.toMatchObject({ code: "rejected", message: "请先开启完整结构化剧本，并把非空正文分配到真实场景。" });
    expect(h.client().operations()).toEqual([]); expect(h.storage.setItem).not.toHaveBeenCalled(); expect(h.request).toHaveBeenCalledTimes(1); expect(h.request.mock.calls[0][0]).toBe("GET");
  });
  it.each([401, 403, 404, 408, 425, 429])("preserves original HTTP %s identity/access semantics on policy GET without POST", async status => {
    const h = harness(), error = new OrafoApiError(status, { code: "original", message: "原访问结果" }); h.request.mockRejectedValueOnce(error);
    await expect(h.client().prepare({ taskType: "shot.plan", goal: "规划", basis: h.basis })).rejects.toBe(error);
    expect(h.client().operations()).toEqual([]); expect(h.storage.setItem).not.toHaveBeenCalled(); expect(h.request).toHaveBeenCalledTimes(1); expect(h.request.mock.calls[0][0]).toBe("GET");
  });
  it("gives only director tasks a six-call ceiling and permits a smaller active policy without silently expanding writer budgets", async () => {
    const h = harness(); h.policy.limits.maxModelSteps = 8;
    const director = await h.client().prepare({ taskType: "shot.plan", goal: "先场面设计，再覆盖与分镜", basis: h.basis });
    expect(director.roleId).toBe("director"); expect(director.request.budget.maxSteps).toBe(6); expect(director.request.limits?.maxModelSteps).toBe(6);
    expect(h.calls.find(call => call.method === "POST")?.body).toMatchObject({ taskType: "shot.plan", expectedPolicyDigest: sha("f") });
    const small = harness(); small.policy.limits.maxModelSteps = 2;
    small.artifact.report!.taskType = "shot.plan";
    expect((await small.client().prepare({ taskType: "shot.revise", goal: "核对后修订分镜", basis: small.basis, plan: small.plan, shotCandidate: small.shotRead })).request.budget.maxSteps).toBe(2);
    const writer = harness(); writer.policy.limits.maxModelSteps = 8;
    expect((await writer.client().prepare({ taskType: "episode.revise", goal: "只改原句", basis: writer.basis })).request.budget.maxSteps).toBe(3);
  });
  it("binds an opened shot.plan candidate as candidateArtifactId when preparing shot.revise", async () => {
    const h = harness(); h.artifact.report!.taskType = "shot.plan";
    const prepared = await h.client().prepare({ taskType: "shot.revise", goal: "按已打开规划修订分镜", basis: h.basis, plan: h.plan, shotCandidate: h.shotRead });
    expect(prepared.request.candidateArtifactId).toBe(h.artifact.id);
    expect(h.calls.find(call => call.method === "POST")?.body).toMatchObject({ taskType: "shot.revise", candidateArtifactId: h.artifact.id, planId: h.plan.id });
  });
  it("refuses shot.revise without a prior shot candidate and refuses non-shot producers", async () => {
    const h = harness();
    await expect(h.client().prepare({ taskType: "shot.revise", goal: "缺先验", basis: h.basis, plan: h.plan })).rejects.toMatchObject({ code: "invalid" });
    expect(h.calls).toHaveLength(0);
    h.artifact.report!.taskType = "episode.revise";
    await expect(h.client().prepare({ taskType: "shot.revise", goal: "错类型", basis: h.basis, plan: h.plan, shotCandidate: h.shotRead })).rejects.toMatchObject({ code: "scope" });
    expect(h.calls).toHaveLength(0);
  });
  it("refuses combining shotCandidate with script candidate, professional, writing plan or rework", async () => {
    const h = harness(); h.artifact.report!.taskType = "shot.plan";
    await expect(h.client().prepare({ taskType: "shot.revise", goal: "混用", basis: h.basis, plan: h.plan, shotCandidate: h.shotRead, candidate: h.read.candidate })).rejects.toMatchObject({ code: "scope" });
    await expect(h.client().prepare({ taskType: "shot.plan", goal: "仅修订可绑", basis: h.basis, plan: h.plan, shotCandidate: h.shotRead })).rejects.toMatchObject({ code: "scope" });
    expect(h.calls).toHaveLength(0);
  });
  it("blocks shot.revise prepare after original shot memory invalidation", async () => {
    const h = harness(); h.artifact.report!.taskType = "shot.plan"; h.shotRead.memoryInvalidated = true;
    await expect(h.client().prepare({ taskType: "shot.revise", goal: "失效", basis: h.basis, plan: h.plan, shotCandidate: h.shotRead })).rejects.toMatchObject({ code: "stale" });
    expect(h.calls).toHaveLength(0);
  });
    it("reads an actual director proposal as GET only and preserves local shot ids separately from deterministic proposal ids", async () => {
    const h = harness(); h.artifact.report!.taskType = "shot.plan";
    const candidate = await h.client().readShotCandidate(h.plan, h.artifact);
    expect(candidate.shots[0]).toMatchObject({ shotId: "shot-local-a", proposalId: id(51) });
    expect(candidate.payload.shots[0].executionBlockers).toEqual(["视频能力未确认"]);
    expect(h.calls).toHaveLength(1); expect(h.calls[0].method).toBe("GET"); expect(h.calls[0].path).toContain(`shot-candidates/${h.artifact.id}?projectId=${scope.projectId}&branchId=${scope.branchId}`); expect(h.storage.setItem).not.toHaveBeenCalled();
  });
  it.each(["artifactId", "taskId", "runId", "sourceEntityId"] as const)("refuses a director candidate with a foreign %s instead of borrowing another result", async field => {
    const h = harness(); h.artifact.report!.taskType = "shot.plan"; h.shotRead[field] = id(99);
    await expect(h.client().readShotCandidate(h.plan, h.artifact)).rejects.toMatchObject({ code: "scope" });
    expect(h.calls.every(call => call.method === "GET")).toBe(true);
  });
  it("persists an explicit director adoption identity and sends only the fixed initial-only selection, never client-authored shots", async () => {
    const h = harness(); h.artifact.report!.taskType = "shot.plan";
    const result = await h.client().adoptShots(h.plan, h.shotRead, h.basis, id(50));
    expect(result.revisions[id(3)]).toBe(8); expect(result.revisions).not.toHaveProperty(ids.story);
    expect(h.calls[0].body).toMatchObject({ mode: "initial_only", confirmed: true, requirementId: id(50), expectedEntityRevision: h.shotRead.expectedEntityRevision, expectedDocumentRevision: 7, expectedDocumentDigest: sha("d"), editLeases: [] });
    for (const field of ["shots", "document", "payload", "blocks"]) expect(h.calls[0].body).not.toHaveProperty(field);
    expect(h.client().operations()[0]).toMatchObject({ kind: "shot_adopt", state: "accepted", planId: h.plan.id, artifactId: h.artifact.id, sourceDocumentId: id(3) });
  });
  it("recovers an unknown director adoption by GET on the original candidate and command without a new POST", async () => {
    const h = harness(); h.artifact.report!.taskType = "shot.plan"; h.fail("after");
    await expect(h.client().adoptShots(h.plan, h.shotRead, h.basis, id(50))).rejects.toMatchObject({ code: "pending" });
    const original = h.client().operations()[0]; h.fail("");
    const recovered = await h.client().recover(original);
    expect(recovered.adopted?.commandId).toBe(original.id); expect(h.calls.map(value => value.method)).toEqual(["POST", "GET"]);
    expect(h.calls[1].path).toContain(`/shot-candidates/${h.artifact.id}/adoptions/${original.id}?projectId=${scope.projectId}&branchId=${scope.branchId}`);
    await expect(h.client().adoptShots(h.plan, h.shotRead, h.basis, id(50))).rejects.toMatchObject({ code: "pending" });
    expect(h.calls.filter(value => value.method === "POST")).toHaveLength(1);
  });
  it.each(["stale-entity", "stale-document", "wrong-requirement", "inactive-requirement", "blocked", "prior-generation", "already-adopted"])("blocks %s director adoption before POST", async mode => {
    const h = harness(); h.artifact.report!.taskType = "shot.plan";
    if (mode === "stale-entity") h.shotRead.expectedEntityRevision++;
    if (mode === "stale-document") h.shotRead.expectedDocumentRevision++;
    if (mode === "inactive-requirement") h.shotRead.requirementChoices[0].disposition = "stale";
    if (mode === "blocked") { h.shotRead.adoptable = false; h.shotRead.blockers = ["同一场景已有镜头，不能覆盖或追加"]; }
    if (mode === "prior-generation") h.plan.tasks![0].generation++;
    if (mode === "already-adopted") h.shotRead.adoption = { commandId: id(70), result: { commandId: id(70), projectRevision: 2, revisions: {} } };
    await expect(h.client().adoptShots(h.plan, h.shotRead, h.basis, mode === "wrong-requirement" ? id(99) : id(50))).rejects.toBeInstanceOf(Error);
    expect(h.request).not.toHaveBeenCalled();
  });
  it("verifies a director readback against the original source document revision without inventing an entity write", async () => {
    const h = harness(); h.artifact.report!.taskType = "shot.plan";
    expect(dramaShotAdoptionProblem(scope, h.basis, h.shotRead, id(50))).toBeNull();
    h.shotRead.adoption = { commandId: id(70), result: { commandId: id(70), projectRevision: 2, revisions: { [id(3)]: 8 } } };
    expect((await h.client().readShotCandidate(h.plan, h.artifact)).adoption?.result.revisions).toEqual({ [id(3)]: 8 });
    expect(dramaAdoptionReadbackMatches(scope, h.basis, { [id(3)]: 8 }, id(3))).toBe(false);
    (h.basis.scripts![0] as unknown as { revision: number }).revision = 8;
    expect(dramaAdoptionReadbackMatches(scope, h.basis, { [id(3)]: 8 }, id(3))).toBe(true);
    expect(dramaAdoptionReadbackMatches(scope, h.basis, { [id(3)]: 8 }, id(99))).toBe(false);
    expect(dramaAdoptionReadbackMatches({ ...scope, branchId: id(99) }, h.basis, { [id(3)]: 8 }, id(3))).toBe(false);
    expect(dramaAdoptionReadbackMatches(scope, h.basis, { [id(3)]: 8 })).toBe(false);
  });
  it("opens plans, original candidates and findings using GET only, with top-level durable finding ids", async () => {
    const h = harness(), client = h.client();
    const [plans, basis] = await Promise.all([client.list(), client.readBasis()]);
    expect(plans[0].id).toBe(h.plan.id); expect(basis).toBe(h.basis);
    const plan = await client.readPlan(h.plan.id), read = await client.readCandidate(plan, h.artifact), findings = await client.findings(plan);
    expect(read.candidate.findingIds).toEqual([h.finding.id]); expect(read.candidate.baseView.blocks[0].text).toBe("原文\r\n原标点。"); expect(findings[0].targetTaskId).toBe(h.task.id);
    expect(h.calls.every(call => call.method === "GET")).toBe(true); expect(h.storage.setItem).not.toHaveBeenCalled();
  });
  it.each(["workspaceId", "actorId", "projectId", "branchId"])("does not hydrate or expose a foreign %s from the summary list", async key => {
    const h = harness(); (h.plan.scope as unknown as Record<string, unknown>)[key] = id(99);
    expect(await h.client().list()).toEqual([]); expect(h.calls).toHaveLength(1); expect(h.calls[0].method).toBe("GET");
  });
  it("hydrates a real summary with spec targets and no task/artifact rows through the original dedicated plan GET", async () => {
    const h = harness();
    const { tasks: _tasks, artifacts: _artifacts, ...summary } = h.plan;
    h.request.mockImplementationOnce(async () => ({ plans: [summary] }));
    const plans = await h.client().list();
    expect(plans).toHaveLength(1); expect(plans[0].id).toBe(h.plan.id); expect(plans[0].tasks?.[0].id).toBe(h.task.id); expect(plans[0].artifacts?.[0].id).toBe(h.artifact.id);
    expect(h.calls).toEqual([{ method: "GET", path: `/runtime/drama-agents/v1/plans/${h.plan.id}` }]);
    expect(h.request).toHaveBeenNthCalledWith(1, "GET", expect.stringContaining("/runtime/plans?")); expect(h.request).toHaveBeenNthCalledWith(2, "GET", `/runtime/drama-agents/v1/plans/${h.plan.id}`); expect(h.storage.setItem).not.toHaveBeenCalled();
  });
  it("refuses another candidate generation or an unbound review instead of displaying it", async () => {
    const h = harness(); h.read.candidate.generation++;
    await expect(h.client().readCandidate(h.plan, h.artifact)).rejects.toMatchObject({ code: "scope" });
    h.read.candidate.generation--; h.read.reviews[0].candidateArtifactId = id(99);
    await expect(h.client().readCandidate(h.plan, h.artifact)).rejects.toMatchObject({ code: "scope" });
  });
  it("recovers persisted adoption history by GET even when the current draft and review generation have advanced", async () => {
    const h = harness();
    h.read.adoption = { artifactId: h.artifact.id, commandId: id(80), reviewArtifactId: h.read.reviews[0].artifactId, result: { commandId: id(80), projectRevision: 10, revisions: { [ids.story]: 2, [id(3)]: 8 } }, appliedAt: "2026-10-23T10:00:00Z" };
    h.read.reviews[0].eligible = false;
    const current = h.basis.entities.find(entity => entity.id === ids.story)!; current.content = "作者后来保存的新稿"; current.revision = 3;
    (h.basis.scripts![0] as unknown as { revision: number }).revision = 9;
    const read = await h.client().readCandidate(h.plan, h.artifact);
    expect(read.adoption?.commandId).toBe(id(80)); expect(read.adoption?.result.revisions[ids.story]).toBe(2); expect(current.content).toBe("作者后来保存的新稿");
    await expect(h.client().adopt(h.plan, read, read.reviews[0], h.basis)).rejects.toMatchObject({ code: "stale" });
    expect(h.calls.every(call => call.method === "GET")).toBe(true); expect(h.storage.setItem).not.toHaveBeenCalled();
  });
  it.each(["2026-10-23T18:24:54.014418+08:00", "2026-10-23T10:24:54.014418+00:00"])("accepts the original Go RFC3339 adoption timestamp %s without rewriting it", async appliedAt => {
    const h = harness();
    h.read.adoption = { artifactId: h.artifact.id, commandId: id(80), reviewArtifactId: h.read.reviews[0].artifactId, result: { commandId: id(80), projectRevision: 10, revisions: { [ids.story]: 2, [id(3)]: 8 } }, appliedAt };
    const read = await h.client().readCandidate(h.plan, h.artifact);
    expect(read.adoption?.appliedAt).toBe(appliedAt); expect(read.adoption?.commandId).toBe(id(80)); expect(h.calls.every(call => call.method === "GET")).toBe(true);
  });
  it.each(["2026-10-23T18:24:54.014418", "not-a-date", "2026-99-23T18:24:54+08:00"])("rejects an adoption timestamp without a valid explicit timezone/date: %s", async appliedAt => {
    const h = harness();
    h.read.adoption = { artifactId: h.artifact.id, commandId: id(80), reviewArtifactId: h.read.reviews[0].artifactId, result: { commandId: id(80), projectRevision: 10, revisions: { [ids.story]: 2, [id(3)]: 8 } }, appliedAt };
    await expect(h.client().readCandidate(h.plan, h.artifact)).rejects.toMatchObject({ code: "invalid" }); expect(h.calls.every(call => call.method === "GET")).toBe(true);
  });
  it.each(["command", "artifact", "review", "target"])("rejects adoption history with a mismatched %s identity", async field => {
    const h = harness();
    h.read.adoption = { artifactId: h.artifact.id, commandId: id(80), reviewArtifactId: h.read.reviews[0].artifactId, result: { commandId: id(80), projectRevision: 10, revisions: { [ids.story]: 2, [id(3)]: 8 } }, appliedAt: "2026-10-23T10:00:00Z" };
    if (field === "command") h.read.adoption.result.commandId = id(81);
    if (field === "artifact") h.read.adoption.artifactId = id(81);
    if (field === "review") h.read.adoption.reviewArtifactId = id(81);
    if (field === "target") delete h.read.adoption.result.revisions[ids.story];
    await expect(h.client().readCandidate(h.plan, h.artifact)).rejects.toMatchObject({ code: "scope" });
    expect(h.calls.every(call => call.method === "GET")).toBe(true);
  });
  it("prepares fixed server revisions and budget without admitting or dispatching a task", async () => {
    const h = harness(), client = h.client();
    const prepared = await client.prepare({ taskType: "episode.revise", goal: "只改对白", basis: h.basis, plan: h.plan });
    expect(prepared.request.expectedObjectRevision).toBe(h.basis.entities.find(row => row.id === ids.story)!.revision);
    expect(h.calls).toHaveLength(2); expect(h.calls[0]).toMatchObject({ method: "GET", path: expect.stringContaining("prepare-policy?") }); expect(h.calls[1].path).toMatch(/plans\/prepare$/);
    expect(prepared.request.expectedPolicyDigest).toBe(h.policy.policyDigest);
    expect(client.operations()[0].state).toBe("accepted");
  });
  it("prepares within a published default definition and admits only its explicitly confirmed actual budget", async () => {
    const h = harness(), client = h.client();
    Object.assign(h.policy, { definitionSource: "creative_team", definitionRef: { kind: "definition", id: "episode_writer", revision: 7, digest: sha("b") }, memberName: "林序" });
    Object.assign(h.policy.limits, { outputTokenLimit: 4000, maxContextBytes: 131072, deadlineMs: 600000 });
    const prepared = await client.prepare({ taskType: "episode.revise", goal: "使用当前已发布岗位", basis: h.basis });
    expect(prepared.request.budget).toMatchObject({ maxSteps: 3, maxOutputTokens: 4000, maxDurationSeconds: 600, maxImages: 0, maxVideos: 0, maxAudio: 0 });
    expect(prepared.request.limits).toMatchObject({ outputTokenLimit: 4000, maxModelSteps: 3, maxContextBytes: 131072, deadlineMs: 600000 });
    expect(prepared.preparationPolicy?.definitionRef?.revision).toBe(7);
    expect(h.calls.filter(call => call.path.endsWith("/plans"))).toHaveLength(0);
    await client.admit(prepared);
    expect(h.calls.at(-1)?.body).toMatchObject({ approveTextCalls: 3, approveOutputTokensPerCall: 4000, expectedInputDigest: prepared.inputDigest });
  });
  it("never raises the original UI ceiling and rounds a restricted deadline down to complete seconds", () => {
    const h = harness(); Object.assign(h.policy.limits, { outputTokenLimit: 16384, maxModelSteps: 8, maxContextBytes: 2097152, deadlineMs: 600999 });
    const effective = dramaExecutionForPolicy(h.policy);
    expect(effective.budget).toMatchObject({ maxSteps: 3, maxOutputTokens: 4096, maxDurationSeconds: 600 }); expect(effective.limits.deadlineMs).toBe(600000);
    expect(effective.limits.maxContextBytes).toBe(1000000); expect(effective.reduced).toBe(true);
  });
  it.each(["projectId", "branchId", "targetObjectId"] as const)("rejects a policy for another %s before any new command or POST", async field => {
    const h = harness(); h.policy[field] = id(99);
    await expect(h.client().prepare({ taskType: "episode.revise", goal: "不借另一目标的策略", basis: h.basis })).rejects.toMatchObject({ code: "scope" });
    expect(h.calls.map(call => call.method)).toEqual(["GET"]); expect(h.client().operations()).toEqual([]);
  });
  it.each(["missing limit", "unavailable", "zero steps", "unsupported media"])("blocks %s policy rather than restoring a larger default or dispatching", async fault => {
    const h = harness();
    if (fault === "missing limit") delete (h.policy.limits as Partial<DramaPreparePolicy['limits']>).maxContextBytes;
    if (fault === "unavailable") h.policy.available = false;
    if (fault === "zero steps") h.policy.limits.maxModelSteps = 0;
    if (fault === "unsupported media") (h.policy.limits as Record<string, number>).maxObservationFrames = 1;
    await expect(h.client().prepare({ taskType: "episode.revise", goal: "保留缺口", basis: h.basis })).rejects.toBeInstanceOf(Error);
    expect(h.calls.every(call => call.method === "GET")).toBe(true); expect(h.client().operations()).toEqual([]);
  });
  it("recovers the frozen original policy after current configuration changes, without reading a fresh policy or re-admitting", async () => {
    const h = harness(); h.policy.limits.outputTokenLimit = 4000; h.fail("after");
    await expect(h.client().prepare({ taskType: "episode.revise", goal: "保原准备", basis: h.basis })).rejects.toMatchObject({ code: "pending" });
    const original = h.client().operations()[0]; h.fail(""); h.policy.limits.outputTokenLimit = 2048; h.policy.policyDigest = sha("b");
    const recovered = await h.client().recover(original);
    expect(recovered.prepared?.request.budget.maxOutputTokens).toBe(4000); expect(recovered.prepared?.preparationPolicy?.policyDigest).toBe(sha("f"));
    expect(h.calls.map(call => call.method)).toEqual(["GET", "POST", "GET"]); expect(h.calls.filter(call => call.path.includes("prepare-policy"))).toHaveLength(1);
  });
  it("rejects a policy reply containing a private prompt snapshot instead of forwarding it to the creator", async () => {
    const h = harness(); h.request.mockResolvedValueOnce({ ...h.policy, professionalPrompt: "private-system-prompt" });
    await expect(h.client().preparePolicy("episode.revise")).rejects.toMatchObject({ code: "invalid" }); expect(h.client().operations()).toEqual([]);
  });
  it("holds the original command when a prepared reply substitutes another policy digest", async () => {
    const h = harness(), original = h.request.getMockImplementation()!;
    h.request.mockImplementation(async (method, path, input) => { const raw = await original(method, path, input); if (method === "POST" && path.endsWith("/plans/prepare")) return { ...(raw as object), preparationPolicy: { ...h.policy, policyDigest: sha("b") } }; return raw; });
    await expect(h.client().prepare({ taskType: "episode.revise", goal: "原策略不换版", basis: h.basis })).rejects.toMatchObject({ code: "pending" });
    const operation = h.client().operations()[0]; expect(operation.state).toBe("pending");
    const recovered = await h.client().recover(operation); expect(recovered.prepared?.commandId).toBe(operation.id); expect(h.calls.filter(call => call.method === "POST")).toHaveLength(1);
  });
  it("blocks POST when durable original operation storage is disabled", async () => {
    const h = harness(); h.storage.setItem.mockImplementation(() => { throw new DOMException("quota", "QuotaExceededError"); });
    await expect(h.client().prepare({ taskType: "episode.revise", goal: "修改", basis: h.basis })).rejects.toMatchObject({ code: "journal" });
    expect(h.calls.every(call => call.method === "GET")).toBe(true);
  });
  it("recovers an accepted prepare after reload with GET and does not auto-admit", async () => {
    const h = harness(); h.fail("after");
    await expect(h.client().prepare({ taskType: "episode.revise", goal: "原要求", basis: h.basis })).rejects.toMatchObject({ code: "pending" });
    const client = h.client(), original = client.operations()[0]; h.fail("");
    const recovered = await client.recover(original);
    expect(recovered.prepared?.commandId).toBe(original.id); expect(h.calls.map(call => call.method)).toEqual(["GET", "POST", "GET"]);
  });
  it("keeps an unaccepted original prepare after 404 and refuses a new identity", async () => {
    const h = harness(); h.fail("before");
    await expect(h.client().prepare({ taskType: "episode.revise", goal: "原要求", basis: h.basis })).rejects.toMatchObject({ code: "pending" });
    h.fail(""); const client = h.client(), original = client.operations()[0];
    await expect(client.recover(original)).rejects.toMatchObject({ code: "pending" });
    await expect(client.prepare({ taskType: "episode.revise", goal: "新要求", basis: h.basis })).rejects.toMatchObject({ code: "pending" });
    expect(h.calls.filter(call => call.method === "POST")).toHaveLength(1); expect(client.operations()[0].id).toBe(original.id);
  });
  it("admits only after explicit call and recovers an unknown receipt without a second POST", async () => {
    const h = harness(), client = h.client();
    const prepared = await client.prepare({ taskType: "episode.revise", goal: "原要求", basis: h.basis, plan: h.plan });
    h.fail("after"); await expect(client.admit(prepared)).rejects.toMatchObject({ code: "pending" });
    const original = client.operations().at(-1)!; h.fail("");
    const receipt = await h.client().recover(original);
    expect(receipt.admission?.planId).toBe(h.plan.id);
    await expect(h.client().admit(prepared)).rejects.toMatchObject({ code: "pending" });
    expect(h.calls.filter(call => call.path.endsWith("/plans") && call.method === "POST")).toHaveLength(1);
  });
  it("isolates journals across accounts and branches", async () => {
    const h = harness(); h.fail("before");
    await expect(h.client().prepare({ taskType: "episode.revise", goal: "私有要求", basis: h.basis })).rejects.toMatchObject({ code: "pending" });
    for (const other of [{ ...scope, userId: id(98) }, { ...scope, branchId: id(99) }]) expect(new DramaProductionClient(other, { storage: h.storage }).operations()).toEqual([]);
    expect(h.client().operations()).toHaveLength(1);
  });
  it("prepares original findings then binds the new writer generation to the same task", async () => {
    const h = harness(), client = h.client();
    const receipt = await client.prepareRework(h.plan, h.task, [h.finding], "改成可见动作");
    const prepared = await client.prepare({ taskType: "episode.revise", goal: "改成可见动作", basis: h.basis, plan: h.plan, rework: { task: h.task, receipt } });
    expect(prepared.request).toMatchObject({ replaceTaskId: h.task.id, expectedTaskRevision: h.task.revision, reworkReceiptId: receipt.id });
    expect(h.calls[0].body).toMatchObject({ targetTaskId: h.task.id, generation: h.task.generation, findingIds: [h.finding.id], inputDigest: h.finding.targetInputDigest });
  });
  it("does not send rework for resolved findings or another writer target", async () => {
    const h = harness(); h.finding.resolved = true;
    await expect(h.client().prepareRework(h.plan, h.task, [h.finding], "改" )).rejects.toMatchObject({ code: "scope" });
    expect(h.request).not.toHaveBeenCalled();
  });
  it("keeps durable finding ids on independent candidate recheck prepare", async () => {
    const h = harness(); await h.client().prepare({ taskType: "script.recheck", goal: "独立复验", basis: h.basis, plan: h.plan, candidate: h.read.candidate, recheckFindingIds: [h.finding.id] });
    expect(h.calls.find(call => call.method === "POST")?.body).toMatchObject({ candidateArtifactId: h.artifact.id, recheckFindingIds: [h.finding.id] });
  });
  it("completes offer, validation and context acceptance under separate durable original ids", async () => {
    const h = harness(), client = h.client();
    await client.handoff(h.plan, h.artifact, h.plan.tasks![1], sha("a"));
    expect(h.calls.map(call => call.body?.action)).toEqual(["offer", "validate", "accept_for_context"]);
    expect(new Set(h.calls.map(call => call.body?.commandId)).size).toBe(3);
    await h.client().handoff(h.plan, h.artifact, h.plan.tasks![1], sha("a"));
    expect(h.calls).toHaveLength(3);
  });
  it("queries an ambiguous handoff and continues only its remaining unperformed steps after another explicit action", async () => {
    const h = harness(), client = h.client(); h.fail("after");
    await expect(client.handoff(h.plan, h.artifact, h.plan.tasks![1], sha("a"))).rejects.toMatchObject({ code: "pending" });
    const original = client.operations()[0]; h.fail("");
    await h.client().recover(original); expect(h.calls.map(call => call.method)).toEqual(["POST", "GET"]);
    await h.client().handoff(h.plan, h.artifact, h.plan.tasks![1], sha("a"));
    expect(h.calls.filter(call => call.method === "POST").map(call => call.body?.action)).toEqual(["offer", "validate", "accept_for_context"]);
  });
  it("adopts through the original domain bridge with server document digest and no client-authored document", async () => {
    const h = harness(); const result = await h.client().adopt(h.plan, h.read, h.read.reviews[0], h.basis);
    expect(result.revisions[ids.story]).toBe(2);
    expect(h.calls[0].body).toMatchObject({ reviewArtifactId: h.read.reviews[0].artifactId, expectedDocumentRevision: 7, expectedDocumentDigest: sha("d"), editLeases: [] });
    expect(h.calls[0].body).not.toHaveProperty("blocks"); expect(h.calls[0].body).not.toHaveProperty("document");
  });
  it("recovers adoption via its original read-only receipt instead of re-saving the document", async () => {
    const h = harness(), client = h.client(); h.fail("after");
    await expect(client.adopt(h.plan, h.read, h.read.reviews[0], h.basis)).rejects.toMatchObject({ code: "pending" });
    const original = client.operations()[0]; h.fail(""); await h.client().recover(original);
    expect(h.calls.map(call => call.method)).toEqual(["POST", "GET"]); expect(h.calls[1].path).toContain(`/adoptions/${original.id}`);
  });
  it.each(["stale", "unreviewed", "wrong-review", "entity-only"])("blocks %s adoption before POST", async mode => {
    const h = harness();
    if (mode === "stale") (h.basis.scripts![0] as unknown as { revision: number }).revision++;
    if (mode === "unreviewed") h.read.reviews[0].eligible = false;
    if (mode === "wrong-review") h.read.reviews[0].candidateArtifactId = id(99);
    if (mode === "entity-only") h.read.candidate.baseSource.kind = "entity";
    await expect(h.client().adopt(h.plan, h.read, h.read.reviews[0], h.basis)).rejects.toMatchObject({ code: "stale" });
    expect(h.request).not.toHaveBeenCalled();
  });
  it("keeps prior-generation artifacts viewable while refusing to treat them as current", () => {
    const h = harness(); expect(dramaArtifactCurrent(h.plan, h.artifact)).toBe(true); h.artifact.generation--;
    expect(dramaArtifactCurrent(h.plan, h.artifact)).toBe(false);
  });
  it("uses an explicit account/workspace order and does not accept a missing canonical script", () => {
    expect(dramaScope({ workspace: { id: scope.workspaceId }, user: { id: scope.userId } } as never, ids.project, ids.branch, ids.story)).toEqual(scope);
    const h = harness(); h.basis.scripts = [];
    expect(dramaAdoptionProblem(scope, h.basis, h.read.candidate, h.read.reviews[0])).toContain("原文稿已换版");
  });
});


describe('explicit original workspace knowledge pin preparation', () => {
  const selected = () => ({ key: projectKnowledgeGoalKey('episode.revise', '原要求'), selection: { schemaVersion: 1 as const, pin: { id: id(91), digest: sha('c') }, entries: [knowledgeRef], inherited: false } });
  it('freezes only the confirmed original pin after a fresh policy read and verifies returned selection identity', async () => {
    const h = harness(), client = h.client(); h.policy.knowledgePolicy = { mode: 'confirmed_workspace', maxEntries: 3, maxCharacters: 12000 };
    const prepared = await client.prepare({ taskType: 'episode.revise', goal: '原要求', basis: h.basis, knowledge: selected() });
    const post = h.calls.find(row => row.method === 'POST')!;
    expect(post.body?.knowledgePreview).toEqual(selected().selection.pin); expect(post.body).not.toHaveProperty('knowledgeSelections');
    expect(prepared.knowledgeSelections?.[0].entries).toEqual([knowledgeRef]);
    const recovered = await client.recover(client.operations()[0]); expect(recovered.prepared?.knowledgeSelections?.[0].pin).toEqual(selected().selection.pin);
  });
  it.each(['disabled', 'changed-goal', 'inherited', 'over-cap'] as const)('blocks %s direct selection before any prepare POST', async mode => {
    const h = harness(), knowledge = selected(); h.policy.knowledgePolicy = { mode: mode === 'disabled' ? 'disabled' : 'confirmed_workspace', maxEntries: 1 };
    if (mode === 'changed-goal') knowledge.key = projectKnowledgeGoalKey('episode.revise', '另一要求');
    if (mode === 'inherited') knowledge.selection.inherited = true;
    if (mode === 'over-cap') knowledge.selection.entries.push({ ...knowledgeRef, knowledgeId: id(92) });
    await expect(h.client().prepare({ taskType: 'episode.revise', goal: '原要求', basis: h.basis, knowledge })).rejects.toMatchObject({ code: 'stale' });
    expect(h.calls.filter(row => row.method === 'POST')).toEqual([]);
  });
  it('does not dispatch an invalidated prepared knowledge pin or accept a substituted recovered pin', async () => {
    const h = harness(), client = h.client(); h.policy.knowledgePolicy = { mode: 'confirmed_workspace' };
    const prepared = await client.prepare({ taskType: 'episode.revise', goal: '原要求', basis: h.basis, knowledge: selected() });
    await expect(client.admit({ ...prepared, knowledgeInvalidated: true })).rejects.toMatchObject({ code: 'stale' });
    h.prepares.get(prepared.commandId)!.knowledgeSelections![0].pin.digest = sha('f'); await expect(client.recover(client.operations()[0])).rejects.toMatchObject({ code: 'pending' });
    expect(h.calls.filter(row => row.method === 'POST')).toHaveLength(1);
  });
  it('reads a knowledge-only purged original candidate without fabricating memory deletion', async () => {
    const h = harness(); h.plan.tasks![0].spec.roleId = 'episode_writer'; h.artifact.report = { knowledgePayloadDeleted: true };
    h.request.mockResolvedValueOnce({ candidate: { artifactId: h.artifact.id, taskId: h.artifact.taskId, generation: h.artifact.generation, runId: h.artifact.runId, sourceEntityId: scope.targetId, knowledgePayloadDeleted: true, knowledgeInvalidated: true } });
    const metadata = await h.client().readPurgedCandidate(h.plan, h.artifact);
    expect(metadata.knowledgePayloadDeleted).toBe(true); expect(metadata.memoryPayloadDeleted).toBeUndefined(); expect(metadata.artifactId).toBe(h.artifact.id);
    expect(h.calls.filter(row => row.method === 'POST')).toEqual([]);
  });
  it('blocks a time-expired original knowledge source before preparing or adopting again', async () => {
    const h = harness(); h.read.candidate.knowledgeSourceUnavailable = true;
    expect(dramaAdoptionProblem(scope, h.basis, h.read.candidate, h.read.reviews[0])).toContain('当前不可用');
    await expect(h.client().prepare({ taskType: 'script.recheck', goal: '复验原候选', basis: h.basis, plan: h.plan, candidate: h.read.candidate })).rejects.toMatchObject({ code: 'stale' }); expect(h.request).not.toHaveBeenCalled();
  });
});
