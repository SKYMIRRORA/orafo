import { findNode, normalizeMessages, type NodeAssistantSession, type Project } from "@/lib/studio";

export function workspaceSession(project: Project, cardId: string): NodeAssistantSession {
  const sessions = project.script.scriptStudio?.nodeSessions;
  const session = sessions && Object.hasOwn(sessions, cardId) ? sessions[cardId] : { messages: findNode(project, cardId)?.messages ?? [], issues: [] };
  return { ...session, messages: normalizeMessages(session.messages).slice(-40).map(message => ({ ...message, text: message.text.slice(0, 4000) })) };
}

// Node conversations share the script's existing persisted studio metadata.
// Descriptions stay plain text so every generation and editing path reads the same content.
export function withWorkspaceSession(project: Project, cardId: string, session: NodeAssistantSession): Project {
  const studio = project.script.scriptStudio ?? { mode: "general" as const, section: "outline", issues: [] };
  const liveIds = new Set([...project.characters, ...project.scenes, ...project.shots].map(card => card.id));
  const entries = Object.entries(studio.nodeSessions ?? {}).filter(([id]) => id !== cardId && liveIds.has(id));
  if (liveIds.has(cardId)) entries.push([cardId, session]);
  const nodeSessions = Object.fromEntries(entries.slice(-100));
  return { ...project, script: { ...project.script, scriptStudio: { ...studio, nodeSessions } }, updatedAt: Date.now() };
}

export function workspaceContext(project: Project, cardId: string): Project {
  const messages = workspaceSession(project, cardId).messages;
  const attach = <T extends { id: string }>(card: T): T => card.id === cardId ? { ...card, messages } : card;
  return { ...project, characters: project.characters.map(attach), scenes: project.scenes.map(attach), shots: project.shots.map(attach) };
}

export async function workspaceContextHash(fingerprint: string): Promise<string> {
  const bytes = new TextEncoder().encode(fingerprint);
  const digest = await crypto.subtle.digest("SHA-256", bytes);
  return Array.from(new Uint8Array(digest), byte => byte.toString(16).padStart(2, "0")).join("");
}
