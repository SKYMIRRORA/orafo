import { describe, expect, it } from "vitest";
import type { Candidate } from "./mapping";
import { resumeWork } from "./resume-work";
import type { RunRow } from "./runtime";

const card = "card-1";

function run(id: string, state: string, patch: Partial<RunRow> = {}): RunRow {
  return {
    id,
    state,
    planRevision: 1,
    modality: "image",
    goal: "画面",
    scope: { projectId: "p", objectIds: [card] },
    result: null,
    createdAt: "2026-10-16T00:00:00.000Z",
    updatedAt: "2026-10-16T00:00:00.000Z",
    ...patch,
  };
}

function candidate(patch: Partial<Candidate> = {}): Candidate {
  return { takeId: "take-1", entityId: card, assetId: "asset-1", url: "/api/v1/assets/asset-1/file", createdAt: 1_700_000_000_000, selected: false, ...patch };
}

describe("resumeWork", () => {
  it("labels a queued or running image run as 生成中", () => {
    expect(resumeWork([
      { id: "queued", runs: [run("q", "queued")], candidates: [] },
      { id: "running", runs: [run("r", "running")], candidates: [] },
    ])).toEqual([
      { id: "queued", label: "生成中" },
      { id: "running", label: "生成中" },
    ]);
  });

  it("labels a failed image run as 失败", () => {
    expect(resumeWork([{ id: "failed", runs: [run("f", "failed")], candidates: [] }])).toEqual([{ id: "failed", label: "失败" }]);
  });

  it("labels an unseen unselected candidate as 待选 when nothing is active or failed", () => {
    expect(resumeWork([
      { id: "waiting", runs: [], candidates: [candidate()] },
      { id: "finished", runs: [run("s", "succeeded")], candidates: [candidate({ takeId: "take-2" })] },
    ])).toEqual([
      { id: "waiting", label: "待选" },
      { id: "finished", label: "待选" },
    ]);
  });

  it("omits a project with no unfinished image work", () => {
    expect(resumeWork([
      { id: "quiet", runs: [run("done", "succeeded")], candidates: [candidate({ selected: true })] },
      { id: "dismissed", runs: [run("f", "failed")], candidates: [], dismissed: ["f"] },
      { id: "seen", runs: [], candidates: [candidate()], seen: { [card]: candidate().createdAt } },
      { id: "text", runs: [run("t", "running", { modality: "text" })], candidates: [] },
      { id: "off", cards: ["on-canvas"], runs: [run("r", "running", { scope: { projectId: "p", objectIds: ["deleted"] } })], candidates: [candidate({ entityId: "deleted" })] },
    ])).toEqual([]);
  });

  it("lets an active run win over a failure on the same project", () => {
    expect(resumeWork([{ id: "both", runs: [run("r", "running"), run("f", "failed")], candidates: [candidate()] }])).toEqual([{ id: "both", label: "生成中" }]);
  });

  it("orders 生成中 before 失败 before 待选 and uses the canvas active and problem sets", () => {
    expect(resumeWork([
      { id: "wait", runs: [], candidates: [candidate()] },
      { id: "unknown", runs: [run("u", "waiting_external")], candidates: [] },
      { id: "pausing", runs: [run("p", "cancel_requested")], candidates: [] },
    ])).toEqual([
      { id: "pausing", label: "生成中" },
      { id: "unknown", label: "失败" },
      { id: "wait", label: "待选" },
    ]);
  });
});
