import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { DramaCandidatePreview, DramaExecutionSummary, DramaReviewResult, DramaReworkPanel, DramaShotCandidatePreview, DramaShotReviseAdoptEvidenceNote, dramaAdoptionConfirmed, dramaDefaultInstructions, dramaInstructionForTask, type DramaConfirmedAdoption } from "@/components/canvas/drama-rework-panel";
import { createProject } from "@/lib/studio";
import { api } from "./http";
import { dramaBudget, dramaLimits, type DramaCandidateRead, type DramaPrepared, type DramaReview, type DramaShotCandidate } from "./drama-production";
import type { Session } from "./types";

const id = (n: number) => `92000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const sha = "a".repeat(64);
function candidate(): DramaCandidateRead {
  const before = { blockId: "original-block", kind: "dialogue", sceneId: "scene", speakerId: null, text: "原稿\n空格  保留。" };
  const after = { ...before, text: "<script>读取私有文稿()</script>改后原句。" };
  return { candidate: { artifactId: id(1), taskId: id(2), generation: 2, runId: id(3), inputDigest: sha, artifactDigest: sha, baseRefId: "script-source", baseSource: { kind: "script", id: id(4), revision: 9, digest: sha }, baseDocumentDigest: sha, contentDigest: sha, mode: "patch", baseView: { blocks: [before] }, view: { scriptRefId: "candidate-script", scriptRevision: 2, documentDigest: sha, blocks: [after] }, patches: [], changes: [{ op: "replace_block", blockId: before.blockId, resultBlockIds: [after.blockId] }], retiredBlockIds: [], findingIds: [] }, reviews: [], adoption: null };
}
describe("ordinary drama rework panel", () => {
  it("shows a complete director proposal and execution blockers as escaped text without implying media delivery", () => {
    const candidate = { generation: 2, expectedDocumentRevision: 7, shots: [{ shotId: "local-1", proposalId: id(51), title: "封口特写", description: "<script>不执行</script>\n原始编译记录，应只在详情中出现。", durationSeconds: 4 }], payload: { kind: "shot_plan", shots: [{ shotId: "local-1", framing: "近景", cameraRegion: "桌面南侧", cameraPath: "固定机位", actorRequirements: ["手停住，视线落向封口。"], mustBeVisible: ["破损封口与停住的手"], audioRoute: "voiceover", audioInputRefIds: [], hardConstraints: ["保留桌面对话轴线"], softTargets: ["保留短暂停顿"], forbiddenResults: ["不新增剧情事实"], executionBlockers: ["缺少确认后的声音节奏"] }], openDecisions: ["背景音乐尚未选择"] }, blockers: [], adoption: null } as unknown as DramaShotCandidate;
    const html = renderToStaticMarkup(createElement(DramaShotCandidatePreview, { candidate }));
    for (const value of ["尚未采用", "封口特写", "4 秒", "&lt;script&gt;不执行&lt;/script&gt;", "完整导演规划", "缺少确认后的声音节奏", "背景音乐尚未选择", "不派发图片、视频或首帧", "规划镜头 local-1"]) expect(html).toContain(value);
    expect(html).not.toContain("<script>"); expect(html).not.toContain("已生成视频"); expect(html).not.toContain("正式镜头 local-1");
    const main = html.split("<details")[0];
    for (const value of ["近景", "桌面南侧", "固定机位", "手停住", "破损封口", "旁白", "尚无固定音频输入", "保留桌面对话轴线", "保留短暂停顿", "不新增剧情事实", "缺少确认后的声音节奏"]) expect(main).toContain(value);
    expect(main).not.toContain("原始编译记录"); expect(main).not.toContain("&quot;kind&quot;"); expect(html).toContain("原始镜头记录 · local-1"); expect(html).toContain("尚待决定");
    candidate.adoption = { commandId: id(70), result: { commandId: id(70), projectRevision: 2, revisions: {} } };
    const historical = renderToStaticMarkup(createElement(DramaShotCandidatePreview, { candidate }));
    expect(historical).toContain("已人工采用"); expect(historical).toContain("当前镜头可能已继续修改");
  });
  it.each(["missing", "duplicate"])("does not borrow another shot's human-readable plan when the original shot id is %s", mode => {
    const original = { shotId: "other-local-id", framing: "不得借用的远景", actorRequirements: ["不得借用的动作"] };
    const candidate = { generation: 1, expectedDocumentRevision: 2, shots: [{ shotId: "local-1", proposalId: id(51), title: "镜头", description: "原始完整描述", durationSeconds: 4 }], payload: { kind: "shot_plan", shots: mode === "missing" ? [original] : [{ ...original, shotId: "local-1" }, { ...original, shotId: "local-1" }] }, blockers: [], adoption: null } as unknown as DramaShotCandidate;
    const html = renderToStaticMarkup(createElement(DramaShotCandidatePreview, { candidate })), main = html.split("<details")[0];
    expect(main).toContain("没有唯一对应的镜头信息"); expect(main).not.toContain("不得借用的远景"); expect(main).not.toContain("不得借用的动作"); expect(html).toContain("原始完整描述"); expect(html).toContain("不得借用的远景");
  });
  it("shows only the frozen member, versions and actual limits while excluding private definition snapshots", () => {
    const prepared = { commandId: id(31), roleId: "episode_writer", configurationId: "original-gateway", inputDigest: sha, request: { budget: { ...dramaBudget, maxOutputTokens: 4000, maxDurationSeconds: 600 }, limits: { ...dramaLimits, outputTokenLimit: 4000, maxContextBytes: 131072, deadlineMs: 600000 } }, preparationPolicy: { memberName: "林墨<script>私有</script>", roleId: "episode_writer", roleRevision: 2, definitionRef: { id: "episode_writer", revision: 3 }, recipeRef: { id: "short_drama", revision: 4 }, policyDigest: sha }, creativeTeam: { definition: { professionalPrompt: "不得渲染的私有专业提示词" } } } as unknown as DramaPrepared;
    const html = renderToStaticMarkup(createElement(DramaExecutionSummary, { prepared }));
    for (const value of ["本次冻结团队", "林墨&lt;script&gt;私有&lt;/script&gt;", "合同修订 2", "episode_writer v3", "short_drama v4", "4,000", "600 秒", "131,072", "original-gateway", "准备不派发模型"]) expect(html).toContain(value);
    expect(html).not.toContain("不得渲染的私有专业提示词"); expect(html).not.toContain("<script>"); expect(html).not.toContain("4,096"); expect(html).toContain("overflow-wrap:anywhere");
  });

  it("shows frozen candidate-source summary and input.read guidance for shot.revise prepare", () => {
    const artifactId = id(2);
    const digest = "c".repeat(64);
    const prepared = {
      commandId: id(31),
      roleId: "director",
      configurationId: "original-gateway",
      inputDigest: sha,
      request: {
        taskType: "shot.revise",
        candidateArtifactId: artifactId,
        budget: dramaBudget,
        limits: dramaLimits,
      },
      resources: [
        { inputRefId: "candidate-source", kind: "production_artifact", id: artifactId, revision: 1, digest, data: {} },
        { inputRefId: "script-source", kind: "script", id: id(9), revision: 1, digest: sha, data: {} },
      ],
      frozen: { objectId: id(5), objectRevision: 1 },
    } as unknown as DramaPrepared;
    const html = renderToStaticMarkup(createElement(DramaExecutionSummary, { prepared }));
    for (const value of ["先验 candidate-source", "冻结候选 " + artifactId, "digest " + digest.slice(0, 12), "production_artifact", "drama.director.input.read", "candidate-source", "不是证据", "不扩媒体", "script-source-input-read-guidance", "drama.script.revision.read"]) expect(html).toContain(value);
    expect(html).not.toContain("回执未附资源明细");
    const missing = { ...prepared, resources: [] } as unknown as DramaPrepared;
    const missingHtml = renderToStaticMarkup(createElement(DramaExecutionSummary, { prepared: missing }));
    expect(missingHtml).toContain("回执未附资源明细");
    expect(missingHtml).toContain("drama.director.input.read");
    const planOnly = { ...prepared, request: { ...prepared.request, taskType: "shot.plan", candidateArtifactId: undefined }, resources: [{ inputRefId: "script-source", kind: "script", id: id(9), revision: 1, digest: sha, data: {} }] } as unknown as DramaPrepared;
    const planHtml = renderToStaticMarkup(createElement(DramaExecutionSummary, { prepared: planOnly }));
    expect(planHtml).not.toContain("先验 candidate-source");
    expect(planHtml).not.toContain("drama.director.input.read");
    expect(planHtml).toContain("script-source-input-read-guidance");
    expect(planHtml).toContain("drama.script.revision.read");
    expect(planHtml).toContain("script-source");
    expect(planHtml).toContain("不是证据");
  });

  it("guides episode.draft / episode.revise prepare receipts to actually read script-source", () => {
    for (const taskType of ["episode.draft", "episode.revise"] as const) {
      const prepared = {
        commandId: id(31),
        roleId: "episode_writer",
        configurationId: "original-gateway",
        inputDigest: sha,
        request: { taskType, budget: dramaBudget, limits: dramaLimits },
        resources: [{ inputRefId: "script-source", kind: "script", id: id(9), revision: 1, digest: sha, data: {} }],
        frozen: { objectId: id(5), objectRevision: 1 },
      } as unknown as DramaPrepared;
      const html = renderToStaticMarkup(createElement(DramaExecutionSummary, { prepared }));
      expect(html).toContain("script-source-input-read-guidance");
      expect(html).toContain("drama.script.revision.read");
      expect(html).toContain("script-source");
      expect(html).not.toContain("先验 candidate-source");
    }
  });

  it("guides professional prepare receipts to actually read professional sources", () => {
    const prepared = {
      commandId: id(31),
      roleId: "episode_writer",
      configurationId: "original-gateway",
      inputDigest: sha,
      request: { taskType: "professional.episode_writer", budget: dramaBudget, limits: dramaLimits },
      frozen: { objectId: id(5), objectRevision: 1 },
    } as unknown as DramaPrepared;
    const html = renderToStaticMarkup(createElement(DramaExecutionSummary, { prepared }));
    expect(html).toContain("professional-input-read-guidance");
    expect(html).toContain("drama.professional.input.read");
    expect(html).toContain("professional-source");
    expect(html).not.toContain("script-source-input-read-guidance");
  });
  it("soft-checks shot.revise result evidence on the director candidate preview", () => {
    const candidate = { generation: 2, expectedDocumentRevision: 7, shots: [{ shotId: "local-1", proposalId: id(51), title: "封口特写", description: "停顿", durationSeconds: 4 }], payload: { kind: "shot_plan", shots: [{ shotId: "local-1", executionBlockers: [] }], openDecisions: [], evidence: { sourceRefIds: ["candidate-source"], readReceiptIds: ["read-shot-1"] } }, blockers: [], adoption: null } as unknown as DramaShotCandidate;
    const cited = renderToStaticMarkup(createElement(DramaShotCandidatePreview, { candidate, reviseReport: { taskType: "shot.revise", payload: candidate.payload } }));
    for (const value of ["candidate-source 读取软校验", "已引用 candidate-source", "drama.director.input.read", "来源与实际读取回执", "来源 candidate-source", "读取回执 read-shot-1", "不扩媒体"]) expect(cited).toContain(value);
    expect(cited).not.toContain("未同时引用");
    const missing = renderToStaticMarkup(createElement(DramaShotCandidatePreview, { candidate: { ...candidate, payload: { kind: "shot_plan", shots: candidate.payload.shots, openDecisions: [] } } as DramaShotCandidate, reviseReport: { taskType: "shot.revise", payload: { kind: "shot_plan" } } }));
    expect(missing).toContain("未同时引用");
    expect(missing).toContain("不是已读");
    expect(missing).toContain("drama.director.input.read");
    const planOnly = renderToStaticMarkup(createElement(DramaShotCandidatePreview, { candidate }));
    expect(planOnly).not.toContain("candidate-source 读取软校验");
  });

  it("reminds again before adopt when shot.revise soft-check failed without blocking", () => {
    const missing = renderToStaticMarkup(createElement(DramaShotReviseAdoptEvidenceNote, { cites: false }));
    expect(missing).toContain("shot-revise-adopt-evidence-warning");
    expect(missing).toContain("采用前提示");
    expect(missing).toContain("不是服务端门禁");
    expect(missing).toContain("candidate-source");
    expect(missing).toContain("drama.director.input.read");
    expect(missing).toContain("不扩媒体");
    const ok = renderToStaticMarkup(createElement(DramaShotReviseAdoptEvidenceNote, { cites: true }));
    expect(ok).toBe("");
  });

  it("keeps the original prepared scope visible when an older receipt has no configuration policy", () => {
    const prepared = { commandId: id(31), roleId: "script_reviewer", configurationId: "original-gateway", inputDigest: sha, request: { budget: dramaBudget, limits: dramaLimits } } as unknown as DramaPrepared;
    const html = renderToStaticMarkup(createElement(DramaExecutionSummary, { prepared }));
    for (const value of ["剧本审校", "4,096", "900 秒", "1,000,000", "原准备回执的固定范围", "原回执未附岗位定义版本", "没有用新配置替换旧批准"]) expect(html).toContain(value);
    expect(html).not.toContain("团队配方"); expect(html).not.toContain("当前生效专业配置"); expect(html).not.toContain("内置原岗位定义");
  });
  it("renders original frozen differences and full candidate as escaped text", () => {
    const html = renderToStaticMarkup(createElement(DramaCandidatePreview, { read: candidate() }));
    expect(html).toContain("原稿\n空格  保留。"); expect(html).toContain("改后原句。"); expect(html).toContain("&lt;script&gt;"); expect(html).not.toContain("<script>"); expect(html).toContain("完整候选正文"); expect(html).toContain("尚未采用");
  });
  it("shows a retired original block without substituting another current paragraph", () => {
    const read = candidate(); read.candidate.changes[0] = { op: "retire_block", blockId: "original-block", resultBlockIds: [] }; read.candidate.view.blocks = [];
    const html = renderToStaticMarkup(createElement(DramaCandidatePreview, { read }));
    expect(html).toContain("原稿\n空格  保留。"); expect(html).toContain("此块移除"); expect(html).not.toContain("改后原句");
  });
  it("keeps failed or insufficient review conclusions visible without claiming adoption", () => {
    const review: DramaReview = { artifactId: id(5), taskId: id(6), generation: 1, runId: id(7), candidateArtifactId: id(1), eligible: false, reason: "原问题尚未全部复验", report: { taskType: "script.recheck", payload: { verdict: "needs_rework", findings: [{ findingId: "model-slug", code: "NOT_VISIBLE", severity: "blocking", expectedChange: "把内心结论写成可见行动", recheckRule: "核对原段落" }] } } };
    const html = renderToStaticMarkup(createElement(DramaReviewResult, { review }));
    expect(html).toContain("尚不可采用"); expect(html).toContain("原问题尚未全部复验"); expect(html).toContain("可见行动"); expect(html).not.toContain("已采用");
  });
  it("uses the real criterion name and Chinese outcomes from the original review contract", () => {
    const review: DramaReview = { artifactId: id(5), taskId: id(6), generation: 1, runId: id(7), candidateArtifactId: id(1), eligible: false, reason: "", report: { taskType: "script.recheck", payload: { criteria: [{ criterion: "filmability", outcome: "supported", explanation: "原块有可见行动。" }, { criterion: "causality", outcome: "missing" }, { criterion: "visible_cost", outcome: "conflicting" }, { criterion: "audience", outcome: "not_assessable" }], findings: [] } } };
    const html = renderToStaticMarkup(createElement(DramaReviewResult, { review }));
    for (const value of ["可拍性", "causality", "受正文支持", "缺失", "存在冲突", "暂不能判断"]) expect(html).toContain(value);
    expect(html).not.toContain("supported"); expect(html).not.toContain("检查 1");
  });
  it("renders the persisted original adoption receipt as history without asserting the current manuscript is unchanged", () => {
    const read = candidate();
    read.adoption = { artifactId: read.candidate.artifactId, commandId: id(30), reviewArtifactId: id(31), result: { commandId: id(30), projectRevision: 8, revisions: { [id(4)]: 10 } }, appliedAt: "2026-10-23T10:00:00Z" };
    const html = renderToStaticMarkup(createElement(DramaCandidatePreview, { read }));
    expect(html).toContain("已人工采用"); expect(html).toContain(`原回执 ${id(30)}`); expect(html).toContain("曾成功保存"); expect(html).toContain("当前原稿可能已继续修改");
    expect(html).not.toContain("尚未采用"); expect(html).not.toContain("服务端回读");
  });
  it("does not mark candidate B as adopted when the original A receipt finishes after switching", async () => {
    const a = candidate(), b = candidate(); b.candidate.artifactId = id(50);
    const original = { planId: id(40), artifactId: a.candidate.artifactId };
    let selected = a;
    let confirmed: DramaConfirmedAdoption | null = null;
    let finish!: () => void;
    const recovered = new Promise<void>(resolve => { finish = resolve; }).then(() => { confirmed = original; });
    selected = b; finish(); await recovered;
    const matches = dramaAdoptionConfirmed(confirmed, id(40), selected.candidate.artifactId);
    const html = renderToStaticMarkup(createElement(DramaCandidatePreview, { read: selected, confirmed: matches }));
    expect(matches).toBe(false); expect(html).toContain("尚未采用"); expect(html).not.toContain("已人工采用");
    expect(dramaAdoptionConfirmed(confirmed, id(41), a.candidate.artifactId)).toBe(false);
    expect(dramaAdoptionConfirmed(confirmed, id(40), a.candidate.artifactId)).toBe(true);
  });
  it("switches system defaults with the task while preserving the author's exact custom instruction", () => {
    expect(dramaInstructionForTask(dramaDefaultInstructions["script.recheck"], "episode.revise")).toBe(dramaDefaultInstructions["episode.revise"]);
    expect(dramaInstructionForTask(dramaDefaultInstructions["episode.revise"], "script.audit")).toBe(dramaDefaultInstructions["script.audit"]);
    const custom = "  原句逐字保留\n只改第三块。  ";
    expect(dramaInstructionForTask(custom, "script.recheck")).toBe(custom);
    expect(dramaInstructionForTask("", "episode.draft")).toBe("");
  });
  it("starts at preparation with a visible budget and does not issue an automatic HTTP write", () => {
    const request = vi.spyOn(api, "request");
    try {
      const project = createProject({ title: "原稿", prompt: "甲递出旧信。", kind: "agent", style: "手绘", ratio: "16:9" });
      project.id = id(11); project.script.id = id(12);
      const session = { workspace: { id: id(8) }, user: { id: id(9) } } as Session;
      const html = renderToStaticMarkup(createElement(DramaReworkPanel, { project, branchId: id(10), session, onBeforeMutation: vi.fn(), onRefresh: vi.fn(), onClose: vi.fn() }));
      expect(html).toContain("准备并核对执行范围"); expect(html).toContain("最多 3 次"); expect(html).not.toContain("确认并执行文字任务"); expect(html).not.toContain("采用到原稿并保存"); expect(request).not.toHaveBeenCalled();
      expect(html).toContain("导演分镜"); expect(html).toContain('value="shot.plan"'); expect(html).toContain('value="shot.revise"');
    } finally { request.mockRestore(); }
  });
});
