import { describe, expect, it } from 'vitest';
import {
  COPY_FAILED_NOTE,
  COPY_PENDING_NOTE,
  COPY_SUCCESS_AFTER_ACK_NOTE,
  COPY_SUCCESS_WRITE_ACK_ATTR,
  COPY_UNAVAILABLE_NOTE,
  assessCopySuccessWriteAck,
  copySuccessNotice,
  copySuccessWriteAckDataProps,
  gateCopySuccess,
  resolveCopyWriteAckState,
} from './copy-success-write-ack-honesty';

describe('resolveCopyWriteAckState', () => {
  it('maps settlement onto pending|acked|failed', () => {
    expect(resolveCopyWriteAckState({ settled: 'pending' })).toBe('pending');
    expect(resolveCopyWriteAckState({ settled: 'fulfilled' })).toBe('acked');
    expect(resolveCopyWriteAckState({ settled: 'rejected' })).toBe('failed');
  });

  it('no write API is failed (cannot acknowledge)', () => {
    expect(resolveCopyWriteAckState({ hasWriteApi: false })).toBe('failed');
    expect(
      resolveCopyWriteAckState({ hasWriteApi: false, settled: 'fulfilled' }),
    ).toBe('failed');
  });

  it('explicit writeState wins over settlement when API present', () => {
    expect(
      resolveCopyWriteAckState({ writeState: 'acked', settled: 'pending' }),
    ).toBe('acked');
    expect(
      resolveCopyWriteAckState({ writeState: 'failed', settled: 'fulfilled' }),
    ).toBe('failed');
  });

  it('defaults unsettled assessable input to pending', () => {
    expect(resolveCopyWriteAckState({})).toBe('pending');
    expect(resolveCopyWriteAckState({ hasWriteApi: true })).toBe('pending');
  });
});

describe('gateCopySuccess / assessCopySuccessWriteAck', () => {
  it('allowSuccess ONLY when acked', () => {
    expect(gateCopySuccess({ writeState: 'acked' }).allow).toBe(true);
    expect(gateCopySuccess({ writeState: 'pending' }).allow).toBe(false);
    expect(gateCopySuccess({ writeState: 'failed' }).allow).toBe(false);
    expect(gateCopySuccess({ settled: 'fulfilled' }).allow).toBe(true);
    expect(gateCopySuccess({ settled: 'pending' }).allow).toBe(false);
    expect(gateCopySuccess({ settled: 'rejected' }).allow).toBe(false);
  });

  it('pending ≠ success', () => {
    const assessment = assessCopySuccessWriteAck({ writeState: 'pending' });
    expect(assessment.outcome).toBe('pending_not_success');
    expect(assessment.allowSuccess).toBe(false);
    expect(assessment.mismatches).toContain('pending_not_success');
    expect(assessment.message).toMatch(/pending|尚未回执/);
  });

  it('failed ≠ silent success', () => {
    const assessment = assessCopySuccessWriteAck({ writeState: 'failed' });
    expect(assessment.outcome).toBe('failed_not_success');
    expect(assessment.allowSuccess).toBe(false);
    expect(assessment.mismatches).toContain('failed_not_success');
  });

  it('blocks early success claim while pending (fire-and-forget toast)', () => {
    const gated = gateCopySuccess({
      writeState: 'pending',
      claimSuccess: true,
    });
    expect(gated.allow).toBe(false);
    expect(gated.assessment.outcome).toBe('early_success_blocked');
    expect(gated.assessment.mismatches).toContain('success_before_write_ack');
  });

  it('blocks success claim on failed write', () => {
    const gated = gateCopySuccess({
      writeState: 'failed',
      claimSuccess: true,
    });
    expect(gated.allow).toBe(false);
    expect(gated.assessment.outcome).toBe('early_success_blocked');
    expect(gated.assessment.mismatches).toContain('success_on_failed_write');
  });

  it('success_after_ack when write acknowledged', () => {
    const assessment = assessCopySuccessWriteAck({
      writeState: 'acked',
      claimSuccess: true,
    });
    expect(assessment.outcome).toBe('success_after_ack');
    expect(assessment.allowSuccess).toBe(true);
    expect(assessment.mismatches).toEqual([]);
    expect(gateCopySuccess({ writeState: 'acked', claimSuccess: true }).allow).toBe(
      true,
    );
  });

  it('not_assessable without inputs — never allow success', () => {
    const assessment = assessCopySuccessWriteAck({});
    expect(assessment.outcome).toBe('not_assessable');
    expect(assessment.allowSuccess).toBe(false);
    expect(gateCopySuccess({}).allow).toBe(false);
  });

  it('hasWriteApi false fails closed even if claimSuccess', () => {
    expect(
      gateCopySuccess({ hasWriteApi: false, claimSuccess: true }).allow,
    ).toBe(false);
    expect(
      assessCopySuccessWriteAck({ hasWriteApi: false }).outcome,
    ).toBe('failed_not_success');
  });
});

describe('notices + data props', () => {
  it('copySuccessNotice never says success while pending/failed', () => {
    expect(copySuccessNotice('acked')).toBe(COPY_SUCCESS_AFTER_ACK_NOTE);
    expect(copySuccessNotice('pending')).toBe(COPY_PENDING_NOTE);
    expect(copySuccessNotice('failed')).toBe(COPY_FAILED_NOTE);
    expect(COPY_PENDING_NOTE).not.toMatch(/已复制/);
    expect(COPY_FAILED_NOTE).not.toMatch(/^已复制$/);
    expect(COPY_UNAVAILABLE_NOTE).not.toMatch(/^已复制$/);
  });

  it('data props only when state known', () => {
    expect(copySuccessWriteAckDataProps('acked')).toEqual({
      [COPY_SUCCESS_WRITE_ACK_ATTR]: 'acked',
    });
    expect(copySuccessWriteAckDataProps('pending')).toEqual({
      [COPY_SUCCESS_WRITE_ACK_ATTR]: 'pending',
    });
    expect(copySuccessWriteAckDataProps('failed')).toEqual({
      [COPY_SUCCESS_WRITE_ACK_ATTR]: 'failed',
    });
    expect(copySuccessWriteAckDataProps(undefined)).toEqual({});
    expect(copySuccessWriteAckDataProps(null)).toEqual({});
  });
});
