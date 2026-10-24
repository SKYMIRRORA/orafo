import { describe, expect, it } from 'vitest';
import { LocalConversationDraftStore, type ConversationDraftScope } from './local-conversation-draft';
import type { ConversationDraftManifest } from './conversation-draft-source';

class MemoryStorage {
  rows = new Map<string, string>(); fail = false;
  get length() { return this.rows.size; }
  key(index: number) { return [...this.rows.keys()][index] ?? null; }
  getItem(key: string) { return this.rows.get(key) ?? null; }
  setItem(key: string, value: string) { if (this.fail) throw new Error('quota'); this.rows.set(key, value); }
}
const scope: ConversationDraftScope = { namespace: 'workspace:author', projectId: 'project', branchId: 'branch', targetId: 'target', threadId: 'thread', surface: 'canvas' };

describe('device-local conversation draft preservation', () => {
  it('keeps the local version as a separate copy when a server draft is restored and requires source review', () => {
    const storage=new MemoryStorage(), draft=new LocalConversationDraftStore(scope,storage,'current');
    draft.setText('本机尚未发送的原稿');expect(draft.importRemote('服务器上的另一稿')).toBe(true);
    expect(draft.getSnapshot().text).toBe('服务器上的另一稿');expect(draft.getSnapshot().alternatives.map(row=>row.text)).toContain('本机尚未发送的原稿');
    expect(draft.getSnapshot().sourceChanged).toBe(true);expect(()=>draft.captureSubmission('服务器上的另一稿')).toThrow('引用已变化');
    draft.confirmSources();expect(draft.getSnapshot().sourceChanged).toBe(false);expect(()=>draft.captureSubmission('服务器上的另一稿')).not.toThrow();
  });
  it('does not replace current input if a remote copy cannot be retained locally',()=>{
    const storage=new MemoryStorage(),draft=new LocalConversationDraftStore(scope,storage,'current');draft.setText('仍需保留的输入');storage.fail=true;
    expect(draft.importRemote('远端文字')).toBe(false);expect(draft.getSnapshot().text).toBe('仍需保留的输入');
  });
  it('returns a copy of the preserved manifest and never blesses a same-text remote import with the current sources',()=>{
    const manifest:ConversationDraftManifest={kind:'node',targetId:'node',targetAvailable:true,references:[],attachments:[]};
    const draft=new LocalConversationDraftStore(scope,new MemoryStorage(),'current',Date.now,manifest);draft.setText('相同文字');
    const saved=draft.getManifest()!;saved.targetAvailable=false;expect(draft.getManifest()?.targetAvailable).toBe(true);
    draft.importRemote('相同文字');expect(draft.getManifest()).toBeUndefined();expect(draft.getSnapshot().sourceChanged).toBe(true);
  });
  it('survives closing and reopening with full Unicode text and no message truncation', () => {
    const storage = new MemoryStorage(), draft = new LocalConversationDraftStore(scope, storage, 'page-one');
    const text = '🎬完整未发草稿\n'.repeat(800); draft.setText(text);
    const reopened = new LocalConversationDraftStore(scope, storage, 'page-two');
    expect(reopened.getSnapshot().text).toBe(text); expect(reopened.getSnapshot().saved).toBe(true);
  });
  for (const [field, value] of [['namespace', 'other-account'], ['projectId', 'other-project'], ['branchId', 'other-branch'], ['targetId', 'other-target'], ['threadId', 'other-thread'], ['surface', 'script']] as const) {
    it(`keeps a different ${field} from reading the original draft`, () => {
      const storage = new MemoryStorage(); new LocalConversationDraftStore(scope, storage, 'first').setText('只属于原作用域');
      expect(new LocalConversationDraftStore({ ...scope, [field]: value }, storage, 'second').getSnapshot().text).toBe('');
    });
  }
  it('keeps both concurrent windows without last-write-wins text replacement', () => {
    const storage = new MemoryStorage(), left = new LocalConversationDraftStore(scope, storage, 'left', () => 1), right = new LocalConversationDraftStore(scope, storage, 'right', () => 2);
    left.setText('窗口甲'); right.setText('窗口乙'); left.refreshAlternatives();
    expect(left.getSnapshot().text).toBe('窗口甲'); expect(left.getSnapshot().alternatives.map(row => row.text)).toContain('窗口乙');
    right.refreshAlternatives(); expect(right.getSnapshot().text).toBe('窗口乙'); expect(right.getSnapshot().alternatives.map(row => row.text)).toContain('窗口甲');
  });
  it('explicit conflict restoration preserves the previous current input', () => {
    const storage = new MemoryStorage(), left = new LocalConversationDraftStore(scope, storage, 'left', () => 1), right = new LocalConversationDraftStore(scope, storage, 'right', () => 2);
    left.setText('第一份'); right.setText('第二份'); left.refreshAlternatives(); left.restore(left.getSnapshot().alternatives[0].id);
    expect(left.getSnapshot().text).toBe('第二份'); expect(left.getSnapshot().alternatives.map(row => row.text)).toContain('第一份');
  });
  it('does not erase newer typing after the original submitted text was accepted', () => {
    const storage = new MemoryStorage(), draft = new LocalConversationDraftStore(scope, storage, 'page');
    draft.setText('已发送的文字'); const receipt = draft.captureSubmission('已发送的文字'); draft.setText('等待时新写的草稿'); draft.clearAccepted(receipt);
    expect(draft.getSnapshot().text).toBe('等待时新写的草稿');
  });
  it('does not resurrect the restored original version after its accepted text was cleared', () => {
    const storage = new MemoryStorage(); new LocalConversationDraftStore(scope, storage, 'old-page').setText('先前未发');
    const reopened = new LocalConversationDraftStore(scope, storage, 'new-page'); reopened.clearAccepted(reopened.captureSubmission('先前未发'));
    expect(new LocalConversationDraftStore(scope, storage, 'third-page').getSnapshot().text).toBe('');
  });
  it('clearing one accepted draft leaves other windows unsent alternatives intact', () => {
    const storage = new MemoryStorage(), left = new LocalConversationDraftStore(scope, storage, 'left'), right = new LocalConversationDraftStore(scope, storage, 'right');
    left.setText('甲已发送'); const receipt = left.captureSubmission('甲已发送'); right.setText('乙尚未发送'); left.clearAccepted(receipt); left.refreshAlternatives();
    expect(left.getSnapshot().text).toBe(''); expect(left.getSnapshot().alternatives.map(row => row.text)).toContain('乙尚未发送');
  });
  it('keeps text in memory and reports a failed save, then flushes without submitting anything', () => {
    const storage = new MemoryStorage(), draft = new LocalConversationDraftStore(scope, storage, 'page'); storage.fail = true; draft.setText('存储失败也保留');
    expect(draft.getSnapshot()).toMatchObject({ text: '存储失败也保留', saved: false }); expect(draft.getSnapshot().error).toContain('尚未保存');
    storage.fail = false; draft.flush(); expect(draft.getSnapshot().saved).toBe(true); expect(new LocalConversationDraftStore(scope, storage, 'reload').getSnapshot().text).toBe('存储失败也保留');
  });
  it('does not replace the current input if a conflicting draft cannot be backed up', () => {
    const storage = new MemoryStorage(), left = new LocalConversationDraftStore(scope, storage, 'left'), right = new LocalConversationDraftStore(scope, storage, 'right');
    left.setText('当前输入'); right.setText('另一个版本'); left.refreshAlternatives(); storage.fail = true; left.restore(left.getSnapshot().alternatives[0].id);
    expect(left.getSnapshot().text).toBe('当前输入'); expect(left.getSnapshot().error).toContain('暂不替换');
  });
  it('does not grow consumed history on every keystroke in the same page', () => {
    const storage = new MemoryStorage(), draft = new LocalConversationDraftStore(scope, storage, 'page');
    for (let i = 1; i <= 300; i++) draft.setText('字'.repeat(i));
    const rows = [...storage.rows.values()].map(value => { try { return JSON.parse(value); } catch { return null; } }).filter(value => value?.version === 1);
    expect(rows).toHaveLength(1); expect(rows[0].consumed).toEqual([]);
  });
  it.each(['personal', 'canvas', 'script', 'poster'] as const)('copies a %s first draft before thread selection and restores it on reload without clearing the original', surface => {
    const storage = new MemoryStorage(), scratch = { ...scope, threadId: 'new', surface }, draft = new LocalConversationDraftStore(scratch, storage, 'page');
    const text = '首发原文🙂\n'.repeat(200); draft.setText(text);
    const original = [...storage.rows.entries()].find(([key]) => key.endsWith(':page'));
    draft.copyToThread('new-thread');
    expect(new LocalConversationDraftStore({ ...scratch, threadId: 'new-thread' }, storage, 'reload').getSnapshot().text).toBe(text);
    expect(storage.rows.get(original![0])).toBe(original![1]);
  });
  it('consumes only the copied scratch revision after acceptance, preserving later scratch typing', () => {
    const storage = new MemoryStorage(), scratch = { ...scope, threadId: 'new' }, draft = new LocalConversationDraftStore(scratch, storage, 'page');
    draft.setText('首发'); const receipt = draft.captureSubmission('首发'); draft.copyToThread('created');
    draft.setText('原窗口后来另写的文字');
    const created = new LocalConversationDraftStore({ ...scratch, threadId: 'created' }, storage, 'reload'); created.clearAccepted(receipt);
    expect(new LocalConversationDraftStore(scratch, storage, 'third').getSnapshot().text).toBe('原窗口后来另写的文字');
    expect(new LocalConversationDraftStore({ ...scratch, threadId: 'created' }, storage, 'third').getSnapshot().text).toBe('');
  });
  it('does not resurrect a copied scratch draft after the created thread accepts it', () => {
    const storage = new MemoryStorage(), scratch = { ...scope, threadId: 'new' }, draft = new LocalConversationDraftStore(scratch, storage, 'page');
    draft.setText('首发'); const receipt = draft.captureSubmission('首发'); draft.copyToThread('created');
    new LocalConversationDraftStore({ ...scratch, threadId: 'created' }, storage, 'reload').clearAccepted(receipt);
    expect(new LocalConversationDraftStore(scratch, storage, 'third').getSnapshot().text).toBe('');
  });
  it('refuses thread selection when the durable first-draft copy fails', () => {
    const storage = new MemoryStorage(), draft = new LocalConversationDraftStore({ ...scope, threadId: 'new' }, storage, 'page');
    draft.setText('原文'); storage.fail = true;
    expect(() => draft.copyToThread('created')).toThrow('副本');
    expect(draft.getSnapshot().text).toBe('原文'); storage.fail = false;
    expect(new LocalConversationDraftStore({ ...scope, threadId: 'new' }, storage, 'reload').getSnapshot().text).toBe('原文');
  });
  it('does not report local save verified when storage cannot be enumerated', () => {
    const storage = new MemoryStorage(); Object.defineProperty(storage, 'length', { get() { throw new Error('denied'); } });
    const draft = new LocalConversationDraftStore(scope, storage); const count = storage.rows.size;
    expect(draft.getSnapshot()).toMatchObject({ saved: false, text: '' }); draft.flush(); expect(storage.rows.size).toBe(count);
  });
  it.each(['X', ' X ', 'X\n'])('keeps a later revision even when its text returns to %j', later => {
    const storage = new MemoryStorage(), draft = new LocalConversationDraftStore(scope, storage, 'page');
    draft.setText('X'); const receipt = draft.captureSubmission('X'); draft.setText('Y'); draft.setText(later); draft.clearAccepted(receipt);
    expect(draft.getSnapshot().text).toBe(later); expect(new LocalConversationDraftStore(scope, storage, 'reload').getSnapshot().text).toBe(later);
  });
  it.each(['X', ' X ', 'X\n'])('keeps an edited first-thread copy at %j when its original submission is acknowledged', later => {
    const storage = new MemoryStorage(), scratch = { ...scope, threadId: 'new' }, draft = new LocalConversationDraftStore(scratch, storage, 'page');
    draft.setText('X'); const receipt = draft.captureSubmission('X'); draft.copyToThread('created');
    const current = new LocalConversationDraftStore({ ...scratch, threadId: 'created' }, storage, 'page'); current.setText('Y'); current.setText(later);
    draft.clearAccepted(receipt); current.clearAccepted(receipt);
    expect(new LocalConversationDraftStore({ ...scratch, threadId: 'created' }, storage, 'reload').getSnapshot().text).toBe(later);
    expect(new LocalConversationDraftStore(scratch, storage, 'reload').getSnapshot().text).toBe('');
  });
  it('keeps both a pending first submission and newer typing across thread creation and reload', () => {
    const storage = new MemoryStorage(), scratch = { ...scope, threadId: 'new' }, draft = new LocalConversationDraftStore(scratch, storage, 'page');
    draft.setText('首发X'); const receipt = draft.captureSubmission('首发X'); draft.setText('后来Y'); draft.copyToThread('created');
    const reloaded = new LocalConversationDraftStore({ ...scratch, threadId: 'created' }, storage, 'reload');
    expect(reloaded.getSnapshot().text).toBe('后来Y'); expect(reloaded.getSnapshot().alternatives.map(row => row.text)).toContain('首发X');
    reloaded.clearAccepted(receipt); expect(reloaded.getSnapshot().text).toBe('后来Y'); expect(reloaded.getSnapshot().alternatives.map(row => row.text)).not.toContain('首发X');
  });
  it.each(['hash', 'take', 'order', 'missing'] as const)('requires explicit source review after a restored draft has a changed %s', change => {
    const storage = new MemoryStorage(), original: ConversationDraftManifest = { kind: 'node', references: [
      { entityId: 'A', takeId: 'take-A', assetId: 'asset-A', sourceVersion: { entityRevision: 1, takeRevision: 2, sha256: 'a'.repeat(64) } },
      { entityId: 'B', takeId: 'take-B', assetId: 'asset-B', sourceVersion: { entityRevision: 2, takeRevision: 3, sha256: 'b'.repeat(64) } },
    ], attachments: [] };
    new LocalConversationDraftStore(scope, storage, 'first', Date.now, original).setText('基于原来素材写的请求');
    const current = structuredClone(original);
    if (change === 'hash') current.references[0].sourceVersion!.sha256 = 'c'.repeat(64);
    if (change === 'take') current.references[0].takeId = 'take-C';
    if (change === 'order') current.references.reverse();
    if (change === 'missing') current.references = [];
    const restored = new LocalConversationDraftStore(scope, storage, 'reload', Date.now, current);
    expect(restored.getSnapshot()).toMatchObject({ text: '基于原来素材写的请求', sourceChanged: true });
    expect(() => restored.captureSubmission('基于原来素材写的请求')).toThrow('原引用已变化或缺失');
    restored.confirmSources(); expect(restored.getSnapshot().sourceChanged).toBe(false);
    expect(restored.captureSubmission('基于原来素材写的请求').manifest).toEqual(current);
  });
  it('refuses dispatch if source versions change while a submission is being prepared', () => {
    const storage = new MemoryStorage(), original: ConversationDraftManifest = { kind: 'node', references: [], attachments: [] };
    const first = new LocalConversationDraftStore(scope, storage, 'page', Date.now, original); first.setText('X'); const receipt = first.captureSubmission('X');
    const changed = new LocalConversationDraftStore(scope, storage, 'page', Date.now, { ...original, localRevision: 'new-attachment-version' });
    expect(() => changed.assertSubmissionSources(receipt)).toThrow('引用已变化'); expect(changed.getSnapshot().text).toBe('X');
  });
});
