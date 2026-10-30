import { z } from 'zod';
const key = z.string().regex(/^[a-z][a-z0-9_]{0,79}$/);
export const teamRecipeSelectionSchema = z.object({ recipeRef: z.object({ kind: z.literal('recipe'), id: key, revision: z.number().int().positive().safe(), digest: z.string().regex(/^[a-f0-9]{64}$/) }).strict(), slotId: key }).strict();
export type TeamRecipeSelection = z.infer<typeof teamRecipeSelectionSchema>;
export function teamRecipeQuery(selection?: TeamRecipeSelection): string {
  return selection ? `&${new URLSearchParams({ teamRecipeSelection: JSON.stringify(teamRecipeSelectionSchema.parse(selection)) })}` : '';
}
