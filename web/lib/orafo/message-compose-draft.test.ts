import { describe, expect, it } from 'vitest';
import { clearMessageComposeDraft, messageComposeDraftForWrite, MessageComposeDraftCache, parseMessageComposeDraft, type MessageComposeDraft } from './message-compose-draft';
import type { MessageDraft, MessagePendingWrite } from './messages';

class MemoryStorage {
  rows = new Map<string, string>();
  fail = false;
  get length() { return this.rows.size; }
  key(index: number) { return [...this.rows.keys()][index] ?? null; }
  getItem(key: string) { if (this.fail) throw new Error('unavailable'); return this.rows.get(key) ?? null; }
  setItem(key: string, value: string) { if (this.fail) throw new Error('quota'); this.rows.set(key, value); }
}
const service = 'http://127.0.0.1:5398', actor = 'workspace:actor';
const requestId = '11111111-1111-4111-8111-111111111111', messageId = '22222222-2222-4222-8222-222222222222';
const fields = (): MessageDraft => ({ kind: 'notice', title: '', summary: '', body: '', modelId: '', replacementModelId: '', subject: 'studio', action: 'none', pinned: false, startsAt: '', endsAt: '', publish: false });
const draft = (): MessageComposeDraft => ({ compose: { clientRequestId: requestId, revision: 0, draft: { ...fields(), title: '未提交标题', body: '正文\r\n原样保留' } }, initialDraft: fields() });

describe('message compose draft identity and recovery', () => {
  it('restores incomplete new input with its original request ID and initial dirty baseline', () => {
    const storage = new MemoryStorage(), cache = new MessageComposeDraftCache(storage), current = cache.get(service, actor);
    current.setValue(draft());
    expect(cache.get(service, actor)).toBe(current);
    const reopened = new MessageComposeDraftCache(storage).get(service, actor).getSnapshot();
    expect(reopened.recovered).toBe(true);
    expect(reopened.value).toEqual(draft());
    expect(reopened.value?.compose.draft).not.toEqual(reopened.value?.initialDraft);
  });
  it('restores edits against the original revision without upgrading to a newer server version', () => {
    const storage = new MemoryStorage(), value = draft();
    value.compose = { id: messageId, revision: 7, status: 'published', timeLocked: true, draft: value.compose.draft };
    value.initialDraft = { ...fields(), title: '原标题', body: '原正文' };
    new MessageComposeDraftCache(storage).get(service, actor).setValue(value);
    expect(new MessageComposeDraftCache(storage).get(service, actor).getSnapshot().value).toEqual(value);
  });
  it('isolates accounts, workspaces and API origins while retaining A after A to B to A', () => {
    const cache = new MessageComposeDraftCache(new MemoryStorage()), a = cache.get(service, actor);
    a.setValue(draft());
    expect(cache.get(service, 'workspace:other').getSnapshot().value).toBeNull();
    expect(cache.get(service, 'other:actor').getSnapshot().value).toBeNull();
    expect(cache.get('http://127.0.0.1:5399', actor).getSnapshot().value).toBeNull();
    expect(cache.get(service, actor).getSnapshot().value).toEqual(draft());
  });
  it('retains latest RAM input across SPA reopening when storage fails, then flushes it', () => {
    const storage = new MemoryStorage(), cache = new MessageComposeDraftCache(storage), current = cache.get(service, actor);
    current.setValue(draft()); storage.fail = true;
    const latest = draft(); latest.compose.draft.body = '配额失败后的最新输入'; current.setValue(latest);
    expect(cache.hasUnsaved()).toBe(true);
    expect(cache.get(service, actor).getSnapshot()).toMatchObject({ value: latest, saved: false });
    storage.fail = false; cache.flush();
    expect(cache.hasUnsaved()).toBe(false);
    expect(new MessageComposeDraftCache(storage).get(service, actor).getSnapshot().value).toEqual(latest);
  });
  it('keeps RAM input across reopening when browser storage is unavailable from the start', () => {
    const cache = new MessageComposeDraftCache(null), current = cache.get(service, actor);
    current.setValue(draft());
    expect(cache.get(service, actor).getSnapshot().value).toEqual(draft());
    expect(cache.hasUnsaved()).toBe(true);
  });
  it('does not let a late successful save clear newer input in the same SPA writer', () => {
    const cache = new MessageComposeDraftCache(new MemoryStorage()), current = cache.get(service, actor);
    current.setValue(draft()); const submitted = current.getSnapshot().value;
    const latest = draft(); latest.compose.draft.title = '后来输入'; current.setValue(latest);
    clearMessageComposeDraft(current, submitted);
    expect(current.getSnapshot().value).toEqual(latest);
    clearMessageComposeDraft(current, current.getSnapshot().value);
    expect(current.getSnapshot().value).toBeNull();
  });
  it('clears a confirmed update using the original message ID and revision despite a journal-only request ID', () => {
    const current = new MessageComposeDraftCache(new MemoryStorage()).get(service, actor), value = draft();
    value.compose = { id: messageId, revision: 7, status: 'draft', draft: value.compose.draft };
    current.setValue(value);
    const pending: MessagePendingWrite = { kind: 'update', id: messageId, expectedRevision: 7, clientRequestId: requestId, draft: { ...value.compose.draft } };
    clearMessageComposeDraft(current, messageComposeDraftForWrite(current.getSnapshot().value, pending));
    expect(current.getSnapshot().value).toBeNull();
  });
  it('clears only a matching original create and preserves changed input, versions or request identity', () => {
    const current = new MessageComposeDraftCache(new MemoryStorage()).get(service, actor), value = draft();
    current.setValue(value);
    const pending: MessagePendingWrite = { kind: 'create', expectedRevision: 0, clientRequestId: requestId, draft: { ...value.compose.draft } };
    for (const other of [{ ...pending, clientRequestId: messageId }, { ...pending, expectedRevision: 1 }, { ...pending, draft: { ...pending.draft, body: '后来输入' } }]) {
      clearMessageComposeDraft(current, messageComposeDraftForWrite(current.getSnapshot().value, other));
      expect(current.getSnapshot().value).toEqual(value);
    }
    clearMessageComposeDraft(current, messageComposeDraftForWrite(current.getSnapshot().value, pending));
    expect(current.getSnapshot().value).toBeNull();
  });
  it('clears only the explicitly adopted draft and preserves another window alternative', () => {
    const storage = new MemoryStorage(), left = new MessageComposeDraftCache(storage).get(service, actor), right = new MessageComposeDraftCache(storage).get(service, actor);
    left.setValue(draft()); const other = draft(); other.compose.draft.title = '另一窗口'; right.setValue(other);
    const reopened = new MessageComposeDraftCache(storage).get(service, actor);
    clearMessageComposeDraft(reopened, reopened.getSnapshot().value);
    expect(reopened.getSnapshot().value).toBeNull();
    expect(reopened.getSnapshot().alternatives).toHaveLength(1);
    expect(reopened.getSnapshot().alternatives[0].value).toEqual(draft());
  });
  it('whitelists input and strips unsubmitted publication/confirmation metadata', () => {
    const value = draft();
    expect(parseMessageComposeDraft({ ...value, approved: true, compose: { ...value.compose, prepared: 'not an authority', draft: { ...value.compose.draft, serverSaved: true } } })).toEqual(value);
    expect(parseMessageComposeDraft({ ...value, compose: { ...value.compose, draft: { ...value.compose.draft, publish: true } } })).toBeNull();
    expect(parseMessageComposeDraft({ ...value, compose: { ...value.compose, revision: 8 } })).toBeNull();
    expect(parseMessageComposeDraft({ ...value, compose: { ...value.compose, clientRequestId: 'replacement' } })).toBeNull();
  });
});
