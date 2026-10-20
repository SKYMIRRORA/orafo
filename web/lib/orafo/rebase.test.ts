import { describe, expect, it } from "vitest";
import type { Project, Shot, StoryCard } from "@/lib/studio";
import { ids, posterIds, snapshotFixture, withPoster } from "./fixtures";
import { snapshotToProject } from "./mapping";
import { rebaseProject } from "./rebase";

const url = (assetId: string) => `/api/v1/assets/${assetId}/file`;
const added = "99999999-9999-4999-8999-999999999999";
const addedElsewhere = "99999999-9999-4999-8999-999999999998";

function setup() {
  const base = snapshotToProject(snapshotFixture()).project;
  return { base, target: structuredClone(base), remote: structuredClone(base) };
}
const shot = (project: Project, id: string) => project.shots.find((s) => s.id === id) as Shot;
const character = (project: Project, id: string) => project.characters.find((c) => c.id === id) as StoryCard;
const newShot = (id: string, title: string): Shot => ({ id, title, prompt: "", duration: 4, movement: "固定镜头", image: "", takeId: "", position: { x: 1, y: 1 }, characters: [], scenes: [] });

describe("rebaseProject", () => {
  it("keeps a locally edited spoken line when the remote changes duration", () => {
    const { base, target, remote } = setup();
    shot(target, ids.shot1).notes = "第二句";
    shot(remote, ids.shot1).duration = 8;
    expect(shot(rebaseProject(base, target, remote), ids.shot1)).toMatchObject({ notes: "第二句", duration: 8, prompt: shot(base, ids.shot1).prompt });
  });

  it("preserves a locally applied speaker identity and video adoption through an unrelated remote update", () => {
    const { base, target, remote } = setup();
    Object.assign(shot(target, ids.shot1), { notes: "跟着我。", dialogueSpeakerId: ids.char1, image: "", video: "/clip.mp4", takeId: ids.takeNew });
    shot(remote, ids.shot1).duration = 8;
    expect(shot(rebaseProject(base, target, remote), ids.shot1)).toMatchObject({ notes: "跟着我。", dialogueSpeakerId: ids.char1, duration: 8, image: "", video: "/clip.mp4", takeId: ids.takeNew });
  });

  it("keeps the edited prompt and takes every other field from the remote", () => {
    const { base, target, remote } = setup();
    shot(target, ids.shot1).prompt = "老人拆信，窗外下雨";
    Object.assign(shot(remote, ids.shot1), { title: "02 · 读信", duration: 8, movement: "拉远", position: { x: 5, y: 5 }, characters: [], scenes: [ids.scene] });
    character(remote, ids.char2).prompt = "蓝色制服";
    const merged = rebaseProject(base, target, remote);
    expect(shot(merged, ids.shot1)).toMatchObject({ prompt: "老人拆信，窗外下雨", title: "02 · 读信", duration: 8, movement: "拉远", position: { x: 5, y: 5 }, characters: [], scenes: [ids.scene] });
    expect(character(merged, ids.char2).prompt).toBe("蓝色制服");
  });

  it("takes the remote adoption when the editor did not touch it", () => {
    const { base, target, remote } = setup();
    shot(target, ids.shot1).prompt = "改了描述";
    Object.assign(shot(remote, ids.shot1), { takeId: ids.takeNew, image: url(ids.assetNew) });
    Object.assign(shot(remote, ids.shot2), { takeId: ids.takeOld, image: url(ids.assetOld) });
    const merged = rebaseProject(base, target, remote);
    expect(shot(merged, ids.shot1)).toMatchObject({ prompt: "改了描述", takeId: ids.takeNew, image: url(ids.assetNew) });
    expect(shot(merged, ids.shot2)).toMatchObject({ takeId: ids.takeOld, image: url(ids.assetOld) });
  });

  it("keeps the editor's value when both sides changed the same field", () => {
    const { base, target, remote } = setup();
    Object.assign(shot(target, ids.shot1), { title: "本机标题", takeId: "", image: "" });
    Object.assign(shot(remote, ids.shot1), { title: "别处标题", takeId: ids.takeNew, image: url(ids.assetNew) });
    expect(shot(rebaseProject(base, target, remote), ids.shot1)).toMatchObject({ title: "本机标题", takeId: "", image: "" });
  });

  it("merges project fields and workbook notes one by one", () => {
    const { base, target, remote } = setup();
    Object.assign(target, { title: "本机改名", ratio: "16:9", workbook: { ...target.workbook, film: "节奏放慢" } });
    Object.assign(remote, { title: "别处改名", style: "电影写实", favorite: false, workbook: { ...remote.workbook, design: "封面留白更多" } });
    const merged = rebaseProject(base, target, remote);
    expect(merged).toMatchObject({ title: "本机改名", ratio: "16:9", style: "电影写实", favorite: false, kind: "agent", prompt: "老人每天收到未来的信" });
    expect(merged.workbook).toEqual({ design: "封面留白更多", film: "节奏放慢", comic: "", method: "", typeface: "" });
  });

  it("keeps cards the editor added and shots added elsewhere", () => {
    const { base, target, remote } = setup();
    target.characters.push({ id: added, title: "船长", prompt: "", image: "", position: { x: 0, y: 0 } });
    remote.shots.push(newShot(addedElsewhere, "04 · 别处加的"));
    const merged = rebaseProject(base, target, remote);
    expect(merged.characters.map((c) => c.id)).toEqual([ids.char1, ids.char2, added]);
    expect(merged.shots.map((s) => s.id)).toEqual([ids.shot2, ids.shot1, ids.shot3, addedElsewhere]);
  });

  it("drops cards the editor deleted, and untouched cards deleted elsewhere", () => {
    const { base, target, remote } = setup();
    target.characters = target.characters.filter((c) => c.id !== ids.char2);
    character(remote, ids.char2).prompt = "别处改的";
    remote.scenes = [];
    const merged = rebaseProject(base, target, remote);
    expect(merged.characters.map((c) => c.id)).toEqual([ids.char1]);
    expect(merged.scenes).toEqual([]);
  });

  it("keeps a card the editor changed after it disappeared elsewhere", () => {
    const { base, target, remote } = setup();
    shot(target, ids.shot3).prompt = "补上回信的画面";
    remote.shots = remote.shots.filter((s) => s.id !== ids.shot3);
    expect(rebaseProject(base, target, remote).shots.find((s) => s.id === ids.shot3)?.prompt).toBe("补上回信的画面");
  });

  it("merges the story card only when the remote still has the same one", () => {
    const { base, target, remote } = setup();
    target.script = { ...target.script, prompt: "本机改的故事" };
    remote.script = { ...remote.script, id: added, prompt: "别处的故事" };
    expect(rebaseProject(base, target, remote).script).toMatchObject({ id: added, prompt: "别处的故事" });
    remote.script = { ...base.script, title: "别处改的标题" };
    expect(rebaseProject(base, target, remote).script).toMatchObject({ id: base.script.id, prompt: "本机改的故事", title: "别处改的标题" });
  });

  it("keeps pending local script conversation and studio edits while taking remote text", () => {
    const { base, target, remote } = setup();
    target.script.messages = [{ role: "user", text: "整理人物关系" }];
    target.script.scriptStudio = { mode: "screenwriter", section: "characters", issues: ["两人何时认识待确认"] };
    remote.script.prompt = "远端更新的正文";
    remote.script.title = "远端更新的标题";
    remote.script.messages = [{ role: "agent", text: "旧回复" }];
    const merged = rebaseProject(base, target, remote).script;
    expect(merged).toMatchObject({ prompt: "远端更新的正文", title: "远端更新的标题", messages: target.script.messages, scriptStudio: target.script.scriptStudio });
  });

  it("takes remote script conversation and studio when the editor only changed text", () => {
    const { base, target, remote } = setup();
    target.script.prompt = "本机正文";
    remote.script.messages = [{ role: "agent", text: "世界观已整理" }];
    remote.script.scriptStudio = { mode: "director", section: "scenes", issues: [] };
    expect(rebaseProject(base, target, remote).script).toMatchObject({ prompt: "本机正文", messages: remote.script.messages, scriptStudio: remote.script.scriptStudio });
  });

  it("keeps the editor's shot order and appends shots added elsewhere", () => {
    const { base, target, remote } = setup();
    target.shots = [shot(target, ids.shot1), shot(target, ids.shot3), shot(target, ids.shot2)];
    remote.shots = [...remote.shots.reverse(), newShot(addedElsewhere, "04 · 别处加的")];
    expect(rebaseProject(base, target, remote).shots.map((s) => s.id)).toEqual([ids.shot1, ids.shot3, ids.shot2, addedElsewhere]);
  });

  it("keeps a local poster text edit when the remote title changed", () => {
    const base = snapshotToProject(withPoster()).project;
    const target = structuredClone(base);
    const remote = structuredClone(base);
    target.shots.find((shot) => shot.id === posterIds.id)!.layout!.elements[0].text = "本机改的字";
    remote.shots.find((shot) => shot.id === posterIds.id)!.title = "别处标题";
    const merged = rebaseProject(base, target, remote).shots.find((shot) => shot.id === posterIds.id)!;
    expect(merged.title).toBe("别处标题");
    expect(merged.layout?.elements[0].text).toBe("本机改的字");
  });

  it("follows the remote shot order when the editor did not reorder", () => {
    const { base, target, remote } = setup();
    target.shots = [...target.shots.filter((s) => s.id !== ids.shot3), newShot(added, "04 · 本机加的")];
    remote.shots = [...remote.shots].reverse();
    expect(rebaseProject(base, target, remote).shots.map((s) => s.id)).toEqual([ids.shot1, ids.shot2, added]);
  });
});
