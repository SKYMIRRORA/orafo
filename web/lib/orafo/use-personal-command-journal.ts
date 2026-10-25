import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useCacheScope, cacheScopeKey, cacheScopeNamespace } from './cache';
import { PersonalCommandJournal, PERSONAL_COMMAND_NOTICE, type PersonalCommandEntry } from './personal-command-journal';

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
  const refresh = useCallback(() => {
    if (!alive.current) return;
    if ((ref.current ? cacheScopeKey(ref.current) : null) !== scopeKey) return;
    if (!scopeKey) { setState({ key: null, entry: null, error: '当前存档服务尚未核对，没有发送个人资料操作。' }); return; }
    try { setState({ key: scopeKey, entry: journal.read(), error: '' }); }
    catch (cause) { setState({ key: scopeKey, entry: null, error: cause instanceof Error ? cause.message : '原个人资料操作尚未核对，记录已保留。' }); }
  }, [scopeKey, journal]);
  useEffect(() => {
    setBusy(false); refresh(); const changed = () => refresh();
    window.addEventListener(PERSONAL_COMMAND_NOTICE, changed);
    window.addEventListener('storage', changed);
    return () => { window.removeEventListener(PERSONAL_COMMAND_NOTICE, changed); window.removeEventListener('storage', changed); };
  }, [refresh]);
  const ready = state.key === scopeKey && !!scopeKey;
  const entry = ready ? state.entry : null, error = ready ? state.error : scopeKey ? '' : '当前存档服务尚未核对，没有发送个人资料操作。';
  const recover = async () => { const key = scopeKey; setBusy(true); try { return await journal.recover(); } finally { if (alive.current && (ref.current ? cacheScopeKey(ref.current) : null) === key) { setBusy(false); refresh(); } } };
  return { journal, refresh, recover, busy, entry, error, scopeKey, canWrite: ready && !entry && !error && !busy };
}
