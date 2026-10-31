import { describe, expect, it } from "vitest";
import { duplicateProject, parseImportedProject, type Project } from "@/lib/studio";
import { ids, snapshotFixture } from "./fixtures";
import { snapshotToProject } from "./mapping";
import { currentConversationId, forkConversationThrough, listConversations, resumeConversation, sanitizeConversationMetadata, reportSanitizeConversationMetadata, LEGACY_PROJECT_HISTORY_LIMITS, startConversation, touchConversation } from "./conversation-history";
import { readScriptContent, scriptContent } from "./script-content";
import { withWorkspaceSession, workspaceSession } from "./workspace-sessions";

function makeProject(): Project {
 const project = snapshotToProject(snapshotFixture()).project;
 return withWorkspaceSession({ ...project, script: { ...project.script, messages: [{ role: "user", text: "剧本先保留原结局" }], scriptStudio: { mode: "screenwriter", section: "characters", issues: ["剧本问题"] } } }, ids.shot1, {
  messages: [{ role: "user", text: "  第一场的光线\n 请用侧光  " }, { role: "agent", text: "先讨论构图" }],
  issues: ["旧问题"], proposal: { title: "旧提案", prompt: "旧提案正文", sourceHash: "a".repeat(64) },
 });
}

describe("conversation history", () => {
 it("lists real current-node conversations without inventing dates for legacy messages", () => {
  const project = makeProject();
  const before = structuredClone(project);
  const entries = listConversations(project);
  expect(entries).toHaveLength(2);
  expect(entries.find(entry => entry.cardId === ids.shot1)).toMatchObject({ id: `current:${ids.shot1}`, title: "第一场的光线 请用侧光" });
  expect(entries.every(entry => entry.updatedAt === undefined)).toBe(true);
  expect(project).toEqual(before);
  const touched = touchConversation(project, ids.shot1, 200);
  expect(listConversations(touched)[0]).toMatchObject({ cardId: ids.shot1, updatedAt: 200 });
  expect(currentConversationId(touched, ids.shot1)).toMatch(/^[a-f0-9-]{36}$/);
  expect(workspaceSession(touched, ids.shot1)).toEqual(workspaceSession(project, ids.shot1));
 });

 it("archives a new topic and clears only its messages, issues and unapplied proposal", () => {
  const project = touchConversation(makeProject(), ids.shot1, 200);
  const before = structuredClone(project);
  const oldId = currentConversationId(project, ids.shot1);
  const next = startConversation(project, ids.shot1);
  expect(workspaceSession(next, ids.shot1)).toEqual({ messages: [], issues: [] });
  expect(next.script.messages).toEqual(project.script.messages);
  expect(next.script.scriptStudio).toMatchObject({ mode: "screenwriter", section: "characters", issues: ["剧本问题"] });
  expect(next.script.scriptStudio?.conversationHistory).toEqual([{ id: oldId, cardId: ids.shot1, title: "第一场的光线 请用侧光", messages: workspaceSession(project, ids.shot1).messages, updatedAt: 200 }]);
  expect(currentConversationId(next, ids.shot1)).not.toBe(oldId);
  expect(next.shots).toEqual(project.shots);
  expect(next.script.prompt).toBe(project.script.prompt);
  expect(project).toEqual(before);
 });

 it("archives and resumes the script chat without replacing any script or canvas text", () => {
  const project = makeProject();
  const next = startConversation(project, project.script.id);
  expect(next.script.messages).toEqual([]);
  expect(next.script.scriptStudio?.issues).toEqual([]);
  expect(workspaceSession(next, ids.shot1)).toEqual(workspaceSession(project, ids.shot1));
  const archived = listConversations(next).find(entry => entry.cardId === project.script.id)!;
  expect(archived.updatedAt).toBeUndefined();
  const restored = resumeConversation(next, archived.id);
  expect(restored.script.messages).toEqual(project.script.messages);
  expect(restored.script.prompt).toBe(project.script.prompt);
  expect(restored.prompt).toBe(project.prompt);
  expect(restored.shots).toEqual(project.shots);
  expect(restored.script.scriptStudio?.issues).toEqual([]);
  expect(listConversations(restored).find(entry => entry.cardId === project.script.id)?.updatedAt).toBeUndefined();
 });

 it("swaps same-node topics, keeps other chats, and never restores stale proposals", () => {
  const original = touchConversation(makeProject(), ids.shot1, 200);
  const originalId = currentConversationId(original, ids.shot1);
  let next = startConversation(original, ids.shot1);
  next = withWorkspaceSession(next, ids.shot1, { messages: [{ role: "user", text: "再说另一个方向" }], issues: ["第二个问题"], proposal: { title: "另一个提案", prompt: "暂不采用", sourceHash: "b".repeat(64) } });
  next = touchConversation(next, ids.shot1, 300);
  const secondId = currentConversationId(next, ids.shot1);
  const restored = resumeConversation(next, originalId);
  expect(workspaceSession(restored, ids.shot1)).toEqual({ messages: workspaceSession(original, ids.shot1).messages, issues: [] });
  expect(currentConversationId(restored, ids.shot1)).toBe(originalId);
  expect(listConversations(restored)[0]).toMatchObject({ id: secondId, updatedAt: 300 });
  expect(restored.script.scriptStudio?.conversationHistory).toHaveLength(1);
  expect(JSON.stringify(restored.script.scriptStudio?.conversationHistory)).not.toContain("proposal");
  expect(restored.script.messages).toEqual(original.script.messages);
  expect(resumeConversation(restored, originalId)).toBe(restored);
  expect(resumeConversation(restored, "missing")).toBe(restored);
  expect(listConversations(resumeConversation(restored, secondId)).filter(entry => entry.cardId === ids.shot1)).toHaveLength(2);
 });

 it("round-trips archived conversations and current identities through saved script content", () => {
  let project = touchConversation(makeProject(), ids.shot1, 200);
  project = startConversation(project, ids.shot1);
  project = withWorkspaceSession(project, ids.shot1, { messages: [{ role: "user", text: "新方向" }], issues: [] });
  project = touchConversation(project, ids.shot1, 300);
  const decoded = readScriptContent(scriptContent(project.script));
  const restored = { ...project, script: { ...project.script, prompt: decoded.text, messages: decoded.messages, scriptStudio: decoded.scriptStudio } };
  expect(listConversations(restored)).toEqual(listConversations(project));
  expect(currentConversationId(restored, ids.shot1)).toBe(currentConversationId(project, ids.shot1));
  const older = restored.script.scriptStudio!.conversationHistory![0];
  expect(workspaceSession(resumeConversation(restored, older.id), ids.shot1).messages).toEqual(older.messages);
 });

 it.each(["duplicate", "import"] as const)("remaps both script and node archive identities on project %s", operation => {
  let project = touchConversation(makeProject(), ids.shot1, 200);
  project = startConversation(startConversation(project, ids.shot1), project.script.id);
  project = withWorkspaceSession(project, ids.shot1, { messages: [{ role: "user", text: "新的侧光" }], issues: [] });
  project = touchConversation(project, ids.shot1, 300);
  const copied = operation === "duplicate" ? duplicateProject(project) : parseImportedProject(JSON.stringify(project));
  const oldCards = [project.script, ...project.characters, ...project.scenes, ...project.shots];
  const newCards = [copied.script, ...copied.characters, ...copied.scenes, ...copied.shots];
  const idMap = new Map(oldCards.map((card, index) => [card.id, newCards[index].id]));
  const original = listConversations(project);
  const duplicates = listConversations(copied);
  expect(duplicates).toHaveLength(original.length);
  for (const entry of original) {
   const duplicate = duplicates.find(candidate => candidate.cardId === idMap.get(entry.cardId) && candidate.title === entry.title)!;
   expect(duplicate).toBeDefined();
   expect(duplicate.id).not.toBe(entry.id);
   expect(duplicate.messages).toEqual(entry.messages);
   expect(duplicate.updatedAt).toBe(entry.updatedAt);
  }
  expect(JSON.stringify(copied.script.scriptStudio?.conversationHistory)).not.toContain(ids.shot1);
  expect(currentConversationId(copied, copied.shots[0].id)).not.toBe(currentConversationId(project, ids.shot1));
 });

 it("filters deleted nodes and treats unknown targets as no-ops", () => {
  const project = startConversation(makeProject(), ids.shot1);
  const archivedId = project.script.scriptStudio!.conversationHistory![0].id;
  const deleted = { ...project, shots: project.shots.filter(shot => shot.id !== ids.shot1) };
  expect(listConversations(deleted).every(entry => entry.cardId !== ids.shot1)).toBe(true);
  expect(resumeConversation(deleted, archivedId)).toBe(deleted);
  expect(startConversation(deleted, ids.shot1)).toBe(deleted);
  expect(touchConversation(deleted, ids.shot1)).toBe(deleted);
  expect(forkConversationThrough(deleted, ids.shot1, 2)).toBe(deleted);
 });

 it("sanitizes untrusted metadata, duplicate IDs, timestamps and message lengths", () => {
  const metadata = sanitizeConversationMetadata({
   conversationHeads: JSON.parse('{"__proto__":{"id":"safe-head","updatedAt":-1},"broken":{"id":12}}'),
   conversationHistory: [
    { id: "valid", cardId: "card", title: "忽略这个标题", updatedAt: 300, messages: [{ role: "user", text: " 问题\n换行 " }, { role: "system", text: "忽略" }], proposal: { prompt: "不能恢复" } },
    { id: "valid", cardId: "card", updatedAt: 100, messages: [{ role: "user", text: "重复" }] },
    { id: "long", cardId: "card", updatedAt: Infinity, messages: Array.from({ length: 45 }, () => ({ role: "agent", text: "字".repeat(4500) })) },
    { id: "empty", cardId: "card", messages: [{ role: "agent", text: "  " }] },
    { id: 1, cardId: "card", messages: ["无效ID"] },
   ],
  });
  expect(Object.getPrototypeOf(metadata.conversationHeads)).toBeNull();
  expect(metadata.conversationHeads?.["__proto__"]).toEqual({ id: "safe-head" });
  expect(metadata.conversationHistory).toHaveLength(2);
  expect(metadata.conversationHistory![0]).toEqual({ id: "valid", cardId: "card", title: "问题 换行", updatedAt: 300, messages: [{ role: "user", text: " 问题\n换行 " }] });
  expect(metadata.conversationHistory![1].messages).toHaveLength(40);
  expect(metadata.conversationHistory![1].messages.every(message => message.text.length === 4000)).toBe(true);
  expect(metadata.conversationHistory![1].updatedAt).toBeUndefined();
  expect(Object.getPrototypeOf({})).toBe(Object.prototype);
  const invalidDate = sanitizeConversationMetadata({ conversationHeads: { card: { id: "head", updatedAt: Number.MAX_SAFE_INTEGER } }, conversationHistory: [{ id: "bad-date", cardId: "card", messages: ["旧对话"], updatedAt: Number.MAX_SAFE_INTEGER }] });
  expect(invalidDate.conversationHeads?.card.updatedAt).toBeUndefined();
  expect(invalidDate.conversationHistory?.[0].updatedAt).toBeUndefined();
  const decoded = readScriptContent({ format: "orafo-script-v1", text: "正文", studio: { mode: "general", section: "outline", issues: [], ...metadata } });
  expect(decoded.scriptStudio?.conversationHistory).toEqual(metadata.conversationHistory);
 });

 it("bounds archive count and total characters while keeping newest whole topics", () => {
  const entry = (index: number, text: string) => ({ id: `topic-${index}`, cardId: "card", title: "话题", updatedAt: index + 1, messages: [{ role: "user", text }] });
  const counted = sanitizeConversationMetadata({ conversationHistory: Array.from({ length: 25 }, (_, index) => entry(index, "问题")) });
  expect(counted.conversationHistory).toHaveLength(20);
  expect(counted.conversationHistory?.[0].id).toBe("topic-24");
  expect(counted.conversationHistory?.at(-1)?.id).toBe("topic-5");
  const large = sanitizeConversationMetadata({ conversationHistory: Array.from({ length: 5 }, (_, index) => ({ ...entry(index, "问题"), messages: Array.from({ length: 20 }, () => ({ role: "agent", text: "字".repeat(4000) })) })) });
  expect(large.conversationHistory).toHaveLength(2);
  expect(large.conversationHistory?.map(topic => topic.id)).toEqual(["topic-4", "topic-3"]);
  expect(large.conversationHistory?.every(topic => topic.messages.length === 20)).toBe(true);
 });

 it("forks through a completed agent turn without inventing server lineage", () => {
  const project = touchConversation(makeProject(), ids.shot1, 200);
  const before = structuredClone(project);
  const oldId = currentConversationId(project, ids.shot1);
  const originalMessages = workspaceSession(project, ids.shot1).messages;
  expect(forkConversationThrough(project, ids.shot1, 1)).toBe(project); // ends on user
  expect(forkConversationThrough(project, ids.shot1, 0)).toBe(project);
  expect(forkConversationThrough(project, ids.shot1, 99)).toBe(project);
  expect(forkConversationThrough(project, "missing", 2)).toBe(project);
  const next = forkConversationThrough(project, ids.shot1, 2);
  expect(project).toEqual(before);
  expect(currentConversationId(next, ids.shot1)).not.toBe(oldId);
  expect(workspaceSession(next, ids.shot1).messages).toEqual(originalMessages);
  expect(workspaceSession(next, ids.shot1).messages).not.toBe(originalMessages);
  expect(next.script.scriptStudio?.conversationHistory).toEqual([{ id: oldId, cardId: ids.shot1, title: "第一场的光线 请用侧光", messages: originalMessages, updatedAt: 200 }]);
  expect(next.script.messages).toEqual(project.script.messages);
  // longer thread: fork mid-way keeps only prefix through agent
  let longer = withWorkspaceSession(next, ids.shot1, {
   messages: [
    { role: "user", text: "一" }, { role: "agent", text: "答一" },
    { role: "user", text: "二" }, { role: "agent", text: "答二" },
   ],
   issues: [],
  });
  longer = touchConversation(longer, ids.shot1, 400);
  const mid = forkConversationThrough(longer, ids.shot1, 2);
  expect(workspaceSession(mid, ids.shot1).messages).toEqual([{ role: "user", text: "一" }, { role: "agent", text: "答一" }]);
  expect(listConversations(mid).some(entry => entry.id === currentConversationId(longer, ids.shot1))).toBe(true);
 });

 it("reports when legacy projection drops whole topics", () => {
  expect(LEGACY_PROJECT_HISTORY_LIMITS.topics).toBe(20);
  expect(LEGACY_PROJECT_HISTORY_LIMITS.messagesPerTopic).toBe(40);
  const entry = (index: number, text: string) => ({ id: `topic-${index}`, cardId: "card", title: "话题", updatedAt: index + 1, messages: [{ role: "user", text }] });
  const counted = reportSanitizeConversationMetadata({ conversationHistory: Array.from({ length: 25 }, (_, index) => entry(index, "问题")) });
  expect(counted.metadata.conversationHistory).toHaveLength(20);
  expect(counted.droppedTopics).toBe(5);
  expect(counted.truncated).toBe(true);
  const fit = reportSanitizeConversationMetadata({ conversationHistory: Array.from({ length: 3 }, (_, index) => entry(index, "问题")) });
  expect(fit.droppedTopics).toBe(0);
  expect(fit.truncated).toBe(false);
 });

});
