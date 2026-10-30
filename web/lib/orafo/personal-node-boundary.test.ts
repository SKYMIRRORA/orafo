import { describe, expect, it } from 'vitest';
import {
  personalDeleteConfirmHeader,
  personalNodeActionHeader,
  personalNodeForkDataAttr,
  personalNodeForkHonesty,
  personalNodeForkHonestyNote,
  personalNodeForkRefused,
  personalNodeHardDeleteDataAttr,
  personalNodeHardDeleteHonesty,
  personalNodeHardDeleteHonestyNote,
  personalNodeHardDeleteRefused,
} from './personal-node-boundary';

describe('personal-node-boundary (Batch O/Q)', () => {
  it('exposes node sync-tombstone thin slice without claiming full-chain', () => {
    const del = personalNodeActionHeader('delete');
    expect(del.kind).toBe('thin');
    expect(del.title).toContain('同步墓碑');
    expect(personalNodeHardDeleteDataAttr()).toBe('sync-tombstone');
    expect(personalNodeHardDeleteHonestyNote()).toContain('deletion_epoch');
    expect(personalNodeHardDeleteHonestyNote()).toContain('禁止假升完成');
    expect(personalNodeHardDeleteRefused()).toContain('全链路未完成');
  });

  it('exposes node sync-fork thin slice without claiming full-chain', () => {
    const fork = personalNodeActionHeader('fork');
    expect(fork.kind).toBe('thin');
    expect(fork.title).toContain('另开对话');
    expect(personalNodeForkDataAttr()).toBe('thin-prefix');
    expect(personalNodeForkHonestyNote()).toContain('digest');
    expect(personalNodeForkHonestyNote()).toContain('禁止假升完成');
    expect(personalNodeForkRefused()).toContain('全链路未完成');
  });

  it('mirrors harness honesty empty/error/partial residuals for delete', () => {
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

  it('mirrors harness honesty empty/error/refuse residuals for fork', () => {
    const applied = personalNodeForkHonesty('applied');
    expect(applied.syncFork).toBe('applied');
    expect(applied.deletionMarker).toBe('not_ready');
    expect(applied.cronDispatch).toBe('not_ready');
    expect(applied.fullChain).toBe('not_ready');

    const empty = personalNodeForkHonesty('empty');
    expect(empty.syncFork).toBe('empty');
    expect(empty.fullChain).toBe('not_ready');

    const err = personalNodeForkHonesty('error');
    expect(err.syncFork).toBe('error');
    expect(err.fullChain).toBe('refused');

    const refuse = personalNodeForkHonesty('refuse');
    expect(refuse.syncFork).toBe('refuse');
    expect(refuse.fullChain).toBe('refused');
    expect(refuse.cronDispatch).toBe('refused');
  });

  it('personal delete confirm header stays logical-delete honest', () => {
    const h = personalDeleteConfirmHeader();
    expect(h.title).toContain('确认删除这段个人对话');
    expect(h.body).toContain('逻辑删除');
    expect(h.body).not.toContain('硬删除已完成');
  });
});
