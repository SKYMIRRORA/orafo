import { describe, expect, it } from 'vitest';
import {
  asyncCleanupRanEmptyHonesty,
  classifyAffectedRefs,
  deletionMarkerClaimsFullChain,
  deletionMarkerFullChainRefused,
  deletionMarkerResidualMessage,
  exportRevokeRanRefsHonesty,
  honestyForAffectedRefs,
  mixedKindHonesty,
  outboxTombstoneRanRefsHonesty,
  parseDeletionMarkerHonesty,
  pendingDeletionMarkerHonesty,
  unknownKindHonesty,
} from './personal-deletion-marker';

describe('personal-deletion-marker honesty (Batch G/H/I/J/M)', () => {
  it('defaults to pending + not_ready residuals (no full-chain claim)', () => {
    const h = pendingDeletionMarkerHonesty();
    expect(h.processingState).toBe('pending');
    expect(h.asyncCleanup).toBe('not_ready');
    expect(h.exportRevoke).toBe('not_ready');
    expect(h.outboxTombstone).toBe('not_ready');
    expect(deletionMarkerClaimsFullChain(h)).toBe(false);
    expect(h.note.length).toBeGreaterThan(0);
  });

  it('maps empty/error/refuse/partial residual messages honestly', () => {
    expect(deletionMarkerResidualMessage('asyncCleanup', 'empty').length).toBeGreaterThan(0);
    expect(deletionMarkerResidualMessage('exportRevoke', 'refused').length).toBeGreaterThan(0);
    expect(deletionMarkerResidualMessage('outboxTombstone', 'error').length).toBeGreaterThan(0);
    expect(deletionMarkerResidualMessage('exportRevoke', 'partial')).toContain('partial');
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

  it('Batch M classifies empty / export_only / outbox_only / mixed / unknown / error', () => {
    expect(classifyAffectedRefs([])).toMatchObject({ class: 'empty', count: 0 });
    expect(classifyAffectedRefs(null)).toMatchObject({ class: 'empty' });
    expect(classifyAffectedRefs([{ kind: 'export', id: 'e1' }]).class).toBe('export_only');
    expect(classifyAffectedRefs([{ kind: 'outbox', id: 'o1' }, { kind: 'outbox', id: 'o2' }]).class).toBe('outbox_only');
    expect(classifyAffectedRefs([{ kind: 'export', id: 'e1' }, { kind: 'outbox', id: 'o1' }])).toMatchObject({
      class: 'mixed',
      hasExport: true,
      hasOutbox: true,
      hasUnknown: false,
    });
    expect(classifyAffectedRefs([{ kind: 'blob', id: 'x' }]).class).toBe('unknown');
    expect(classifyAffectedRefs([{ kind: 'export' }, { kind: 'weird' }]).class).toBe('unknown');
    expect(classifyAffectedRefs({ not: 'array' }).class).toBe('error');
  });

  it('Batch M mixed honesty stays pending with partial; never full-chain', () => {
    const h = honestyForAffectedRefs([{ kind: 'export', id: 'e1' }, { kind: 'outbox', id: 'o1' }]);
    expect(h.processingState).toBe('pending');
    expect(h.exportRevoke).toBe('partial');
    expect(h.outboxTombstone).toBe('partial');
    expect(h.asyncCleanup).toBe('not_ready');
    expect(h.mixedKindClass).toBe('mixed');
    expect(h.mixedDisposition).toBe('surfaced');
    expect(deletionMarkerClaimsFullChain(h)).toBe(false);
    expect(h.note.toLowerCase()).toMatch(/mixed|混合/);
    expect(parseDeletionMarkerHonesty(h)?.exportRevoke).toBe('partial');
    expect(deletionMarkerClaimsFullChain({
      processingState: 'done',
      asyncCleanup: 'partial',
      exportRevoke: 'partial',
      outboxTombstone: 'partial',
      note: 'fake',
    })).toBe(false);
  });

  it('Batch M unknown / error honesty refuses pretend-complete', () => {
    const u = honestyForAffectedRefs([{ kind: 'mystery', id: 'm1' }]);
    expect(u.processingState).toBe('pending');
    expect(u.mixedKindClass).toBe('unknown');
    expect(u.exportRevoke).toBe('refused');
    expect(u.outboxTombstone).toBe('refused');
    expect(deletionMarkerClaimsFullChain(u)).toBe(false);
    const e = honestyForAffectedRefs('bad');
    expect(e.mixedKindClass).toBe('error');
    expect(e.asyncCleanup).toBe('error');
    expect(deletionMarkerClaimsFullChain(e)).toBe(false);
    expect(unknownKindHonesty().note.length).toBeGreaterThan(0);
    expect(mixedKindHonesty().exportRevoke).toBe('partial');
  });

  it('Batch M empty honesty surfaces empty async path without claiming done', () => {
    const h = honestyForAffectedRefs([]);
    expect(h.processingState).toBe('pending');
    expect(h.asyncCleanup).toBe('empty');
    expect(h.mixedKindClass).toBe('empty');
    expect(deletionMarkerClaimsFullChain(h)).toBe(false);
  });
});
