import { describe, expect, it } from 'vitest';
import catalogData from '../../../backend/internal/harness/script_setter_catalog.json';
import {
  emptyScriptSetterSelection, parseScriptSetterSelection, scriptSetterSelectionKey,
  validateScriptSetterSelection, type ScriptSetterCatalog, type ScriptSetterSelectionV2,
} from './script-setter-v2';

const catalog = catalogData as ScriptSetterCatalog;
const selected = (): ScriptSetterSelectionV2 => {
  const selection = emptyScriptSetterSelection();
  selection.primaryDirection = 'urban';
  selection.characters = [
    { localId: 'a', displayName: '林岚', tagIds: ['doctor', 'pro', 'flawed'] },
    { localId: 'b', displayName: '周衡', tagIds: ['sly'] },
  ];
  selection.relationships = [{ id: 'pair1', tagId: 'pair', characterIds: ['a', 'b'] }];
  selection.world.tracks = [{ id: 't1', eraId: 'modern', attributes: [] }];
  selection.hooks = [{ id: 'growth', priority: 'primary', scopeIds: ['scene'] }];
  selection.plannedEpisodes = 20;
  return selection;
};

describe('the script setter uses one executable selection contract', () => {
  it('retains named people, a two-person relationship, structure axes and one-scene output separately', () => {
    const selection = selected();
    selection.structure.scopes = [{ scopeId: 'scene', plotArc: 'three', chronology: 'nonlinear', closure: 'ring', characterArc: { id: 'hero', characterIds: ['a'] } }];
    const parsed = parseScriptSetterSelection(selection);
    expect(parsed).not.toBeNull();
    expect(validateScriptSetterSelection(parsed!, catalog)).toEqual([]);
    expect(parsed!.characters[1].tagIds).toEqual(['sly']);
    expect(parsed!.relationships[0].characterIds).toEqual(['a', 'b']);
    expect(parsed!.plannedEpisodes).toBe(20);
    expect(parsed!.outputScope).toEqual({ kind: 'scene' });
  });

  it('counts five distinct role tags rather than forbidding two people to share an occupation', () => {
    const selection = selected();
    selection.characters[1].tagIds = ['doctor', 'sly'];
    expect(validateScriptSetterSelection(selection, catalog)).toEqual([]);
    selection.characters[1].tagIds.push('genius');
    expect(validateScriptSetterSelection(selection, catalog)).toEqual(expect.arrayContaining([expect.objectContaining({ path: 'characters', severity: 'conflict' })]));
  });

  it('can restrict a secondary visual treatment to the actual ancient track', () => {
    const raw = selected();
    raw.world.tracks.push({ id: 't2', eraId: 'ancient', attributes: ['invented'] });
    raw.world.transitions = [{ from: 't1', to: 't2', mechanism: '人物穿越，仅保留原有知识', carryItems: [], retainedKnowledge: ['职业知识'], cost: '暂时不能返回' }];
    raw.look = { primaryId: 'urban', accents: [{ id: 'romance', dimension: 'light', scopeIds: ['t2'] }] };
    const parsed = parseScriptSetterSelection(raw);
    expect(parsed).not.toBeNull();
    expect(validateScriptSetterSelection(parsed!, catalog)).toEqual([]);
    expect(parsed!.look.accents[0].scopeIds).toEqual(['t2']);
  });

  it('accepts clarifications only for their exact character or world slot', () => {
    const selection = selected();
    selection.characters = [{ localId: 'a', displayName: '沈清', tagIds: ['dragon'] }];
    selection.relationships = [];
    selection.world.tracks = [{ id: 't1', eraId: 'other', attributes: [] }];
    selection.customNotes = [{ field: 'character:a', text: '龙王是都市隐身份称谓，人物仍是普通人类。' }, { field: 'world:t1', text: '当代架空港口城市。' }];
    expect(validateScriptSetterSelection(selection, catalog)).toEqual([]);
    selection.customNotes = [{ field: 'idea', text: '补了无关的一句话' }];
    const issues = validateScriptSetterSelection(selection, catalog);
    expect(issues.some(issue => issue.path.includes('characters'))).toBe(true);
    expect(issues.some(issue => issue.path.includes('world') || issue.path.includes('customNotes'))).toBe(true);
  });

  it('requires a declared relationship between two tracks while allowing an incomplete durable draft', () => {
    const selection = selected();
    selection.world.tracks.push({ id: 't2', eraId: 'ancient', attributes: [] });
    expect(parseScriptSetterSelection(selection)).not.toBeNull();
    expect(validateScriptSetterSelection(selection, catalog)).toContainEqual(expect.objectContaining({ path: 'world.transitions', severity: 'missing' }));
    selection.world.transitions = [{ from: 't1', to: 't2', mechanism: '两条时代线平行叙事，人物不穿越', carryItems: [], retainedKnowledge: [], cost: '' }];
    expect(validateScriptSetterSelection(selection, catalog)).toEqual([]);
  });

  it('does not turn a relationship label or a dangling hero reference into a character identity', () => {
    const selection = selected();
    selection.characters[0].tagIds = ['pair'];
    selection.relationships = [];
    expect(validateScriptSetterSelection(selection, catalog).some(issue => issue.path.startsWith('characters'))).toBe(true);
    selection.characters[0].tagIds = ['doctor'];
    selection.structure.scopes = [{ scopeId: 'scene', characterArc: { id: 'hero', characterIds: ['missing-person'] } }];
    expect(validateScriptSetterSelection(selection, catalog).some(issue => issue.path.startsWith('structure'))).toBe(true);
  });

  it('keeps a duplicate structure scope invalid instead of silently choosing the last arc', () => {
    const selection = selected();
    selection.structure.scopes = [{ scopeId: 'scene', plotArc: 'three' }, { scopeId: 'scene', plotArc: 'five' }];
    expect(validateScriptSetterSelection(selection, catalog)).toContainEqual(expect.objectContaining({ path: 'structure.scopes', severity: 'conflict' }));
  });

  it('requires concrete localization fields and one primary hook before preview', () => {
    const selection = selected();
    selection.audience.tagIds = ['female', 'overseas'];
    selection.hooks = [{ id: 'growth', priority: 'support', scopeIds: ['scene'] }];
    const issues = validateScriptSetterSelection(selection, catalog);
    expect(issues.some(issue => issue.path.startsWith('audience.market'))).toBe(true);
    expect(issues.some(issue => issue.path === 'hooks')).toBe(true);
    selection.audience.market = { region: '东南亚', language: '英语', localization: '保留故事地域，解释关系称谓' };
    selection.hooks[0].priority = 'primary';
    expect(validateScriptSetterSelection(selection, catalog)).toEqual([]);
  });

  it('does not resolve overlapping auxiliary treatments by click order', () => {
    const selection = selected();
    selection.look = { primaryId: 'urban', accents: [{ id: 'romance', dimension: 'light', scopeIds: ['scene'] }, { id: 'suspense', dimension: 'light', scopeIds: ['scene'] }] };
    expect(validateScriptSetterSelection(selection, catalog).some(issue => issue.path.startsWith('look.accents') && issue.severity === 'conflict')).toBe(true);
    selection.look.accents[1].dimension = 'color';
    expect(validateScriptSetterSelection(selection, catalog)).toEqual([]);
  });

  it.each([
    (value: Record<string, unknown>) => ({ ...value, schemaVersion: 99 }),
    (value: Record<string, unknown>) => ({ ...value, approved: true }),
    (value: Record<string, unknown>) => ({ ...value, outputScope: { kind: 'series' } }),
    (value: Record<string, unknown>) => ({ ...value, audience: { tagIds: [], hiddenInstruction: 'send media' } }),
  ])('rejects an unsupported executable field or version instead of repairing it', change => {
    expect(parseScriptSetterSelection(change(selected()))).toBeNull();
  });

  it('checks IDs against the real backend catalog and keeps stable object-key comparisons', () => {
    const selection = selected();
    selection.hooks[0].id = 'unregistered';
    expect(validateScriptSetterSelection(selection, catalog)).toContainEqual(expect.objectContaining({ path: 'hooks', severity: 'conflict' }));
    expect(scriptSetterSelectionKey({ a: { c: 1, b: 2 }, z: ['second', 'first'] })).toBe(scriptSetterSelectionKey({ z: ['second', 'first'], a: { b: 2, c: 1 } }));
    expect(scriptSetterSelectionKey({ values: ['second', 'first'] })).not.toBe(scriptSetterSelectionKey({ values: ['first', 'second'] }));
  });
});
