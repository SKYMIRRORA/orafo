import { describe, expect, it } from "vitest";
import { duplicateProject, parseImportedProject, type NodeAssistantSession, type Project } from "@/lib/studio";
import { canvasAssistantFingerprint } from "./canvas-assistant";
import { ids, snapshotFixture } from "./fixtures";
import { snapshotToProject } from "./mapping";
import { readScriptContent, scriptContent } from "./script-content";
import { withWorkspaceSession, workspaceContext, workspaceContextHash, workspaceSession } from "./workspace-sessions";

const makeProject = (): Project => {
  const project = snapshotToProject(snapshotFixture()).project;
  return {
    ...project,
    script: { ...project.script, messages: [{ role: "user", text: "保留全文" }], scriptStudio: { mode: "screenwriter", section: "characters", issues: ["第二集时间线待确认"] } },
    shots: project.shots.map(shot => shot.id === ids.shot1 ? { ...shot, characters: [ids.char1], scenes: [ids.scene], messages: [{ role: "user", text: "旧节点聊天" }] } : shot),
  };
};
const messages: NodeAssistantSession["messages"] = [{ role: "user", text: "修改这张卡片的光线" }, { role: "agent", text: "建议保留人物身份，改为窗边侧光。请审阅提案。" }];
const sourceHash = "a".repeat(64);
const session: NodeAssistantSession = { messages, issues: ["确认光线方向"], proposal: { title: "窗边来信", prompt: "老人坐在窗边拆信，柔和侧光照亮手中的信纸。", sourceHash } };
const fingerprint = (project: Project, cardId = ids.shot1) => canvasAssistantFingerprint(workspaceContext(project, cardId), cardId);

describe("workspace sessions", () => {
  it("uses legacy per-card messages until a persisted workspace session exists", () => {
    const project = makeProject();
    const before = structuredClone(project);
    expect(workspaceSession(project, ids.shot1)).toEqual({ messages: [{ role: "user", text: "旧节点聊天" }], issues: [] });
    expect(workspaceSession(project, ids.char2)).toEqual({ messages: [], issues: [] });
    expect(project).toEqual(before);
  });

  it("saves conversation and an unapplied proposal without changing node or script text", () => {
    const project = makeProject();
    const before = structuredClone(project);
    const saved = withWorkspaceSession(project, ids.shot1, session);
    expect(workspaceSession(saved, ids.shot1)).toEqual(session);
    expect(saved.shots).toEqual(before.shots);
    expect(saved.script).toMatchObject({ title: before.script.title, prompt: before.script.prompt, messages: before.script.messages });
    expect(saved.script.scriptStudio).toMatchObject({ mode: "screenwriter", section: "characters", issues: ["第二集时间线待确认"] });
    expect(project).toEqual(before);
  });

  it("retains independent sessions and fullscreen script settings when a node conversation changes", () => {
    const project = makeProject();
    const characterSession: NodeAssistantSession = { messages: [{ role: "user", text: "保留灰毛衣" }], issues: [] };
    const first = withWorkspaceSession(withWorkspaceSession(project, ids.shot1, session), ids.char1, characterSession);
    const replacement: NodeAssistantSession = { messages: [{ role: "user", text: "先讨论，不改文字" }], issues: [] };
    const second = withWorkspaceSession(first, ids.shot1, replacement);
    expect(workspaceSession(second, ids.shot1)).toEqual(replacement);
    expect(workspaceSession(second, ids.char1)).toEqual(characterSession);
    expect(workspaceSession(first, ids.shot1)).toEqual(session);
    expect(second.script.scriptStudio).toMatchObject({ mode: "screenwriter", section: "characters", issues: ["第二集时间线待确认"] });
    expect(second.script.messages).toEqual(project.script.messages);
    expect(second.script.prompt).toBe(project.script.prompt);
  });

  it("creates default studio settings while keeping an ordinary script intact", () => {
    const project = makeProject();
    delete project.script.scriptStudio;
    const saved = withWorkspaceSession(project, ids.scene, { messages, issues: [] });
    expect(saved.script.scriptStudio).toMatchObject({ mode: "general", section: "outline", issues: [] });
    expect(saved.script.prompt).toBe(project.script.prompt);
    expect(saved.script.messages).toEqual(project.script.messages);
  });

  it.each([ids.char1, ids.scene, ids.shot1])("injects only the selected node's persisted chat into model context: %s", (cardId) => {
    const project = withWorkspaceSession(makeProject(), cardId, { messages, issues: [] });
    const before = structuredClone(project);
    const contextual = workspaceContext(project, cardId);
    const cards = [contextual.script, ...contextual.characters, ...contextual.scenes, ...contextual.shots];
    const original = [project.script, ...project.characters, ...project.scenes, ...project.shots];
    expect(cards.find(card => card.id === cardId)?.messages).toEqual(messages);
    for (const card of cards.filter(card => card.id !== cardId)) expect(card).toEqual(original.find(previous => previous.id === card.id));
    expect(contextual.script).toEqual(project.script);
    expect(project).toEqual(before);
  });

  it("includes stored chat in the context fingerprint while leaving descriptions unchanged", () => {
    const project = makeProject();
    const saved = withWorkspaceSession(project, ids.shot1, { messages, issues: [] });
    // Session metadata by itself is not model context. The adapter must inject
    // it before either sending the request or checking a proposal's source.
    expect(canvasAssistantFingerprint(saved, ids.shot1)).toBe(canvasAssistantFingerprint(project, ids.shot1));
    expect(fingerprint(saved)).not.toBe(fingerprint(project));
    expect(JSON.parse(fingerprint(saved)).context.selected.recentMessages).toEqual(messages);
    expect(saved.shots.find(shot => shot.id === ids.shot1)?.prompt).toBe(project.shots.find(shot => shot.id === ids.shot1)?.prompt);
  });

  it("stores only a stable SHA-256 digest of the exact fingerprint", async () => {
    expect(await workspaceContextHash("abc")).toBe("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad");
    expect(await workspaceContextHash("")).toBe("e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855");
    const value = fingerprint(withWorkspaceSession(makeProject(), ids.shot1, session));
    const hash = await workspaceContextHash(value);
    expect(hash).toMatch(/^[a-f0-9]{64}$/);
    expect(await workspaceContextHash(value)).toBe(hash);
    expect(await workspaceContextHash("中文🙂")).not.toBe(await workspaceContextHash("中文"));
    expect(hash).not.toContain("窗边");
  });

  it("rejects stale source hashes after canon or linked context changes, while ignoring card movement", async () => {
    const project = withWorkspaceSession(makeProject(), ids.shot1, { messages, issues: [] });
    const hash = await workspaceContextHash(fingerprint(project));
    const changed: Project[] = [
      { ...project, script: { ...project.script, prompt: "新的故事正典" } },
      { ...project, characters: project.characters.map(card => card.id === ids.char1 ? { ...card, prompt: "黑发，穿红色夹克" } : card) },
      { ...project, scenes: project.scenes.map(card => card.id === ids.scene ? { ...card, prompt: "第二天清晨" } : card) },
      withWorkspaceSession(project, ids.shot1, { messages: [...messages, { role: "user", text: "保留原来的光线" }], issues: [] }),
    ];
    for (const next of changed) expect(await workspaceContextHash(fingerprint(next))).not.toBe(hash);
    const moved = { ...project, updatedAt: 100, shots: project.shots.map(shot => ({ ...shot, position: { x: 100, y: 200 } })) };
    expect(await workspaceContextHash(fingerprint(moved))).toBe(hash);
    const otherChat = withWorkspaceSession(project, ids.char2, { messages: [{ role: "user", text: "另一节点讨论" }], issues: [] });
    expect(await workspaceContextHash(fingerprint(otherChat))).toBe(hash);
  });

  it("round-trips multiple sessions, a proposal and fullscreen script state through script content", async () => {
    let project = withWorkspaceSession(withWorkspaceSession(makeProject(), ids.shot1, { messages, issues: [] }), ids.scene, { messages: [{ role: "user", text: "保留黄昏" }], issues: ["窗户朝向待确认"] });
    const hash = await workspaceContextHash(fingerprint(project));
    project = withWorkspaceSession(project, ids.shot1, { ...session, proposal: { ...session.proposal!, sourceHash: hash } });
    const stored = scriptContent(project.script);
    expect(typeof stored).toBe("string");
    const decoded = readScriptContent(stored);
    const restored = { ...project, script: { ...project.script, prompt: decoded.text, messages: decoded.messages, scriptStudio: decoded.scriptStudio } };
    expect(decoded.text).toBe(project.script.prompt);
    expect(decoded.messages).toEqual(project.script.messages);
    expect(decoded.scriptStudio).toEqual(project.script.scriptStudio);
    expect(workspaceSession(restored, ids.shot1)).toEqual(workspaceSession(project, ids.shot1));
    expect(workspaceSession(restored, ids.scene)).toEqual(workspaceSession(project, ids.scene));
    expect(await workspaceContextHash(fingerprint(restored))).toBe(hash);
    expect(workspaceSession(restored, ids.shot1).proposal?.sourceHash).toBe(hash);
  });

  it("holds a saved proposal as stale if its persisted conversation changes after reload", async () => {
    const project = withWorkspaceSession(makeProject(), ids.shot1, { messages, issues: [] });
    const hash = await workspaceContextHash(fingerprint(project));
    const saved = withWorkspaceSession(project, ids.shot1, { ...session, proposal: { ...session.proposal!, sourceHash: hash } });
    const decoded = readScriptContent(scriptContent(saved.script));
    const restored: Project = { ...saved, script: { ...saved.script, prompt: decoded.text, messages: decoded.messages, scriptStudio: decoded.scriptStudio } };
    const next = withWorkspaceSession(restored, ids.shot1, { ...workspaceSession(restored, ids.shot1), messages: [...messages, { role: "user", text: "现在先别改，我要换一个方向" }] });
    expect(await workspaceContextHash(fingerprint(next))).not.toBe(workspaceSession(next, ids.shot1).proposal?.sourceHash);
    expect(next.shots.find(shot => shot.id === ids.shot1)?.prompt).toBe(project.shots.find(shot => shot.id === ids.shot1)?.prompt);
  });

  it("retains valid long proposals across the same limits accepted by the assistant", () => {
    const project = makeProject();
    const longProposal = { title: "长".repeat(120), prompt: "字".repeat(24_000), sourceHash };
    const saved = withWorkspaceSession(project, ids.shot1, { messages, issues: [], proposal: longProposal });
    expect(readScriptContent(scriptContent(saved.script)).scriptStudio?.nodeSessions?.[ids.shot1].proposal).toEqual(longProposal);
    expect(saved.shots.find(shot => shot.id === ids.shot1)?.prompt).toBe(project.shots.find(shot => shot.id === ids.shot1)?.prompt);
  });

  it("ignores inherited session keys and safely decodes JSON containing a prototype key", () => {
    const project = makeProject();
    const inherited = { ...project, script: { ...project.script, scriptStudio: { ...project.script.scriptStudio!, nodeSessions: Object.create({ [ids.shot1]: session }) } } };
    expect(workspaceSession(inherited, ids.shot1)).toEqual({ messages: [{ role: "user", text: "旧节点聊天" }], issues: [] });
    const raw = JSON.parse(JSON.stringify({ format: "orafo-script-v1", text: "原稿", messages: [], studio: { mode: "general", section: "outline", issues: [], nodeSessions: { ["__proto__"]: session, [ids.shot1]: session } } }));
    const decoded = readScriptContent(raw);
    expect(decoded.scriptStudio?.nodeSessions?.[ids.shot1]).toEqual(session);
    expect(Object.hasOwn(decoded.scriptStudio?.nodeSessions ?? {}, "__proto__")).toBe(true);
    expect(Object.getPrototypeOf(decoded.scriptStudio?.nodeSessions)).toBeNull();
    expect(Object.getPrototypeOf({})).toBe(Object.prototype);
  });

  it.each(["duplicate", "import"] as const)("remaps node sessions to fresh UUIDs on project %s and discards proposals", (operation) => {
    const perNode: [string, NodeAssistantSession][] = [
      [ids.char1, { messages: [{ role: "user", text: "角色仍穿灰毛衣" }], issues: ["人物年龄待确认"], proposal: session.proposal }],
      [ids.scene, { messages: [{ role: "agent", text: "保留海边小屋与黄昏" }], issues: ["窗户朝向待确认"], proposal: session.proposal }],
      [ids.shot1, session],
    ];
    const project = perNode.reduce((next, [id, value]) => withWorkspaceSession(next, id, value), makeProject());
    const before = structuredClone(project);
    const copied = operation === "duplicate" ? duplicateProject(project) : parseImportedProject(JSON.stringify(project));
    expect(copied.id).not.toBe(project.id);
    expect(copied.script.id).not.toBe(project.script.id);
    expect(copied.script.scriptStudio).toMatchObject({ mode: "screenwriter", section: "characters", issues: ["第二集时间线待确认"] });
    const oldCards = [...project.characters, ...project.scenes, ...project.shots];
    const newCards = [...copied.characters, ...copied.scenes, ...copied.shots];
    const expectedKeys: string[] = [];
    for (const [id, value] of perNode) {
      const copiedCard = newCards[oldCards.findIndex(card => card.id === id)];
      expect(copiedCard.id).not.toBe(id);
      expect(copiedCard.id).toMatch(/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/);
      expectedKeys.push(copiedCard.id);
      expect(workspaceSession(copied, copiedCard.id)).toEqual({ messages: value.messages, issues: value.issues });
      expect(copied.script.scriptStudio?.nodeSessions).not.toHaveProperty(id);
    }
    expect(Object.keys(copied.script.scriptStudio?.nodeSessions ?? {}).sort()).toEqual(expectedKeys.sort());
    expect(project).toEqual(before);
  });

  it("normalizes legacy long messages before context hashing so persistence preserves the same fingerprint", async () => {
    const project = makeProject();
    const legacyMessages: NodeAssistantSession["messages"] = [
      ...Array.from({ length: 44 }, (_, index) => ({ role: "user" as const, text: `旧消息${index}` })),
      { role: "user", text: "问".repeat(4500) },
      { role: "agent", text: "答".repeat(5000) },
    ];
    const legacy = { ...project, shots: project.shots.map(shot => shot.id === ids.shot1 ? { ...shot, messages: legacyMessages } : shot) };
    const normalized = legacyMessages.slice(-40).map(message => ({ ...message, text: message.text.slice(0, 4000) }));
    expect(workspaceSession(legacy, ids.shot1).messages).toEqual(normalized);
    expect(workspaceContext(legacy, ids.shot1).shots.find(shot => shot.id === ids.shot1)?.messages).toEqual(normalized);
    const hash = await workspaceContextHash(fingerprint(legacy));
    const saved = withWorkspaceSession(legacy, ids.shot1, workspaceSession(legacy, ids.shot1));
    const decoded = readScriptContent(scriptContent(saved.script));
    const restored = { ...saved, script: { ...saved.script, prompt: decoded.text, messages: decoded.messages, scriptStudio: decoded.scriptStudio } };
    expect(workspaceSession(restored, ids.shot1).messages).toEqual(normalized);
    expect(await workspaceContextHash(fingerprint(restored))).toBe(hash);
    expect(legacy.shots.find(shot => shot.id === ids.shot1)?.messages).toEqual(legacyMessages);
  });
});
