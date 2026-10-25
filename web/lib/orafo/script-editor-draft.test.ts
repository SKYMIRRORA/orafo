import { describe, expect, it } from 'vitest';
import { parseScriptEditorDraft, restoreScriptEditorDraft, scriptThreadFollow } from './script-editor-draft';

const value = { title: '未失焦的标题', baselineTitle: '原标题', editing: true, zoom: 120, chatCollapsed: true };
describe('script editor local UI drafts', () => {
  it('restores an uncommitted title and UI without storing manuscript or execution state', () => {
    expect(parseScriptEditorDraft({ ...value, busy: true, approved: true, document: 'not this store' })).toEqual(value);
    expect(restoreScriptEditorDraft(value, '原标题')).toMatchObject({ ...value, conflict: false });
  });
  it('keeps an old title baseline on a newer server title and accepts only identical confirmation', () => {
    expect(restoreScriptEditorDraft(value, '服务端新版')).toMatchObject({ title: value.title, baselineTitle: '原标题', conflict: true });
    expect(restoreScriptEditorDraft(value, value.title).conflict).toBe(false);
    expect(restoreScriptEditorDraft({ ...value, title: '原标题' }, '服务端新版')).toMatchObject({ title: '服务端新版', baselineTitle: '服务端新版', conflict: false });
  });
  it('rejects damaged editor state', () => {
    expect(parseScriptEditorDraft({ ...value, zoom: 10000 })).toBeNull();
    expect(parseScriptEditorDraft({ ...value, title: false })).toBeNull();
  });
  it('keeps the restored scroll during initial thread hydration, then follows real thread changes', () => {
    expect(scriptThreadFollow(null, '', false)).toEqual({ threadId: null, followLatest: false });
    expect(scriptThreadFollow(null, 'old-thread', true)).toEqual({ threadId: null, followLatest: false });
    expect(scriptThreadFollow(null, 'old-thread', false)).toEqual({ threadId: 'old-thread', followLatest: false });
    expect(scriptThreadFollow('old-thread', '', true)).toEqual({ threadId: 'old-thread', followLatest: false });
    expect(scriptThreadFollow('old-thread', 'other-thread', false).followLatest).toBe(true);
    expect(scriptThreadFollow('old-thread', '', false).followLatest).toBe(true);
    expect(scriptThreadFollow('old-thread', 'old-thread', false).followLatest).toBe(false);
  });
});
