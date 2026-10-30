import { describe, expect, it } from 'vitest';
import {
  asyncCleanupRanEmptyHonesty,
  deletionMarkerClaimsFullChain,
  deletionMarkerFullChainRefused,
  deletionMarkerResidualMessage,
  exportRevokeRanRefsHonesty,
  outboxTombstoneRanRefsHonesty,
  parseDeletionMarkerHonesty,
  pendingDeletionMarkerHonesty,
} from './personal-deletion-marker';

describe('personal-deletion-marker honesty (Batch G/H/I/J)', () => {
  it('defaults to pending + not_ready residuals (no full-chain claim)', () => {
    const h = pendingDeletionMarkerHonesty();
    expect(h.processingState).toBe('pending');
    expect(h.asyncCleanup).toBe('not_ready');
    expect(h.exportRevoke).toBe('not_ready');
    expect(h.outboxTombstone).toBe('not_ready');
    expect(deletionMarkerClaimsFullChain(h)).toBe(false);
    expect(h.note.length).toBeGreaterThan(0);
  });

  it('maps empty/error/refuse residual messages honestly', () => {
    expect(deletionMarkerResidualMessage('asyncCleanup', 'empty').length).toBeGreaterThan(0);
    expect(deletionMarkerResidualMessage('exportRevoke', 'refused').length).toBeGreaterThan(0);
    expect(deletionMarkerResidualMessage('outboxTombstone', 'error').length).toBeGreaterThan(0);
    expect(deletionMarkerResidualMessage('asyncCleanup')).toContain('not_ready');
    expect(deletionMarkerFullChainRefused().length).toBeGreaterThan(0);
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

  it('Batch H ran_empty async cleanup does not claim full chain', () => {
    const h = asyncCleanupRanEmptyHonesty();
    expect(h.processingState).toBe('done');
    expect(h.asyncCleanup).toBe('ran_empty');
    expect(h.exportRevoke).toBe('not_ready');
    expect(h.outboxTombstone).toBe('not_ready');
    expect(deletionMarkerClaimsFullChain(h)).toBe(false);
    expect(deletionMarkerResidualMessage('asyncCleanup', 'ran_empty')).toContain('ran_empty');
    expect(parseDeletionMarkerHonesty(h)?.asyncCleanup).toBe('ran_empty');
  });

  it('Batch I ran_refs export revoke does not claim full chain', () => {
    const h = exportRevokeRanRefsHonesty();
    expect(h.processingState).toBe('done');
    expect(h.exportRevoke).toBe('ran_refs');
    expect(h.outboxTombstone).toBe('not_ready');
    expect(h.asyncCleanup).toBe('not_ready');
    expect(deletionMarkerClaimsFullChain(h)).toBe(false);
    expect(deletionMarkerResidualMessage('exportRevoke', 'ran_refs')).toContain('ran_refs');
    expect(parseDeletionMarkerHonesty(h)?.exportRevoke).toBe('ran_refs');
    expect(h.note.toLowerCase()).toContain('outbox');
  });

  it('Batch J ran_refs outbox tombstone does not claim full chain', () => {
    const h = outboxTombstoneRanRefsHonesty();
    expect(h.processingState).toBe('done');
    expect(h.outboxTombstone).toBe('ran_refs');
    expect(h.exportRevoke).toBe('not_ready');
    expect(h.asyncCleanup).toBe('not_ready');
    expect(deletionMarkerClaimsFullChain(h)).toBe(false);
    expect(deletionMarkerResidualMessage('outboxTombstone', 'ran_refs')).toContain('ran_refs');
    expect(parseDeletionMarkerHonesty(h)?.outboxTombstone).toBe('ran_refs');
    expect(h.note.toLowerCase()).toContain('outbox');
  });
});
