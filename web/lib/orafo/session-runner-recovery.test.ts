import {afterEach,expect,it,vi} from 'vitest';
import {DeveloperAgentRunClient,professionalTextLimits} from './developer-agent-runner';
import {api} from './http';
import {activateSessionScope,clearSessionScope,getSessionScope} from './session-scope';
const id=(n:number)=>'cd000000-0000-4000-8000-'+String(n).padStart(12,'0');
const a=id(1),b=id(9),w=id(2),scope={userId:a,workspaceId:w,projectId:id(3),branchId:id(4),targetId:id(5),personaId:'producer'};
const ref={kind:'definition',id:'producer',revision:2,digest:'a'.repeat(64)};
const policy=()=>({projectId:scope.projectId,branchId:scope.branchId,targetObjectId:scope.targetId,taskType:'professional.producer',roleId:'producer',roleRevision:1,available:true,policyDigest:'b'.repeat(64),definitionSource:'creative_team',definitionRef:ref,limits:{...professionalTextLimits},model:'actual-text-model'});
const basis=()=>({project:{id:scope.projectId,branchId:scope.branchId},entities:[{id:scope.targetId,revision:7,title:'test source',type:'script',content:'SOURCE_FROM_A'}]});
const prepared=(request:any)=>({commandId:request.commandId,request,roleId:'producer',inputDigest:'c'.repeat(64),configurationId:'original-text-config',preparationPolicy:policy(),frozen:{objectId:scope.targetId,objectRevision:7,title:'test source',type:'script',content:'SOURCE_FROM_A',properties:{}},resources:[{inputRefId:'professional-source',id:scope.targetId,kind:'entity',revision:7,digest:'d'.repeat(64),data:{content:'SOURCE_FROM_A'}}]});
function deferred<T>(){let resolve!:(v:T)=>void;const promise=new Promise<T>(r=>{resolve=r});return{promise,resolve};}
const json=(v:unknown,status=200)=>new Response(JSON.stringify(v),{status,headers:{'Content-Type':'application/json'}});
const activate=(actor:string)=>{activateSessionScope({role:'owner',user:{id:actor,name:'test',role:'owner'},workspace:{id:w,name:'test',role:'owner'},csrfToken:'test-'+actor});api.setCsrf('test-'+actor);};
afterEach(()=>{vi.restoreAllMocks();vi.unstubAllGlobals();clearSessionScope();api.setCsrf(null);});
it.each(['prepare','admit'] as const)('%s refuses a fresh-A authorize result resumed under B before React catches up',async phase=>{
 activate(a);const current={...scope},values=new Map<string,string>(),storage={getItem:(k:string)=>values.get(k)??null,setItem:(k:string,v:string)=>{values.set(k,v)}};
 const verified=deferred<void>(),authorization=deferred<boolean>();let gate=false;const authorizations:string[]=[];const calls:any[]=[];
 const authorize=vi.fn(()=>{authorizations.push(String(getSessionScope().identity));if(gate){verified.resolve();return authorization.promise;}return Promise.resolve(true);});
 const fetcher=vi.fn(async(url:RequestInfo|URL,init?:RequestInit)=>{const method=init?.method??'GET',headers=new Headers(init?.headers),body=init?.body?JSON.parse(String(init.body)):undefined;calls.push({method,path:String(url),actor:headers.get('X-ORAFO-Actor-ID'),workspace:headers.get('X-ORAFO-Workspace-ID'),body});if(String(url).includes('/prepare-policy?'))return json(policy());if(headers.get('X-ORAFO-Actor-ID')===b)return json({code:'forbidden',message:'synthetic refusal; no real server acceptance asserted'},403);return json(prepared(body));});
 vi.stubGlobal('fetch',fetcher);const client=new DeveloperAgentRunClient(scope,{current:()=>current,authorize,storage});
 let ready:any;if(phase==='admit')ready=await client.prepare(basis() as never,'ORIGINAL_A_GOAL',ref);
 gate=true;const before=calls.filter(c=>c.method==='POST').length;const task=(phase==='prepare'?client.prepare(basis() as never,'ORIGINAL_A_GOAL',ref):client.admit(ready)).catch(e=>e);
 await verified.promise;expect(authorizations.at(-1)).toBe(w+':'+a);
 // Fresh A authorization resolves true, then B becomes current in the same stack,
 // before the awaiting caller resumes. React.current deliberately still holds A.
 authorization.resolve(true);activate(b);const result=await task;
 const newPosts=calls.filter(c=>c.method==='POST').slice(before);
 expect(newPosts).toHaveLength(0);expect(current.userId).toBe(a);expect(result).toMatchObject({code:'auth_scope_changed'});
});

it('keeps a sent late A prepare unresolved and returns to A using only its original GET',async()=>{
 activate(a);const current={...scope},values=new Map<string,string>(),storage={getItem:(k:string)=>values.get(k)??null,setItem:(k:string,v:string)=>{values.set(k,v)}};
 const received=deferred<void>(),response=deferred<Response>(),calls:{method:string;path:string;actor:string|null}[]=[];let originalRequest:any;
 vi.stubGlobal('fetch',vi.fn(async(url:RequestInfo|URL,init?:RequestInit)=>{const method=init?.method??'GET',p=String(url);calls.push({method,path:p,actor:new Headers(init?.headers).get('X-ORAFO-Actor-ID')});if(p.includes('/prepare-policy?'))return json(policy());if(method==='POST'){originalRequest=JSON.parse(String(init?.body));received.resolve();return response.promise;}return json(prepared(originalRequest));}));
 const client=new DeveloperAgentRunClient(scope,{current:()=>current,authorize:async()=>true,storage});
 const task=client.prepare(basis() as never,'ORIGINAL_A_GOAL',ref).catch(e=>e);await received.promise;
 const operation=client.operations()[0];expect(operation).toMatchObject({id:originalRequest.commandId,state:'pending'});
 activate(b);response.resolve(json(prepared(originalRequest)));await task;
 const originalStored=[...values.values()].flatMap(value=>JSON.parse(value).operations??[]).find(value=>value.id===operation.id);
 expect(originalStored).toMatchObject({id:operation.id,state:'pending'});
 activate(a);const recovered=await client.recover(operation);
 expect(recovered.prepared?.commandId).toBe(operation.id);expect(client.operations()[0].state).toBe('accepted');
 expect(calls.filter(c=>c.method==='POST')).toHaveLength(1);expect(calls.at(-1)).toMatchObject({method:'GET',actor:a});expect(calls.at(-1)!.path).toContain('/prepares/'+operation.id+'?');
});
it('keeps a definite fresh-A server403 rejected and sends exactly one A request',async()=>{
 activate(a);const current={...scope},values=new Map<string,string>(),storage={getItem:(k:string)=>values.get(k)??null,setItem:(k:string,v:string)=>{values.set(k,v)}};const posts:any[]=[];
 vi.stubGlobal('fetch',vi.fn(async(url:RequestInfo|URL,init?:RequestInit)=>{if(String(url).includes('/prepare-policy?'))return json(policy());posts.push({actor:new Headers(init?.headers).get('X-ORAFO-Actor-ID'),body:JSON.parse(String(init?.body))});return json({code:'forbidden',message:'definite refusal'},403);}));
 const client=new DeveloperAgentRunClient(scope,{current:()=>current,authorize:async()=>true,storage});
 await expect(client.prepare(basis() as never,'ORIGINAL_A_GOAL',ref)).rejects.toMatchObject({code:'forbidden',status:403});expect(posts).toHaveLength(1);expect(posts[0].actor).toBe(a);expect(client.operations()[0]).toMatchObject({id:posts[0].body.commandId,state:'rejected'});
});
