import { useEffect, useMemo, useSyncExternalStore } from 'react';
import { editorDraftScopeKey, type EditorDraftScope } from './editor-draft';
import { LargeEditorDraftStore } from './large-editor-draft';

export function useLargeEditorDraft<T>(scope: EditorDraftScope, parse: (value: unknown) => T | null) {
  const key = editorDraftScopeKey(scope);
  const client = useMemo(() => new LargeEditorDraftStore(scope, parse), [key]);
  const snapshot = useSyncExternalStore(client.subscribe, client.getSnapshot, client.getSnapshot);
  useEffect(() => {
    const channel = typeof BroadcastChannel === 'undefined' ? null : new BroadcastChannel('orafo-large-editor-drafts-v1');
    if (channel) channel.onmessage = event => { if (event.data === key) void client.refresh(); };
    const committed = client.subscribeCommits(() => channel?.postMessage(key));
    const changed = (event: StorageEvent) => { if (client.isStorageEvent(event.key)) void client.refresh(); };
    const refresh = () => { void client.refresh(); };
    const flush = () => { void client.flush(); };
    const leaving = (event: BeforeUnloadEvent) => { if (!client.getSnapshot().saved) { event.preventDefault(); event.returnValue = ''; } };
    window.addEventListener('storage', changed); window.addEventListener('focus', refresh); window.addEventListener('pagehide', flush); window.addEventListener('beforeunload', leaving);
    return () => { void client.flush(); committed(); channel?.close(); window.removeEventListener('storage', changed); window.removeEventListener('focus', refresh); window.removeEventListener('pagehide', flush); window.removeEventListener('beforeunload', leaving); };
  }, [client, key]);
  return { client, snapshot };
}
