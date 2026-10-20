import { describe, expect, it } from "vitest";
import { alignSelection, collectGraph, createProject, distributeSelection, facingAnchors, placeNodes, type Project } from "./studio";

function board() {
  const project = createProject({ title: "戏", prompt: "夜", kind: "video", style: "电影写实", ratio: "16:9", blank: true });
  const shot = project.shots[0];
  project.characters = [
    { id: "girl", title: "女孩", prompt: "", image: "", position: { x: 0, y: 0 }, messages: [] },
    { id: "boy", title: "男孩", prompt: "", image: "", position: { x: 300, y: 120 }, messages: [] },
  ];
  project.shots = [
    { ...shot, id: "shot-a", position: { x: 90, y: 400 } },
    { ...shot, id: "shot-b", position: { x: 600, y: 260 } },
  ];
  return project;
}

function node(project: Project, id: string) {
  const found = collectGraph(project).find(item => item.id === id);
  if (!found) throw new Error(`missing ${id}`);
  return found;
}

describe("canvas alignment", () => {
  it("aligns a selection against its own bounding box and leaves other cards alone", () => {
    const project = board();
    const before = node(project, "shot-b").position;
    const left = alignSelection(project, ["girl", "boy"], "left");
    expect(left).toMatchObject({ girl: { x: 0 }, boy: { x: 0, y: 120 } });
    expect(before).toEqual({ x: 600, y: 260 });

    const top = alignSelection(project, ["girl", "boy", "shot-a"], "top");
    expect(top.girl.y).toBe(0);
    expect(top.boy.y).toBe(0);
    expect(top["shot-a"].y).toBe(0);
    expect(top["shot-a"].x).toBe(90);
  });

  it("centres every card on the selection's shared middle", () => {
    const project = board();
    const girl = node(project, "girl");
    const shot = node(project, "shot-a");
    const centre = (Math.min(girl.position.x, shot.position.x) + Math.max(girl.position.x + girl.width, shot.position.x + shot.width)) / 2;
    const out = alignSelection(project, ["girl", "shot-a"], "center");
    expect(out.girl.x).toBe(Math.round(centre - girl.width / 2));
    expect(out["shot-a"].x).toBe(Math.round(centre - shot.width / 2));
    expect(out.girl.y).toBe(girl.position.y);
  });

  it("does nothing for a single card", () => {
    expect(alignSelection(board(), ["girl"], "left")).toEqual({});
    expect(distributeSelection(board(), ["girl", "boy"], "x")).toEqual({});
  });

  it("distributes three cards with equal gaps between the outer two", () => {
    const project = board();
    // Left to right: girl (0), boy (300), shot-a (1400) — a real gap to keep.
    project.shots = project.shots.map(shot => shot.id === "shot-a" ? { ...shot, position: { x: 1400, y: 400 } } : shot);
    const gaps = distributeSelection(project, ["girl", "boy", "shot-a"], "x");
    const filled = placeNodes(project, gaps);
    const order = ["girl", "boy", "shot-a"].map(id => node(filled, id)).sort((a, b) => a.position.x - b.position.x);
    expect(order.map(item => item.id)).toEqual(["girl", "boy", "shot-a"]);
    const firstGap = order[1].position.x - (order[0].position.x + order[0].width);
    const secondGap = order[2].position.x - (order[1].position.x + order[1].width);
    expect(Math.abs(firstGap - secondGap)).toBeLessThanOrEqual(1);
    expect(firstGap).toBeGreaterThan(0);
    expect(order[0].position.x).toBe(0);
    expect(order[2].position.x + order[2].width).toBe(1400 + node(project, "shot-a").width);
  });

  it("packs without overlapping when the selection is wider than its outer edges", () => {
    const project = board();
    // girl at 0 and shot-a at 90 are closer together than all three cards are wide.
    const expected = ["girl", "shot-a", "boy"];
    const filled = placeNodes(project, distributeSelection(project, expected, "x"));
    const order = expected.map(id => node(filled, id)).sort((a, b) => a.position.x - b.position.x);
    expect(order.map(item => item.id)).toEqual(expected);
    for (let index = 1; index < order.length; index += 1) {
      expect(order[index].position.x).toBeGreaterThanOrEqual(order[index - 1].position.x + order[index - 1].width);
    }
  });

  it("keeps the untouched axis", () => {
    const project = board();
    const before = node(project, "boy").position.y;
    const out = distributeSelection(project, ["girl", "boy", "shot-a"], "y");
    expect(out.girl.x).toBe(0);
    expect(out.boy.x).toBe(300);
    expect(node(project, "boy").position.y).toBe(before);
  });
});

describe("canvas edge anchors", () => {
  it("leaves on the side that faces the other card", () => {
    const project = board();
    const forward = facingAnchors(node(project, "girl"), node(project, "shot-b"));
    expect(forward.start.x).toBe(node(project, "girl").position.x + node(project, "girl").width);
    expect(forward.end.x).toBe(node(project, "shot-b").position.x);

    const backward = facingAnchors(node(project, "shot-b"), node(project, "girl"));
    expect(backward.start.x).toBe(node(project, "shot-b").position.x);
    expect(backward.end.x).toBe(node(project, "girl").position.x + node(project, "girl").width);
  });
});
