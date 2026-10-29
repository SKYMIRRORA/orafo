import { describe, expect, it } from "vitest";
import type { DramaFinding, DramaPlan } from "./drama-production";
import type { ProfessionalArtifactRead } from "./drama-professional";
import { dramaProfessionalReworkReady, dramaReworkFindingsForTask, dramaReworkFindingsNote } from "./drama-rework-findings";

const id = (n: number) => `92000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const sha = "a".repeat(64);

function finding(partial: Partial<DramaFinding> & Pick<DramaFinding, "id" | "finding">): DramaFinding {
  return {
    taskId: id(10),
    generation: 1,
    artifactId: id(11),
    resolved: false,
    targetTaskId: id(20),
    targetGeneration: 2,
    targetInputDigest: sha,
    ...partial,
  };
}

function planWithTasks(tasks: Array<{ id: string; recipe: string; generation?: number }>): DramaPlan {
  return {
    id: id(1),
    revision: 1,
    state: "active",
    spec: { goal: "test" },
    tasks: tasks.map((task, index) => ({
      id: task.id,
      revision: 1,
      generation: task.generation ?? 2,
      state: "delivered",
      runId: id(30 + index),
      spec: { roleId: task.recipe.replace("professional.", "") || "episode_writer", recipe: task.recipe, goal: "g", localId: `t${index}` },
    })),
    artifacts: [],
  } as unknown as DramaPlan;
}

function professionalRead(taskId: string, generation = 2): ProfessionalArtifactRead {
  return {
    artifact: { id: id(40), taskId, generation, runId: id(41), kind: "drama.role.result", contractPassed: true, disposition: "delivered", checks: [], refs: [], report: null, sourceRevision: 1, createdAt: "2026-10-29T00:00:00Z" },
    report: {
      schemaVersion: 1,
      taskType: "professional.episode_writer",
      inputDigest: sha,
      payload: {
        kind: "professional_episode_writing_plan",
        summary: "s",
        evidence: { sourceRefIds: [], readReceiptIds: [] },
        limitations: [],
        episodeObjective: "o",
        sceneBeats: [{ scene: "a", goal: "g", turn: "t" }],
        dialogueNotes: [{ speaker: "p", intent: "i", suggestedLine: "l" }],
      },
      unresolved: [],
    },
  } as ProfessionalArtifactRead;
}

describe("drama rework findings boundaries", () => {
  it("scopes professional findings to the opened writer artifact task and generation", () => {
    const writerTask = id(20);
    const otherTask = id(21);
    const plan = planWithTasks([
      { id: writerTask, recipe: "professional.episode_writer", generation: 2 },
      { id: otherTask, recipe: "professional.episode_writer", generation: 1 },
    ]);
    const findings = [
      finding({ id: id(1), finding: { ownerTaskType: "professional.episode_writer", code: "A" }, targetTaskId: writerTask, targetGeneration: 2 }),
      finding({ id: id(2), finding: { ownerTaskType: "professional.episode_writer", code: "B" }, targetTaskId: writerTask, targetGeneration: 1 }),
      finding({ id: id(3), finding: { ownerTaskType: "professional.episode_writer", code: "C" }, targetTaskId: otherTask, targetGeneration: 1 }),
      finding({ id: id(4), finding: { ownerTaskType: "episode.revise", code: "D" }, targetTaskId: id(22), targetGeneration: 1 }),
    ];
    const scoped = dramaReworkFindingsForTask(findings, plan, "professional.episode_writer", {
      professionalRead: professionalRead(writerTask, 2),
    });
    expect(scoped.map(row => row.id)).toEqual([id(1)]);
  });

  it("hides professional findings until a matching writer artifact is open", () => {
    const writerTask = id(20);
    const plan = planWithTasks([{ id: writerTask, recipe: "professional.episode_writer" }]);
    const findings = [finding({ id: id(1), finding: { ownerTaskType: "professional.episode_writer", code: "A" }, targetTaskId: writerTask })];
    expect(dramaReworkFindingsForTask(findings, plan, "professional.episode_writer")).toEqual([]);
    expect(dramaReworkFindingsForTask(findings, plan, "professional.episode_writer", { professionalRead: null })).toEqual([]);
  });

  it("excludes findings when writingPlanContext is set because server rejects the combination", () => {
    const plan = planWithTasks([{ id: id(20), recipe: "episode.revise" }]);
    const findings = [finding({ id: id(1), finding: { ownerTaskType: "episode.revise", code: "A" }, targetTaskId: id(20) })];
    expect(dramaReworkFindingsForTask(findings, plan, "episode.revise", {
      writingPlanContext: { schemaVersion: 1, artifactId: id(40), reviewArtifactId: id(41) },
    })).toEqual([]);
  });

  it("keeps ordinary episode.revise findings free of professional writer targets", () => {
    const plan = planWithTasks([
      { id: id(20), recipe: "episode.revise" },
      { id: id(21), recipe: "professional.episode_writer" },
    ]);
    const findings = [
      finding({ id: id(1), finding: { ownerTaskType: "episode.revise", code: "A" }, targetTaskId: id(20) }),
      finding({ id: id(2), finding: { ownerTaskType: "professional.episode_writer", code: "B" }, targetTaskId: id(21) }),
      finding({ id: id(3), finding: { code: "C" }, targetTaskId: id(21) }),
    ];
    expect(dramaReworkFindingsForTask(findings, plan, "episode.revise").map(row => row.id)).toEqual([id(1)]);
  });

  it("reports professional rework readiness only for unresolved actionable findings on the open artifact", () => {
    const writerTask = id(20);
    const plan = planWithTasks([{ id: writerTask, recipe: "professional.episode_writer", generation: 2 }]);
    const read = professionalRead(writerTask, 2);
    const open = [finding({ id: id(1), finding: { ownerTaskType: "professional.episode_writer", code: "A" }, targetTaskId: writerTask, targetGeneration: 2 })];
    const resolved = [finding({ id: id(1), finding: { ownerTaskType: "professional.episode_writer", code: "A" }, targetTaskId: writerTask, targetGeneration: 2, resolved: true })];
    expect(dramaProfessionalReworkReady(open, plan, read)).toBe(true);
    expect(dramaProfessionalReworkReady(resolved, plan, read)).toBe(false);
    expect(dramaProfessionalReworkReady(open, plan, null)).toBe(false);
  });

  it("uses task-type-aware rework notes that keep professional and ordinary wording distinct", () => {
    expect(dramaReworkFindingsNote("professional.episode_writer")).toContain("专业写作任务");
    expect(dramaReworkFindingsNote("professional.episode_writer")).not.toContain("编剧任务");
    expect(dramaReworkFindingsNote("episode.revise")).toContain("编剧任务");
    expect(dramaReworkFindingsNote("episode.revise")).toContain("已审方案上下文");
  });
});
