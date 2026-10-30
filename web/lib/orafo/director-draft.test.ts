import { describe, expect, it } from 'vitest';
import { LocalEditorDraftStore } from './editor-draft';
import { parseDirectorDraft, readLegacyDirectorDraft, readDirectorBackup, mergeDirectorDraft } from './director-draft';
import { createBox, DIRECTOR_BOXES_KEY, dumpBoxes } from './director-stage';

class StorageDouble {
  rows = new Map<string, string>(); blocked = false;
  get length() { if (this.blocked) throw new Error('blocked'); return this.rows.size; }
  key(index: number) { return [...this.rows.keys()][index] ?? null; }
  getItem(key: string) { if (this.blocked) throw new Error('blocked'); return this.rows.get(key) ?? null; }
  setItem(key: string, value: string) { if (this.blocked) throw new Error('quota'); this.rows.set(key, value); }
}

describe('private director libraries', () => {
 it('copies version 1 and scoped version 2 backup bytes without normalizing names, ordering or hidden extensions', () => {
  const source = [createBox('duel'), createBox('push')]; source[0].name = '  原名\r\n保留  ';
  expect(readDirectorBackup(dumpBoxes(source))).toEqual(source);
  const scoped = JSON.stringify({ version: 2, namespace: 'original-owner', revision: '12', boxes: source });
  expect(readDirectorBackup(scoped)).toEqual(source);
  expect(() => readDirectorBackup(JSON.stringify({ version: 1, boxes: [{ ...source[0], future: 'keep original' }] }))).toThrow();
  expect(() => readDirectorBackup(JSON.stringify({ version: 2, namespace: 'original-owner', revision: '12', boxes: source, future: true }))).toThrow();
 });
 it('isolates actor/workspace and never reads or overwrites the legacy key implicitly', () => {
  const storage = new StorageDouble(), stage = createBox('duel'); storage.setItem(DIRECTOR_BOXES_KEY, dumpBoxes([stage]));
  const a = new LocalEditorDraftStore(['workspace-a', 'actor-a', 'director-library'], parseDirectorDraft, storage);
  expect(a.getSnapshot().value).toBeNull(); a.setValue({ boxes: [stage] });
  expect(new LocalEditorDraftStore(['workspace-a', 'actor-b', 'director-library'], parseDirectorDraft, storage).getSnapshot().value).toBeNull();
  expect(new LocalEditorDraftStore(['workspace-b', 'actor-a', 'director-library'], parseDirectorDraft, storage).getSnapshot().value).toBeNull();
  expect(storage.getItem(DIRECTOR_BOXES_KEY)).toBe(dumpBoxes([stage]));
  expect(new LocalEditorDraftStore(['workspace-a', 'actor-a', 'director-library'], parseDirectorDraft, storage).getSnapshot().value?.boxes[0].id).toBe(stage.id);
 });
 it('preserves both concurrent window drafts and keeps RAM edits on storage failure', () => {
  const storage = new StorageDouble(), scope = ['w', 'u', 'director-library'];
  const a = new LocalEditorDraftStore(scope, parseDirectorDraft, storage), b = new LocalEditorDraftStore(scope, parseDirectorDraft, storage);
  const left = createBox('duel'), right = createBox('push'); a.setValue({ boxes: [left] }); b.setValue({ boxes: [right] }); a.refresh();
  expect(a.getSnapshot().value?.boxes[0].id).toBe(left.id); expect(a.getSnapshot().alternatives.some(row => row.value.boxes[0].id === right.id)).toBe(true);
  storage.blocked = true; a.setValue({ boxes: [right] }); expect(a.getSnapshot().saved).toBe(false); expect(a.getSnapshot().error).toBeTruthy(); expect(a.getSnapshot().value?.boxes[0].id).toBe(right.id);
 });
 it('rejects damaged or partially invalid imports and preserves a legitimately empty stage', () => {
  expect(() => readLegacyDirectorDraft('{broken')).toThrow(); expect(() => readLegacyDirectorDraft('{"boxes":[{"id":"x"}]}')).toThrow();
  const stage = { ...createBox('blank'), actors: [] }; expect(readLegacyDirectorDraft(dumpBoxes([stage]))[0].actors).toEqual([]);
  expect(parseDirectorDraft({ boxes: [{ ...stage, actors: [{}] }] })).toBeNull();
 });
 it('copies legacy stages without replacing existing same-ID content', () => {
  const stage = createBox('duel'), newer = { ...stage, name: '当前版本' }, extra = createBox('push');
  const raw = dumpBoxes([stage, extra]); const merged = mergeDirectorDraft([newer], readLegacyDirectorDraft(raw));
  expect(merged.map(row => row.name)).toEqual(['当前版本', extra.name]); expect(raw).toBe(dumpBoxes([stage, extra]));
 });
});
