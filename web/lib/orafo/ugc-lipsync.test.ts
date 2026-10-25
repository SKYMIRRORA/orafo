import { describe, expect, it } from "vitest";
import { OrafoApiError, type Http } from "./http";
import { CreativeToolNotSubmittedError, CreativeToolOutcomeUnknownError } from "./creative-tools";
import { cancelUgcLipsync, executeUgcLipsync, getUgcLipsyncCapabilities, matchUgcLipsyncReceipt, prepareUgcLipsync, validateUgcLipsyncPreparation } from "./ugc-lipsync";

const ids = Array.from({ length: 14 }, (_, n) => `10000000-0000-4000-8000-${String(n).padStart(12, "0")}`);
const [operationId, projectId, branchId, actorId, workspaceId, videoAssetId, audioAssetId] = ids;
const digest = "a".repeat(64);
const input = { operationId, branchId, videoAssetId, audioAssetId };
const source = (audio: boolean) => ({ actorId, workspaceId, projectId, branchId, entityId: ids[audio ? 9 : 7], entityRevision: 1, takeId: ids[audio ? 10 : 8], takeRevision: 1, assetId: audio ? audioAssetId : videoAssetId, sha256: digest, size: 1234, mimeType: audio ? "audio/wav" : "video/mp4" });
const facts = { width: 256, height: 256, frames: 10, fpsNumerator: 25, fpsDenominator: 1, durationMs: 400, audioStreams: 0 };
function receipt() { return { id: operationId, projectId, branchId, actorId, workspaceId, state: "prepared", digest, video: source(false), audio: source(true), videoFacts: facts, audioFacts: { durationMs: 400, sampleRate: 16000, channels: 1 }, engine: "musetalk-v15-cpu-opencv-v1", profileDigest: digest, createdAt: "2026-10-24T00:00:00Z", updatedAt: "2026-10-24T00:00:00Z" }; }
function transport(responses: Array<unknown | Error>) {
  const calls: Array<{ method: string; path: string; body: unknown }> = [];
  return { calls, request: (async (method: string, path: string, body: unknown) => { calls.push({ method, path, body }); const next = responses.shift(); if (next instanceof Error) throw next; return next; }) as Http["request"] };
}

describe("UGC original-operation client", () => {
  it("accepts only distinct UUID source identities and no hidden parameters", () => {
    expect(validateUgcLipsyncPreparation(input)).toEqual(input);
    expect(() => validateUgcLipsyncPreparation({ ...input, audioAssetId: videoAssetId })).toThrow();
    expect(() => validateUgcLipsyncPreparation({ ...input, videoAssetId: "https://remote/video.mp4" })).toThrow();
    expect(() => validateUgcLipsyncPreparation({ ...input, shell: "ffmpeg" })).toThrow();
  });
  it("parses the explicit local capability and bounded limits", async () => {
    const cap = { available: false, reason: "未配置本地权重", engine: "musetalk-v15-cpu-opencv-v1", execution: "local-media-operation", limits: { maxDurationMs: 10000, maxInputPixels: 921600 } };
    expect(await getUgcLipsyncCapabilities(transport([cap]))).toEqual(cap);
    await expect(getUgcLipsyncCapabilities(transport([{ ...cap, execution: "remote-paid" }]))).rejects.toThrow();
  });
  it("rejects a receipt for any other original source or scope", () => {
    for (const altered of [
      { ...receipt(), projectId: ids[13] },
      { ...receipt(), video: { ...source(false), actorId: ids[13] } },
      { ...receipt(), audio: { ...source(true), assetId: ids[13] } },
      { ...receipt(), digest: "b".repeat(64) },
    ]) expect(() => matchUgcLipsyncReceipt(altered, projectId, branchId, operationId, input, digest)).toThrow(CreativeToolOutcomeUnknownError);
  });
  it("requires a real successful output with the same-origin original asset URL", () => {
    expect(() => matchUgcLipsyncReceipt({ ...receipt(), state: "succeeded" }, projectId, branchId, operationId)).toThrow();
    const output = { assetId: ids[11], takeId: ids[12], sha256: digest, size: 999, facts: { ...facts, audioStreams: 1 }, url: `/api/v1/assets/${ids[11]}/file` };
    expect(matchUgcLipsyncReceipt({ ...receipt(), state: "succeeded", output }, projectId, branchId, operationId).output).toEqual(output);
    expect(() => matchUgcLipsyncReceipt({ ...receipt(), state: "succeeded", output: { ...output, url: "https://remote/result.mp4" } }, projectId, branchId, operationId)).toThrow();
  });
  it("recovers lost preparation by one GET and never repeats POST", async () => {
    const http = transport([new Error("response lost"), receipt()]);
    expect((await prepareUgcLipsync(projectId, input, http)).id).toBe(operationId);
    expect(http.calls.map(c => c.method)).toEqual(["POST", "GET"]);
    expect(http.calls[1].path).toContain(operationId);
  });
  it("releases only a definitive refusal plus original GET 404", async () => {
    const http = transport([new OrafoApiError(400, { code: "invalid_argument", message: "bad input" }), new OrafoApiError(404, { code: "not_found", message: "missing" })]);
    await expect(prepareUgcLipsync(projectId, input, http)).rejects.toBeInstanceOf(CreativeToolNotSubmittedError);
    expect(http.calls.map(c => c.method)).toEqual(["POST", "GET"]);
  });
  it("preserves unknown identity after a server failure or lost read", async () => {
    for (const failure of [new Error("network"), new OrafoApiError(500, { code: "internal", message: "lost" })]) {
      const http = transport([failure, new OrafoApiError(404, { code: "not_found", message: "missing" })]);
      await expect(prepareUgcLipsync(projectId, input, http)).rejects.toBeInstanceOf(CreativeToolOutcomeUnknownError);
      expect(http.calls.map(c => c.method)).toEqual(["POST", "GET"]);
    }
  });
  it("recovers lost execute from the same digest and operation only", async () => {
    const http = transport([new Error("response lost"), { ...receipt(), state: "running" }]);
    expect((await executeUgcLipsync(projectId, branchId, operationId, digest, http)).state).toBe("running");
    expect(http.calls.map(c => c.method)).toEqual(["POST", "GET"]);
    expect(http.calls[0].body).toEqual({ branchId, expectedDigest: digest });
  });
  it("keeps a definitive execution refusal reviewable without automatic retry", async () => {
    const refusal = new OrafoApiError(409, { code: "conflict", message: "engine busy" });
    const http = transport([refusal]);
    await expect(executeUgcLipsync(projectId, branchId, operationId, digest, http)).rejects.toBe(refusal);
    expect(http.calls.map(c => c.method)).toEqual(["POST"]);
  });
  it("recovers a cancellation response by reading the original operation", async () => {
    const http = transport([new Error("lost cancel"), { ...receipt(), state: "cancelled" }]);
    expect((await cancelUgcLipsync(projectId, branchId, operationId, http)).state).toBe("cancelled");
    expect(http.calls.map(c => c.method)).toEqual(["POST", "GET"]);
  });
});
