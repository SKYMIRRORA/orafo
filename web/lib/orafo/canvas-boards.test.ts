import { describe, expect, it } from "vitest";
import { createProject, graphEdges, linkSequence, unlinkSequence } from "@/lib/studio";
import { dropBlankPlaceholder, scriptCardVisible } from "@/lib/orafo/canvas-start";
import { activeCanvasId, addCanvas, assignNodeCanvas, canvasBoards, deleteCanvas, nodeCanvasId, nodeOnCanvas, renameCanvas, selectCanvas } from "@/lib/orafo/canvas-boards";
import { readScriptContent, scriptContent } from "@/lib/orafo/script-content";

describe("a node added in front or behind stays connected", () => {
  it("draws one line from the earlier card to the later card and keeps it in the script", () => {
    const project = createProject({ title: "戏", prompt: "", kind: "image", style: "电影写实", ratio: "16:9", blank: true });
    const next = { ...project.shots[0], id: "later", title: "图片节点 2" };
    const both = { ...project, shots: [...project.shots, next] };
    const linked = linkSequence(both, project.shots[0].id, next.id);
    expect(graphEdges(linked).filter(edge => edge.from === project.shots[0].id && edge.to === next.id)).toHaveLength(1);
    expect(linkSequence(linked, project.shots[0].id, next.id)).toBe(linked);
    expect(graphEdges(linked).some(edge => edge.from === project.script.id && edge.to === project.shots[0].id)).toBe(true);
    const cut = unlinkSequence(linked, project.shots[0].id, next.id);
    expect(graphEdges(cut).some(edge => edge.from === project.shots[0].id && edge.to === next.id)).toBe(false);
    expect(graphEdges(cut).some(edge => edge.from === project.script.id && edge.to === project.shots[0].id)).toBe(true);
    expect(readScriptContent(scriptContent(linked.script)).scriptStudio?.sequence).toEqual([{ from: project.shots[0].id, to: next.id }]);
  });
});

describe("blank canvas does not reveal its backing cards", () => {
  it("drops the hidden placeholder shot and keeps an empty story off the board", () => {
    const blank = createProject({ title: "未命名项目", prompt: "", kind: "image", style: "电影写实", ratio: "16:9", blank: true });
    expect(blank.shots).toHaveLength(1);
    expect(scriptCardVisible(blank)).toBe(false);
    const opened = dropBlankPlaceholder(blank);
    expect(opened.shots).toEqual([]);
    expect(scriptCardVisible(opened)).toBe(true);
    const withCard = { ...opened, characters: [{ id: "girl", title: "人物 1", prompt: "", image: "", messages: [] }] };
    expect(scriptCardVisible(withCard)).toBe(false);
    expect(scriptCardVisible({ ...withCard, characters: [] })).toBe(true);
    expect(dropBlankPlaceholder(opened)).toBe(opened);
    const written = { ...blank, script: { ...blank.script, prompt: "夜里" } };
    expect(scriptCardVisible(written)).toBe(true);
    expect(dropBlankPlaceholder(written)).toBe(written);
  });
});

describe("canvas boards", () => {
  it("keeps existing nodes on the first canvas and new nodes on the one just added", () => {
    const project = createProject({ title: "戏", prompt: "夜", kind: "image", style: "电影写实", ratio: "16:9" });
    expect(canvasBoards(project)).toEqual([{ id: "canvas-1", name: "画布 1" }]);
    expect(nodeOnCanvas(project, project.shots[0].id)).toBe(true);
    expect(assignNodeCanvas(project, project.shots[0].id)).toBe(project);
    const added = addCanvas(project);
    expect(added).not.toBeNull();
    expect(canvasBoards(added!).map(board => board.name)).toEqual(["画布 1", "画布 2"]);
    expect(activeCanvasId(added!)).toBe(canvasBoards(added!)[1].id);
    expect(nodeOnCanvas(added!, project.shots[0].id)).toBe(false);
    const placed = assignNodeCanvas(added!, "new-image");
    expect(nodeOnCanvas(placed, "new-image")).toBe(true);
    expect(nodeCanvasId(added!, project.shots[0].id)).toBe("canvas-1");
    expect(nodeCanvasId(placed, "new-image")).toBe(canvasBoards(added!)[1].id);
    const back = selectCanvas(placed, "canvas-1");
    expect(nodeOnCanvas(back, project.shots[0].id)).toBe(true);
    expect(nodeOnCanvas(back, "new-image")).toBe(false);
    const restored = readScriptContent(scriptContent(back.script));
    expect(restored.scriptStudio?.boards?.map(board => board.name)).toEqual(["画布 1", "画布 2"]);
    expect(restored.scriptStudio?.boardNodes?.["new-image"]).toBe(canvasBoards(added!)[1].id);
  });
});

describe("rename and delete boards", () => {
  it("renames a board and refuses empty names", () => {
    const project = createProject({ title: "戏", prompt: "夜", kind: "image", style: "电影写实", ratio: "16:9" });
    const added = addCanvas(project)!;
    const second = canvasBoards(added)[1].id;
    expect(renameCanvas(added, second, "   ")).toBeNull();
    const renamed = renameCanvas(added, second, "  夜戏板  ");
    expect(renamed).not.toBeNull();
    expect(canvasBoards(renamed!).map(board => board.name)).toEqual(["画布 1", "夜戏板"]);
    expect(renameCanvas(renamed!, second, "夜戏板")).toBe(renamed);
  });

  it("deletes a board, remaps its nodes, and keeps at least one board", () => {
    const project = createProject({ title: "戏", prompt: "夜", kind: "image", style: "电影写实", ratio: "16:9" });
    expect(deleteCanvas(project, "canvas-1")).toBeNull();
    const added = addCanvas(project)!;
    const second = canvasBoards(added)[1].id;
    const placed = assignNodeCanvas(added, "night-shot");
    expect(nodeCanvasId(placed, "night-shot")).toBe(second);
    const gone = deleteCanvas(placed, second);
    expect(gone).not.toBeNull();
    expect(canvasBoards(gone!)).toEqual([{ id: "canvas-1", name: "画布 1" }]);
    expect(activeCanvasId(gone!)).toBe("canvas-1");
    expect(nodeCanvasId(gone!, "night-shot")).toBe("canvas-1");
    expect(deleteCanvas(gone!, "canvas-1")).toBeNull();
  });
});
