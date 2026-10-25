/** Migrate an older per-account canvas input only into a verified empty new
 * draft. Existing local/server text and the original storage key stay intact. */
export function legacyCanvasStartInput(input: {
  legacyValue: unknown;
  ready: boolean;
  canvasStart: boolean;
  newThread: boolean;
  localText: string;
  serverText?: string;
  serverRevision: string;
  serverHasDraft: boolean;
  dirty: boolean;
}): string | null {
  if (!input.ready || !input.canvasStart || !input.newThread || input.localText || input.serverText) return null;
  // An empty saved draft may be an acknowledged clear. Only a genuinely new
  // server scope can receive the legacy value, so cleared text cannot revive.
  if (input.serverRevision !== '0' || input.serverHasDraft || input.dirty) return null;
  if (typeof input.legacyValue !== 'string' || !input.legacyValue.length || input.legacyValue.length > 2000) return null;
  return input.legacyValue;
}
