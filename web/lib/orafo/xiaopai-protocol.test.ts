import { describe, expect, it } from "vitest";
import type { Project } from "@/lib/studio";
import { parseXiaopaiReply, resolveXiaopaiCommand, xiaopaiFingerprint, type XiaopaiContext, type XiaopaiReply, type XiaopaiPosterTextProposal } from "./xiaopai-protocol";

const project: Project = {
  id: "11111111-1111-4111-8111-111111111111", title: "雨夜来信", kind: "agent", style: "电影写实", ratio: "16:9", prompt: "收到未来的信", cover: "", updatedAt: 0, favorite: false,
  script: { id: "44444444-4444-4444-8444-444444444441", title: "故事", prompt: "林岚不知道寄信者的身份", image: "" },
  characters: [{ id: "44444444-4444-4444-8444-444444444442", title: "林岚", prompt: "修复师", image: "" }],
  scenes: [{ id: "44444444-4444-4444-8444-444444444443", title: "修复室", prompt: "三层旧楼", image: "" }],
  shots: [1, 2, 3].map((number) => ({ id: `44444444-4444-4444-8444-44444444444${number + 3}`, title: `镜头${number}`, prompt: "雨夜拆信", image: "", duration: 5, movement: "固定", characters: ["44444444-4444-4444-8444-444444444442"], scenes: ["44444444-4444-4444-8444-444444444443"] })),
};
const cardId = project.shots[0].id;
const context: XiaopaiContext = { page: "editor", project, selectedId: cardId, projects: [{ id: project.id, title: project.title }, { id: "another-project", title: "另一个项目" }], candidateIds: { [cardId]: ["take-a", "take-b"] }, runIds: ["run-a"] };
const answer: XiaopaiReply = { reply: "先审阅这一镜的描述。", steps: [{ action: "select_card", cardId }], proposal: { kind: "edit", cardId, title: "拆信", prompt: "雨夜，近景拆开信封。" }, issues: [] };
const parse = (reply: unknown, scope = context) => parseXiaopaiReply(JSON.stringify(reply), scope);
const posterProject: Project = { ...project, shots: [{ ...project.shots[0], kind: "poster", layout: { width: 1080, height: 1080, elements: [] } }] };
const posterContext: XiaopaiContext = {
  ...context, project: posterProject,
  posterEditor: { projectId: project.id, cardId, revision: "local-session:4", selection: { projectId: project.id, cardId, layerId: "headline", ratio: null, text: "  原文\n第二行  ", revision: "local-session:4" } },
};
const posterProposal: XiaopaiPosterTextProposal = { kind: "poster_text", cardId, layerId: "headline", text: "  雨夜来信\n等一个答复  " };
const posterReply: XiaopaiReply = { reply: "请审阅选中文字层的修改。", steps: [], proposal: posterProposal, issues: [] };
const layoutContext: XiaopaiContext = {
  ...posterContext, posterEditor: { ...posterContext.posterEditor!, layoutSource: {
    projectId: project.id, cardId, ratio: null, revision: "local-session:4", width: 1080, height: 1080, background: "#141414", selectedLayerId: "headline",
    layers: [{ id: "headline", type: "text", text: "本地标题", x: 80, y: 80, width: 900, height: 200, fontSize: 72 }, { id: "block", type: "rect", x: 80, y: 700, width: 400, height: 100, color: "#333333" }],
  } },
};
const layoutReply: XiaopaiReply = { reply: "请审阅当前尺寸的排版。", steps: [], proposal: { kind: "poster_layout", cardId, changes: [{ layerId: "headline", patch: { fontSize: 64, textAlign: "center" } }, { layerId: "block", patch: { color: "#aabbcc" } }] }, issues: [] };

describe("xiaopai current poster layout protocol", () => {
  it("accepts one current-size multi-layer proposal and same-card selection", () => {
    expect(parse(layoutReply, layoutContext)).toEqual(layoutReply);
    expect(parse({ ...layoutReply, steps: [{ action: "select_card", cardId }] }, layoutContext).proposal?.kind).toBe("poster_layout");
    expect(parse({ ...layoutReply, proposal: { kind: "poster_layout", cardId, changes: [], background: "#ffffff" } }, { ...layoutContext, posterEditor: { ...layoutContext.posterEditor!, selection: null } }).proposal?.kind).toBe("poster_layout");
  });
  it.each(["no-editor", "no-layout-source", "wrong-project", "wrong-card", "wrong-revision", "wrong-ratio", "wrong-page", "not-poster", "other-selection"])("rejects a changed or missing %s layout scope", (kind) => {
    const changed = structuredClone(layoutContext);
    if (kind === "no-editor") delete changed.posterEditor;
    if (kind === "no-layout-source") delete changed.posterEditor!.layoutSource;
    if (kind === "wrong-project") changed.posterEditor!.layoutSource!.projectId = "another";
    if (kind === "wrong-card") changed.posterEditor!.layoutSource!.cardId = "another";
    if (kind === "wrong-revision") changed.posterEditor!.layoutSource!.revision = "session:5";
    if (kind === "wrong-ratio") changed.posterEditor!.layoutSource!.ratio = "9:16";
    if (kind === "wrong-page") changed.page = "home";
    if (kind === "not-poster") changed.project!.shots[0].kind = undefined;
    if (kind === "other-selection") changed.selectedId = project.characters[0].id;
    expect(() => parse(layoutReply, changed)).toThrow();
  });
  it("rejects mixed scope, issues and companion navigation", () => {
    expect(() => parse({ ...layoutReply, steps: [{ action: "navigate", view: "settings" }] }, layoutContext)).toThrow();
    expect(() => parse({ ...layoutReply, issues: ["尚未确定范围"] }, layoutContext)).toThrow();
    expect(() => parse({ ...layoutReply, proposal: { ...layoutReply.proposal, text: "不能改文字" } }, layoutContext)).toThrow();
  });
  it("freezes each current layout semantic field and ignores runtime media extras", () => {
    for (const change of [(source: NonNullable<NonNullable<XiaopaiContext["posterEditor"]>["layoutSource"]>) => { source.layers[0].x += 1; }, (source: NonNullable<NonNullable<XiaopaiContext["posterEditor"]>["layoutSource"]>) => { source.layers[0].fontSize = 64; }, (source: NonNullable<NonNullable<XiaopaiContext["posterEditor"]>["layoutSource"]>) => { source.background = "#abcdef"; }, (source: NonNullable<NonNullable<XiaopaiContext["posterEditor"]>["layoutSource"]>) => { source.selectedLayerId = "block"; }]) {
      const changed = structuredClone(layoutContext); change(changed.posterEditor!.layoutSource!);
      expect(xiaopaiFingerprint(changed)).not.toBe(xiaopaiFingerprint(layoutContext));
    }
    const changed = structuredClone(layoutContext);
    Object.assign(changed.posterEditor!.layoutSource!, { url: "PRIVATE-URL", layouts: "OTHER-SIZES" });
    Object.assign(changed.posterEditor!.layoutSource!.layers[0], { assetId: "PRIVATE-ASSET", url: "PRIVATE-IMAGE", brandRef: {} });
    expect(xiaopaiFingerprint(changed)).toBe(xiaopaiFingerprint(layoutContext));
    expect(JSON.parse(xiaopaiFingerprint(changed)).posterEditor.layoutSource).toEqual(layoutContext.posterEditor!.layoutSource);
  });
});

describe("xiaopai strict protocol", () => {
  it("keeps home drafts inside the actual 4000-character composer limit", () => {
    const reply={reply:"准备草稿。",steps:[{action:"prepare_draft",text:"字".repeat(4000)}],proposal:null,issues:[]};
    expect(parse(reply,{page:"home",projects:[]})).toEqual(reply);
    expect(()=>parse({...reply,steps:[{action:"prepare_draft",text:"字".repeat(4001)}]},{page:"home",projects:[]})).toThrow();
  });
  it("returns a reviewable single-target proposal without mutating project data", () => {
    expect(parse(answer)).toEqual(answer);
    expect(project.shots[0].prompt).toBe("雨夜拆信");
  });

  it.each([
    { ...answer, selector: "button" },
    { ...answer, steps: [{ action: "select_card", cardId, prompt: "另带提交内容" }] },
    { ...answer, steps: [{ action: "navigate", view: "https://example.com" }] },
    { ...answer, steps: [{ action: "click", x: 3, y: 4 }] },
    { ...answer, steps: [{ action: "delete_card", cardId }] },
    { ...answer, proposal: { ...answer.proposal, confirmed: true } },
    { ...answer, proposal: { kind: "generate", cardId, count: 1.5 } },
    { ...answer, proposal: { kind: "generate", cardId, count: 10 } },
    { ...answer, proposal: { kind: "generate", cardId, count: 0 } },
    { ...answer, steps: Array.from({ length: 6 }, () => ({ action: "open_progress" })) },
  ])("refuses the complete reply for an unknown action, extra payload or invalid bound %#", (reply) => {
    expect(() => parse(reply)).toThrow("小拍返回的操作无法核对");
  });

  it.each([
    { ...answer, proposal: { kind: "edit", cardId: project.script.id, title: "故事", prompt: "改正文" } },
    { ...answer, proposal: { kind: "generate", cardId: project.script.id, count: 1 } },
    { ...answer, steps: [{ action: "select_card", cardId: "made-up" }] },
    { ...answer, steps: [{ action: "open_editor", cardId: project.script.id }] },
    { ...answer, steps: [{ action: "preview_candidate", cardId, takeId: "other-card-take" }] },
    { ...answer, steps: [{ action: "cancel_run", runId: "unknown-run" }], proposal: null },
    { ...answer, steps: [{ action: "open_project", projectId: "unknown-project" }], proposal: null },
  ])("refuses script mutations and unprovided object identities %#", (reply) => {
    expect(() => parse(reply)).toThrow();
  });

  it("does not treat an inherited candidate key as registered material", () => {
    const inherited = Object.create({ [cardId]: ["take-a"] }) as Record<string, string[]>;
    expect(() => parse({ ...answer, steps: [{ action: "preview_candidate", cardId, takeId: "take-a" }], proposal: null }, { ...context, candidateIds: inherited })).toThrow();
  });

  it("accepts real candidate previews and a real run cancellation independently", () => {
    expect(parse({ ...answer, steps: [{ action: "preview_candidate", cardId, takeId: "take-a" }], proposal: null }).steps[0].action).toBe("preview_candidate");
    expect(parse({ ...answer, steps: [{ action: "cancel_run", runId: "run-a" }], proposal: null }).steps[0].action).toBe("cancel_run");
  });

  it.each([
    { ...answer, steps: [{ action: "select_card", cardId: project.shots[1].id }] },
    { ...answer, steps: [{ action: "open_project", projectId: "another-project" }] },
    { ...answer, steps: [{ action: "navigate", view: "home" }] },
    { ...answer, steps: [{ action: "cancel_run", runId: "run-a" }] },
    { ...answer, steps: [{ action: "prepare_script", text: "扩写第三场" }] },
    { ...answer, steps: [{ action: "open_delete", cardId }] },
    { ...answer, steps: [{ action: "prepare_draft", text: "新创意" }] },
    { ...answer, steps: [{ action: "prepare_draft", text: "创意一" }, { action: "prepare_draft", text: "创意二" }], proposal: null },
    { ...answer, steps: [{ action: "open_project", projectId: "another-project" }, { action: "open_progress" }], proposal: null },
    { ...answer, steps: [{ action: "open_project", projectId: "another-project" }, { action: "open_project", projectId: project.id }], proposal: null },
  ])("rejects multiple business targets or a mismatched second submission %#", (reply) => {
    expect(() => parse(reply)).toThrow();
  });

  it.each(["prepare_draft", "prepare_script", "cancel_run", "open_delete"] as const)("keeps issues from executing %s", (action) => {
    const step = action === "cancel_run" ? { action, runId: "run-a" } : action === "open_delete" ? { action, cardId } : { action, text: "内容" };
    expect(() => parse({ ...answer, proposal: null, steps: [step], issues: ["需要确认对象"] })).toThrow();
  });

  it("allows an issue to open a known object but never silently discards an accompanying proposal", () => {
    const issue = { ...answer, proposal: null, issues: ["缺少结尾设定"] };
    expect(parse(issue)).toEqual(issue);
    expect(() => parse({ ...answer, issues: ["缺少结尾设定"] })).toThrow();
  });

  it("allows homepage draft preparation without inventing a project", () => {
    const scope: XiaopaiContext = { page: "home", projects: [] };
    expect(parse({ reply: "草稿会放入创作框。", steps: [{ action: "prepare_draft", text: "海边来信" }], proposal: null, issues: [] }, scope).steps[0].action).toBe("prepare_draft");
    expect(() => parse(answer, scope)).toThrow();
  });

  it("refuses malformed JSON and oversized raw replies", () => {
    expect(() => parseXiaopaiReply("```json\n{}\n```", context)).toThrow();
    expect(() => parseXiaopaiReply("汉".repeat(43_000), context)).toThrow();
  });
});

describe("xiaopai frozen context fingerprint", () => {
  it("invalidates the selected shot prop basis without invalidating another shot", () => {
    const initial = structuredClone(context);
    initial.project!.shots[0].propReferenceBasis = "binding-P@1";
    const changed = structuredClone(initial);
    changed.project!.shots[0].propReferenceBasis = "binding-P@2";
    expect(xiaopaiFingerprint(changed)).not.toBe(xiaopaiFingerprint(initial));
    const secondId = project.shots[1].id;
    expect(xiaopaiFingerprint({ ...changed, selectedId: secondId })).toBe(xiaopaiFingerprint({ ...initial, selectedId: secondId }));
  });
  it("ignores chat, UI/page expansion, geometry and unrelated cards", () => {
    const moved = structuredClone(context);
    moved.page = "projects";
    moved.homeDraft = "首页草稿";
    moved.project!.shots[0].position = { x: 100, y: 200 };
    moved.project!.shots[0].messages = [{ role: "agent", text: "新回复" }];
    moved.project!.script.messages = [{ role: "user", text: "新增对话" }];
    moved.project!.shots[1].prompt = "无关卡改变";
    moved.project!.updatedAt = 999;
    expect(xiaopaiFingerprint(moved)).toBe(xiaopaiFingerprint(context));
  });

  it("includes the selected script once instead of spending the UTF-8 budget twice", () => {
    const selectedScript = { ...context, selectedId: project.script.id };
    expect(xiaopaiFingerprint(selectedScript).split(project.script.prompt)).toHaveLength(2);
  });

  it.each(["selected", "script", "character", "scene", "candidate", "run", "reference", "scope"])("invalidates a changed %s dependency", (kind) => {
    const changed = structuredClone(context);
    if (kind === "selected") changed.project!.shots[0].prompt = "新画面";
    if (kind === "script") changed.project!.script.prompt = "寄信者身份已揭晓";
    if (kind === "character") changed.project!.characters[0].prompt = "医生";
    if (kind === "scene") changed.project!.scenes[0].prompt = "顶层阁楼";
    if (kind === "candidate") changed.candidateIds![cardId].push("take-c");
    if (kind === "run") changed.runIds!.push("run-b");
    if (kind === "reference") changed.referenceIds = ["reference-asset-b"];
    if (kind === "scope") changed.selectedId = project.shots[1].id;
    expect(xiaopaiFingerprint(changed)).not.toBe(xiaopaiFingerprint(context));
  });

  it("expires a frozen generation proposal when an existing reference is replaced", () => {
    const original = { ...context, referenceIds: ["reference-asset-a", "reference-asset-b"] };
    const changed = { ...context, referenceIds: ["reference-asset-a", "reference-asset-c"] };
    expect(xiaopaiFingerprint(changed)).not.toBe(xiaopaiFingerprint(original));
  });
});

describe("xiaopai explicit shortcuts", () => {
  it.each(["打开剧本", "打开进度", "打开设置", "打开首页", "打开项目", "打开技能", "看看候选", "第三镜", "定位当前卡"])("resolves the listed exact command %s without a model", (command) => {
    const result = resolveXiaopaiCommand(command, context);
    expect(result?.steps).toHaveLength(1);
    expect(result?.proposal).toBeNull();
    expect(result?.issues).toEqual([]);
  });

  it("resolves current-card location to the exact selected id and never guesses an absent card", () => {
    expect(resolveXiaopaiCommand("定位当前卡", context)?.steps).toEqual([{ action: "select_card", cardId }]);
    const missing = resolveXiaopaiCommand("定位当前卡", { ...context, selectedId: "absent-card" });
    expect(missing).not.toBeNull();
    expect(missing?.steps).toEqual([]);
    expect(missing?.issues.length).toBeGreaterThan(0);
  });

  it("uses current non-poster shot order, rather than titles or total card count", () => {
    const mixed = structuredClone(context);
    mixed.project!.shots.unshift({ ...project.shots[0], id: "poster", kind: "poster" });
    mixed.project!.shots[2].title = "第三镜";
    expect(resolveXiaopaiCommand("第三镜", mixed)?.steps).toEqual([{ action: "select_card", cardId: project.shots[2].id }]);
    expect(resolveXiaopaiCommand("第十五镜", mixed)?.issues).not.toEqual([]);
  });

  it("only opens an exact title and asks about duplicate names", () => {
    expect(resolveXiaopaiCommand("打开雨夜来信", context)?.steps).toEqual([{ action: "open_project", projectId: project.id }]);
    const duplicates = { ...context, projects: [...context.projects, { id: "duplicate", title: project.title }] };
    expect(resolveXiaopaiCommand("打开雨夜来信", duplicates)?.issues).toEqual(["有多个同名项目。"]);
    expect(resolveXiaopaiCommand("打开那个上次做的雨夜项目", context)).toBeNull();
    expect(resolveXiaopaiCommand("第三镜改成下雨", context)).toBeNull();
    expect(resolveXiaopaiCommand("constructor", context)).toBeNull();
  });

  it("reports a missing project or card without guessing", () => {
    expect(resolveXiaopaiCommand("打开剧本", { page: "home", projects: [] })?.issues).toEqual(["请先打开一个项目。"]);
    expect(resolveXiaopaiCommand("看看候选", { ...context, selectedId: undefined })?.steps).toEqual([]);
  });
});

describe("xiaopai selected local poster text protocol", () => {
  it("accepts only the selected local text layer and preserves its full whitespace", () => {
    expect(parse(posterReply, posterContext)).toEqual(posterReply);
    expect(parse({ ...posterReply, steps: [{ action: "select_card", cardId }] }, posterContext).proposal).toEqual(posterProposal);
    // The editor can contain a newly created unsaved layer; its source is the
    // local selection, not the saved card's layout elements.
    expect(posterProject.shots[0].layout!.elements).toEqual([]);
    expect(posterContext.posterEditor!.selection!.text).toBe("  原文\n第二行  ");
    const selectedRatio = structuredClone(posterContext);
    selectedRatio.posterEditor!.selection!.ratio = "9:16";
    expect(parse(posterReply, selectedRatio).proposal).toEqual(posterProposal);
  });

  it("accepts four thousand complete text characters and rejects blank or longer replacements", () => {
    expect(parse({ ...posterReply, proposal: { ...posterProposal, text: "字".repeat(4000) } }, posterContext).proposal).toMatchObject({ text: "字".repeat(4000) });
    for (const text of ["", " \n\t ", "字".repeat(4001)]) expect(() => parse({ ...posterReply, proposal: { ...posterProposal, text } }, posterContext)).toThrow();
  });

  it.each([
    { style: "电影风" }, { fontSize: 48 }, { color: "#fff" }, { x: 20 }, { width: 200 },
    { prompt: "偷偷改卡描述" }, { title: "改卡标题" }, { ratio: "9:16" }, { revision: "local-session:4" },
    { otherLayer: { text: "同时写另一层" } },
  ])("rejects a second write payload or style field %#", (extra) => {
    expect(() => parse({ ...posterReply, proposal: { ...posterProposal, ...extra } }, posterContext)).toThrow();
  });

  it.each(["home", "non-poster", "other-selected-card", "editor-project", "editor-card", "source-project", "source-card", "source-layer", "revision", "missing-ratio", "missing-source-text", "no-selection", "no-editor"])("rejects incomplete or changed %s scope", (kind) => {
    const changed = structuredClone(posterContext);
    const editor = changed.posterEditor!;
    const source = editor.selection!;
    if (kind === "home") changed.page = "home";
    if (kind === "non-poster") changed.project!.shots[0].kind = undefined;
    if (kind === "other-selected-card") changed.selectedId = project.characters[0].id;
    if (kind === "editor-project") editor.projectId = "another-project";
    if (kind === "editor-card") editor.cardId = project.characters[0].id;
    if (kind === "source-project") source.projectId = "another-project";
    if (kind === "source-card") source.cardId = project.characters[0].id;
    if (kind === "source-layer") source.layerId = "another-layer";
    if (kind === "revision") editor.revision = "local-session:5";
    if (kind === "missing-ratio") delete (source as Partial<typeof source>).ratio;
    if (kind === "missing-source-text") delete (source as Partial<typeof source>).text;
    if (kind === "no-selection") editor.selection = null;
    if (kind === "no-editor") delete changed.posterEditor;
    expect(() => parse(posterReply, changed)).toThrow();
  });

  it.each([
    { action: "navigate", view: "settings" }, { action: "open_project", projectId: project.id },
    { action: "open_editor", cardId }, { action: "open_script" }, { action: "open_progress" },
    { action: "open_candidates", cardId }, { action: "preview_candidate", cardId, takeId: "take-a" },
    { action: "select_card", cardId: project.characters[0].id },
  ])("rejects companion steps that leave the frozen local layer %#", (step) => {
    expect(() => parse({ ...posterReply, steps: [step] }, posterContext)).toThrow();
  });

  it("does not fall back to editing card prompt or generating media inside the local editor", () => {
    for (const scope of [posterContext, { ...posterContext, posterEditor: { ...posterContext.posterEditor!, selection: null } }]) {
      expect(() => parse(answer, scope)).toThrow();
      expect(() => parse({ ...answer, proposal: { kind: "generate", cardId, count: 1 } }, scope)).toThrow();
    }
    expect(() => parse({ ...posterReply, issues: ["文字层范围未确定"] }, posterContext)).toThrow();
  });

  it("expires the frozen source after local text, selection, ratio, session or revision changes", () => {
    for (const kind of ["text", "layer", "ratio", "revision", "session", "selection", "closed"]) {
      const changed = structuredClone(posterContext);
      if (kind === "text") changed.posterEditor!.selection!.text += " ";
      if (kind === "layer") changed.posterEditor!.selection!.layerId = "subtitle";
      if (kind === "ratio") changed.posterEditor!.selection!.ratio = "9:16";
      if (kind === "revision") { changed.posterEditor!.revision = "local-session:5"; changed.posterEditor!.selection!.revision = "local-session:5"; }
      if (kind === "session") { changed.posterEditor!.revision = "new-session:4"; changed.posterEditor!.selection!.revision = "new-session:4"; }
      if (kind === "selection") changed.posterEditor!.selection = null;
      if (kind === "closed") delete changed.posterEditor;
      expect(xiaopaiFingerprint(changed)).not.toBe(xiaopaiFingerprint(posterContext));
    }
  });

  it("projects only the editor source contract and never serializes arbitrary layout or media data", () => {
    const changed = structuredClone(posterContext);
    Object.assign(changed.posterEditor!, { layout: { elements: [{ text: "UNRELATED-LAYOUT-SECRET" }] }, image: "PRIVATE-EDITOR-IMAGE" });
    Object.assign(changed.posterEditor!.selection!, { fontSize: 48, style: "PRIVATE-STYLE", image: "PRIVATE-SELECTION-IMAGE" });
    expect(xiaopaiFingerprint(changed)).toBe(xiaopaiFingerprint(posterContext));
    expect(JSON.parse(xiaopaiFingerprint(changed)).posterEditor).toEqual(posterContext.posterEditor);
  });
});
