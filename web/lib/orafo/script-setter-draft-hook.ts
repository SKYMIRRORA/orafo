import { useEffect, useMemo, useSyncExternalStore } from 'react';
import { ScriptSetterDraftClient, scriptSetterDraftScope, type ScriptSetterDraftContext } from './script-setter-draft';

export function useScriptSetterDraft(context: ScriptSetterDraftContext) {
  const scope = JSON.stringify(scriptSetterDraftScope(context));
  const client = useMemo(() => new ScriptSetterDraftClient(context), [scope]);
  const snapshot = useSyncExternalStore(client.subscribe, client.getSnapshot, client.getSnapshot);
  useEffect(() => {
    void client.start();
    const storage = (event: StorageEvent) => { if (client.local.isStorageEvent(event.key)) client.refreshLocal(); };
    const focus = () => { void client.refresh(); };
    const pagehide = () => { client.local.flush(); void client.flush(); };
    const leaving = (event: BeforeUnloadEvent) => { if (!client.getSnapshot().localSaved) { event.preventDefault(); event.returnValue = ''; } };
    window.addEventListener('storage', storage); window.addEventListener('focus', focus); window.addEventListener('pagehide', pagehide); window.addEventListener('beforeunload', leaving);
    return () => { client.local.flush(); void client.flush(); client.dispose(); window.removeEventListener('storage', storage); window.removeEventListener('focus', focus); window.removeEventListener('pagehide', pagehide); window.removeEventListener('beforeunload', leaving); };
  }, [client]);
  return { client, snapshot };
}
