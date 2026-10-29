import { StrictMode, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { AuthGate, useSession } from '@/components/auth-gate';
import { LoginContactsPanel, LoginMethodSettingsPanel } from '@/components/login-security';
import '@/app/globals.css';
import { activateSessionScope } from '@/lib/orafo/session-scope';

const mode = new URLSearchParams(location.search).get('mode') || 'login';
function Content() {
  const { session } = useSession();
  const [accessReady, setAccessReady] = useState(true);
  if (mode === 'login') return <main><h1>已登录验收账号</h1><p>{session.user.name}</p></main>;
  return <main className="account-card-surface" style={{ maxWidth: 960, margin: '0 auto', padding: 16 }}>
    {mode === 'admin' ? <><button type="button" onClick={() => { setAccessReady(false); window.setTimeout(() => setAccessReady(true), 50); }}>重新核对管理员权限</button><LoginMethodSettingsPanel accessReady={accessReady}/></> : <><button type="button" onClick={() => activateSessionScope({ ...session, user: { ...session.user, id: 'actor-b', name: '另一个验收账号' }, csrfToken: 'synthetic-other-session' })}>模拟其他账号</button><LoginContactsPanel session={session}/></>}
  </main>;
}
createRoot(document.getElementById('root')!).render(<StrictMode><AuthGate><Content/></AuthGate></StrictMode>);
