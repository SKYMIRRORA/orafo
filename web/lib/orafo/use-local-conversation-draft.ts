import { useEffect, useMemo, useSyncExternalStore } from 'react';
import { conversationDraftScopeKey, LocalConversationDraftStore, type ConversationDraftScope } from './local-conversation-draft';
import { TEXT_ONLY_DRAFT, type ConversationDraftManifest } from './conversation-draft-source';
const sharedDrafts = new Map<string, { client: LocalConversationDraftStore; refs: number }>();

export function useLocalConversationDraft(scope: ConversationDraftScope, manifest: ConversationDraftManifest = TEXT_ONLY_DRAFT, enabled = true) {
  const key = conversationDraftScopeKey(scope), manifestKey = JSON.stringify(manifest);
  const sharedKey = `${key}:${manifestKey}`;
  const entry = useMemo(() => { if(!enabled)return{client:new LocalConversationDraftStore(scope,null,undefined,undefined,manifest),refs:0}; const current=sharedDrafts.get(sharedKey); if(current)return current; const next={client:new LocalConversationDraftStore(scope,undefined,undefined,undefined,manifest),refs:0};sharedDrafts.set(sharedKey,next);return next; }, [sharedKey,enabled]);
  const client = entry.client;
  const snapshot = useSyncExternalStore(client.subscribe, client.getSnapshot, client.getSnapshot);
  useEffect(() => {
    if(!enabled)return;
    entry.refs++;
    const changed = (event: StorageEvent) => { if (client.isStorageEvent(event.key)) client.refreshAlternatives(); };
    const flush = () => client.flush();
    const leaving = (event: BeforeUnloadEvent) => { if (client.getSnapshot().text && !client.getSnapshot().saved) { event.preventDefault(); event.returnValue = ''; } };
    window.addEventListener('storage', changed); window.addEventListener('pagehide', flush); window.addEventListener('beforeunload', leaving);
    return () => { client.flush(); window.removeEventListener('storage', changed); window.removeEventListener('pagehide', flush); window.removeEventListener('beforeunload', leaving); entry.refs--; queueMicrotask(()=>{if(entry.refs===0&&sharedDrafts.get(sharedKey)===entry)sharedDrafts.delete(sharedKey);}); };
  }, [client,entry,sharedKey,enabled]);
  return { client, snapshot };
}
