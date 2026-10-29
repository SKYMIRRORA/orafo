import { beforeEach, describe, expect, it, vi } from "vitest";
import { OrafoApiError } from "./http";
import { CreativeToolNotSubmittedError } from "./creative-tools";
import { quoteGeneration, type GenerationQuote } from "./generation-quote";
import { createImageRun, getCapabilities, getRun, type Capability, type RunRow } from "./runtime";
import { bindCharacterIdentity, CharacterIdentityUnknownError, confirmCharacterIdentityImage, createCharacterIdentityImagePending, getCharacterIdentity, getCharacterIdentityBinding, parseCharacterIdentityImagePending, quoteCharacterIdentityImage, readCharacterIdentityImage, saveCharacterIdentity, validateCharacterIdentitySave, type CharacterIdentity, type CharacterIdentityBinding, type CharacterIdentityBindingRequest, type CharacterIdentitySaveRequest } from "./character-identity";

vi.mock("./generation-quote", () => ({ quoteGeneration: vi.fn() }));
vi.mock("./runtime", async importOriginal => ({ ...await importOriginal<typeof import("./runtime")>(), createImageRun: vi.fn(), getCapabilities: vi.fn(), getRun: vi.fn() }));

const id = (n: number) => `11111111-1111-4111-8111-${String(n).padStart(12, "0")}`;
const date = "2026-10-24T00:00:00Z";
const request: CharacterIdentitySaveRequest = { requestId: id(1), identityId: id(2), expectedRevision: 0, name: "花店人物", sourceProjectId: id(3), sourceBranchId: id(4), sourceEntityId: id(5), sourceTakeId: id(6), invariants: { face: "圆脸", hair: "黑色齐肩发", body: "中等身高", marks: "左眉小痣" }, reviewConfirmed: true, reviewNote: "人工核对正脸和识别标志" };
const persona: CharacterIdentity = { id: id(2), name: request.name, revision: 1, latestVersionId: id(7), versions: [{ id: id(7), identityId: id(2), number: 1, name: request.name, invariants: request.invariants, source: { projectId: id(3), branchId: id(4), entityId: id(5), takeId: id(6), assetId: id(8), sha256: "a".repeat(64), mime: "image/png", size: 160, width: 32, height: 40 }, reviewNote: request.reviewNote, createdAt: date }] };
const bindingRequest: CharacterIdentityBindingRequest = { requestId: id(9), versionId: id(7), projectId: id(10), branchId: id(11), targetEntityId: id(12) };
const fixed: CharacterIdentityBinding = { id: id(9), identityId: id(2), versionId: id(7), projectId: id(10), branchId: id(11), targetEntityId: id(12), number: 1, referenceAssetId: id(13), referenceTakeId: id(14), reuseRequestId: id(15), registeredBytes: 160, generationPrefix: "固定人物第一版\n脸部圆脸、黑色齐肩发\n", version: persona.versions[0], createdAt: date };
const quote: GenerationQuote = { version: "api-cost-2026-10-19", credits: 25, estimate: false, lines: [{ sku: "image.standard", model: "reference-model", calls: 1, perCall: 25, credits: 25 }] };
const caps: Capability[] = [{ id: "image.multireference", available: true, model: "reference-model" }];
const apiError = (status: number, details?: unknown) => new OrafoApiError(status, { code: "test", message: "test", details });

beforeEach(() => { vi.clearAllMocks(); vi.mocked(quoteGeneration).mockResolvedValue(quote); vi.mocked(getCapabilities).mockResolvedValue(caps); });

describe("reviewed persistent identity client", () => {
  it("requires explicit reviewed source and every invariant before any write", async () => {
    const transport = { request: vi.fn() };
    for (const bad of [{ ...request, reviewConfirmed: false }, { ...request, sourceTakeId: "guess" }, { ...request, invariants: { ...request.invariants, face: "" } }, { ...request, reviewNote: "" }]) {
      expect(() => validateCharacterIdentitySave(bad)).toThrow();
      await expect(saveCharacterIdentity(bad as CharacterIdentitySaveRequest, transport)).rejects.toThrow();
    }
    expect(transport.request).not.toHaveBeenCalled();
  });

  it("recovers a lost save with one GET of the original immutable receipt", async () => {
    const transport = { request: vi.fn().mockRejectedValueOnce(apiError(0)).mockResolvedValueOnce(persona) };
    await expect(saveCharacterIdentity(request, transport)).resolves.toEqual(persona);
    expect(transport.request.mock.calls).toEqual([["POST", "/character-identities", request], ["GET", `/character-identities/saves/${id(1)}`]]);
  });

  it("keeps an uncertain save when the original receipt is not visible", async () => {
    const transport = { request: vi.fn().mockRejectedValueOnce(apiError(503)).mockRejectedValueOnce(apiError(404)) };
    await expect(saveCharacterIdentity(request, transport)).rejects.toEqual(expect.objectContaining({ name: "CharacterIdentityUnknownError", requestId: id(1) }));
    expect(transport.request).toHaveBeenCalledTimes(2);
  });

  it("releases only a definitively rejected save with an absent original receipt", async () => {
    const transport = { request: vi.fn().mockRejectedValueOnce(apiError(409)).mockRejectedValueOnce(apiError(404)) };
    await expect(saveCharacterIdentity(request, transport)).rejects.toBeInstanceOf(CreativeToolNotSubmittedError);
  });

  it("does not accept today's newer version as the receipt of an older save", async () => {
    const newer = { ...persona, revision: 2, latestVersionId: id(17), versions: [{ ...persona.versions[0], id: id(17), number: 2 }, ...persona.versions] };
    const transport = { request: vi.fn().mockResolvedValue(newer) };
    await expect(saveCharacterIdentity(request, transport)).rejects.toBeInstanceOf(CharacterIdentityUnknownError);
    expect(transport.request.mock.calls.map(call => call[0])).toEqual(["POST", "GET"]);
  });

  it("recovers the exact cross-project binding without another reuse", async () => {
    const transport = { request: vi.fn().mockRejectedValueOnce(apiError(0)).mockResolvedValueOnce(fixed) };
    await expect(bindCharacterIdentity(persona.id, bindingRequest, transport)).resolves.toEqual(fixed);
    expect(transport.request.mock.calls).toEqual([["POST", `/character-identities/${persona.id}/bindings`, bindingRequest], ["GET", `/character-identities/bindings/${id(9)}`]]);
  });

  it("does not release a failed binding merely because the final receipt is absent", async () => {
    const transport = { request: vi.fn().mockRejectedValueOnce(apiError(409)).mockRejectedValueOnce(apiError(404)) };
    await expect(bindCharacterIdentity(persona.id, bindingRequest, transport)).rejects.toBeInstanceOf(CharacterIdentityUnknownError);
  });

  it("releases a rejected binding only with the server's exact pre-reuse proof", async () => {
    const details = { characterIdentity: { state: "not_submitted", requestId: id(9) } };
    const transport = { request: vi.fn().mockRejectedValueOnce(apiError(409, details)).mockRejectedValueOnce(apiError(404)) };
    await expect(bindCharacterIdentity(persona.id, bindingRequest, transport)).rejects.toBeInstanceOf(CreativeToolNotSubmittedError);
    const wrong = { request: vi.fn().mockRejectedValueOnce(apiError(409, { characterIdentity: { state: "not_submitted", requestId: id(99) } })).mockRejectedValueOnce(apiError(404)) };
    await expect(bindCharacterIdentity(persona.id, bindingRequest, wrong)).rejects.toBeInstanceOf(CharacterIdentityUnknownError);
  });

  it("rejects a swapped identity or target on ordinary reads", async () => {
    await expect(getCharacterIdentity(id(99), { request: vi.fn().mockResolvedValue(persona) })).rejects.toThrow();
    await expect(getCharacterIdentityBinding(id(99), fixed.branchId, fixed.targetEntityId, { request: vi.fn().mockResolvedValue(fixed) })).rejects.toThrow();
  });
});

describe("fixed identity uses original quoted image Runtime", () => {
  async function pending() { return createCharacterIdentityImagePending(await quoteCharacterIdentityImage(fixed, "本作品穿绿色围裙", caps), id(20)); }
  const runFor = (p: Awaited<ReturnType<typeof pending>>): RunRow => ({ id: p.runId, state: "running", modality: "image", planRevision: 1, goal: p.goal, size: p.size, scope: { projectId: p.projectId, branchId: p.branchId, objectIds: [p.targetObjectId] }, referenceAssetIds: p.referenceAssetIds, imageCapabilityId: p.imageCapabilityId, createdAt: date, updatedAt: date });

  it("quotes the actual single canonical image and preserves immutable version in the pending request", async () => {
    const p = await pending();
    expect(p).toMatchObject({ binding: fixed, operationId: fixed.id, imageCapabilityId: "image.multireference", referenceAssetIds: [fixed.referenceAssetId], goal: fixed.generationPrefix + "本作品穿绿色围裙" });
    expect(vi.mocked(quoteGeneration).mock.calls).toEqual([[[{ modality: "image", calls: 1, size: "1024x1024", model: "reference-model", referenceImages: 1 }]]]);
    expect(createImageRun).not.toHaveBeenCalled();
    for (const forged of [{ ...p, referenceAssetIds: [id(99)] }, { ...p, goal: "仅用描述" }, { ...p, binding: { ...fixed, versionId: id(99) } }, { ...p, projectId: id(99) }]) expect(() => parseCharacterIdentityImagePending(forged)).toThrow();
  });

  it("checks the complete Chinese goal against the exact Runtime UTF-8 byte limit before quoting or restoring pending", async () => {
    const availableBytes = 32000 - new TextEncoder().encode(fixed.generationPrefix).byteLength;
    const scene = "景".repeat(Math.floor(availableBytes / 3)) + "x".repeat(availableBytes % 3);
    const goal = fixed.generationPrefix + scene;
    expect(new TextEncoder().encode(goal).byteLength).toBe(32000);
    const p = createCharacterIdentityImagePending(await quoteCharacterIdentityImage(fixed, scene, caps), id(20));
    expect(p.goal).toBe(goal);
    vi.mocked(quoteGeneration).mockClear();
    const oversizedScene = scene + "x";
    expect(oversizedScene.length).toBeLessThan(12000);
    await expect(quoteCharacterIdentityImage(fixed, oversizedScene)).rejects.toThrow("32000 UTF-8字节");
    expect(quoteGeneration).not.toHaveBeenCalled();
    expect(getCapabilities).not.toHaveBeenCalled();
    expect(createImageRun).not.toHaveBeenCalled();
    expect(() => parseCharacterIdentityImagePending({ ...p, goal: p.goal + "x" })).toThrow("32000 UTF-8字节");
  });

  it("confirms original price then recovers a lost response by original Run GET only", async () => {
    const p = await pending();
    vi.mocked(createImageRun).mockRejectedValueOnce(apiError(0)); vi.mocked(getRun).mockResolvedValueOnce(runFor(p));
    await expect(confirmCharacterIdentityImage(p)).resolves.toMatchObject({ state: "submitted", run: { id: p.runId } });
    expect(createImageRun).toHaveBeenCalledTimes(1); expect(getRun).toHaveBeenCalledWith(p.runId);
    expect(vi.mocked(createImageRun).mock.calls[0][0]).toMatchObject({ id: p.runId, goal: p.goal, referenceAssetIds: [fixed.referenceAssetId], imageCapabilityId: "image.multireference" });
    await readCharacterIdentityImage(p).catch(() => undefined);
    expect(createImageRun).toHaveBeenCalledTimes(1);
  });

  it("price changes require another review and keep the exact fixed binding", async () => {
    const p = await pending();
    vi.mocked(quoteGeneration).mockResolvedValueOnce({ ...quote, credits: 30, lines: [{ ...quote.lines[0], credits: 30, perCall: 30 }] });
    await expect(confirmCharacterIdentityImage(p)).resolves.toMatchObject({ state: "quote_changed", quote: { binding: fixed, quote: { credits: 30 } } });
    expect(createImageRun).not.toHaveBeenCalled();
  });
});
