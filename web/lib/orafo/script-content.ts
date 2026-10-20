import { normalizeMessages, type ChatTurn, type NodeAssistantSession, type StoryCard } from "@/lib/studio";
import { sanitizeConversationMetadata } from "./conversation-history";

const SCRIPT_FORMAT = "orafo-script-v1";
const MODES = new Set(["general", "screenwriter", "director"]);

type ScriptStudio = NonNullable<StoryCard["scriptStudio"]>;
type ScriptContent = { text: string; messages: ChatTurn[]; scriptStudio?: ScriptStudio };

export function plainText(value: unknown, depth = 0): string {
  if (depth > 6 || value == null) return "";
  if (typeof value === "string") return value;
  if (Array.isArray(value)) return value.map((item) => plainText(item, depth + 1)).filter(Boolean).join("\n");
  if (typeof value !== "object") return "";
  const record = value as Record<string, unknown>;
  if (typeof record.text === "string" && record.content == null) return record.text;
  if ("content" in record) return plainText(record.content, depth + 1);
  if (typeof record.richText === "string") return record.richText;
  return "";
}

function readStudio(value: unknown): ScriptStudio | undefined {
  if (!value || typeof value !== "object" || Array.isArray(value)) return undefined;
  const raw = value as Record<string, unknown>;
  if (typeof raw.mode !== "string" || !MODES.has(raw.mode) || typeof raw.section !== "string" || !Array.isArray(raw.issues)) return undefined;
  const nodeSessions: Record<string, NodeAssistantSession> = Object.create(null);
  if (raw.nodeSessions && typeof raw.nodeSessions === "object" && !Array.isArray(raw.nodeSessions)) {
    for (const [id, value] of Object.entries(raw.nodeSessions).slice(-100)) {
      if (!id || id.length > 200 || !value || typeof value !== "object" || Array.isArray(value)) continue;
      const session = value as Record<string, unknown>;
      const proposal = session.proposal as Record<string, unknown> | undefined;
      nodeSessions[id] = {
        messages: normalizeMessages(session.messages).slice(-40).map(message => ({ ...message, text: message.text.slice(0, 4000) })),
        issues: Array.isArray(session.issues) ? session.issues.filter((issue): issue is string => typeof issue === "string").slice(0, 20).map(issue => issue.slice(0, 500)) : [],
        ...(proposal && typeof proposal.title === "string" && proposal.title.trim() && proposal.title.length <= 120 && typeof proposal.prompt === "string" && proposal.prompt.trim() && proposal.prompt.length <= 24000 && typeof proposal.sourceHash === "string" && /^[a-f0-9]{64}$/.test(proposal.sourceHash)
          ? { proposal: { title: proposal.title, prompt: proposal.prompt, sourceHash: proposal.sourceHash } } : {}),
      };
    }
  }
  const task = raw.task === "original" || raw.task === "adaptation" ? raw.task : undefined;
  const pendingInstruction = typeof raw.pendingInstruction === "string" && raw.pendingInstruction.trim() && raw.pendingInstruction.length <= 4000 ? raw.pendingInstruction : undefined;
  return {
    mode: raw.mode as ScriptStudio["mode"],
    section: raw.section,
    issues: raw.issues.filter((issue): issue is string => typeof issue === "string"),
    ...(Object.keys(nodeSessions).length ? { nodeSessions } : {}),
    ...sanitizeConversationMetadata(raw),
    ...(task ? { task } : {}),
    ...(pendingInstruction ? { pendingInstruction } : {}),
    ...(raw.paintFirst === true ? { paintFirst: true } : {}),
    ...(raw.reveal === true ? { reveal: true } : {}),
    ...(typeof raw.canvasStarted === "boolean" ? { canvasStarted: raw.canvasStarted } : {}),
    ...(raw.onCanvas === true ? { onCanvas: true } : {}),
    ...readBoards(raw),
    ...readSequence(raw),
  };
}

function readSequence(raw: Record<string, unknown>): Pick<ScriptStudio, "sequence"> {
  if (!Array.isArray(raw.sequence)) return {};
  const sequence = raw.sequence.flatMap(item => {
    if (!item || typeof item !== "object" || Array.isArray(item)) return [];
    const row = item as Record<string, unknown>;
    const from = typeof row.from === "string" ? row.from.trim() : "";
    const to = typeof row.to === "string" ? row.to.trim() : "";
    if (!from || !to || from === to || from.length > 80 || to.length > 80) return [];
    return [{ from, to }];
  }).slice(0, 200);
  return sequence.length ? { sequence } : {};
}

function readBoards(raw: Record<string, unknown>): Pick<ScriptStudio, "boards" | "board" | "boardNodes"> {
  if (!Array.isArray(raw.boards)) return {};
  const boards = raw.boards.flatMap(item => {
    if (!item || typeof item !== "object" || Array.isArray(item)) return [];
    const row = item as Record<string, unknown>;
    const id = typeof row.id === "string" ? row.id.trim() : "";
    const name = typeof row.name === "string" ? row.name.trim() : "";
    if (!id || id.length > 80 || !name || name.length > 24) return [];
    return [{ id, name }];
  }).slice(0, 12);
  if (!boards.length) return {};
  const ids = new Set(boards.map(board => board.id));
  const board = typeof raw.board === "string" && ids.has(raw.board) ? raw.board : boards[0].id;
  const boardNodes: Record<string, string> = {};
  if (raw.boardNodes && typeof raw.boardNodes === "object" && !Array.isArray(raw.boardNodes)) {
    for (const [nodeId, canvasId] of Object.entries(raw.boardNodes).slice(0, 500)) {
      if (!nodeId || nodeId.length > 80 || typeof canvasId !== "string" || !ids.has(canvasId)) continue;
      boardNodes[nodeId] = canvasId;
    }
  }
  return { boards, board, ...(Object.keys(boardNodes).length ? { boardNodes } : {}) };
}

export function readScriptContent(content: unknown): ScriptContent {
  let value = content;
  if (typeof content === "string" && content.trimStart().startsWith("{")) {
    try { value = JSON.parse(content); } catch { /* Existing script text can contain an opening brace. */ }
  }
  if (value && typeof value === "object" && !Array.isArray(value)) {
    const raw = value as Record<string, unknown>;
    if (raw.format === SCRIPT_FORMAT && typeof raw.text === "string") {
      const scriptStudio = readStudio(raw.studio);
      return { text: raw.text, messages: normalizeMessages(raw.messages), ...(scriptStudio ? { scriptStudio } : {}) };
    }
  }
  return { text: plainText(content), messages: [] };
}

// The Go entity content column is text; the envelope stays a string at the API boundary.
export function scriptContent(card: StoryCard): unknown {
  const messages = normalizeMessages(card.messages);
  const studio = readStudio(card.scriptStudio);
  if (!messages.length && !studio) return card.prompt;
  return JSON.stringify({ format: SCRIPT_FORMAT, text: card.prompt, messages, ...(studio ? { studio } : {}) });
}
