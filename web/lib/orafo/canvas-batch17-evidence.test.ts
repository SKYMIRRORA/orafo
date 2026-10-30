import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { join } from "node:path";

const root = join(__dirname, "../..");
const read = (...parts: string[]) => readFileSync(join(root, ...parts), "utf8");

/**
 * Batch17: read-only source-scan for feat-c D6-01～05 wiring.
 * Does not import or rewrite layer-animation production modules beyond reading files.
 * Canvas titles (authoritative) — not feat-c handoff ID remapping.
 */
describe("Batch17 acceptance evidence pointers (feat-c D6-01～05)", () => {
  it("D6-01 server capability.limits drive UI caps (no invented caps when present)", () => {
    const ui = read("lib/orafo/layer-animation-ui.ts");
    expect(ui).toContain("export function animationLimitsForUi");
    expect(ui).toContain("capability?.limits");
    expect(ui).toContain("maxDurationTick");
    expect(ui).toContain("maxTracks");
    const wb = read("components/layer-animation-workbench.tsx");
    expect(wb).toContain("animationLimitsForUi");
    expect(wb).toMatch(/以服务端 limits 为准/);
    const test = read("lib/orafo/layer-animation-ui.test.ts");
    expect(test).toContain("reads duration/fps/track caps from capability.limits");
  });

  it("D6-02 stuck intent without cancel offers explicit abandon", () => {
    const ui = read("lib/orafo/layer-animation-ui.ts");
    expect(ui).toContain("export function animationIntentNeedsAbandon");
    const wb = read("components/layer-animation-workbench.tsx");
    expect(wb).toContain("animationIntentNeedsAbandon");
    expect(wb).toContain("needsAbandon");
    expect(wb).toMatch(/放弃当前请求，回到编辑/);
    const test = read("lib/orafo/layer-animation-ui.test.ts");
    expect(test).toContain("blocks fake adopt and offers abandon only when cancel is unavailable");
  });

  it("D6-03 authoring prefs use a dedicated readable key; unread draft-history archives stopped", () => {
    const ui = read("lib/orafo/layer-animation-ui.ts");
    expect(ui).toContain("export function readAnimationAuthoringPrefs");
    expect(ui).toContain("export function writeAnimationAuthoringPrefs");
    expect(ui).toContain("animationAuthoringPrefsKey");
    expect(ui).toContain("export function shouldArchiveUnreadDraftHistory");
    expect(ui).toMatch(/shouldArchiveUnreadDraftHistory\(\)\s*\{\s*return false/);
    const wb = read("components/layer-animation-workbench.tsx");
    expect(wb).toContain("readAnimationAuthoringPrefs");
    expect(wb).toContain("writeAnimationAuthoringPrefs");
    expect(wb).toContain("shouldArchiveUnreadDraftHistory");
    const test = read("lib/orafo/layer-animation-ui.test.ts");
    expect(test).toContain("reads and writes authoring prefs under a dedicated key");
    expect(test).toContain("never invents unread draft-history archives");
  });

  it("D6-04 video candidate adopt is honest-blocked (no fake adopt-to-canvas)", () => {
    const ui = read("lib/orafo/layer-animation-ui.ts");
    expect(ui).toContain("export function animationAdoptBlockedReason");
    expect(ui).toMatch(/尚未提供「采用到画板节点」入口/);
    const wb = read("components/layer-animation-workbench.tsx");
    expect(wb).toContain("animationAdoptBlockedReason");
    expect(wb).toContain('aria-describedby="layer-animation-adopt-reason"');
    expect(wb).toMatch(/采用到画板节点/);
    const test = read("lib/orafo/layer-animation-ui.test.ts");
    expect(test).toContain("blocks fake adopt and offers abandon only when cancel is unavailable");
  });

  it("D6-05 designs load error stays distinct from honest empty + retry", () => {
    const ui = read("lib/orafo/layer-animation-ui.ts");
    expect(ui).toContain("export function designsListEmptyNotice");
    expect(ui).toMatch(/state === "error"\) return null/);
    expect(ui).toMatch(/还没有可读取的分层设计/);
    const wb = read("components/layer-animation-workbench.tsx");
    expect(wb).toContain("designsListEmptyNotice");
    expect(wb).toContain("designsLoadState === 'error'");
    expect(wb).toMatch(/重新读取设计列表/);
    const test = read("lib/orafo/layer-animation-ui.test.ts");
    expect(test).toContain("keeps designs load error distinct from an honest empty list");
  });

  it("follow-up gates at fe0769970+ still present (projects/capability/prepare; GPU note)", () => {
    const ui = read("lib/orafo/layer-animation-ui.ts");
    expect(ui).toContain("export function projectsListEmptyNotice");
    expect(ui).toContain("export function capabilityAuthoringGate");
    expect(ui).toContain("export function animationPrepareBlockedReason");
    const wb = read("components/layer-animation-workbench.tsx");
    expect(wb).toContain("capabilityAuthoringGate");
    expect(wb).toContain("animationPrepareBlockedReason");
    expect(wb).toContain("projectsListEmptyNotice");
    expect(wb).toMatch(/重新读取动画能力/);
    expect(wb).toMatch(/大渲染/);
    expect(wb).toContain("aria-describedby={prepareBlocked ? 'layer-animation-prepare-reason'");
    // 8fa506548: single blocked early-return (with GPU note); open shell is fall-through return
    expect(wb.split("authoringGate === 'blocked'").length - 1).toBe(1);
    expect(wb).toContain("冻结这份设计和关键帧");
  });
});
