import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode } from 'react';
import { cacheScopeKey, readCacheScope, type CacheIdentity, type CacheScope } from './scope';
import { disabledInputDraftSnapshot, InputDraftClient, inputDraftTargetKey, type InputDraftTarget } from './input-draft';
import { getSessionScope, onSessionScope } from '../session-scope';
import { shownError } from '../shown-error';

const ScopeContext = createContext<CacheScope | null>(null);
export function CacheScopeProvider({ value, children }: { value: CacheScope | null; children: ReactNode }) { return <ScopeContext.Provider value={value}>{children}</ScopeContext.Provider>; }
const subscribeSession = (listener: () => void) => onSessionScope(() => listener());
export function useCacheScope() {
  const scope = useContext(ScopeContext), session = useSyncExternalStore(subscribeSession, getSessionScope, getSessionScope);
  return scope && session.phase === 'active' && session.identity === `${scope.workspaceId}:${scope.actorId}` ? scope : null;
}

export function useCacheBootstrap(identity: CacheIdentity | null) {
  const session = useSyncExternalStore(subscribeSession, getSessionScope, getSessionScope);
  const identityKey = identity ? `${identity.workspaceId}:${identity.userId}` : '';
  const active = !!identity && session.phase === 'active' && session.identity === identityKey;
  const lifecycleKey = `${identityKey}:${session.generation}:${session.phase}`;
  const generation = useRef(0), activeKey = useRef(lifecycleKey);
  if (activeKey.current !== lifecycleKey) { activeKey.current = lifecycleKey; generation.current++; }
  const [state, setState] = useState<{ key: string; scope: CacheScope | null; loading: boolean; error: string | null }>({ key: lifecycleKey, scope: null, loading: active, error: null });
  const refresh = useCallback(async () => {
    const epoch = ++generation.current, key = lifecycleKey;
    if (!identity || !active) { setState({ key, scope: null, loading: false, error: null }); return; }
    setState({ key, scope: null, loading: true, error: null });
    try { const scope = await readCacheScope(identity); if (generation.current === epoch && activeKey.current === key) setState({ key, scope, loading: false, error: null }); }
    catch (error) { if (generation.current === epoch && activeKey.current === key) setState({ key, scope: null, loading: false, error: shownError(error, '当前数据服务无法核对。') }); }
  }, [lifecycleKey, active]);
  useEffect(() => { void refresh(); return () => { generation.current++; }; }, [refresh]);
  return { ...(active && state.key === lifecycleKey ? state : { scope: null, loading: active, error: null }), refresh };
}

const noopSubscribe = () => () => {};
const emptySnapshot = () => disabledInputDraftSnapshot;
type DraftEntry = { client: InputDraftClient; refs: number; started: boolean };
const clients = new Map<string, DraftEntry>();
function draftEntry(key: string, scope: CacheScope, target: InputDraftTarget): DraftEntry {
  const current = clients.get(key); if (current) return current;
  const entry = { client: new InputDraftClient(scope, target), refs: 0, started: false }; clients.set(key, entry); return entry;
}
export function usePersistentInputDraft(target: InputDraftTarget | null) {
  const scope = useCacheScope();
  const scopeKey = scope ? cacheScopeKey(scope) : '', targetKey = scope && target ? inputDraftTargetKey(target) : '';
  const generation = getSessionScope().generation;
  const key = `${scopeKey}:${generation}:${targetKey}`;
  const entry = useMemo(() => scope && target ? draftEntry(key, scope, target) : null, [key]);
  const client = entry?.client ?? null;
  const snapshot = useSyncExternalStore(client?.subscribe ?? noopSubscribe, client?.getSnapshot ?? emptySnapshot, client?.getSnapshot ?? emptySnapshot);
  useEffect(() => {
    if (!entry) return;
    entry.refs++; entry.client.activate();
    if (!entry.started) { entry.started = true; void entry.client.initialize(); }
    return () => {
      entry.refs--;
      // StrictMode's immediate cleanup/setup may reattach the exact same entry.
      queueMicrotask(() => { if (entry.refs === 0) { entry.client.dispose(); if (clients.get(key) === entry) clients.delete(key); } });
    };
  }, [entry, key]);
  return { ...snapshot, client, setText: client?.setText ?? (() => {}), flush: client?.flush ?? (async () => false), refresh: client?.refresh ?? (async () => {}), chooseLocal: client?.chooseLocal ?? (() => {}), chooseRemote: client?.chooseRemote ?? (() => {}), clearAfterAccepted: client?.clearAfterAccepted ?? (() => {}) };
}
