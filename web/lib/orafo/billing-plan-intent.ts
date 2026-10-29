import { api, OrafoApiError, type Http } from './http';
import { browserOperationSlots, type BrowserOperationSlots } from './browser-operation-slots';
import { requireBrowserSlotLock } from './browser-slot-lock';
import type { AccountControlsClient } from './account-controls';
import type { BillingAccount, BillingPlanIntent } from './billing';

type IntentChoice = { tier: string; cycle: 'month' | 'year' };
export type PlanIntentPending = { version: 1; expectedRevision: number; choice: IntentChoice | null };
type IntentState = { revision: number | null; pending: PlanIntentPending | null; phase: 'loading' | 'ready' | 'saving' | 'unknown' | 'conflict' | 'error'; message: string };
export const EMPTY_PLAN_INTENT_STATE: IntentState = { revision: null, pending: null, phase: 'loading', message: '' };
type ScopeGuard = Pick<AccountControlsClient, 'namespace' | 'current'>;
type Dependencies = { http?: Http; slots?: BrowserOperationSlots; locks?: LockManager };
function revision(value: unknown): number { if (!Number.isSafeInteger(value) || Number(value) < 0) throw new Error('预约版本尚未核对，原选择仍保留。'); return Number(value); }
function choice(value: unknown): IntentChoice {
 if (!value || typeof value !== 'object') throw new Error('原预约选择无法核对。');
 const row = value as IntentChoice;
 if (typeof row.tier !== 'string' || !/^[a-z][a-z0-9-]{0,63}$/.test(row.tier) || !['month', 'year'].includes(row.cycle)) throw new Error('原预约选择无法核对。');
 return { tier: row.tier, cycle: row.cycle };
}
function pending(raw: string | null): PlanIntentPending | null {
 if (raw === null) return null;
 const row = JSON.parse(raw) as PlanIntentPending;
 if (row?.version !== 1 || Object.keys(row).sort().join(',') !== 'choice,expectedRevision,version') throw new Error('原预约记录无法核对，原件仍保留。');
 return { version: 1, expectedRevision: revision(row.expectedRevision), choice: row.choice === null ? null : choice(row.choice) };
}
function currentIntent(account: BillingAccount) {
 const version = revision(account.planIntentRevision), value = account.planIntent;
 if (value == null) return { revision: version, choice: null };
 if (revision(value.revision) < 1 || value.revision !== version || typeof value.updatedAt !== 'string' || !Number.isFinite(Date.parse(value.updatedAt))) throw new Error('当前预约内容无法核对。');
 return { revision: version, choice: choice(value) };
}
const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/** Mutable current-state CAS, never an operation-history receipt. */
export class BillingPlanIntentClient {
 readonly key: string;
 private state = EMPTY_PLAN_INTENT_STATE;
 private listeners = new Set<() => void>();
 private busy = false;
 private readEpoch = 0;
 private comparison: { choice: IntentChoice | null; revision: number; message: string } | null = null;
 constructor(private scope: ScopeGuard, private deps: Dependencies = {}) { this.key = scope.namespace + ':billing-plan-intent'; }
 current = () => this.scope.current();
 snapshot = () => { try { this.current(); return this.state; } catch { return EMPTY_PLAN_INTENT_STATE; } };
 subscribe = (listener: () => void) => { this.listeners.add(listener); return () => { this.listeners.delete(listener); }; };
 private update(value: Partial<IntentState>) { this.current(); this.state = { ...this.state, ...value }; for (const listener of this.listeners) listener(); }
 private slots() { return this.deps.slots ?? browserOperationSlots; }
 private http() { return this.deps.http ?? api; }
 private async clear(original: PlanIntentPending, current: () => void) {
  const slot = await this.slots().read(this.key, current); current();
  if (slot.raw === null) return;
  if (!same(pending(slot.raw), original) || !await this.slots().compareAndSet(this.key, slot, null, current)) throw new Error('原预约记录仍待核对。');
  current();
 }
 async read(viewCurrent: () => void) {
  const current = () => { this.current(); viewCurrent(); }, epoch = ++this.readEpoch; current();
  try {
   const slot = await this.slots().read(this.key, current); current();
   const original = pending(slot.raw);
   if (epoch === this.readEpoch) this.update({ pending: original });
   const account = await this.http().request<BillingAccount>('GET', '/billing', undefined, undefined, { assertCurrent: current }); current();
   const receipt = currentIntent(account);
   if (epoch !== this.readEpoch) return account;
   const matched = original && receipt.revision >= original.expectedRevision && same(receipt.choice, original.choice);
   if (matched) await this.clear(original, current); current();
   if (epoch !== this.readEpoch) return account;
   let message='';
   if(matched){message=original.choice?'当前预约与原选择一致；这次读取不能证明原操作的执行历史。':'当前没有预约；这次读取不能证明原取消操作的执行历史。';this.comparison={choice:original.choice,revision:receipt.revision,message};}
   else if(original){this.comparison=null;message='原预约结果尚未确认；只读取了当前状态，没有重新提交。';}
   else if(this.comparison&&receipt.revision>=this.comparison.revision&&same(receipt.choice,this.comparison.choice))message=this.comparison.message;
   else this.comparison=null;
   this.update({ revision: receipt.revision, pending: matched ? null : original, phase: original && !matched ? 'unknown' : 'ready', message });
   return account;
  } catch (error) {
   try { current(); if (epoch === this.readEpoch) this.update({ phase: this.state.pending ? 'unknown' : 'error', message: '当前预约暂时无法核对；本机选择和原记录仍保留。' }); } catch { /* Original view retired. */ }
   throw error;
  }
 }
 save(tier: string, cycle: 'month' | 'year', viewCurrent: () => void) { return this.write(choice({ tier, cycle }), false, viewCurrent); }
 cancel(viewCurrent: () => void) { return this.write(null, false, viewCurrent); }
 retry(viewCurrent: () => void) { return this.write(null, true, viewCurrent); }
 private async write(value: IntentChoice | null, retry: boolean, viewCurrent: () => void) {
  const current = () => { this.current(); viewCurrent(); }; current();
  if (this.busy) return false;
  if (!retry && this.state.revision === null) { this.update({ phase: 'error', message: '请先读取当前预约版本；本机选择没有提交。' }); return false; }
  const prepared: PlanIntentPending = { version: 1, expectedRevision: this.state.revision ?? 0, choice: value };
  this.busy = true; this.comparison=null; this.readEpoch++; this.update({ phase: 'saving', message: '正在核对原预约选择…' });
  try {
   return await (this.deps.locks ?? requireBrowserSlotLock()).request(this.key, { mode: 'exclusive' }, async () => {
    current(); const slot = await this.slots().read(this.key, current); current(); let original = pending(slot.raw);
    if (retry && !original) throw new Error('没有待核对的原预约。');
    if (!retry && original) { this.update({ pending: original, phase: 'unknown', message: '已有原预约待核对，没有用新选择替换原请求。' }); return false; }
    if (!original) { original = prepared; if (!await this.slots().compareAndSet(this.key, slot, JSON.stringify(original), current)) throw new Error('另一个窗口已保留原预约，请先读取当前状态。'); }
    current(); this.update({ pending: original });
    try {
     if (original.choice) {
      const receipt = await this.http().request<BillingPlanIntent>('PUT', '/billing/plan-intent', { expectedRevision: original.expectedRevision, ...original.choice }, undefined, { assertCurrent: current }); current();
      if (revision(receipt.revision) < Math.max(1,original.expectedRevision) || typeof receipt.updatedAt !== 'string' || !Number.isFinite(Date.parse(receipt.updatedAt)) || !same(choice(receipt), original.choice)) throw new Error('预约回执无法与原选择核对。');
     } else {
      const receipt = await this.http().request<{ ok: boolean; planIntentRevision: number; planIntent: null }>('DELETE', '/billing/plan-intent', { expectedRevision: original.expectedRevision }, undefined, { assertCurrent: current }); current();
      if (receipt.ok !== true || receipt.planIntent !== null || revision(receipt.planIntentRevision) < original.expectedRevision) throw new Error('取消回执尚未核对。');
     }
    } catch (error) {
     current();
     if (!retry && error instanceof OrafoApiError && [400, 401, 403, 409].includes(error.status) && error.code !== 'auth_scope_changed') {
      const conflict=error.status===409&&error.code==='revision_conflict';await this.clear(original, current); this.update({ pending: null, revision: null, phase: conflict ? 'conflict' : 'error', message: conflict ? '预约已由其他窗口或设备更正。本机选择仍保留，请先读取当前版本。' : '服务器没有接受这次预约更改。本机选择仍保留。' });
     } else this.update({ phase: 'unknown', message: '原预约结果尚未确认；请读取当前状态，不会自动重新提交。' });
     return false;
    }
    await this.clear(original, current); current(); this.update({ pending: null, revision: null, phase: 'ready', message: original.choice ? '预约更改已收到回执；现在不会扣费或创建订单。' : '取消更改已收到回执。' }); return true;
   });
  } catch (error) {
   try { current(); this.update({ phase: this.state.pending ? 'unknown' : 'error', message: error instanceof Error && !(error instanceof OrafoApiError) ? error.message : '原预约暂时无法继续，原选择仍保留。' }); } catch { /* Original view retired. */ }
   return false;
  } finally { this.busy = false; if (this.state.pending && this.state.phase === 'saving') { try { this.current(); viewCurrent(); } catch { try { this.update({ phase: 'unknown', message: '原预约窗口已关闭；原选择保留待查询。' }); } catch { /* Old identity. */ } } } }
 }
}
