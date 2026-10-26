import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useCacheScope, cacheScopeKey, cacheScopeNamespace } from './cache';
import { PersonalCommandJournal, PERSONAL_COMMAND_NOTICE, PERSONAL_COMMAND_RETAINED_MESSAGE, type PersonalCommandEntry } from './personal-command-journal';
import { getSessionScope } from './session-scope';

export function usePersonalCommandJournal(namespace: string | null) {
  const verified = useCacheScope();
  const scope = verified && namespace === cacheScopeNamespace(verified) ? verified : null;
  const scopeKey = scope ? cacheScopeKey(scope) : null;
  const ref = useRef(scope); ref.current = scope;
  const alive = useRef(true);
  const journal = useMemo(() => new PersonalCommandJournal({ getScope: () => alive.current ? ref.current : null }), []);
  useEffect(() => { alive.current = true; return () => { alive.current = false; }; }, []);
  const [state, setState] = useState<{ key: string | null; entry: PersonalCommandEntry | null; error: string }>({ key: null, entry: null, error: '' });
  const [busy, setBusy] = useState(false);
  const [retained, setRetained] = useState<{key:string;messageId:string} | null>(null);
  const readEpoch=useRef(0);
  const refresh = useCallback(() => {
    if (!alive.current) return;
    if ((ref.current ? cacheScopeKey(ref.current) : null) !== scopeKey) return;
    if (!scopeKey) { setState({ key: null, entry: null, error: '当前存档服务尚未核对，没有发送个人资料操作。' }); return; }
    const epoch=++readEpoch.current,generation=getSessionScope().generation;
    const current=()=>alive.current&&readEpoch.current===epoch&&getSessionScope().generation===generation&&(ref.current?cacheScopeKey(ref.current):null)===scopeKey;
    void journal.read().then(entry=>{if(current())setState({key:scopeKey,entry,error:''});},cause=>{if(current())setState({key:scopeKey,entry:null,error:cause instanceof Error?cause.message:'原个人资料操作尚未核对，记录已保留。'});});
  }, [scopeKey, journal]);
  useEffect(() => {
    setBusy(false); setRetained(null); refresh(); const changed = () => refresh();
    window.addEventListener(PERSONAL_COMMAND_NOTICE, changed);
    window.addEventListener('storage', changed);
    return () => { ++readEpoch.current; window.removeEventListener(PERSONAL_COMMAND_NOTICE, changed); window.removeEventListener('storage', changed); };
  }, [refresh]);
  const ready = state.key === scopeKey && !!scopeKey;
  const entry = ready ? state.entry : null;
  const error = entry && retained?.key===scopeKey && retained.messageId===entry.messageId ? PERSONAL_COMMAND_RETAINED_MESSAGE : ready ? state.error : scopeKey ? '' : '当前存档服务尚未核对，没有发送个人资料操作。';
  const recover = async () => {
    const key=scopeKey,generation=getSessionScope().generation;
    const current=()=>alive.current&&(ref.current?cacheScopeKey(ref.current):null)===key&&getSessionScope().generation===generation;
    setBusy(true);
    try { const receipt=await journal.recover(); if(current()) setRetained(receipt.localPendingRetained&&key?{key,messageId:receipt.messageId}:null); return receipt; }
    finally { if(current()) { setBusy(false); refresh(); } }
  };
  return { journal, refresh, recover, busy, entry, error, scopeKey, canWrite: ready && !entry && !error && !busy };
}
