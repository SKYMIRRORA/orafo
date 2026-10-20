import { useCallback, useEffect, useRef, useState } from "react";
import { AuthGate, useSession } from "@/components/auth-gate";
import CommunityApp from "@/components/community/community-app";
import { currentSession } from "@/lib/orafo/auth";
import { navigateHash } from "@/lib/orafo/community-routing";
import { api, onUnauthorized } from "@/lib/orafo/http";
import type { Session } from "@/lib/orafo/types";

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
  const epoch = useRef(0);
  useEffect(() => {
    const turn = ++epoch.current;
    void currentSession().then(value => {
      if (epoch.current !== turn) return;
      if (!value) api.setCsrf(null);
      setSession(value);
    }).catch(() => {
      if (epoch.current === turn) { api.setCsrf(null); setSession(null); }
    }).finally(() => { if (epoch.current === turn) setLoading(false); });
    return () => { epoch.current += 1; };
  }, []);
  useEffect(() => onUnauthorized(() => { api.setCsrf(null); setSession(null); }), []);
  const completeLogin = useCallback((value: Session) => { epoch.current += 1; setSession(value); setLoggingIn(false); }, []);
  if (loading) return <main className="auth-screen"><p role="status">正在打开社区…</p></main>;
  return <>
    <CommunityApp session={session} route={route} onLogin={() => setLoggingIn(true)} onNavigate={navigateHash} onProject={id => navigateHash(`editor/${id}`)} />
    {loggingIn && <div className="community-login-overlay" role="dialog" aria-modal="true" aria-label="登录后继续" style={{ position: "fixed", inset: 0, zIndex: 1000, background: "#101213", overflow: "auto" }}>
      <button type="button" className="secondary-button" style={{ position: "absolute", top: 16, right: 16, minHeight: 44, zIndex: 1 }} onClick={() => setLoggingIn(false)}>返回作品</button>
      <AuthGate><LoginCompleted onDone={completeLogin} /></AuthGate>
    </div>}
  </>;
}
