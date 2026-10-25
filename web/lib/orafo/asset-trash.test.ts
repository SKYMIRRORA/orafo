import {beforeEach,describe,expect,it} from 'vitest';
import {changeAssetTrash,listAssetTrash,pendingAssetTrash,recoverAssetTrash,retryAssetTrash,type AssetTrashIdentity} from './asset-trash';
import { OrafoApiError } from './http';

const identity:AssetTrashIdentity={workspaceId:'work',userId:'user'};
beforeEach(()=>{
 const values=new Map<string,string>();
 Object.defineProperty(globalThis,'sessionStorage',{configurable:true,value:{get length(){return values.size},key:(index:number)=>Array.from(values.keys())[index]??null,getItem:(key:string)=>values.get(key)??null,setItem:(key:string,value:string)=>values.set(key,value),removeItem:(key:string)=>values.delete(key)}});
 Object.defineProperty(globalThis,'window',{configurable:true,value:{dispatchEvent:()=>true}});
});
describe('recoverable original classification',()=>{
 it('recovers only the original receipt after a lost write response',async()=>{
  const calls:string[]=[];let requestId='';
  const result=await changeAssetTrash(identity,'original','trash',{request:async(method,path,body)=>{
   calls.push(method+' '+path);if(method==='POST'){requestId=(body as {requestId:string}).requestId;throw new Error('lost')}
   if(path.includes('/requests/'))return{assetId:'original',trashed:true,revision:1,requestId} as never;
   return{assetId:'original',trashed:false,revision:0,updatedAt:null} as never;
  }});
  expect(result.trashed).toBe(true);expect(calls.filter(value=>value.startsWith('POST'))).toHaveLength(1);expect(pendingAssetTrash(identity,'original')).toBeNull();
 });
 it('retains pending identity when result is unknown and refresh never POSTs again',async()=>{
  let posts=0;
  const transport={request:async(method:string,path:string)=>{if(method==='POST')posts++;if(path.endsWith('/trash')&&method==='GET')return{assetId:'original',trashed:false,revision:0,updatedAt:null} as never;throw new Error('offline')}};
  await expect(changeAssetTrash(identity,'original','trash',transport)).rejects.toThrow();
  const operation=pendingAssetTrash(identity,'original');expect(operation).not.toBeNull();
  await expect(changeAssetTrash(identity,'original','trash',transport)).rejects.toThrow();expect(posts).toBe(1);
  await expect(recoverAssetTrash(operation!,transport)).rejects.toThrow();expect(posts).toBe(1);
 });
 it('does not accept an unrelated request or revision as recovered success',async()=>{
  await expect(changeAssetTrash(identity,'original','trash',{request:async(method,path)=>{
   if(method==='GET'&&!path.includes('/requests/'))return{assetId:'original',trashed:false,revision:0,updatedAt:null} as never;
   if(method==='POST')throw new Error('lost');return{assetId:'original',trashed:true,revision:2,requestId:'other'} as never;
  }})).rejects.toThrow();expect(pendingAssetTrash(identity,'original')).not.toBeNull();
 });
 it('rejects cross-workspace lists',async()=>{await expect(listAssetTrash(identity,'',{request:async()=>({workspaceId:'other',items:[],retainsOriginals:true,releasesQuota:false}) as never})).rejects.toThrow('范围')});
 it('explicit retry preserves the original request identity and version',async()=>{
  const operation={...identity,assetId:'original',requestId:'same-request',expectedRevision:7,action:'restore' as const};let payload:unknown;
  const result=await retryAssetTrash(operation,{request:async(method,_path,body)=>{expect(method).toBe('POST');payload=body;return{assetId:'original',requestId:'same-request',trashed:false,revision:8} as never}});
  expect(payload).toEqual({requestId:'same-request',expectedRevision:7,action:'restore'});expect(result.revision).toBe(8);
 });
 it('keeps an old unknown request after retry401 and receipt401 rather than minting a replacement',async()=>{
  const operation={...identity,assetId:'original',requestId:'old-unknown',expectedRevision:7,action:'restore' as const};
  sessionStorage.setItem('orafo:asset-trash:work:user:original',JSON.stringify(operation));
  const calls:string[]=[];const transport={request:async(method:string)=>{calls.push(method);throw new OrafoApiError(401,{code:'unauthenticated',message:'expired'})}};
  await expect(retryAssetTrash(operation,transport)).rejects.toThrow('expired');expect(pendingAssetTrash(identity,'original')).toEqual(operation);
  await expect(changeAssetTrash(identity,'original','restore',transport)).rejects.toThrow();expect(calls).toEqual(['POST','GET','GET']);
 });
 it.each([408,429])('retains a fresh unknown request on HTTP%s even when the original receipt is not yet visible',async status=>{
  let posts=0;const transport={request:async(method:string,path:string)=>{if(method==='POST'){posts++;throw new OrafoApiError(status,{code:'transient',message:'wait'})}if(path.includes('/requests/'))throw new OrafoApiError(404,{code:'not_found',message:'pending'});return{assetId:'original',trashed:false,revision:0,updatedAt:null} as never}};
  await expect(changeAssetTrash(identity,'original','trash',transport)).rejects.toThrow('wait');expect(pendingAssetTrash(identity,'original')).not.toBeNull();
  await expect(changeAssetTrash(identity,'original','trash',transport)).rejects.toThrow();expect(posts).toBe(1);
 });
 it('releases only a fresh definite rejection with an original GET404',async()=>{
  await expect(changeAssetTrash(identity,'original','trash',{request:async(method,path)=>{if(method==='POST')throw new OrafoApiError(403,{code:'forbidden',message:'rejected'});if(path.includes('/requests/'))throw new OrafoApiError(404,{code:'not_found',message:'absent'});return{assetId:'original',trashed:false,revision:0,updatedAt:null} as never}})).rejects.toThrow('rejected');
  expect(pendingAssetTrash(identity,'original')).toBeNull();
 });
 it('does not clear a fresh rejected request when receipt authentication also failed',async()=>{
  await expect(changeAssetTrash(identity,'original','trash',{request:async(method,path)=>{if(method==='POST'||path.includes('/requests/'))throw new OrafoApiError(401,{code:'unauthenticated',message:'expired'});return{assetId:'original',trashed:false,revision:0,updatedAt:null} as never}})).rejects.toThrow('expired');
  expect(pendingAssetTrash(identity,'original')).not.toBeNull();
 });
 it('fails closed on corrupt or cross-scope recovery records without overwriting them or reading a new state',async()=>{
  for(const raw of ['{bad', 'null', JSON.stringify({...identity,userId:'other',assetId:'original',requestId:'unknown',expectedRevision:0,action:'trash'})]){
   sessionStorage.setItem('orafo:asset-trash:work:user:original',raw);let calls=0;
   await expect(changeAssetTrash(identity,'original','trash',{request:async()=>{calls++;throw new Error('must not read/write')}})).rejects.toThrow('恢复记录');
   expect(calls).toBe(0);expect(sessionStorage.getItem('orafo:asset-trash:work:user:original')).toBe(raw);
   expect(pendingAssetTrash(identity,'original')).toBeNull();
  }
 });
 it('preserves confirmed server success when local recovery-record removal fails',async()=>{
  sessionStorage.removeItem=()=>{throw new Error('storage denied')};const calls:string[]=[];
  const result=await changeAssetTrash(identity,'original','trash',{request:async(method,path,body)=>{calls.push(method);if(method==='POST')return{assetId:'original',trashed:true,revision:1,requestId:(body as {requestId:string}).requestId} as never;expect(path).not.toContain('/requests/');return{assetId:'original',trashed:false,revision:0,updatedAt:null} as never}});
  expect(result.trashed).toBe(true);expect(calls).toEqual(['GET','POST']);expect(pendingAssetTrash(identity,'original')).not.toBeNull();
 });
 it('an older confirmed reply never removes a different newer pending request',async()=>{
  const older={...identity,assetId:'original',requestId:'old-request',expectedRevision:1,action:'trash' as const};const newer={...older,requestId:'new-request',expectedRevision:2,action:'restore' as const};
  await recoverAssetTrash(older,{request:async()=>{sessionStorage.setItem('orafo:asset-trash:work:user:original',JSON.stringify(newer));return{assetId:'original',requestId:'old-request',trashed:true,revision:2} as never}});
  expect(pendingAssetTrash(identity,'original')).toEqual(newer);
 });
});
