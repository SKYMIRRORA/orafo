import { api, OrafoApiError, type Http } from './http';
import type { GenerationQuote } from './generation-quote';
import { onSessionScope } from './session-scope';
import { writeProtected } from './cache/protected-storage';
import { HistorySearchError, normalizeHistorySearch, historySearchURL, verifyHistorySearchEcho } from './history-search';
import { memberToolRegistered, loadRegisteredMemberTools } from './member-tools';
import { conversationIsMemberBound, personalPrivateMutationRefused } from './personal-member-boundary';
import { parseDeletionMarkerHonesty, pendingDeletionMarkerHonesty, type PersonalDeletionMarkerHonesty } from './personal-deletion-marker';
import { shouldApplyActiveChatReply } from './active-chat-reply-isolation';

export type PersonalConversation = { id: string; title: string; revision: number; createdAt: string; updatedAt: string; personaId?: string };
export type PersonalRun = {
  id: string; state: string; planRevision: number; revision?: number; step?: number; control?: string;
  scope: { projectId?: string; branchId?: string; objectIds?: string[] }; reason?: string;
  personalAgent?: { projectId?: string; branchId?: string; targetObjectId?: string; useMemories: boolean; profileRevision: number; memoryRevisions: Record<string, number>; memberPersonaId?: string; memberDefinitionRef?: { kind: 'definition'; id: string; revision: number; digest: string }; memberPolicy?: { toolIds: string[]; maxSteps: number } };
  result?: { text?: string; artifactRefs?: string[] } | null; createdAt: string; updatedAt: string;
};
export type PersonalImageProposal = {
  id: string; revision: number; runId: string; kind: 'image'; projectId: string; branchId: string;
  targetObjectId: string; targetRevision: number; targetTitle?: string; prompt: string; size: string;
  model?: string; count?: number; quote?: GenerationQuote; quoteToken?: string;
  state: 'pending' | 'confirmed' | 'rejected'; childRunId: string; childRun?: PersonalRun;
  deliveryState: 'waiting_approval' | 'producing' | 'candidate_ready' | 'failed' | 'unknown' | 'cancelled' | 'rejected';
  artifactRefs: string[]; createdAt: string;
};
export type PersonalTurn = { id: string; text: string; run: PersonalRun; createdAt: string; historyOrder?: string; proposals: PersonalImageProposal[] };
export type PersonalConversationDetail = { conversation: PersonalConversation; turns: PersonalTurn[]; olderCursor?: string | null; snapshotExpiresAt?: string };
export type PersonalConversationReadState = {
  conversationId: string; deviceId: string; anchorItemId: string; relativeOffset: number;
  lastReadSeq: number; revision: number; updatedAt: string;
};
/** Cross-device tip only — not a hard scroll sync. */
export type PersonalConversationReadStateTip = { lastReadSeq: number; deviceId: string; updatedAt: string };
export type PersonalConversationDeletion = {
  conversationId: string; deleted: boolean; deletionEpoch: number; revision: number; deletedAt: string;
  deletionMarker?: PersonalDeletionMarkerHonesty;
};
export type PersonalConversationFork = {
  requestId: string; conversationId: string; sourceConversationId: string;
  forkThroughTurnId: string; forkThroughSeq: number; sourceDigest: string;
};

export type PersonalRuntimeScope = { projectId: string; branchId?: string; targetObjectId?: string };
export type PersonalAgentScope = PersonalRuntimeScope;
export type PersonalRuntimeMessage = { text: string; scope?: PersonalRuntimeScope; useMemories?: boolean };
export type PersonalRunEvent = { eventId: string; eventType: string; runId: string; seq: number; occurredAt: string; payload?: unknown };
export type PersonalPendingSubmission = { kind: 'conversation' | 'message' | 'proposal'; conversationId: string; turnId?: string; runId?: string; proposalId?: string; messageId?: string; decision?: 'confirm' | 'reject' };
type PersonalControlKind = 'pause' | 'resume' | 'cancel';
type PendingControl = { conversationId: string; runId: string; messageId: string; kind: PersonalControlKind; baselineRevision?: number; reads: number };
export type PersonalRuntimeSnapshot = {
  conversationQuery: string; conversationResultQuery: string;
  conversations: PersonalConversation[]; currentConversationId: string | null; detail: PersonalConversationDetail | null;
  loading: boolean; working: boolean; refreshing: boolean; error: string | null;
  unknownSubmission: PersonalPendingSubmission | null; events: Record<string, PersonalRunEvent[]>;
  unresolvedSubmissions: PersonalPendingSubmission[];
  pendingRunIds: string[];
  nextConversationsCursor: string | null; olderTurnsCursor: string | null;
  loadingConversations: boolean; loadingMoreConversations: boolean; loadingOlderTurns: boolean;
  conversationsError: string | null; olderTurnsError: string | null;
  conversationsCursorExpired: boolean; turnsCursorExpired: boolean;
  accessRevoked: boolean;
  readState: PersonalConversationReadState | null;
  readTip: PersonalConversationReadStateTip | null;
  readStateError: string | null;
};

type MemoryStorage = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;
type RuntimeOptions = {
  personaId?: string;
  deviceId?: string;
  storage?: MemoryStorage | null; id?: () => string; pollMs?: number;
  schedule?: (callback: () => void, delay: number) => ReturnType<typeof setTimeout>;
  unschedule?: (timer: ReturnType<typeof setTimeout>) => void;
  beforeCreate?: (conversationId: string) => void;
};
const ROOT = '/runtime/personal/conversations';
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const ACTIVE = new Set(['queued', 'running', 'pausing', 'cancel_requested']);
const ATTENTION = new Set(['waiting_external', 'interrupted']);
const FORK_TERMINAL = new Set(['succeeded', 'failed', 'cancelled']);
const unknownMessage = '这次请求是否已接收还需核对。已保留原编号，请查询原请求。';
const changedAccount = '账户已切换，请在当前账户重新操作。';
const staleProjection = '暂时连不上服务，当前显示上次读取的进度。恢复连接后会继续核对原运行。';
const unknownControl = '原操作回执还需核对。原编号已保留，可重新读取；没有自动重试。';
const orphanControl = '原操作不在当前历史范围内，编号已保留。请核对原任务记录；没有重新派发。';
const revokedAccess = '当前登录或访问权限已失效。已保留原请求编号，请重新登录后读取。';

export function personalRunActive(run: PersonalRun) { return ACTIVE.has(run.state) || run.control === 'cancel' && !['succeeded', 'failed', 'cancelled', 'interrupted'].includes(run.state); }
export function personalTurnActive(turn: PersonalTurn) {
  return personalRunActive(turn.run) || turn.proposals.some(proposal => proposal.deliveryState === 'producing' || !!proposal.childRun && personalRunActive(proposal.childRun));
}
export function personalTurnForkable(turn: PersonalTurn) {
  return FORK_TERMINAL.has(turn.run.state) && typeof turn.historyOrder === 'string' && /^[1-9][0-9]*$/.test(turn.historyOrder);
}
export function personalImageQuote(proposal: PersonalImageProposal): GenerationQuote | null {
  const quote = proposal.quote;
  if (proposal.count !== 1 || typeof proposal.model !== 'string' || !proposal.model.trim() || typeof proposal.quoteToken !== 'string' || !/^[a-f0-9]{64}$/i.test(proposal.quoteToken) || !quote || typeof quote.version !== 'string' || !quote.version.trim() || quote.estimate !== false || !Number.isSafeInteger(quote.credits) || quote.credits < 1 || !Array.isArray(quote.lines) || quote.lines.length !== 1) return null;
  const line = quote.lines[0];
  if (!line || typeof line.sku !== 'string' || !line.sku.trim() || line.model !== proposal.model || line.calls !== 1 || line.perCall !== quote.credits || line.credits !== quote.credits) return null;
  return quote;
}
export const personalRunLabels: Record<string, string> = {
  queued: 'æŽ’é˜Ÿä¸­', running: 'æ­£åœ¨å¤„ç†', waiting_input: 'ç­‰å¾…è¡¥å……', waiting_approval: 'ç­‰å¾…å®¡é˜…',
  waiting_external: 'ç»“æžœæ­£åœ¨æ ¸å¯¹', pausing: 'æ­£åœ¨æš‚åœ', paused: 'å·²æš‚åœ', cancel_requested: 'æ­£åœ¨åœæ­¢',
  cancelled: 'å·²åœæ­¢', succeeded: 'æœ¬è½®å¤„ç†å®Œæˆ', failed: 'æœ¬è½®æœªå®Œæˆ', interrupted: 'å¤„ç†å·²ä¸­æ–­',
};

export class PersonalRuntimeError extends Error {
  constructor(message: string) { super(message); this.name = 'PersonalRuntimeError'; }
}
class PersonalHistoryOrderError extends PersonalRuntimeError {
  constructor() { super('è¯·æ±‚è®°å½•çš„åŽ†å²é¡ºåºæ— æ³•æ ¸å¯¹ï¼Œè¯·é‡æ–°è¯»å–ã€‚'); }
}
function object(value: unknown): Record<string, unknown> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw new PersonalRuntimeError('æœåŠ¡è¿”å›žçš„å¯¹è¯æš‚æ—¶æ— æ³•è¯†åˆ«ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
  return value as Record<string, unknown>;
}
function id(value: unknown): string {
  if (typeof value !== 'string' || !UUID.test(value)) throw new PersonalRuntimeError('è®°å½•ç¼–å·æ— æ³•æ ¸å¯¹ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
  return value;
}
function conversation(value: unknown): PersonalConversation {
  const row = object(value);
  if (typeof row.title !== 'string' || !Number.isSafeInteger(row.revision) || typeof row.createdAt !== 'string' || typeof row.updatedAt !== 'string') throw new PersonalRuntimeError('å¯¹è¯è®°å½•æš‚æ—¶æ— æ³•è¯†åˆ«ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
  if (row.personaId !== undefined && (typeof row.personaId !== 'string' || !/^[a-z][a-z0-9_]{0,79}$/.test(row.personaId))) throw new PersonalRuntimeError('æˆå‘˜èº«ä»½æš‚æ—¶æ— æ³•æ ¸å¯¹ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
  return { id: id(row.id), title: row.title, revision: row.revision as number, createdAt: row.createdAt, updatedAt: row.updatedAt, ...(row.personaId ? { personaId: row.personaId as string } : {}) };
}
function run(value: unknown): PersonalRun {
  const row = object(value); id(row.id);
  if (typeof row.state !== 'string' || !Number.isSafeInteger(row.planRevision)) throw new PersonalRuntimeError('åŽŸè¿è¡Œæš‚æ—¶æ— æ³•è¯†åˆ«ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
  object(row.scope);
  return row as PersonalRun;
}
function turn(value: unknown, personaId?: string): PersonalTurn {
  const row = object(value); id(row.id);
  if (typeof row.text !== 'string' || typeof row.createdAt !== 'string' || !Array.isArray(row.proposals)) throw new PersonalRuntimeError('è¯·æ±‚è®°å½•æš‚æ—¶æ— æ³•è¯†åˆ«ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
  if (row.historyOrder !== undefined && (typeof row.historyOrder !== 'string' || !/^[1-9][0-9]*$/.test(row.historyOrder))) throw new PersonalHistoryOrderError();
  run(row.run);
  if (personaId) {
    const runtime = object(object(row.run).personalAgent), ref = object(runtime.memberDefinitionRef), policy = object(runtime.memberPolicy);
    if (runtime.memberPersonaId !== personaId || ref.kind !== 'definition' || ref.id !== personaId || !Number.isSafeInteger(ref.revision) || Number(ref.revision) < 1 || typeof ref.digest !== 'string' || !/^[a-f0-9]{64}$/.test(ref.digest) || !Number.isSafeInteger(policy.maxSteps) || Number(policy.maxSteps) < 1 || Number(policy.maxSteps) > 6 || !Array.isArray(policy.toolIds) || policy.toolIds.some(id => typeof id !== 'string' || !memberToolRegistered(id)) || new Set(policy.toolIds).size !== policy.toolIds.length) throw new PersonalRuntimeError('æœ¬è½®è¿è¡Œä¸Žæˆå‘˜é…ç½®æ— æ³•æ ¸å¯¹ï¼Œè¯·é‡æ–°è¯»å–åŽŸè®°å½•ã€‚');
  }
  for (const proposal of row.proposals) {
    const item = object(proposal); id(item.id);
    if (item.kind !== 'image' || !Number.isSafeInteger(item.revision) || !Array.isArray(item.artifactRefs) || !['pending', 'confirmed', 'rejected'].includes(String(item.state))) throw new PersonalRuntimeError('å€™é€‰ææ¡ˆæš‚æ—¶æ— æ³•è¯†åˆ«ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
    if (item.childRun) run(item.childRun);
  }
  return row as PersonalTurn;
}

function historyOrderSeq(value: unknown): number | null {
  if (typeof value !== 'string' || !/^[1-9][0-9]*$/.test(value) || !Number.isSafeInteger(Number(value))) return null;
  return Number(value);
}

/** Normalize relativeOffset for PUT; non-finite values become 0. Not a hard-scroll instruction. */
export function normalizeReadRelativeOffset(value: unknown): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) return 0;
  return value;
}

/** Find the turn id whose historyOrder matches lastReadSeq (soft jump target). */
export function turnIdForReadSeq(turns: { id: string; historyOrder?: string }[], lastReadSeq: number): string | null {
  if (!Number.isSafeInteger(lastReadSeq) || lastReadSeq < 1) return null;
  const want = String(lastReadSeq);
  const match = turns.find(row => row.historyOrder === want);
  return match?.id ?? null;
}

/** Batch P: in-memory cursor for read-state PUT de-dupe (includes offset for same-seq persist). */
export type PersonalReadReportCursor = {
  conversationId: string;
  lastReadSeq: number;
  revision: number;
  deviceId: string;
  anchorItemId: string;
  relativeOffset: number;
};

/**
 * Batch P same-seq PUT gate: allow offset/anchor updates when lastReadSeq is unchanged.
 * Skips only true duplicates or when local cursor is already ahead of the requested seq.
 */
export function shouldSkipSameSeqReadStatePut(input: {
  report: PersonalReadReportCursor | null | undefined;
  conversationId: string;
  lastReadSeq: number;
  anchorItemId: string;
  relativeOffset: number;
}): 'put' | 'skip_duplicate' | 'skip_ahead' {
  const report = input.report;
  if (!report || report.conversationId !== input.conversationId || report.revision <= 0) return 'put';
  if (report.lastReadSeq > input.lastReadSeq) return 'skip_ahead';
  if (report.lastReadSeq < input.lastReadSeq) return 'put';
  const sameAnchor = (report.anchorItemId || '') === input.anchorItemId;
  const sameOffset = normalizeReadRelativeOffset(report.relativeOffset) === normalizeReadRelativeOffset(input.relativeOffset);
  if (sameAnchor && sameOffset) return 'skip_duplicate';
  return 'put';
}

/** Batch P honesty envelope for reportReadThrough (empty / applied / skipped / conflict / error). */
export type ReportReadThroughResult =
  | { status: 'empty'; reason: 'disposed' | 'no_conversation' | 'deleted' | 'no_device' | 'no_anchor' | 'no_seq' }
  | { status: 'skipped'; reason: 'duplicate' | 'ahead' }
  | { status: 'applied'; lastReadSeq: number; relativeOffset: number; revision: number; sameSeq: boolean }
  | { status: 'conflict'; reason: 'remote_ahead' | 'stale_view' }
  | { status: 'error'; message: string };
async function sha256Hex(value: string): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(value));
  return [...new Uint8Array(digest)].map(byte => byte.toString(16).padStart(2, '0')).join('');
}
/** Client digest must match harness personal_fork_prefix_v1 (sha256 over ordered turn lines). */
export async function computePersonalForkSourceDigest(sourceConversationId: string, throughTurnId: string, turns: PersonalTurn[]): Promise<{ digest: string; throughSeq: number }> {
  if (!UUID.test(sourceConversationId) || !UUID.test(throughTurnId)) throw new PersonalRuntimeError('另开对话编号无法核对，请重新读取。');
  const through = turns.find(row => row.id === throughTurnId);
  if (!through) throw new PersonalRuntimeError('另开对话的原轮次不在当前已加载历史中，请先读取完整前缀。');
  const throughSeq = historyOrderSeq(through.historyOrder);
  if (throughSeq == null) throw new PersonalRuntimeError('另开对话需要可核对的历史顺序，请重新读取。');
  if (!FORK_TERMINAL.has(through.run.state)) throw new PersonalRuntimeError('只能从已结束的一轮另开对话。');
  const prefix = turns
    .map(row => ({ row, seq: historyOrderSeq(row.historyOrder) }))
    .filter((item): item is { row: PersonalTurn; seq: number } => item.seq != null && item.seq <= throughSeq)
    .sort((a, b) => a.seq - b.seq || a.row.id.localeCompare(b.row.id));
  if (!prefix.some(item => item.row.id === throughTurnId)) throw new PersonalRuntimeError('另开对话的边界轮次无法核对。');
  const present = new Set(prefix.map(item => item.seq));
  for (let seq = 1; seq <= throughSeq; seq++) {
    if (!present.has(seq)) throw new PersonalRuntimeError('另开对话前需要先加载更早记录，以核对完整前缀。');
  }
  const parts = ['personal_fork_prefix_v1', sourceConversationId, String(throughSeq)];
  for (const { row, seq } of prefix) {
    parts.push(`${seq}|${row.id}|${row.run.id}|${row.run.state}|${await sha256Hex(row.text)}`);
  }
  return { digest: await sha256Hex(parts.join('\n')), throughSeq };
}
function deletionRow(value: unknown, expectedId: string): PersonalConversationDeletion {
  const row = object(value);
  const conversationId = id(row.conversationId);
  if (conversationId !== expectedId) throw new PersonalRuntimeError('删除回执所属对话无法核对，请重新读取。');
  if (row.deleted !== true || !Number.isSafeInteger(row.deletionEpoch) || (row.deletionEpoch as number) < 1 || !Number.isSafeInteger(row.revision) || (row.revision as number) < 1 || typeof row.deletedAt !== 'string') {
    throw new PersonalRuntimeError('删除回执暂时无法识别，请重新读取。');
  }
  return { conversationId, deleted: true, deletionEpoch: row.deletionEpoch as number, revision: row.revision as number, deletedAt: row.deletedAt };
}
function forkReceipt(value: unknown, expectedConversationId: string, expectedRequestId: string, expectedThroughTurnId: string): PersonalConversationFork {
  const row = object(value);
  const conversationId = id(row.conversationId), requestId = id(row.requestId), through = id(row.forkThroughTurnId);
  if (conversationId !== expectedConversationId || requestId !== expectedRequestId || through !== expectedThroughTurnId) throw new PersonalRuntimeError('另开对话回执无法核对，请查询原对话。');
  if (typeof row.sourceConversationId !== 'string' || !UUID.test(row.sourceConversationId) || !Number.isSafeInteger(row.forkThroughSeq) || (row.forkThroughSeq as number) < 1 || typeof row.sourceDigest !== 'string' || !/^[a-f0-9]{64}$/.test(row.sourceDigest)) {
    throw new PersonalRuntimeError('另开对话回执暂时无法识别，请重新读取。');
  }
  return { requestId, conversationId, sourceConversationId: row.sourceConversationId, forkThroughTurnId: through, forkThroughSeq: row.forkThroughSeq as number, sourceDigest: row.sourceDigest };
}
function readStateRow(value: unknown, expectedConversationId: string): PersonalConversationReadState {
  const row = object(value);
  const conversationId = id(row.conversationId);
  if (conversationId !== expectedConversationId) throw new PersonalRuntimeError('阅读位置所属对话无法核对，请重新读取。');
  if (typeof row.anchorItemId !== 'string' || (row.anchorItemId !== '' && !UUID.test(row.anchorItemId))) throw new PersonalRuntimeError('阅读锚点无法核对，请重新读取。');
  if (typeof row.relativeOffset !== 'number' || !Number.isFinite(row.relativeOffset)) throw new PersonalRuntimeError('阅读偏移无法核对，请重新读取。');
  if (!Number.isSafeInteger(row.lastReadSeq) || (row.lastReadSeq as number) < 0) throw new PersonalRuntimeError('阅读序号无法核对，请重新读取。');
  if (!Number.isSafeInteger(row.revision) || (row.revision as number) < 1) throw new PersonalRuntimeError('阅读修订无法核对，请重新读取。');
  if (typeof row.updatedAt !== 'string') throw new PersonalRuntimeError('阅读时间无法核对，请重新读取。');
  return {
    conversationId, deviceId: id(row.deviceId), anchorItemId: row.anchorItemId, relativeOffset: row.relativeOffset,
    lastReadSeq: row.lastReadSeq as number, revision: row.revision as number, updatedAt: row.updatedAt,
  };
}
function readTipRow(value: unknown): PersonalConversationReadStateTip {
  const row = object(value);
  if (!Number.isSafeInteger(row.lastReadSeq) || (row.lastReadSeq as number) < 0) throw new PersonalRuntimeError('跨设备阅读提示无法核对，请重新读取。');
  if (typeof row.updatedAt !== 'string') throw new PersonalRuntimeError('跨设备阅读提示无法核对，请重新读取。');
  return { lastReadSeq: row.lastReadSeq as number, deviceId: id(row.deviceId), updatedAt: row.updatedAt };
}
function detail(value: unknown, expectedId: string, personaId?: string): PersonalConversationDetail {
  const row = object(value), head = conversation(row.conversation);
  if (head.id !== expectedId || !Array.isArray(row.turns)) throw new PersonalRuntimeError('è¿”å›žçš„å¯¹è¯èŒƒå›´ä¸ä¸€è‡´ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
  if ((head.personaId ?? '') !== (personaId ?? '')) throw new PersonalRuntimeError('è¿”å›žçš„å¯¹è¯ä¸å±žäºŽå½“å‰æˆå‘˜ï¼ŒåŽŸè®°å½•å·²ä¿ç•™ã€‚');
  if (row.snapshotExpiresAt !== undefined && typeof row.snapshotExpiresAt !== 'string') throw new PersonalRuntimeError('åŽ†å²è¯»å–èŒƒå›´æš‚æ—¶æ— æ³•æ ¸å¯¹ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
  return { conversation: head, turns: row.turns.map(value => turn(value, personaId)), olderCursor: pageCursor(row.olderCursor), ...(typeof row.snapshotExpiresAt === 'string' ? { snapshotExpiresAt: row.snapshotExpiresAt } : {}) };
}
function pageCursor(value: unknown): string | null {
  if (value === undefined || value === null) return null;
  if (typeof value !== 'string' || !value.length || value.length > 4096) throw new PersonalRuntimeError('åŽ†å²åˆ†é¡µä½ç½®æš‚æ—¶æ— æ³•æ ¸å¯¹ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
  return value;
}
function cursorExpired(error: unknown) {
  return error instanceof OrafoApiError && ['PERSONAL_HISTORY_CURSOR_EXPIRED', 'PERSONAL_HISTORY_CURSOR_INVALID'].includes(error.code);
}
function authorizationLost(error: unknown) {
  return error instanceof OrafoApiError && (error.status === 401 || error.status === 403 || error.code === 'AUTH_REVOKED');
}
function compareTimestamp(left: string, right: string) {
  const parse = (value: string) => {
    const parts = /^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2})(?:\.(\d{1,9}))?(Z|[+-]\d{2}:\d{2})$/.exec(value);
    if (!parts) return null;
    const second = Date.parse(`${parts[1]}${parts[3]}`);
    return Number.isFinite(second) ? { second, nanos: Number((parts[2] ?? '').padEnd(9, '0')) } : null;
  };
  const a = parse(left), b = parse(right);
  return a && b ? a.second - b.second || a.nanos - b.nanos : left.localeCompare(right);
}
function runFreshness(previous: PersonalRun, incoming: PersonalRun) {
  if (typeof previous.revision === 'number' && typeof incoming.revision === 'number' && previous.revision !== incoming.revision) return incoming.revision - previous.revision;
  return compareTimestamp(incoming.updatedAt, previous.updatedAt);
}
function mergeRun(previous: PersonalRun | undefined, incoming: PersonalRun | undefined, preferIncoming: boolean) {
  if (!previous || !incoming) return incoming ?? previous;
  if (previous.id !== incoming.id) throw new PersonalRuntimeError('åŽ†å²ä¸­çš„åŽŸè¿è¡Œç¼–å·ä¸ä¸€è‡´ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
  const fresh = runFreshness(previous, incoming);
  return fresh > 0 || fresh === 0 && preferIncoming ? incoming : previous;
}
function mergeTurn(previous: PersonalTurn, incoming: PersonalTurn, preferIncoming: boolean): PersonalTurn {
  if (previous.historyOrder !== undefined && incoming.historyOrder !== undefined && previous.historyOrder !== incoming.historyOrder) throw new PersonalHistoryOrderError();
  const proposals = new Map(previous.proposals.map(row => [row.id, row]));
  for (const row of incoming.proposals) {
    const old = proposals.get(row.id);
    if (!old) { proposals.set(row.id, row); continue; }
    if (old.childRunId !== row.childRunId) throw new PersonalRuntimeError('åŽ†å²ä¸­çš„åŽŸå€™é€‰ç¼–å·ä¸ä¸€è‡´ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
    const childRun = mergeRun(old.childRun, row.childRun, preferIncoming);
    const fresh = row.revision - old.revision || (old.childRun && row.childRun ? runFreshness(old.childRun, row.childRun) : 0);
    const chosen = fresh > 0 || fresh === 0 && preferIncoming ? row : old;
    const delivery = childRun === row.childRun ? row : old;
    proposals.set(row.id, { ...chosen, ...(childRun ? { childRun } : {}), ...(chosen.state === 'confirmed' && old.state === 'confirmed' && row.state === 'confirmed' && childRun ? { deliveryState: delivery.deliveryState, artifactRefs: delivery.artifactRefs } : {}) });
  }
  const historyOrder = previous.historyOrder ?? incoming.historyOrder;
  return { ...(preferIncoming ? incoming : previous), ...(historyOrder !== undefined ? { historyOrder } : {}), run: mergeRun(previous.run, incoming.run, preferIncoming)!, proposals: [...proposals.values()] };
}
function mergeTurns(previous: PersonalTurn[], incoming: PersonalTurn[], preferIncoming: boolean) {
  const rows = new Map(previous.map(row => [row.id, row]));
  for (const row of incoming) rows.set(row.id, rows.has(row.id) ? mergeTurn(rows.get(row.id)!, row, preferIncoming) : row);
  return [...rows.values()].sort((a, b) => {
    const order = a.historyOrder !== undefined && b.historyOrder !== undefined ? a.historyOrder.length - b.historyOrder.length || (a.historyOrder < b.historyOrder ? -1 : a.historyOrder > b.historyOrder ? 1 : 0) : 0;
    return order || compareTimestamp(a.createdAt, b.createdAt) || a.id.localeCompare(b.id);
  });
}
function ambiguous(error: unknown): boolean {
  return !(error instanceof OrafoApiError) || error.status === 0 || error.status >= 500;
}
function errorText(error: unknown, fallback: string): string {
  if (error instanceof PersonalRuntimeError || error instanceof HistorySearchError) return error.message;
  if (error instanceof OrafoApiError) {
    if (error.code === 'HISTORY_SEARCH_UNAVAILABLE') return '全文搜索暂不可用，请重试；已保留上次列表和当前对话。';
    if (error.status === 401) return '登录已过期，请恢复登录后重新读取。';
    if (error.code === 'PERSONAL_CONVERSATION_BUSY') return '这个对话还有一轮正在处理。可先查看进度，或新建对话。';
    if (error.code === 'PERSONAL_CONVERSATION_REVISION_CONFLICT') return '对话版本已变化，请重新读取后再确认删除。';
    if (error.code === 'PERSONAL_CONVERSATION_DELETED') return '这段对话已删除。';
    if (error.code === 'PERSONAL_FORK_BOUNDARY_CONFLICT') return '只能从已结束的一轮另开对话；进行中的轮次不可作为边界。';
    if (error.code === 'PERSONAL_FORK_DIGEST_CONFLICT') return '另开对话前缀核对失败，请先加载更早记录后重试。';
    if (error.code === 'PERSONAL_FORK_TURN_NOT_FOUND') return '另开对话的原轮次不存在，请重新读取。';
    if (error.code === 'PERSONAL_QUOTE_CONFLICT') return '原图片报价未核实或已失效。请保留原内容，重新准备提案并审阅模型与积分。';
    if (cursorExpired(error)) return '这次历史分页已过期或失效。已保留读到的内容，请重新读取。';
    if (error.status === 409) return '内容或审批已经改变，请重新读取后审阅。';
    if (error.status === 403) return '当前账户没有执行这项操作的权限。';
  }
  return fallback;
}

/** The browser stores pointers only. Runs, approvals, outcomes and history belong to the server. */
export class PersonalAgentRuntimeClient {
  private snapshot: PersonalRuntimeSnapshot = { conversationQuery: '', conversationResultQuery: '', conversations: [], currentConversationId: null, detail: null, loading: true, working: false, refreshing: false, error: null, unknownSubmission: null, unresolvedSubmissions: [], pendingRunIds: [], events: {}, nextConversationsCursor: null, olderTurnsCursor: null, loadingConversations: false, loadingMoreConversations: false, loadingOlderTurns: false, conversationsError: null, olderTurnsError: null, conversationsCursorExpired: false, turnsCursorExpired: false, accessRevoked: false, readState: null, readTip: null, readStateError: null };
  private readonly listeners = new Set<() => void>();
  private readonly key: string;
  private readonly storage: MemoryStorage | null;
  private epoch = 0;
  private view = 0;
  private readVersion = 0;
  private listVersion = 0;
  private olderVersion = 0;
  private loadingVersion = 0;
  private accessDenied = false;
  private readonly readListCursors = new Set<string>();
  private readonly readOlderCursors = new Set<string>();
  private readonly coveredTurnIds = new Set<string>();
  private disposed = false;
  private stopSession: (() => void) | null = null;
  private mutation = false;
  private memberServiceVerified = false;
  private timer: ReturnType<typeof setTimeout> | null = null;
  private polling = false;
  private pollEnabled = true;
  private readonly pendingSubmissions = new Map<string, PersonalPendingSubmission>();
  private readonly pendingControls = new Map<string, PendingControl>();

  private readReport: PersonalReadReportCursor | null = null;
  /** In-session soft refuse after DELETE; not the async DeletionMarker worker. */
  private knownDeletions = new Map<string, PersonalConversationDeletion>();
  private readSyncVersion = 0;
  constructor(namespace: string, private readonly http: Pick<Http, 'request'> = api, private readonly options: RuntimeOptions = {}) {
    if (options.personaId !== undefined && !/^[a-z][a-z0-9_]{0,79}$/.test(options.personaId)) throw new PersonalRuntimeError('æˆå‘˜èº«ä»½æ— æ•ˆã€‚');
    if (options.personaId !== undefined) void loadRegisteredMemberTools();
    this.key = `orafo:personal-runtime:v1:${namespace}${options.personaId ? `:member:${options.personaId}` : ''}`;
    this.storage = options.storage === undefined ? (() => { try { return typeof localStorage === 'undefined' ? null : localStorage; } catch { return null; } })() : options.storage;
    try {
      const saved = JSON.parse(this.storage?.getItem(this.key) || 'null');
      const currentId = saved?.conversationId && UUID.test(saved.conversationId) ? saved.conversationId : null;
      const pendingRows = Array.isArray(saved?.pendingSubmissions) ? saved.pendingSubmissions : saved?.pending ? [saved.pending] : [];
      for (const pending of pendingRows) {
        if (pending && ['message', 'conversation', 'proposal'].includes(pending.kind) && UUID.test(pending.conversationId) && (pending.kind === 'conversation' || UUID.test(pending.turnId) && UUID.test(pending.runId)) && (pending.kind !== 'proposal' || UUID.test(pending.proposalId) && UUID.test(pending.messageId) && ['confirm', 'reject'].includes(pending.decision))) this.pendingSubmissions.set(pending.conversationId, pending);
      }
      for (const value of Array.isArray(saved?.pendingControls) ? saved.pendingControls.slice(0, 100) : []) {
        if (UUID.test(value?.conversationId) && UUID.test(value?.runId) && UUID.test(value?.messageId) && ['pause', 'resume', 'cancel'].includes(value?.kind)) this.pendingControls.set(value.messageId, { conversationId: value.conversationId, runId: value.runId, messageId: value.messageId, kind: value.kind, ...(Number.isSafeInteger(value.baselineRevision) ? { baselineRevision: value.baselineRevision } : {}), reads: 0 });
      }
      this.snapshot = { ...this.snapshot, currentConversationId: currentId, unknownSubmission: currentId ? this.pendingSubmissions.get(currentId) ?? null : null, unresolvedSubmissions: [...this.pendingSubmissions.values()], pendingRunIds: this.controlRunIds(currentId) };
    } catch { /* Optional pointer storage must not prevent server access. */ }
  }
  getSnapshot = () => this.snapshot;
  subscribe = (listener: () => void) => { this.listeners.add(listener); return () => { this.listeners.delete(listener); }; };
  private publish(patch: Partial<PersonalRuntimeSnapshot>) {
    if (this.disposed) return;
    this.snapshot = { ...this.snapshot, ...patch };
    this.listeners.forEach(listener => listener());
  }
  private savePointer(required = false) {
    try { writeProtected(this.storage, this.key, JSON.stringify({ conversationId: this.snapshot.currentConversationId, pendingSubmissions: [...this.pendingSubmissions.values()], pendingControls: [...this.pendingControls.values()].map(({ reads: _reads, ...pointer }) => pointer) })); }
    catch { if (required) throw new PersonalRuntimeError('åŽŸè¯·æ±‚ç¼–å·å°šæœªä¿å­˜åˆ°æœ¬æœºï¼Œæ²¡æœ‰æäº¤è¯·æ±‚ï¼›è¯·ä¿ç•™è‰ç¨¿å¹¶æ¢å¤æµè§ˆå™¨å­˜å‚¨ã€‚'); }
  }
  private current(epoch: number) { if (this.disposed || epoch !== this.epoch) throw new PersonalRuntimeError(changedAccount); }
  private revokeAccess(error: unknown) {
    if (!authorizationLost(error)) return false;
    this.accessDenied = true; this.memberServiceVerified = false; this.epoch++; this.view++; this.readVersion++; this.listVersion++; this.olderVersion++; this.loadingVersion++;
    this.stopTimer(); this.mutation = false; this.readListCursors.clear(); this.readOlderCursors.clear(); this.coveredTurnIds.clear();
    this.publish({ conversations: [], detail: null, events: {}, nextConversationsCursor: null, olderTurnsCursor: null, loading: false, loadingConversations: false, loadingMoreConversations: false, loadingOlderTurns: false, working: false, refreshing: false, conversationsError: null, olderTurnsError: null, conversationsCursorExpired: false, turnsCursorExpired: false, accessRevoked: true, error: revokedAccess });
    this.savePointer();
    return true;
  }
  private nextId() { return this.options.id?.() ?? crypto.randomUUID(); }
  private conversation(value: unknown) {
    const head = conversation(value);
    if ((head.personaId ?? '') !== (this.options.personaId ?? '')) throw new PersonalRuntimeError('è¿”å›žçš„å¯¹è¯ä¸å±žäºŽå½“å‰æˆå‘˜ï¼ŒåŽŸè®°å½•å·²ä¿ç•™ã€‚');
    return head;
  }
  private listURL(query: string, cursor?: string) {
    const path = historySearchURL(cursor ? `${ROOT}?cursor=${encodeURIComponent(cursor)}` : ROOT, query);
    return this.options.personaId ? `${path}${path.includes('?') ? '&' : '?'}personaId=${encodeURIComponent(this.options.personaId)}` : path;
  }
  private verifyMemberService(body: Record<string, unknown>) {
    if (!this.options.personaId) return;
    if (body.personaId !== this.options.personaId || body.memberConversationsVersion !== 1) {
      this.memberServiceVerified = false;
      throw new PersonalRuntimeError('å½“å‰æœåŠ¡å°šæœªæ”¯æŒæ­¤æˆå‘˜çš„ç‹¬ç«‹å¯¹è¯ï¼Œè¯·å®ŒæˆæœåŠ¡æ›´æ–°åŽé‡æ–°è¯»å–ã€‚');
    }
    this.memberServiceVerified = true;
  }
  activate = () => { this.disposed = false; if (!this.stopSession) this.stopSession = onSessionScope(() => { this.epoch++; this.view++; this.listVersion++; this.olderVersion++; this.stopTimer(); this.accessDenied = true; this.publish({conversations:[],detail:null,events:{},accessRevoked:true,error:revokedAccess,working:false,loading:false,refreshing:false}); }); };
  dispose = () => { this.disposed = true; this.epoch++; this.view++; this.listVersion++; this.olderVersion++; this.coveredTurnIds.clear(); this.stopTimer(); this.stopSession?.();this.stopSession=null;this.listeners.clear(); };
  setPolling = (enabled: boolean) => { this.pollEnabled = enabled; if (!enabled) this.stopTimer(); else this.schedule(); };
  private stopTimer() { if (this.timer !== null) { (this.options.unschedule ?? clearTimeout)(this.timer); this.timer = null; } }
  private schedule() {
    this.stopTimer();
    const watchingControl = [...this.pendingControls.values()].some(row => row.conversationId === this.snapshot.currentConversationId && row.reads < 20);
    if (this.disposed || this.accessDenied || !this.pollEnabled || this.polling || !this.snapshot.detail?.turns.some(personalTurnActive) && !watchingControl) return;
    this.timer = (this.options.schedule ?? setTimeout)(() => { this.timer = null; void this.poll(); }, this.options.pollMs ?? 1800);
  }
  private async poll() {
    if (this.disposed || !this.pollEnabled || this.polling) return;
    const epoch = this.epoch;
    this.polling = true;
    try { await this.readCurrent(false); }
    catch { if (!this.disposed && epoch === this.epoch && !this.snapshot.error) this.publish({ error: staleProjection }); }
    finally { this.polling = false; this.schedule(); }
  }
  private acceptDetail(next: PersonalConversationDetail, mode: 'replace' | 'tail' | 'older' | 'receipt' = 'replace', restartHistory = false, pageTurnIds = next.turns.map(row => row.id)) {
    // A1->B->A2 honesty: drop late/stale packets whose conversation/agent no longer
    // matches the active target (callers also gate on view/epoch before invoke).
    if (this.disposed) return;
    if (!shouldApplyActiveChatReply(
      { conversationId: this.snapshot.currentConversationId, agentId: this.options.personaId ?? null, epoch: this.epoch },
      { conversationId: next.conversation.id, agentId: next.conversation.personaId ?? this.options.personaId ?? null, epoch: this.epoch },
    )) return;
    this.conversation(next.conversation);
    const previous = this.snapshot.detail?.conversation.id === next.conversation.id ? this.snapshot.detail : null;
    // Exact pointer receipts can appear far outside the page. They do not prove
    // that two loaded page ranges connect or that the current cursor covers a gap.
    const overlap = pageTurnIds.some(turnId => this.coveredTurnIds.has(turnId));
    const restart = mode === 'replace' || restartHistory || mode === 'tail' && !this.snapshot.turnsCursorExpired && !!this.coveredTurnIds.size && !!pageTurnIds.length && !overlap;
    if (restart) { this.olderVersion++; this.readOlderCursors.clear(); }
    const merged = previous && mode !== 'replace' ? { ...next, conversation: previous.conversation.revision > next.conversation.revision ? previous.conversation : next.conversation, turns: mergeTurns(previous.turns, next.turns, mode !== 'older') } : next;
    if (mode === 'replace') this.coveredTurnIds.clear();
    if (mode !== 'receipt') pageTurnIds.forEach(turnId => this.coveredTurnIds.add(turnId));
    const pending = this.pendingSubmissions.get(next.conversation.id);
    const resolved = pending?.conversationId === next.conversation.id && (pending.kind === 'conversation' || pending.kind === 'message' && next.turns.some(row => row.id === pending.turnId && row.run.id === pending.runId) || pending.kind === 'proposal' && next.turns.some(row => row.id === pending.turnId && row.proposals.some(proposal => proposal.id === pending.proposalId && proposal.childRunId === pending.runId && proposal.state !== 'pending')));
    if (resolved) this.pendingSubmissions.delete(next.conversation.id);
    const pendingRunIds = this.controlRunIds(next.conversation.id);
    const controlResolved = !pendingRunIds.length && [unknownControl, orphanControl].includes(this.snapshot.error ?? '');
    this.publish({ detail: merged, conversations: this.mergeHead(merged.conversation), unknownSubmission: this.pendingSubmissions.get(next.conversation.id) ?? null, unresolvedSubmissions: [...this.pendingSubmissions.values()], pendingRunIds, ...(restart || mode === 'older' ? { olderTurnsCursor: next.olderCursor ?? null } : {}), ...(restart ? { loadingOlderTurns: false, olderTurnsError: null, turnsCursorExpired: false } : {}), ...(resolved || controlResolved || this.snapshot.error === staleProjection ? { error: null } : {}) });
    this.savePointer();
  }
  private mergeHead(head: PersonalConversation) {
    const found = this.snapshot.conversations.some(row => row.id === head.id);
    return found ? this.snapshot.conversations.map(row => row.id === head.id && row.revision <= head.revision ? head : row) : this.snapshot.conversationQuery || this.snapshot.conversationResultQuery ? this.snapshot.conversations : [head, ...this.snapshot.conversations];
  }
  refreshConversations = async (rawQuery = this.snapshot.conversationQuery) => {
    if (this.accessDenied || this.disposed) return;
    let query: string; try { query = normalizeHistorySearch(rawQuery); } catch (error) { ++this.listVersion; this.publish({ loadingConversations: false, loadingMoreConversations: false, nextConversationsCursor: null, conversationsError: errorText(error, 'æœç´¢æ–‡å­—æ— æ•ˆã€‚') }); return; }
    const epoch = this.epoch, version = ++this.listVersion;
    this.readListCursors.clear(); this.publish({ conversationQuery: query, nextConversationsCursor: null, loadingConversations: true, loadingMoreConversations: false, conversationsError: null });
    try {
      const body = object(await this.http.request('GET', this.listURL(query))); this.current(epoch);
      if (version !== this.listVersion) return;
      this.verifyMemberService(body);
      verifyHistorySearchEcho(body, query);
      if (!Array.isArray(body.conversations)) throw new PersonalRuntimeError('å¯¹è¯åˆ—è¡¨æš‚æ—¶æ— æ³•è¯†åˆ«ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
      const heads = body.conversations.map(row => this.conversation(row)), nextCursor = pageCursor(body.nextCursor);
      this.readListCursors.clear();
      this.publish({ conversationResultQuery: query, conversations: heads, nextConversationsCursor: nextCursor, conversationsCursorExpired: false });
    } catch (error) { if (!this.disposed && epoch === this.epoch && version === this.listVersion && !this.revokeAccess(error)) this.publish({ conversationsError: errorText(error, 'å¯¹è¯åˆ—è¡¨æš‚æ—¶æ²¡æœ‰è¯»å‡ºæ¥ï¼Œå·²ä¿ç•™è¯»åˆ°çš„å†…å®¹ã€‚') }); }
    finally { if (!this.disposed && epoch === this.epoch && version === this.listVersion) this.publish({ loadingConversations: false }); }
  };
  searchConversations = (query: string) => this.refreshConversations(query);
  loadMoreConversations = async () => {
    const cursor = this.snapshot.nextConversationsCursor;
    if (!cursor || this.snapshot.loadingConversations || this.snapshot.loadingMoreConversations || this.snapshot.conversationsCursorExpired || this.disposed) return;
    const epoch = this.epoch, version = this.listVersion, query = this.snapshot.conversationQuery;
    this.publish({ loadingMoreConversations: true, conversationsError: null });
    try {
      const body = object(await this.http.request('GET', this.listURL(query, cursor))); this.current(epoch);
      if (version !== this.listVersion) return;
      this.verifyMemberService(body);
      verifyHistorySearchEcho(body, query);
      if (!Array.isArray(body.conversations)) throw new PersonalRuntimeError('å¯¹è¯åˆ—è¡¨æš‚æ—¶æ— æ³•è¯†åˆ«ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
      const heads = body.conversations.map(row => this.conversation(row)), nextCursor = pageCursor(body.nextCursor);
      if (nextCursor && (nextCursor === cursor || this.readListCursors.has(nextCursor))) throw new PersonalRuntimeError('åŽ†å²åˆ†é¡µæ²¡æœ‰å‰è¿›ï¼Œè¯·é‡æ–°è¯»å–å¯¹è¯åˆ—è¡¨ã€‚');
      this.readListCursors.add(cursor);
      const seen = new Set(this.snapshot.conversations.map(row => row.id));
      this.publish({ conversations: [...this.snapshot.conversations, ...heads.filter(row => { if (seen.has(row.id)) return false; seen.add(row.id); return true; })], nextConversationsCursor: nextCursor });
    } catch (error) { if (!this.disposed && epoch === this.epoch && version === this.listVersion && !this.revokeAccess(error)) this.publish({ conversationsError: errorText(error, 'æ›´æ—©çš„å¯¹è¯æš‚æ—¶æ²¡æœ‰è¯»å‡ºæ¥ï¼Œå·²ä¿ç•™å½“å‰åˆ—è¡¨ã€‚'), ...(cursorExpired(error) ? { conversationsCursorExpired: true } : {}) }); }
    finally { if (!this.disposed && epoch === this.epoch && version === this.listVersion) this.publish({ loadingMoreConversations: false }); }
  };
  loadOlderTurns = async () => {
    const conversationId = this.snapshot.currentConversationId, cursor = this.snapshot.olderTurnsCursor;
    if (!conversationId || !cursor || this.snapshot.loading || this.snapshot.loadingOlderTurns || this.snapshot.turnsCursorExpired || this.disposed) return;
    const epoch = this.epoch, view = this.view, version = ++this.olderVersion;
    this.publish({ loadingOlderTurns: true, olderTurnsError: null });
    try {
      const next = detail(await this.http.request('GET', `${ROOT}/${conversationId}?cursor=${encodeURIComponent(cursor)}`), conversationId, this.options.personaId); this.current(epoch);
      if (view !== this.view || version !== this.olderVersion) return;
      const nextCursor = next.olderCursor ?? null;
      if (nextCursor && (nextCursor === cursor || this.readOlderCursors.has(nextCursor))) throw new PersonalRuntimeError('åŽ†å²åˆ†é¡µæ²¡æœ‰å‰è¿›ï¼Œè¯·é‡æ–°è¯»å–åŽŸå¯¹è¯ã€‚');
      this.readOlderCursors.add(cursor);
      this.acceptDetail(next, 'older');
    } catch (error) { if (!this.disposed && epoch === this.epoch && view === this.view && version === this.olderVersion && !this.revokeAccess(error)) this.publish({ olderTurnsError: errorText(error, 'æ›´æ—©çš„è®°å½•æš‚æ—¶æ²¡æœ‰è¯»å‡ºæ¥ï¼Œå·²ä¿ç•™å½“å‰å¯¹è¯ã€‚'), ...(cursorExpired(error) ? { turnsCursorExpired: true } : {}) }); }
    finally { if (!this.disposed && epoch === this.epoch && view === this.view && version === this.olderVersion) this.publish({ loadingOlderTurns: false }); }
  };
  initialize = async () => {
    const query = this.snapshot.conversationQuery;
    const epoch = this.epoch, listVersion = ++this.listVersion, loadingVersion = ++this.loadingVersion;
    this.publish({ loading: true, loadingConversations: true, loadingMoreConversations: false, error: null });
    try {
      const body = object(await this.http.request('GET', this.listURL(query))); this.current(epoch);
      if (listVersion !== this.listVersion) return;
      this.verifyMemberService(body);
      verifyHistorySearchEcho(body, query);
      if (!Array.isArray(body.conversations)) throw new PersonalRuntimeError('å¯¹è¯åˆ—è¡¨æš‚æ—¶æ— æ³•è¯†åˆ«ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
      const heads = body.conversations.map(row => this.conversation(row));
      this.readListCursors.clear();
      const nextCursor = pageCursor(body.nextCursor);
      this.accessDenied = false;
      this.publish({ conversationResultQuery: query, conversations: heads, nextConversationsCursor: nextCursor, conversationsError: null, conversationsCursorExpired: false, accessRevoked: false });
      const saved = this.snapshot.currentConversationId;
      const selected = saved ?? heads[0]?.id ?? this.pendingSubmissions.keys().next().value ?? null;
      if (selected) await this.openConversation(selected);
      else this.publish({ currentConversationId: null, detail: null });
      this.current(epoch);
    } catch (error) { if (!this.disposed && epoch === this.epoch && loadingVersion === this.loadingVersion && listVersion === this.listVersion && !this.revokeAccess(error)) this.publish({ error: errorText(error, 'å¯¹è¯æš‚æ—¶æ²¡æœ‰è¯»å‡ºæ¥ï¼Œè¯·é‡æ–°è¯»å–ã€‚') }); }
    finally { if (!this.disposed && epoch === this.epoch) this.publish({ ...(loadingVersion === this.loadingVersion ? { loading: false } : {}), ...(listVersion === this.listVersion ? { loadingConversations: false } : {}) }); }
  };

  private readDeviceId(): string | null {
    if (this.options.deviceId) {
      try { return id(this.options.deviceId); } catch { return null; }
    }
    if (!this.storage) return null;
    const key = 'orafo:personal-read-device:v1';
    try {
      const existing = this.storage.getItem(key);
      if (typeof existing === 'string' && UUID.test(existing)) return existing;
      // Stable device tip identity must not consume mutation/request id() sequence.
      const next = crypto.randomUUID();
      if (!UUID.test(next)) return null;
      this.storage.setItem(key, next);
      return this.storage.getItem(key) === next ? next : null;
    } catch { return null; }
  }

  private async syncReadState(conversationId: string, epoch: number, view: number) {
    const deviceId = this.readDeviceId();
    if (!deviceId || this.disposed || this.accessDenied) return;
    const syncVersion = ++this.readSyncVersion;
    try {
      const body = object(await this.http.request('GET', `${ROOT}/${conversationId}/read-state?deviceId=${encodeURIComponent(deviceId)}`));
      this.current(epoch);
      if (view !== this.view || syncVersion !== this.readSyncVersion || this.snapshot.currentConversationId !== conversationId) return;
      const state = body.readState == null ? null : readStateRow(body.readState, conversationId);
      const tip = body.tip == null ? null : readTipRow(body.tip);
      if (state) this.readReport = { conversationId, lastReadSeq: state.lastReadSeq, revision: state.revision, deviceId, anchorItemId: state.anchorItemId, relativeOffset: normalizeReadRelativeOffset(state.relativeOffset) };
      else this.readReport = { conversationId, lastReadSeq: -1, revision: 0, deviceId, anchorItemId: '', relativeOffset: 0 };
      this.publish({ readState: state, readTip: tip, readStateError: null });
    } catch (error) {
      if (this.disposed || epoch !== this.epoch || view !== this.view || syncVersion !== this.readSyncVersion) return;
      if (this.snapshot.currentConversationId !== conversationId) return;
      const message = error instanceof PersonalRuntimeError || error instanceof OrafoApiError ? error.message : '阅读位置暂时无法核对，请重新读取。';
      this.publish({ readStateError: message });
    }
  }

  /**
   * Advances this device tip / persists relativeOffset.
   * Batch P: same lastReadSeq may PUT when relativeOffset or anchor changes (continuous scroll-persist).
   * Tip UI is separate; this is not hard scroll sync / cross-device GREEN.
   */
  reportReadThrough = async (anchorTurnId?: string, relativeOffset: number = 0): Promise<ReportReadThroughResult> => {
    if (this.disposed || this.accessDenied || this.mutation) return { status: 'empty', reason: 'disposed' };
    const conversationId = this.snapshot.currentConversationId, detail = this.snapshot.detail;
    if (!conversationId || !detail || detail.conversation.id !== conversationId) return { status: 'empty', reason: 'no_conversation' };
    if (this.knownDeletions.has(conversationId)) {
      this.publish({ readStateError: '这段对话已删除，阅读位置不再上报。' });
      return { status: 'empty', reason: 'deleted' };
    }
    const deviceId = this.readDeviceId();
    if (!deviceId) return { status: 'empty', reason: 'no_device' };
    const turns = detail.turns;
    const anchor = anchorTurnId ? turns.find(row => row.id === anchorTurnId) : turns.at(-1);
    if (!anchor) return { status: 'empty', reason: 'no_anchor' };
    const lastReadSeq = historyOrderSeq(anchor.historyOrder);
    if (lastReadSeq == null) return { status: 'empty', reason: 'no_seq' };
    const offset = normalizeReadRelativeOffset(relativeOffset);
    const gate = shouldSkipSameSeqReadStatePut({
      report: this.readReport,
      conversationId,
      lastReadSeq,
      anchorItemId: anchor.id,
      relativeOffset: offset,
    });
    if (gate === 'skip_duplicate') return { status: 'skipped', reason: 'duplicate' };
    if (gate === 'skip_ahead') return { status: 'skipped', reason: 'ahead' };
    const sameSeq = !!(this.readReport && this.readReport.conversationId === conversationId && this.readReport.lastReadSeq === lastReadSeq && this.readReport.revision > 0);
    const epoch = this.epoch, view = this.view;
    const putOnce = async (expectedRevision: number) => {
      const body = object(await this.http.request('PUT', `${ROOT}/${conversationId}/read-state`, {
        expectedRevision, deviceId, anchorItemId: anchor.id, lastReadSeq, relativeOffset: offset,
      }));
      return readStateRow(body.readState, conversationId);
    };
    try {
      let expected = this.readReport?.conversationId === conversationId ? this.readReport.revision : 0;
      // Fresh device with no row uses expectedRevision 0; after GET without state revision is 0.
      if (this.readReport?.conversationId === conversationId && this.readReport.lastReadSeq < 0) expected = 0;
      let state: PersonalConversationReadState;
      try { state = await putOnce(expected); }
      catch (error) {
        if (!(error instanceof OrafoApiError) || error.code !== 'PERSONAL_READ_STATE_REVISION_CONFLICT') throw error;
        const refreshed = object(await this.http.request('GET', `${ROOT}/${conversationId}/read-state?deviceId=${encodeURIComponent(deviceId)}`));
        this.current(epoch); if (view !== this.view || this.snapshot.currentConversationId !== conversationId) return { status: 'conflict', reason: 'stale_view' };
        const current = refreshed.readState == null ? null : readStateRow(refreshed.readState, conversationId);
        const tip = refreshed.tip == null ? null : readTipRow(refreshed.tip);
        if (current && current.lastReadSeq > lastReadSeq) {
          // Remote tip is ahead — do not overwrite with an older seq (honest conflict boundary).
          this.readReport = { conversationId, lastReadSeq: current.lastReadSeq, revision: current.revision, deviceId, anchorItemId: current.anchorItemId, relativeOffset: normalizeReadRelativeOffset(current.relativeOffset) };
          this.publish({ readState: current, readTip: tip, readStateError: null });
          return { status: 'conflict', reason: 'remote_ahead' };
        }
        if (current && current.lastReadSeq === lastReadSeq) {
          const sameAnchor = current.anchorItemId === anchor.id;
          const sameOffset = normalizeReadRelativeOffset(current.relativeOffset) === offset;
          if (sameAnchor && sameOffset) {
            this.readReport = { conversationId, lastReadSeq: current.lastReadSeq, revision: current.revision, deviceId, anchorItemId: current.anchorItemId, relativeOffset: normalizeReadRelativeOffset(current.relativeOffset) };
            this.publish({ readState: current, readTip: tip, readStateError: null });
            return { status: 'skipped', reason: 'duplicate' };
          }
          // Batch P: same-seq conflict with different offset/anchor — retry CAS PUT.
          state = await putOnce(current.revision);
          this.publish({ readTip: tip });
        } else {
          state = await putOnce(current?.revision ?? 0);
          this.publish({ readTip: tip });
        }
      }
      this.current(epoch); if (view !== this.view || this.snapshot.currentConversationId !== conversationId) return { status: 'conflict', reason: 'stale_view' };
      this.readReport = { conversationId, lastReadSeq: state.lastReadSeq, revision: state.revision, deviceId, anchorItemId: state.anchorItemId, relativeOffset: normalizeReadRelativeOffset(state.relativeOffset) };
      this.publish({ readState: state, readStateError: null });
      return { status: 'applied', lastReadSeq: state.lastReadSeq, relativeOffset: normalizeReadRelativeOffset(state.relativeOffset), revision: state.revision, sameSeq };
    } catch (error) {
      if (this.disposed || epoch !== this.epoch || view !== this.view || this.snapshot.currentConversationId !== conversationId) return { status: 'conflict', reason: 'stale_view' };
      const message = error instanceof PersonalRuntimeError || error instanceof OrafoApiError ? error.message : '阅读位置暂时无法保存。';
      this.publish({ readStateError: message });
      return { status: 'error', message };
    }
  };

  openConversation = async (conversationId: string) => {
    if (this.accessDenied || this.disposed) return;
    if (this.mutation) throw new PersonalRuntimeError('è¯·æ±‚æ­£åœ¨å‡†å¤‡æˆ–æäº¤ï¼Œè¯·ç­‰å¾…åŽŸæ“ä½œå®ŒæˆåŽåˆ‡æ¢å¯¹è¯ã€‚');
    id(conversationId);
    if (this.knownDeletions.has(conversationId)) throw new PersonalRuntimeError('这段对话已删除。');
    const epoch = this.epoch, view = ++this.view, readVersion = ++this.readVersion, loadingVersion = ++this.loadingVersion;
    this.olderVersion++; this.readOlderCursors.clear(); this.coveredTurnIds.clear();
    this.stopTimer();
    this.publish({ currentConversationId: conversationId, detail: null, loading: true, error: null, events: {}, pendingRunIds: this.controlRunIds(conversationId), unknownSubmission: this.pendingSubmissions.get(conversationId) ?? null, olderTurnsCursor: null, loadingOlderTurns: false, olderTurnsError: null, turnsCursorExpired: false, readState: null, readTip: null, readStateError: null }); this.readReport = null; this.readSyncVersion++; this.savePointer();
    try {
      this.countControlRead(conversationId);
      let next = detail(await this.http.request('GET', `${ROOT}/${conversationId}`), conversationId, this.options.personaId);
      this.current(epoch); if (view !== this.view || readVersion !== this.readVersion) return;
      const pageTurnIds = next.turns.map(row => row.id);
      next = await this.readPendingTurns(next, epoch, view, readVersion, true);
      this.current(epoch); if (view !== this.view || readVersion !== this.readVersion) return;
      await this.readControlReceipts(next, epoch, view, readVersion, true);
      this.current(epoch); if (view !== this.view || readVersion !== this.readVersion) return;
      this.acceptDetail(next, 'replace', false, pageTurnIds);
      void this.syncReadState(conversationId, epoch, view);
    } catch (error) {
      if (!this.disposed && epoch === this.epoch && view === this.view && !this.revokeAccess(error)) this.publish({ error: errorText(error, 'è¿™æ®µå¯¹è¯æš‚æ—¶æ²¡æœ‰è¯»å‡ºæ¥ï¼Œè¯·é‡æ–°è¯»å–ã€‚') });
    } finally { if (!this.disposed && epoch === this.epoch && view === this.view && loadingVersion === this.loadingVersion) { this.publish({ loading: false }); this.schedule(); } }
  };
  private async readPendingTurns(next: PersonalConversationDetail, epoch: number, view: number, readVersion: number, explicit: boolean) {
    const conversationId = next.conversation.id;
    const pending = this.pendingSubmissions.get(conversationId);
    const containsRun = (runId: string) => next.turns.some(row => row.run.id === runId || row.proposals.some(proposal => proposal.childRunId === runId));
    const requests: { path: string; turnId?: string; runId: string; proposalId?: string }[] = [];
    if (pending?.kind !== 'conversation' && pending?.turnId && pending.runId && !next.turns.some(row => row.id === pending.turnId)) requests.push({ path: `${ROOT}/${conversationId}/turns/${pending.turnId}`, turnId: pending.turnId, runId: pending.runId, proposalId: pending.proposalId });
    for (const pointer of this.pendingControls.values()) if (pointer.conversationId === conversationId && (explicit || pointer.reads <= 20) && !containsRun(pointer.runId) && !requests.some(request => request.runId === pointer.runId)) requests.push({ path: `${ROOT}/${conversationId}/turns/by-run/${pointer.runId}`, runId: pointer.runId });
    for (const request of requests) {
      if (containsRun(request.runId)) continue;
      try {
        const body = object(await this.http.request('GET', request.path)); this.current(epoch);
        if (view !== this.view || readVersion !== this.readVersion) return next;
        const original = turn(body.turn, this.options.personaId);
        if (request.turnId && original.id !== request.turnId || original.run.id !== request.runId && !original.proposals.some(proposal => proposal.childRunId === request.runId && (!request.proposalId || proposal.id === request.proposalId))) throw new PersonalRuntimeError('åŽŸè¯·æ±‚ä¸Žå¯¹è¯çš„ç»‘å®šæš‚æ—¶æ— æ³•æ ¸å¯¹ï¼Œè¯·ä¿ç•™åŽŸç¼–å·ã€‚');
        next = { ...next, turns: mergeTurns(next.turns, [original], true) };
      } catch (error) {
        this.current(epoch); if (view !== this.view || readVersion !== this.readVersion) return next;
        if (authorizationLost(error) || error instanceof PersonalHistoryOrderError) throw error;
        // Missing or unreadable history is not evidence of non-admission. Keep
        // the original pointer; only an authorized original receipt resolves it.
      }
    }
    return next;
  }
  private async readCurrent(showError: boolean) {
    if (this.accessDenied) return;
    const conversationId = this.snapshot.currentConversationId;
    if (!conversationId) return;
    const epoch = this.epoch, view = this.view, readVersion = ++this.readVersion;
    try {
      this.countControlRead(conversationId);
      let next = detail(await this.http.request('GET', `${ROOT}/${conversationId}`), conversationId, this.options.personaId);
      this.current(epoch); if (view !== this.view || readVersion !== this.readVersion) return;
      const pageTurnIds = next.turns.map(row => row.id);
      next = await this.readPendingTurns(next, epoch, view, readVersion, showError);
      this.current(epoch); if (view !== this.view || readVersion !== this.readVersion) return;
      await this.readControlReceipts(next, epoch, view, readVersion, false);
      this.current(epoch); if (view !== this.view || readVersion !== this.readVersion) return;
      this.acceptDetail(next, 'tail', showError && !!this.snapshot.olderTurnsError, pageTurnIds);
    } catch (error) {
      if (!this.disposed && epoch === this.epoch && view === this.view && !this.revokeAccess(error) && showError) this.publish({ error: errorText(error, 'æš‚æ—¶è¿žä¸ä¸ŠæœåŠ¡ï¼Œå·²ä¿ç•™ä¸Šæ¬¡è¯»å–çš„çŠ¶æ€ã€‚') });
      throw error;
    }
  }
  private countControlRead(conversationId: string) {
    for (const pending of this.pendingControls.values()) {
      if (pending.conversationId !== conversationId) continue;
      pending.reads++;
      if (pending.reads >= 20) this.publish({ error: unknownControl });
    }
  }
  private controlRunIds(conversationId: string | null) { return [...new Set([...this.pendingControls.values()].filter(row => row.conversationId === conversationId).map(row => row.runId))]; }
  private async readControlReceipts(next: PersonalConversationDetail, epoch: number, view: number, readVersion: number, discover: boolean) {
    const runs = next.turns.flatMap(turn => [turn.run, ...turn.proposals.flatMap(proposal => proposal.childRun ? [proposal.childRun] : [])]);
    // History is bounded. A retained pointer outside that window must not keep
    // an idle conversation polling forever, and another run cannot resolve it.
    for (const pending of this.pendingControls.values()) {
      if (pending.conversationId !== next.conversation.id) continue;
      if (pending.reads >= 20 && !runs.some(run => run.id === pending.runId)) this.publish({ error: orphanControl });
    }
    for (const original of runs) {
      const known = [...this.pendingControls.values()].filter(row => row.conversationId === next.conversation.id && row.runId === original.id);
      if (!known.length && !(discover && ['paused', 'pausing', 'cancel_requested'].includes(original.state))) continue;
      const body = object(await this.http.request('GET', `/runtime/runs/${original.id}/inputs`));
      this.current(epoch); if (view !== this.view || readVersion !== this.readVersion) return;
      if (!Array.isArray(body.inputs)) throw new PersonalRuntimeError('åŽŸæ“ä½œå›žæ‰§æš‚æ—¶æ— æ³•æ ¸å¯¹ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
      const inputs = body.inputs.map(object).filter(input => input.runId === original.id && typeof input.messageId === 'string' && UUID.test(input.messageId) && ['pause', 'resume', 'cancel'].includes(String(input.kind)));
      if (discover) {
        const latest = inputs.at(-1);
        if (latest && (latest.receipt === 'received' || latest.kind === 'resume' && latest.receipt === 'applied' && original.state === 'paused') && !this.pendingControls.has(latest.messageId as string)) this.pendingControls.set(latest.messageId as string, { conversationId: next.conversation.id, runId: original.id, messageId: latest.messageId as string, kind: latest.kind as PersonalControlKind, baselineRevision: original.revision, reads: 0 });
      }
      for (const pending of [...this.pendingControls.values()].filter(row => row.conversationId === next.conversation.id && row.runId === original.id)) {
        if (!known.includes(pending)) pending.reads++;
        const receipt = inputs.find(input => input.messageId === pending.messageId && input.kind === pending.kind);
        const resumeOutstanding = pending.kind === 'resume' && original.state === 'interrupted' && !['applied', 'rejected', 'superseded'].includes(String(receipt?.receipt ?? ''));
        const terminal = ['succeeded', 'failed', 'cancelled', 'interrupted'].includes(original.state) && !resumeOutstanding;
        const advanced = typeof original.revision === 'number' && typeof pending.baselineRevision === 'number' && original.revision > pending.baselineRevision;
        const target = pending.kind === 'resume' ? !['paused', 'pausing'].includes(original.state) || advanced : pending.kind === 'pause' ? original.state === 'paused' : ['cancel_requested', 'cancelled'].includes(original.state);
        if (terminal || receipt?.receipt === 'rejected' || receipt?.receipt === 'superseded' || receipt?.receipt === 'applied' && (target || /^(MAX_STEPS_REACHED|BUDGET_BLOCKED)/.test(original.reason ?? ''))) {
          this.pendingControls.delete(pending.messageId);
          if (receipt?.receipt === 'rejected' || receipt?.receipt === 'superseded') this.publish({ error: 'åŽŸæ“ä½œæ²¡æœ‰ç”Ÿæ•ˆï¼Œè¯·æ ¸å¯¹å½“å‰è¿è¡Œå’Œæ‰§è¡Œç»è¿‡ã€‚' });
        } else if (pending.reads >= 20) this.publish({ error: unknownControl });
      }
    }
    this.savePointer();
  }
  refresh = async () => {
    if (this.snapshot.refreshing || this.accessDenied) return;
    const epoch = this.epoch;
    this.publish({ refreshing: true, error: null });
    try { await this.readCurrent(true); }
    catch { /* Error is reflected without replaying an effect. */ }
    finally { if (!this.disposed && epoch === this.epoch) { this.publish({ refreshing: false }); this.schedule(); } }
  };
  private beginMutation() {
    if (this.disposed) throw new PersonalRuntimeError(changedAccount);
    if (this.accessDenied) throw new PersonalRuntimeError(revokedAccess);
    if (this.snapshot.loading) throw new PersonalRuntimeError('å¯¹è¯æ­£åœ¨è¯»å–ï¼Œè¯·ç¨å€™ã€‚');
    if (this.options.personaId && !this.memberServiceVerified) throw new PersonalRuntimeError('å½“å‰æœåŠ¡å°šæœªæ”¯æŒæ­¤æˆå‘˜çš„ç‹¬ç«‹å¯¹è¯ï¼Œè¯·å…ˆé‡æ–°è¯»å–å¹¶æ ¸å¯¹æœåŠ¡ç‰ˆæœ¬ã€‚');
    if (this.mutation) throw new PersonalRuntimeError('ä¸Šä¸€é¡¹æ“ä½œè¿˜åœ¨æ ¸å¯¹ï¼Œè¯·ç¨å€™ã€‚');
    this.mutation = true; this.publish({ working: true, error: null }); return this.epoch;
  }
  private endMutation(epoch: number) { if (!this.disposed && epoch === this.epoch) { this.mutation = false; this.publish({ working: false }); this.schedule(); } }
  private setPending(pending: PersonalPendingSubmission | null) {
    if (pending) this.pendingSubmissions.set(pending.conversationId, pending);
    else if (this.snapshot.currentConversationId) this.pendingSubmissions.delete(this.snapshot.currentConversationId);
    this.publish({ unknownSubmission: this.snapshot.currentConversationId ? this.pendingSubmissions.get(this.snapshot.currentConversationId) ?? null : null, unresolvedSubmissions: [...this.pendingSubmissions.values()] }); this.savePointer(!!pending);
  }
  private async createConversation(epoch: number): Promise<string> {
    const conversationId = this.nextId();
    this.options.beforeCreate?.(conversationId);
    this.publish({ currentConversationId: conversationId, detail: null, events: {}, pendingRunIds: [], unknownSubmission: null, olderTurnsCursor: null, loadingOlderTurns: false, olderTurnsError: null, turnsCursorExpired: false, readState: null, readTip: null, readStateError: null }); this.readReport = null; this.readSyncVersion++; this.view++; this.readVersion++; this.olderVersion++; this.readOlderCursors.clear(); this.coveredTurnIds.clear();
    this.setPending({ kind: 'conversation', conversationId });
    try {
      const body = object(await this.http.request('POST', ROOT, { id: conversationId, ...(this.options.personaId ? { personaId: this.options.personaId } : {}) }, {}, { keepalive: true })); this.current(epoch);
      const head = this.conversation(body.conversation);
      if (head.id !== conversationId) throw new PersonalRuntimeError('æ–°å¯¹è¯ç¼–å·æ— æ³•æ ¸å¯¹ï¼Œè¯·æŸ¥è¯¢åŽŸå¯¹è¯ã€‚');
      this.acceptDetail({ conversation: head, turns: [] }); this.setPending(null);
      return conversationId;
    } catch (error) {
      this.current(epoch);
      if (!ambiguous(error)) this.setPending(null);
      else { await this.readCurrent(false).catch(() => undefined); this.current(epoch); if (this.snapshot.detail?.conversation.id === conversationId) return conversationId; }
      throw new PersonalRuntimeError(ambiguous(error) ? unknownMessage : errorText(error, 'æ–°å¯¹è¯æ²¡æœ‰å»ºç«‹ï¼Œè¯·ç¨åŽå†è¯•ã€‚'));
    }
  }
  newConversation = async () => {
    const epoch = this.beginMutation();
    try { await this.createConversation(epoch); }
    catch (error) { if (!this.disposed && epoch === this.epoch) this.publish({ error: errorText(error, 'æ–°å¯¹è¯æ²¡æœ‰å»ºç«‹ï¼Œè¯·é‡æ–°è¯»å–ã€‚') }); throw error; }
    finally { this.endMutation(epoch); }
  };
  deleteConversation = async (conversationId: string) => {
    if (this.options.personaId) throw new PersonalRuntimeError(personalPrivateMutationRefused('delete'));
    id(conversationId);
    const head = this.snapshot.conversations.find(row => row.id === conversationId)
      ?? (this.snapshot.detail?.conversation.id === conversationId ? this.snapshot.detail.conversation : undefined);
    if (!head) throw new PersonalRuntimeError('要删除的对话不在当前列表中，请重新读取。');
    // Member-bound threads stay outside the personal-private delete entry even if listed by id.
    if (conversationIsMemberBound(head.personaId)) throw new PersonalRuntimeError(personalPrivateMutationRefused('delete'));
    const epoch = this.beginMutation();
    let openNext: string | null = null;
    try {
      const body = object(await this.http.request('DELETE', `${ROOT}/${conversationId}`, { expectedRevision: head.revision }));
      this.current(epoch);
      const tombstone = deletionRow(body.deletion, conversationId);
      tombstone.deletionMarker = parseDeletionMarkerHonesty((body as { deletionMarker?: unknown }).deletionMarker) ?? pendingDeletionMarkerHonesty();
      this.knownDeletions.set(conversationId, tombstone);
      for (const [messageId, pending] of [...this.pendingControls.entries()]) {
        if (pending.conversationId === conversationId) this.pendingControls.delete(messageId);
      }
      this.pendingSubmissions.delete(conversationId);
      const conversations = this.snapshot.conversations.filter(row => row.id !== conversationId);
      if (this.snapshot.currentConversationId === conversationId) {
        this.view++; this.readVersion++; this.olderVersion++; this.readOlderCursors.clear(); this.coveredTurnIds.clear();
        this.readReport = null; this.readSyncVersion++;
        this.publish({
          conversations, currentConversationId: null, detail: null, events: {}, pendingRunIds: [],
          unknownSubmission: null, unresolvedSubmissions: [...this.pendingSubmissions.values()],
          olderTurnsCursor: null, loadingOlderTurns: false, olderTurnsError: null, turnsCursorExpired: false,
          readState: null, readTip: null, readStateError: null, error: null,
        });
        this.savePointer();
        openNext = conversations[0]?.id ?? null;
      } else {
        this.publish({ conversations, unresolvedSubmissions: [...this.pendingSubmissions.values()], error: null });
        this.savePointer();
      }
    } catch (error) {
      if (!this.disposed && epoch === this.epoch && !this.revokeAccess(error)) this.publish({ error: errorText(error, '对话没有删除，请重新读取后再确认。') });
      throw error instanceof PersonalRuntimeError ? error : new PersonalRuntimeError(errorText(error, '对话没有删除，请重新读取后再确认。'));
    } finally { this.endMutation(epoch); }
    if (openNext) await this.openConversation(openNext);
  };
  forkConversation = async (throughTurnId: string) => {
    if (this.options.personaId) throw new PersonalRuntimeError(personalPrivateMutationRefused('fork'));
    id(throughTurnId);
    const epoch = this.beginMutation();
    let forkedId: string | null = null;
    try {
      const sourceId = this.snapshot.currentConversationId;
      if (!sourceId || !this.snapshot.detail || this.snapshot.detail.conversation.id !== sourceId) throw new PersonalRuntimeError('请先打开要另开的原对话。');
      if (conversationIsMemberBound(this.snapshot.detail.conversation.personaId)) throw new PersonalRuntimeError(personalPrivateMutationRefused('fork'));
      let guard = 0;
      while (this.snapshot.olderTurnsCursor && !this.snapshot.turnsCursorExpired && guard++ < 64) {
        const cursor = this.snapshot.olderTurnsCursor;
        await this.loadOlderTurns();
        this.current(epoch);
        if (this.snapshot.currentConversationId !== sourceId) throw new PersonalRuntimeError('另开对话期间原对话已切换，请重新核对。');
        if (this.snapshot.olderTurnsError) throw new PersonalRuntimeError(this.snapshot.olderTurnsError);
        if (this.snapshot.olderTurnsCursor === cursor) throw new PersonalRuntimeError('更早记录没有前进，请重新读取后再另开对话。');
      }
      if (this.snapshot.olderTurnsCursor) throw new PersonalRuntimeError('另开对话前需要先加载更早记录，以核对完整前缀。');
      const turns = this.snapshot.detail?.turns ?? [];
      const { digest } = await computePersonalForkSourceDigest(sourceId, throughTurnId, turns);
      const conversationId = this.nextId(), requestId = this.nextId();
      const body = object(await this.http.request('POST', `${ROOT}/${sourceId}/forks`, {
        id: conversationId, requestId, throughTurnId, expectedSourceDigest: digest,
      }));
      this.current(epoch);
      const head = this.conversation(body.conversation);
      if (head.id !== conversationId) throw new PersonalRuntimeError('另开对话编号无法核对，请查询原对话。');
      forkReceipt(body.fork, conversationId, requestId, throughTurnId);
      // Zero new Run: forked thread references the source prefix only.
      this.acceptDetail({ conversation: head, turns: [] }, 'replace', true);
      forkedId = conversationId;
    } catch (error) {
      if (!this.disposed && epoch === this.epoch && !this.revokeAccess(error)) this.publish({ error: errorText(error, '另开对话没有完成，请重新读取原对话。') });
      throw error instanceof PersonalRuntimeError ? error : new PersonalRuntimeError(errorText(error, '另开对话没有完成，请重新读取原对话。'));
    } finally { this.endMutation(epoch); }
    if (forkedId) await this.openConversation(forkedId);
  };
  send = async (message: PersonalRuntimeMessage, prepare?: () => Promise<void>) => {
    const text = message.text.trim();
    if (!text || Array.from(text).length > 4000) throw new PersonalRuntimeError('è¯·å¡«å†™ä¸è¶…è¿‡ 4000 å­—çš„è¯·æ±‚ã€‚');
    if (message.scope) { id(message.scope.projectId); if (message.scope.branchId) id(message.scope.branchId); if (message.scope.targetObjectId) id(message.scope.targetObjectId); }
    if (this.snapshot.unknownSubmission?.conversationId === this.snapshot.currentConversationId) throw new PersonalRuntimeError(unknownMessage);
    if (this.snapshot.detail?.turns.some(personalTurnActive)) throw new PersonalRuntimeError('å½“å‰å¯¹è¯è¿˜åœ¨å¤„ç†ï¼Œè¯·å…ˆæŸ¥çœ‹è¿›åº¦æˆ–æ–°å»ºå¯¹è¯ã€‚');
    if (this.options.personaId && this.snapshot.currentConversationId && !this.snapshot.detail) throw new PersonalRuntimeError('æˆå‘˜å¯¹è¯å°šæœªæ ¸å¯¹ï¼Œè¯·å…ˆé‡æ–°è¯»å–åŽŸè®°å½•ã€‚');
    const epoch = this.beginMutation();
    const frozenConversation = this.snapshot.currentConversationId, frozenView = this.view, frozenRevision = this.snapshot.detail?.conversation.revision;
    const frozenScope = message.scope ? { ...message.scope } : undefined, useMemories = !this.options.personaId && message.useMemories !== false;
    try {
      if (prepare) await prepare(); this.current(epoch);
      if (this.snapshot.currentConversationId !== frozenConversation || this.view !== frozenView || this.snapshot.detail?.conversation.revision !== frozenRevision) throw new PersonalRuntimeError('å‡†å¤‡æœŸé—´å¯¹è¯èº«ä»½æˆ–ç‰ˆæœ¬å·²å˜åŒ–ï¼ŒåŽŸè¾“å…¥å·²ä¿ç•™ï¼Œè¯·é‡æ–°æ ¸å¯¹åŽå‘é€ã€‚');
      const conversationId = frozenConversation ?? await this.createConversation(epoch);
      this.current(epoch);
      const turnId = this.nextId(), runId = this.nextId();
      this.setPending({ kind: 'message', conversationId, turnId, runId });
      try {
        const body = object(await this.http.request('POST', `${ROOT}/${conversationId}/messages`, { id: turnId, runId, text, ...(frozenScope ?? {}), useMemories }, {}, { keepalive: true }));
        this.current(epoch); const accepted = turn(body.turn, this.options.personaId);
        if (accepted.id !== turnId || accepted.run.id !== runId) throw new PersonalRuntimeError('åŽŸè¯·æ±‚ç¼–å·æ— æ³•æ ¸å¯¹ï¼Œè¯·æŸ¥è¯¢åŽŸå¯¹è¯ã€‚');
        this.readVersion++; this.setPending(null);
        if (this.snapshot.currentConversationId === conversationId && this.snapshot.detail) this.acceptDetail({ ...this.snapshot.detail, turns: [...this.snapshot.detail.turns.filter(row => row.id !== accepted.id), accepted] }, 'receipt');
      } catch (error) {
        this.current(epoch);
        if (!ambiguous(error)) this.setPending(null);
        else { await this.readCurrent(false).catch(() => undefined); this.current(epoch); if (!this.snapshot.unknownSubmission) return; }
        throw new PersonalRuntimeError(ambiguous(error) ? unknownMessage : errorText(error, 'è¯·æ±‚æ²¡æœ‰è¢«æŽ¥æ”¶ï¼Œè¯·æ£€æŸ¥èŒƒå›´åŽå†è¯•ã€‚'));
      }
    } catch (error) { if (!this.disposed && epoch === this.epoch) this.publish({ error: errorText(error, 'è¯·æ±‚æ²¡æœ‰å®Œæˆï¼Œè¯·æ ¸å¯¹åŽŸè®°å½•ã€‚') }); throw error; }
    finally { this.endMutation(epoch); }
  };
  controlRun = async (turnId: string, kind: 'pause' | 'resume' | 'cancel', childRunId?: string) => {
    const selected = this.snapshot.detail?.turns.find(row => row.id === turnId);
    const original = childRunId ? selected?.proposals.find(row => row.childRun?.id === childRunId)?.childRun : selected?.run;
    if (!original) throw new PersonalRuntimeError('åŽŸè¿è¡Œä¸åœ¨å½“å‰å¯¹è¯ä¸­ï¼Œè¯·é‡æ–°è¯»å–ã€‚');
    if (kind === 'resume' && original.state === 'waiting_external') throw new PersonalRuntimeError('åŽŸæ‰§è¡Œéœ€è¦å…ˆæ ¸å¯¹ï¼Œä¸èƒ½ç›´æŽ¥é‡æ–°æ´¾å‘ã€‚');
    if ([...this.pendingControls.values()].some(row => row.runId === original.id && row.kind === kind)) throw new PersonalRuntimeError('åŽŸæ“ä½œè¿˜åœ¨æ ¸å¯¹ï¼Œè¯·å…ˆé‡æ–°è¯»å–å›žæ‰§ã€‚');
    const messageId = this.nextId(), conversationId = this.snapshot.currentConversationId!, intentEpoch = this.epoch;
    await this.command(async () => {
      this.pendingControls.set(messageId, { conversationId, runId: original.id, messageId, kind, baselineRevision: original.revision, reads: 0 });
      this.publish({ pendingRunIds: this.controlRunIds(conversationId) }); this.savePointer(true);
      try { return await this.http.request('POST', `/runtime/runs/${original.id}/inputs`, { messageId, kind, expectedPlanRevision: original.planRevision }); }
      catch (error) { if (!this.disposed && intentEpoch === this.epoch && !ambiguous(error)) { this.pendingControls.delete(messageId); this.publish({ pendingRunIds: this.controlRunIds(conversationId) }); this.savePointer(); } throw error; }
    });
  };
  reviewProposal = async (turnId: string, proposalId: string, decision: 'confirm' | 'reject') => {
    const proposal = this.snapshot.detail?.turns.find(row => row.id === turnId)?.proposals.find(row => row.id === proposalId);
    const conversationId = this.snapshot.currentConversationId;
    if (!proposal || !conversationId || proposal.state !== 'pending') throw new PersonalRuntimeError('è¿™ä»½ææ¡ˆå·²æ”¹å˜ï¼Œè¯·é‡æ–°è¯»å–åŽå®¡é˜…ã€‚');
    if (this.snapshot.unknownSubmission?.conversationId === conversationId) throw new PersonalRuntimeError(unknownMessage);
    if (decision === 'confirm' && !personalImageQuote(proposal)) throw new PersonalRuntimeError('åŽŸææ¡ˆç¼ºå°‘å®Œæ•´è´¹ç”¨æŠ¥ä»·ï¼Œè¯·é‡æ–°æå‡ºå›¾ç‰‡è¯·æ±‚ã€‚è¿™æ¬¡ä¸ä¼šå¼€å§‹åˆ¶ä½œã€‚');
    const messageId = this.nextId(), intentEpoch = this.epoch;
    await this.command(async () => {
      this.setPending({ kind: 'proposal', conversationId, turnId, runId: proposal.childRunId, proposalId, messageId, decision });
      try { return await this.http.request('POST', `${ROOT}/${conversationId}/proposals/${proposalId}/${decision}`, { messageId, expectedRevision: proposal.revision, ...(decision === 'confirm' ? { quoteToken: proposal.quoteToken } : {}) }); }
      catch (error) { if (!this.disposed && intentEpoch === this.epoch && !ambiguous(error)) this.setPending(null); throw error; }
    });
  };
  private async command(write: () => Promise<unknown>) {
    const epoch = this.beginMutation();
    try { await write(); this.current(epoch); await this.readCurrent(true); }
    catch (error) { if (!this.disposed && epoch === this.epoch) { this.publish({ error: errorText(error, 'æ“ä½œå›žæ‰§å°šæœªæ ¸å®žï¼Œè¯·é‡æ–°è¯»å–åŽŸä»»åŠ¡ã€‚æ²¡æœ‰è‡ªåŠ¨é‡è¯•ã€‚') }); await this.readCurrent(false).catch(() => undefined); } throw error; }
    finally { this.endMutation(epoch); }
  }
  loadEvents = async (runId: string) => {
    if (this.accessDenied) return;
    const valid = this.snapshot.detail?.turns.some(row => row.run.id === runId || row.proposals.some(proposal => proposal.childRun?.id === runId));
    if (!valid) throw new PersonalRuntimeError('åŽŸè¿è¡Œä¸åœ¨å½“å‰å¯¹è¯ä¸­ã€‚');
    const epoch = this.epoch, view = this.view;
    const previous = this.snapshot.events[runId] ?? [], after = previous.at(-1)?.seq ?? 0;
    try {
      const body = object(await this.http.request('GET', `/runtime/runs/${runId}/events?after=${after}`)); this.current(epoch);
      if (view !== this.view || !Array.isArray(body.events)) return;
      const bySequence = new Map(previous.map(event => [event.seq, event]));
      for (const value of body.events) { const event = object(value); if (event.runId === runId && Number.isSafeInteger(event.seq) && typeof event.eventType === 'string') bySequence.set(event.seq as number, event as PersonalRunEvent); }
      this.publish({ events: { ...this.snapshot.events, [runId]: [...bySequence.values()].sort((a, b) => a.seq - b.seq) } });
    } catch (error) { if (!this.disposed && epoch === this.epoch && view === this.view && !this.revokeAccess(error)) this.publish({ error: errorText(error, 'æ‰§è¡Œç»è¿‡æš‚æ—¶æ²¡æœ‰è¯»å‡ºæ¥ï¼Œè¯·ç¨åŽå†æŸ¥ã€‚') }); }
  };
}
