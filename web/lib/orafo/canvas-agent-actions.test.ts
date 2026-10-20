import { describe, expect, it } from "vitest";
import { canvasAgentActionsFromRun, canvasMediaObservationsFromRun } from "./canvas-agent-actions";

const id = (value: number) => `11111111-1111-4111-8111-${String(value).padStart(12, "0")}`;
const scope = { projectId: id(1), branchId: id(2), objectIds: [id(3)] };
const parentRunId = id(4), childRunId = id(5);
const node = {
  schemaVersion: 1, id: id(6), kind: "object_text", parentRunId, toolCallId: "call-node",
  projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.objectIds[0], targetRevision: 2,
  state: "awaiting_review", requiresConfirmation: true, written: false, generationStarted: false, referencesConsumed: false,
  title: "雨夜来信", prompt: "保留林岚与来信，灯光从窗边落在信封上。",
};
const picture = {
  schemaVersion: 1, id: id(7), kind: "image_generation", parentRunId, toolCallId: "call-image",
  projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.objectIds[0], targetRevision: 2, briefRevision: 3,
  state: "awaiting_confirmation", requiresConfirmation: true, written: false, generationStarted: false, referencesConsumed: false,
  prompt: "雨夜的修复室，林岚查看信封，窗外有微弱灯光。", model: "qwen-image-3.0-pro", size: "1536x864",
  quote: { version: "api-cost-2026-10-19", credits: 25, estimate: false, lines: [{ sku: "image.qwen-pro", model: "qwen-image-3.0-pro", calls: 1, perCall: 25, credits: 25 }] },
  quoteToken: "a".repeat(64), childRunId, modelConfigurationId: "b".repeat(64),
  request: {
    id: childRunId, sessionId: childRunId, projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.objectIds[0],
    goal: "雨夜的修复室，林岚查看信封，窗外有微弱灯光。", modality: "image", mode: "delegate",
    budget: { maxSteps: 1, maxImages: 1, maxAudio: 0, maxVideos: 0, maxOutputTokens: 4000, maxDurationSeconds: 900 },
    size: "1536x864", imageProvider: "qwen-image-3.0-pro",
  },
};
const run = (patch: Record<string, unknown> = {}) => ({ id: parentRunId, modality: "text", canvasAgent: { schemaVersion: 2, mode: "general" }, scope, ...patch });
const image = {
  schemaVersion: 1, kind: "image_pixels", assetId: id(8), sha256: "c".repeat(64), mimeType: "image/png", width: 1536, height: 864, durationMs: 0,
  inputStatus: "prepared", detail: "low", coverage: "仅此图片，低细节输入。", limitations: ["未观察其他候选。"],
};
const metadata = { ...image, kind: "saved_metadata", inputStatus: "metadata_only", detail: "none", mimeType: "video/mp4", durationMs: 5000, coverage: "仅已保存的文件元信息。", limitations: ["没有抽取视频帧或转写声音。"] };

describe("canvas action proposal receipts", () => {
  it("keeps the exact server-frozen text and single-image request without dispatching or applying", () => {
    const actions = [node, picture];
    expect(canvasAgentActionsFromRun(run({ canvasActions: actions }))).toEqual(actions);
    expect(picture.request.id).toBe(childRunId);
    expect(picture.generationStarted).toBe(false);
  });

  it("accepts the explicit base image route without inventing a provider or references", () => {
    const action = structuredClone(picture);
    const request = { ...action.request, imageCapabilityId: "image.generate" } as Record<string, unknown>;
    delete request.imageProvider;
    const base = { ...action, model: "image-01", request, quote: { ...action.quote, lines: [{ ...action.quote.lines[0], model: "image-01" }] } };
    expect(canvasAgentActionsFromRun(run({ canvasActions: [base] }))).toEqual([base]);
  });

  it("leaves absent and legacy action receipts unavailable", () => {
    expect(canvasAgentActionsFromRun(undefined)).toEqual([]);
    expect(canvasAgentActionsFromRun(run())).toEqual([]);
    expect(canvasAgentActionsFromRun(run({ canvasAgent: { schemaVersion: 1 }, canvasActions: [node] }))).toEqual([]);
  });

  it.each([
    { ...node, parentRunId: id(20) },
    { ...node, projectId: id(20) },
    { ...node, branchId: id(20) },
    { ...node, targetObjectId: id(20) },
    { ...node, written: true },
    { ...picture, generationStarted: true },
    { ...picture, referencesConsumed: true },
    { ...picture, requiresConfirmation: false },
  ])("holds foreign or already-executing receipts", action => {
    expect(canvasAgentActionsFromRun(run({ canvasActions: [action] }))).toEqual([]);
  });

  it.each([
    { ...picture, request: { ...picture.request, id: id(20) } },
    { ...picture, request: { ...picture.request, sessionId: id(20) } },
    { ...picture, request: { ...picture.request, targetObjectId: id(20) } },
    { ...picture, request: { ...picture.request, goal: "改成别的描述" } },
    { ...picture, request: { ...picture.request, referenceAssetIds: [id(20)] } },
    { ...picture, request: { ...picture.request, imageProvider: "image-01-live" } },
    { ...picture, request: { ...picture.request, budget: { ...picture.request.budget, maxImages: 2 } } },
    { ...picture, quote: { ...picture.quote, credits: 50 } },
    { ...picture, quote: { ...picture.quote, estimate: true } },
    { ...picture, modelConfigurationId: "" },
    { ...picture, quoteToken: "" },
  ])("rejects a changed frozen request, hidden references or inconsistent quote", action => {
    expect(canvasAgentActionsFromRun(run({ canvasActions: [action] }))).toEqual([]);
  });

  it("holds the whole action list if duplicate identity or a malformed item makes it ambiguous", () => {
    expect(canvasAgentActionsFromRun(run({ canvasActions: [node, node] }))).toEqual([]);
    expect(canvasAgentActionsFromRun(run({ canvasActions: [node, { ...picture, unknown: "not allowed" }] }))).toEqual([]);
  });
});

describe("actual canvas media observations", () => {
  it("preserves prepared and sent-to-model states without inferring scene understanding", () => {
    expect(canvasMediaObservationsFromRun(run({ canvasMediaObservations: [image, metadata] }))).toEqual([image, metadata]);
    const sent = { ...image, inputStatus: "sent_to_model" };
    expect(canvasMediaObservationsFromRun(run({ canvasMediaObservations: [sent] }))).toEqual([sent]);
  });

  it("does not manufacture observations for missing or legacy data", () => {
    expect(canvasMediaObservationsFromRun(undefined)).toEqual([]);
    expect(canvasMediaObservationsFromRun(run())).toEqual([]);
    expect(canvasMediaObservationsFromRun(run({ canvasAgent: { schemaVersion: 1 }, canvasMediaObservations: [image] }))).toEqual([]);
  });

  it.each([
    { ...image, inputStatus: "metadata_only" },
    { ...image, detail: "none" },
    { ...image, width: 0 },
    { ...metadata, inputStatus: "sent_to_model" },
    { ...metadata, summary: "冒充模型看到了画面" },
    { ...image, sha256: "not-a-content-hash" },
  ])("holds contradictory coverage or unsupported summary claims", observation => {
    expect(canvasMediaObservationsFromRun(run({ canvasMediaObservations: [observation] }))).toEqual([]);
  });

  it("enforces the actual per-run image and metadata coverage bounds", () => {
    const permitted = [...Array(3).fill(image), ...Array(8).fill(metadata)];
    expect(canvasMediaObservationsFromRun(run({ canvasMediaObservations: permitted }))).toEqual(permitted);
    expect(canvasMediaObservationsFromRun(run({ canvasMediaObservations: Array(4).fill(image) }))).toEqual([]);
    expect(canvasMediaObservationsFromRun(run({ canvasMediaObservations: Array(9).fill(metadata) }))).toEqual([]);
  });
});
