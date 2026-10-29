import { useEffect, useState } from 'react';
import { createRoot } from 'react-dom/client';
import PlatformMessages from '@/components/platform-messages';
import { api } from '@/lib/orafo/http';
import { activateSessionScope, sessionIdentity, suspendSessionScope } from '@/lib/orafo/session-scope';
import type { Session } from '@/lib/orafo/types';
import '@/app/globals.css';
declare global { interface Window { messagePaginationFixture: { select(actor: 'A'|'B'): Promise<void> } } }
function Fixture() {
 const [session,setSession]=useState<Session|null>(null);
 useEffect(()=>{
  let version=0;
  const select=async(actor:'A'|'B')=>{
   const current=++version;suspendSessionScope();
   const response=await fetch('/__fixture/select/'+actor);if(!response.ok)throw new Error('Actual session unavailable');
   const next=await response.json() as Session;if(current!==version)return;
   api.setCsrf(next.csrfToken);activateSessionScope(next);setSession(next);
  };
  window.messagePaginationFixture={select};void select('A');
 },[]);
 return session?<PlatformMessages owner={session.role==='owner'} namespace={sessionIdentity(session)} onOpen={()=>{throw new Error('Unexpected navigation')}}/>:<p role="status">正在连接隔离消息服务</p>;
}
createRoot(document.getElementById('root')!).render(<Fixture/>);
