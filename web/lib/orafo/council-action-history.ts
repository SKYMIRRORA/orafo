import { councilApi, type CouncilAction, type CouncilReport } from './council';
import { OrafoApiError } from './http';
import { getSessionScope, onSessionScope } from './session-scope';

export type CouncilHistoryReference = { reportId: string; actionId: string };
export type CouncilHistorySnapshot = { reference: CouncilHistoryReference | null; report: CouncilReport | null; action: CouncilAction | null; source: 'current' | 'previous' | 'missing'; loading: boolean; error: string | null; revoked: boolean };
const empty = (): CouncilHistorySnapshot => ({ reference: null, report: null, action: null, source: 'missing', loading: false, error: null, revoked: false });
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
export function councilHistoryAction(report: CouncilReport, reference: CouncilHistoryReference) {
 if (report.id !== reference.reportId || !Array.isArray(report.actions)) throw new Error('原日报编号无法核对，未显示返回正文。');
 const current = report.actions.find(action => action.id === reference.actionId);
 if (current) return { action: current, source: 'current' as const };
 for (const review of [...(report.repairReviews ?? [])].reverse()) {
  const previous = review.previousActions?.find(action => action.id === reference.actionId);
  if (previous) return { action: previous, source: 'previous' as const };
 }
 return { action: null, source: 'missing' as const };
}

/** A separate GET-only view never changes the selected report or edit draft. */
export class CouncilActionHistoryReader {
 private snapshot = empty(); private version = 0; private alive = true;
 private listeners = new Set<() => void>(); private stop: (() => void) | null = null;
 constructor(private readonly namespace: string, private readonly read = councilApi.report) {}
 getSnapshot = () => this.snapshot;
 subscribe = (listener: () => void) => { this.listeners.add(listener); return () => { this.listeners.delete(listener); }; };
 private publish(patch: Partial<CouncilHistorySnapshot>) { this.snapshot = { ...this.snapshot, ...patch }; this.listeners.forEach(listener => listener()); }
 activate = () => {
  this.alive = true;
  if (!this.stop) this.stop = onSessionScope(() => { this.version++; this.publish({ report: null, action: null, loading: false, revoked: true, error: '账号或访问状态已变化，原记录已停止显示；没有重新提交。' }); });
 };
 dispose = () => { this.alive = false; this.version++; this.stop?.(); this.stop = null; };
 close = () => { this.version++; this.publish(empty()); };
 open = async (reference: CouncilHistoryReference) => {
  if (!this.alive) return;
  const version = ++this.version, scope = getSessionScope();
  this.publish({ ...empty(), reference, loading: true });
  const current = () => this.alive && this.version === version && getSessionScope().generation === scope.generation && getSessionScope().phase === 'active' && getSessionScope().identity === this.namespace;
  try {
   if (scope.phase !== 'active' || scope.identity !== this.namespace) throw new Error('当前账号尚未核对，暂不能读取原记录。');
   if (!UUID.test(reference.reportId) || !UUID.test(reference.actionId)) throw new Error('原日报或行动编号无效，未发送读取。');
   const report = await this.read(reference.reportId);
   if (!current()) return;
   this.publish({ report, ...councilHistoryAction(report, reference), loading: false });
  } catch (error) {
   if (!this.alive || version !== this.version) return;
   const revoked = error instanceof OrafoApiError && [401, 403].includes(error.status);
   this.publish({ report: null, action: null, loading: false, revoked, error: revoked ? '原记录访问权限已失效，正文已停止显示；没有更改行动。' : error instanceof Error && !(error instanceof OrafoApiError) ? error.message : '原日报暂时无法读取，保留原编号；没有更改行动。' });
  }
 };
}
