import { draftObject, draftString } from './editor-draft';

export type ScriptEditorDraft = { title: string; baselineTitle: string; editing: boolean; zoom: number; chatCollapsed: boolean };
export function parseScriptEditorDraft(value: unknown): ScriptEditorDraft | null {
  if (!draftObject(value) || !draftString(value.title, 120) || !draftString(value.baselineTitle, 1000) || typeof value.editing !== 'boolean' || typeof value.chatCollapsed !== 'boolean' || typeof value.zoom !== 'number' || !Number.isFinite(value.zoom) || value.zoom < 75 || value.zoom > 150) return null;
  return { title: value.title, baselineTitle: value.baselineTitle, editing: value.editing, zoom: value.zoom, chatCollapsed: value.chatCollapsed };
}
export function restoreScriptEditorDraft(value: ScriptEditorDraft, currentTitle: string) {
  const changed = value.title !== value.baselineTitle;
  return { ...value, title: changed ? value.title : currentTitle, baselineTitle: changed ? value.baselineTitle : currentTitle, conflict: changed && value.baselineTitle !== currentTitle && value.title !== currentTitle };
}
/** Initial async thread hydration is a read, not a request to jump to the end. */
export function scriptThreadFollow(previous: string | null, next: string, loading: boolean) {
  if (loading || previous === null && !next) return { threadId: previous, followLatest: false };
  return { threadId: next, followLatest: previous !== null && previous !== next };
}
