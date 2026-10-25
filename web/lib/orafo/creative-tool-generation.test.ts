import { describe, expect, it, vi } from "vitest";
import { CreativeToolNotSubmittedError, createCreativeToolRequest, type CreativeToolReceipt } from "./creative-tools";
import { CreativeToolImageUnknownError, confirmCreativeToolImage, createCreativeToolImagePending, quoteCreativeToolImage, readCreativeToolImage } from "./creative-tool-generation";
import type { GenerationQuote } from "./generation-quote";
import type { RunRow } from "./runtime";
import { OrafoApiError } from "./http";

const id = (n: number) => `11111111-1111-4111-8111-${String(n).padStart(12, "0")}`;
const quote: GenerationQuote = { version: "api-cost-2026-10-19", credits: 25, estimate: false, lines: [{ sku: "image.standard", model: "image-01", calls: 1, perCall: 25, credits: 25 }] };
const capabilities = [{ id: "image.generate", available: true, model: "image-01" }, { id: "image.multireference", available: true, model: "qwen-image" }];
const receipt = (profile: "chibi-maker" | "image-to-anime" = "chibi-maker"): CreativeToolReceipt => {
  const request = createCreativeToolRequest(profile === "chibi-maker" ? { profile, subject: "邮递员小刺猬" } : { profile, sourceProjectId: id(1), sourceBranchId: id(2), sourceEntityId: id(3), referenceAssetId: id(4) }, id(20));
  return { schemaVersion: 1, operationId: id(20), profile, projectId: id(1), branchId: id(2), targetEntityId: id(5), state: "prepared", steps: [], generationPrompt: "制作可审阅的原创人物候选", request, ...(profile === "image-to-anime" ? { referenceAssetId: id(4) } : {}) };
};

async function pending(profile: "chibi-maker" | "image-to-anime" = "chibi-maker") {
  const model = profile === "chibi-maker" ? "image-01" : "qwen-image";
  const current = { ...quote, lines: [{ ...quote.lines[0], model }] };
  return createCreativeToolImagePending(await quoteCreativeToolImage(receipt(profile), capabilities, { quote: vi.fn().mockResolvedValue(current) }), id(30));
}
const runFor = (input: Awaited<ReturnType<typeof pending>>): RunRow => ({ id: input.runId, state: "running", modality: "image", planRevision: 1, goal: input.goal, size: input.size, scope: { projectId: input.projectId, branchId: input.branchId, objectIds: [input.targetObjectId] }, referenceAssetIds: input.referenceAssetIds, imageCapabilityId: input.imageCapabilityId, createdAt: "2026-10-21T00:00:00Z", updatedAt: "2026-10-21T00:00:00Z" });

describe("creative tool explicitly confirmed image production", () => {
  it("quotes a single original target through the configured ordinary image model", async () => {
    const request = vi.fn().mockResolvedValue(quote);
    const result = await quoteCreativeToolImage(receipt(), capabilities, { quote: request });
    expect(request.mock.calls).toEqual([[[{ modality: "image", calls: 1, size: "1024x1024", model: "image-01" }]]]);
    expect(result).toMatchObject({ projectId: id(1), branchId: id(2), targetObjectId: id(5), imageCapabilityId: "image.generate", referenceAssetIds: [] });
  });

  it("quotes actual anime reference input and never substitutes an unrelated image-edit route", async () => {
    const request = vi.fn().mockResolvedValue({ ...quote, lines: [{ ...quote.lines[0], model: "qwen-image" }] });
    const result = await quoteCreativeToolImage(receipt("image-to-anime"), capabilities, { quote: request });
    expect(request.mock.calls).toEqual([[[{ modality: "image", calls: 1, size: "1024x1024", model: "qwen-image", referenceImages: 1 }]]]);
    expect(result).toMatchObject({ imageCapabilityId: "image.multireference", referenceAssetIds: [id(4)] });
  });

  it("does not quote another unfinished profile or a missing reference model", async () => {
    const request = vi.fn();
    await expect(quoteCreativeToolImage({ ...receipt(), profile: "ai-animation" }, capabilities, { quote: request })).rejects.toThrow();
    await expect(quoteCreativeToolImage(receipt("image-to-anime"), [{ id: "image.edit", available: true, model: "edit" }], { quote: request })).rejects.toThrow();
    expect(request).not.toHaveBeenCalled();
  });

  it("rechecks model and full price details before dispatching one original Run", async () => {
    const original = await pending();
    const create = vi.fn().mockResolvedValue(runFor(original));
    const deps = { quote: vi.fn().mockResolvedValue(quote), capabilities: vi.fn().mockResolvedValue(capabilities), create, read: vi.fn() };
    await expect(confirmCreativeToolImage(original, deps)).resolves.toMatchObject({ state: "submitted", run: { id: id(30) } });
    expect(create.mock.calls).toEqual([[{ id: id(30), projectId: id(1), branchId: id(2), targetObjectId: id(5), goal: original.goal, size: "1024x1024", referenceAssetIds: [], imageCapabilityId: "image.generate" }]]);
    expect(deps.read).not.toHaveBeenCalled();
  });

  it.each(["credits", "sku", "model"] as const)("requires another explicit confirmation when %s changes", async field => {
    const original = await pending();
    const model = field === "model" ? "new-model" : "image-01";
    const changed = { ...quote, credits: field === "credits" ? 30 : 25, lines: [{ ...quote.lines[0], model, sku: field === "sku" ? "new-sku" : quote.lines[0].sku, perCall: field === "credits" ? 30 : 25, credits: field === "credits" ? 30 : 25 }] };
    const deps = { quote: vi.fn().mockResolvedValue(changed), capabilities: vi.fn().mockResolvedValue([{ id: "image.generate", available: true, model }]), create: vi.fn(), read: vi.fn() };
    await expect(confirmCreativeToolImage(original, deps)).resolves.toMatchObject({ state: "quote_changed", quote: { model, quote: changed } });
    expect(deps.create).not.toHaveBeenCalled();
    expect(deps.read).not.toHaveBeenCalled();
  });

  it.each([
    { ...quote, estimate: true },
    { ...quote, lines: [{ ...quote.lines[0], calls: 2 }] },
    { ...quote, lines: [{ ...quote.lines[0], model: "unquoted-model" }] },
    { ...quote, credits: 1 },
  ])("rejects a quote that cannot represent the actual one-image request", async invalid => {
    const original = await pending();
    const deps = { quote: vi.fn().mockResolvedValue(invalid), capabilities: vi.fn().mockResolvedValue(capabilities), create: vi.fn(), read: vi.fn() };
    await expect(confirmCreativeToolImage(original, deps)).rejects.toThrow();
    expect(deps.create).not.toHaveBeenCalled();
  });

  it("recovers a lost admission response using only GET of the same Run", async () => {
    const original = await pending();
    const deps = { quote: vi.fn().mockResolvedValue(quote), capabilities: vi.fn().mockResolvedValue(capabilities), create: vi.fn().mockRejectedValue(new OrafoApiError(0, { code: "network", message: "lost" })), read: vi.fn().mockResolvedValue(runFor(original)) };
    await expect(confirmCreativeToolImage(original, deps)).resolves.toMatchObject({ state: "submitted", run: { id: id(30) } });
    expect(deps.create).toHaveBeenCalledTimes(1);
    expect(deps.read.mock.calls).toEqual([[id(30)]]);
  });

  it("does not re-dispatch or change identity when the original Run is not yet visible", async () => {
    const original = await pending();
    const deps = { quote: vi.fn().mockResolvedValue(quote), capabilities: vi.fn().mockResolvedValue(capabilities), create: vi.fn().mockRejectedValue(new OrafoApiError(503, { code: "upstream", message: "lost" })), read: vi.fn().mockRejectedValue(new OrafoApiError(404, { code: "not_found", message: "not yet" })) };
    await expect(confirmCreativeToolImage(original, deps)).rejects.toMatchObject({ name: "CreativeToolImageUnknownError", runId: id(30) });
    expect(deps.create).toHaveBeenCalledTimes(1);
    expect(deps.read).toHaveBeenCalledTimes(1);
  });

  it("surfaces a definite refusal without automatically trying another request", async () => {
    const original = await pending();
    const error = new OrafoApiError(402, { code: "insufficient_credits", message: "need credits" });
    const deps = { quote: vi.fn().mockResolvedValue(quote), capabilities: vi.fn().mockResolvedValue(capabilities), create: vi.fn().mockRejectedValue(error), read: vi.fn().mockRejectedValue(new OrafoApiError(404, { code: "not_found", message: "not created" })) };
    await expect(confirmCreativeToolImage(original, deps)).rejects.toMatchObject({ name: "CreativeToolNotSubmittedError", operationId: original.runId, stage: "image-admission", cause: error });
    expect(deps.create).toHaveBeenCalledTimes(1);
    expect(deps.read.mock.calls).toEqual([[original.runId]]);
  });

  it("identifies failed quote preflight as safe to correct without stranding a never-submitted Run", async () => {
    const original = await pending();
    const deps = { quote: vi.fn().mockRejectedValue(new OrafoApiError(503, { code: "unavailable", message: "quote unavailable" })), capabilities: vi.fn().mockResolvedValue(capabilities), create: vi.fn(), read: vi.fn() };
    await expect(confirmCreativeToolImage(original, deps)).rejects.toMatchObject({ name: "CreativeToolNotSubmittedError", operationId: original.runId, stage: "image-preflight" });
    expect(deps.create).not.toHaveBeenCalled();
    expect(deps.read).not.toHaveBeenCalled();
  });

  it("never classifies an admission as absent merely because permission prevents reading its Run", async () => {
    const original = await pending();
    const deps = { quote: vi.fn().mockResolvedValue(quote), capabilities: vi.fn().mockResolvedValue(capabilities), create: vi.fn().mockRejectedValue(new OrafoApiError(403, { code: "forbidden", message: "denied" })), read: vi.fn().mockRejectedValue(new OrafoApiError(403, { code: "forbidden", message: "denied" })) };
    try { await confirmCreativeToolImage(original, deps); throw new Error("expected refusal"); }
    catch (error) { expect(error).toBeInstanceOf(CreativeToolImageUnknownError); expect(error).not.toBeInstanceOf(CreativeToolNotSubmittedError); }
  });

  it("recovers an already recorded Run even when a repeated admission was refused", async () => {
    const original = await pending();
    const deps = { quote: vi.fn().mockResolvedValue(quote), capabilities: vi.fn().mockResolvedValue(capabilities), create: vi.fn().mockRejectedValue(new OrafoApiError(409, { code: "conflict", message: "recorded" })), read: vi.fn().mockResolvedValue(runFor(original)) };
    await expect(confirmCreativeToolImage(original, deps)).resolves.toMatchObject({ state: "submitted", run: { id: original.runId } });
    expect(deps.create).toHaveBeenCalledTimes(1);
  });

  it.each(["goal", "size", "imageCapabilityId", "referenceAssetIds", "scope"])("refuses an original Run whose %s differs", async field => {
    const original = await pending();
    const run = runFor(original);
    const changed = { ...run, [field]: field === "referenceAssetIds" ? [id(99)] : field === "scope" ? { ...run.scope, branchId: id(99) } : "changed" };
    await expect(readCreativeToolImage(original, { read: vi.fn().mockResolvedValue(changed) })).rejects.toBeInstanceOf(CreativeToolImageUnknownError);
  });

  it("reads the saved Run without quoting, creating, adopting, or confirming", async () => {
    const original = await pending();
    const read = vi.fn().mockResolvedValue(runFor(original));
    await readCreativeToolImage(original, { read });
    expect(read.mock.calls).toEqual([[id(30)]]);
  });
});
