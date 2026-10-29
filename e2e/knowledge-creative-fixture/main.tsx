import { useState } from 'react';
import { createRoot } from 'react-dom/client';
import KnowledgeLibrary from '../../web/components/knowledge-library';
import type { CreationStart } from '../../web/lib/orafo/creation-brief';
import { activateSessionScope } from '../../web/lib/orafo/session-scope';
import { api } from '../../web/lib/orafo/http';

const workspace = 'be5a394e-780c-4c2a-b8c1-c96ddf2b9459';
const actors = ['fa417fb5-0d37-482d-851f-991adbf98511', 'fa417fb5-0d37-482d-851f-991adbf98512'];
function activate(actor: number, realm: number) {
 const workspaceId = realm ? 'be5a394e-780c-4c2a-b8c1-c96ddf2b9460' : workspace;
 const csrfToken = `synthetic-knowledge-${realm}-${actor}`;
 activateSessionScope({ role: 'owner', user: { id: actors[actor], name: '隔离知识验收用户', role: 'owner' }, workspace: { id: workspaceId, name: '隔离知识验收', role: 'owner' }, csrfToken });
 api.setCsrf(csrfToken);
}
activate(0, 0);
const creates: { scope: string; brief: CreationStart }[] = [];
Object.assign(window, { knowledgeCreates: creates });
function Fixture() {
 const [actor, setActor] = useState(0);
 const [realm, setRealm] = useState(0);
 const scope = `${realm ? 'be5a394e-780c-4c2a-b8c1-c96ddf2b9460' : workspace}:${actors[actor]}`;
 // The realm control deliberately changes only the host namespace, so its
 // same-instance ABA test remains independent of authentication fencing.
 return <><button type="button" onClick={() => { const next = 1 - actor; activate(next, realm); setActor(next); }}>切换测试账户</button><button type="button" onClick={() => setRealm(value => 1 - value)}>切换测试作用域</button><KnowledgeLibrary key={actor} namespace={scope} canManage onCreate={async brief => { creates.push({ scope, brief }); }} /></>;
}
createRoot(document.getElementById('root')!).render(<Fixture />);
