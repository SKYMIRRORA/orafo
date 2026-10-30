import { describe, expect, it } from "vitest";
import {
  canvasAgentVisualReplyBoundaryNote,
  canvasControlsMediaMatrixBoundaryNote,
  homeVisualReviewBoundaryNote,
  storyboardProfessionalBoundaryNote,
} from "./canvas-module-boundaries";

describe("canvas module boundary disclosures", () => {
  it("states storyboard view switch without claiming professional C/D or production inherit", () => {
    const note = storyboardProfessionalBoundaryNote();
    expect(note).toMatch(/看法可切换/);
    expect(note).toMatch(/专业写作 C\/D/);
    expect(note).toMatch(/制作继承仍只定规则/);
    expect(note).not.toMatch(/已全过|已开放专业/);
  });

  it("discloses home side-by-side reference and visual review gaps", () => {
    const note = homeVisualReviewBoundaryNote();
    expect(note).toMatch(/并排参考/);
    expect(note).toMatch(/视觉评阅尚未完成/);
    expect(note).not.toMatch(/视觉已认可|评阅通过/);
  });

  it("keeps controls media-matrix and visual-review as unfinished", () => {
    const note = canvasControlsMediaMatrixBoundaryNote();
    expect(note).toMatch(/媒体内容矩阵/);
    expect(note).toMatch(/视觉评阅尚未完成/);
    expect(note).toMatch(/未开放新的生成或成片能力/);
  });

  it("refuses to claim the full canvas-agent visual reply chain", () => {
    const note = canvasAgentVisualReplyBoundaryNote();
    expect(note).toMatch(/工具准备/);
    expect(note).toMatch(/末轮真实视觉回复尚未完成/);
    expect(note).toMatch(/不能把整条智能体链报成已全过/);
  });
});
