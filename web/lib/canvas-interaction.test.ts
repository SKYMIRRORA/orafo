import { describe, expect, it } from "vitest";
import { alignMove, createProject, linkRefusal, moveNode, placeNodes } from "./studio";

describe("canvas drag alignment", () => {
  it("pulls a group onto the nearest edge and leaves distant nodes alone", () => {
    const near = alignMove(
      [{ x: 0, y: 0, w: 100, h: 40 }],
      [{ x: 105, y: 0, w: 80, h: 40 }],
      8,
    );
    expect(near.dx).toBe(5);
    expect(near.dy).toBe(0);
    expect(near.guides.map(guide => guide.axis)).toEqual(["x", "y"]);

    const far = alignMove(
      [{ x: 0, y: 0, w: 100, h: 40 }],
      [{ x: 140, y: 90, w: 80, h: 40 }],
      8,
    );
    expect(far).toEqual({ dx: 0, dy: 0, guides: [] });
  });

  it("uses one delta for every node in the drag", () => {
    const aligned = alignMove(
      [{ x: 0, y: 0, w: 100, h: 40 }, { x: 200, y: 0, w: 100, h: 40 }],
      [{ x: 104, y: 0, w: 50, h: 40 }],
      8,
    );
    expect(aligned.dx).toBe(4);
    expect(aligned.dy).toBe(0);
    expect(aligned.guides.map(guide => guide.at)).toContain(104);
  });
});

describe("canvas links", () => {
  it("only accepts a character or scene meeting a shot", () => {
    const project = createProject({ title: "戏", prompt: "夜", kind: "video", style: "电影写实", ratio: "16:9", blank: true });
    const shot = project.shots[0];
    project.shots = [shot, { ...shot, id: "shot-b" }];
    project.characters = [{ id: "girl", title: "女孩", prompt: "", image: "", position: { x: 0, y: 0 }, messages: [] }];
    expect(linkRefusal(project, "girl", shot.id)).toBe("");
    expect(linkRefusal(project, shot.id, "shot-b")).toBe("两个分镜之间不连线");
    expect(linkRefusal(project, project.script.id, shot.id)).toBe("剧本不连线，把人物或场地拖到分镜上");
  });
});

describe("canvas placement", () => {
  it("keeps a released drag on its pixel and still snaps programmatic moves to the grid", () => {
    const project = createProject({ title: "戏", prompt: "夜", kind: "video", style: "电影写实", ratio: "16:9", blank: true });
    const id = project.shots[0].id;
    expect(placeNodes(project, { [id]: { x: 10, y: 22 } }).shots[0].position).toEqual({ x: 10, y: 22 });
    expect(moveNode(project, id, { x: 10, y: 22 }).shots[0].position).toEqual({ x: 16, y: 16 });
  });
});
