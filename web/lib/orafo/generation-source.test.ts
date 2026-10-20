import { describe, expect, it } from "vitest";
import { failureSource, readExecutionSummary, readTargetSnapshot, recordedTargetSnapshot, targetHasUpdated, type ExecutionSummary } from "./generation-source";

const target = { schemaVersion: 1, entityId: "card", revision: 3 } as const;
const execution: ExecutionSummary = { schemaVersion: 1, operationId: "run-step-0001", modality: "image", providerModel: "recorded-model", providerAdapter: "recorded-adapter-v1", dispatchState: "attempted" };

describe("generation target source", () => {
  it("recognizes an updated matching target without guessing from a future or missing revision", () => {
    expect(readTargetSnapshot({ ...target, currentRevision: 999, targetUpdated: true }, "card")).toEqual(target);
    expect(targetHasUpdated(target, "card", 4)).toBe(true);
    for (const revision of [undefined, 0, 2, 3, 3.5, Number.NaN]) expect(targetHasUpdated(target, "card", revision)).toBe(false);
    expect(targetHasUpdated(target, "foreign", 4)).toBe(false);
  });

  it.each([undefined, null, [], {}, { ...target, schemaVersion: 2 }, { ...target, schemaVersion: "1" }, { ...target, revision: 0 }, { ...target, revision: 1.5 }, { ...target, revision: Number.MAX_SAFE_INTEGER + 1 }, { ...target, entityId: " " }, Object.create(target)])("does not invent a target basis from invalid metadata: %j", (value) => {
    expect(readTargetSnapshot(value)).toBeUndefined();
  });

  it("rejects a foreign target and inherited outer metadata", () => {
    expect(readTargetSnapshot(target, "foreign")).toBeUndefined();
    expect(recordedTargetSnapshot({ targetSnapshot: target }, "card")).toEqual(target);
    expect(recordedTargetSnapshot(Object.create({ targetSnapshot: target }), "card")).toBeUndefined();
  });
});

describe("recorded failed execution", () => {
  it("projects only recorded fields and keeps delivery and success unknown", () => {
    const raw = { ...execution, endpoint: "private-endpoint", apiKey: "private-key", delivered: true, succeeded: true };
    expect(readExecutionSummary(raw, "image")).toEqual(execution);
    expect(readExecutionSummary(raw, "text")).toBeUndefined();
    const value = { modality: "image", scope: { objectIds: ["card"] }, targetSnapshot: target, result: { execution: raw, providerRequestId: "real-receipt" } };
    expect(failureSource(value)).toEqual({ targetSnapshot: target, execution, providerRequestId: "real-receipt" });
    expect(raw).toHaveProperty("endpoint", "private-endpoint");
  });

  it.each([undefined, null, [], {}, { ...execution, schemaVersion: 2 }, { ...execution, dispatchState: "delivered" }, { ...execution, modality: "video" }, { ...execution, providerModel: " " }, { ...execution, providerAdapter: 4 }, { ...execution, operationId: "\nprivate" }, Object.create(execution)])("does not turn malformed execution into an attempted call: %j", (value) => {
    expect(readExecutionSummary(value, "image")).toBeUndefined();
  });

  it("keeps old records unknown and verifies the unique target without discarding a real receipt", () => {
    expect(failureSource({ modality: "image", scope: {}, result: null })).toBeUndefined();
    expect(failureSource({ modality: "image", scope: { objectIds: ["foreign"] }, targetSnapshot: target, result: { execution: { ...execution, modality: "text" }, providerRequestId: " " } })).toBeUndefined();
    expect(failureSource({ modality: "image", scope: { objectIds: ["card", "other"] }, targetSnapshot: target, result: { providerRequestId: "real-receipt" } })).toEqual({ providerRequestId: "real-receipt" });
  });
});
