import { api, OrafoApiError } from './http';
import { browserOperationSlots, type BrowserOperationSlots } from './browser-operation-slots';
import { requireBrowserSlotLock } from './browser-slot-lock';
import { getSessionScope } from './session-scope';
import type { Session } from './types';

export const supportCategories = { bug: '功能问题', idea: '改进建议', billing: '积分与账单', other: '其他反馈', business: '合作咨询' } as const;
export type SupportCategory = keyof typeof supportCategories;
export type SupportDraft = { category: SupportCategory; title: string; body: string; contact: string; projectId: string };
export type SupportInput = SupportDraft & { requestId: string };

/** R-1029-02 W14：在已读取的本人记录里按标题/受理编号/请求编号/类型检索。 */
export function filterSupportFeedback(items: SupportFeedback[], needle: string): SupportFeedback[] {
  if (!needle) return items;
  const value = needle.toLocaleLowerCase();
  return items.filter(item => [item.title, item.id, item.requestId, item.category].some(part => part.toLocaleLowerCase().includes(value)));
}
export type SupportFeedback = SupportInput & { id: string; userId: string; status: 'received'; createdAt: string;processing?:{operationId:string;feedbackId:string;revision:number;state:'received'|'processing'|'needs_information'|'resolved';reply:string;updatedAt:string} };
export type SupportPending = { version: 1; workspaceId: string; actorId: string; input: SupportInput };
export const emptySupportDraft: SupportDraft = { category: 'bug', title: '', body: '', contact: '', projectId: '' };
const uuid = (value: unknown): value is string => typeof value === 'string' && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value);
const row = (value: unknown): Record<string, unknown> | null => value !== null && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : null;
const text = (value: unknown): value is string => typeof value === 'string' && !value.includes('\0') && !Array.from(value).some(char => { const code = char.codePointAt(0)!; return code >= 0xd800 && code <= 0xdfff; });
// Match Go strings.TrimSpace rather than JavaScript's additional BOM whitespace.
const trim = (value: string) => value.replace(/^[\u0009-\u000d\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+|[\u0009-\u000d\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+$/gu, '');
export function parseSupportDraft(value: unknown): SupportDraft | null {
  const item = row(value);
  if (!item || typeof item.category !== 'string' || !Object.hasOwn(supportCategories, item.category) || !['title', 'body', 'contact', 'projectId'].every(key => text(item[key]) && (item[key] as string).length <= 24000)) return null;
  return { category: item.category as SupportCategory, title: item.title as string, body: item.body as string, contact: item.contact as string, projectId: item.projectId as string };
}
export function normalizeSupportInput(value: SupportInput): SupportInput {
  const draft = parseSupportDraft(value);
  if (!draft || !uuid(value.requestId)) throw new Error('反馈内容或请求编号无法核对，尚未提交。');
  const input = { ...draft, title: trim(draft.title), body: trim(draft.body), contact: trim(draft.contact), projectId: draft.projectId.toLowerCase(), requestId: value.requestId.toLowerCase() };
  if (!input.title || Array.from(input.title).length > 120) throw new Error('请填写不超过 120 字的反馈标题。');
  if (!input.body || Array.from(input.body).length > 6000) throw new Error('请填写不超过 6000 字的反馈说明。');
  if (Array.from(input.contact).length > 200) throw new Error('联系方式不能超过 200 字。');
  if (input.projectId && !uuid(input.projectId)) throw new Error('关联工程编号须为完整工程编号，也可以留空。');
  return input;
}
export const sameSupportContent = (a: SupportDraft, b: SupportDraft) => a.category === b.category && a.title === b.title && a.body === b.body && a.contact === b.contact && a.projectId === b.projectId;
function feedback(value: unknown, actorId: string): SupportFeedback {
  const item = row(value);
  if (!item || !uuid(item.id) || item.userId !== actorId || item.status !== 'received' || typeof item.createdAt !== 'string' || !Number.isFinite(Date.parse(item.createdAt)) || typeof item.requestId !== 'string') throw new Error('反馈回执无法核对，原请求编号继续保留。');
  const input = normalizeSupportInput({ ...item, contact: item.contact ?? '', projectId: item.projectId ?? '' } as SupportInput);
  if (!sameSupportContent(input, { ...item, contact: item.contact ?? '', projectId: item.projectId ?? '' } as SupportDraft) || input.requestId !== item.requestId) throw new Error('反馈回执内容无法核对，原请求编号继续保留。');
  let processing:SupportFeedback['processing'];if(item.processing!==undefined){const value=row(item.processing);if(!value||!uuid(value.operationId)||value.feedbackId!==item.id||!Number.isSafeInteger(value.revision)||Number(value.revision)<1||!['received','processing','needs_information','resolved'].includes(String(value.state))||typeof value.reply!=='string'||typeof value.updatedAt!=='string')throw new Error('反馈处理记录无法核对');processing=value as SupportFeedback['processing']}
  return { ...input, id: item.id, userId: actorId, status: 'received', createdAt: item.createdAt,...(processing?{processing}:{}) };
}
const pendingKey = (session: Session) => `orafo:support-feedback:v1:${session.workspace.id}:${session.user.id}`;
type Dependencies = { slots?: BrowserOperationSlots; http?: Pick<typeof api, 'request'>; lock?: <T>(name: string, current: () => void, action: () => Promise<T>) => Promise<T> };
async function lock<T>(name: string, current: () => void, action: () => Promise<T>): Promise<T> {
  const locks = requireBrowserSlotLock();
  return locks.request(name, { mode: 'exclusive' }, async held => { current(); if (!held || held.name !== name || held.mode !== 'exclusive') throw new Error('当前浏览器无法协调反馈窗口，尚未提交。'); return action(); });
}
/** A device-local frozen body, separate from editable drafts. No recovery path writes. */
export class SupportFeedbackJournal {
  private readonly generation = getSessionScope().generation;
  private readonly key: string;
  constructor(private readonly session: Session, private readonly live: () => boolean, private readonly deps: Dependencies = {}) { this.key = pendingKey(session); }
  private current = () => {
    const scope = getSessionScope();
    if (!this.live() || scope.phase !== 'active' || scope.identity !== `${this.session.workspace.id}:${this.session.user.id}` || scope.generation !== this.generation) throw new Error('账号、工作室或反馈窗口已变化，请在原账号查询原请求。');
  };
  private slots() { return this.deps.slots ?? browserOperationSlots; }
  private request() { return this.deps.http ?? api; }
  private locked<T>(action: () => Promise<T>) { this.current(); return (this.deps.lock ?? lock)(this.key, this.current, action); }
  private parse(raw: string | null): SupportPending | null {
    if (raw === null) return null;
    let item: Record<string, unknown> | null;
    try { item = row(JSON.parse(raw)); } catch { throw new Error('本机原反馈记录无法读取，请保留记录并查询原请求编号。'); }
    if (!item || item.version !== 1 || item.workspaceId !== this.session.workspace.id || item.actorId !== this.session.user.id || !row(item.input)) throw new Error('本机原反馈记录的身份无法核对，已暂停新提交。');
    const input = normalizeSupportInput(item.input as SupportInput);
    if (JSON.stringify(input) !== JSON.stringify(item.input)) throw new Error('本机原反馈内容无法核对，已暂停新提交。');
    return { version: 1, workspaceId: this.session.workspace.id, actorId: this.session.user.id, input };
  }
  async read() {
    this.current(); const snapshot = await this.slots().read(this.key, this.current); this.current(); return this.parse(snapshot.raw);
  }
  private async clear(entry: SupportPending) {
    return this.locked(async () => {
      const snapshot = await this.slots().read(this.key, this.current); this.current();
      if (snapshot.raw !== JSON.stringify(entry) || !await this.slots().compareAndSet(this.key, snapshot, null, this.current)) throw new Error('原反馈标识仍保留，请查询原请求后继续。');
      this.current();
    });
  }
  async submit(draft: SupportDraft) {
    this.current();
    const input = normalizeSupportInput({ ...draft, requestId: crypto.randomUUID() });
    const entry: SupportPending = { version: 1, workspaceId: this.session.workspace.id, actorId: this.session.user.id, input };
    await this.locked(async () => {
      const snapshot = await this.slots().read(this.key, this.current); this.current();
      if (this.parse(snapshot.raw)) throw new Error('上一次反馈尚未核对，请查询原请求，不会再次提交。');
      if (!await this.slots().compareAndSet(this.key, snapshot, JSON.stringify(entry), this.current)) throw new Error('另一个窗口已保留原反馈，请核对原请求。');
      this.current();
    });
    this.current();
    let value: unknown;
    try { value = await this.request().request('POST', '/support/feedback', input, undefined, { assertCurrent: this.current }); this.current(); }
    catch (cause) {
      this.current();
      // These explicit refusals have no business effect. Conflicts, unreadable
      // successes, timeouts and unknown transport outcomes keep the original ID.
      if (cause instanceof OrafoApiError && [400, 401, 403, 404].includes(cause.status) && cause.code !== 'auth_scope_changed') await this.clear(entry);
      throw cause;
    }
    const item = feedback(row(value)?.item, this.session.user.id);
    if (item.requestId !== input.requestId || !sameSupportContent(item, input)) throw new Error('受理回执与原反馈不一致，原请求编号继续保留。');
    let retained = false;
    try { await this.clear(entry); } catch { this.current(); retained = true; }
    this.current(); return { item, retained };
  }
  async recover(requestId?: string) {
    this.current();
    let pending: SupportPending | null = null, readable = true;
    try { pending = await this.read(); }
    catch (cause) { this.current(); if (!requestId) throw cause; readable = false; }
    this.current();
    const id = requestId ?? pending?.input.requestId;
    if (!uuid(id)) throw new Error('请填写原反馈请求编号。');
    const response = await this.request().request('GET', `/support/feedback/requests/${id.toLowerCase()}`, undefined, undefined, { assertCurrent: this.current }); this.current();
    const item = feedback(row(response)?.item, this.session.user.id);
    if (item.requestId !== id.toLowerCase()) throw new Error('查询回执不属于原请求，原编号继续保留。');
    let retained = !readable;
    if (pending?.input.requestId === item.requestId) {
      if (!sameSupportContent(pending.input, item)) throw new Error('原请求回执内容不一致，原编号继续保留。');
      try { await this.clear(pending); } catch { this.current(); retained = true; }
    }
    this.current(); return { item, retained };
  }
  async list(input: {before?:string;q?:string} | string = {}) {
    const options = typeof input === 'string' ? {before:input} : input;
    const query=new URLSearchParams();if(options.before)query.set('before',options.before);if(options.q)query.set('q',options.q);
    this.current(); const value = row(await this.request().request('GET', '/support/feedback'+(query.size?'?'+query.toString():''), undefined, undefined, { assertCurrent: this.current })); this.current();
    if (!value || !Array.isArray(value.items) || value.items.length > 100 || typeof value.truncated !== 'boolean') throw new Error('本人反馈列表无法核对，请重新读取。');
    const nextCursor = value.nextCursor === undefined ? '' : value.nextCursor;
    if (typeof nextCursor !== 'string' || nextCursor.length > 256) throw new Error('本人反馈列表无法核对，请重新读取。');
    const items = value.items.map(item => feedback(item, this.session.user.id));
    if (new Set(items.map(item => item.id)).size !== items.length || new Set(items.map(item => item.requestId)).size !== items.length) throw new Error('本人反馈列表含重复回执，请重新读取。');
    return { items, truncated: value.truncated, nextCursor };
  }
  async contacts() {
    this.current(); const value = row(await this.request().request('GET', '/support/contact', undefined, undefined, { assertCurrent: this.current })); this.current();
    const email = (input: unknown) => typeof input === 'string' && (input === '' || input.length <= 254 && /^[^\s<>?#\r\n]+@[^\s<>?#\r\n]+$/.test(input));
    if (!value || !email(value.email) || !email(value.businessEmail)) throw new Error('联系渠道暂时无法核对，请重新读取。');
    return { email: value.email as string, businessEmail: value.businessEmail as string };
  }
}
