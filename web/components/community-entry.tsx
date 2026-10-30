import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from "react";
import { AuthGate, useSession } from "@/components/auth-gate";
import CommunityApp from "@/components/community/community-app";
import { currentSession } from "@/lib/orafo/auth";
import { navigateHash } from "@/lib/orafo/community-routing";
import { api, onUnauthorized } from "@/lib/orafo/http";
import type { Session } from "@/lib/orafo/types";
import { clearSessionScope, getSessionScope, onExternalSessionChange, onSessionScope, sessionIdentity } from '@/lib/orafo/session-scope';
import { useCacheBootstrap, type CacheScope } from '@/lib/orafo/cache';

const subscribeScope = (listener: () => void) => onSessionScope(() => listener());

function LoginCompleted({ onDone }: { onDone: (session: Session) => void }) {
  const { session } = useSession();
  useEffect(() => onDone(session), [session, onDone]);
  return <p role="status">登录成功，正在返回作品…</p>;
}

// A public reader never restores the development account automatically. The
// existing private AuthGate still owns authentication for workspace routes.
export default function CommunityEntry({ route }: { route: string }) {
  const [session, setSession] = useState<Session | null>(null);
  const [loading, setLoading] = useState(true);
  const [loggingIn, setLoggingIn] = useState(false);
  const [readError, setReadError] = useState(false);
  const [slowRead, setSlowRead] = useState(false);
  const [publicRead, setPublicRead] = useState(false);
  const scope = useSyncExternalStore(subscribeScope, getSessionScope, getSessionScope);
  const verifiedIdentity = !loading && !readError && session && scope.phase === 'active' && scope.identity === sessionIdentity(session) ? { workspaceId: session.workspace.id, userId: session.user.id } : null;
  const realm = useCacheBootstrap(verifiedIdentity);
  useEffect(() => { setSlowRead(false); if (!loading && !readError && (!session || realm.scope)) return; const timer = setTimeout(() => setSlowRead(true), 10_000); return () => clearTimeout(timer); }, [loading, readError, session, realm.scope]);
  const liveRealm = useRef<CacheScope | null>(null); liveRealm.current = realm.scope;
  const currentRealm = useCallback(() => liveRealm.current, []);
  const epoch = useRef(0);
  const refreshSession = useCallback(() => {
    const turn = ++epoch.current;
    setLoading(true); setReadError(false);
    void currentSession().then(value => {
      if (epoch.current !== turn) return;
      if (!value) { api.setCsrf(null); clearSessionScope(); }
      setSession(value);
    }).catch(() => {
      if (epoch.current === turn) setReadError(true);
    }).finally(() => { if (epoch.current === turn) setLoading(false); });
  }, []);
  useEffect(() => {
    refreshSession();
    return () => { epoch.current += 1; };
  }, [refreshSession]);
  useEffect(() => onExternalSessionChange(refreshSession), [refreshSession]);
  useEffect(() => onUnauthorized(() => { epoch.current += 1; api.setCsrf(null); clearSessionScope(); setSession(null); setLoading(false); setReadError(false); }), []);
  const completeLogin = useCallback((value: Session) => { epoch.current += 1; setSession(value); setLoggingIn(false); }, []);
  const publicFallback = <><p>原账号草稿和请求记录不会被清除。未核对身份或数据服务时，不进行写入。</p><button type="button" onClick={() => setPublicRead(true)}>只读浏览公开作品</button></>;
  if (publicRead) return <><div role="status"><span>当前只读浏览公开作品，个人草稿保持原范围。</span><button type="button" onClick={() => { setPublicRead(false); refreshSession(); }}>返回并重新核对身份</button></div><CommunityApp key="public-recovery" session={null} route={route.startsWith('post/') || route.startsWith('creator/') ? route : 'community'} onLogin={() => { setPublicRead(false); refreshSession(); }} onNavigate={navigateHash} onProject={() => setPublicRead(false)} /></>;
  if (loading || readError || session && (scope.phase !== 'active' || scope.identity !== sessionIdentity(session))) return <main className="auth-screen"><p role="status">{readError ? '登录状态暂未核对，请重新读取。' : slowRead ? '身份核对较慢，可以只读重查或浏览公开作品。' : '正在打开社区…'}</p>{(readError || slowRead) && <><button type="button" onClick={refreshSession}>只读重查登录状态</button>{publicFallback}</>}</main>;
  if (session && !realm.scope) return <main className="auth-screen"><p role="status">{realm.error || slowRead ? '社区操作的数据服务暂未核对。原记录保留，新操作暂停。' : '正在核对社区操作的数据服务…'}</p>{(realm.error || slowRead) && <><button type="button" onClick={() => { liveRealm.current = null; void realm.refresh(); }}>只读重查社区数据服务</button>{publicFallback}</>}</main>;
  return <>
    <CommunityApp key={`${session ? sessionIdentity(session) : 'anonymous'}:${scope.generation}`} session={session} realmProof={session ? { scope: realm.scope, current: currentRealm } : undefined} route={route} onLogin={() => setLoggingIn(true)} onNavigate={navigateHash} onProject={id => navigateHash(`editor/${id}`)} />
    {loggingIn && <div className="community-login-overlay" role="dialog" aria-modal="true" aria-label="登录后继续" style={{ position: "fixed", inset: 0, zIndex: 1000, background: "#101213", overflow: "auto" }}>
      <button type="button" className="secondary-button" style={{ position: "absolute", top: 16, right: 16, minHeight: 44, zIndex: 1 }} onClick={() => setLoggingIn(false)}>返回作品</button>
      <AuthGate><LoginCompleted onDone={completeLogin} /></AuthGate>
    </div>}
  </>;
}
