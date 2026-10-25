import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { readNodeTranscript, serializeNodeTranscript } from './node-conversation-export';
import { NodeConversationHistoryClient, nodeConversationMessages, type NodeConversation, type NodeConversationDetail, type NodeConversationTurn } from './node-conversation-history';
import { cacheScopeNamespace, type CacheScope } from './cache/scope';
import { activateSessionScope, clearSessionScope } from './session-scope';
import { OrafoApiError } from './http';
import type { Session } from './types';

const id=(n:number)=>`a1300000-0000-4000-8000-${String(n).padStart(12,'0')}`;
const session={user:{id:id(1),name:'A',role:'owner'},workspace:{id:id(2),name:'WS',role:'owner'},csrfToken:'test',role:'owner'} as Session;
const scope:CacheScope={schemaVersion:1,authorityId:id(3),dataEpoch:'1',accessEpoch:'1',workspaceId:id(2),actorId:id(1),serverTime:'2026-10-25T14:00:00Z'};
const head:NodeConversation={id:id(4),workspaceId:id(2),projectId:id(5),branchId:id(6),targetObjectId:id(7),targetTitle:'原角色',targetKind:'character',title:'已保存的讨论',headOrder:'3',sourceAvailable:true,readOnly:false,coverage:'complete',createdAt:'2026-10-25T14:00:00Z',updatedAt:'2026-10-25T14:00:00Z'};
const legacy=(n:number,order=String(n),body=`原话${n}🎬`):NodeConversationTurn=>({id:id(n+100),conversationId:head.id,historyOrder:order,kind:'legacy',instruction:'',createdAt:head.createdAt,legacy:{messages:[{role:'user',text:body},{role:'agent',text:`回复${n}`}],author:'unknown',sourceEntityId:id(7),sourceRevision:1,legacyTopicId:`旧话题${n}`}});
const page=(turns:NodeConversationTurn[],cursor:string|null=null,patch:Partial<NodeConversation>={}):NodeConversationDetail=>({conversation:{...head,...patch},turns,olderCursor:cursor});
const messages=(turn:NodeConversationTurn)=>nodeConversationMessages({conversation:head,turns:[turn]});
function reader(pages:NodeConversationDetail[],patch:Partial<Parameters<typeof readNodeTranscript>[0]>={}) {
 const readPage=vi.fn(async(_cursor:string|null,_signal?:AbortSignal)=>{const next=pages.shift();if(!next)throw new Error('unexpected GET');return next;});
 return {readPage,read:()=>readNodeTranscript({scope,head,pendingRunIds:[],messagesOf:messages,readPage,assertCurrent:()=>{},...patch})};
}
beforeEach(()=>{clearSessionScope();activateSessionScope(session);});
const clients:NodeConversationHistoryClient[]=[];afterEach(()=>{clients.forEach(c=>c.dispose());clients.length=0;clearSessionScope();});

it('reads every original cursor page without using the live head as a false throughSeq',async()=>{
 const r=reader([page([legacy(2),legacy(3)],'cursor-one',{headOrder:'9007199254740999'}),page([legacy(1)],null,{headOrder:'9007199254741000'})]);
 const result=await r.read();expect(r.readPage.mock.calls.map(([cursor])=>[cursor])).toEqual([[null],['cursor-one']]);
 expect(result.manifest.throughSeq).toBe('3');expect(result.manifest.observedHeadOrder).toBe('9007199254740999');
 expect(result.turns.map(t=>t.historyOrder)).toEqual(['1','2','3']);expect(result.manifest.turnCount).toBe(3);expect(result.manifest.messageCount).toBe(6);
 expect(result.turns[0].messages[0].text).toBe('原话1🎬');expect(result.turns[0].legacy?.author).toBe('unknown');
});
for(const [name,pages]of[
 ['page-gap',[page([legacy(1),legacy(3)])]],
 ['between-page-gap',[page([legacy(4),legacy(5)],'older',{headOrder:'5'}),page([legacy(1),legacy(2)],null,{headOrder:'5'})]],
 ['missing-prefix',[page([legacy(2),legacy(3)])]],
]as const)it(`rejects ${name} rather than asserting complete coverage`,async()=>{await expect(reader([...pages]).read()).rejects.toThrow();});
it('bounds a non-cooperative hanging read by wall time and ignores its eventual late rejection',async()=>{
 vi.useFakeTimers();let reject:((e:Error)=>void)|undefined,settled:unknown;const readPage=vi.fn(()=>new Promise<NodeConversationDetail>((_resolve,r)=>{reject=r;}));
 const result=readNodeTranscript({scope,head,pendingRunIds:[],messagesOf:messages,readPage,assertCurrent:()=>{},timeoutMs:10} as Parameters<typeof readNodeTranscript>[0]);result.then(()=>{settled='resolved';},e=>{settled=e;});
 try{await vi.advanceTimersByTimeAsync(11);expect(settled).toBeInstanceOf(Error);expect(String(settled)).toContain('时限');expect(vi.getTimerCount()).toBe(0);}finally{reject?.(new Error('late transport rejection'));await result.catch(()=>{});await vi.runAllTimersAsync();vi.useRealTimers();}
});
it('removes its external abort listener and deadline after a successful read',async()=>{
 vi.useFakeTimers();const host=new AbortController(),add=vi.spyOn(host.signal,'addEventListener'),remove=vi.spyOn(host.signal,'removeEventListener');const r=reader([page([legacy(1)])],{signal:host.signal,timeoutMs:10});
 try{await r.read();expect(vi.getTimerCount()).toBe(0);expect(add).toHaveBeenCalledOnce();expect(remove).toHaveBeenCalledWith('abort',add.mock.calls[0][1]);await vi.advanceTimersByTimeAsync(100);expect(r.readPage.mock.calls[0][1]?.aborted).toBe(false);expect(host.signal.aborted).toBe(false);}finally{add.mockRestore();remove.mockRestore();vi.useRealTimers();}
});
it('does not start any page for an already cancelled original export',async()=>{
 vi.useFakeTimers();const host=new AbortController();host.abort();const r=reader([],{signal:host.signal});try{await expect(r.read()).rejects.toMatchObject({name:'AbortError'});expect(r.readPage).not.toHaveBeenCalled();expect(vi.getTimerCount()).toBe(0);}finally{vi.useRealTimers();}
});
it('rejects an impossible single huge order instead of claiming 9e15 saved turns were completely read',async()=>{
 await expect(reader([page([legacy(1,'9007199254740993')],null,{headOrder:'9007199254740993'})]).read()).rejects.toThrow('范围');
});
it('preserves explicit legacy coverage and pending IDs while actual saved orders remain contiguous',async()=>{
 const result=await reader([page([legacy(1)],null,{headOrder:'9007199254740993',coverage:'legacy_partial'})],{pendingRunIds:[id(90),id(90)]}).read();expect(result.manifest.throughSeq).toBe('1');expect(result.manifest.observedHeadOrder).toBe('9007199254740993');expect(result.manifest.coverage).toBe('legacy_partial');expect(result.manifest.pendingOriginalRunIds).toEqual([id(90)]);
});
it('allows an empty frozen topic through zero even if its live header subsequently advances',async()=>{
 const result=await reader([page([],null,{headOrder:'200'})]).read();expect(result.manifest.throughSeq).toBe('0');expect(result.manifest.turnCount).toBe(0);expect(result.manifest.storedRangeComplete).toBe(true);
});
for(const kind of ['cycle','overlap','wrong-scope','newer-turn','empty-page','duplicate-order'] as const)it(`rejects ${kind} instead of producing a partial transcript`,async()=>{
 const first=page([legacy(2),legacy(3)],'one');
 const next=kind==='cycle'?page([legacy(1)],'one'):kind==='overlap'?page([legacy(2)]):kind==='wrong-scope'?page([legacy(1)],null,{branchId:id(99)}):kind==='newer-turn'?page([legacy(4)],null,{headOrder:'4'}):kind==='empty-page'?page([]):page([legacy(1,'1'),legacy(9,'1')]);
 await expect(reader([first,next]).read()).rejects.toThrow();
});
it('stops before another page after the original scope changes',async()=>{
 let active=true;const r=reader([page([legacy(2)],'one')],{assertCurrent:()=>{if(!active)throw new Error('scope changed');}});
 r.readPage.mockImplementationOnce(async()=>{active=false;return page([legacy(2)],'one');});
 await expect(r.read()).rejects.toThrow('scope changed');expect(r.readPage).toHaveBeenCalledTimes(1);
});
it('fails a bounded read without silently restarting an expired cursor',async()=>{
 const r=reader([page([legacy(2)],'expired')]);r.readPage.mockImplementationOnce(async()=>page([legacy(2)],'expired')).mockRejectedValueOnce(new OrafoApiError(409,{code:'NODE_CONVERSATION_CURSOR_EXPIRED',message:'expired'}));
 await expect(r.read()).rejects.toThrow();expect(r.readPage).toHaveBeenCalledTimes(2);
});
it('enforces a deadline and byte budget before exporting',async()=>{
 let clock=0;const r=reader([],{clock:()=>clock});r.readPage.mockImplementationOnce(async()=>{clock=30_001;return page([legacy(1)]);});await expect(r.read()).rejects.toThrow('时限');
 await expect(reader([page([legacy(1,'1','🎬'.repeat(2_100_000))])]).read()).rejects.toThrow('大小');
});
it('exports only visible messages and original status metadata, never raw prompts, hidden tools or credentials',async()=>{
 const turn:NodeConversationTurn={id:id(50),runId:id(50),conversationId:head.id,historyOrder:'1',kind:'run',instruction:'明确提交的原话',instructionSource:'submitted',createdAt:head.createdAt,run:{id:id(50),modality:'text',state:'succeeded',goal:'HIDDEN_SYSTEM_PROMPT',planRevision:0,scope:{projectId:head.projectId,branchId:head.branchId,objectIds:[head.targetObjectId]},createdAt:head.createdAt,updatedAt:head.updatedAt,result:{text:JSON.stringify({reply:'可见回复',hiddenTool:{token:'SECRET_CAPABILITY'}})}}};
 const result=await reader([page([turn])]).read(),out=serializeNodeTranscript(result,'json');
 expect(out.content).toContain('明确提交的原话');expect(out.content).toContain('可见回复');expect(out.content).not.toContain('HIDDEN_SYSTEM_PROMPT');expect(out.content).not.toContain('SECRET_CAPABILITY');expect(result.manifest.excluded).toContain('未发送草稿');
});
it('makes Markdown source literal even when a message contains fences, HTML or remote images',async()=>{
 const body='```\n<script>raw</script>\n`````\n![external](https://example.invalid/x)\r\n末尾';
 const result=await reader([page([legacy(1,'1',body)])]).read(),out=serializeNodeTranscript(result,'markdown');
 expect(out.filename).toBe(`conversation-${head.id}.md`);expect(out.content).toContain('``````text\n'+body+'\n``````');expect(out.content).toContain('旧版作者未知');
});

function clientHarness(){
 let currentScope:CacheScope|null=scope;const writes=vi.fn();
 const request=vi.fn(async(_method:string,path:string,_body?:unknown,_headers?:Record<string,string>,_options?:{signal?:AbortSignal})=>path.includes('?limit=100')?page([legacy(2),legacy(3)],'older'):path.includes('cursor=older')?page([legacy(1)]):page([legacy(2),legacy(3)],'older'));
 const c=new NodeConversationHistoryClient(head.projectId,head.branchId,cacheScopeNamespace(scope),{request:request as never},{getItem:()=>null,setItem:writes},100_000,undefined,()=>currentScope);clients.push(c);c.activate();
 return{c,request,writes,setScope:(next:CacheScope|null)=>{currentScope=next;}};
}
it('downloads only after all GET pages and leaves selection, messages and pointer storage unchanged',async()=>{
 const h=clientHarness();await h.c.open(head.id);h.request.mockImplementation(async(_method,path)=>path.includes('cursor=older')?page([legacy(1)]):page([legacy(2),legacy(3)],'older'));
 const before=h.c.getSnapshot(),count=h.writes.mock.calls.length,consume=vi.fn();await h.c.exportTranscript('json',()=>true,consume);
 expect(consume).toHaveBeenCalledTimes(1);expect(JSON.parse(consume.mock.calls[0][0].content).manifest.turnCount).toBe(3);expect(h.c.getSnapshot()).toBe(before);expect(h.writes).toHaveBeenCalledTimes(count);expect(h.request.mock.calls.every(([method])=>method==='GET')).toBe(true);
});
it('releases a timed-out export lock without automatic retry and never revives a late successful page',async()=>{
 const h=clientHarness();await h.c.open(head.id);vi.useFakeTimers();const consume=vi.fn();let release:((value:NodeConversationDetail)=>void)|undefined,signal:AbortSignal|undefined;
 h.request.mockImplementationOnce(async(_method,_path,_body,_headers,options)=>{signal=options?.signal;return new Promise(resolve=>{release=resolve;});});
 const first=h.c.exportTranscript('json',()=>true,consume,{timeoutMs:10});const rejected=expect(first).rejects.toThrow('时限');
 try{await vi.advanceTimersByTimeAsync(11);await rejected;expect(signal?.aborted).toBe(true);expect(consume).not.toHaveBeenCalled();expect(h.request).toHaveBeenCalledTimes(2);expect(vi.getTimerCount()).toBe(0);
  h.request.mockImplementation(async(_method,path)=>path.includes('cursor=older')?page([legacy(1)]):page([legacy(2),legacy(3)],'older'));await h.c.exportTranscript('json',()=>true,consume,{timeoutMs:10});expect(consume).toHaveBeenCalledOnce();expect(vi.getTimerCount()).toBe(0);
  release?.(page([legacy(2),legacy(3)],'older'));await Promise.resolve();await Promise.resolve();expect(consume).toHaveBeenCalledOnce();expect(h.request).toHaveBeenCalledTimes(4);
 }finally{release?.(page([legacy(1)]));await first.catch(()=>{});vi.useRealTimers();}
});
for(const action of ['close','dispose','session']as const)it(`aborts hanging transport on ${action}, consumes late rejects and cleans all budget timers`,async()=>{
 const h=clientHarness();await h.c.open(head.id);vi.useFakeTimers();const consume=vi.fn(),host=new AbortController();let reject:((e:Error)=>void)|undefined,signal:AbortSignal|undefined;
 h.request.mockImplementationOnce(async(_method,_path,_body,_headers,options)=>{signal=options?.signal;return new Promise((_resolve,r)=>{reject=r;});});
 const task=h.c.exportTranscript('json',()=>true,consume,{signal:host.signal,timeoutMs:50});const rejection=expect(task).rejects.toThrow();
 try{await vi.advanceTimersByTimeAsync(0);if(action==='close')host.abort();else if(action==='dispose')h.c.dispose();else activateSessionScope({...session,csrfToken:'same-actor-new-session'});await rejection;expect(signal?.aborted).toBe(true);expect(consume).not.toHaveBeenCalled();expect(vi.getTimerCount()).toBe(0);reject?.(new Error('ignored late transport error'));await Promise.resolve();await Promise.resolve();expect(consume).not.toHaveBeenCalled();}finally{reject?.(new Error('cleanup'));await task.catch(()=>{});vi.useRealTimers();}
});
it('cannot extend the production 30 second budget through a test override',async()=>{
 vi.useFakeTimers();const r=reader([],{timeoutMs:99_999});r.readPage.mockImplementation(()=>new Promise(()=>{}));const task=r.read();const rejection=expect(task).rejects.toThrow('时限');try{await vi.advanceTimersByTimeAsync(30_001);await rejection;expect(vi.getTimerCount()).toBe(0);}finally{vi.useRealTimers();}
});
for(const change of ['authority','data','access','account','unmounted'] as const)it(`does not download or continue after ${change} changes while awaiting a page`,async()=>{
 const h=clientHarness();await h.c.open(head.id);const consume=vi.fn();let alive=true;
 h.request.mockImplementationOnce(async()=>{if(change==='account')activateSessionScope({...session,user:{...session.user,id:id(99)}});else if(change==='unmounted')alive=false;else h.setScope({...scope,...(change==='authority'?{authorityId:id(90)}:change==='data'?{dataEpoch:'2'}:{accessEpoch:'2'})});return page([legacy(3)],'older');});
 await expect(h.c.exportTranscript('json',()=>alive,consume)).rejects.toThrow();expect(consume).not.toHaveBeenCalled();
});
it('keeps the current transcript on transient reads but clears it when permission is revoked',async()=>{
 const h=clientHarness();await h.c.open(head.id);const before=h.c.getSnapshot(),consume=vi.fn();h.request.mockRejectedValueOnce(new OrafoApiError(503,{code:'UNAVAILABLE',message:'unavailable'}));
 await expect(h.c.exportTranscript('json',()=>true,consume)).rejects.toThrow();expect(h.c.getSnapshot()).toBe(before);
 h.request.mockRejectedValueOnce(new OrafoApiError(403,{code:'FORBIDDEN',message:'revoked'}));await expect(h.c.exportTranscript('json',()=>true,consume)).rejects.toThrow();expect(h.c.getSnapshot().detail).toBeNull();expect(consume).not.toHaveBeenCalled();
});
