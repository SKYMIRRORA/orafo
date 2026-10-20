import { describe, expect, it } from "vitest";
import { captureNodeClipboard, collectGraph, createProject, pasteNodeClipboard, removeNodes, type Project } from "./studio";
import type { FilmContinuity, FilmShotContinuity } from "./orafo/film-continuity";

function board(): Project {
  const project = createProject({ title: "戏", prompt: "夜", kind: "video", style: "电影写实", ratio: "16:9", blank: true });
  project.characters = [{
    id: "girl",
    title: "女孩",
    prompt: "短发，灰外套",
    image: "https://example.test/girl.png",
    takeId: "take-girl",
    position: { x: 0, y: 0 },
    messages: [{ role: "user", text: "记住她的外套" }],
    filmContinuity: {
      schemaVersion: 1, kind: "character", visualStyle: "电影写实",
      identity: "同一女孩", silhouette: "瘦高", face: "圆脸", palette: "灰", clothing: "外套", distinctiveFeatures: ["短发"],
    },
  }];
  project.scenes = [{ id: "gate", title: "门廊", prompt: "雨夜的门", image: "", position: { x: 0, y: 200 }, messages: [] }];
  const actors = [{ actorId: "girl", position: "门左", pose: "站着", facing: "向右" }];
  const continuity: FilmShotContinuity = {
    schemaVersion: 1, kind: "shot", visualStyle: "电影写实", sceneId: "gate",
    startState: { actors, fixtures: [] },
    endState: { actors: structuredClone(actors), fixtures: [] },
    action: { actorId: "girl", verb: "停下", hand: "left", phase: "hold" },
    camera: { framing: "中景", movement: "固定" },
    screenDirection: "由左向右",
    timeJump: false,
  };
  project.shots = [
    {
      ...project.shots[0],
      id: "shot-a",
      title: "01",
      prompt: "她停在门前",
      image: "https://example.test/shot.png",
      video: "https://example.test/shot.mp4",
      takeId: "take-shot",
      position: { x: 320, y: 64 },
      characters: ["girl"],
      scenes: ["gate"],
      notes: "别回头",
      dialogueSpeakerId: "girl",
      filmContinuity: continuity,
      messages: [],
    },
    { ...project.shots[0], id: "shot-b", title: "02", prompt: "灯亮了", image: "", position: { x: 640, y: 64 }, messages: [] },
  ];
  return project;
}

function placed(project: Project, id: string) {
  return collectGraph(project).find(node => node.id === id);
}

describe("node clipboard", () => {
  it("copies the selection without the story card and pastes a new group one step away", () => {
    const project = board();
    const clipboard = captureNodeClipboard(project, [project.script.id, "girl", "shot-a", "missing"]);
    expect(clipboard?.items.map(item => item.sourceId)).toEqual(["girl", "shot-a"]);
    expect(clipboard?.pastes).toBe(0);

    const pasted = pasteNodeClipboard(project, clipboard!);
    expect(pasted.created).toHaveLength(2);
    expect(pasted.clipboard.pastes).toBe(1);
    expect(project.characters).toHaveLength(1);
    expect(project.shots).toHaveLength(2);

    const girl = pasted.project.characters.find(card => card.id === pasted.created[0]);
    const shot = pasted.project.shots.find(card => card.id === pasted.created[1]);
    expect(girl).toMatchObject({ title: "女孩 副本", prompt: "短发，灰外套", image: "" });
    expect(girl?.takeId).toBeUndefined();
    expect(girl?.messages).toEqual([{ role: "user", text: "记住她的外套" }]);
    expect(shot).toMatchObject({ title: "01 副本", prompt: "她停在门前", image: "", notes: "别回头", characters: [girl?.id], scenes: ["gate"], dialogueSpeakerId: girl?.id });
    expect(shot?.video).toBeUndefined();
    expect(shot?.takeId).toBeUndefined();
    expect(shot?.filmContinuity?.kind).toBe("shot");
    if (shot?.filmContinuity?.kind === "shot") {
      expect(shot.filmContinuity.sceneId).toBe("gate");
      expect(shot.filmContinuity.action.actorId).toBe(girl?.id);
    }
    const originGirl = placed(project, "girl")!;
    const originShot = placed(project, "shot-a")!;
    const copyGirl = placed(pasted.project, pasted.created[0])!;
    const copyShot = placed(pasted.project, pasted.created[1])!;
    expect(copyGirl.position).toEqual({ x: originGirl.position.x + 48, y: originGirl.position.y + 48 });
    expect(copyShot.position.x - copyGirl.position.x).toBe(originShot.position.x - originGirl.position.x);
    expect(copyShot.position.y - copyGirl.position.y).toBe(originShot.position.y - originGirl.position.y);
  });

  it("steps a second paste further and does not stack the copy suffix", () => {
    const project = board();
    const clipboard = captureNodeClipboard(project, ["shot-b"])!;
    const first = pasteNodeClipboard(project, clipboard);
    const second = pasteNodeClipboard(first.project, first.clipboard);
    const titles = second.project.shots.filter(shot => shot.id !== "shot-a" && shot.id !== "shot-b").map(shot => shot.title);
    expect(titles).toEqual(["02 副本", "02 副本"]);
    const latest = placed(second.project, second.created[0])!;
    expect(latest.position).toEqual({ x: 640 + 96, y: 64 + 96 });
  });

  it("keeps a shot linked to the original character when that character was not copied", () => {
    const project = board();
    const pasted = pasteNodeClipboard(project, captureNodeClipboard(project, ["shot-a"])!);
    expect(pasted.project.shots.at(-1)?.characters).toEqual(["girl"]);
    expect(pasted.project.shots.at(-1)?.dialogueSpeakerId).toBe("girl");
  });

  it("drops a link whose card is gone, and drops continuity that cannot be read", () => {
    const project = board();
    const clipboard = captureNodeClipboard(project, ["shot-a"])!;
    project.characters = [];
    const pasted = pasteNodeClipboard(project, clipboard);
    const shot = pasted.project.shots.at(-1);
    expect(shot?.characters).toEqual([]);
    expect(shot?.dialogueSpeakerId).toBeNull();

    const broken = captureNodeClipboard(project, ["gate"])!;
    const scene = broken.items[0];
    if (scene.kind === "scene") scene.filmContinuity = { kind: "scene" } as FilmContinuity;
    const again = pasteNodeClipboard(project, broken);
    expect(again.project.scenes.at(-1)?.filmContinuity).toBeUndefined();
  });

  it("remaps a copied scene inside the shot continuity", () => {
    const project = board();
    const pasted = pasteNodeClipboard(project, captureNodeClipboard(project, ["gate", "shot-a"])!);
    const sceneId = pasted.created[0];
    const shot = pasted.project.shots.find(card => card.id === pasted.created[1]);
    expect(shot?.scenes).toEqual([sceneId]);
    if (shot?.filmContinuity?.kind === "shot") expect(shot.filmContinuity.sceneId).toBe(sceneId);
  });

  it("places the group’s top-left on a chosen point and copies a poster layout without its picture", () => {
    const project = board();
    project.shots[0] = {
      ...project.shots[0],
      kind: "poster",
      layout: { width: 100, height: 80, elements: [{ id: "line", type: "text", x: 0, y: 0, width: 40, height: 20, text: "夜" }] },
    };
    const clipboard = captureNodeClipboard(project, ["shot-a"])!;
    project.shots[0].layout = { width: 100, height: 80, elements: [] };
    const pasted = pasteNodeClipboard(project, clipboard, { x: 160, y: 80 });
    const shot = pasted.project.shots.at(-1);
    expect(placed(pasted.project, pasted.created[0])?.position).toEqual({ x: 160, y: 80 });
    expect(shot?.kind).toBe("poster");
    expect(shot?.image).toBe("");
    expect(shot?.layout?.elements).toEqual([expect.objectContaining({ text: "夜" })]);
  });
});

describe("batch delete", () => {
  it("removes every selected card except the story, including the last shot", () => {
    const project = board();
    const next = removeNodes(project, [project.script.id, "girl", "gate", "shot-a", "shot-b"]);
    expect(next.script.id).toBe(project.script.id);
    expect(next.characters).toEqual([]);
    expect(next.scenes).toEqual([]);
    expect(next.shots).toEqual([]);
    expect(removeNodes(next, [project.script.id])).toBe(next);
  });
});
