import { describe, expect, it } from 'vitest';
import {
  deletionMarkerClaimsFullChain,
  deletionMarkerFullChainRefused,
  deletionMarkerResidualMessage,
  parseDeletionMarkerHonesty,
  pendingDeletionMarkerHonesty,
} from './personal-deletion-marker';

describe('personal-deletion-marker honesty (Batch G)', () => {
  it('defaults to pending + not_ready residuals (no full-chain claim)', () => {
    const h = pendingDeletionMarkerHonesty();
    expect(h.processingState).toBe('pending');
    expect(h.asyncCleanup).toBe('not_ready');
    expect(h.exportRevoke).toBe('not_ready');
    expect(h.outboxTombstone).toBe('not_ready');
    expect(deletionMarkerClaimsFullChain(h)).toBe(false);
    expect(h.note).toContain('不宣称全链路完成');
  });

  it('maps empty/error/refuse residual messages honestly', () => {
    expect(deletionMarkerResidualMessage('asyncCleanup', 'empty')).toContain('为空');
    expect(deletionMarkerResidualMessage('exportRevoke', 'refused')).toContain('拒绝假装');
    expect(deletionMarkerResidualMessage('outboxTombstone', 'error')).toContain('不会当作已完成');
    expect(deletionMarkerResidualMessage('asyncCleanup')).toContain('not_ready');
    expect(deletionMarkerFullChainRefused()).toContain('尚未就绪');
  });

  it('parses honesty envelope and rejects fake done without residuals', () => {
    expect(parseDeletionMarkerHonesty(pendingDeletionMarkerHonesty())?.processingState).toBe('pending');
    expect(parseDeletionMarkerHonesty({ processingState: 'nope' })).toBeNull();
    expect(deletionMarkerClaimsFullChain({
      processingState: 'done',
      asyncCleanup: 'not_ready',
      exportRevoke: 'not_ready',
      outboxTombstone: 'not_ready',
      note: 'x',
    })).toBe(false);
  });
});
