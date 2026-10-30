import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import { BoundedImageAutomationJournal,boundedImageRunPhase } from './bounded-image-automation';
import { activateSessionScope,clearSessionScope } from './session-scope';
import type { Session } from './types';
import type { CacheScope } from './cache/scope';
import type { ImageBatchRequest } from './runtime-image-batch';
import type { BrowserOperationSlots } from './browser-operation-slots';

const id=(n:number)=>`10000000-0000-4000-8000-${String(n).padStart(12,'0')}`;
const session={role:'owner',csrfToken:'a',user:{id:id(1),role:'owner',name:'A'},workspace:{id:id(2),role:'owner',name:'W'}} as Session;
const scope:CacheScope={schemaVersion:1,authorityId:id(3),workspaceId:id(2),actorId:id(1),dataEpoch:'1',accessEpoch:'1',serverTime:'2026-10-28T00:00:00Z'};
const request=():ImageBatchRequest=>({schemaVersion:1,batchId:id(4),projectId:id(5),branchId:id(6),targetObjectId:id(7),items:[8,9].map(n=>({id:id(n),projectId:id(5),branchId:id(6),targetObjectId:id(7),modality:'image',mode:'delegate',goal:'原文\r\n不变',size:'1024x1024',budget:{maxSteps:1,maxImages:1}})),expectedQuote:{version:'original',credits:50,estimate:false,lines:[{sku:'image.01',model:'image-01',calls:2,perCall:25,credits:50}]}});
function harness(){
 const values=new Map<string,string|null>(),tails=new Map<string,Promise<void>>();let currentScope:CacheScope|null=scope;
 const slots:BrowserOperationSlots={read:vi.fn(async(key,assert=()=>{})=>{assert();return{initialized:values.has(key),raw:values.get(key)??null};}),compareAndSet:vi.fn(async(key,expected,next,assert=()=>{})=>{assert();if(expected.initialized!==values.has(key)||expected.raw!==(values.get(key)??null))return false;values.set(key,next);return true;})};
 const lock=async<T>(key:string,action:()=>Promise<T>)=>{const previous=tails.get(key)??Promise.resolve();let release!:()=>void;const gate=new Promise<void>(resolve=>{release=resolve;});tails.set(key,previous.then(()=>gate));await previous;try{return await action();}finally{release();}};
 const deps={projectId:id(5),branchId:id(6),getScope:()=>currentScope,isCurrent:()=>true,slots,lock};
 return{journal:new BoundedImageAutomationJournal(deps),deps,values,slots,setScope:(next:CacheScope|null)=>{currentScope=next;}};
}
beforeEach(()=>{clearSessionScope();activateSessionScope(session);});afterEach(()=>vi.restoreAllMocks());
it('saves exact full quote and raw manuscript before approval; a reopened plan never claims itself',async()=>{
 const h=harness(),input=request(),saved=await h.journal.prepare(input,'原节点');input.items[0].goal='later edit';
 const reopened=new BoundedImageAutomationJournal(h.deps),read=await reopened.read();expect(read.active?.phase).toBe('review');expect(read.active?.request.items[0].goal).toBe('原文\r\n不变');expect(read.active?.request.expectedQuote.credits).toBe(50);expect(saved.request.batchId).toBe(id(4));
 const claimed=await reopened.claim(saved.id);expect(claimed.request.items.map(item=>item.id)).toEqual([id(8),id(9)]);expect((await h.journal.read()).active?.phase).toBe('submitted');
});
it('two windows approving the same plan yield one durable claim; refresh cannot approve it again',async()=>{
 const h=harness(),plan=await h.journal.prepare(request(),'A'),other=new BoundedImageAutomationJournal(h.deps);
 const results=await Promise.allSettled([h.journal.claim(plan.id),other.claim(plan.id)]);expect(results.filter(result=>result.status==='fulfilled')).toHaveLength(1);
 await expect(new BoundedImageAutomationJournal(h.deps).claim(plan.id)).rejects.toThrow('没有再次发送');
});
it('unknown retains all original IDs, blocks new plan and can only return to tracking through observation',async()=>{
 const h=harness(),plan=await h.journal.prepare(request(),'A');await h.journal.claim(plan.id);await h.journal.observe(plan.id,'paused',[{id:id(8),state:'waiting_external'}],'仅查原编号');
 await expect(h.journal.prepare({...request(),batchId:id(20)},'new')).rejects.toThrow('不能另开');expect((await new BoundedImageAutomationJournal(h.deps).read()).active?.request.batchId).toBe(id(4));
 await h.journal.observe(plan.id,'finished',[{id:id(8),state:'succeeded'},{id:id(9),state:'cancelled'}],'finished');await expect(h.journal.observe(plan.id,'paused',[],'late network')).rejects.toThrow('迟到响应');
});
it('quote tampering and foreign child IDs prevent any plan claim',async()=>{
 const h=harness(),plan=await h.journal.prepare(request(),'A'),[key,raw]=[...h.values.entries()][0],state=JSON.parse(raw!);state.active.request.expectedQuote.lines[0].model='same-price-other';h.values.set(key,JSON.stringify(state));
 await expect(h.journal.claim(plan.id)).rejects.toThrow('无法逐项核对');h.values.set(key,raw);await h.journal.claim(plan.id);await expect(h.journal.observe(plan.id,'finished',[{id:id(99),state:'succeeded'}],'')).rejects.toThrow('范围不匹配');
});
it('unavailable authority and failed CAS never produce an approved plan',async()=>{
 const h=harness();vi.mocked(h.slots.compareAndSet).mockResolvedValue(false);await expect(h.journal.prepare(request(),'A')).rejects.toThrow('没有重复发送');expect(h.values.size).toBe(0);
});
it('account ABA during a delayed authoritative read aborts the original claim',async()=>{
 const h=harness(),plan=await h.journal.prepare(request(),'A'),read=h.slots.read;let release!:()=>void;
 h.slots.read=async(key,assert)=>{const old=await read(key,assert);await new Promise<void>(resolve=>{release=resolve;});return old;};
 const claim=h.journal.claim(plan.id);await vi.waitFor(()=>expect(release).toBeTypeOf('function'));clearSessionScope();activateSessionScope(session);release();await expect(claim).rejects.toThrow('没有继续执行');
 expect(JSON.parse([...h.values.values()][0]!).active.phase).toBe('review');
});
it('unknown reasons, unexpected states and interruptions pause rather than report a finished batch',()=>{
 for(const run of [{state:'waiting_external'},{state:'interrupted'},{state:'failed',reason:'PROVIDER_OUTCOME_UNKNOWN'},{state:'failed',reason:'PROVIDER_RECONCILE_REQUIRED'},{state:'new_server_state'}])expect(boundedImageRunPhase([{state:'succeeded'},run])).toBe('paused');
 expect(boundedImageRunPhase([{state:'queued'},{state:'running'}])).toBe('submitted');expect(boundedImageRunPhase([{state:'failed'},{state:'succeeded'}])).toBe('finished');
});
