import { describe, expect, it } from "vitest";
import { createProject, type Mode, type Project } from "@/lib/studio";
import { isCanvasStart } from "@/lib/orafo/canvas-start";
import { boardId, ids, snapshotFixture } from "@/lib/orafo/fixtures";
import { snapshotToProject } from "@/lib/orafo/mapping";
import { readScriptContent, scriptContent } from "@/lib/orafo/script-content";

const blank = (kind: Mode = "image") => createProject({ title: "未命名项目", prompt: "", kind, style: "电影写实", ratio: "16:9", blank: true });

describe("blank canvas start", () => {
  it("marks both new-project branches without opting ordinary or old projects in", () => {
    for (const kind of ["image", "agent", "video", "audio"] as const) {
      const project = blank(kind);
      expect(project.script.scriptStudio).toEqual({ mode: "general", section: "outline", issues: [], canvasStarted: false });
      expect(isCanvasStart(project)).toBe(true);
      expect(isCanvasStart(createProject({ title: "普通项目", prompt: "", kind, style: "电影写实", ratio: "16:9" }))).toBe(false);
    }
    const old = blank();
    delete old.script.scriptStudio?.canvasStarted;
    expect(isCanvasStart(old)).toBe(false);
  });

  it("restores a stored blank poster with real entity IDs and normalized display fields", () => {
    const snapshot = snapshotFixture();
    snapshot.project.description = "";
    snapshot.brief.goal = "";
    snapshot.entities = [
      { id: ids.story, type: "text", title: "故事", content: scriptContent(blank().script), properties: { tags: ["orafo:story"] }, revision: 1 },
      { id: ids.shot1, type: "design", title: "主图", content: "", properties: { width: 1080, height: 1920, background: "#141414", elements: [] }, revision: 1 },
    ];
    snapshot.boardItems = [
      { id: boardId(ids.story), entityId: ids.story, x: 24, y: 24, revision: 1 },
      { id: boardId(ids.shot1), entityId: ids.shot1, x: 0, y: 200, revision: 1 },
    ];
    snapshot.relations = [];
    snapshot.takes = [];
    snapshot.assets = [];
    snapshot.clips = [];
    const project = snapshotToProject(snapshot).project;
    expect(project.shots[0]).toMatchObject({ id: ids.shot1, duration: 4, movement: "固定镜头", kind: "poster" });
    expect(isCanvasStart(project)).toBe(true);
    project.script.scriptStudio!.canvasStarted = true;
    const restored = readScriptContent(scriptContent(project.script));
    expect(restored.scriptStudio?.canvasStarted).toBe(true);
    expect(isCanvasStart({ ...project, script: { ...project.script, scriptStudio: restored.scriptStudio } })).toBe(false);
  });

  it.each<[string, (project: Project) => void]>([
    ["project brief", project => { project.prompt = "雨夜"; }],
    ["project cover", project => { project.cover = "/cover.png"; }],
    ["reference media", project => { project.references = [{ entityId: "ref", takeId: "take", assetId: "asset", url: "/ref.png" }]; }],
    ["script text", project => { project.script.prompt = "故事正文"; }],
    ["script media", project => { project.script.takeId = "take"; }],
    ["script conversation", project => { project.script.messages = [{ role: "user", text: "继续" }]; }],
    ["renamed script", project => { project.script.title = "人物小传"; }],
    ["moved script", project => { project.script.position = { x: 80, y: 24 }; }],
    ["pending script instruction", project => { project.script.scriptStudio!.pendingInstruction = "写大纲"; }],
    ["automatic image generation", project => { project.script.scriptStudio!.paintFirst = true; }],
    ["open script request", project => { project.script.scriptStudio!.reveal = true; }],
    ["script issues", project => { project.script.scriptStudio!.issues = ["请确认角色"]; }],
    ["node conversation", project => { project.script.scriptStudio!.nodeSessions = { [project.shots[0].id]: { messages: [{ role: "agent", text: "建议" }], issues: [] } }; }],
    ["node proposal", project => { project.script.scriptStudio!.nodeSessions = { [project.shots[0].id]: { messages: [], issues: [], proposal: { title: "海报", prompt: "雨夜", sourceHash: "a".repeat(64) } } }; }],
    ["character node", project => { project.characters = [{ id: "character", title: "人物 1", prompt: "", image: "" }]; }],
    ["scene node", project => { project.scenes = [{ id: "scene", title: "场地 1", prompt: "", image: "" }]; }],
    ["extra empty shot", project => { project.shots.push({ ...project.shots[0], id: "new" }); }],
    ["shot text", project => { project.shots[0].prompt = "镜头描述"; }],
    ["shot media", project => { project.shots[0].image = "/image.png"; }],
    ["recorded generation", project => { project.shots[0].generation = { model: "image", responseId: "response", requestId: "request", promptVersion: "v1", createdAt: 1, inputTokens: 0, outputTokens: 0 }; }],
    ["shot conversation", project => { project.shots[0].messages = [{ role: "user", text: "修改" }]; }],
    ["renamed shot", project => { project.shots[0].title = "海报"; }],
    ["shot notes", project => { project.shots[0].notes = "台词"; }],
    ["linked node", project => { project.shots[0].characters = ["character"]; }],
    ["moved shot", project => { project.shots[0].position = { x: 330, y: 200 }; }],
    ["changed duration", project => { project.shots[0].duration = 8; }],
    ["changed movement", project => { project.shots[0].movement = "横移"; }],
    ["workbook text", project => { project.workbook!.design = "版式说明"; }],
    ["poster layer", project => { project.shots[0].layout!.elements = [{ id: "text", type: "text", x: 0, y: 0, width: 100, height: 100, text: "标题" }]; }],
    ["alternate poster layer", project => { project.shots[0].layouts = { "1:1": { width: 1080, height: 1080, elements: [{ id: "rect", type: "rect", x: 0, y: 0, width: 100, height: 100 }] } }; }],
  ])("keeps %s visible even if a stale start flag remains", (_, edit) => {
    const project = blank();
    edit(project);
    expect(isCanvasStart(project)).toBe(false);
  });

  it("allows empty metadata and whitespace without changing the project", () => {
    const project = blank();
    project.prompt = " \n";
    project.script.scriptStudio!.nodeSessions = { [project.shots[0].id]: { messages: [], issues: [] } };
    const before = structuredClone(project);
    expect(isCanvasStart(project)).toBe(true);
    expect(project).toEqual(before);
  });
});
