import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const here = dirname(fileURLToPath(import.meta.url));
const webRoot = join(here, "../..");

function read(rel: string) {
  return readFileSync(join(webRoot, rel), "utf8");
}

describe("ED5/X6/X8 surface a11y smokes (source-level)", () => {
  it("sidebar tipDetails cover home/projects/director/messages/help (X6 deepen)", () => {
    const src = read("components/studio-sidebar.tsx");
    expect(src).toContain("工作室总览与最近创作入口");
    expect(src).toContain("按工程浏览与打开项目");
    expect(src).toContain("素模站位与机位预览");
    expect(src).toContain("工作室通知与平台消息");
    expect(src).toContain("使用说明与支持入口");
    expect(src).toContain("技能/专用工具/插件连接合集");
    expect(src).toContain("工作室与账户设置");
  });

  it("personal-agent tabs associate controls with the thread panel (X8/E16)", () => {
    const src = read("components/assistant/personal-agent-workspace.tsx");
    expect(src).toContain("const panelId = useId()");
    expect(src).toContain("aria-controls={`${panelId}-panel`}");
    expect(src).toContain("id={`${panelId}-panel`}");
    expect(src).toContain("tabIndex={tab === 'chat' ? 0 : -1}");
    expect(src).toContain("tabIndex={tab === 'tasks' ? 0 : -1}");
    expect(src).toContain("id={`${panelId}-tasks`}");
    expect(src).toContain("id={`${panelId}-chat`}");
    expect(src).toContain("aria-labelledby={tab === 'chat' ? `${panelId}-chat` : `${panelId}-tasks`}");
    expect(src).toContain("onKeyDown={tabListKeyDown}");
  });

  it("director panes expose tab-panel ids (X8/E16)", () => {
    const src = read("components/director/director-console.tsx");
    expect(src).toContain("id={`director-tab-${id}`}");
    expect(src).toContain("aria-controls={`director-panel-${id}`}");
    expect(src).toContain('id="director-panel-list"');
    expect(src).toContain('id="director-panel-stage"');
    expect(src).toContain('id="director-panel-props"');
    expect(src).toContain("tabIndex={pane === id ? 0 : -1}");
  });

  it("drama plan surfaces first-batch honesty note", () => {
    const src = read("components/canvas/drama-task-plan.tsx");
    expect(src).toContain("dramaSurfaceScopeNote");
    expect(src).toContain('role="note"');
  });

  it("ugc lipsync cites MuseTalk GPU gate when engine unavailable", () => {
    const src = read("components/ugc-lipsync-form.tsx");
    expect(src).toContain("externalCapabilityUnavailableNote");
    expect(src).toContain('"musetalk-gpu"');
  });

  it("drama classic first-batch whitelist stays aligned with plan composer", () => {
    const plan = read("lib/orafo/drama-task-plan.ts");
    const honesty = read("lib/orafo/drama-surface-honesty.ts");
    for (const type of ["episode.revise", "episode.draft", "script.audit", "script.recheck", "shot.plan", "shot.revise"]) {
      expect(plan).toContain(type);
      expect(honesty).toContain(type);
    }
    expect(honesty).not.toContain("producer.plan");
  });

  it("sidebar tipDetails distinguish community/canvas/knowledge/skills (X6 deepen)", () => {
    const src = read("components/studio-sidebar.tsx");
    expect(src).toContain("与侧栏素材库、项目内素材分列");
    expect(src).toContain("与灵感广场、创作者社区、创作资源分列");
    expect(src).toContain("不等于灵感广场或创作知识库");
    expect(src).toContain("创作团队在开发者中心，不在此执行");
  });

  it("help-center tabs associate controls with tabpanels (X8)", () => {
    const src = read("components/help-center.tsx");
    expect(src).toContain('id="help-tab-docs"');
    expect(src).toContain('aria-controls="help-panel-docs"');
    expect(src).toContain('id="help-tab-recovery"');
    expect(src).toContain('aria-controls="help-panel-feedback"');
    expect(src).toContain('role="tabpanel"');
    expect(src).toContain("tabIndex={!support && selected !== 'recovery' ? 0 : -1}");
  });

  it("creative tools / model desk / developer / platform cite external capability gates", () => {
    const creative = read("components/creative-tools.tsx");
    expect(creative).toContain("externalCapabilityUnavailableNote");
    expect(creative).toContain("'musetalk-gpu'");
    expect(creative).toContain("正在核对口型引擎");
    const models = read("components/model-management.tsx");
    expect(models).toContain("externalCapabilityUnavailableNote");
    expect(models).toContain("'minimax-paid'");
    const developer = read("components/developer-center.tsx");
    expect(developer).toContain("externalCapabilityUnavailableNote");
    expect(developer).toContain('"shared-deploy"');
    const consoleSrc = read("components/platform-console.tsx");
    expect(consoleSrc).toContain("externalCapabilityUnavailableNote");
    expect(consoleSrc).toContain('"shared-deploy"');
  });

  it("drama surfaces carry unfinished-control honesty beyond plan composer", () => {
    for (const rel of [
      "components/canvas/drama-completion.tsx",
      "components/canvas/drama-professional-writing.tsx",
      "components/canvas/drama-project-knowledge.tsx",
      "components/canvas/drama-project-memory.tsx",
      "components/canvas/drama-rework-panel.tsx",
    ]) {
      const src = read(rel);
      expect(src).toContain("dramaSurfaceScopeNote");
      expect(src).toContain('role="note"');
    }
  });

});
