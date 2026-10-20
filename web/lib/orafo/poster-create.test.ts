import { describe, expect, it } from "vitest";
import { createEntityCommand } from "./diff";
import { createProject } from "@/lib/studio";

describe("createProject posters", () => {
  it("emits a design entity without shot timing", () => {
    const project = createProject({ title: "海报", prompt: "雨夜橱窗", kind: "image", style: "电影写实", ratio: "1:1", count: 1 });
    const command = createEntityCommand(project, project.shots[0].id);
    expect(command).toMatchObject({
      type: "entity.create",
      payload: {
        type: "design",
        title: "主图",
        content: "雨夜橱窗",
        properties: { width: 1080, height: 1080, background: "#141414", elements: [] },
      },
    });
    expect(command?.payload.properties).not.toHaveProperty("durationSeconds");
    expect(command?.payload.properties).not.toHaveProperty("movement");
  });
});

describe("createProject film", () => {
  it("builds four empty four-second shots for a video and keeps the story cards", () => {
    const project = createProject({ title: "短片", prompt: "雨后街道", kind: "video", style: "电影写实", ratio: "16:9" });
    expect(project.shots).toHaveLength(4);
    expect(project.shots.map((shot) => shot.title)).toEqual(["01", "02", "03", "04"]);
    expect(project.shots.map((shot) => shot.prompt)).toEqual(["", "", "", ""]);
    expect(project.shots.map((shot) => shot.duration)).toEqual([4, 4, 4, 4]);
    expect(project.shots.map((shot) => shot.movement)).toEqual(["缓慢推进", "固定镜头", "横向移动", "缓慢拉远"]);
    expect(project.characters.map((card) => card.title)).toEqual(["人物 1", "人物 2"]);
    expect(project.scenes.map((card) => card.title)).toEqual(["场地 1", "场地 2"]);
    expect(project.script).toMatchObject({ title: "故事", prompt: "雨后街道" });
    expect(project).not.toHaveProperty("duration");
  });

  it("builds twelve empty five-second shots for a sixty-second story", () => {
    const project = createProject({ title: "故事", prompt: "一封信", kind: "agent", style: "电影写实", ratio: "16:9", duration: 60 });
    expect(project.shots).toHaveLength(12);
    expect(project.shots.every((shot) => shot.prompt === "" && shot.duration === 5)).toBe(true);
    expect(project.shots[0].prompt).toBe("");
    expect(project.script).toMatchObject({ title: "故事", prompt: "一封信" });
    expect(project.characters).toHaveLength(2);
    expect(project.scenes).toHaveLength(2);
  });

  it("keeps four poster cards when an image project is also given a duration", () => {
    const project = createProject({ title: "海报", prompt: "雨夜橱窗", kind: "image", style: "电影写实", ratio: "1:1", count: 4, duration: 60 });
    expect(project.shots).toHaveLength(4);
    expect(project.shots.map((shot) => shot.kind)).toEqual(["poster", "poster", "poster", "poster"]);
    expect(project.shots.map((shot) => shot.title)).toEqual(["主图", "内页 02", "内页 03", "内页 04"]);
    expect(project.shots.every((shot) => shot.prompt === "")).toBe(true);
  });
});
