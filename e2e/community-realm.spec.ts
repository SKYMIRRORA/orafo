import { expect,test,type Page,type Route } from '@playwright/test';
import { prepare,recordLedger } from './help-test-fixtures';

const authority='df417fb5-0d37-482d-851f-991adbf98511', otherAuthority='ef417fb5-0d37-482d-851f-991adbf98511';
const operation='bf417fb5-0d37-482d-851f-991adbf98511', stamp='2026-10-25T00:00:00Z';
const notice=(page:Page)=>page.evaluate(()=>window.dispatchEvent(new StorageEvent('storage',{key:'orafo:session-change:v1',newValue:JSON.stringify({version:1,source:'community-realm-fixture',nonce:crypto.randomUUID()})})));
const navigate=(page:Page)=>page.evaluate(()=>{location.hash='#community-profile'});
const slot=(actor:string,realm=authority,epoch='1')=>`orafo:community:pending:v2:${realm}:${epoch}:${actor}`;
function envelope(actor:string){return JSON.stringify({version:2,authorityId:authority,dataEpoch:'1',actorId:actor,items:[{key:`profile:${actor}`,id:operation,method:'PUT',path:'/me/profile',body:{clientMutationId:operation,displayName:'原环境私有待核对输入，不能出现在新服务'},phase:'unknown',message:'fixture original unknown'}]})}
async function seed(page:Page,key:string,raw:string){await page.evaluate(({key,raw})=>sessionStorage.setItem(key,raw),{key,raw})}
async function stored(page:Page,key:string){return page.evaluate(key=>sessionStorage.getItem(key),key)}
async function fixture(page:Page){
 const f=await prepare(page,{savedDraft:''}); let session=f.session, name='服务器本人的资料', realm=authority, epoch='1', access='1';
 let bootstrap=async(route:Route)=>route.fulfill({json:{schemaVersion:1,authorityId:realm,dataEpoch:epoch,accessEpoch:access,workspaceId:session.workspace.id,actorId:session.user.id,serverTime:stamp}});
 let readReceipt=async(route:Route)=>route.fulfill({json:{mutationId:operation,objectId:session.user.id,revision:2}});
 const sent:unknown[]=[], receiptScopes:string[]=[];
 await page.route('**/api/v1/cache/bootstrap',route=>{f.ledger.reads.push('/api/v1/cache/bootstrap');return bootstrap(route)});
 await page.route('**/api/v1/community/**',async route=>{
  const req=route.request(),path=new URL(req.url()).pathname;
  if(req.method()!=='GET'){
   if(req.method()==='PUT'&&path==='/api/v1/community/me/profile'){
    f.ledger.writes.push(`PUT ${path}`);const body=req.postDataJSON();sent.push(body);name=body.displayName;
    return route.fulfill({json:{mutationId:body.clientMutationId,objectId:session.user.id,revision:2}});
   }
   f.ledger.unhandled.push(`${req.method()} ${path}`);return route.abort('blockedbyclient');
  }
  f.ledger.reads.push(path);
  if(path==='/api/v1/community/me/capabilities')return route.fulfill({json:{moderator:false}});
  if(path==='/api/v1/community/me/profile')return route.fulfill({json:{id:session.user.id,handle:'realm-user',displayName:name,bio:'当前服务GET返回的公开简介',revision:1}});
  if(path===`/api/v1/community/me/mutations/${operation}`){receiptScopes.push(req.headers()['x-orafo-workspace-id']);return readReceipt(route)}
  f.ledger.unhandled.push(path);return route.abort('blockedbyclient');
 });
 return {...f,sent,receiptScopes,setProof(next:{authorityId?:string;dataEpoch?:string;accessEpoch?:string}){realm=next.authorityId??realm;epoch=next.dataEpoch??epoch;access=next.accessEpoch??access},setBootstrap(read:typeof bootstrap){bootstrap=read},setReceipt(read:typeof readReceipt){readReceipt=read},changeSession(next:typeof session){session=next;f.setSession(next)},name:(value:string)=>{name=value}};
}
function safe(f:Awaited<ReturnType<typeof fixture>>,writes:string[]=[]){expect(f.ledger.writes).toEqual(writes);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);expect(f.ledger.externalNavigation).toEqual([]);expect(f.ledger.popups).toBe(0)}
test.afterEach(recordLedger);

test('signed unknown proof hides the journal and editor until verification, then keeps the first user input',async({page})=>{
 const f=await fixture(page),key=slot(f.session.user.id),raw=envelope(f.session.user.id);await seed(page,key,raw);
 let release!:()=>void,start!:()=>void;const gate=new Promise<void>(resolve=>{release=resolve}),started=new Promise<void>(resolve=>{start=resolve});
 f.setBootstrap(async route=>{start();await gate;return route.fulfill({json:{schemaVersion:1,authorityId:authority,dataEpoch:'1',accessEpoch:'1',workspaceId:f.session.workspace.id,actorId:f.session.user.id,serverTime:stamp}})});
 await navigate(page);await started;await expect(page.getByText('正在核对社区操作的数据服务…',{exact:true})).toBeVisible();
 await expect(page.getByLabel('公开昵称',{exact:true})).toHaveCount(0);expect(f.ledger.reads.filter(path=>path.startsWith('/api/v1/community/me/'))).toEqual([]);
 expect(await stored(page,key)).toBe(raw);release();
 const input=page.getByLabel('公开昵称',{exact:true});await expect(input).toHaveValue('服务器本人的资料');await expect(page.getByRole('region',{name:'待核对操作'})).toBeVisible();
 await input.fill('核对完成后才输入的新文字');await page.waitForLoadState('networkidle');await expect(input).toHaveValue('核对完成后才输入的新文字');expect(await stored(page,key)).toBe(raw);safe(f);
});

for(const patch of [{authorityId:otherAuthority},{dataEpoch:'2'}])test(`new verified realm does not load or query an old same-actor operation: ${JSON.stringify(patch)}`,async({page})=>{
 const f=await fixture(page),key=slot(f.session.user.id),raw=envelope(f.session.user.id);await seed(page,key,raw);f.setProof(patch);
 await page.evaluate(()=>{const get=Storage.prototype.getItem;Object.assign(window,{realmJournalReads:[]});Storage.prototype.getItem=function(key:string){if(this===sessionStorage&&key.startsWith('orafo:community:pending:'))(window as unknown as {realmJournalReads:string[]}).realmJournalReads.push(key);return get.call(this,key)}});
 await navigate(page);const input=page.getByLabel('公开昵称',{exact:true});await expect(input).toHaveValue('服务器本人的资料');
 await expect(page.getByRole('region',{name:'待核对操作'})).toHaveCount(0);await expect(page.getByText('原环境私有待核对输入，不能出现在新服务',{exact:true})).toHaveCount(0);
 expect(await page.evaluate(()=>(window as unknown as {realmJournalReads:string[]}).realmJournalReads)).not.toContain(key);
 expect(f.receiptScopes).toEqual([]);expect(f.sent).toEqual([]);await input.fill('我明确输入新服务自己的资料');await page.getByRole('button',{name:'保存公开资料',exact:true}).click();
 await expect.poll(()=>f.sent.length).toBe(1);expect(f.sent[0]).toMatchObject({displayName:'我明确输入新服务自己的资料'});expect((f.sent[0] as {clientMutationId:string}).clientMutationId).not.toBe(operation);
 expect(await stored(page,key)).toBe(raw);safe(f,['PUT /api/v1/community/me/profile']);
});

test('a 503 bootstrap never reads the original body or becomes anonymous, and explicit retry opens the verified editor',async({page})=>{
 const f=await fixture(page),key=slot(f.session.user.id),raw=envelope(f.session.user.id);await seed(page,key,raw);
 await page.evaluate(()=>{const original=Storage.prototype.getItem;Object.assign(window,{pendingJournalReads:[]});Storage.prototype.getItem=function(key:string){if(this===sessionStorage&&key.startsWith('orafo:community:pending:'))(window as unknown as {pendingJournalReads:string[]}).pendingJournalReads.push(key);return original.call(this,key)}});
 f.setBootstrap(route=>route.fulfill({status:503,json:{code:'unavailable',message:'fixture bootstrap unavailable'}}));
 await navigate(page);await expect(page.getByRole('button',{name:'重新核对社区数据服务',exact:true})).toBeVisible();
 await expect(page.getByRole('button',{name:'登录',exact:true})).toHaveCount(0);await expect(page.getByLabel('公开昵称',{exact:true})).toHaveCount(0);
 expect(await page.evaluate(()=>(window as unknown as {pendingJournalReads:string[]}).pendingJournalReads)).toEqual([]);
 f.setBootstrap(route=>route.fulfill({json:{schemaVersion:1,authorityId:authority,dataEpoch:'1',accessEpoch:'1',workspaceId:f.session.workspace.id,actorId:f.session.user.id,serverTime:stamp}}));
 await page.getByRole('button',{name:'重新核对社区数据服务',exact:true}).click();await expect(page.getByLabel('公开昵称',{exact:true})).toHaveValue('服务器本人的资料');expect(await stored(page,key)).toBe(raw);safe(f);
});

for(const raw of ['[{"body":"unbound legacy original body"}]','corrupt legacy record'])test(`legacy original stays quarantined and blocks a new write without dropping input: ${raw}`,async({page})=>{
 const f=await fixture(page),key=`orafo:community:pending:v1:${f.session.user.id}`;await seed(page,key,raw);await navigate(page);
 const input=page.getByLabel('公开昵称',{exact:true});await expect(input).toHaveValue('服务器本人的资料');await expect(page.getByRole('status',{name:'原操作记录待核对'})).toContainText('旧版');
 await input.fill('人工未发送输入继续保留');await page.getByRole('button',{name:'保存公开资料',exact:true}).click();await expect(input).toHaveValue('人工未发送输入继续保留');await expect(page.getByText('原操作编号尚未安全保存或核对。输入已保留，没有发送新的操作。',{exact:true})).toBeVisible();
 expect(await stored(page,key)).toBe(raw);expect(f.sent).toEqual([]);safe(f);
});

for(const change of ['access','workspace'])test(`same-user ${change} change restores the user-global journal but rejects the old late receipt`,async({page})=>{
 const f=await fixture(page),key=slot(f.session.user.id),raw=envelope(f.session.user.id);await seed(page,key,raw);await navigate(page);await expect(page.getByLabel('公开昵称',{exact:true})).toBeVisible();
 let release!:()=>void,start!:()=>void,finish!:()=>void;const gate=new Promise<void>(resolve=>{release=resolve}),started=new Promise<void>(resolve=>{start=resolve}),completed=new Promise<void>(resolve=>{finish=resolve});
 f.setReceipt(async route=>{start();await gate;try{await route.fulfill({json:{mutationId:operation,objectId:f.session.user.id,revision:2}})}finally{finish()}});
 await page.getByRole('button',{name:'核对原回执',exact:true}).click();await started;
 let currentWorkspace=f.session.workspace.id;f.setProof({accessEpoch:'2'});
 if(change==='workspace'){currentWorkspace='ff417fb5-0d37-482d-851f-991adbf98511';f.changeSession({...f.session,workspace:{...f.session.workspace,id:currentWorkspace,name:'同用户另一个工作室'}})}
 await notice(page);await expect(page.getByRole('button',{name:'核对原回执',exact:true})).toBeEnabled();release();await completed;await page.waitForLoadState('networkidle');
 expect(await stored(page,key)).toBe(raw);await expect(page.getByRole('region',{name:'待核对操作'})).toBeVisible();
 f.setReceipt(route=>route.fulfill({json:{mutationId:operation,objectId:f.session.user.id,revision:2}}));await page.getByRole('button',{name:'核对原回执',exact:true}).click();
 await expect(page.getByRole('region',{name:'待核对操作'})).toHaveCount(0);expect(f.receiptScopes).toEqual([f.session.workspace.id,currentWorkspace]);expect(await stored(page,key)).toBeNull();safe(f);
});

test('anonymous public reading and canceling login keep the public card while exposure attempts send no POST or bootstrap',async({page})=>{
 const f=await prepare(page,{savedDraft:''});let bootstraps=0;
 await page.route('**/api/v1/auth/session',route=>{f.ledger.reads.push('/api/v1/auth/session');return route.fulfill({status:401,json:{code:'unauthorized',message:'fixture anonymous'}})});
 await page.route('**/api/v1/cache/bootstrap',route=>{bootstraps++;f.ledger.unhandled.push('/api/v1/cache/bootstrap');return route.abort('blockedbyclient')});
 await page.route('**/api/v1/community/**',route=>{const req=route.request(),path=new URL(req.url()).pathname;if(req.method()!=='GET'){f.ledger.writes.push(`${req.method()} ${path}`);return route.abort('blockedbyclient')}f.ledger.reads.push(path);if(path==='/api/v1/community/feed')return route.fulfill({json:{items:[{id:operation,revision:1,author:{id:'test-public-author',handle:'public-author',displayName:'公开作者',bio:'',revision:1},title:'匿名可读的公开作品',body:'这里只展示公开正文',tags:[],format:'text',media:[],state:'published',createdAt:stamp,likesCount:0,commentsCount:0,liked:false,bookmarked:false,likeStateRevision:0,bookmarkStateRevision:0,reuseMode:'none',commentPolicy:'open',settingsRevision:1,allowedActions:{},exposureToken:'fixture-public-exposure'}]}});f.ledger.unhandled.push(path);return route.abort('blockedbyclient')});
 await page.goto('/#community');const card=page.locator('.community-post-card');await expect(card).toBeVisible();const original=await card.elementHandle();await page.waitForTimeout(1200);
 await page.getByRole('button',{name:'登录',exact:true}).click();await expect(page.getByRole('dialog',{name:'登录后继续',exact:true})).toBeVisible();await page.getByRole('button',{name:'返回作品',exact:true}).click();await expect(card).toBeVisible();expect(await card.evaluate((node,before)=>node===before,original)).toBe(true);
 expect(bootstraps).toBe(0);expect(f.ledger.reads.filter(path=>path.startsWith('/api/v1/community/me/'))).toEqual([]);expect(f.ledger.writes).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});
