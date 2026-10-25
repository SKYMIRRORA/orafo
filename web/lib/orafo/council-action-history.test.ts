import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { CouncilActionHistoryReader, councilHistoryAction } from './council-action-history';
import { CouncilActionHistory } from '@/components/council-action-history';
import { ReportReading } from '@/components/council';
import { OrafoApiError } from './http';
import { activateSessionScope, clearSessionScope, suspendSessionScope } from './session-scope';
import type { CouncilAction, CouncilReport } from './council';
import type { Session } from './types';

const id = (n: number) => `cb000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const session = { workspace: { id: id(1) }, user: { id: id(2) }, csrfToken: 'council-history-test' } as Session;
const action: CouncilAction = { id: id(4), title: '原行动', rationale: '原依据', priority: 'P1', status: 'accepted', verification: '当前说明', revision: 2, history: [{ from: 'proposed', to: 'accepted', actorId: id(2), changedAt: '2026-10-25T12:00:00+08:00', verification: '第一笔\n原样保留🙂' }] };
const report = { id: id(3), day: '2026-10-25', actions: [action], summary: '原日报' } as CouncilReport;
const ref = { reportId: report.id, actionId: action.id };
const ns = `${id(1)}:${id(2)}`;
beforeEach(() => activateSessionScope(session));
afterEach(() => clearSessionScope());
const deferred = <T,>() => { let resolve!: (value: T) => void, reject!: (error: unknown) => void; return { promise: new Promise<T>((a, b) => { resolve = a; reject = b; }), resolve, reject }; };

describe('stored Council action history', () => {
 it('renders every original event and explicitly leaves missing history missing', () => {
  const many = { ...action, history: Array.from({ length: 70 }, (_, i) => ({ ...action.history![0], verification: `原事件${i + 1}` })) };
  const html = renderToStaticMarkup(createElement(CouncilActionHistory, { action: many }));
  expect(html.match(/<li>/g)).toHaveLength(70); expect(html).toContain('原事件70'); expect(html).toContain(action.history![0].actorId);
  const absent = renderToStaticMarkup(createElement(CouncilActionHistory, { action: { ...action, history: undefined } }));
  expect(absent).toContain('未记录处理历史'); expect(absent).not.toContain('当前说明');
 });
 it('finds the exact original action in current or preserved previousActions, never substitutes another', () => {
  expect(councilHistoryAction(report, ref)).toEqual({ action, source: 'current' });
  const revised = { ...report, actions: [{ ...action, id: id(5) }], repairReviews: [{ previousActions: [action] }] } as CouncilReport;
  expect(councilHistoryAction(revised, ref)).toEqual({ action, source: 'previous' });
  expect(councilHistoryAction({ ...report, actions: [] }, ref)).toEqual({ action: null, source: 'missing' });
  expect(() => councilHistoryAction({ ...report, id: id(9) }, ref)).toThrow('编号');
 });
 it('exposes preserved previousActions as historical records with no decision controls', () => {
  const historical = { ...action, id: id(10), title: '原综合行动', history: Array.from({ length: 70 }, (_, i) => ({ ...action.history![0], verification: `旧事件${i + 1}` })) };
  const value = { ...report, repairReviews: [{ requestId: id(11), previousActions: [historical] }] } as CouncilReport;
  const html = renderToStaticMarkup(createElement(ReportReading, { report: value, roster: [], busy: false, repairPending: false, onEdit: vi.fn(), onRepair: vi.fn(), onReadAction: vi.fn() }));
  expect(html).toContain('综合修订前的历史行动'); expect(html).toContain('旧事件70');
  expect(html.match(/>记录处理决定</g)).toHaveLength(1); expect(html).toContain('读取这项历史行动的原记录');
 });
 it('accepts only the latest exact original read and discards closed or late results', async () => {
  const first = deferred<CouncilReport>(), second = deferred<CouncilReport>();
  const read = vi.fn().mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise);
  const reader = new CouncilActionHistoryReader(ns, read); reader.activate();
  const slow = reader.open(ref), otherRef = { reportId: id(6), actionId: id(7) }, fast = reader.open(otherRef);
  second.resolve({ ...report, id: id(6), actions: [{ ...action, id: id(7) }] }); await fast;
  first.resolve(report); await slow;
  expect(reader.getSnapshot().reference).toEqual(otherRef); expect(reader.getSnapshot().action?.id).toBe(id(7));
  reader.close(); expect(reader.getSnapshot().report).toBeNull(); reader.dispose();
  expect(read.mock.calls).toEqual([[report.id], [id(6)]]);
 });
 it('clears server bodies after revoked reads and ignores a result from the old account generation', async () => {
  const held = deferred<CouncilReport>(), read = vi.fn().mockResolvedValueOnce(report).mockRejectedValueOnce(new OrafoApiError(403, { code: 'forbidden', message: 'no' })).mockReturnValueOnce(held.promise);
  const reader = new CouncilActionHistoryReader(ns, read); reader.activate();
  await reader.open(ref); expect(reader.getSnapshot().action).toBe(action);
  await reader.open(ref); expect(reader.getSnapshot()).toMatchObject({ report: null, action: null, revoked: true, loading: false });
  const late = reader.open(ref); suspendSessionScope(); held.resolve(report); await late;
  expect(reader.getSnapshot().report).toBeNull();
  activateSessionScope({ ...session, user: { ...session.user, id: id(8) } });
  await reader.open(ref); expect(read).toHaveBeenCalledTimes(3); expect(reader.getSnapshot().action).toBeNull(); reader.dispose();
 });
 it('rejects mismatched and invalid references without changing the current report or issuing another effect', async () => {
  const read = vi.fn().mockResolvedValue({ ...report, id: id(9) });
  const reader = new CouncilActionHistoryReader(ns, read); reader.activate();
  await reader.open(ref); expect(reader.getSnapshot().report).toBeNull(); expect(reader.getSnapshot().error).toMatch('编号');
  await reader.open({ ...ref, actionId: 'not-id' }); expect(read).toHaveBeenCalledTimes(1); reader.dispose();
  expect(report.actions[0]).toBe(action);
 });
});
