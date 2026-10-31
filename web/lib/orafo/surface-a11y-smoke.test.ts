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
  it("the permanent sidebar uses a named primary navigation and one utility menu", () => {
    const src = read("components/studio-sidebar.tsx");
    expect(src).toContain('aria-label="主导航"');
    expect(src).toContain('aria-label="工作室菜单"');
    expect(src).toContain("aria-current={active ? 'page' : undefined}");
    expect(src).toContain('props.developer === true');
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
    const chrome = read("components/canvas/canvas-chrome.tsx");
    expect(chrome).toContain("item('director', '3D导演台'");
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

  it("discovery and its knowledge submenu have distinct accessible navigation names", () => {
    const src = read("components/studio-secondary-nav.tsx");
    expect(src).toContain('aria-label="发现二级导航"');
    expect(src).toContain('aria-label="知识库二级导航"');
    expect(src).toContain("aria-current={active ? 'page' : undefined}");
    expect(src).toContain('href="#knowledge" active={knowledge}');
    expect(src).toContain('href="#community" active={view === \'community\'} onNavigate={onCommunity}');
    expect(src).toContain("action('assets')");
    expect(src).toContain("action('creative-admin')");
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
