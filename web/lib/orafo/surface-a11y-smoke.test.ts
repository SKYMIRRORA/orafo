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
    expect(src).toContain("技能与专用工具合集入口");
    expect(src).toContain("工作室与账户设置");
  });

  it("personal-agent tabs associate controls with the thread panel (X8/E16)", () => {
    const src = read("components/assistant/personal-agent-workspace.tsx");
    expect(src).toContain("aria-controls={`paw-panel-${compact ? 'compact' : 'full'}`}");
    expect(src).toContain("id={`paw-panel-${compact ? 'compact' : 'full'}`}");
    expect(src).toContain("tabIndex={tab === 'chat' ? 0 : -1}");
    expect(src).toContain("tabIndex={tab === 'tasks' ? 0 : -1}");
    expect(src).toContain("id={`paw-tasks-${compact ? 'compact' : 'full'}`}");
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
});
