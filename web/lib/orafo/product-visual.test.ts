import { describe, expect, it, vi } from "vitest";
import { createHttp } from "./http";
import { ProductVisualClient, PRODUCT_METHOD_REF, productVisualSame, type ProductVisualScope, type ProductVisualView } from "./product-visual";
import { productVisualCanWrite, productVisualCandidateSelected, productVisualInitialDesign, productVisualReviewId, productVisualStage } from "./product-visual-state";

const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const scope: ProductVisualScope = { workspaceId: id(1), actorId: id(2), projectId: id(3), branchId: id(4) };
const hash = "a".repeat(64), invocation = id(5), operation = id(6);
function storage() { const map = new Map<string, string>(); return { map, getItem: (key: string) => map.get(key) ?? null, setItem: (key: string, raw: string) => { map.set(key, raw); } }; }
function command(messageId = operation) { return { action: { invocationId: invocation, messageId, branchId: scope.branchId, expectedRevision: 1, sourceDigest: hash, planDigest: hash }, kind: "background.select", candidate: { itemId: id(7), generation: 1, operationId: id(8), runId: id(9), takeId: id(10), assetId: id(11), sha256: hash, bytes: 24, width: 1024, height: 1024 }, reason: "对照后选择实际背景" }; }
function receipt(request = command(), overrides: Record<string, unknown> = {}) { return { schemaVersion: 1, kind: "product-visual-background-action", scope, invocationId: invocation, messageId: operation, request, canonicalRequest: JSON.stringify({ scope, request }), requestHash: hash, state: "accepted", revision: 2, ...overrides }; }
function harness(handler: (method: string, path: string, body: Record<string, unknown> | undefined) => unknown | Promise<unknown>, store = storage()) {
  const requests: { method: string; path: string; body?: Record<string, unknown> }[] = [];
  const http = createHttp({ base: "", retryDelayMs: 0, fetchImpl: vi.fn(async (url, init) => { const method = init?.method ?? "GET", path = String(url), body = typeof init?.body === "string" ? JSON.parse(init.body) : undefined; requests.push({ method, path, body }); const value = await handler(method, path, body); return new Response(JSON.stringify(value), { status: 200, headers: { "Content-Type": "application/json" } }); }) });
  return { client: new ProductVisualClient(scope, { http, storage: store }), http, store, requests };
}

describe("original product method journal", () => {
  it("persists the exact scoped original request before its only POST", async () => {
    const saved = storage();
    const h = harness((_method, _path, body) => { const journal = JSON.parse([...saved.map.values()][0]); expect(journal.scope).toEqual(scope); expect(journal.operations[0]).toMatchObject({ id: operation, state: "pending", request: body }); return receipt(); }, saved);
    await h.client.submit("background-decisions", invocation, operation, command());
    expect(h.requests).toHaveLength(1); expect(h.requests[0].method).toBe("POST"); expect(h.client.operations()[0].state).toBe("accepted");
  });
  it("lost success response reloads and reads only the original receipt", async () => {
    const h = harness(method => { if (method === "POST") throw new TypeError("lost response"); return receipt(); });
    await expect(h.client.submit("background-decisions", invocation, operation, command())).rejects.toMatchObject({ kind: "unknown" });
    const reloaded = new ProductVisualClient(scope, { http: h.http, storage: h.store });
    await expect(reloaded.submit("background-decisions", invocation, id(20), command(id(20)))).rejects.toMatchObject({ kind: "unknown" });
    await reloaded.recover(operation);
    expect(h.requests.map(r => r.method)).toEqual(["POST", "GET"]);
    expect(h.requests[1].path).toContain(`/background-decisions/${operation}?branchId=${scope.branchId}`);
    expect(reloaded.operations()[0]).toMatchObject({ id: operation, state: "accepted", request: command() });
  });
  it("typed not_found keeps the original pending identity and blocks another send", async () => {
    const h = harness(method => { if (method === "POST") throw new TypeError("offline"); return receipt(command(), { state: "not_found", request: null }); });
    await expect(h.client.submit("background-decisions", invocation, operation, command())).rejects.toMatchObject({ kind: "unknown" });
    await expect(h.client.recover(operation)).rejects.toMatchObject({ kind: "unknown" });
    await expect(h.client.submit("background-decisions", invocation, id(21), command(id(21)))).rejects.toMatchObject({ kind: "unknown" });
    expect(h.client.operations()[0].state).toBe("pending"); expect(h.requests.filter(r => r.method === "POST")).toHaveLength(1);
  });
  it.each(["missing", "noop", "quota", "corrupt"])("%s storage prevents the first POST", async mode => {
    const saved = storage();
    if (mode === "missing") saved.getItem = () => { throw Error("disabled"); };
    if (mode === "noop") saved.setItem = () => {};
    if (mode === "quota") saved.setItem = () => { throw Error("quota"); };
    if (mode === "corrupt") saved.getItem = () => "{}";
    const h = harness(() => receipt(), saved);
    await expect(h.client.submit("background-decisions", invocation, operation, command())).rejects.toMatchObject({ kind: "journal" });
    expect(h.requests).toHaveLength(0);
  });
  it("storage failure after the POST reports unknown and retains the original pending row", async () => {
    const saved = storage(), originalSet = saved.setItem; let writes = 0;
    saved.setItem = (k, v) => { if (++writes > 1) throw Error("quota after response"); originalSet(k, v); };
    const h = harness(() => receipt(), saved);
    await expect(h.client.submit("background-decisions", invocation, operation, command())).rejects.toMatchObject({ kind: "unknown" });
    expect(h.requests).toHaveLength(1); expect(h.client.operations()[0].state).toBe("pending");
  });
  it.each(["actor", "project", "branch", "request", "canonical"])("rejects a %s mismatch instead of calling it saved", async mismatch => {
    const bad = receipt();
    if (mismatch === "actor") bad.scope = { ...scope, actorId: id(50) };
    if (mismatch === "project") bad.scope = { ...scope, projectId: id(50) };
    if (mismatch === "branch") bad.scope = { ...scope, branchId: id(50) };
    if (mismatch === "request") bad.request.reason = "another request";
    if (mismatch === "canonical") bad.canonicalRequest = JSON.stringify({ scope, request: { ...command(), reason: "another request" } });
    const h = harness(() => bad);
    await expect(h.client.submit("background-decisions", invocation, operation, command())).rejects.toMatchObject({ kind: "unknown" });
    expect(h.client.operations()[0].state).toBe("pending");
  });
  it("JSON object key order does not change an otherwise exact receipt", async () => {
    const request = command(), reverse = Object.fromEntries(Object.entries(request).reverse());
    const h = harness(() => receipt(reverse as ReturnType<typeof command>, { canonicalRequest: JSON.stringify({ request: reverse, scope: Object.fromEntries(Object.entries(scope).reverse()) }) }));
    await h.client.submit("background-decisions", invocation, operation, request); expect(h.client.operations()[0].state).toBe("accepted");
  });
  it("a received design is not treated as applied or allowed to clear its pending identity", async () => {
    const request = { plan: { request: { action: command().action }, command: { commandId: id(70) } }, editLeases: [] };
    const h = harness(() => ({ ...receipt(), state: "received", request: request.plan, canonicalRequest: JSON.stringify({ scope, plan: request.plan }) }));
    await expect(h.client.submit("designs", invocation, operation, request)).rejects.toMatchObject({ kind: "unknown" });
    expect(h.client.operations()[0].state).toBe("pending");
  });
  it("uses the original rejected receipt to resolve a pending write without repeating it", async () => {
    const h = harness(() => receipt(command(), { state: "rejected", message: "原来源已改变" }));
    await expect(h.client.submit("background-decisions", invocation, operation, command())).rejects.toMatchObject({ kind: "rejected", message: "原来源已改变" });
    expect(h.client.operations()[0].state).toBe("rejected"); expect(h.requests).toHaveLength(1);
  });
  it("separates account, workspace, project and branch journals", async () => {
    const h = harness(() => receipt()); await h.client.submit("background-decisions", invocation, operation, command());
    for (const field of Object.keys(scope) as (keyof ProductVisualScope)[]) expect(new ProductVisualClient({ ...scope, [field]: id(90) }, { http: h.http, storage: h.store }).operations()).toEqual([]);
  });
});

describe("fixed method reads and quote identity", () => {
  it("quotes only a model pinned to the exact original configuration", async () => {
    const request = { action: command().action, sessionId: id(40), directionId: id(7), generation: 1, redoNote: "" };
    const h = harness((method, path) => method === "POST" ? { request, digest: hash, selection: { invocationId: invocation, directionId: id(7), configurationId: hash } } : { scope, invocationId: invocation, state: "accepted", preview: { source: { digest: hash }, plan: { digest: hash }, dependencyLock: { dependencies: [{ kind: "capability", id: "image.generate", configurationId: hash, model: "image-01" }] } } });
    expect((await h.client.backgroundPreview(request)).model).toBe("image-01");
    expect(h.requests.map(r => r.method)).toEqual(["POST", "GET"]); expect(h.requests[0].path).toContain("background-preview"); expect(h.requests[1].path).toContain("/admission?");
  });
  it("a changed configuration blocks quoting instead of choosing a current image model", async () => {
    const request = { action: command().action, sessionId: id(40), directionId: id(7), generation: 1, redoNote: "" };
    const h = harness(method => method === "POST" ? { request, digest: hash, selection: { invocationId: invocation, directionId: id(7), configurationId: hash } } : { scope, invocationId: invocation, state: "accepted", preview: { source: { digest: hash }, plan: { digest: hash }, dependencyLock: { dependencies: [{ kind: "capability", id: "image.generate", configurationId: "b".repeat(64), model: "another" }] } } });
    await expect(h.client.backgroundPreview(request)).rejects.toThrow("固定图像模型无法核对"); expect(h.requests.some(r => r.path.includes("billing") || r.path.includes("/runtime/runs"))).toBe(false);
  });
  it("history pages remain scoped GETs and never create a method", async () => {
    const h = harness(() => ({ schemaVersion: 1, scope, items: [{ invocationId: invocation }], nextCursor: id(60) }));
    await h.client.history(); await h.client.history(id(60)); expect(h.requests.every(r => r.method === "GET")).toBe(true); expect(h.requests[1].path).toContain(`cursor=${id(60)}`);
  });
  it("method installation is separate from template identity and original image Runs", async () => {
    const h = harness(() => ({ commandId: operation, actorId: scope.actorId, projectId: scope.projectId, installId: id(80), kind: "install.add", selectedVersion: "1.0.0", status: "disabled", revision: 1 }));
    await h.client.submit("install", "", operation, { commandId: operation, projectId: scope.projectId, installId: id(80), kind: "install.add", targetRef: PRODUCT_METHOD_REF, expectedRevision: 0 });
    expect(h.requests[0].path).toBe("/runtime/method-installs/commands"); expect(h.requests[0].body?.targetRef).not.toBe("product-ad");
  });
});

describe("domain state and original templates", () => {
  it("uses the original domain-derived review identity", async () => { expect(await productVisualReviewId(operation)).toBe("29a58adf-8c33-5249-9fc0-2ecdf51ee1e4"); });
  const candidate = command().candidate;
  const view = () => ({ scope, canAct: true, current: { state: "current" }, record: { invocationId: invocation, source: { digest: hash }, plan: { digest: hash, input: { outputs: ["square", "portrait", "landscape"] } }, selectedBackground: candidate }, backgrounds: [], designs: [], renders: [], packages: [], designTemplates: [{ outputSize: "square", initialProperties: { width: 1080, height: 1080, background: "#ffffff", elements: [] }, message: "" }] }) as unknown as ProductVisualView;
  it("does not call three sizes complete when a single saved size has a PNG", () => {
    const v = view(); v.designs = ["square", "portrait", "landscape"].map(outputSize => ({ outputSize, entityId: id(91), revision: 1, background: candidate }));
    v.renders = [{ outputSize: "square", currentDesign: true, output: { png: candidate }, reviews: [{ decision: "accepted" }] }] as unknown as ProductVisualView["renders"];
    expect(productVisualStage(v)).toBe("renders");
  });
  it("an old accepted PNG does not approve a changed saved design", () => {
    const v = view(); v.record.plan.input.outputs = ["square"]; v.designs = [{ outputSize: "square", entityId: id(91), revision: 2, background: candidate }];
    v.renders = [{ outputSize: "square", currentDesign: false, output: { png: candidate }, reviews: [{ decision: "accepted" }] }] as unknown as ProductVisualView["renders"];
    expect(productVisualStage(v)).toBe("renders");
  });
  it("unknown operations and stale source block new writes while history remains available", () => {
    const v = view(); expect(productVisualCanWrite(v, [])).toBe(true); v.current.state = "stale"; expect(productVisualCanWrite(v, [])).toBe(false); v.current.state = "current";
    expect(productVisualCanWrite(v, [{ state: "pending" } as never])).toBe(false);
  });
  it("candidate equality includes its original generation and operation", () => { expect(productVisualCandidateSelected(candidate, { ...candidate, generation: 2 })).toBe(false); expect(productVisualCandidateSelected(candidate, { ...candidate })).toBe(true); });
  it("clones the original server template and refuses to invent missing initial layers", () => {
    const v = view(), draft = productVisualInitialDesign(v, "square"); draft.width = 320; expect(v.designTemplates[0].initialProperties?.width).toBe(1080); expect(() => productVisualInitialDesign(v, "portrait")).toThrow();
  });
  it("semantic comparison keeps ordered layers and exact author text", () => { expect(productVisualSame({ b: 2, a: "原文" }, { a: "原文", b: 2 })).toBe(true); expect(productVisualSame(["A", "B"], ["B", "A"])).toBe(false); expect(productVisualSame("原文 ", "原文")).toBe(false); });
});
