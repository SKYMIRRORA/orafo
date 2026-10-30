import type { ChatTurn, ConversationEntry, ConversationHead, NodeAssistantSession, Project, ScriptStudioState } from "@/lib/studio";

const HISTORY_LIMIT = 20;
const HISTORY_CHARACTERS = 200_000;
const HEAD_LIMIT = 100;
/** Legacy project-embedded history projection limits. Server personal/node archives are separate. */
export const LEGACY_PROJECT_HISTORY_LIMITS = {
 topics: HISTORY_LIMIT,
 characters: HISTORY_CHARACTERS,
 messagesPerTopic: 40,
 charsPerMessage: 4000,
 heads: HEAD_LIMIT,
} as const;
type Metadata = Pick<ScriptStudioState, "conversationHistory" | "conversationHeads">;
export type ConversationSanitizeReport = {
 metadata: Metadata;
 /** Whole topics omitted by count or character budget (not per-message slices). */
 droppedTopics: number;
 truncated: boolean;
};

const identifier = (value: unknown): value is string => typeof value === "string" && value.length > 0 && value.length <= 200;
const timestamp = (value: unknown): number | undefined => typeof value === "number" && Number.isSafeInteger(value) && value > 0 && value <= 8_640_000_000_000_000 ? value : undefined;
const titleOf = (messages: ChatTurn[], fallback: string) => (messages.find(message => message.role === "user")?.text || fallback).trim().replace(/\s+/g, " ").slice(0, 80) || "未命名对话";
const byDate = (a: { updatedAt?: number }, b: { updatedAt?: number }) => (b.updatedAt ?? 0) - (a.updatedAt ?? 0);

function messagesOf(value: unknown): ChatTurn[] {
 if (!Array.isArray(value)) return [];
 return value.flatMap((item): ChatTurn[] => {
  if (typeof item === "string") return item.trim() ? [{ role: "user", text: item.slice(0, 4000) }] : [];
  if (!item || typeof item !== "object" || (item.role !== "user" && item.role !== "agent") || typeof item.text !== "string" || !item.text.trim()) return [];
  return [{ role: item.role, text: item.text.slice(0, 4000) }];
 }).slice(-40);
}

// This gate is shared by persistence, import and the interactive lifecycle.
// Whole topics are retained or dropped, so a size limit never cuts a reply in half.
export function reportSanitizeConversationMetadata(value: unknown, liveIds?: ReadonlySet<string>): ConversationSanitizeReport {
 if (!value || typeof value !== "object" || Array.isArray(value)) return { metadata: {}, droppedTopics: 0, truncated: false };
 const raw = value as Record<string, unknown>;
 const heads: Record<string, ConversationHead> = Object.create(null);
 const usedHeads = new Set<string>();
 if (raw.conversationHeads && typeof raw.conversationHeads === "object" && !Array.isArray(raw.conversationHeads)) {
  for (const [cardId, value] of Object.entries(raw.conversationHeads).slice(-HEAD_LIMIT)) {
   if (!identifier(cardId) || liveIds && !liveIds.has(cardId) || !value || typeof value !== "object" || Array.isArray(value)) continue;
   const head = value as Record<string, unknown>;
   if (!identifier(head.id) || usedHeads.has(head.id)) continue;
   usedHeads.add(head.id);
   const updatedAt = timestamp(head.updatedAt);
   heads[cardId] = { id: head.id, ...(updatedAt ? { updatedAt } : {}) };
  }
 }
 const candidates: ConversationEntry[] = [];
 if (Array.isArray(raw.conversationHistory)) {
  for (const value of raw.conversationHistory) {
   if (!value || typeof value !== "object" || Array.isArray(value)) continue;
   const entry = value as Record<string, unknown>;
   if (!identifier(entry.id) || !identifier(entry.cardId) || liveIds && !liveIds.has(entry.cardId)) continue;
   const messages = messagesOf(entry.messages);
   if (!messages.length) continue;
   const updatedAt = timestamp(entry.updatedAt);
   const fallback = typeof entry.title === "string" ? entry.title : "未命名对话";
   candidates.push({ id: entry.id, cardId: entry.cardId, title: titleOf(messages, fallback), messages, ...(updatedAt ? { updatedAt } : {}) });
  }
 }
 const seen = new Set<string>();
 const history: ConversationEntry[] = [];
 let characters = 0;
 let droppedTopics = 0;
 for (const entry of candidates.sort(byDate)) {
  if (seen.has(entry.id) || heads[entry.cardId]?.id === entry.id) continue;
  seen.add(entry.id);
  const size = entry.messages.reduce((count, message) => count + message.text.length, 0);
  if (history.length >= HISTORY_LIMIT || characters + size > HISTORY_CHARACTERS) {
   droppedTopics += 1;
   continue;
  }
  characters += size;
  history.push(entry);
 }
 const metadata: Metadata = { ...(history.length ? { conversationHistory: history } : {}), ...(Object.keys(heads).length ? { conversationHeads: heads } : {}) };
 return { metadata, droppedTopics, truncated: droppedTopics > 0 };
}

export function sanitizeConversationMetadata(value: unknown, liveIds?: ReadonlySet<string>): Metadata {
 return reportSanitizeConversationMetadata(value, liveIds).metadata;
}

export function remapConversationMetadata(studio: ScriptStudioState, ids: ReadonlyMap<string, string>): Metadata {
 const clean = sanitizeConversationMetadata(studio, new Set(ids.keys()));
 const topics = new Map<string, string>();
 const freshTopic = (id: string) => {
  if (!topics.has(id)) topics.set(id, crypto.randomUUID());
  return topics.get(id)!;
 };
 const conversationHistory = clean.conversationHistory?.map(entry => ({ ...entry, id: freshTopic(entry.id), cardId: ids.get(entry.cardId)!, messages: entry.messages.map(message => ({ ...message })) }));
 const conversationHeads = clean.conversationHeads && Object.fromEntries(Object.entries(clean.conversationHeads).map(([cardId, head]) => [ids.get(cardId)!, { ...head, id: freshTopic(head.id) }]));
 return { ...(conversationHistory?.length ? { conversationHistory } : {}), ...(conversationHeads && Object.keys(conversationHeads).length ? { conversationHeads } : {}) };
}

const cardsOf = (project: Project) => [project.script, ...project.characters, ...project.scenes, ...project.shots];
const metadataOf = (project: Project) => sanitizeConversationMetadata(project.script.scriptStudio, new Set(cardsOf(project).map(card => card.id)));
const studioOf = (project: Project): ScriptStudioState => project.script.scriptStudio ?? { mode: "general", section: "outline", issues: [] };

function activeMessages(project: Project, cardId: string): ChatTurn[] {
 if (cardId === project.script.id) return messagesOf(project.script.messages);
 const sessions = project.script.scriptStudio?.nodeSessions;
 return messagesOf(sessions && Object.hasOwn(sessions, cardId) ? sessions[cardId]?.messages : cardsOf(project).find(card => card.id === cardId)?.messages);
}

export function currentConversationId(project: Project, cardId: string): string {
 return metadataOf(project).conversationHeads?.[cardId]?.id ?? `current:${cardId}`;
}

export function listConversations(project: Project): ConversationEntry[] {
 const metadata = metadataOf(project);
 const active = cardsOf(project).flatMap(card => {
  const messages = activeMessages(project, card.id);
  if (!messages.length) return [];
  const head = metadata.conversationHeads?.[card.id];
  return [{ id: head?.id ?? `current:${card.id}`, cardId: card.id, title: titleOf(messages, card.title), messages, ...(head?.updatedAt ? { updatedAt: head.updatedAt } : {}) }];
 });
 const activeIds = new Set(active.map(entry => entry.id));
 return [...active, ...(metadata.conversationHistory ?? []).filter(entry => !activeIds.has(entry.id))].sort(byDate);
}

function withMetadata(project: Project, metadata: Metadata, now: number): Project {
 const { conversationHistory: _history, conversationHeads: _heads, ...studio } = studioOf(project);
 return { ...project, script: { ...project.script, scriptStudio: { ...studio, ...metadata } }, updatedAt: now };
}

function withMessages(project: Project, cardId: string, messages: ChatTurn[]): Project {
 const studio = studioOf(project);
 if (cardId === project.script.id) return { ...project, script: { ...project.script, messages, scriptStudio: { ...studio, issues: [] } } };
 const liveIds = new Set(cardsOf(project).map(card => card.id));
 const entries = Object.entries(studio.nodeSessions ?? {}).filter(([id]) => id !== cardId && liveIds.has(id));
 entries.push([cardId, { messages, issues: [] } satisfies NodeAssistantSession]);
 return { ...project, script: { ...project.script, scriptStudio: { ...studio, nodeSessions: Object.fromEntries(entries.slice(-HEAD_LIMIT)) } } };
}

export function touchConversation(project: Project, cardId: string, now = Date.now()): Project {
 if (!cardsOf(project).some(card => card.id === cardId)) return project;
 const metadata = metadataOf(project);
 const head = metadata.conversationHeads?.[cardId];
 return withMetadata(project, { ...metadata, conversationHeads: { ...metadata.conversationHeads, [cardId]: { id: head?.id ?? crypto.randomUUID(), ...(timestamp(now) ? { updatedAt: now } : {}) } } }, now);
}

export function startConversation(project: Project, cardId: string): Project {
 if (!cardsOf(project).some(card => card.id === cardId)) return project;
 const metadata = metadataOf(project);
 const current = listConversations(project).find(entry => entry.cardId === cardId && entry.id === currentConversationId(project, cardId));
 const conversationHeads = { ...metadata.conversationHeads, [cardId]: { id: crypto.randomUUID() } };
 const nextMetadata = sanitizeConversationMetadata({ conversationHeads, conversationHistory: [...(current ? [current] : []), ...(metadata.conversationHistory ?? [])] }, new Set(cardsOf(project).map(card => card.id)));
 return withMetadata(withMessages(project, cardId, []), nextMetadata, Date.now());
}

/**
 * Legacy project-embedded fork: archive the current head, then open a new head
 * whose messages are the prefix through a completed agent turn.
 * Not the design ConversationThread fork (no sourceThreadId / forkThroughSeq /
 * server personal|node API). throughCount is 1-based message length; the last
 * included message must be role "agent".
 */
export function forkConversationThrough(project: Project, cardId: string, throughCount: number): Project {
 if (!cardsOf(project).some(card => card.id === cardId)) return project;
 if (!Number.isSafeInteger(throughCount) || throughCount < 1) return project;
 const messages = activeMessages(project, cardId);
 if (throughCount > messages.length || messages[throughCount - 1]?.role !== "agent") return project;
 const metadata = metadataOf(project);
 const current = listConversations(project).find(entry => entry.cardId === cardId && entry.id === currentConversationId(project, cardId));
 const forked = messages.slice(0, throughCount).map(message => ({ ...message }));
 const conversationHeads = { ...metadata.conversationHeads, [cardId]: { id: crypto.randomUUID() } };
 const nextMetadata = sanitizeConversationMetadata({ conversationHeads, conversationHistory: [...(current ? [current] : []), ...(metadata.conversationHistory ?? [])] }, new Set(cardsOf(project).map(card => card.id)));
 return withMetadata(withMessages(project, cardId, forked), nextMetadata, Date.now());
}

export function resumeConversation(project: Project, entryId: string): Project {
 const metadata = metadataOf(project);
 const selected = metadata.conversationHistory?.find(entry => entry.id === entryId);
 if (!selected || currentConversationId(project, selected.cardId) === entryId) return project;
 const current = listConversations(project).find(entry => entry.cardId === selected.cardId && entry.id === currentConversationId(project, selected.cardId));
 const conversationHeads = { ...metadata.conversationHeads, [selected.cardId]: { id: selected.id, ...(selected.updatedAt ? { updatedAt: selected.updatedAt } : {}) } };
 const nextMetadata = sanitizeConversationMetadata({ conversationHeads, conversationHistory: [...(current ? [current] : []), ...(metadata.conversationHistory ?? []).filter(entry => entry.id !== entryId)] }, new Set(cardsOf(project).map(card => card.id)));
 return withMetadata(withMessages(project, selected.cardId, selected.messages), nextMetadata, Date.now());
}
