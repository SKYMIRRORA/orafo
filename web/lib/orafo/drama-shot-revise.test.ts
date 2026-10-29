import { describe, expect, it } from "vitest";
import type { DramaPrepared, DramaPlan, DramaShotCandidate } from "./drama-production";
import {
  DRAMA_DIRECTOR_INPUT_READ,
  dramaShotReviseBindingMatches,
  dramaShotReviseCandidateSourceReady,
  dramaShotReviseCandidateSummary,
  dramaShotReviseFrozenCandidate,
  dramaShotReviseInputReadGuidance,
  dramaShotRevisePrepareNote,
  dramaShotReviseReportCitesCandidateRead,
  dramaShotReviseRequiresDirectorInputRead,
  dramaShotReviseResultCitesCandidateRead,
  dramaShotReviseResultEvidenceLists,
  dramaShotReviseResultEvidenceNote,
  dramaShotReviseAdoptEvidenceWarning,
} from "./drama-shot-revise";

const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;

function shot(overrides: Partial<DramaShotCandidate> = {}): DramaShotCandidate {
  return {
    planId: id(1),
    artifactId: id(2),
    taskId: id(3),
    generation: 2,
    runId: id(4),
    sourceEntityId: id(5),
    sourceDocumentId: id(6),
    expectedEntityRevision: 1,
    expectedDocumentRevision: 3,
    expectedDocumentDigest: "a".repeat(64),
    requirementChoices: [],
    payload: { kind: "shot_plan", shots: [{ shotId: "s1", executionBlockers: ["视频能力未确认"] }], openDecisions: ["等音乐"] },
    shots: [{ shotId: "s1", proposalId: id(7), title: "封口", description: "停顿", durationSeconds: 4 }],
    adoptable: true,
    blockers: ["视频能力未确认"],
    adoption: null,
    ...overrides,
  } as DramaShotCandidate;
}

function prepared(overrides: Partial<DramaPrepared["request"]> & { resources?: DramaPrepared["resources"] } = {}): DramaPrepared {
  const { resources, ...request } = overrides;
  return {
    commandId: id(10),
    roleId: "director",
    configurationId: "gw",
    inputDigest: "b".repeat(64),
    request: {
      taskType: "shot.revise",
      candidateArtifactId: id(2),
      budget: { maxSteps: 2, maxOutputTokens: 1000, maxDurationSeconds: 60 },
      limits: {},
      ...request,
    },
    resources: resources ?? [{ inputRefId: "candidate-source", kind: "production_artifact", id: id(2), revision: 1, digest: "c".repeat(64), data: {} }],
    frozen: { objectId: id(5), objectRevision: 1 },
  } as unknown as DramaPrepared;
}

describe("drama shot.revise candidate-source helpers", () => {
  it("summarizes the opened prior shot candidate for revise binding", () => {
    expect(dramaShotReviseCandidateSummary(shot())).toEqual({
      artifactId: id(2),
      generation: 2,
      shotCount: 1,
      blockerCount: 1,
      openDecisionCount: 1,
    });
  });

  it("requires the opened candidate to still be current on the plan", () => {
    const plan = { id: id(1), artifacts: [{ id: id(2), taskId: id(3), generation: 2, runId: id(4) }] } as unknown as DramaPlan;
    expect(dramaShotReviseCandidateSourceReady(plan, shot())).toBe(true);
    expect(dramaShotReviseCandidateSourceReady(plan, shot({ generation: 1 }))).toBe(false);
    expect(dramaShotReviseCandidateSourceReady(null, shot())).toBe(false);
  });

  it("reads frozen candidate-source from shot.revise prepare and requires director input.read", () => {
    const value = prepared();
    expect(dramaShotReviseFrozenCandidate(value)).toEqual({
      artifactId: id(2),
      digest: "c".repeat(64),
      kind: "production_artifact",
      resourcePresent: true,
    });
    expect(dramaShotReviseRequiresDirectorInputRead(value)).toBe(true);
    expect(dramaShotReviseBindingMatches(value, shot())).toBe(true);
    expect(dramaShotReviseBindingMatches(value, shot({ artifactId: id(99) }))).toBe(false);
    expect(dramaShotReviseFrozenCandidate(prepared({ taskType: "shot.plan" } as never))).toBeNull();
    expect(dramaShotReviseBindingMatches(prepared({ resources: [] }), shot())).toBe(false);
  });

  it("guides that prepare binding is not input.read evidence", () => {
    expect(dramaShotRevisePrepareNote(false)).toContain("不能准备");
    expect(dramaShotRevisePrepareNote(true)).toContain(DRAMA_DIRECTOR_INPUT_READ);
    expect(dramaShotReviseInputReadGuidance()).toContain("candidate-source");
    expect(dramaShotReviseInputReadGuidance()).toContain("不是证据");
  });

  it("soft-checks completed reports that cite candidate-source read receipts", () => {
    expect(dramaShotReviseReportCitesCandidateRead({
      payload: { evidence: { sourceRefIds: ["candidate-source"], readReceiptIds: ["read-1"] } },
    })).toBe(true);
    expect(dramaShotReviseReportCitesCandidateRead({
      payload: { evidence: { sourceRefIds: ["script-source"], readReceiptIds: ["read-1"] } },
    })).toBe(false);
    expect(dramaShotReviseReportCitesCandidateRead({ payload: { kind: "shot_plan" } })).toBe(false);
  });

  it("soft-checks completed revise results for candidate-source read receipts", () => {
    const report = {
      payload: { evidence: { sourceRefIds: ["candidate-source"], readReceiptIds: ["read-1"] } },
    };
    expect(dramaShotReviseResultCitesCandidateRead(report)).toBe(true);
    expect(dramaShotReviseResultCitesCandidateRead({ payload: { kind: "shot_plan" } }, {
      evidence: { sourceRefIds: ["candidate-source"], readReceiptIds: ["read-2"] },
    })).toBe(true);
    expect(dramaShotReviseResultCitesCandidateRead({ payload: { kind: "shot_plan" } })).toBe(false);
    expect(dramaShotReviseResultEvidenceLists(report)).toEqual({
      sourceRefIds: ["candidate-source"],
      readReceiptIds: ["read-1"],
    });
    expect(dramaShotReviseResultEvidenceNote(true)).toContain(DRAMA_DIRECTOR_INPUT_READ);
    expect(dramaShotReviseResultEvidenceNote(false)).toContain("不是已读");
    expect(dramaShotReviseResultEvidenceNote(false)).toContain("不扩媒体");
  });

  it("reminds at adopt time when soft-check failed without blocking", () => {
    expect(dramaShotReviseAdoptEvidenceWarning(true)).toBeNull();
    const warn = dramaShotReviseAdoptEvidenceWarning(false);
    expect(warn).toContain("采用前提示");
    expect(warn).toContain("candidate-source");
    expect(warn).toContain("不是服务端门禁");
    expect(warn).toContain(DRAMA_DIRECTOR_INPUT_READ);
    expect(warn).toContain("不扩媒体");
  });
});