import { describe, expect, it } from 'vitest';
import {
  SCOPE_IDENTITY_DATA_ATTR,
  acknowledgeScopeFirstRequest,
  assertScopeFirstRequest,
  buildScopeIdentity,
  lockScopeIdentity,
  recoverOriginalScopeIdentity,
  rereadScopeIdentity,
  scopeIdentitiesEqual,
  scopeIdentityDataProps,
} from './agent-scope-first-request-honesty';

const P = '11111111-1111-4111-8111-111111111111';
const B = '22222222-2222-4222-8222-222222222222';
const T = '33333333-3333-4333-8333-333333333333';
const N1 = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1';
const N2 = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1';

describe('A20-N02 buildScopeIdentity — no silent invent', () => {
  it('rejects missing/NaN profileRevision', () => {
    expect(buildScopeIdentity({ scope: { projectId: P }, profileRevision: null }).ok).toBe(false);
    expect(buildScopeIdentity({ scope: { projectId: P }, profileRevision: undefined }).ok).toBe(false);
    expect(buildScopeIdentity({ scope: { projectId: P }, profileRevision: Number.NaN }).ok).toBe(false);
  });

  it('rejects empty projectId on provided scope object', () => {
    const built = buildScopeIdentity({ scope: { projectId: '  ' }, profileRevision: 0 });
    expect(built.ok).toBe(false);
    if (!built.ok) expect(built.kind).toBe('missing');
  });

  it('treats null/undefined scope as explicit workspace binding (not invent project)', () => {
    const a = buildScopeIdentity({ scope: null, profileRevision: 0 });
    const b = buildScopeIdentity({ profileRevision: 2 });
    expect(a.ok && a.identity.binding).toBe('workspace');
    expect(b.ok && b.identity.binding).toBe('workspace');
    if (a.ok && a.identity.binding === 'workspace') expect(a.identity.profileRevision).toBe(0);
  });

  it('keeps project/branch/target/profileRevision from existing PersonalRuntimeScope fields', () => {
    const built = buildScopeIdentity({
      scope: { projectId: P, branchId: B, targetObjectId: T },
      profileRevision: 3,
      conversationId: N1,
      memberPersonaId: 'episode_writer',
    });
    expect(built.ok).toBe(true);
    if (!built.ok) return;
    expect(built.identity).toEqual({
      binding: 'project',
      projectId: P,
      branchId: B,
      targetObjectId: T,
      profileRevision: 3,
      conversationId: N1,
      memberPersonaId: 'episode_writer',
    });
  });
});

describe('A20-N02 lock + first request gate', () => {
  it('lock does not grant execution authorization', () => {
    const locked = lockScopeIdentity({ scope: { projectId: P, branchId: B }, profileRevision: 1 }, { lockNonce: 'lock-1', lockedAt: '2026-10-31T12:00:00.000Z' });
    expect(locked.kind).toBe('ok');
    expect(locked.allowSend).toBe(false);
    expect(locked.executionAuthorized).toBe(false);
    expect(locked.draftPreserved).toBe(true);
    expect(locked.lock?.pendingNonce).toBeNull();
    expect(locked.lock?.committedNonce).toBeNull();
  });

  it('unordered: request before scope locked is blocked', () => {
    const gate = assertScopeFirstRequest(null, { scope: { projectId: P }, profileRevision: 1 }, N1);
    expect(gate.kind).toBe('unordered');
    expect(gate.allowSend).toBe(false);
    expect(gate.dataKind).toBe('unordered');
    expect(gate.message).toContain('范围尚未锁定');
    expect(scopeIdentityDataProps(gate.dataKind)[SCOPE_IDENTITY_DATA_ATTR]).toBe('unordered');
  });

  it('identity_mismatch: first request scope/version differs from lock', () => {
    const locked = lockScopeIdentity({ scope: { projectId: P, branchId: B }, profileRevision: 1 }, { lockNonce: 'lock-1' });
    const mismatchScope = assertScopeFirstRequest(
      locked.lock,
      { scope: { projectId: T, branchId: B }, profileRevision: 1 },
      N1,
    );
    expect(mismatchScope.kind).toBe('identity_mismatch');
    expect(mismatchScope.allowSend).toBe(false);

    const mismatchRev = assertScopeFirstRequest(
      locked.lock,
      { scope: { projectId: P, branchId: B }, profileRevision: 2 },
      N1,
    );
    expect(mismatchRev.kind).toBe('identity_mismatch');
  });

  it('ok first request then duplicate replay / second nonce while pending', () => {
    let locked = lockScopeIdentity({ scope: { projectId: P }, profileRevision: 0 }, { lockNonce: 'lock-1' });
    const first = assertScopeFirstRequest(locked.lock, { scope: { projectId: P }, profileRevision: 0 }, N1);
    expect(first.kind).toBe('ok');
    expect(first.allowSend).toBe(true);
    expect(first.lock?.pendingNonce).toBe(N1);
    locked = { ...first, lock: first.lock! };

    const replaySame = assertScopeFirstRequest(first.lock, { scope: { projectId: P }, profileRevision: 0 }, N1);
    expect(replaySame.kind).toBe('ok');
    expect(replaySame.allowSend).toBe(true);

    const otherNonce = assertScopeFirstRequest(first.lock, { scope: { projectId: P }, profileRevision: 0 }, N2);
    expect(otherNonce.kind).toBe('duplicate');
    expect(otherNonce.allowSend).toBe(false);
    expect(otherNonce.message).toContain('不能重复开跑');
  });

  it('acknowledge commits first request; same nonce replay blocked; later nonce allowed', () => {
    const locked = lockScopeIdentity({ scope: { projectId: P }, profileRevision: 0 }, { lockNonce: 'lock-1' });
    const first = assertScopeFirstRequest(locked.lock, { scope: { projectId: P }, profileRevision: 0 }, N1);
    const ack = acknowledgeScopeFirstRequest(first.lock, N1);
    expect(ack.kind).toBe('ok');
    expect(ack.lock?.committedNonce).toBe(N1);
    expect(ack.lock?.pendingNonce).toBeNull();
    expect(ack.executionAuthorized).toBe(false);

    const replay = assertScopeFirstRequest(ack.lock, { scope: { projectId: P }, profileRevision: 0 }, N1);
    expect(replay.kind).toBe('duplicate');

    const next = assertScopeFirstRequest(ack.lock, { scope: { projectId: P }, profileRevision: 0 }, N2);
    expect(next.kind).toBe('ok');
    expect(next.allowSend).toBe(true);
  });

  it('reread after config refresh requires same identity+version', () => {
    const locked = lockScopeIdentity({ scope: { projectId: P, branchId: B }, profileRevision: 4 }, { lockNonce: 'lock-1' });
    expect(rereadScopeIdentity(locked.lock, { scope: { projectId: P, branchId: B }, profileRevision: 4 }).kind).toBe('ok');
    expect(rereadScopeIdentity(locked.lock, { scope: { projectId: P, branchId: B }, profileRevision: 5 }).kind).toBe('identity_mismatch');
    expect(rereadScopeIdentity(null, { scope: { projectId: P }, profileRevision: 4 }).kind).toBe('unordered');
  });

  it('recoverOriginalScopeIdentity never invents substitute identity', () => {
    expect(recoverOriginalScopeIdentity(null).kind).toBe('missing');
    expect(recoverOriginalScopeIdentity(undefined).kind).toBe('missing');
    expect(recoverOriginalScopeIdentity({ profileRevision: null }).kind).toBe('missing');

    const original = buildScopeIdentity({ scope: { projectId: P, branchId: B }, profileRevision: 7 });
    expect(original.ok).toBe(true);
    if (!original.ok) return;
    const recovered = recoverOriginalScopeIdentity(original.identity);
    expect(recovered.kind).toBe('ok');
    expect(recovered.lock?.identity).toEqual(original.identity);
    expect(scopeIdentitiesEqual(recovered.lock!.identity, original.identity)).toBe(true);
  });

  it('re-lock on new selection clears pending/committed (no stale first-request)', () => {
    const firstLock = lockScopeIdentity({ scope: { projectId: P }, profileRevision: 0 }, { lockNonce: 'a' });
    const pending = assertScopeFirstRequest(firstLock.lock, { scope: { projectId: P }, profileRevision: 0 }, N1);
    const relock = lockScopeIdentity({ scope: { projectId: T }, profileRevision: 0 }, { lockNonce: 'b' });
    expect(relock.lock?.pendingNonce).toBeNull();
    expect(relock.lock?.committedNonce).toBeNull();
    expect(relock.lock?.identity).not.toEqual(pending.lock?.identity);
  });
});