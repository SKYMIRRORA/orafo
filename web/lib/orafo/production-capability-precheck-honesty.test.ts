import { describe, expect, it } from 'vitest';
import type { ScopeIdentity } from './agent-scope-first-request-honesty';
import {
  PRODUCTION_CAPABILITY_PRECHECK_ATTR,
  associateProductionRunId,
  precheckProductionCapabilities,
  productionCapabilityPrecheckDataProps,
  requiredImageProductionCapabilities,
} from './production-capability-precheck-honesty';
import type { Capability } from './runtime';

const RUN = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1';
const scope: ScopeIdentity = {
  binding: 'project',
  projectId: '11111111-1111-4111-8111-111111111111',
  branchId: '22222222-2222-4222-8222-222222222222',
  profileRevision: 1,
};

function cap(id: string, available: boolean): Capability {
  return { id, available, modality: 'image' };
}

describe('A20-N04 requiredImageProductionCapabilities', () => {
  it('requires image.generate; adds multireference only when references > 0', () => {
    expect(requiredImageProductionCapabilities({ references: 0 })).toEqual(['image.generate']);
    expect(requiredImageProductionCapabilities({ references: 2 })).toEqual([
      'image.generate',
      'image.multireference',
    ]);
  });
});

describe('A20-N04 precheck — distinct ready | blocked_missing | error', () => {
  it('null/undefined capabilities → error (not empty-missing, not loading)', () => {
    const a = precheckProductionCapabilities({
      required: ['image.generate'],
      capabilities: null,
    });
    const b = precheckProductionCapabilities({
      required: ['image.generate'],
      capabilities: undefined,
    });
    expect(a.state).toBe('error');
    expect(b.state).toBe('error');
    expect(a.allowStart).toBe(false);
    expect(a.missing).toEqual([]);
    expect(a.message).toContain('能力快照不可用');
    expect(a.runAssociation.kind).toBe('none');
    expect(productionCapabilityPrecheckDataProps(a.dataState)[PRODUCTION_CAPABILITY_PRECHECK_ATTR]).toBe(
      'error',
    );
  });

  it('snapshotError → error even if capabilities array present', () => {
    const gate = precheckProductionCapabilities({
      required: ['image.generate'],
      capabilities: [cap('image.generate', true)],
      snapshotError: 'capabilities GET failed',
    });
    expect(gate.state).toBe('error');
    expect(gate.allowStart).toBe(false);
    expect(gate.missing).toEqual([]);
    expect(gate.message).toContain('capabilities GET failed');
  });

  it('missing / unavailable → blocked_missing with explicit list; empty missing ≠ this state', () => {
    const gate = precheckProductionCapabilities({
      required: ['image.generate', 'image.multireference'],
      capabilities: [cap('image.generate', true), cap('image.multireference', false)],
      scopeIdentity: scope,
    });
    expect(gate.state).toBe('blocked_missing');
    expect(gate.allowStart).toBe(false);
    expect(gate.missing).toEqual(['image.multireference']);
    expect(gate.message).toContain('image.multireference');
    expect(gate.message).toContain('阻断');
    expect(gate.scopeIdentity).toEqual(scope);
    expect(gate.runAssociation.kind).toBe('none');
  });

  it('absent required id is listed as missing (honest block, no silent start)', () => {
    const gate = precheckProductionCapabilities({
      required: requiredImageProductionCapabilities({ references: 1 }),
      capabilities: [cap('image.generate', true)],
    });
    expect(gate.state).toBe('blocked_missing');
    expect(gate.missing).toEqual(['image.multireference']);
    expect(gate.allowStart).toBe(false);
  });

  it('empty capabilities array with required → blocked_missing listing all required', () => {
    const gate = precheckProductionCapabilities({
      required: ['image.generate', 'audio.tts'],
      capabilities: [],
    });
    expect(gate.state).toBe('blocked_missing');
    expect(gate.missing).toEqual(['image.generate', 'audio.tts']);
    expect(gate.allowStart).toBe(false);
  });

  it('all required available → ready with empty missing list', () => {
    const gate = precheckProductionCapabilities({
      required: requiredImageProductionCapabilities({ references: 1 }),
      capabilities: [cap('image.generate', true), cap('image.multireference', true)],
      scopeIdentity: scope,
    });
    expect(gate.state).toBe('ready');
    expect(gate.allowStart).toBe(true);
    expect(gate.missing).toEqual([]);
    expect(gate.message).toBe('');
    expect(gate.scopeIdentity).toEqual(scope);
    expect(gate.runAssociation.kind).toBe('none');
  });

  it('no required items → ready (explicit empty missing, not loading/error)', () => {
    const gate = precheckProductionCapabilities({
      required: [],
      capabilities: [],
    });
    expect(gate.state).toBe('ready');
    expect(gate.missing).toEqual([]);
    expect(gate.allowStart).toBe(true);
  });
});

describe('A20-N04 RunID association to N02 scope identity', () => {
  it('associates real runId on ready path', () => {
    const ready = precheckProductionCapabilities({
      required: ['image.generate'],
      capabilities: [cap('image.generate', true)],
      scopeIdentity: scope,
    });
    const associated = associateProductionRunId(ready, RUN);
    expect(associated.state).toBe('ready');
    expect(associated.allowStart).toBe(true);
    expect(associated.runAssociation).toEqual({
      kind: 'associated',
      runId: RUN,
      scopeIdentity: scope,
    });
  });

  it('null/undefined runId → honest runId_pending (no invent)', () => {
    const ready = precheckProductionCapabilities({
      required: ['image.generate'],
      capabilities: [cap('image.generate', true)],
      scopeIdentity: scope,
    });
    const pending = associateProductionRunId(ready, null);
    const pending2 = associateProductionRunId(ready, undefined);
    expect(pending.runAssociation.kind).toBe('runId_pending');
    expect(pending2.runAssociation.kind).toBe('runId_pending');
    if (pending.runAssociation.kind === 'runId_pending') {
      expect(pending.runAssociation.scopeIdentity).toEqual(scope);
      expect(pending.runAssociation.message).toContain('RunID');
      expect(pending.runAssociation.message).toContain('invent');
    }
  });

  it('blank runId → error (do not invent fake runId)', () => {
    const ready = precheckProductionCapabilities({
      required: ['image.generate'],
      capabilities: [cap('image.generate', true)],
      scopeIdentity: scope,
    });
    const bad = associateProductionRunId(ready, '   ');
    expect(bad.state).toBe('error');
    expect(bad.allowStart).toBe(false);
    expect(bad.runAssociation.kind).toBe('none');
    expect(bad.message).toContain('RunID');
  });

  it('blocked/error precheck never associates a runId', () => {
    const blocked = precheckProductionCapabilities({
      required: ['image.generate'],
      capabilities: [cap('image.generate', false)],
      scopeIdentity: scope,
    });
    const still = associateProductionRunId(blocked, RUN);
    expect(still.state).toBe('blocked_missing');
    expect(still.runAssociation.kind).toBe('none');

    const err = precheckProductionCapabilities({
      required: ['image.generate'],
      capabilities: null,
      scopeIdentity: scope,
    });
    expect(associateProductionRunId(err, RUN).runAssociation.kind).toBe('none');
  });

  it('ready without scopeIdentity → association none (N02 not applicable)', () => {
    const ready = precheckProductionCapabilities({
      required: ['image.generate'],
      capabilities: [cap('image.generate', true)],
    });
    const out = associateProductionRunId(ready, RUN);
    expect(out.state).toBe('ready');
    expect(out.runAssociation.kind).toBe('none');
  });
});
