import { describe, expect, it } from 'vitest';
import {
  personalDeleteConfirmHeader,
  personalNodeActionHeader,
  personalNodeForkRefused,
  personalNodeHardDeleteDataAttr,
  personalNodeHardDeleteHonesty,
  personalNodeHardDeleteHonestyNote,
  personalNodeHardDeleteRefused,
} from './personal-node-boundary';

describe('personal-node-boundary (Batch O)', () => {
  it('exposes node sync-tombstone thin slice without claiming full-chain', () => {
    const del = personalNodeActionHeader('delete');
    expect(del.kind).toBe('thin');
    expect(del.title).toContain('同步墓碑');
    expect(personalNodeHardDeleteDataAttr()).toBe('sync-tombstone');
    expect(personalNodeHardDeleteHonestyNote()).toContain('deletion_epoch');
    expect(personalNodeHardDeleteHonestyNote()).toContain('禁止假升完成');
    expect(personalNodeHardDeleteRefused()).toContain('全链路未完成');
    expect(personalNodeForkRefused()).toContain('节点 fork 未接入');
    expect(personalNodeActionHeader('fork').kind).toBe('refuse');
  });

  it('mirrors harness honesty empty/error/partial residuals', () => {
    const applied = personalNodeHardDeleteHonesty('applied');
    expect(applied.syncTombstone).toBe('applied');
    expect(applied.deletionMarker).toBe('not_ready');
    expect(applied.cronDispatch).toBe('not_ready');
    expect(applied.fullChain).toBe('not_ready');

    const empty = personalNodeHardDeleteHonesty('empty');
    expect(empty.syncTombstone).toBe('empty');
    expect(empty.fullChain).toBe('not_ready');

    const err = personalNodeHardDeleteHonesty('error');
    expect(err.syncTombstone).toBe('error');
    expect(err.fullChain).toBe('refused');

    const partial = personalNodeHardDeleteHonesty('partial');
    expect(partial.syncTombstone).toBe('partial');
    expect(partial.deletionMarker).toBe('partial');
    expect(partial.fullChain).toBe('not_ready');
  });

  it('personal delete confirm header stays logical-delete honest', () => {
    const h = personalDeleteConfirmHeader();
    expect(h.title).toContain('确认删除这段个人对话');
    expect(h.body).toContain('逻辑删除');
    expect(h.body).not.toContain('硬删除已完成');
  });
});
