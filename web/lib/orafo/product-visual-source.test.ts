import { describe, expect, it } from "vitest";
import type { Http, Method } from "./http";
import { ProductVisualSourceClient, type ProductDetailBody, type ProductDetails, type ProductSourceOperation } from "./product-visual-source";
import type { ProductVisualScope } from "./product-visual";
import type { Session } from "./types";

const id = (n: number) => `10000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const scope: ProductVisualScope = { workspaceId: id(1), actorId: id(2), projectId: id(3), branchId: id(4) };
const productId = id(5), docId = id(6), versionId = id(7), takeId = id(8), assetId = id(9);
const session = { user: { id: scope.actorId }, workspace: { id: scope.workspaceId } } as Session;
const body: ProductDetailBody = { schemaVersion: 1, name: "杯子资料", fields: { capacity: { knowledge: "known", value: "350 mL" }, model: { knowledge: "unknown", value: "" } }, sourceNature: "recorded", sourceNote: "按原件明确记录", sourceTakeId: takeId };
class MemoryStorage {
  data = new Map<string, string>();
  getItem(key: string) { return this.data.get(key) ?? null; }
  setItem(key: string, value: string) { this.data.set(key, value); }
}
function fixture(options: { lost?: boolean; rejected?: boolean; resultInvalid?: boolean; loseUploadComplete?: boolean } = {}) {
  const storage = new MemoryStorage(), calls: { method: Method; path: string; body?: unknown }[] = [];
  const receipts = new Map<string, Record<string, unknown>>();
  let upload: Record<string, unknown> | undefined, lost = false;
  const snapshot = { project: { id: scope.projectId, branchId: scope.branchId }, entities: [{ id: productId, type: "product", title: "杯子", revision: 4 }], takes: [{ id: takeId, entityId: productId, assetId, revision: 3, selected: false, status: "candidate" }], assets: [{ id: assetId, projectId: scope.projectId, workspaceId: scope.workspaceId, mimeType: "image/png", sha256: "a".repeat(64) }], boardItems: [] };
  const details: ProductDetails = { entity: snapshot.entities[0], branchId: scope.branchId, definitions: { identity: { label: "商品身份", fields: [{ key: "capacity", label: "容量" }, { key: "model", label: "型号" }] } }, documents: [{ id: docId, entityId: productId, kind: "identity", revision: 5, draftVersionId: versionId }], versions: [{ id: versionId, documentId: docId, entityId: productId, kind: "identity", contentHash: "b".repeat(64), body }], decisions: [], takes: snapshot.takes.map(row => ({ ...row, createdAt: "2026-10-25T00:00:00Z" })) };
  const request: Http["request"] = async <T>(method: Method, path: string, value?: unknown): Promise<T> => {
    calls.push({ method, path, body: structuredClone(value) });
    if (method === "GET" && path.includes("/entity-details/")) return structuredClone(details) as T;
    if (method === "GET" && path === `/projects/${scope.projectId}?branchId=${scope.branchId}`) return structuredClone(snapshot) as T;
    if (method === "POST" && path.endsWith("/commands")) {
      const original = value as Record<string, unknown>;
      const result = { commandId: original.commandId, branchId: scope.branchId, eventId: 10, projectRevision: 6, revisions: { [productId]: 5 }, changes: [{ resourceType: "entity", resourceId: productId, after: { id: productId, revision: 5 } }] };
      const receipt = { kind: "command-receipt", schemaVersion: 1, identity: { workspaceId: scope.workspaceId, projectId: scope.projectId, branchId: scope.branchId, commandId: original.commandId }, state: options.rejected ? "rejected" : "accepted", request: structuredClone(original), canonicalRequest: JSON.stringify(original), requestHash: "c".repeat(64), result: options.rejected ? null : result, code: options.rejected ? "revision_conflict" : "COMMAND_ACCEPTED" };
      receipts.set(String(original.commandId), receipt);
      if (options.lost || options.rejected) throw new Error("original HTTP response unavailable");
      return (options.resultInvalid ? { ...result, commandId: id(999) } : result) as T;
    }
    if (method === "GET" && (/\/(?:create-commands|detail-commands)\//.test(path) || /\/commands\/.*\/receipt/.test(path))) {
      const match = path.match(/\/(?:create-commands|detail-commands)\/([^?]+)/) ?? path.match(/\/commands\/([^/]+)\/receipt/);
      const receipt = receipts.get(match?.[1] ?? "");
      return structuredClone(receipt ?? { kind: "command-receipt", schemaVersion: 1, identity: { workspaceId: scope.workspaceId, projectId: scope.projectId, branchId: scope.branchId, commandId: match?.[1] }, state: "not_found" }) as T;
    }
    if (method === "GET" && path.startsWith("/uploads?")) return { items: [], quota: { limits: { image: 100_000_000 } } } as T;
    if (method === "POST" && path === "/uploads") {
      upload = { ...(value as object), state: "uploading", chunkSize: 8, receivedBytes: 0, parts: [] };
      return structuredClone(upload) as T;
    }
    if (upload && path.startsWith(`/uploads/${upload.id}`)) {
      if (method === "GET") return structuredClone(upload) as T;
      if (method === "PUT") {
        const part = Number(path.match(/parts\/(\d+)/)?.[1]);
        const size = (value as Blob).size;
        (upload.parts as unknown[]).push({ part, size, sha256: new URLSearchParams(path.split("?")[1]).get("sha256") });
        upload.receivedBytes = Number(upload.receivedBytes) + size;
        return structuredClone(upload) as T;
      }
      if (method === "POST" && path.endsWith("/complete")) {
        upload.state = "completed";
        upload.result = { asset: { id: assetId, sha256: upload.sha256 }, take: { id: takeId, entityId: productId, assetId, selected: false } };
        if (options.loseUploadComplete && !lost) { lost = true; throw new Error("lost complete response"); }
        return structuredClone(upload) as T;
      }
    }
    throw new Error(`unexpected ${method} ${path}`);
  };
  const http = { request };
  const client = new ProductVisualSourceClient(scope, { storage, http, session });
  return { client, storage, calls, receipts, snapshot, details, http };
}
function reusableSource(f: ReturnType<typeof fixture>) {
  const source = { id: id(11), type: "prop", title: "当前工程原件", revision: 6 };
  const asset = { id: id(13), projectId: scope.projectId, workspaceId: scope.workspaceId, mimeType: "image/png", sha256: "d".repeat(64) };
  const take = { id: id(12), entityId: source.id, assetId: asset.id, revision: 7, selected: false, status: "candidate" };
  f.snapshot.entities.push(source); f.snapshot.assets.push(asset); f.snapshot.takes.push(take);
  return { source, take, asset };
}

describe("product source original commands", () => {
  it("creates a native product and never auto-confirms or adopts", async () => {
    const f = fixture();
    const created = await f.client.create(" 原件商品 ");
    const writes = f.calls.filter(call => call.method === "POST");
    expect(writes).toHaveLength(1);
    expect(writes[0].body).toMatchObject({ type: "entity.create", scope: { entityIds: [created] }, payload: { id: created, type: "product", title: "原件商品" } });
    expect(f.client.operations()[0].state).toBe("accepted");
  });
  it("saves explicit fact states and confirms only a later distinct click", async () => {
    const f = fixture();
    await f.client.details(productId);
    await f.client.save(productId, "identity", body, docId);
    expect(f.calls.filter(call => call.method === "POST")).toHaveLength(1);
    expect(f.calls.at(-1)?.body).toMatchObject({ type: "entityDetails.save", scope: { entityIds: [productId] }, expectedRevisions: { [productId]: 4, [docId]: 5, [takeId]: 3 }, payload: { body } });
    await f.client.confirm(productId, docId, versionId, "逐项核对原件后确认");
    expect(f.calls.at(-1)?.body).toMatchObject({ type: "entityDetails.confirm", payload: { id: docId, versionId, reason: "逐项核对原件后确认" } });
  });
  it("keeps the displayed document CAS instead of silently fetching a newer head", async () => {
    const f = fixture();
    await f.client.details(productId);
    f.details.documents[0].revision = 99;
    await f.client.save(productId, "identity", body, docId);
    expect((f.calls.at(-1)?.body as { expectedRevisions: Record<string, number> }).expectedRevisions[docId]).toBe(5);
    expect(f.calls.filter(call => call.path.includes("/entity-details/"))).toHaveLength(1);
  });
  it.each(["unknown", "none"])("does not invent a value for %s facts", async knowledge => {
    const f = fixture();
    await f.client.details(productId);
    await expect(f.client.save(productId, "identity", { ...body, fields: { ...body.fields, model: { knowledge, value: "推测型号" } } }, docId)).rejects.toThrow("推测");
    expect(f.calls.filter(call => call.method === "POST")).toHaveLength(0);
  });
  it("refuses a version from another document before confirmation", async () => {
    const f = fixture();
    await f.client.details(productId);
    await expect(f.client.confirm(productId, docId, id(100), "确认")).rejects.toThrow();
    expect(f.calls.filter(call => call.method === "POST")).toHaveLength(0);
  });
  it("adopts only an explicit candidate belonging to the product", async () => {
    const f = fixture();
    await expect(f.client.adopt(productId, id(100))).rejects.toThrow();
    await f.client.adopt(productId, takeId);
    expect(f.calls.at(-1)?.body).toMatchObject({ type: "take.select", scope: { entityIds: [productId] }, expectedRevisions: { [productId]: 4, [takeId]: 3 }, payload: { id: takeId } });
  });
  it("reuses a fresh same-project original as an unadopted native product candidate", async () => {
    const f = fixture(), original = reusableSource(f);
    await f.client.reuse(productId, original.take.id);
    const writes = f.calls.filter(call => call.method !== "GET");
    expect(writes).toHaveLength(1);
    expect(writes[0].body).toMatchObject({ type: "take.reuse", scope: { entityIds: [original.source.id, productId] }, expectedRevisions: { [productId]: 4, [original.source.id]: 6, [original.take.id]: 7 }, payload: { entityId: productId, sourceEntityId: original.source.id, sourceTakeId: original.take.id, assetId: original.asset.id, sha256: original.asset.sha256 } });
    expect((writes[0].body as { payload: object }).payload).not.toHaveProperty("selected");
    expect((writes[0].body as { payload: object }).payload).not.toHaveProperty("provenance");
    expect(f.calls.some(call => call.path.includes("/uploads"))).toBe(false);
    expect(f.client.operations()[0]).toMatchObject({ type: "take.reuse", state: "accepted", productId });
  });
  it.each(["foreign-asset", "missing-source", "rejected", "non-image", "bad-sha", "self", "wrong-target", "foreign-branch"])("refuses unavailable existing original %s before any POST", async invalid => {
    const f = fixture(), original = reusableSource(f);
    if (invalid === "foreign-asset") original.asset.projectId = id(200);
    if (invalid === "missing-source") f.snapshot.entities = f.snapshot.entities.filter(row => row.id !== original.source.id);
    if (invalid === "rejected") original.take.status = "rejected";
    if (invalid === "non-image") original.asset.mimeType = "audio/wav";
    if (invalid === "bad-sha") original.asset.sha256 = "invalid";
    if (invalid === "self") original.take.entityId = productId;
    if (invalid === "wrong-target") f.snapshot.entities[0].type = "shot";
    if (invalid === "foreign-branch") Object.assign(original.take, { branchId: id(201) });
    await expect(f.client.reuse(productId, original.take.id)).rejects.toMatchObject({ kind: "invalid" });
    expect(f.calls.filter(call => call.method !== "GET")).toHaveLength(0);
  });
});

describe("durable source identity and GET-only recovery", () => {
  it.each(["denied", "cleared", "corrupt"])("sends zero command POSTs when journal is %s", async mode => {
    const f = fixture();
    f.storage.setItem = (key, value) => {
      if (mode === "denied") throw new Error("quota");
      f.storage.data.set(key, mode === "cleared" ? "" : value.replace('"pending"', '"accepted"'));
    };
    await expect(f.client.create("商品")).rejects.toMatchObject({ kind: "journal" });
    expect(f.calls.filter(call => call.method === "POST")).toHaveLength(0);
  });
  it.each(["entity.create", "entityDetails.save", "entityDetails.confirm", "take.select", "take.reuse"] as const)("recovers %s through its exact original receipt after reload", async type => {
    const f = fixture({ lost: true });
    const original = reusableSource(f);
    await f.client.details(productId);
    const action = () => type === "entity.create" ? f.client.create("商品") : type === "entityDetails.save" ? f.client.save(productId, "identity", body, docId) : type === "entityDetails.confirm" ? f.client.confirm(productId, docId, versionId, "明确确认") : type === "take.reuse" ? f.client.reuse(productId, original.take.id) : f.client.adopt(productId, takeId);
    await expect(action()).rejects.toMatchObject({ kind: "unknown" });
    const op = f.client.operations()[0];
    const reload = new ProductVisualSourceClient(scope, { http: f.http, storage: f.storage, session });
    await reload.recover(op.id);
    expect(reload.operations()[0].state).toBe("accepted");
    expect(f.calls.filter(call => call.method === "POST")).toHaveLength(1);
    expect(f.calls.at(-1)?.method).toBe("GET");
    expect(f.calls.at(-1)?.path).toContain(type === "entity.create" ? "/create-commands/" : type.startsWith("entityDetails") ? "/detail-commands/" : "/receipt");
  });
  it.each(["entity.create", "entityDetails.save", "entityDetails.confirm", "take.select", "take.reuse"] as const)("keeps %s sent and pending when storing its accepted receipt fails", async type => {
    const f = fixture();
    const original = reusableSource(f);
    await f.client.details(productId);
    const persist = f.storage.setItem.bind(f.storage);
    f.storage.setItem = (key, value) => {
      if (JSON.parse(value).operations.some((op: ProductSourceOperation) => op.state === "accepted")) throw new Error("quota after actual POST");
      persist(key, value);
    };
    const action = () => type === "entity.create" ? f.client.create("商品") : type === "entityDetails.save" ? f.client.save(productId, "identity", body, docId) : type === "entityDetails.confirm" ? f.client.confirm(productId, docId, versionId, "明确确认") : type === "take.reuse" ? f.client.reuse(productId, original.take.id) : f.client.adopt(productId, takeId);
    const error = await action().catch(cause => cause);
    expect(error).toMatchObject({ kind: "unknown" });
    expect(error.message).toContain("待核对"); expect(error.message).not.toContain("没有发送");
    const op = f.client.operations()[0];
    expect(op.state).toBe("pending"); expect(f.receipts.get(op.id)?.state).toBe("accepted");
    expect(f.calls.filter(call => call.method === "POST")).toHaveLength(1);
    const reload = new ProductVisualSourceClient(scope, { http: f.http, storage: f.storage, session });
    await expect(reload.recover(op.id)).rejects.toMatchObject({ kind: "unknown" });
    await expect(reload.create("不可重派")).rejects.toMatchObject({ kind: "unknown" });
    expect(reload.operations()[0]).toEqual(op);
    f.storage.setItem = persist;
    await reload.recover(op.id);
    expect(reload.operations()[0].state).toBe("accepted");
    expect(f.calls.filter(call => call.method === "POST")).toHaveLength(1);
    expect(f.calls.slice(-2).every(call => call.method === "GET")).toBe(true);
  });
  it("retains not_found and does not infer completion from equal current product", async () => {
    const f = fixture({ lost: true });
    await expect(f.client.create("杯子")).rejects.toThrow();
    const op = f.client.operations()[0]; f.receipts.clear();
    f.snapshot.entities.push({ id: op.productId, type: "product", title: "杯子", revision: 1 });
    await expect(f.client.recover(op.id)).rejects.toMatchObject({ kind: "unknown" });
    await expect(f.client.create("杯子")).rejects.toMatchObject({ kind: "unknown" });
    expect(f.client.operations()[0].state).toBe("pending");
    expect(f.calls.filter(call => call.method === "POST")).toHaveLength(1);
  });
  it("does not unlock a malformed or changed original request", async () => {
    const f = fixture({ lost: true });
    await expect(f.client.create("杯子")).rejects.toThrow();
    const op = f.client.operations()[0], receipt = f.receipts.get(op.id)!;
    receipt.request = { ...(receipt.request as object), actor: { kind: "user", id: id(900) } };
    await expect(f.client.recover(op.id)).rejects.toMatchObject({ kind: "invalid" });
    expect(f.client.operations()[0].state).toBe("pending");
  });
  it("resolves a real durable rejection without another write", async () => {
    const f = fixture({ rejected: true });
    await f.client.details(productId);
    await expect(f.client.save(productId, "identity", body, docId)).rejects.toMatchObject({ kind: "unknown" });
    await expect(f.client.recover(f.client.operations()[0].id)).rejects.toMatchObject({ kind: "rejected" });
    expect(f.client.operations()[0].state).toBe("rejected");
    expect(f.calls.filter(call => call.method === "POST")).toHaveLength(1);
  });
  it("does not accept an unrelated immediate result", async () => {
    const f = fixture({ resultInvalid: true });
    await expect(f.client.create("杯子")).rejects.toMatchObject({ kind: "unknown" });
    expect(f.client.operations()[0].state).toBe("pending");
  });
  it("isolates the complete journal by actor and rejects tampered scope", async () => {
    const f = fixture({ lost: true });
    await expect(f.client.create("杯子")).rejects.toThrow();
    const other = new ProductVisualSourceClient({ ...scope, actorId: id(100) }, { http: f.http, storage: f.storage });
    expect(other.operations()).toEqual([]);
    const [key, raw] = [...f.storage.data][0];
    f.storage.data.set(key, raw.replace(scope.branchId, id(101)));
    expect(() => f.client.operations()).toThrow("身份");
  });
});

describe("product original multipart upload", () => {
  it.each([false, true])("uploads to the original product and leaves candidate unselected (lost complete=%s)", async loseUploadComplete => {
    const f = fixture({ loseUploadComplete });
    const result = await f.client.upload(productId, new File(["true original image bytes"], "product.png", { type: "image/png" }));
    expect(result.result?.take.selected).toBe(false);
    expect(f.client.operations()[0]).toMatchObject({ type: "asset.upload", state: "accepted", productId });
    expect(f.calls.filter(call => call.method === "POST" && call.path === "/uploads")).toHaveLength(1);
    expect(f.calls.find(call => call.path === "/uploads")?.body).toMatchObject({ entityId: productId, projectId: scope.projectId, branchId: scope.branchId });
    expect(f.calls.filter(call => call.method === "POST" && call.path.endsWith("/commands"))).toHaveLength(0);
    expect(f.calls.filter(call => call.method === "POST" && call.path.endsWith("/complete"))).toHaveLength(1);
  });
  it("blocks source parts if the durable upload identity disappears after creation", async () => {
    const f = fixture();
    const transport: Pick<Http, "request"> = { request: async <T>(method: Method, path: string, value?: unknown) => {
      const out = await f.http.request<T>(method, path, value);
      if (method === "POST" && path === "/uploads") f.storage.data.clear();
      return out;
    } };
    const client = new ProductVisualSourceClient(scope, { http: transport, storage: f.storage, session });
    await expect(client.upload(productId, new File(["image bytes"], "product.png", { type: "image/png" }))).rejects.toThrow();
    expect(f.calls.filter(call => call.method === "PUT")).toHaveLength(0);
    expect(f.calls.filter(call => call.method === "POST" && call.path.endsWith("/complete"))).toHaveLength(0);
  });
  it("keeps a completed upload pending after quota failure and recovers only the original GET", async () => {
    const f = fixture(), persist = f.storage.setItem.bind(f.storage);
    f.storage.setItem = (key, value) => {
      if (JSON.parse(value).operations.some((op: ProductSourceOperation) => op.state === "accepted")) throw new Error("quota after actual complete");
      persist(key, value);
    };
    const file = new File(["true original image bytes"], "product.png", { type: "image/png" });
    const error = await f.client.upload(productId, file).catch(cause => cause);
    expect(error).toMatchObject({ kind: "unknown" });
    expect(error.message).toContain("待核对"); expect(error.message).not.toContain("没有发送");
    const op = f.client.operations()[0], writes = f.calls.filter(call => call.method !== "GET");
    expect(op.state).toBe("pending");
    expect(writes.filter(call => call.method === "POST" && call.path === "/uploads")).toHaveLength(1);
    expect(writes.filter(call => call.method === "POST" && call.path.endsWith("/complete"))).toHaveLength(1);
    const reload = new ProductVisualSourceClient(scope, { http: f.http, storage: f.storage, session });
    await expect(reload.recover(op.id)).rejects.toMatchObject({ kind: "unknown" });
    await expect(reload.upload(productId, file)).rejects.toMatchObject({ kind: "unknown" });
    expect(reload.operations()[0]).toEqual(op);
    f.storage.setItem = persist;
    const result = await reload.recover(op.id);
    expect(result).toMatchObject({ state: "completed", result: { take: { selected: false } } });
    expect(reload.operations()[0].state).toBe("accepted");
    expect(f.calls.filter(call => call.method !== "GET")).toEqual(writes);
    expect(f.calls.slice(-2).map(call => ({ method: call.method, path: call.path }))).toEqual([{ method: "GET", path: `/uploads/${op.id}` }, { method: "GET", path: `/uploads/${op.id}` }]);
  });
  it("rejects wrong media and a foreign session before any upload write", async () => {
    const f = fixture();
    await expect(f.client.upload(productId, new File(["svg"], "product.svg", { type: "image/svg+xml" }))).rejects.toThrow("PNG");
    const client = new ProductVisualSourceClient(scope, { http: f.http, storage: f.storage, session: { ...session, user: { ...session.user, id: id(999) } } });
    await expect(client.upload(productId, new File(["image"], "product.png", { type: "image/png" }))).rejects.toThrow();
    expect(f.calls.filter(call => call.method !== "GET")).toHaveLength(0);
  });
});
