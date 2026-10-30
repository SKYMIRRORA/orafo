import { describe, expect, it } from 'vitest';
import type { TeamCatalog, TeamRevision, TeamSlot } from './creative-team-center';
import { newRecipeSlot, recipeDefinitionSelectable, recipeSlotTasks } from './team-recipe-editor';

const catalog = {
  personas: ['writer', 'reviewer', 'unavailable'].map(id => ({ personaId: id, name: id, available: id !== 'unavailable', definition: { roleId: id } })),
  runtime: { tasks: [
    { taskType: 'professional.writer', roleId: 'writer', available: true },
    { taskType: 'professional.reviewer', roleId: 'reviewer', available: true },
    { taskType: 'canon.knowledge.audit', roleId: 'reviewer', available: true, executionKind: 'specialty_text' },
    { taskType: 'future.reviewer', roleId: 'reviewer', available: false },
    { taskType: 'professional.unavailable', roleId: 'unavailable', available: true },
  ] },
} as TeamCatalog;
const writer: TeamSlot = { slotId: 'slot_1', personaId: 'writer', memberName: 'writer', definitionRef: { kind: 'definition', id: 'writer', revision: 1, digest: 'a'.repeat(64) }, taskTypes: ['professional.writer'], handoffStrategy: 'accepted_only' };

describe('recipe editing preserves the registered execution contract', () => {
  it('allocates a legal unused key and unassigned executable work, retaining explicit fixed-version selection', () => {
    const slot = newRecipeSlot(catalog, [writer]);
    expect(slot).toMatchObject({ slotId: 'slot_2', personaId: 'reviewer', taskTypes: ['professional.reviewer'], handoffStrategy: 'accepted_only' });
    expect(slot?.definitionRef).toEqual({ kind: 'definition', id: 'reviewer', revision: 1, digest: '0'.repeat(64) });
    expect(writer.definitionRef.digest).toBe('a'.repeat(64));
    expect(newRecipeSlot(catalog, [writer, slot!])).toBeNull();
  });
  it('does not let a role change borrow assigned work or unavailable capabilities', () => {
    expect(recipeSlotTasks(catalog, [writer], 'writer')).toEqual([]);
    expect(recipeSlotTasks(catalog, [writer], 'writer', writer.slotId)).toEqual(['professional.writer']);
    expect(recipeSlotTasks(catalog, [], 'unavailable')).toEqual([]);
    expect(recipeSlotTasks(catalog, [], 'unknown')).toEqual([]);
    expect(recipeSlotTasks(catalog, [], 'reviewer')).toEqual(['professional.reviewer']);
  });
  it('keeps the 36-slot server ceiling and excludes non-staged saved versions', () => {
    expect(newRecipeSlot(catalog, Array.from({ length: 36 }, (_, index) => ({ ...writer, slotId: `slot_${index}` })))).toBeNull();
    for (const state of ['draft', 'validated', 'retired', 'unknown']) expect(recipeDefinitionSelectable({ state } as TeamRevision)).toBe(false);
    for (const state of ['staged', 'active']) expect(recipeDefinitionSelectable({ state } as TeamRevision)).toBe(true);
  });
});
