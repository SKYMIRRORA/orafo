import { api, OrafoApiError } from './http';
import { getSessionScope } from './session-scope';
import { shownError } from './shown-error';

export type DecisionQuestion = { type: 'choice' | 'noul' | 'score'; instructions?: string; criteria?: Record<string, string> | string[] };
export type DecisionInput = { state: unknown; questions: Record<string, DecisionQuestion>; configurationId?: string; quoteCredits?: number };
export type DecisionQuote = { configurationId: string; version: string; model: string; credits: number; inputTokenBound: number; inputCreditsPerMillion: number };
export type DecisionAnswer = { type: string; choice?: string; noul?: number; score?: number; confidence?: number; probabilities?: Record<string, number> };
export type DecisionResult = { model: string; request_id: string; answers: Record<string, DecisionAnswer>; input_tokens: number; usage_reported: boolean };
export type DecisionIntent = { schemaVersion: 1; identity: string; modelId: string; id: string; sessionId: string; projectId: string; branchId: string; goal: string; decision: DecisionInput; quote: DecisionQuote };
type DecisionRun = { id: string; sessionId: string; modality: string; state: string; reason?: string; goal: string; decision?: DecisionInput; scope: { workspaceId: string; actorId: string; projectId: string; branchId: string }; result?: { decision?: DecisionResult } };
export type DecisionAttempt = { operationId: string; runId: string; step: number; status: string; error?: { code: string; certainty: string }; request: { decision?: DecisionInput }; result?: { decision?: DecisionResult } };
export type DecisionReceipt = { run: DecisionRun; attempts: DecisionAttempt[] };
export type DecisionJournal = { read(): string | null; write(value: string): void };
export class DecisionNotSubmittedError extends Error {}
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const sha = /^[0-9a-f]{64}$/;
const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value);
function canonical(value: unknown): string {
  if (Array.isArray(value)) return `[${value.map(canonical).join(',')}]`;
  if (object(value)) return `{${Object.keys(value).sort().map(key => `${JSON.stringify(key)}:${canonical(value[key])}`).join(',')}}`;
  return JSON.stringify(value);
}
function current(identity: string) {
  const scope = getSessionScope();
  if (scope.phase !== 'active' || scope.identity !== identity) throw new Error('账号或工作室已变化，请回到原账号核对决策任务。');
}
function captureScope(identity: string) {
  const generation = getSessionScope().generation;
  const assertCurrent = () => { current(identity); if (getSessionScope().generation !== generation) throw new Error('原会话已改变，请在当前会话读取原决策任务；没有继续原发送。'); };
  assertCurrent(); return assertCurrent;
}
export function parseDecisionInput(state: string, questions: string): DecisionInput {
  let input: DecisionInput;
  try { input = { state: JSON.parse(state), questions: JSON.parse(questions) }; } catch { throw new Error('请先把判断材料和问题填写为有效 JSON。'); }
  if (!object(input.questions) || Object.keys(input.questions).length < 1 || Object.keys(input.questions).length > 16) throw new Error('请填写1到16个具名问题。');
  if (new TextEncoder().encode(JSON.stringify(input)).length > 62000) throw new Error('判断材料和问题过长，请缩短后重新报价。');
  for (const [id, q] of Object.entries(input.questions)) {
    if (!id.trim() || !object(q) || !['choice', 'noul', 'score'].includes(q.type) || Object.keys(q).some(key => !['type', 'instructions', 'criteria'].includes(key)) || q.instructions !== undefined && typeof q.instructions !== 'string') throw new Error('问题只接受具名的 choice、noul 或 score 类型。');
    if (q.type === 'choice' && (!object(q.criteria) || Object.keys(q.criteria).length < 1 || Object.keys(q.criteria).length > 255 || Object.values(q.criteria).some(value => typeof value !== 'string'))) throw new Error('choice 的 criteria 需填写选项及说明。');
    if (q.type === 'score' && (!Array.isArray(q.criteria) || q.criteria.length < 2 || q.criteria.length > 255 || q.criteria.some(value => typeof value !== 'string'))) throw new Error('score 的 criteria 需填写至少两个等级说明。');
  }
  return input;
}
function validQuote(q: DecisionQuote) {
  return object(q) && sha.test(q.configurationId) && typeof q.version === 'string' && !!q.version && typeof q.model === 'string' && !!q.model && Number.isSafeInteger(q.credits) && q.credits > 0 && Number.isSafeInteger(q.inputTokenBound) && q.inputTokenBound > 0 && Number.isSafeInteger(q.inputCreditsPerMillion) && q.inputCreditsPerMillion > 0;
}
export async function quoteDecision(identity: string, projectId: string, branchId: string, input: DecisionInput): Promise<DecisionQuote> {
  const assertCurrent = captureScope(identity);
  const quote = await api.request<DecisionQuote>('POST', '/runtime/decision-quotes', { projectId, branchId, input }, undefined, { assertCurrent });
  assertCurrent();
  if (!validQuote(quote)) throw new Error('决策报价回执不完整，本次不能派发。');
  return quote;
}
export function buildDecisionIntent(input: Omit<DecisionIntent, 'schemaVersion' | 'id' | 'sessionId' | 'decision'> & { decision: DecisionInput }): DecisionIntent {
  if (!validQuote(input.quote) || !uuid.test(input.projectId) || !uuid.test(input.branchId) || !input.goal.trim() || input.goal.length > 32000) throw new Error('决策工程、目标或报价不完整。');
  return { ...structuredClone(input), schemaVersion: 1, id: crypto.randomUUID(), sessionId: crypto.randomUUID(), decision: { ...structuredClone(input.decision), configurationId: input.quote.configurationId, quoteCredits: input.quote.credits } };
}
export function parseDecisionIntent(raw: string): DecisionIntent {
  const input = JSON.parse(raw) as DecisionIntent;
  if (!object(input) || input.schemaVersion !== 1 || !uuid.test(input.id) || !uuid.test(input.sessionId) || !uuid.test(input.projectId) || !uuid.test(input.branchId) || typeof input.identity !== 'string' || input.identity.split(':').length !== 2 || typeof input.modelId !== 'string' || typeof input.goal !== 'string' || !object(input.decision) || !validQuote(input.quote) || input.decision.configurationId !== input.quote.configurationId || input.decision.quoteCredits !== input.quote.credits) throw new Error('原决策请求无法完整读取，请保留原记录。');
  parseDecisionInput(JSON.stringify(input.decision.state), JSON.stringify(input.decision.questions));
  return input;
}
function matchesRun(intent: DecisionIntent, run: DecisionRun) {
  const [workspace, actor] = intent.identity.split(':');
  return run?.id === intent.id && run.sessionId === intent.sessionId && run.modality === 'decision' && run.scope?.workspaceId === workspace && run.scope.actorId === actor && run.scope.projectId === intent.projectId && run.scope.branchId === intent.branchId && run.goal === intent.goal && canonical(run.decision) === canonical(intent.decision);
}
export async function readDecision(intent: DecisionIntent, assertCurrent = captureScope(intent.identity)): Promise<DecisionReceipt> {
  assertCurrent();
  const run = await api.request<DecisionRun>('GET', `/runtime/runs/${encodeURIComponent(intent.id)}`, undefined, undefined, { assertCurrent });
  assertCurrent();
  if (!matchesRun(intent, run)) throw new Error('读取的决策任务与原请求不一致，没有重新提交。');
  const { attempts } = await api.request<{ attempts: DecisionAttempt[] }>('GET', `/runtime/runs/${encodeURIComponent(intent.id)}/attempts`, undefined, undefined, { assertCurrent });
  assertCurrent();
  if (!Array.isArray(attempts) || attempts.length > 1 || attempts.some(a => a.runId !== intent.id || a.step !== 1 || a.operationId !== `${intent.id}-step-0001` || canonical(a.request?.decision) !== canonical(intent.decision))) throw new Error('原决策执行回执不一致，请保留原编号。');
  return { run, attempts };
}
export async function submitDecision(intent: DecisionIntent, journal: DecisionJournal): Promise<DecisionReceipt> {
  const assertCurrent = captureScope(intent.identity);
  if (typeof navigator === 'undefined' || !navigator.locks) throw new DecisionNotSubmittedError('当前浏览器无法锁定本次请求，本次没有发送。');
  return navigator.locks.request(`orafo-decision:${intent.identity}:${intent.modelId}`, { mode: 'exclusive', ifAvailable: true }, async lock => {
    assertCurrent();
    if (!lock) throw new DecisionNotSubmittedError('另一个标签页正在核对本次决策请求，本次没有发送。');
    return submitLockedDecision(intent, journal, assertCurrent);
  });
}
async function submitLockedDecision(intent: DecisionIntent, journal: DecisionJournal, assertCurrent: () => void): Promise<DecisionReceipt> {
  assertCurrent();
  const encoded = JSON.stringify(intent);
  const old = journal.read();
  if (old !== null) {
    if (canonical(parseDecisionIntent(old)) !== canonical(intent)) throw new Error('已有另一份决策请求待核对，请先读取原任务。');
    return readDecision(intent, assertCurrent);
  }
  try {
    journal.write(encoded);
    if (journal.read() !== encoded) throw new Error('journal readback mismatch');
  } catch { throw new DecisionNotSubmittedError('无法保存原决策请求，本次没有发送。'); }
  assertCurrent();
  const request = { id: intent.id, sessionId: intent.sessionId, projectId: intent.projectId, branchId: intent.branchId, goal: intent.goal, modality: 'decision', mode: 'delegate', budget: { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 0, maxOutputTokens: 128, maxDurationSeconds: 600 }, decision: intent.decision };
  try {
    const run = await api.request<DecisionRun>('POST', '/runtime/runs', request, undefined, { assertCurrent });
    assertCurrent();
    if (!matchesRun(intent, run)) throw new Error('决策接单回执与原请求不一致，请只读取原任务。');
  } catch (error) {
    assertCurrent();
    // Even a malformed success or an interrupted response retains the marker.
    // This function never retries the POST, including after reload.
    if (error instanceof OrafoApiError && error.status > 0 && error.status < 500) throw error;
    return readDecision(intent, assertCurrent);
  }
  return readDecision(intent, assertCurrent);
}
export function decisionError(error: unknown): string {
  if (error instanceof OrafoApiError && error.status === 404) return '当前服务尚未提供决策入口，或原任务暂未找到。保留原请求，部署兼容版本后读取原编号。';
  if (error instanceof OrafoApiError && ['PRICE_UNAVAILABLE', 'PROVIDER_NOT_CONFIGURED'].includes(error.code)) return '管理员尚未启用决策通道及版本化价格，当前不能派发。';
  return shownError(error, '原决策结果尚未确认，请保留编号并读取原任务。');
}
