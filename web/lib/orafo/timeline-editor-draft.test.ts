import { describe, expect, it } from 'vitest';
import { LocalEditorDraftStore } from './editor-draft';
import { captionEditCommand } from './caption';
import { trimCommand, type FilmTimelineView } from './timeline';
import { planClipEdit, timelineEditBasis } from './timeline-edit-plan';
import { emptyTimelineForm, parseTimelineFormDraft, parseTimelineToolsDraft, timelineFieldsFor, timelineFieldsMatch, timelineFormConflict, timelineSelectionBaseline, type TimelineFormDraft } from './timeline-editor-draft';

function view(): FilmTimelineView {
  return { durationTick: 10000, picture: [{ id: 'clip', entityId: 'shot', kind: 'media', trackId: 'track', startTick: 0, durationTick: 5000, sourceInTick: 0, volume: 1, revision: 4, trackRevision: 2, takeId: 'take' }], narration: [], captions: [{ id: '11111111-1111-4111-8111-111111111111', text: '原字幕', startTick: 1000, endTick: 2000, revision: 6 }], tracks: [{ id: 'track', kind: 'video', revision: 2, locked: false }], titles: {}, media: [], shots: [], sources: { take: { url: '/actual.mp4', mimeType: 'video/mp4', durationMs: 10000 } } };
}
function draft(kind: 'picture' | 'caption' = 'caption'): TimelineFormDraft {
  const selected = { kind, id: kind === 'caption' ? '11111111-1111-4111-8111-111111111111' : 'clip' } as const;
  const baseline = timelineSelectionBaseline(view(), selected)!;
  return { ...emptyTimelineForm(), selected, baseline, ...timelineFieldsFor(baseline), tick: 1456 };
}
function memoryStorage() {
  const map = new Map<string, string>();
  return { get length() { return map.size; }, key: (index: number) => [...map.keys()][index] ?? null, getItem: (key: string) => map.get(key) ?? null, setItem: (key: string, value: string) => { map.set(key, value); } };
}
describe('local timeline forms', () => {
  it('reopens caption text, selection, playhead and the original caption revision', () => {
    const storage = memoryStorage(), scope = ['workspace', 'user', 'project', 'branch', 'timeline'];
    const first = new LocalEditorDraftStore(scope, parseTimelineFormDraft, storage, 'first');
    first.setValue({ ...draft(), captionText: '还没有提交的字幕', startSeconds: 1.2 });
    const reopened = new LocalEditorDraftStore(scope, parseTimelineFormDraft, storage, 'reopened');
    expect(reopened.getSnapshot()).toMatchObject({ saved: true, recovered: true, value: { captionText: '还没有提交的字幕', selected: { kind: 'caption', id: '11111111-1111-4111-8111-111111111111' }, tick: 1456, baseline: { caption: { revision: 6, text: '原字幕' } } } });
    const value = reopened.getSnapshot().value!;
    expect(captionEditCommand({ caption: value.baseline!.caption!, text: value.captionText, startTick: 1200, endTick: 2000 })?.expected).toEqual({ '11111111-1111-4111-8111-111111111111': 6 });
  });
  it('keeps old input and baseline when the server caption, clip, or track changes', () => {
    const caption = { ...draft(), captionText: '本机修改' }, fresh = view(); fresh.captions[0].revision++;
    expect(timelineFormConflict(caption, fresh)).toBe(true);
    expect(caption.baseline?.caption?.revision).toBe(6);
    const clip = { ...draft('picture'), startSeconds: 1 }, changed = view(); changed.tracks![0].revision = 3;
    expect(timelineFormConflict(clip, changed)).toBe(true);
    expect(trimCommand(clip.baseline!.clip!, 1000, 4000)?.expected).toMatchObject({ clip: 4, track: 2 });
    changed.picture = [];
    expect(timelineFormConflict(clip, changed)).toBe(true);
    expect(clip.startSeconds).toBe(1);
  });
  it('distinguishes clean fields and a confirmed readback from a dirty edit', () => {
    const value = draft();
    expect(timelineFieldsMatch(value, value.baseline)).toBe(true);
    value.captionText = '未保存';
    expect(timelineFieldsMatch(value, value.baseline)).toBe(false);
    const fresh = view(); fresh.captions[0] = { ...fresh.captions[0], text: value.captionText, revision: 7 };
    expect(timelineFieldsMatch(value, timelineSelectionBaseline(fresh, value.selected))).toBe(true);
    expect(timelineFormConflict(value, view())).toBe(false);
  });
  it('strips playback, commands, approval and source URLs instead of restoring execution', () => {
    const value = draft('picture');
    const parsed = parseTimelineFormDraft({ ...value, playing: true, confirmed: true, commands: [{}], baseline: { ...value.baseline, clip: { ...value.baseline!.clip, operation: 'send', url: '/secret' }, prepared: {} } });
    expect(parsed).toEqual(value);
    expect(JSON.stringify(parsed)).not.toMatch(/playing|confirmed|commands|prepared|secret|operation/);
  });
  it('rejects mismatched item/track identities and malformed state without changing records', () => {
    expect(parseTimelineFormDraft({ ...draft(), selected: { kind: 'picture', id: 'other' } })).toBeNull();
    const value = draft('picture');
    expect(parseTimelineFormDraft({ ...value, baseline: { ...value.baseline, track: { id: 'other' } } })).toBeNull();
    expect(parseTimelineFormDraft({ ...emptyTimelineForm(), baseline: { commands: [] } })).toBeNull();
    expect(parseTimelineFormDraft({ ...draft(), tick: Infinity })).toBeNull();
  });
  it('keeps windows and project/branch scopes separate and checkpoints before replacement', () => {
    const storage = memoryStorage(), scope = ['w', 'u', 'p', 'b'];
    const first = new LocalEditorDraftStore(scope, parseTimelineFormDraft, storage, 'one'); first.setValue({ ...draft(), captionText: '第一窗' });
    const second = new LocalEditorDraftStore(scope, parseTimelineFormDraft, storage, 'two'); second.setValue({ ...draft(), captionText: '第二窗' });
    first.refresh(); expect(first.getSnapshot().alternatives.map(item => item.value.captionText)).toContain('第二窗');
    expect(first.checkpoint()).toBe(true); first.setValue(draft('picture'));
    expect(first.getSnapshot().alternatives.map(item => item.value.captionText)).toContain('第一窗');
    expect(new LocalEditorDraftStore(['w', 'u', 'p', 'other'], parseTimelineFormDraft, storage, 'branch').getSnapshot().value).toBeNull();
  });
  it('reopens precision fields without a command; an explicit preview gets fresh native CAS', () => {
    const old = view(), fields = { selectedTake: '', trackId: 'track', sourceIn: 0, sourceOut: 2, start: 3, clipId: 'clip', moveTo: 2, slipTo: 1, basis: timelineEditBasis(old), materialOpen: true };
    const restored = parseTimelineToolsDraft({ ...fields, proposal: { command: { expected: { track: 999 } } }, confirmed: true });
    expect(restored).toEqual(fields);
    const fresh = view(); fresh.tracks![0].revision = 3; fresh.picture[0].trackRevision = 3;
    expect(restored?.basis).not.toBe(timelineEditBasis(fresh));
    const plan = planClipEdit(fresh, restored!.clipId, { operation: 'move', startTick: restored!.moveTo * 1000 });
    expect(plan.preview?.command.expected).toMatchObject({ clip: 4, track: 3 });
    expect(restored).not.toHaveProperty('proposal');
  });
});
