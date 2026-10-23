import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { CreationSkillPreview } from "@/components/canvas/creation-skill-panel";
import { createProject } from "@/lib/studio";
import type { CreationSkillProposal } from "@/lib/orafo/creation-skills";

const project = createProject({ title: "候车室", prompt: "甲把信交给乙。", kind: "agent", style: "手绘动画", ratio: "16:9" });
project.characters = [{ id: "33446688-0000-4000-8000-000000000001", title: "守夜人", prompt: "深蓝旧外套", image: "" }];
project.scenes = [{ id: "33446688-0000-4000-8000-000000000002", title: "候车室", prompt: "木长椅靠东墙", image: "" }];
const render = (proposal: CreationSkillProposal, adopted = false) => renderToStaticMarkup(createElement(CreationSkillPreview, { proposal, project, adopted }));

describe("creation skill review", () => {
  it("shows exact original and revised dialogue without rendering model HTML", () => {
    const html = render({
      schemaVersion: 1, skillId: "script-rewrite", reply: "<script>fetch('/private')</script>", issues: [],
      replacements: [{ before: "甲：我很生气。", after: "甲：<img src=x onerror=alert(1)> 信留下。" }],
    });
    expect(html).toContain("原句");
    expect(html).toContain("甲：我很生气。");
    expect(html).toContain("信留下。");
    expect(html).toContain("&lt;img");
    expect(html).not.toContain("<img");
    expect(html).not.toContain("<script>");
    expect(html).toContain("尚未写入工程");
  });

  it("distinguishes added assets from edits and retains review issues", () => {
    const html = render({
      schemaVersion: 1, skillId: "cast-sheet", reply: "已整理可见设定。", issues: ["两处袖口颜色需要作者确认。"],
      characters: [{ id: project.characters[0].id, title: "守夜人", prompt: "深蓝外套，左袖口磨白。" }],
      scenes: [{ id: null, title: "站台", prompt: "雨夜，木箱位于灯柱右侧。" }],
    });
    expect(html).toContain("更新角色");
    expect(html).toContain("新增场景");
    expect(html).toContain("左袖口磨白");
    expect(html).toContain("需要先处理");
    expect(html).toContain("两处袖口颜色需要作者确认。");
  });

  it("makes shot timing, camera and actual reference names visible for review", () => {
    const html = render({
      schemaVersion: 1, skillId: "shot-prompt", reply: "以递信动作连接两个镜头。", issues: [],
      shots: [{ id: null, title: "递信", prompt: "守夜人把信推过长椅。", duration: 7, movement: "缓慢推进", characters: [project.characters[0].id], scenes: [project.scenes[0].id] }],
    });
    expect(html).toContain("新增分镜");
    expect(html).toContain("7 秒");
    expect(html).toContain("缓慢推进");
    expect(html).toContain("<dd>守夜人</dd>");
    expect(html).toContain("<dd>候车室</dd>");
    expect(html).not.toContain(project.characters[0].id);
  });

  it("labels the persisted result only after the caller confirms adoption", () => {
    const proposal: CreationSkillProposal = { schemaVersion: 1, skillId: "script-rewrite", reply: "已准备两句对白。", issues: [], replacements: [{ before: "甲：等我。", after: "甲：信先别拆。" }] };
    const html = render(proposal, true);
    expect(html).toContain("已采用方案");
    expect(html).toContain("已写入工程");
    expect(html).not.toContain("尚未写入工程");
  });
});
