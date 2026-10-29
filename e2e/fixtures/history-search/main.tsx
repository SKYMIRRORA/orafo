import React, { useEffect, useMemo, useState, useSyncExternalStore } from 'react';
import { createRoot } from 'react-dom/client';
import { ConversationHistory } from '@/components/canvas/conversation-history';
import { PersonalAgentWorkspace } from '@/components/assistant/personal-agent-workspace';
import { NodeConversationHistoryClient } from '@/lib/orafo/node-conversation-history';
import { PersonalAgentRuntimeClient } from '@/lib/orafo/personal-agent-runtime';
import { OrafoApiError } from '@/lib/orafo/http';
const id=(n:number)=>`11111111-1111-4111-8111-${String(n).padStart(12,'0')}`;
const NOW='2026-10-25T00:00:00Z', P=id(1), B=id(2), O=id(3), C=id(4), C2=id(5);
const fixture={requests:[] as {method:string;path:string;q:string}[],parentSubmits:0};(window as any).__historyFixture=fixture;
const head=(next=C)=>({id:next,workspaceId:id(6),projectId:P,branchId:B,targetObjectId:O,targetTitle:'原节点',targetKind:'shot',title:next===C?'原选中对话':'正文命中的另一对话',headOrder:'0',sourceAvailable:true,readOnly:false,coverage:'complete' as const,revision:1,createdAt:NOW,updatedAt:NOW});
const request=async(method:string,path:string)=>{
 const url=new URL(path,location.origin),q=url.searchParams.get('q')||'';fixture.requests.push({method,path,q});if(method!=='GET')throw new Error('fixture forbids all writes');
 if(url.pathname.endsWith('/conversations')||url.pathname.endsWith('/node-conversations')){
  await new Promise(resolve=>setTimeout(resolve,q==='慢词'?600:15));
  if(q==='错误')throw new OrafoApiError(503,{code:'HISTORY_SEARCH_UNAVAILABLE',message:'fixture unavailable'});
  return {q,conversations:[head(q?C2:C)]};
 }
 if(url.pathname.includes('/personal/conversations/'))return {conversation:head(),turns:[]};
 if(url.pathname.includes('/node-conversations/'))return {conversation:head(),turns:[]};
 throw new Error('unexpected read '+path);
};
function App(){
 const node=useMemo(()=>new NodeConversationHistoryClient(P,B,'isolated-ui',{request} as any,null),[]);
 const personal=useMemo(()=>new PersonalAgentRuntimeClient('isolated-ui',{request} as any,{storage:null}),[]);
 const n=useSyncExternalStore(node.subscribe,node.getSnapshot,node.getSnapshot),p=useSyncExternalStore(personal.subscribe,personal.getSnapshot,personal.getSnapshot);
 const [draft,setDraft]=useState('个人尚未发送原输入🙂');
 useEffect(()=>{void node.initialize(O);void personal.initialize();return()=>{node.dispose();personal.dispose()}},[]);
 (fixture as any).state={nodeSelected:n.detail?.conversation.id,personalSelected:p.currentConversationId,personalDraft:draft,nodeQuery:n.listQuery,personalQuery:p.conversationQuery};
 const controller={...p,initialize:personal.initialize,openConversation:personal.openConversation,newConversation:personal.newConversation,send:personal.send,refresh:personal.refresh,controlRun:personal.controlRun,reviewProposal:personal.reviewProposal,loadEvents:personal.loadEvents,setPolling:personal.setPolling,refreshConversations:personal.refreshConversations,searchConversations:personal.searchConversations,loadMoreConversations:personal.loadMoreConversations,loadOlderTurns:personal.loadOlderTurns};
 return <><form id="node-host" onSubmit={event=>{event.preventDefault();fixture.parentSubmits++}}><label>原节点输入<textarea id="node-draft" defaultValue="节点尚未发送原输入🙂"/></label><ConversationHistory entries={[...n.conversations.map(row=>({id:row.id,cardId:O,title:row.title,messages:[]})),{id:'legacy:local',cardId:O,title:'本机旧记录',messages:[]}]} activeId={n.detail?.conversation.id||''} scriptId={id(7)} blockedCardIds={[]} onSelect={id=>node.open(id)} history={{searchQuery:n.listQuery,resultQuery:n.resultQuery,onSearchThreads:node.searchList,onRefreshThreads:()=>node.refreshList(),threadsLoading:n.loadingList,threadsError:n.listError}}/></form><PersonalAgentWorkspace controller={controller} projects={[]} draft={draft} onDraftChange={setDraft}/></>;
}
createRoot(document.getElementById('root')!).render(<App/>);
