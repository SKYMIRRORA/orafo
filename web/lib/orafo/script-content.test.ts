import { describe, expect, it } from "vitest";
import type { StoryCard } from "@/lib/studio";
import { planCommands } from "./diff";
import { ids, snapshotFixture } from "./fixtures";
import { plainText, snapshotToProject } from "./mapping";
import { readScriptContent, scriptContent } from "./script-content";

const card = (): StoryCard => ({ id: ids.story, title: "故事", prompt: "一封来自未来的信", image: "", messages: [] });

describe("script content persistence", () => {
  it("keeps ordinary script text unchanged, including text that resembles JSON", () => {
    for (const text of ["旧剧本正文", "{未完成的对白", '{"text":"用户写的 JSON"}', '{"format":"other","text":"不应解码"}']) {
      expect(readScriptContent(text)).toEqual({ text, messages: [] });
      expect(scriptContent({ ...card(), prompt: text })).toBe(text);
    }
    expect(readScriptContent({ content: [{ text: "旧富文本" }, { text: "下一段" }] })).toEqual({ text: "旧富文本\n下一段", messages: [] });
  });

  it("round-trips conversation and studio settings through a text-column envelope", () => {
    const script: StoryCard = {
      ...card(),
      messages: [{ role: "user", text: "先写人物小传" }, { role: "agent", text: "人物动机与冲突已补入大纲。" }],
      scriptStudio: { mode: "screenwriter", section: "characters", issues: ["第二集的时间线需要确认"] },
    };
    const content = scriptContent(script);
    expect(typeof content).toBe("string");
    expect(JSON.parse(content as string)).toMatchObject({ format: "orafo-script-v1", text: script.prompt });
    expect(readScriptContent(content)).toEqual({ text: script.prompt, messages: script.messages, scriptStudio: script.scriptStudio });
  });

  it("preserves explicit canvas-start booleans without opting old or malformed metadata in", () => {
    for (const canvasStarted of [false, true]) {
      const script: StoryCard = { ...card(), prompt: "", scriptStudio: { mode: "general", section: "outline", issues: [], canvasStarted } };
      expect(readScriptContent(scriptContent(script)).scriptStudio).toEqual(script.scriptStudio);
    }
    for (const canvasStarted of [undefined, null, 0, 1, "false", "true", {}, []]) {
      const restored = readScriptContent({ format: "orafo-script-v1", text: "", studio: { mode: "general", section: "outline", issues: [], canvasStarted } });
      expect(restored.scriptStudio).toEqual({ mode: "general", section: "outline", issues: [] });
      expect(Object.hasOwn(restored.scriptStudio!, "canvasStarted")).toBe(false);
    }
  });

  it("persists leaving the canvas start through the ordinary story update command", () => {
    const snapshot = snapshotFixture();
    const script: StoryCard = { ...card(), prompt: "", scriptStudio: { mode: "general", section: "outline", issues: [], canvasStarted: false } };
    snapshot.entities.find(entity => entity.id === ids.story)!.content = scriptContent(script);
    const { project: before, index } = snapshotToProject(snapshot);
    const after = structuredClone(before);
    after.script.scriptStudio!.canvasStarted = true;
    const commands = planCommands(before, after, index);
    expect(commands).toHaveLength(1);
    expect(commands[0]).toMatchObject({ type: "entity.update", payload: { id: ids.story } });
    snapshot.entities.find(entity => entity.id === ids.story)!.content = commands[0].payload.content;
    expect(snapshotToProject(snapshot).project.script.scriptStudio?.canvasStarted).toBe(true);
  });

  it("drops malformed transcript entries and studio values without losing the script", () => {
    const content = JSON.stringify({ format: "orafo-script-v1", text: "正文", messages: [{ role: "system", text: "忽略" }, { role: "user", text: " " }, { role: "agent", text: "保留" }, { role: "user", text: 3 }], studio: { mode: "unknown", section: "outline", issues: [] } });
    expect(readScriptContent(content)).toEqual({ text: "正文", messages: [{ role: "agent", text: "保留" }] });
    expect(readScriptContent({ format: "orafo-script-v1", text: "正文", studio: { mode: "director", section: "shots", issues: ["需要转场", 3] } }).scriptStudio?.issues).toEqual(["需要转场"]);
    const taskScript: StoryCard = { ...card(), scriptStudio: { mode: "screenwriter", section: "outline", issues: [], task: "adaptation", pendingInstruction: "请写", paintFirst: true, reveal: true } };
    expect(readScriptContent(scriptContent(taskScript)).scriptStudio).toEqual(taskScript.scriptStudio);
    expect(readScriptContent({ format: "orafo-script-v1", text: "正文", studio: { mode: "screenwriter", section: "outline", issues: [], task: "other", pendingInstruction: " ", paintFirst: false } }).scriptStudio).toEqual({ mode: "screenwriter", section: "outline", issues: [] });
  });

  it("restores only the story card's envelope when loading a snapshot", () => {
    const snapshot = snapshotFixture();
    const script: StoryCard = { ...card(), messages: [{ role: "user", text: "把主题放在亲情上" }], scriptStudio: { mode: "general", section: "overview", issues: [] } };
    const content = scriptContent(script);
    snapshot.entities.find((entity) => entity.id === ids.story)!.content = content;
    snapshot.entities.find((entity) => entity.id === ids.char1)!.content = content;
    const restored = snapshotToProject(snapshot).project;
    expect(restored.script).toMatchObject({ prompt: script.prompt, messages: script.messages, scriptStudio: script.scriptStudio });
    expect(restored.characters[0]).toMatchObject({ prompt: content, messages: [] });
    expect(plainText(content)).toBe(content);
  });

  it("continues saving a restored conversation when the script text changes", () => {
    const snapshot = snapshotFixture();
    const script: StoryCard = { ...card(), messages: [{ role: "user", text: "补全结尾" }], scriptStudio: { mode: "screenwriter", section: "episodes", issues: [] } };
    snapshot.entities.find((entity) => entity.id === ids.story)!.content = scriptContent(script);
    const { project: before, index } = snapshotToProject(snapshot);
    const after = structuredClone(before);
    after.script.prompt = "新的结尾";
    const commands = planCommands(before, after, index);
    expect(commands).toHaveLength(1);
    snapshot.entities.find((entity) => entity.id === ids.story)!.content = commands[0].payload.content;
    const restored = snapshotToProject(snapshot).project.script;
    expect(restored).toMatchObject({ prompt: "新的结尾", messages: script.messages, scriptStudio: script.scriptStudio });
    expect(planCommands(snapshotToProject(snapshot).project, structuredClone(snapshotToProject(snapshot).project), snapshotToProject(snapshot).index)).toEqual([]);
  });
});
