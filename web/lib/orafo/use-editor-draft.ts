import { useEffect, useMemo, useSyncExternalStore } from 'react';
import { editorDraftScopeKey, LocalEditorDraftStore, type EditorDraftScope } from './editor-draft';

export function useEditorDraft<T>(scope: EditorDraftScope, parse: (value: unknown) => T | null) {
  const key = editorDraftScopeKey(scope);
  const client = useMemo(() => new LocalEditorDraftStore(scope, parse), [key]);
  const snapshot = useSyncExternalStore(client.subscribe, client.getSnapshot, client.getSnapshot);
  useEffect(() => {
    const changed = (event: StorageEvent) => { if (client.isStorageEvent(event.key)) client.refresh(); };
    const flush = () => client.flush();
    const leaving = (event: BeforeUnloadEvent) => { if (!client.getSnapshot().saved) { event.preventDefault(); event.returnValue = ''; } };
    window.addEventListener('storage', changed); window.addEventListener('pagehide', flush); window.addEventListener('beforeunload', leaving);
    return () => { client.flush(); window.removeEventListener('storage', changed); window.removeEventListener('pagehide', flush); window.removeEventListener('beforeunload', leaving); };
  }, [client]);
  return { client, snapshot };
}
