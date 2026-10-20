import { afterEach, describe, expect, it, vi } from "vitest";
import { ids, snapshotFixture } from "./fixtures";
import { snapshotToProject } from "./mapping";
import { api, OrafoApiError } from "./http";
import { createImageRun, type Capability, type RunRow } from "./runtime";
import { defaultFilmImageCapability, filmImageChannel } from "./film-image-capability";
import { filmBatchFingerprint } from "./film-production";

const caps: Capability[] = [{ id: "image.generate", available: true, model: "image-01" }, { id: "image.multireference", available: true, model: "doubao-seedream-5-0-pro-260628" }];
const input = { id: ids.run, projectId: ids.project, branchId: ids.branch, targetObjectId: ids.char1, goal: "当前人物正面全身", size: "864x1152", referenceAssetIds: [] as string[], imageCapabilityId: "image.multireference" as const };
const original = (patch: Partial<RunRow> = {}): RunRow => ({ id: ids.run, state: "queued", planRevision: 0, modality: "image", goal: input.goal, size: input.size, imageCapabilityId: input.imageCapabilityId, scope: { projectId: ids.project, branchId: ids.branch, objectIds: [ids.char1] }, createdAt: "2026-10-18T10:00:00Z", updatedAt: "2026-10-18T10:00:00Z", ...patch });

describe("explicit film image model admission", () => {
  afterEach(() => vi.restoreAllMocks());
  it("prefers the reference-capable model only for new typed films and binds model identity into confirmation", () => {
    const project = snapshotToProject(snapshotFixture()).project;
    expect(defaultFilmImageCapability(project, caps)).toBeUndefined();
    project.characters[0].filmContinuity = { schemaVersion: 1, kind: "character" } as NonNullable<typeof project.characters[number]["filmContinuity"]>;
    expect(defaultFilmImageCapability(project, caps)).toBe("image.multireference");
    expect(defaultFilmImageCapability(project, caps.filter(cap => cap.id === "image.generate"))).toBe("image.generate");
    expect(defaultFilmImageCapability(project, [])).toBeUndefined();
    const seedream = filmImageChannel(caps, "image.multireference", [0, 3]);
    expect(seedream.model).toContain("doubao-seedream-5-0-pro-260628");
    const before = filmBatchFingerprint(project, ids.branch, "reference", [], seedream);
    expect(filmBatchFingerprint(project, ids.branch, "reference", [], filmImageChannel(caps, "image.generate", [0]))).not.toBe(before);
    expect(filmBatchFingerprint(project, ids.branch, "reference", [], { ...seedream, model: "changed-model" })).not.toBe(before);
  });
  it("refuses plain routing for actual references and never silently chooses another available model", () => {
    expect(() => filmImageChannel(caps, "image.generate", [3])).toThrow(/参考/);
    expect(() => filmImageChannel(caps.map(cap => ({ ...cap, available: cap.id !== "image.multireference" })), "image.multireference", [0])).toThrow(/就绪/);
    expect(() => filmImageChannel(caps, "image.multireference", [4])).toThrow();
  });
  it("sends the explicit zero-reference route and one-image budget without manufacturing reference ids", async () => {
    const request = vi.spyOn(api, "request").mockResolvedValue(original());
    await createImageRun(input);
    expect(request).toHaveBeenCalledOnce();
    expect(request.mock.calls[0][2]).toMatchObject({ imageCapabilityId: "image.multireference", budget: { maxSteps: 1, maxImages: 1 } });
    expect(request.mock.calls[0][2]).not.toHaveProperty("referenceAssetIds");
    await expect(createImageRun({ ...input, imageCapabilityId: "image.generate", referenceAssetIds: [ids.assetRef] })).rejects.toThrow();
    expect(request).toHaveBeenCalledOnce();
  });
  it.each([0, 502, 503, 504])("after uncertain HTTP %s only reads the exact original Run", async status => {
    const failure = new OrafoApiError(status, { code: "network", message: "unknown" });
    const request = vi.spyOn(api, "request").mockRejectedValueOnce(failure).mockResolvedValueOnce(original());
    await expect(createImageRun(input)).resolves.toEqual(original());
    expect(request.mock.calls.map(([method, path]) => [method, path])).toEqual([["POST", "/runtime/runs"], ["GET", `/runtime/runs/${ids.run}`]]);
  });
  it("retains unknown when the original is not visible or has a different route, and never POSTs it twice", async () => {
    const failure = new OrafoApiError(0, { code: "network", message: "unknown" });
    const request = vi.spyOn(api, "request").mockRejectedValueOnce(failure).mockRejectedValueOnce(new OrafoApiError(404, { code: "not_found", message: "not visible" }));
    await expect(createImageRun(input)).rejects.toBe(failure);
    request.mockRejectedValueOnce(failure).mockResolvedValueOnce(original({ imageCapabilityId: "image.generate" }));
    await expect(createImageRun(input)).rejects.toBe(failure);
    expect(request.mock.calls.filter(([method]) => method === "POST")).toHaveLength(2);
    expect(request.mock.calls.filter(([method]) => method === "GET")).toHaveLength(2);
  });
});
