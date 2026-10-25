import { describe, expect, it } from "vitest";
import { OrafoApiError, type Http } from "./http";
import { assetReuseStorageKey, parseAssetReusePending, readAssetReuse, submitAssetReuse, type AssetReusePending, type AssetReuseReceipt } from "./asset-reuse";

const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const original: AssetReusePending = { requestId: id(1), sourceAssetId: id(2), targetProjectId: id(3), targetBranchId: id(4) };
const receipt: AssetReuseReceipt = { ...original, sourceProjectId: id(5), assetId: id(6), takeId: id(7), entityId: id(8), registeredBytes: 12421, state: "applied", createdAt: "2026-10-21T00:00:00Z" };
function transport(fn: (method: string, path: string, body?: unknown) => Promise<unknown>): Pick<Http, "request"> { return { request: fn as Http["request"] }; }

describe("explicit original cross-project reuse", () => {
  it("keeps saved identities scoped to account, workspace and source", () => {
    expect(assetReuseStorageKey(id(10), id(11), id(2))).not.toBe(assetReuseStorageKey(id(10), id(12), id(2)));
    expect(parseAssetReusePending(JSON.stringify({ ...original, ignored: "not sent" }), original.sourceAssetId)).toEqual(original);
    expect(() => parseAssetReusePending(JSON.stringify(original), id(99))).toThrow("无法核对");
    expect(() => parseAssetReusePending('{"requestId":"invalid"}', id(2))).toThrow("无法核对");
  });
  it("sends only the explicit target and original request, never adoption or storage details", async () => {
    const calls: unknown[] = [];
    const result = await submitAssetReuse(original, transport(async (method, path, body) => { calls.push({ method, path, body }); return receipt; }));
    expect(result).toEqual(receipt);
    expect(calls).toEqual([{ method: "POST", path: `/assets/${id(2)}/reuse`, body: { requestId: id(1), targetProjectId: id(3), targetBranchId: id(4) } }]);
  });
  it("recovers a dropped POST response only by the same original receipt GET", async () => {
    const calls: string[] = [];
    const result = await submitAssetReuse(original, transport(async (method, path) => { calls.push(`${method} ${path}`); if (method === "POST") throw new Error("lost response"); return receipt; }));
    expect(result.assetId).toBe(id(6));
    expect(calls).toEqual([`POST /assets/${id(2)}/reuse`, `GET /asset-reuses/${id(1)}`]);
  });
  it("keeps an unresolved request without another POST or a replacement identity", async () => {
    let posts = 0;
    await expect(submitAssetReuse(original, transport(async method => { if (method === "POST") { posts++; throw new Error("timeout"); } throw new OrafoApiError(404, { code: "not_found", message: "no receipt" }); }))).rejects.toThrow("暂未确认");
    expect(posts).toBe(1);
    expect(original.requestId).toBe(id(1));
  });
  it("preserves a definitive forbidden response after GET proves no receipt", async () => {
    const forbidden = new OrafoApiError(403, { code: "forbidden", message: "只读身份" });
    await expect(submitAssetReuse(original, transport(async method => { if (method === "POST") throw forbidden; throw new OrafoApiError(404, { code: "not_found", message: "no receipt" }); }))).rejects.toBe(forbidden);
  });
  it("does not display success for another source, target or invalid output", async () => {
    for (const wrong of [{ ...receipt, sourceAssetId: id(90) }, { ...receipt, targetProjectId: id(91) }, { ...receipt, assetId: "not-a-uuid" }]) {
      await expect(readAssetReuse(original, transport(async () => wrong))).rejects.toThrow("身份无法核对");
    }
  });
  it("receipt reads never dispatch a reuse", async () => {
    const methods: string[] = [];
    await readAssetReuse(original, transport(async method => { methods.push(method); return receipt; }));
    expect(methods).toEqual(["GET"]);
  });
  it("treats HTTP408 and a failed recovery read as unknown, preserving original identity", async () => {
    const timeout = new OrafoApiError(408, { code: "timeout", message: "等待超时" });
    let posts = 0;
    await expect(submitAssetReuse(original, transport(async method => { if (method === "POST") { posts++; throw timeout; } throw new OrafoApiError(404, { code: "not_found", message: "not yet committed" }); }))).rejects.toThrow("暂未确认");
    expect(posts).toBe(1);
  });
  it("does not call a forbidden response definitive when its original receipt cannot be read", async () => {
    await expect(submitAssetReuse(original, transport(async method => { if (method === "POST") throw new OrafoApiError(403, { code: "forbidden", message: "token changed" }); throw new Error("recovery offline"); }))).rejects.toThrow("暂未确认");
  });
});
