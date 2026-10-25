import { createHash } from "node:crypto";
import { describe, expect, it, vi } from "vitest";
import { TimelineCommandJournal, timelineUndoCommand, type TimelineCommandOperation, type TimelineCommandScope } from "./timeline-command-journal";
import { prepareLeasedCommand, sendLeasedCommand, sendPreparedLeasedCommand } from "./projects";
import { api, type Http } from "./http";
import type { PlannedCommand } from "./diff";
import type { CommandResult } from "./types";

const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const scope: TimelineCommandScope = { workspaceId: id(1), actorId: id(2), projectId: id(3), branchId: id(4) }, index = { projectId: scope.projectId, branchId: scope.branchId };
const command: PlannedCommand = { type: "timeline.edit", payload: { operation: "split", usageId: id(5), atTick: 1500 }, entityIds: [id(6)], usageIds: [id(5)], expected: { [id(5)]: 2, [id(7)]: 1 }, refetchAfter: true };
class MemoryStorage {
  values = new Map<string, string>();
  get length() { return this.values.size; }
  key(n: number) { return [...this.values.keys()][n] ?? null; }
  getItem(key: string) { return this.values.get(key) ?? null; }
  setItem(key: string, value: string) { this.values.set(key, value); }
  removeItem(key: string) { this.values.delete(key); }
}
const result = (request: { commandId: string; branchId: string }) => ({ commandId: request.commandId, branchId: request.branchId, eventId: 100, projectRevision: 8, revisions: { [id(5)]: 3 }, changes: [{ type: "clip", id: id(5) }] });
function receipt(op: TimelineCommandOperation, rejected = false) {
  const canonicalRequest = JSON.stringify(op.request);
  return { schemaVersion: 1, kind: "command-receipt", identity: { workspaceId: scope.workspaceId, projectId: scope.projectId, branchId: scope.branchId, commandId: op.id }, state: rejected ? "rejected" : "accepted", request: structuredClone(op.request), canonicalRequest, requestHash: createHash("sha256").update(canonicalRequest).digest("hex"), result: rejected ? null : result(op.request), code: rejected ? "revision_conflict" : "COMMAND_ACCEPTED" };
}
function setup(storage = new MemoryStorage()) {
  const calls: { method: string; path: string }[] = [];
  let response: unknown;
  const http = { request: vi.fn(async <T>(method: string, path: string) => { calls.push({ method, path }); return structuredClone(response) as T; }) } as unknown as Pick<Http, "request">;
  const send = vi.fn(async (request: Parameters<typeof sendPreparedLeasedCommand>[0], guards?: Parameters<typeof sendPreparedLeasedCommand>[1]) => { guards?.beforePost?.(); return result(request) as CommandResult; });
  const journal = new TimelineCommandJournal(scope, { storage, http, sendPrepared: send });
  return { journal, storage, http, calls, send, respond: (value: unknown) => { response = value; } };
}
async function unknown(h = setup()) { h.send.mockRejectedValueOnce(new Error("success response lost")); await expect(h.journal.execute(index, command)).rejects.toMatchObject({ kind: "unknown" }); return { ...h, op: h.journal.entries()[0] }; }

describe("ordinary timeline command identities", () => {
  it("durably reads the complete original semantic request before one send, without lease tokens", async () => {
    const h = setup(); h.send.mockImplementationOnce(async (request, guards) => { expect(h.journal.entries()[0].request).toEqual(request); expect(JSON.stringify(request)).not.toContain("editLeases"); guards?.beforePost?.(); return result(request); });
    const value = await h.journal.execute(index, command); expect(h.send).toHaveBeenCalledOnce(); expect(h.journal.entries()[0]).toMatchObject({ id: value.commandId, state: "accepted", result: value });
  });
  it("resolves a lost successful response after reconstruction only by original GET", async () => {
    const h = await unknown(); h.respond(receipt(h.op));
    const recovered = new TimelineCommandJournal(scope, { storage: h.storage, http: h.http, sendPrepared: h.send });
    await expect(recovered.execute(index, command)).rejects.toMatchObject({ kind: "unknown" });
    await recovered.recoverPending(); expect(recovered.entries()[0].state).toBe("accepted");
    expect(h.calls).toEqual([{ method: "GET", path: `/projects/${scope.projectId}/commands/${h.op.id}/receipt?branchId=${scope.branchId}` }]); expect(h.send).toHaveBeenCalledOnce();
  });
  it.each(["not_found", "legacy_unverifiable"])("keeps %s under its original identity and never resends", async state => {
    const h = await unknown(); h.respond({ ...receipt(h.op), state, request: undefined, canonicalRequest: undefined, requestHash: undefined, result: undefined }); await h.journal.recoverPending();
    await expect(h.journal.execute(index, command)).rejects.toMatchObject({ kind: "unknown" }); expect(h.journal.entries()[0]).toMatchObject({ id: h.op.id, state: "pending" }); expect(h.send).toHaveBeenCalledOnce();
  });
  it("keeps a transient GET failure unknown without replaying the old POST", async () => {
    const h = await unknown(); vi.mocked(h.http.request).mockRejectedValueOnce(new Error("404 not observed yet")); await h.journal.recoverPending(); expect(h.journal.entries()[0].state).toBe("pending"); expect(h.send).toHaveBeenCalledOnce();
  });
  it.each(["quota", "disabled", "lying-write"])("sends nothing after a %s first journal write", async mode => {
    const storage = new MemoryStorage(); if (mode === "disabled") storage.getItem = () => { throw new Error("disabled"); }; else storage.setItem = () => { if (mode === "quota") throw new Error("quota"); };
    const h = setup(storage); await expect(h.journal.execute(index, command)).rejects.toMatchObject({ kind: "journal" }); expect(h.send).not.toHaveBeenCalled();
  });
  it("does not treat post-acceptance quota failure as never sent", async () => {
    const storage = new MemoryStorage(), write = storage.setItem.bind(storage); let n = 0; storage.setItem = (key, raw) => { if (++n === 2) throw new Error("quota"); write(key, raw); };
    const h = setup(storage); await expect(h.journal.execute(index, command)).rejects.toMatchObject({ kind: "unknown" }); expect(h.journal.entries()[0].state).toBe("pending"); h.respond(receipt(h.journal.entries()[0])); await h.journal.recoverPending(); expect(h.journal.entries()[0].state).toBe("accepted"); expect(h.send).toHaveBeenCalledOnce();
  });
  it("checks the journal again after lease acquisition, rather than POSTing an erased original", async () => {
    const h = setup(); let posted = false;
    h.send.mockImplementationOnce(async (request, guards) => { h.storage.values.clear(); guards?.beforePost?.(); posted = true; return result(request); });
    await expect(h.journal.execute(index, command)).rejects.toMatchObject({ kind: "unknown" }); expect(posted).toBe(false);
  });
  it.each(["actor", "identity", "request", "canonical", "hash", "result-id", "result-branch", "result-fields"])("rejects a %s mismatch without clearing pending", async mismatch => {
    const h = await unknown(), v = receipt(h.op);
    if (mismatch === "actor") v.request.actor.id = id(90);
    if (mismatch === "identity") v.identity.projectId = id(90);
    if (mismatch === "request") v.request.correlationId = id(90);
    if (mismatch === "canonical") v.canonicalRequest = JSON.stringify({ ...h.op.request, payload: { ...h.op.request.payload, atTick: 2000 } });
    if (mismatch === "hash") v.requestHash = "b".repeat(64);
    if (mismatch === "result-id") v.result!.commandId = id(90);
    if (mismatch === "result-branch") v.result!.branchId = id(90);
    if (mismatch === "result-fields") delete (v.result as Partial<ReturnType<typeof result>>).eventId;
    h.respond(v); await expect(h.journal.recover(h.op.id)).rejects.toMatchObject({ kind: "invalid" }); expect(h.journal.entries()[0].state).toBe("pending"); expect(h.send).toHaveBeenCalledOnce();
  });
  it("accepts semantic JSON key reordering while verifying the actual canonical bytes hash", async () => {
    const h = await unknown(), v = receipt(h.op); v.request = Object.fromEntries(Object.entries(v.request).reverse()) as typeof v.request; v.canonicalRequest = JSON.stringify(v.request); v.requestHash = createHash("sha256").update(v.canonicalRequest).digest("hex"); h.respond(v); await h.journal.recover(h.op.id); expect(h.journal.entries()[0].state).toBe("accepted");
  });
  it("settles only a complete server rejection and never confirms object equality", async () => {
    const h = await unknown(); h.respond(receipt(h.op, true)); const op = await h.journal.recover(h.op.id); expect(op.state).toBe("rejected"); expect(op.code).toBe("revision_conflict"); expect(h.send).toHaveBeenCalledOnce();
  });
  it("leaves the original pending if recovery settlement cannot be stored", async () => {
    const h = await unknown(); h.respond(receipt(h.op)); h.storage.setItem = () => { throw new Error("quota"); }; await expect(h.journal.recover(h.op.id)).rejects.toMatchObject({ kind: "unknown" }); expect(h.journal.entries()[0].state).toBe("pending");
  });
  it("isolates actor, workspace, project and branch without reading ownerless old keys", async () => {
    const h = await unknown(); h.storage.setItem("orafo:timeline-command:v0", JSON.stringify(h.op)); for (const key of ["actorId", "workspaceId", "projectId", "branchId"] as const) expect(new TimelineCommandJournal({ ...scope, [key]: id(90) }, { storage: h.storage }).entries()).toEqual([]);
  });
  it("retains separate pending records written by another tab rather than replacing an array", async () => {
    const h = await unknown(), other = structuredClone(h.op); other.id = id(90); other.request.commandId = other.id;
    h.storage.setItem([...h.storage.values.keys()][0].replace(h.op.id, other.id), JSON.stringify(other)); expect(h.journal.entries().map(row => row.id)).toContain(other.id); await expect(h.journal.execute(index, command)).rejects.toMatchObject({ kind: "unknown" }); expect(h.journal.entries()).toHaveLength(2);
  });
  it("paginates retained history and never prunes an unresolved operation", async () => {
    const h = await unknown(), prefix = [...h.storage.values.keys()][0].slice(0, -h.op.id.length);
    for (let n = 100; n < 128; n++) { const row = structuredClone(h.op); row.id = id(n); row.request.commandId = row.id; row.state = "accepted"; row.result = result(row.request); row.createdAt = n; h.storage.setItem(prefix + row.id, JSON.stringify(row)); }
    const first = h.journal.page({ limit: 10 }), second = h.journal.page({ cursor: first.nextCursor, limit: 10 }); expect(first.operations).toHaveLength(10); expect(second.operations).toHaveLength(10); expect(new Set([...first.operations, ...second.operations].map(op => op.id)).size).toBe(20); expect(first.pendingCount).toBe(1); expect(h.journal.entries()).toContainEqual(h.op);
  });
  it("does not start or settle a new scope after leaving during GET recovery", async () => {
    const h = await unknown(); let finish!: (v: unknown) => void, current = true; vi.mocked(h.http.request).mockImplementationOnce(() => new Promise(resolve => { finish = resolve; })); const work = h.journal.recover(h.op.id, () => current); current = false; finish(receipt(h.op)); await expect(work).rejects.toMatchObject({ kind: "stale" }); expect(h.journal.entries()[0].state).toBe("pending");
  });
  it("refuses a stale scope before generating or storing a new intent", async () => {
    const h = setup(); await expect(h.journal.execute(index, command, () => false)).rejects.toMatchObject({ kind: "stale" }); expect(h.storage.length).toBe(0); expect(h.send).not.toHaveBeenCalled();
  });
  it("records a live lease failure as locally not sent and permits only a new explicit identity", async () => {
    const storage = new MemoryStorage(), posted: string[] = [], spy = vi.spyOn(api, "request"); let denied = true;
    spy.mockImplementation(async (_method, path, body) => { if (path.endsWith("lease-requirements")) { if (denied) throw new Error("lease refused before dispatch"); return { required: [] }; } const request = body as Parameters<typeof sendPreparedLeasedCommand>[0]; posted.push(request.commandId); return result(request); });
    try { const journal = new TimelineCommandJournal(scope, { storage }); await expect(journal.execute(index, command)).rejects.toMatchObject({ kind: "stale" }); const first = journal.entries()[0]; expect(first.state).toBe("not_sent"); expect(posted).toEqual([]); denied = false; await journal.execute(index, command); expect(posted).toHaveLength(1); expect(posted[0]).not.toBe(first.id); expect(journal.entries()).toContainEqual(first); } finally { spy.mockRestore(); }
  });
  it("never trusts a serialized commandDispatched false flag after a possible POST", async () => {
    const h = setup(); h.send.mockRejectedValueOnce(Object.assign(new Error("ack lost"), { commandDispatched: false })); await expect(h.journal.execute(index, command)).rejects.toMatchObject({ kind: "unknown" }); expect(h.journal.entries()[0].state).toBe("pending");
  });
  it("checks another tab's pending identity again at the final POST barrier", async () => {
    const storage = new MemoryStorage(), journal = new TimelineCommandJournal(scope, { storage }), calls: string[] = [];
    const spy = vi.spyOn(api, "request").mockImplementation(async (_method, path) => { calls.push(path); const first = journal.entries()[0], other = structuredClone(first); other.id = id(90); other.request.commandId = other.id; storage.setItem([...storage.values.keys()][0].replace(first.id, other.id), JSON.stringify(other)); return { required: [] }; });
    try { await expect(journal.execute(index, command)).rejects.toMatchObject({ kind: "stale" }); expect(calls).toHaveLength(1); expect(calls[0]).toContain("lease-requirements"); expect(journal.entries().find(op => op.id === id(90))?.state).toBe("pending"); expect(journal.entries().some(op => op.state === "not_sent")).toBe(true); } finally { spy.mockRestore(); }
  });
  it("keeps pending history while pruning only resolved rows beyond the retained bound", async () => {
    const h = await unknown(), prefix = [...h.storage.values.keys()][0].slice(0, -h.op.id.length);
    for (let n = 100; n < 355; n++) { const row = structuredClone(h.op); row.id = id(n); row.request.commandId = row.id; row.state = "accepted"; row.result = result(row.request); row.createdAt = n; h.storage.setItem(prefix + row.id, JSON.stringify(row)); }
    const other = structuredClone(h.op); other.id = id(90); other.request.commandId = other.id; h.storage.setItem(prefix + other.id, JSON.stringify(other));
    h.respond(receipt(h.op)); await h.journal.recover(h.op.id); expect(h.journal.entries().filter(op => op.state === "accepted")).toHaveLength(250); expect(h.journal.entries()).toContainEqual(other); expect(h.journal.page().operations[0].id).toBe(other.id);
  });
  it("builds undo scope from real changed usages and before/after entity IDs, preserving original CAS", async () => {
    const h = setup(); await h.journal.execute(index, command); const op = h.journal.entries()[0]; op.result!.changes = [{ resourceType: "clip", resourceId: id(20), before: null, after: { entity_id: id(21) } }, { resourceType: "clip", resourceId: id(5), before: { entity_id: id(6) }, after: { entity_id: id(6) } }];
    const undo = timelineUndoCommand(op)!; expect(undo.payload).toEqual({ commandId: op.id }); expect(new Set(undo.usageIds)).toEqual(new Set([id(5), id(20)])); expect(new Set(undo.entityIds)).toEqual(new Set([id(6), id(21)])); expect(undo.expected).toEqual(op.result!.revisions); expect(op.request.scope.usageIds).toEqual([id(5)]);
    expect(timelineUndoCommand({ ...op, undoneBy: id(90) })).toBeNull(); expect(timelineUndoCommand({ ...op, state: "pending" })).toBeNull();
  });
  it("retains the server's exact undoneBy marker and never offers a second undo", async () => {
    const h = await unknown(), value = { ...receipt(h.op), undoneBy: id(90) }; h.respond(value); const op = await h.journal.recover(h.op.id); expect(op.undoneBy).toBe(id(90)); expect(timelineUndoCommand(op)).toBeNull(); expect(h.send).toHaveBeenCalledOnce();
  });
  it("hides repeat undo after its own durable ACK while unknown undo only keeps its original identity", async () => {
    const h = setup(); await h.journal.execute(index, command); const original = h.journal.entries()[0]; original.result!.changes = [{ resourceType: "clip", resourceId: id(5), after: { entity_id: id(6) } }];
    h.send.mockRejectedValueOnce(new Error("undo ACK lost")); await expect(h.journal.execute(index, timelineUndoCommand(original)!)).rejects.toMatchObject({ kind: "unknown" }); const undo = h.journal.entries().find(op => op.request.type === "command.undo")!;
    h.respond(receipt(undo)); await h.journal.recover(undo.id); expect(h.journal.entries().find(op => op.id === original.id)?.undoneBy).toBe(undo.id); expect(h.send).toHaveBeenCalledTimes(2); expect(h.calls.every(call => call.method === "GET")).toBe(true);
  });
});

describe("prepared leased sender", () => {
  it("keeps the legacy leased sender's original error object and default behavior", async () => {
    const refusal = new Error("legacy lease refusal"), spy = vi.spyOn(api, "request").mockRejectedValueOnce(refusal);
    try { await expect(sendLeasedCommand({ workspace: { id: scope.workspaceId }, user: { id: scope.actorId } } as Parameters<typeof sendLeasedCommand>[0], index as Parameters<typeof sendLeasedCommand>[1], command)).rejects.toBe(refusal); expect(spy).toHaveBeenCalledOnce(); } finally { spy.mockRestore(); }
  });
  it("retains the caller's semantic IDs while attaching proofs only to the final transport", async () => {
    const request = prepareLeasedCommand(scope, index, command, { commandId: id(80), correlationId: id(81) }), proof = { resourceKind: "timeline", resourceId: id(7), clientId: id(90), token: "ephemeral", generation: 2 };
    const calls: { method: string; path: string; body: unknown }[] = [], spy = vi.spyOn(api, "request").mockImplementation(async (method, path, body) => { calls.push({ method, path, body }); if (path.endsWith("lease-requirements")) return { required: [{ resourceKind: "timeline", resourceId: id(7) }] }; if (method === "GET") return { generation: 1 }; if (path.includes("/edit-leases/")) return { proof }; return result(request); });
    try { const beforePost = vi.fn(); await sendPreparedLeasedCommand(request, { isCurrent: () => true, beforePost }); expect(beforePost).toHaveBeenCalledOnce(); expect(calls.at(-1)?.body).toEqual({ ...request, editLeases: [proof] }); expect(request).not.toHaveProperty("editLeases"); expect(calls.filter(c => c.path.endsWith("/commands"))).toHaveLength(1); } finally { spy.mockRestore(); }
  });
  it("does not dispatch after the user leaves while lease requirements are awaited", async () => {
    let finish!: (v: unknown) => void, current = true; const spy = vi.spyOn(api, "request").mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
    try { const work = sendPreparedLeasedCommand(prepareLeasedCommand(scope, index, command), { isCurrent: () => current }); current = false; finish({ required: [] }); await expect(work).rejects.toThrow("已离开"); expect(spy).toHaveBeenCalledOnce(); } finally { spy.mockRestore(); }
  });
});
