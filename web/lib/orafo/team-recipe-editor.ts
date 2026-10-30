import type { TeamCatalog, TeamRecipe, TeamRevision, TeamSlot } from './creative-team-center';

/** Editing offers registered text tasks without duplicating another slot's work. */
export function recipeSlotTasks(catalog: TeamCatalog, slots: TeamRecipe['slots'], personaId: string, exceptSlotId?: string): string[] {
  const persona = catalog.personas.find(row => row.personaId === personaId);
  if (!persona?.available || !persona.definition.roleId) return [];
  const assigned = new Set(slots.filter(slot => slot.slotId !== exceptSlotId).flatMap(slot => slot.taskTypes));
  return catalog.runtime.tasks.filter(task => task.available && task.executionKind !== 'specialty_text' && task.roleId === persona.definition.roleId && !assigned.has(task.taskType)).map(task => task.taskType);
}

export function newRecipeSlot(catalog: TeamCatalog, slots: TeamRecipe['slots']): TeamSlot | null {
  if (slots.length >= 36) return null;
  const persona = catalog.personas.find(row => recipeSlotTasks(catalog, slots, row.personaId).length > 0);
  if (!persona) return null;
  let suffix = 1;
  while (slots.some(slot => slot.slotId === `slot_${suffix}`)) suffix++;
  return {
    slotId: `slot_${suffix}`, personaId: persona.personaId, memberName: persona.name,
    // This is deliberately unresolved until the user chooses a saved revision.
    definitionRef: { kind: 'definition', id: persona.personaId, revision: 1, digest: '0'.repeat(64) },
    taskTypes: recipeSlotTasks(catalog, slots, persona.personaId), handoffStrategy: 'accepted_only',
  };
}

export function recipeDefinitionSelectable(revision: TeamRevision): boolean {
  // Public document views project the enabled staged revision as active.
  return revision.state === 'staged' || revision.state === 'active';
}
