import { describe, expect, it } from 'vitest';
import catalogData from '../../../backend/internal/harness/script_setter_catalog.json';
import { emptyScriptSetterSelection, parseScriptSetterSelection, validateScriptSetterSelection, type ScriptSetterCatalog, type ScriptSetterSelectionV2 } from './script-setter-v2';

const catalog = catalogData as ScriptSetterCatalog;
const base = (): ScriptSetterSelectionV2 => structuredClone(catalog.presets.find(p => p.id === 'career')!.defaults!);
const entityA = { entityId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1', revision: 2 };
const entityB = { entityId: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1', revision: 2 };
function blocked(selection: ScriptSetterSelectionV2, path: string) {
  // These are valid editable drafts. Formal validation must explain the missing
  // decision; changing the durable draft parser to reject them loses author work.
  expect(parseScriptSetterSelection(selection)).toEqual(selection);
  return validateScriptSetterSelection(selection, catalog).some(issue => issue.severity !== 'advisory' && issue.path.startsWith(path));
}

describe('script setter semantic audit against the real authoritative catalog', () => {
  it('keeps an automatic empty configuration valid without inventing people, worlds or visual choices', () => {
    const selection = emptyScriptSetterSelection();
    expect(validateScriptSetterSelection(selection, catalog)).toEqual([]);
    expect(selection.characters).toEqual([]); expect(selection.world.tracks).toEqual([]); expect(selection.look.primaryId).toBe('');
  });

  it.each(catalog.presets)('keeps all declared $id recipe tags represented in its typed defaults', preset => {
    const value = preset.defaults!;
    const represented = new Set([...value.characters.flatMap(c => c.tagIds), ...value.relationships.map(r => r.tagId), ...value.hooks.map(h => h.id)]);
    expect(preset.tagIds.filter(tag => !represented.has(tag))).toEqual([]);
    expect(validateScriptSetterSelection(value, catalog)).toEqual([]);
    expect(value.outputScope.kind).toBe('scene'); expect(value.plannedEpisodes).toBeLessThanOrEqual(20);
  });

  it.each([entityA, { entityId: entityA.entityId.toUpperCase(), revision: 3 }])('does not turn two aliases of the same bound formal person into a double-strong relationship', alias => {
    const selection = base();
    selection.characters[0].entityRef = entityA; selection.characters[1].entityRef = alias;
    selection.relationships = [{ id: 'pair1', tagId: 'pair', characterIds: ['A', 'B'] }];
    expect(blocked(selection, 'relationships')).toBe(true);
  });

  it('allows a double-strong relationship between two independent bound people', () => {
    const selection = base();
    selection.characters[0].entityRef = entityA; selection.characters[1].entityRef = entityB;
    selection.relationships = [{ id: 'pair1', tagId: 'pair', characterIds: ['A', 'B'] }];
    expect(validateScriptSetterSelection(selection, catalog)).toEqual([]);
  });

  it('requires custom visual instructions for a custom accent as well as a custom primary look', () => {
    const selection = base(); selection.look.accents = [{ id: 'custom', dimension: 'texture', scopeIds: ['T1'] }];
    expect(blocked(selection, 'customNotes.look')).toBe(true);
    selection.customNotes.push({ field: 'look', text: '材质维度保留纸张纤维，其余光线与色彩沿用主基调。' });
    expect(validateScriptSetterSelection(selection, catalog)).toEqual([]);
  });

  it.each([['A', 'T1'], ['T1', 'A']])('flags overlapping character/world treatments on the same visual dimension: %s and %s', (first, second) => {
    const selection = base();
    selection.look.accents = [{ id: 'film', dimension: 'color', scopeIds: [first] }, { id: 'suspense', dimension: 'color', scopeIds: [second] }];
    expect(blocked(selection, 'look.accents')).toBe(true);
  });

  it('allows different visual dimensions on a character and its world', () => {
    const selection = base(); selection.look.accents = [{ id: 'film', dimension: 'texture', scopeIds: ['A'] }, { id: 'suspense', dimension: 'color', scopeIds: ['T1'] }];
    expect(validateScriptSetterSelection(selection, catalog)).toEqual([]);
  });

  it.each(['fusion', 'hook', 'accent'])('keeps a dangling %s scope editable but explains why it cannot be formally previewed', kind => {
    const selection = base();
    if (kind === 'fusion') selection.secondaryGenres = [{ id: 'suspense', purpose: '让原人物行动中出现一个待解释的线索。', scopeIds: ['removedPerson'] }];
    if (kind === 'hook') selection.hooks = [{ id: 'growth', priority: 'primary', scopeIds: ['removedPerson'] }];
    if (kind === 'accent') selection.look.accents = [{ id: 'film', dimension: 'texture', scopeIds: ['removedWorld'] }];
    expect(blocked(selection, kind === 'fusion' ? 'secondaryGenres' : kind === 'hook' ? 'hooks' : 'look.accents')).toBe(true);
  });

  it.each(['fusion', 'hook', 'accent'])('requires a nonempty formal scope for %s while retaining its unfinished draft', kind => {
    const selection = base();
    if (kind === 'fusion') selection.secondaryGenres = [{ id: 'suspense', purpose: '保留一个疑问。', scopeIds: [] }];
    if (kind === 'hook') selection.hooks = [{ id: 'growth', priority: 'primary', scopeIds: [] }];
    if (kind === 'accent') selection.look.accents = [{ id: 'film', dimension: 'texture', scopeIds: [] }];
    expect(blocked(selection, kind === 'fusion' ? 'secondaryGenres' : kind === 'hook' ? 'hooks' : 'look.accents')).toBe(true);
  });

  it('requires a purpose for a chosen secondary genre instead of silently using its name as the story', () => {
    const selection = base(); selection.secondaryGenres = [{ id: 'suspense', purpose: '', scopeIds: ['scene'] }];
    expect(blocked(selection, 'secondaryGenres')).toBe(true);
  });

  it('does not use a world attribute as a historical era merely because both appear in the era catalog', () => {
    const selection = base(); selection.world.tracks[0].eraId = 'apocalypse';
    expect(blocked(selection, 'world')).toBe(true);
  });

  it('does not put a second historical era into one track’s world attributes', () => {
    const selection = base(); selection.world.tracks[0].attributes = ['ancient'];
    expect(blocked(selection, 'world')).toBe(true);
  });

  it('requires a second actual track and declared relation before claiming parallel worlds', () => {
    const selection = base(); selection.world.tracks[0].attributes = ['parallel'];
    expect(blocked(selection, 'world')).toBe(true);
  });

  it('rejects a keyword that belongs to a different primary direction without erasing the draft', () => {
    const selection = base(); selection.keywords = ['仙侠'];
    expect(blocked(selection, 'keywords')).toBe(true);
  });

  it('keeps two unbound same-name people distinct until an author binds formal identities', () => {
    const selection = base(); selection.characters[1].displayName = selection.characters[0].displayName;
    selection.relationships = [{ id: 'pair1', tagId: 'pair', characterIds: ['A', 'B'] }];
    expect(validateScriptSetterSelection(selection, catalog)).toEqual([]);
  });

  it('explains an unfinished market even after the author removes the overseas tag', () => {
    const selection = base(); selection.audience.market = { region: '', language: '', localization: '保留尚未填完的本地化想法' };
    expect(blocked(selection, 'audience.market')).toBe(true);
  });

  it('does not let a person occupy a reserved scope or a world borrow a person’s scope', () => {
    const selection = base(); selection.characters[0].localId = 'scene';
    expect(blocked(selection, 'characters')).toBe(true);
    selection.characters[0].localId = 'A'; selection.world.tracks[0].id = 'A';
    expect(blocked(selection, 'world')).toBe(true);
  });

  it('does not use a second copy of the primary genre or look as a distinct auxiliary choice', () => {
    const selection = base(); selection.secondaryGenres = [{ id: selection.primaryDirection, purpose: '不重复兑现同一承诺', scopeIds: ['scene'] }];
    expect(blocked(selection, 'secondaryGenres')).toBe(true);
    selection.secondaryGenres = []; selection.look.accents = [{ id: selection.look.primaryId, dimension: 'texture', scopeIds: ['scene'] }];
    expect(blocked(selection, 'look.accents')).toBe(true);
  });

  it('requires a known recipe revision without discarding its edited draft', () => {
    const selection = base(); selection.presetRef = { id: 'career', revision: 999 };
    expect(blocked(selection, 'presetRef')).toBe(true);
  });
});
