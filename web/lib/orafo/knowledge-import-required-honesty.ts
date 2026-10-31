/** A25-N02: required mark must match local empty-value judgment at original trigger.
 * Derives from validateKnowledgeInput + the existing verified-path empty gate in MemeImportForm.
 * Does not add or loosen validation — only reports when empty is already rejected.
 */

export type KnowledgeImportRequiredField =
  | 'title'
  | 'source'
  | 'summary'
  | 'mechanism'
  | 'uses'
  | 'pitfalls'
  | 'observedAt'
  | 'expiresAt'
  | 'characters'
  | 'tags';

export type KnowledgeImportSaveIntent = 'candidate' | 'verified';

/** When the existing local empty-check rejects an empty value for this field. */
export type KnowledgeImportEmptyGate = 'always' | 'never' | 'verified-only';

export function knowledgeImportEmptyGate(field: KnowledgeImportRequiredField): KnowledgeImportEmptyGate {
  switch (field) {
    case 'title':
    case 'source':
    case 'observedAt':
    case 'expiresAt':
      return 'always';
    case 'mechanism':
    case 'uses':
    case 'pitfalls':
      // MemeImportForm verified gate: !mechanism || !uses.length || !pitfalls.length
      return 'verified-only';
    case 'summary':
    case 'characters':
    case 'tags':
      // validateKnowledgeInput does not reject empty summary/characters/tags
      return 'never';
  }
}

/** Honest required mark: true only when the local empty judgment would reject empty at this intent. */
export function knowledgeImportRequiredMark(
  field: KnowledgeImportRequiredField,
  intent: KnowledgeImportSaveIntent,
): boolean {
  const gate = knowledgeImportEmptyGate(field);
  if (gate === 'always') return true;
  if (gate === 'never') return false;
  return intent === 'verified';
}
