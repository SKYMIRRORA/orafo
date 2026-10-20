import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { FailureSourceDetails, ProgressPill } from "@/components/canvas/canvas-progress";
import { FilmProductionRunStatus } from "@/components/canvas/film-run-status";
import { candidateMarks } from "@/components/canvas/candidate-preview";
import { failureSource } from "./generation-source";

describe("read-only failure and target display", () => {
  it("presents an interrupted dispatch as an unresolved original, without claiming failure or inviting a retry", () => {
    let actions = 0;
    const html = renderToStaticMarkup(createElement(FilmProductionRunStatus, {
      state: "failed", interrupted: true, adopted: false, busy: false,
      reason: "Worker or provider response was interrupted; explicit resume reconciles the existing operation https://private-provider.invalid",
      onProgress: () => { actions++; },
    }));
    for (const value of ["执行中断", "结果待核对", 'data-state="unknown"', "可能已经计费", "查看原运行"]) expect(html).toContain(value);
    for (const value of ["制作失败", "可以重试", "查看失败与重试", "private-provider", "Worker or provider", "已采用版本保留"]) expect(html).not.toContain(value);
    expect(actions).toBe(0);
  });

  it("preserves confirmed failure presentation and the adopted version notice", () => {
    const html = renderToStaticMarkup(createElement(FilmProductionRunStatus, { state: "failed", interrupted: false, adopted: true, busy: true, reason: "OUTPUT_INVALID: private-address", onProgress: () => undefined }));
    expect(html).toContain("本次制作失败 · 已采用版本保留");
    expect(html).toContain("模型返回的图片不可用，可以重试");
    expect(html).toContain("查看失败与重试");
    expect(html).toContain('disabled=""');
    expect(html).not.toContain("private-address");
  });

  it("does not label the mixed problem count as confirmed failures", () => {
    const html = renderToStaticMarkup(createElement(ProgressPill, { summary: { running: 0, failed: 1, waiting: 0, items: [{ cardId: "s6", kind: "failed", runIds: ["original-s6"], count: 1, continuesOriginal: true }] }, onOpen: () => undefined }));
    expect(html).toContain("1 个待处理");
    expect(html).not.toContain("个失败");
  });

  it("displays the recorded attempt without claiming delivery, payment or success", () => {
    const source = failureSource({ modality: "image", scope: { objectIds: ["card"] }, targetSnapshot: { schemaVersion: 1, entityId: "card", revision: 2 }, result: { execution: { schemaVersion: 1, operationId: "run-step-0001", modality: "image", providerModel: "original-model", providerAdapter: "original-adapter-v1", dispatchState: "attempted", endpoint: "private-endpoint", apiKey: "private-key" }, providerRequestId: "actual-receipt" } });
    const html = renderToStaticMarkup(createElement(FailureSourceDetails, { failures: [{ runId: "run", message: "生成没有完成", source }] }));
    for (const value of ["尝试发送", "original-model", "original-adapter-v1", "actual-receipt", "card · 第 2 版"]) expect(html).toContain(value);
    for (const value of ["已送达", "已计费", "已成功", "private-endpoint", "private-key", "<button"]) expect(html).not.toContain(value);
  });

  it("keeps a legacy failure's model, dispatch and target explicitly unrecorded", () => {
    const html = renderToStaticMarkup(createElement(FailureSourceDetails, { failures: [{ runId: "legacy-run", message: "原失败" }] }));
    expect(html).toContain("未记录");
    expect(html).not.toContain("<dd>尝试发送</dd>");
    expect(html).not.toContain("<button");
  });

  it("keeps target updates separate from evidence that the description changed", () => {
    expect(candidateMarks({ old: false, cancelled: false, upload: false, targetUpdated: true })).toEqual(["目标已更新"]);
    expect(candidateMarks({ old: true, cancelled: false, upload: false, targetUpdated: true })).toEqual(["基于旧版本", "目标已更新"]);
    expect(candidateMarks({ old: false, cancelled: false, upload: false })).toEqual([]);
  });
});
