import { describe, expect, it, vi } from "vitest";
import { DramaProductionClient, dramaAdoptionProblem, dramaArtifactCurrent, dramaScope, type DramaArtifact, type DramaCandidateRead, type DramaFinding, type DramaPlan, type DramaPrepared, type DramaScope } from "./drama-production";
import { OrafoApiError } from "./http";
import { ids, snapshotFixture } from "./fixtures";
import type { Snapshot } from "./types";

const id = (n: number) => `91000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const sha = (letter: string) => letter.repeat(64);
const scope: DramaScope = { workspaceId: id(1), userId: id(2), projectId: ids.project, branchId: ids.branch, targetId: ids.story };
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
  return { basis, plan, task: plan.tasks![0], artifact, read, finding };
}
function harness() {
  const fixture = data(), values = new Map<string, string>(), prepares = new Map<string, DramaPrepared>(), receipts = new Map<string, { method: string; receipt: unknown }>();
  const storage = { getItem: (key: string) => values.get(key) ?? null, setItem: vi.fn((key: string, value: string) => { values.set(key, value); }) };
  let unknown = "";
  const calls: { method: string; path: string; body?: Record<string, unknown> }[] = [];
  const request = vi.fn(async (method: string, path: string, input?: unknown): Promise<unknown> => {
    const body = input as Record<string, unknown> | undefined;
    calls.push({ method, path, ...(body ? { body } : {}) });
    if (method === "GET") {
      if (path.startsWith("/runtime/plans?")) return { plans: [fixture.plan] };
      if (path === `/projects/${ids.project}`) return fixture.basis;
      if (path.endsWith(`/plans/${fixture.plan.id}`)) return fixture.plan;
      if (path.endsWith("/findings")) return { findings: [fixture.finding] };
      if (path.includes("/prepares/")) { const saved = prepares.get(path.split("/prepares/")[1].split("?")[0]); if (!saved) throw new OrafoApiError(404, { code: "not_found", message: "不存在" }); return saved; }
      if (path.includes("/commands/")) { const saved = receipts.get(path.split("/commands/")[1].split("?")[0]); if (!saved) throw new OrafoApiError(404, { code: "not_found", message: "不存在" }); return saved; }
      if (path.includes("/adoptions/")) return receipts.get(path.split("/adoptions/")[1])?.receipt;
      if (path.endsWith(`/candidates/${fixture.artifact.id}`)) { const { findingIds, retiredBlockIds: _retired, ...candidate } = fixture.read.candidate; return { candidate, reviews: fixture.read.reviews, findingIds, adoption: fixture.read.adoption }; }
    }
    if (method === "POST" && body) {
      expect([...values.values()].some(value => value.includes(String(body.commandId)) && value.includes('"state":"pending"'))).toBe(true);
      if (unknown === "before") throw new OrafoApiError(0, { code: "network", message: "原请求未知" });
      let result: unknown;
      if (path.endsWith("/plans/prepare")) {
        result = { commandId: body.commandId, inputDigest: sha("a"), configurationId: "text-config", roleId: "screenwriter", request: { ...body }, resources: [], frozen: { objectId: ids.story, objectRevision: body.expectedObjectRevision }, inputVector: {}, approvalRequired: "text" };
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
      } else if (path.endsWith("/adopt")) {
        result = { commandId: body.commandId, projectRevision: 10, revisions: { [ids.story]: 2, [id(3)]: 8 } };
        receipts.set(String(body.commandId), { method: "adopt", receipt: result });
      }
      if (unknown === "after") throw new OrafoApiError(0, { code: "network", message: "回执丢失" });
      return result;
    }
    throw new Error(`unexpected ${method} ${path}`);
  });
  const client = () => new DramaProductionClient(scope, { http: { request } as never, storage });
  return { ...fixture, values, storage, request, calls, prepares, receipts, client, fail: (mode: string) => { unknown = mode; } };
}

describe("original drama Production client", () => {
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
    expect(h.calls).toHaveLength(1); expect(h.calls[0].path).toMatch(/plans\/prepare$/);
    expect(client.operations()[0].state).toBe("accepted");
  });
  it("blocks POST when durable original operation storage is disabled", async () => {
    const h = harness(); h.storage.setItem.mockImplementation(() => { throw new DOMException("quota", "QuotaExceededError"); });
    await expect(h.client().prepare({ taskType: "episode.revise", goal: "修改", basis: h.basis })).rejects.toMatchObject({ code: "journal" });
    expect(h.request).not.toHaveBeenCalled();
  });
  it("recovers an accepted prepare after reload with GET and does not auto-admit", async () => {
    const h = harness(); h.fail("after");
    await expect(h.client().prepare({ taskType: "episode.revise", goal: "原要求", basis: h.basis })).rejects.toMatchObject({ code: "pending" });
    const client = h.client(), original = client.operations()[0]; h.fail("");
    const recovered = await client.recover(original);
    expect(recovered.prepared?.commandId).toBe(original.id); expect(h.calls.map(call => call.method)).toEqual(["POST", "GET"]);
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
    expect(h.calls[0].body).toMatchObject({ candidateArtifactId: h.artifact.id, recheckFindingIds: [h.finding.id] });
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
