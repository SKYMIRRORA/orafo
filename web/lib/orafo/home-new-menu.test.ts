import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import {
  HOME_NEW_MENU_ITEMS,
  homeNewMenuItemById,
  homeNewMenuNotWiredIds,
  homeNewMenuWiredCount,
  isHomeNewMenuItemEnabled,
  isHomeNewMenuNavigateHash,
  resolveHomeNewMenuAction,
  sidebarOmitsPermanentNewEntries,
} from "./home-new-menu";

describe("home-new-menu contract", () => {
  it("keeps create entries wired to real dialog/blank/hash and marks missing routes not-wired", () => {
    expect(HOME_NEW_MENU_ITEMS.map(item => item.id)).toEqual([
      "new-project",
      "blank-canvas",
      "projects",
      "director",
      "bot-admin-new-assistant",
    ]);
    expect(homeNewMenuWiredCount()).toBe(4);
    expect(homeNewMenuNotWiredIds()).toEqual(["bot-admin-new-assistant"]);

    const created = homeNewMenuItemById("new-project")!;
    expect(isHomeNewMenuItemEnabled(created)).toBe(true);
    expect(resolveHomeNewMenuAction(created)).toEqual({ kind: "open-new-dialog" });

    const blank = homeNewMenuItemById("blank-canvas")!;
    expect(resolveHomeNewMenuAction(blank)).toEqual({ kind: "blank-canvas" });

    const projects = homeNewMenuItemById("projects")!;
    expect(resolveHomeNewMenuAction(projects)).toEqual({ kind: "navigate", hash: "#projects" });
    expect(isHomeNewMenuNavigateHash("#projects")).toBe(true);

    const director = homeNewMenuItemById("director")!;
    expect(resolveHomeNewMenuAction(director)).toEqual({ kind: "navigate", hash: "#director" });
    expect(isHomeNewMenuNavigateHash("#director")).toBe(true);

    const bot = homeNewMenuItemById("bot-admin-new-assistant")!;
    expect(isHomeNewMenuItemEnabled(bot)).toBe(false);
    expect(resolveHomeNewMenuAction(bot)).toBeNull();
    expect(bot.wire.status).toBe("not-wired");
    if (bot.wire.status === "not-wired") expect(bot.wire.reason).toContain("#bot-admin");

    expect(isHomeNewMenuNavigateHash("#bot-admin")).toBe(false);
    expect(isHomeNewMenuNavigateHash("")).toBe(false);
    expect(sidebarOmitsPermanentNewEntries()).toBe(true);
  });

  it("removes permanent sidebar 新建创作 / 新建空白画布 rails (source honesty)", () => {
    const sidebar = readFileSync(join(process.cwd(), "components/studio-sidebar.tsx"), "utf8");
    expect(sidebar).not.toContain('label="新建创作"');
    expect(sidebar).not.toContain('label="新建空白画布"');
    expect(sidebar).not.toContain('className="new-project"');
    const resident = readFileSync(join(process.cwd(), "lib/orafo/creative-shell-resident-nav.ts"), "utf8");
    expect(sidebar).toContain("CREATIVE_SHELL_RESIDENT_NAV");
    expect(sidebar).toContain("{item.label}");
    expect(resident).toContain("label: '首页'");
    expect(resident).toContain("label: '项目'");
  });
});

describe("home greeting tip + new-menu empty/error honesty", () => {
  it("has no permanent greeting tip/helper/banner consumer (UI 纪律 / tip 收敛 N/A)", () => {
    const home = readFileSync(join(process.cwd(), "components/studio-home.tsx"), "utf8");
    expect(home).toContain("home-greeting");
    expect(home).toContain("home-new-menu-row");
    // no teaching tip / FunctionHelp / coach banner in greeting strip
    expect(home).not.toMatch(/FunctionHelp/);
    expect(home).not.toMatch(/className=\"home-greeting-[^\"]*tip/);
    expect(home).not.toMatch(/常驻提示|教学 tip|使用说明/);
    // not-wired assistant stays disabled (KEEP)
    expect(home).toContain("data-wire={item.wire.status}");
    expect(homeNewMenuNotWiredIds()).toEqual(["bot-admin-new-assistant"]);
  });

  it("blank create path must not report success toast; navigate hashes are real", () => {
    const page = readFileSync(join(process.cwd(), "app/page.tsx"), "utf8");
    // blank skips success copy: notice||(creating.blank?'':'已创建')
    expect(page).toContain("creating.blank?'':'已创建'");
    expect(page).toContain("homeStudioCreateFailureMessage");
    expect(page).toContain("homeStudioCreateNotReadyMessage");
    expect(page).toMatch(/if\(!store\)\{toast\.error\(homeStudioCreateNotReadyMessage\(\)\)/);
    expect(isHomeNewMenuNavigateHash("#projects")).toBe(true);
    expect(isHomeNewMenuNavigateHash("#director")).toBe(true);
    expect(isHomeNewMenuNavigateHash("#bot-admin")).toBe(false);
  });
});

describe("home new-menu / reflux empty-error honesty rescan", () => {
  it("wires project list 401/403 to forbidden (not empty, not retryable error)", () => {
    const page = readFileSync(join(process.cwd(), "app/page.tsx"), "utf8");
    expect(page).toMatch(/projectListPhaseFromError|homeProjectsPhaseFromError/);
    expect(page).toContain("listUnauthorized={activeList==='unauthorized'}");
    expect(page).toContain("listDenied={activeList==='forbidden'}");
    expect(page).toMatch(/const phase=(?:projectListPhaseFromError|homeProjectsPhaseFromError)\(error\);\s*setActiveList\(phase\)/);
    expect(page).toMatch(/homeStudioCreateNotReadyMessage/);
    // dialog / remake / blank all go through commitNew honesty
    expect(page).toMatch(/onBlank=\{\(\)=>commitNew\(/);
    expect(page).toMatch(/onRemake=\{\(\)=>commitNew\(/);
    expect(page).toContain("homeStudioCreateFailureMessage");
    // KEEP not-wired assistant
    expect(homeNewMenuNotWiredIds()).toEqual(["bot-admin-new-assistant"]);
  });

  it("studio-home disables not-wired menu items and does not fake-navigate them", () => {
    const home = readFileSync(join(process.cwd(), "components/studio-home.tsx"), "utf8");
    expect(home).toContain("disabled={!enabled}");
    expect(home).toContain('if (!enabled || !action) { event.preventDefault(); return; }');
    expect(home).toContain('action.kind === "navigate"');
    expect(home).toContain("listPhase === 'unauthorized'");
    expect(home).toContain("listPhase === 'forbidden'");
  });
});

describe("home shell tip residual + ProjectAssetLibrary adjacent forbidden", () => {
  it("home shell keeps no permanent teaching tip/banner; KEEP inventory 留 / demo-note / not-wired", () => {
    const home = readFileSync(join(process.cwd(), "components/studio-home.tsx"), "utf8");
    const sidebar = readFileSync(join(process.cwd(), "components/studio-sidebar.tsx"), "utf8");
    const creativeAdmin = readFileSync(join(process.cwd(), "components/creative-admin.tsx"), "utf8");
    expect(home).toContain("home-greeting");
    expect(home).not.toMatch(/FunctionHelp/);
    expect(home).not.toMatch(/home-greeting-[^"]*tip|coach-banner|教学 tip/);
    expect(sidebar).toContain("tipDetail");
    expect(sidebar).toContain("TooltipContent");
    expect(sidebar).toMatch(/if \(!tip\) return button;/);
    expect(creativeAdmin).toContain("creative-admin-demo-note");
    expect(creativeAdmin).toContain("creative-admin-persist-note");
    expect(creativeAdmin).not.toContain("creative-admin-lead");
    expect(homeNewMenuNotWiredIds()).toEqual(["bot-admin-new-assistant"]);
  });

  it("ProjectAssetLibrary empty != error != forbidden; page wires listDenied; skill/product dialogs do not fake-ready on forbidden", () => {
    const pal = readFileSync(join(process.cwd(), "components/project-asset-library.tsx"), "utf8");
    const page = readFileSync(join(process.cwd(), "app/page.tsx"), "utf8");
    const listState = readFileSync(join(process.cwd(), "lib/orafo/project-list-state.ts"), "utf8");
    expect(listState).toContain('phase === "unauthorized"');
    expect(listState).toContain('phase === "forbidden"');
    expect(listState).toContain("projectListPhaseFromError");
    expect(pal).toContain('listUnauthorized ? "unauthorized"');
    expect(pal).toContain('listDenied ? "forbidden"');
    expect(pal).toContain('listPhase === "unauthorized"');
    expect(pal).toContain('listPhase === "forbidden"');
    expect(pal).toContain("这不是空列表，也不是读取失败");
    expect(page).toContain("listUnauthorized={activeList==='unauthorized'}");
    expect(page).toContain("listDenied={activeList==='forbidden'}");
    expect(page).toContain("activeList==='forbidden'?'没有权限查看项目':'选择工程'");
    expect(page).toContain("activeList==='forbidden'?'没有权限查看项目':'请选择工程'");
    expect(page).toContain("当前账号没有权限查看这些项目。这不是空列表，也不是读取失败。");
    expect(page.split("activeList==='unauthorized'&&!projects.length").length - 1).toBe(2);
    expect(page.split("activeList==='forbidden'&&!projects.length").length - 1).toBe(2);
  });
});
