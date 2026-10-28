import { StrictMode, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { AccessKeyDialog, WorkspaceTeamDialog } from '@/components/account-access';
import { api } from '@/lib/orafo/http';
import { activateSessionScope, suspendSessionScope } from '@/lib/orafo/session-scope';
import '@/app/globals.css';

activateSessionScope({ role: 'owner', csrfToken: 'synthetic-lifecycle-csrf',
  user: { id: '11111111-1111-4111-8111-111111111111', name: '生命周期验收账号', role: 'owner' },
  workspace: { id: '22222222-2222-4222-8222-222222222222', name: '隔离验收工作室', role: 'owner' } });
api.setCsrf('synthetic-lifecycle-csrf');
function Fixture() {
  const [keys, setKeys] = useState(false), [members, setMembers] = useState(false);
  return <main><button onClick={() => setKeys(true)}>打开密钥管理</button><button onClick={() => setMembers(true)}>打开成员管理</button><button onClick={() => suspendSessionScope()}>开始身份核对</button>
    <AccessKeyDialog open={keys} owner onOpenChange={setKeys}/><WorkspaceTeamDialog open={members} owner onOpenChange={setMembers}/>
  </main>;
}
createRoot(document.getElementById('root')!).render(<StrictMode><Fixture/></StrictMode>);
