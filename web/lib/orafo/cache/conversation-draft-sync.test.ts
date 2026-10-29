import { createHash } from 'node:crypto';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { OrafoApiError, type Http } from '../http';
import { TEXT_ONLY_DRAFT, type ConversationDraftManifest } from '../conversation-draft-source';
import { LocalConversationDraftStore, type ConversationDraftScope } from '../local-conversation-draft';
import { activateSessionScope, clearSessionScope } from '../session-scope';
import { cacheScopeNamespace, type CacheScope } from './scope';
import { InputDraftClient, type InputDraft, type InputDraftTarget } from './input-draft';
import { ConversationDraftSyncBridge, draftProvenanceForManifest } from './conversation-draft-sync';
import { syncedDraftTarget } from './use-synced-conversation-draft';

const id = (n: number) => `20000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const scope: CacheScope = { schemaVersion: 1, authorityId: id(1), dataEpoch: '1', workspaceId: id(2), actorId: id(3), accessEpoch: '1', serverTime: '2026-10-24T02:00:00Z' };
const localScope: ConversationDraftScope = { namespace: cacheScopeNamespace(scope), projectId: id(4), branchId: id(5), targetId: id(6), threadId: id(7), surface: 'canvas' };
const target = syncedDraftTarget(localScope)!;
const manifest: ConversationDraftManifest = { kind: 'node', targetId: id(6), targetAvailable: true, references: [{ entityId: id(8), takeId: id(9), assetId: id(10), sourceVersion: { entityRevision: 3, takeRevision: 7, sha256: 'a'.repeat(64) } }], attachments: [] };
class MemoryStorage {
  rows = new Map<string, string>(); fail = false;
  get length() { return this.rows.size; }
  key(index: number) { return [...this.rows.keys()][index] ?? null; }
  getItem(key: string) { return this.rows.get(key) ?? null; }
  setItem(key: string, value: string) { if (this.fail) throw Error('quota'); this.rows.set(key, value); }
}
function row(text: string, revision = '1', kind: InputDraftTarget = target, extra: Partial<InputDraft> = {}): InputDraft { return { id: id(50), ...scope, scope: kind, text, revision, classification: 'mixed', sourceRefs: [{ kind: 'conversation_manifest_v1', id: id(6), revision: createHash('sha256').update(JSON.stringify(manifest)).digest('hex') }], deviceId: id(51), updatedAt: scope.serverTime, ...extra }; }
type Call = { method: string; path: string; body?: Record<string, unknown> };
const cleanups: (() => void)[] = [];
function fixture(initial: InputDraft | null = null, input = '', currentManifest = manifest, sharedStorage = new MemoryStorage(), writer = 'writer-one', currentScope = localScope) {
  const local = new LocalConversationDraftStore(currentScope, sharedStorage, writer, Date.now, currentManifest); if (input) local.setText(input);
  let latest = initial, revision = Number(initial?.revision ?? 0), serial = 100, lose = false;
  const calls: Call[] = [];
  const http = { request: async (method: string, path: string, body?: Record<string, unknown>) => {
    calls.push({ method, path, body });
    if (method === 'GET') return { draft: latest };
    latest = row(String(body?.text), String(++revision), syncedDraftTarget(currentScope)!, { classification: body?.classification as InputDraft['classification'], sourceRefs: body?.sourceRefs as InputDraft['sourceRefs'] });
    if (lose) throw Error('response lost');
    return { draft: latest };
  } } as unknown as Pick<Http, 'request'>;
  const remote = new InputDraftClient(scope, syncedDraftTarget(currentScope)!, { http, storage: new MemoryStorage(), deviceId: id(51), uuid: () => id(serial++), debounceMs: -1, pollMs: -1 });
  remote.activate(); const bridge = new ConversationDraftSyncBridge(local, remote, true); bridge.activate();
  cleanups.push(() => { bridge.dispose(); remote.dispose(); });
  return { local, remote, bridge, calls, storage: sharedStorage, initialize: () => remote.initialize(), setLatest: (value: InputDraft | null) => { latest = value; }, loseResponse: () => { lose = true; } };
}
async function settle() { await new Promise(resolve => setTimeout(resolve, 10)); }
beforeEach(() => { clearSessionScope(); activateSessionScope({ role: 'owner', csrfToken: 'sync-test', workspace: { id: scope.workspaceId, name: '测试', role: 'owner' }, user: { id: scope.actorId, name: '测试', role: 'owner' } }); });
afterEach(() => { cleanups.splice(0).forEach(cleanup => cleanup()); clearSessionScope(); });

describe('conversation draft provenance', () => {
  it('binds the full ordered manifest to one bounded SHA256 source reference', async () => {
    const large = { ...manifest, references: Array.from({ length: 200 }, (_, index) => ({ ...manifest.references[0], entityId: id(index + 200) })) };
    const provenance = await draftProvenanceForManifest(large);
    expect(provenance).toEqual({ classification: 'mixed', sourceRefs: [{ kind: 'conversation_manifest_v1', id: manifest.targetId, revision: createHash('sha256').update(JSON.stringify(large)).digest('hex') }] });
    expect((await draftProvenanceForManifest({ ...large, references: [...large.references].reverse() })).sourceRefs).not.toEqual(provenance.sourceRefs);
  });
  it('keeps pure user text separate from node/poster or missing source manifests', async () => {
    expect(await draftProvenanceForManifest(TEXT_ONLY_DRAFT)).toEqual({ classification: 'user_input', sourceRefs: [] });
    expect(await draftProvenanceForManifest(undefined)).toEqual({ classification: 'unknown', sourceRefs: [] });
    for (const kind of ['node', 'poster'] as const) expect((await draftProvenanceForManifest({ kind, references: [], attachments: [] })).classification).toBe('mixed');
  });
  it('maps canvas and script views of one thread to the same server draft', () => {
    expect(syncedDraftTarget({ ...localScope, surface: 'script' })).toEqual(target);
    expect(syncedDraftTarget({ ...localScope, threadId: 'legacy:old' })).toBeNull();
    expect(syncedDraftTarget({ ...localScope, threadId: 'new' })).toEqual({ kind: 'node', projectId: id(4), branchId: id(5), targetObjectId: id(6) });
    expect(syncedDraftTarget({ namespace: 'verified', threadId: 'new', surface: 'personal' })).toEqual({ kind: 'personal' });
  });
});

describe('mainline local draft and private server integration', () => {
  it('keeps inputs read-only until their server scope is verified, then allows editing during a conflict', async () => {
    const f = fixture(row('服务器稿'), '本机稿');
    expect(f.bridge.getState().server.canEdit).toBe(false);
    f.bridge.setText('尚未核对时的输入');
    expect(f.local.getSnapshot().text).toBe('本机稿');
    await f.initialize();
    expect(f.bridge.getState().server).toMatchObject({ status: 'conflict', canEdit: true, canSubmit: false });
    f.bridge.setText('保留并继续编辑本机稿');
    expect(f.local.getSnapshot().text).toBe('保留并继续编辑本机稿');
    clearSessionScope();
    expect(f.bridge.getState().server.canEdit).toBe(false);
    expect(f.bridge.getSnapshot().text).toBe('');
  });
  it('uploads an existing local draft with its original manifest and performs no subscription write loop', async () => {
    const f = fixture(null, '本机原输入\r\n  '); await f.initialize(); await settle();
    expect(f.remote.getSnapshot().text).toBe('本机原输入\r\n  '); await f.remote.flush(); await settle();
    expect(f.calls.filter(call => call.method === 'PUT')).toHaveLength(1);
    expect(f.calls.find(call => call.method === 'PUT')?.body).toMatchObject({ classification: 'mixed', sourceRefs: [{ kind: 'conversation_manifest_v1', id: manifest.targetId }] });
    expect(f.bridge.getSnapshot()).toMatchObject({ text: '本机原输入\r\n  ', saved: true, sourceChanged: false });
  });
  it('keeps server recovery of node text unconfirmed even if current references appear identical', async () => {
    const f = fixture(row('服务器完整原文')); await f.initialize();
    expect(f.bridge.getSnapshot()).toMatchObject({ text: '服务器完整原文', sourceChanged: true });
    expect(f.local.getManifest()).toBeUndefined(); expect(() => f.bridge.captureSubmission('服务器完整原文')).toThrow(/引用已变化/);
    expect(f.calls.filter(call => call.method === 'PUT')).toHaveLength(0);
    f.bridge.confirmSources(); await settle(); expect(f.bridge.getSnapshot().sourceChanged).toBe(false);
    expect(() => f.bridge.captureSubmission('服务器完整原文')).not.toThrow(); await f.remote.flush();
    expect(f.remote.getSnapshot().draft?.classification).toBe('mixed');
    expect(f.calls.filter(call => call.method === 'PUT')).toHaveLength(0);
  });
  it('restores pure personal text without inventing attachment confirmation', async () => {
    const personal: ConversationDraftScope = { namespace: cacheScopeNamespace(scope), threadId: id(7), surface: 'personal' };
    const f = fixture(row('个人未发送文字', '1', { kind: 'personal', threadId: id(7) }, { classification: 'user_input', sourceRefs: [] }), '', TEXT_ONLY_DRAFT, undefined, undefined, personal); await f.initialize();
    expect(f.bridge.getSnapshot()).toMatchObject({ text: '个人未发送文字', sourceChanged: false, saved: true });
    expect(f.calls.filter(call => call.method === 'PUT')).toHaveLength(0);
  });
  it('preserves both local and server drafts until an explicit remote choice, retaining the local alternative', async () => {
    const f = fixture(row('另一设备的输入'), '本机尚未发送的输入'); await f.initialize();
    expect(f.bridge.getSnapshot()).toMatchObject({ text: '本机尚未发送的输入', saved: false }); expect(f.bridge.getState().server.status).toBe('conflict');
    expect(() => f.bridge.captureSubmission('本机尚未发送的输入')).toThrow(/待核对/);
    f.bridge.chooseRemote(); expect(f.bridge.getSnapshot()).toMatchObject({ text: '另一设备的输入', sourceChanged: true });
    expect(f.bridge.getSnapshot().alternatives.map(choice => choice.text)).toContain('本机尚未发送的输入');
    expect(f.calls.filter(call => call.method === 'PUT')).toHaveLength(0);
  });
  it('uses an explicit local choice to replace the server baseline with a source-bound CAS write', async () => {
    const f = fixture(row('服务器版本', '7'), '本机版本'); await f.initialize(); f.bridge.chooseLocal(); await settle(); await f.remote.flush();
    expect(f.calls.find(call => call.method === 'PUT')?.body).toMatchObject({ text: '本机版本', expectedRevision: '7', classification: 'mixed' });
    expect(f.bridge.getSnapshot()).toMatchObject({ text: '本机版本', saved: true });
  });
  it('does not mistake normal editing of an agreed baseline for a cross-device conflict', async () => {
    const f = fixture(row('已一致的原文'), '已一致的原文'); await f.initialize(); f.bridge.setText('刚键入的新输入'); await settle();
    expect(f.bridge.getState().server.status).not.toBe('conflict'); expect(f.remote.getSnapshot().text).toBe('刚键入的新输入');
    await f.remote.flush(); expect(f.bridge.getSnapshot().saved).toBe(true);
  });
  it('blocks both capture and source assertion while the server save outcome is uncertain', async () => {
    const f = fixture(row('原文'), '原文'); await f.initialize(); const receipt = f.bridge.captureSubmission('原文');
    f.bridge.setText('后续输入'); await settle(); f.loseResponse(); await f.remote.flush();
    expect(f.bridge.getSnapshot().saved).toBe(false); expect(() => f.bridge.captureSubmission('后续输入')).toThrow(/待核对/); expect(() => f.bridge.assertSubmissionSources(receipt)).toThrow(/待核对/);
    expect(f.local.getSnapshot().text).toBe('后续输入');
  });
  it('clears only the exact accepted input and preserves typing after dispatch', async () => {
    const f = fixture(row('提交原文'), '提交原文'); await f.initialize(); const receipt = f.bridge.captureSubmission('提交原文');
    f.bridge.setText('派发后继续输入'); await settle(); f.bridge.clearAccepted(receipt); await settle();
    expect(f.bridge.getSnapshot().text).toBe('派发后继续输入'); expect(f.remote.getSnapshot().text).toBe('派发后继续输入');
  });
  it('propagates an exact accepted draft clear to server draft storage', async () => {
    const f = fixture(row('提交原文'), '提交原文'); await f.initialize(); const receipt = f.bridge.captureSubmission('提交原文'); f.bridge.clearAccepted(receipt); await settle();
    expect(f.bridge.getSnapshot().text).toBe(''); expect(f.remote.getSnapshot().text).toBe(''); await f.remote.flush(); expect(f.calls.at(-1)?.body?.text).toBe('');
  });
  it('preserves per-writer local copies before either window dispatches a server save', async () => {
    const storage = new MemoryStorage(), a = fixture(null, '', manifest, storage, 'window-a'), b = fixture(null, '', manifest, storage, 'window-b');
    await a.initialize(); await b.initialize(); a.bridge.setText('A窗口本机输入'); b.bridge.setText('B窗口本机输入'); await settle();
    const reopened = new LocalConversationDraftStore(localScope, storage, 'window-c', Date.now, manifest);
    expect([reopened.getSnapshot().text, ...reopened.getSnapshot().alternatives.map(choice => choice.text)]).toEqual(expect.arrayContaining(['A窗口本机输入', 'B窗口本机输入']));
    expect([...a.calls, ...b.calls].filter(call => call.method === 'PUT')).toHaveLength(0);
  });
  it('hides local text on account changes and keeps disabled clients unable to read or write it', async () => {
    const f = fixture(row('已核对的输入'), '已核对的输入'); await f.initialize(); clearSessionScope();
    expect(f.bridge.getSnapshot()).toMatchObject({ text: '', alternatives: [], saved: false }); f.bridge.setText('不应写入'); expect(f.local.getSnapshot().text).toBe('已核对的输入');
    const disabled = new ConversationDraftSyncBridge(f.local, null, false); disabled.activate(); disabled.setText('不应写入');
    expect(disabled.getSnapshot().text).toBe(''); expect(() => disabled.captureSubmission('私密')).toThrow(); disabled.dispose();
  });
  it('preserves the visible local version when a server import cannot be retained', async () => {
    const f = fixture(row('服务器版本'), '本机版本'); await f.initialize(); f.storage.fail = true; f.bridge.chooseRemote();
    expect(f.bridge.getSnapshot().text).toBe('本机版本'); expect(f.bridge.getSnapshot().saved).toBe(false); expect(f.calls.filter(call => call.method === 'PUT')).toHaveLength(0);
  });
  it('does not display protected local text when the initial target authorization GET fails', async () => {
    const storage = new MemoryStorage(), local = new LocalConversationDraftStore(localScope, storage, 'failed-target', Date.now, manifest); local.setText('不应预显的本机旧原文');
    const http = { request: async () => { throw new OrafoApiError(503, { code: 'unavailable', message: '目标读取暂时失败' }); } } as unknown as Pick<Http, 'request'>;
    const remote = new InputDraftClient(scope, target, { http, storage: new MemoryStorage(), debounceMs: -1, pollMs: -1 }); remote.activate();
    const bridge = new ConversationDraftSyncBridge(local, remote, true); bridge.activate(); await remote.initialize();
    expect(bridge.getSnapshot()).toMatchObject({ text: '', alternatives: [], saved: false }); expect(local.getSnapshot().text).toBe('不应预显的本机旧原文');
    bridge.dispose(); remote.dispose();
  });
  it('restarts interrupted manifest synchronization after StrictMode cleanup and setup', async () => {
    const f = fixture(null, '原本需要上传的本机输入'); await f.initialize(); f.bridge.dispose(); f.bridge.activate(); await settle();
    expect(f.remote.getSnapshot().text).toBe('原本需要上传的本机输入'); expect(f.bridge.getSnapshot().saved).toBe(true);
    f.bridge.dispose(); expect(() => f.bridge.captureSubmission('原本需要上传的本机输入')).toThrow(/待核对/);
  });
  it('deduplicates identical source-bound updates from two views of one shared input', async () => {
    const f = fixture(null, '两个视图共用一份输入'); await f.initialize(); await settle(); await f.remote.flush();
    const second = new ConversationDraftSyncBridge(f.local, f.remote, true); second.activate();
    f.bridge.setText('同一份新输入'); second.setText('同一份新输入'); await settle(); await f.remote.flush();
    second.setText('同一份新输入'); await settle(); await f.remote.flush();
    expect(f.calls.filter(call => call.method === 'PUT')).toHaveLength(2); expect(f.bridge.getSnapshot().text).toBe(second.getSnapshot().text); second.dispose();
  });
  it('does not mirror a failed local alternative restore over the remote draft', async () => {
    const f = fixture(row('服务器版本'), '当前本机稿'); await f.initialize();
    const other = new LocalConversationDraftStore(localScope, f.storage, 'other-window', Date.now, manifest); other.setText('用户要恢复的另一份'); f.local.refreshAlternatives();
    const choice = f.local.getSnapshot().alternatives.find(value => value.text === '用户要恢复的另一份')!; f.storage.fail = true; f.bridge.restore(choice.id); await settle(); await f.remote.flush();
    expect(f.local.getSnapshot()).toMatchObject({ text: '当前本机稿', saved: false }); expect(f.calls.filter(call => call.method === 'PUT')).toHaveLength(0);
  });
  it('consumes an exact ACK after the old thread input unmounts within the same login', async () => {
    const f = fixture(row('首条原输入'), '首条原输入'); await f.initialize(); const receipt = f.bridge.captureSubmission('首条原输入'); f.bridge.dispose(); f.bridge.clearAccepted(receipt); await settle();
    expect(f.local.getSnapshot().text).toBe(''); expect(f.calls.find(call => call.method === 'PUT')?.body?.text).toBe('');
  });
  it('does not consume an old input ACK after logging in as another account', async () => {
    const f = fixture(row('原账号输入'), '原账号输入'); await f.initialize(); const receipt = f.bridge.captureSubmission('原账号输入'); f.bridge.dispose(); clearSessionScope(); f.bridge.clearAccepted(receipt); await settle();
    expect(f.local.getSnapshot().text).toBe('原账号输入'); expect(f.calls.filter(call => call.method === 'PUT')).toHaveLength(0);
  });
});
