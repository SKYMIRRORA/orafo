import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { fillScriptSetterPreset } from './script-setter-presets';
import { emptyScriptSetterSelection, type ScriptSetterCatalog, type ScriptSetterSelectionV2 } from './script-setter-v2';

const catalog = JSON.parse(readFileSync(new URL('../../../backend/internal/harness/script_setter_catalog.json', import.meta.url), 'utf8')) as ScriptSetterCatalog;
const defaultsOf = (preset: ScriptSetterCatalog['presets'][number]) => (preset as typeof preset & { defaults: ScriptSetterSelectionV2 }).defaults;
const blank = () => ({ ...emptyScriptSetterSelection(), primaryDirection: '' });

describe('server-owned script setter recipe defaults', () => {
  it.each(catalog.presets)('fills the actual typed people, world, look and structure in $name', preset => {
    const result = fillScriptSetterPreset(blank(), preset, catalog), defaults = defaultsOf(preset);
    expect(defaults).toBeDefined();
    expect(result.selection.primaryDirection).toBe(defaults.primaryDirection);
    expect(result.selection.characters).toEqual(defaults.characters); expect(result.selection.world).toEqual(defaults.world);
    expect(result.selection.look).toEqual(defaults.look); expect(result.selection.structure).toEqual(defaults.structure);
    expect(result.selection.hooks).toEqual(defaults.hooks); expect(result.selection.presetRef).toEqual({ id: preset.id, revision: preset.revision });
    expect(result.filled).toEqual(expect.arrayContaining(['创作方向', '角色设定', '时代背景', '画风', '剧本结构']));
  });
  it('retains every authored group and reports an adjusted recipe instead of overwriting a direction', () => {
    const current: ScriptSetterSelectionV2 = { ...emptyScriptSetterSelection(), primaryDirection: 'guofeng', keywords: ['武侠'], creativeIdea: '  作者的原文🙂\n', plannedEpisodes: 20,
      audience: { tagIds: ['female'], primaryPromise: '主体自己作决定' }, characters: [{ localId: 'authorA', displayName: '乔宁', tagIds: ['doctor'] }],
      world: { tracks: [{ id: 'authorWorld', eraId: 'ancient', attributes: [] }], transitions: [] }, hooks: [{ id: 'growth', priority: 'primary', scopeIds: ['scene'] }],
      look: { primaryId: 'custom', accents: [] }, structure: { scopes: [{ scopeId: 'scene', plotArc: 'five', closure: 'ring' }] }, customNotes: [{ field: 'look', text: '保持原来的清晨漫射光' }],
    };
    const preset = catalog.presets.find(item => item.id === 'career')!;
    const result = fillScriptSetterPreset(current, preset, catalog);
    expect(result.selection).toEqual({ ...current, presetRef: { id: preset.id, revision: preset.revision } });
    expect(result.filled).toEqual([]); expect(result.adjusted).toBe(true); expect(result.retained).toEqual(expect.arrayContaining(['创作方向', '角色设定', '时代背景', '画风', '剧本结构', '补充故事']));
    expect(current).not.toHaveProperty('presetRef');
  });
  it('does not bind a recipe hero to an unrelated existing person merely because the local IDs match', () => {
    const original = catalog.presets[0], defaults = structuredClone(defaultsOf(original));
    defaults.structure = { scopes: [{ scopeId: 'series', characterArc: { id: 'hero', characterIds: ['A'] } }] };
    const preset = { ...original, defaults }, current = { ...blank(), characters: [{ localId: 'A', displayName: '作者已有的另一人', tagIds: ['doctor'] }] };
    const result = fillScriptSetterPreset(current, preset, catalog);
    expect(result.selection.characters).toEqual(current.characters); expect(result.selection.structure.scopes[0].characterArc?.characterIds).toEqual([]);
    expect(result.warnings).toContain('英雄旅程仍需绑定你现有的人物，没有借用配方中的人物编号。');
  });
  it('does not bind a recipe accent to an authored world merely because its ID is the same', () => {
    const original = catalog.presets[0], defaults = structuredClone(defaultsOf(original));
    defaults.look = { primaryId: 'urban', accents: [{ id: 'romance', dimension: 'light', scopeIds: ['T1'] }] };
    const current = { ...blank(), world: { tracks: [{ id: 'T1', eraId: 'modern', attributes: [] }], transitions: [] } };
    const result = fillScriptSetterPreset(current, { ...original, defaults }, catalog);
    expect(result.selection.world).toEqual(current.world); expect(result.selection.look.accents[0].scopeIds).toEqual([]);
    expect(result.warnings).toContain('辅助画风需要重新选择你当前的作用范围。');
  });
  it('rejects an unreadable recipe default without adding even a recipe reference', () => {
    const current = blank(), preset = { ...catalog.presets[0], defaults: { schemaVersion: 99 } } as unknown as ScriptSetterCatalog['presets'][number];
    const result = fillScriptSetterPreset(current, preset, catalog);
    expect(result.selection).toEqual(current); expect(result.warnings).toHaveLength(1);
  });
});
