import { afterEach, describe, expect, it, vi } from 'vitest';
import { CommunityMutationQueue, createCommunityClient, type CommunityClient } from './client';
import { activateSessionScope, clearSessionScope } from '../session-scope';
import { OrafoApiError, type Http } from '../http';
import type { CacheScope } from '../cache/scope';
import type { Session } from '../types';

const storage = () => { const values = new Map<string,string>(); return {values,getItem:(key:string)=>values.get(key)??null,setItem:(key:string,value:string)=>{values.set(key,value)},removeItem:(key:string)=>{values.delete(key)}}; };
const initial = {schemaVersion:1,authorityId:'authority-A',dataEpoch:'1',workspaceId:'workspace-A',actorId:'actor-A',accessEpoch:'1',serverTime:'2026-10-25T00:00:00Z'};
const key=(scope:typeof initial)=>`orafo:community:pending:v2:${scope.authorityId}:${scope.dataEpoch}:${scope.actorId}`;
afterEach(clearSessionScope);
describe('verified community operation realms',()=>{
 it.each(['authorityId','dataEpoch'] as const)('never loads the same actor original body in a different %s',async field=>{
  let scope={...initial}; const journal=storage();
  const request=vi.fn().mockRejectedValue(new Error('ACK unknown'));
  const client={request,receipt:vi.fn(),journalScope:()=>scope} as unknown as CommunityClient;
  const original=new CommunityMutationQueue(client,'actor-A',journal);
  await original.run('profile','PUT','/me/profile',{displayName:'only original realm body'}).catch(()=>undefined);
  const originalId=original.snapshot()[0].id, bytes=[...journal.values];
  scope={...scope,[field]:field==='authorityId'?'authority-B':'2'};
  const next=new CommunityMutationQueue(client,'actor-A',journal);
  expect(next.snapshot()).toEqual([]);
  expect([...journal.values]).toEqual(bytes);
  expect(request).toHaveBeenCalledTimes(1);
  scope={...initial};
  expect(new CommunityMutationQueue(client,'actor-A',journal).snapshot()[0].id).toBe(originalId);
 });
 it('keeps a user-global original operation across workspaces and checks its original receipt without another write',async()=>{
  let scope={...initial}; const journal=storage(), request=vi.fn().mockRejectedValue(new Error('ACK unknown')), receipt=vi.fn();
  const client={request,receipt,journalScope:()=>scope} as unknown as CommunityClient;
  const a=new CommunityMutationQueue(client,'actor-A',journal); await a.run('profile','PUT','/me/profile',{displayName:'global profile'}).catch(()=>undefined);
  const old=a.snapshot()[0]; scope={...scope,workspaceId:'workspace-B',accessEpoch:'8'};
  const b=new CommunityMutationQueue(client,'actor-A',journal);
  expect(b.snapshot()[0]).toMatchObject({id:old.id,body:old.body,phase:'unknown'});
  receipt.mockResolvedValue({mutationId:old.id,objectId:'actor-A',revision:2});
  await b.check(old.id); expect(b.snapshot()).toEqual([]); expect(request).toHaveBeenCalledTimes(1); expect(receipt).toHaveBeenCalledWith(old.id);
 });
 it.each(['[{"body":"legacy private source"}]','not JSON'])('quarantines an unbound legacy journal without loading its body or replacing it: %s',async raw=>{
  const journal=storage(); journal.values.set('orafo:community:pending:v1:actor-A',raw);
  const request=vi.fn(), client={request,receipt:vi.fn(),journalScope:()=>initial} as unknown as CommunityClient;
  const queue=new CommunityMutationQueue(client,'actor-A',journal);
  expect(queue.snapshot()).toEqual([]); expect(queue.notice).toContain('旧版');
  await expect(queue.run('profile','PUT','/me/profile',{displayName:'new explicit input'})).rejects.toMatchObject({code:'community_operation_not_stored'});
  expect(request).not.toHaveBeenCalled(); expect([...journal.values]).toEqual([['orafo:community:pending:v1:actor-A',raw]]);
 });
 it('allows an explicit independent new-realm operation while leaving the old realm bytes untouched',async()=>{
  let scope={...initial}; const journal=storage(), request=vi.fn().mockRejectedValue(new Error('ACK unknown'));
  const client={request,receipt:vi.fn(),journalScope:()=>scope} as unknown as CommunityClient;
  const a=new CommunityMutationQueue(client,'actor-A',journal); await a.run('profile','PUT','/me/profile',{displayName:'original'}).catch(()=>undefined);
  const bytes=journal.getItem(key(initial)), old=a.snapshot()[0]; scope={...initial,authorityId:'authority-B'};
  await expect(a.check(old.id)).rejects.toMatchObject({code:'community_realm_unverified'});
  const b=new CommunityMutationQueue(client,'actor-A',journal); await b.run('profile','PUT','/me/profile',{displayName:'explicit new environment input'}).catch(()=>undefined);
  expect(b.snapshot()[0].id).not.toBe(old.id); expect(journal.getItem(key(initial))).toBe(bytes); expect(request).toHaveBeenCalledTimes(2);
 });
 it.each([{version:1},{actorId:'another-actor'},{authorityId:'another-authority'},{dataEpoch:'2'}])('preserves a mismatched v2 envelope and refuses to send: %j',async patch=>{
  const journal=storage(), raw=JSON.stringify({version:2,...initial,items:[],...patch}); journal.setItem(key(initial),raw);
  const request=vi.fn(), client={request,journalScope:()=>initial} as unknown as CommunityClient;
  const queue=new CommunityMutationQueue(client,'actor-A',journal); expect(queue.snapshot()).toEqual([]);
  await expect(queue.run('profile','PUT','/me/profile',{})).rejects.toMatchObject({code:'community_operation_not_stored'});
  expect(journal.getItem(key(initial))).toBe(raw); expect(request).not.toHaveBeenCalled();
 });
 it('does not overwrite corruption or another live queue journal introduced after the first read',async()=>{
  const journal=storage(), request=vi.fn(), client={request,journalScope:()=>initial} as unknown as CommunityClient;
  const queue=new CommunityMutationQueue(client,'actor-A',journal); journal.setItem(key(initial),'corrupt original slot');
  await expect(queue.run('profile','PUT','/me/profile',{})).rejects.toMatchObject({code:'community_operation_not_stored'});
  expect(journal.getItem(key(initial))).toBe('corrupt original slot'); expect(request).not.toHaveBeenCalled();
 });
 it('does not let a second already-live queue overwrite the first unresolved original operation',async()=>{
  const journal=storage(),request=vi.fn().mockRejectedValue(new Error('ACK unknown')),client={request,journalScope:()=>initial} as unknown as CommunityClient;
  const a=new CommunityMutationQueue(client,'actor-A',journal),b=new CommunityMutationQueue(client,'actor-A',journal);
  await a.run('profile','PUT','/me/profile',{displayName:'A original'}).catch(()=>undefined);const raw=journal.getItem(key(initial));
  await expect(b.run('another','POST','/posts',{title:'second queue'})).rejects.toMatchObject({code:'community_operation_not_stored'});
  expect(journal.getItem(key(initial))).toBe(raw);expect(request).toHaveBeenCalledTimes(1);expect(b.snapshot()).toEqual([]);
 });
 it('rechecks the durable original immediately before dispatch if it vanished after initial admission',async()=>{
  let raw:string|null=null,writes=0;const journal={getItem:(name:string)=>name===key(initial)?raw:null,setItem:(_name:string,value:string)=>{raw=++writes===2?null:value},removeItem:()=>{raw=null}};
  const request=vi.fn(),client={request,journalScope:()=>initial} as unknown as CommunityClient,queue=new CommunityMutationQueue(client,'actor-A',journal);
  await expect(queue.run('profile','PUT','/me/profile',{})).rejects.toMatchObject({code:'community_operation_not_stored'});
  expect(request).not.toHaveBeenCalled();expect(queue.snapshot()[0].phase).toBe('unknown');
 });
 it('does not even read journal storage or send a signed write before realm verification',async()=>{
  const session={user:{id:'aa000000-0000-4000-8000-000000000001'},workspace:{id:'aa000000-0000-4000-8000-000000000002'},csrfToken:'realm-only-fixture'} as Session; activateSessionScope(session);
  const request=vi.fn(), transport={request,setCsrf:vi.fn()} as unknown as Http;
  const client=createCommunityClient(session,transport,{scope:null,current:()=>null}), getItem=vi.fn();
  const queue=new CommunityMutationQueue(client,session.user.id,{getItem,setItem:vi.fn(),removeItem:vi.fn()});
  await expect(queue.run('profile','PUT','/me/profile',{})).rejects.toMatchObject({code:'community_realm_unverified'});
  expect(getItem).not.toHaveBeenCalled(); expect(request).not.toHaveBeenCalled(); expect(queue.snapshot()).toEqual([]);
 });
 it.each(['authorityId','dataEpoch','accessEpoch'] as const)('fences a retained HTTP client before dispatch and after an old result when %s changes without React disposal',async field=>{
  const session={user:{id:'aa000000-0000-4000-8000-000000000001'},workspace:{id:'aa000000-0000-4000-8000-000000000002'},csrfToken:'realm-only-fixture'} as Session; activateSessionScope(session);
  const bound:CacheScope={schemaVersion:1,authorityId:'aa000000-0000-4000-8000-000000000003',dataEpoch:'1',workspaceId:session.workspace.id,actorId:session.user.id,accessEpoch:'1',serverTime:initial.serverTime}; let live=bound;
  let finish!:(value:unknown)=>void; const request=vi.fn(()=>new Promise(resolve=>{finish=resolve}));
  const client=createCommunityClient(session,{request,setCsrf:vi.fn()} as unknown as Http,{scope:bound,current:()=>live});
  const pending=client.request('PUT','/me/profile',{displayName:'original'});
  live={...bound,[field]:field==='authorityId'?'aa000000-0000-4000-8000-000000000004':'2'};
  finish({mutationId:'original',body:'late response'}); await expect(pending).rejects.toMatchObject({code:'community_realm_unverified'});
  await expect(client.request('PUT','/me/profile',{displayName:'must not send'})).rejects.toMatchObject({code:'community_realm_unverified'});
  await expect(client.receipt('original')).rejects.toMatchObject({code:'community_realm_unverified'}); expect(request).toHaveBeenCalledTimes(1);
 });
 it('retains the exact original durable ID and body after an HTTP acknowledgement crosses a live access-proof change',async()=>{
  const session={user:{id:'aa000000-0000-4000-8000-000000000001'},workspace:{id:'aa000000-0000-4000-8000-000000000002'},csrfToken:'realm-only-fixture'} as Session;activateSessionScope(session);
  const bound:CacheScope={schemaVersion:1,authorityId:'aa000000-0000-4000-8000-000000000003',dataEpoch:'1',workspaceId:session.workspace.id,actorId:session.user.id,accessEpoch:'1',serverTime:initial.serverTime};let live=bound;
  let finish!:(value:unknown)=>void;const request=vi.fn(()=>new Promise(resolve=>{finish=resolve})),transport={request,setCsrf:vi.fn()} as unknown as Http,journal=storage();
  const client=createCommunityClient(session,transport,{scope:bound,current:()=>live}),queue=new CommunityMutationQueue(client,session.user.id,journal);
  const pending=queue.run('profile','PUT','/me/profile',{displayName:'original user intent'}),original=queue.snapshot()[0],before=[...journal.values];
  live={...bound,accessEpoch:'2'};finish({mutationId:original.id,objectId:session.user.id,revision:2});await expect(pending).rejects.toMatchObject({code:'community_realm_unverified'});
  expect(queue.snapshot()[0]).toMatchObject({id:original.id,body:original.body,phase:'unknown'});expect([...journal.values]).toEqual(before);
  const restored=new CommunityMutationQueue(createCommunityClient(session,transport,{scope:live,current:()=>live}),session.user.id,journal);
  expect(restored.snapshot()[0]).toMatchObject({id:original.id,body:original.body,phase:'unknown'});expect(request).toHaveBeenCalledTimes(1);
 });
 it('returns an original missing receipt to unknown when the real client proof changes before an explicit retry',async()=>{
  const session={user:{id:'aa000000-0000-4000-8000-000000000001'},workspace:{id:'aa000000-0000-4000-8000-000000000002'},csrfToken:'realm-only-fixture'} as Session;activateSessionScope(session);
  const bound:CacheScope={schemaVersion:1,authorityId:'aa000000-0000-4000-8000-000000000003',dataEpoch:'1',workspaceId:session.workspace.id,actorId:session.user.id,accessEpoch:'1',serverTime:initial.serverTime};let live=bound;
  const request=vi.fn().mockRejectedValueOnce(new Error('ACK unknown')).mockRejectedValueOnce(new OrafoApiError(404,{code:'not_found',message:'original receipt not yet visible'})),transport={request,setCsrf:vi.fn()} as unknown as Http,journal=storage();
  const queue=new CommunityMutationQueue(createCommunityClient(session,transport,{scope:bound,current:()=>live}),session.user.id,journal);
  await queue.run('profile','PUT','/me/profile',{displayName:'original user intent'}).catch(()=>undefined);const original=queue.snapshot()[0];
  await queue.check(original.id);expect(queue.snapshot()[0].phase).toBe('missing');live={...bound,accessEpoch:'2'};
  await expect(queue.retry(original.id)).rejects.toMatchObject({code:'community_realm_unverified'});
  expect(queue.snapshot()[0]).toMatchObject({id:original.id,body:original.body,phase:'unknown'});expect(request).toHaveBeenCalledTimes(2);
 });
});
