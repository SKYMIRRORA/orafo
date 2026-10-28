import { parseScriptSetterSelection, scriptSetterSelectionKey, type ScriptSetterCatalog, type ScriptSetterSelectionV2 } from './script-setter-v2';

type Preset = ScriptSetterCatalog['presets'][number];
export type ScriptSetterPresetFill = { selection: ScriptSetterSelectionV2; filled: string[]; retained: string[]; warnings: string[]; adjusted: boolean };
const hasStructure = (selection: ScriptSetterSelectionV2) => selection.structure.scopes.some(scope => Object.entries(scope).some(([key, value]) => key !== 'scopeId' && value !== undefined));

/** A recipe can suggest unfinished draft values. It cannot replace an author's
 * existing group or decide that an existing person with the same local ID is
 * the recipe's person. The server remains the only execution compiler. */
export function fillScriptSetterPreset(current: ScriptSetterSelectionV2, preset: Preset, catalog: ScriptSetterCatalog): ScriptSetterPresetFill {
  const next = structuredClone(current), filled: string[] = [], retained: string[] = [], warnings: string[] = [];
  const raw = (preset as Preset & { defaults?: unknown }).defaults;
  const defaults = raw === undefined ? null : parseScriptSetterSelection(raw);
  const choices = (group: string) => catalog.groups.find(item => item.id === group)?.choices ?? [];
  if (raw !== undefined && !defaults) return { selection: next, filled, retained, warnings: ['这份配方的默认设定无法核对，没有补入或替换内容。'], adjusted: true };
  if (!next.primaryDirection) { next.primaryDirection = defaults?.primaryDirection || preset.primaryDirection; filled.push('创作方向'); }
  else retained.push('创作方向');
  if (!next.keywords.length && defaults?.keywords.length && next.primaryDirection === defaults.primaryDirection) { next.keywords = structuredClone(defaults.keywords); filled.push('关键词'); }
  else if (current.keywords.length) retained.push('关键词');
  if (!next.audience.tagIds.length && !next.audience.primaryPromise && !next.audience.market && defaults && (defaults.audience.tagIds.length || defaults.audience.primaryPromise || defaults.audience.market)) { next.audience = structuredClone(defaults.audience); filled.push('目标受众'); }
  else if (next.audience.tagIds.length || next.audience.primaryPromise || next.audience.market) retained.push('目标受众');
  if (!next.characters.length && !next.relationships.length) {
    const characters = defaults?.characters.length ? structuredClone(defaults.characters) : (() => {
      const tagIds = preset.tagIds.filter(id => choices('roles').some(choice => choice.id === id && choice.dimension !== 'relationship'));
      return tagIds.length ? [{ localId: 'person1', displayName: '', tagIds }] : [];
    })();
    if (characters.length) { next.characters = characters; filled.push('角色设定'); }
    if (!next.relationships.length && defaults?.relationships.length) next.relationships = structuredClone(defaults.relationships);
  } else retained.push('角色设定');
  if (!next.world.tracks.length && !next.world.transitions.length && defaults?.world.tracks.length) { next.world = structuredClone(defaults.world); filled.push('时代背景'); }
  else if (next.world.tracks.length || next.world.transitions.length) retained.push('时代背景');
  if (!next.hooks.length) {
    const hooks = defaults?.hooks.length ? structuredClone(defaults.hooks) : preset.tagIds.filter(id => choices('hooks').some(choice => choice.id === id)).map((id, index) => ({ id, priority: index === 0 ? 'primary' as const : 'support' as const, scopeIds: ['scene'] }));
    if (hooks.length) { next.hooks = hooks; filled.push('核心看点'); }
  } else retained.push('核心看点');
  if (!next.look.primaryId && !next.look.accents.length && defaults && (defaults.look.primaryId || defaults.look.accents.length)) { next.look = structuredClone(defaults.look); filled.push('画风'); }
  else if (next.look.primaryId || next.look.accents.length) retained.push('画风');
  if (!hasStructure(current) && defaults && hasStructure(defaults)) {
    next.structure = structuredClone(defaults.structure); filled.push('剧本结构');
    if (!filled.includes('角色设定')) {
      for (const scope of next.structure.scopes) if (scope.characterArc) scope.characterArc.characterIds = [];
      if (next.structure.scopes.some(scope => scope.characterArc)) warnings.push('英雄旅程仍需绑定你现有的人物，没有借用配方中的人物编号。');
    }
  } else if (hasStructure(current)) retained.push('剧本结构');
  if (!next.creativeIdea && defaults?.creativeIdea) { next.creativeIdea = defaults.creativeIdea; filled.push('补充故事'); }
  else if (next.creativeIdea) retained.push('补充故事');
  if (defaults) {
    const recipePeople = new Set(defaults.characters.map(item => item.localId)), recipeWorlds = new Set(defaults.world.tracks.map(item => item.id));
    const validScopes = new Set(['scene', 'episode', 'series', ...next.characters.map(item => item.localId), ...next.world.tracks.map(item => item.id)]);
    const boundScopes = (values: string[]) => values.filter(id => validScopes.has(id) && (!recipePeople.has(id) || filled.includes('角色设定')) && (!recipeWorlds.has(id) || filled.includes('时代背景')));
    if (filled.includes('核心看点')) next.hooks.forEach(item => { const previous = item.scopeIds; item.scopeIds = boundScopes(previous); if (item.scopeIds.length !== previous.length) warnings.push('配方看点需要重新选择你当前的人物或时空范围。'); });
    if (filled.includes('画风')) next.look.accents.forEach(item => { const previous = item.scopeIds; item.scopeIds = boundScopes(previous); if (item.scopeIds.length !== previous.length) warnings.push('辅助画风需要重新选择你当前的作用范围。'); });
    const existing = new Set(next.customNotes.map(item => item.field));
    let skipped = 0;
    for (const item of defaults.customNotes) {
      if (existing.has(item.field)) continue;
      const group = item.field.startsWith('character:') ? '角色设定' : item.field.startsWith('world:') ? '时代背景' : ({ audience: '目标受众', hooks: '核心看点', look: '画风', structure: '剧本结构', 'ip-source': '核心看点' } as Record<string, string>)[item.field];
      if (!group || !filled.includes(group)) continue;
      if (next.customNotes.length >= 20) { skipped++; continue; }
      next.customNotes.push(structuredClone(item)); existing.add(item.field);
    }
    if (skipped) warnings.push(`${skipped}条配方说明未补入，当前说明已到20项，请先整理后再添加。`);
  }
  next.presetRef = { id: preset.id, revision: preset.revision };
  const withoutRecipe = (selection: ScriptSetterSelectionV2) => { const value = structuredClone(selection); delete value.presetRef; return value; };
  const adjusted = defaults ? scriptSetterSelectionKey(withoutRecipe(next)) !== scriptSetterSelectionKey(withoutRecipe(defaults)) : next.primaryDirection !== preset.primaryDirection || retained.length > 1;
  return { selection: next, filled, retained, warnings, adjusted };
}
