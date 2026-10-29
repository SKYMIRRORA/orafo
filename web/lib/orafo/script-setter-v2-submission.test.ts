import { createHash } from 'node:crypto';
import { describe, expect, it, vi } from 'vitest';
import { ScriptSetterSubmissionJournal, scriptSetterTextDigest, type ScriptSetterSubmission } from './script-setter-submission';
import { ScriptSetterProtocolError } from './script-setter-client';
import type { CacheScope } from './cache/scope';
import type { ScriptSetterScope } from './script-setter-v2';

const cache: CacheScope = {
  schemaVersion: 1, authorityId: 'dddddddd-dddd-4ddd-8ddd-ddddddddddd1', dataEpoch: '1',
  workspaceId: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1', actorId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1', accessEpoch: '1', serverTime: '2026-10-28T00:00:00Z',
};
const scope: ScriptSetterScope = { projectId: '11111111-1111-4111-8111-111111111111', branchId: '22222222-2222-4222-8222-222222222222', scriptEntityId: '44444444-4444-4444-8444-444444444441' };
const commandA = 'cccccccc-cccc-4ccc-8ccc-ccccccccccc1', commandB = 'cccccccc-cccc-4ccc-8ccc-ccccccccccc2';
const ref = { id: 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee1', revision: 3, digest: 'a'.repeat(64) };
const runA = 'ffffffff-ffff-4fff-8fff-fffffffffff1', runB = 'ffffffff-ffff-4fff-8fff-fffffffffff2';
class MemoryStorage {
  readonly values = new Map<string, string>();
  readonly setItem = vi.fn((key: string, value: string) => { this.values.set(key, value); });
  readonly getItem = vi.fn((key: string) => this.values.get(key) ?? null);
}
class SerialLocks {
  readonly names: string[] = [];
  private tails = new Map<string, Promise<unknown>>();
  request<T>(name: string, work: () => Promise<T>): Promise<T> {
    this.names.push(name);
    const result = (this.tails.get(name) ?? Promise.resolve()).catch(() => undefined).then(work);
    this.tails.set(name, result.catch(() => undefined));
    return result;
  }
}
const journal = (storage = new MemoryStorage(), locks: SerialLocks | null = new SerialLocks(), principal: CacheScope = cache, target: ScriptSetterScope = scope) => new ScriptSetterSubmissionJournal(principal, target, storage, locks);
const marker = (target: ScriptSetterSubmissionJournal, patch: Partial<ScriptSetterSubmission> = {}): ScriptSetterSubmission => ({
  schemaVersion: 1, scopeKey: target.scopeKey, commandId: commandA, selectionDigest: 'b'.repeat(64), previewDigest: ref.digest,
  expectedRevision: 2, expectedId: ref.id, state: 'saving', updatedAt: 1, ...patch,
});

describe('durable script setter submission markers and cross-window serialization', () => {
  it('requires write/readback proof before a prepared Run can be represented', () => {
    const storage = new MemoryStorage(), target = journal(storage);
    const saving = target.write(marker(target));
    expect(target.read()).toEqual(saving);
    const ready = target.patch(saving, { state: 'ready', briefRef: ref })!;
    const prepared = target.patch(ready, { state: 'submitting', runId: runA, sourceHash: 'c'.repeat(64) })!;
    expect(target.read()).toEqual(prepared);
    expect(prepared).toMatchObject({ commandId: commandA, runId: runA, sourceHash: 'c'.repeat(64), briefRef: ref });
  });

  it('refuses unavailable, unreadable, full and unconfirmed storage without returning a successful marker', () => {
    const absent = new ScriptSetterSubmissionJournal(cache, scope, null, new SerialLocks());
    expect(() => absent.read()).toThrow(ScriptSetterProtocolError);
    expect(() => absent.write(marker(absent))).toThrow(ScriptSetterProtocolError);
    const unreadable = new MemoryStorage(), unreadableJournal = journal(unreadable);
    unreadable.getItem.mockImplementation(() => { throw new Error('storage access denied'); });
    expect(() => unreadableJournal.read()).toThrow(ScriptSetterProtocolError);
    const full = new MemoryStorage(), fullJournal = journal(full);
    full.setItem.mockImplementation(() => { throw new Error('storage quota'); });
    expect(() => fullJournal.write(marker(fullJournal))).toThrow(ScriptSetterProtocolError);
    const unconfirmed = new MemoryStorage(), unconfirmedJournal = journal(unconfirmed);
    unconfirmed.getItem.mockImplementation(() => null);
    expect(() => unconfirmedJournal.write(marker(unconfirmedJournal))).toThrow(ScriptSetterProtocolError);
  });

  it.each([
    () => '{broken-json',
    (target: ScriptSetterSubmissionJournal) => JSON.stringify(marker(target, { schemaVersion: 99 as 1 })),
    (target: ScriptSetterSubmissionJournal) => JSON.stringify(marker(target, { scopeKey: 'another-authority:another-script' })),
    (target: ScriptSetterSubmissionJournal) => JSON.stringify({ ...marker(target), approved: true }),
  ])('preserves an unreadable original record verbatim instead of resetting or repairing it', rawValue => {
    const storage = new MemoryStorage(), target = journal(storage);
    const original = rawValue(target); storage.values.set(target.storageKey, original);
    expect(() => target.read()).toThrow(ScriptSetterProtocolError);
    expect(storage.values.get(target.storageKey)).toBe(original);
    expect(storage.setItem).not.toHaveBeenCalled();
  });

  it.each([
    { state: 'submitting', runId: runA },
    { state: 'submitting', runId: runA, briefRef: ref },
    { state: 'submitting', runId: runA, sourceHash: 'c'.repeat(64) },
    { state: 'accepted', briefRef: ref, sourceHash: 'c'.repeat(64) },
    { state: 'ready' },
  ] as Partial<ScriptSetterSubmission>[])('does not accept a Run marker without its original source hash and brief reference: %j', patch => {
    const storage = new MemoryStorage(), target = journal(storage);
    expect(() => target.write(marker(target, patch))).toThrow(ScriptSetterProtocolError);
    expect(storage.setItem).not.toHaveBeenCalled();
    storage.values.set(target.storageKey, JSON.stringify(marker(target, patch)));
    expect(() => target.read()).toThrow(ScriptSetterProtocolError);
  });

  it('serializes two windows sharing the same complete principal and original script', async () => {
    const storage = new MemoryStorage(), locks = new SerialLocks();
    const first = journal(storage, locks), second = journal(storage, locks);
    let release!: () => void;
    const gate = new Promise<void>(resolve => { release = resolve; });
    const events: string[] = [];
    const a = first.withLock(async () => { events.push('a:start'); await gate; first.write(marker(first)); events.push('a:end'); });
    const b = second.withLock(async () => { events.push('b:start'); expect(second.read()?.commandId).toBe(commandA); events.push('b:end'); });
    await vi.waitFor(() => expect(events).toEqual(['a:start']));
    release(); await Promise.all([a, b]);
    expect(events).toEqual(['a:start', 'a:end', 'b:start', 'b:end']);
    expect(locks.names[0]).toBe(locks.names[1]);
  });

  it('isolates actors and authorities while retaining the same original-operation namespace across permission epochs', async () => {
    const storage = new MemoryStorage(), locks = new SerialLocks();
    const original = journal(storage, locks), actor = journal(storage, locks, { ...cache, actorId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2' });
    const authority = journal(storage, locks, { ...cache, authorityId: 'dddddddd-dddd-4ddd-8ddd-ddddddddddd2' });
    const permission = journal(storage, locks, { ...cache, accessEpoch: '2' });
    original.write(marker(original));
    expect(actor.read()).toBeNull(); expect(authority.read()).toBeNull();
    expect(permission.storageKey).toBe(original.storageKey);
    expect(permission.read()?.commandId).toBe(commandA);
    let release!: () => void;
    const gate = new Promise<void>(resolve => { release = resolve; });
    let otherEntered = false;
    const a = original.withLock(async () => { await gate; });
    const b = actor.withLock(async () => { otherEntered = true; });
    await vi.waitFor(() => expect(otherEntered).toBe(true));
    release(); await Promise.all([a, b]);
    expect(locks.names[0]).not.toBe(locks.names[1]);
  });

  it('stops before its work when the browser cannot provide a cross-window lock', async () => {
    const target = journal(new MemoryStorage(), null), work = vi.fn(async () => 'must not execute');
    await expect(target.withLock(work)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    expect(work).not.toHaveBeenCalled();
  });

  it('cannot let completion of an old command or Run overwrite a successor marker', () => {
    const storage = new MemoryStorage(), target = journal(storage);
    const old = target.write(marker(target, { state: 'accepted', briefRef: ref, runId: runA, sourceHash: 'c'.repeat(64) }));
    const successor = target.write(marker(target, { commandId: commandB, selectionDigest: 'd'.repeat(64), state: 'ready', briefRef: { ...ref, revision: 4 } }));
    const originalRaw = storage.values.get(target.storageKey), count = storage.setItem.mock.calls.length;
    expect(target.patch(old, { state: 'resolved' })).toBeNull();
    expect(storage.values.get(target.storageKey)).toBe(originalRaw);
    expect(storage.setItem).toHaveBeenCalledTimes(count);
    const currentRun = target.write({ ...successor, state: 'accepted', runId: runB, sourceHash: 'e'.repeat(64) });
    expect(target.patch({ ...currentRun, runId: runA }, { state: 'resolved' })).toBeNull();
    expect(target.read()?.runId).toBe(runB);
  });

  it('will not apply a completion to the same command carrying a different original selection', () => {
    const storage = new MemoryStorage(), target = journal(storage);
    const current = target.write(marker(target, { state: 'ready', briefRef: ref }));
    expect(target.patch({ ...current, selectionDigest: 'f'.repeat(64) }, { state: 'resolved' })).toBeNull();
    expect(target.read()).toEqual(current);
  });

  it('hashes exact UTF-8 input without normalizing whitespace or Chinese content', async () => {
    const text = '第一场\n保留末尾空格 ';
    await expect(scriptSetterTextDigest(text)).resolves.toBe(createHash('sha256').update(text, 'utf8').digest('hex'));
    expect(await scriptSetterTextDigest(text)).not.toBe(await scriptSetterTextDigest(text.trim()));
  });
});
