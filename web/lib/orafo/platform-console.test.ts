import { describe, expect, it } from "vitest";
import { activityNotices, admissionCopy, executionMetrics, matchesExecution, parseRelease, previewLines, projectAudit, projectParameterRun, releaseLines } from "./platform-console";

const secret = "私人剧本正文与台词 http://127.0.0.1 token=secret";

function sample() {
  return projectParameterRun({
    id: "11111111-1111-4111-8111-111111111111",
    state: "waiting_external",
    modality: "image",
    goal: secret,
    size: "1536x864",
    budget: { maxSteps: 1, maxImages: 1, maxAudio: 0, maxVideos: 0, maxOutputTokens: 500, maxDurationSeconds: 900 },
    scope: { projectId: "22222222-2222-4222-8222-222222222222", objectIds: ["33333333-3333-4333-8333-333333333333"] },
    targetSnapshot: { schemaVersion: 1, entityId: "33333333-3333-4333-8333-333333333333", revision: 2 },
    planRevision: 4,
    referenceAssetIds: ["44444444-4444-4444-8444-444444444444"],
    speech: { text: secret, voice: "studio-voice", language: "Chinese" },
    result: {
      text: secret,
      artifactRefs: ["take:55555555-5555-4555-8555-555555555555"],
      execution: { schemaVersion: 1, operationId: "run-step-0001", modality: "image", providerModel: "recorded-model", providerAdapter: "recorded-adapter-v1", dispatchState: "attempted", endpoint: "http://private", apiKey: "private-key" },
      providerRequestId: "actual-receipt",
    },
    reason: "PROVIDER_OUTCOME_UNKNOWN: http://private/retry",
    createdAt: "2026-10-16T07:00:00.000Z",
    updatedAt: "2026-10-16T07:10:00.000Z",
  }, "港口夜色");
}

describe("parameter execution preview", () => {
  it("keeps the frozen grade and drops creative text, addresses, and keys", () => {
    const run = sample();
    expect(run?.grade).toBe("图片 · 1536x864 · 1 张 · 1 张参考");
    expect(run?.outcome).toBe("unknown");
    expect(run?.nextAction).toContain("不重新发送");
    const admin = JSON.stringify(previewLines(run!, "admin"));
    const developer = JSON.stringify(previewLines(run!, "developer"));
    expect(admin).not.toContain(secret);
    expect(admin).not.toContain("private-key");
    expect(admin).not.toContain("http://private");
    expect(admin).not.toContain("recorded-model");
    expect(developer).toContain("recorded-model");
    expect(developer).toContain("actual-receipt");
    expect(developer).toContain("不在这里展开");
    expect(developer).not.toContain(secret);
    expect(developer).not.toContain("private-key");
  });

  it("does not offer a retry for an unknown result that was stored as failed", () => {
    const run = projectParameterRun({ id: "run", projectId: "project", state: "failed", modality: "text", reason: "PROVIDER_RECONCILE_REQUIRED" }, "项目");
    expect(run?.outcome).toBe("unknown");
    expect(run?.nextAction).not.toContain("重试");
  });

  it("keeps a confirmed failure distinct from an unknown result", () => {
    const run = projectParameterRun({ id: "run", projectId: "project", state: "failed", modality: "image", reason: "DEV_CAP_REACHED" }, "项目");
    expect(run?.outcome).toBe("failed");
    expect(run?.reasonLabel).toBe("已达到开发期图片上限");
    expect(run?.nextAction).toContain("不重新发送");
  });

  it("summarizes audit changes without invitation or session material", () => {
    const entry = projectAudit({ id: "audit", type: "invitation.create", createdAt: "2026-10-16T07:00:00.000Z", after: { role: "editor", token: secret, acceptUrl: "http://private/#token=secret" } });
    expect(JSON.stringify(entry)).not.toContain("secret");
    expect(entry?.change).toBe("角色 editor");
    expect(projectAudit({ id: "audit-2", type: "member.update", before: { role: "viewer" }, after: { role: "editor", password: secret } })?.change).toBe("角色 viewer → editor");
    expect(projectAudit({ id: "audit-3", type: "message.publish", createdAt: "2026-10-20T02:00:00.000Z", after: { kind: "discount", title: "本周九折", body: secret } })).toMatchObject({ label: "发出消息", change: "本周九折" });
  });

  it("counts unknown runs by the parameter grade and ignores other outcomes in the oldest age", () => {
    const unknown = sample()!;
    const done = projectParameterRun({ id: "done", projectId: "project", state: "succeeded", modality: "image", size: "1024x1024", updatedAt: "2026-10-16T01:00:00.000Z" }, "项目")!;
    const metrics = executionMetrics([unknown, done], Date.parse("2026-10-16T08:10:00.000Z"));
    expect(metrics.unknown).toBe(1);
    expect(metrics.succeeded).toBe(1);
    expect(metrics.oldestUnknown).toBe("1 小时");
    expect(metrics.byGrade[0]?.label).toBe(unknown.grade);
    expect(matchesExecution(unknown, { outcome: "unknown", modality: "image", query: "港口" })).toBe(true);
    expect(matchesExecution(unknown, { outcome: "failed", modality: "all", query: "" })).toBe(false);
    expect(matchesExecution(unknown, { outcome: "all", modality: "all", query: secret })).toBe(false);
  });

  it("puts unfinished work first and leaves the request text out of notices", () => {
    const open = projectParameterRun({ id: "open", projectId: "p1", state: "running", modality: "image", goal: secret, updatedAt: "2026-10-16T01:00:00.000Z" }, "夜港")!;
    const done = projectParameterRun({ id: "done", projectId: "p2", state: "succeeded", modality: "text", goal: secret, updatedAt: "2026-10-16T09:00:00.000Z" }, "大纲")!;
    const notices = activityNotices([done, open]);
    expect(notices.map((item) => item.id)).toEqual(["open", "done"]);
    expect(notices[0]).toMatchObject({ projectName: "夜港", headline: "图片 · 执行中", outcome: "open" });
    expect(JSON.stringify(notices)).not.toContain(secret);
    expect(JSON.stringify(notices)).not.toContain("token=");
  });

  
  it("marks unknown runs with 结果未知 and keeps a handling nextAction on the notice", () => {
    const unknown = projectParameterRun({
      id: "u1",
      projectId: "p9",
      state: "waiting_external",
      modality: "video",
      goal: secret,
      reason: "PROVIDER_OUTCOME_UNKNOWN: check",
      updatedAt: "2026-10-16T08:00:00.000Z",
    }, "未名片")!;
    expect(unknown.outcome).toBe("unknown");
    const notices = activityNotices([unknown]);
    expect(notices[0]).toMatchObject({
      outcome: "unknown",
      headline: "视频 · 结果未知",
      projectName: "未名片",
    });
    expect(notices[0].detail).toBeTruthy();
    expect(JSON.stringify(notices)).not.toContain(secret);
  });

  it("shows the api release beside the web build and keeps a missing migration head empty", () => {
    const web = { release: "0.4.0", commit: "0123456789ab", display: "0.4.0-dev+0123456789ab.dirty" };
    const record = parseRelease({
      release: "0.4.0",
      commit: "0123456789ab",
      dirty: true,
      migrationHead: "",
      migration: "unavailable",
      commandSchema: 1,
      apiPrefix: "/api/v1",
      priceCatalog: "api-cost-2026-10-19",
      display: "0.4.0-dev+0123456789ab.dirty",
    });
    expect(record?.migrationHead).toBe("");
    const lines = releaseLines(record, web);
    expect(lines.title).toContain(".dirty");
    expect(lines.detail).toContain("不能当作已交付");
    expect(lines.detail).toContain("迁移头这次没有读到");
    expect(lines.detail).toContain("api-cost-2026-10-19");
    expect(parseRelease({ ...record, migration: "unavailable", migrationHead: "090_community_popularity.sql" })).toBeNull();
    const other = parseRelease({ ...record, commit: "abcdefabcdef", display: "0.4.0-dev+abcdefabcdef" });
    expect(releaseLines(other, web).detail).toContain("网页与 API 的提交不一致");
  });

  it("states what readiness can and cannot claim", () => {
    expect(admissionCopy({ healthReady: "ready", apiReached: true, durableExecution: true }).title).toBe("可以接新的制作");
    expect(admissionCopy({ healthReady: "unread", apiReached: true, durableExecution: null }).detail).toContain("不能据此判断对象存储");
    expect(admissionCopy({ healthReady: "down", apiReached: true, durableExecution: false }).title).toContain("没有就绪");
  });
});
