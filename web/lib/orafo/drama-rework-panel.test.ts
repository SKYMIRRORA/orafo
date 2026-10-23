import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { DramaCandidatePreview, DramaReviewResult, DramaReworkPanel, dramaAdoptionConfirmed, dramaDefaultInstructions, dramaInstructionForTask, type DramaConfirmedAdoption } from "@/components/canvas/drama-rework-panel";
import { createProject } from "@/lib/studio";
import { api } from "./http";
import type { DramaCandidateRead, DramaReview } from "./drama-production";
import type { Session } from "./types";

const id = (n: number) => `92000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const sha = "a".repeat(64);
function candidate(): DramaCandidateRead {
  const before = { blockId: "original-block", kind: "dialogue", sceneId: "scene", speakerId: null, text: "原稿\n空格  保留。" };
  const after = { ...before, text: "<script>读取私有文稿()</script>改后原句。" };
  return { candidate: { artifactId: id(1), taskId: id(2), generation: 2, runId: id(3), inputDigest: sha, artifactDigest: sha, baseRefId: "script-source", baseSource: { kind: "script", id: id(4), revision: 9, digest: sha }, baseDocumentDigest: sha, contentDigest: sha, mode: "patch", baseView: { blocks: [before] }, view: { scriptRefId: "candidate-script", scriptRevision: 2, documentDigest: sha, blocks: [after] }, patches: [], changes: [{ op: "replace_block", blockId: before.blockId, resultBlockIds: [after.blockId] }], retiredBlockIds: [], findingIds: [] }, reviews: [], adoption: null };
}
describe("ordinary drama rework panel", () => {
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
    } finally { request.mockRestore(); }
  });
});
