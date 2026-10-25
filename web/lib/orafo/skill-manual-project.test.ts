import { operationSlotFake } from './browser-operation-slots.test-support';
import { BrowserOperationSlotUnavailable } from './browser-operation-slots';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { skills, type Project } from '../studio';
import { createManualSkillProject, manualSkillInput, pendingManualSkillIdea, manualSkillCreationState } from './skill-manual-project';
import { activateSessionScope, clearSessionScope } from './session-scope';
import type { Session } from './types';
import type { CacheScope } from './cache/scope';

const skill = skills.find(value => value.id === 'story-short')!;
const session: Session = { role: 'owner', user: { id: 'fa417fb5-0d37-482d-851f-991adbf98511', name: 'A', role: 'owner' }, workspace: { id: 'be5a394e-780c-4c2a-b8c1-c96ddf2b9459', name: 'A', role: 'owner' }, csrfToken: 'a' };
const verified: CacheScope = { schemaVersion: 1, authorityId: 'df417fb5-0d37-482d-851f-991adbf98511', dataEpoch: '1', accessEpoch: '1', workspaceId: session.workspace.id, actorId: session.user.id, serverTime: '2026-10-25T00:00:00Z' };
const projectId = 'e7e98e16-c5db-49a9-8657-8c9d7cc3a536', branchId = 'aa4ecd40-d6fa-46a1-a848-7649eb730cb9';
const input = manualSkillInput(skill, '原输入🎬');
const project = { id: projectId } as Project;
function harness() {
  let liveScope: CacheScope | null = verified;
  const {values,legacyValues,storage,slots,initialized}=operationSlotFake();
  let operationId = '';
  const create = vi.fn(async (id: string): Promise<Project> => { operationId = id; throw new Error('lost ACK'); });
  const load = vi.fn(async () => project);
  const request = vi.fn(async () => ({ schemaVersion: 1, type: 'project.create', operationId, actorId: session.user.id, workspaceId: session.workspace.id, projectId, project: { id: projectId, branchId }, request: { name: input.title, kind: 'narrative', description: input.prompt } }));
  const deps = { slots, storage, http: { request: request as never }, create, load, isCurrent: () => true, cacheScope: verified as CacheScope | null, getCacheScope: () => liveScope };
  return { values, legacyValues, slots, initialized, storage, create, load, request, deps, setScope(value: CacheScope | null) { liveScope = value; deps.cacheScope = value; } };
}
// Immediate unit fake only; actual cross-context exclusion is proved by the
// independent two-page ordinary App fixture.
beforeEach(() => { clearSessionScope(); activateSessionScope(session); vi.stubGlobal('isSecureContext',true); vi.stubGlobal('navigator',{locks:{request:async(name:string,options:LockOptions,action:(lock:Lock)=>unknown)=>action({name,mode:options.mode??'exclusive'} as Lock)}}); });
afterEach(() => { vi.unstubAllGlobals(); });
it('persists before POST and refresh recovers by original GET, without another create', async () => {
  const h = harness();
  h.create.mockImplementationOnce(async () => { expect(h.values.size).toBe(1); throw new Error('lost'); });
  await expect(createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps)).rejects.toThrow('原创建尚未核对');
  const original = JSON.parse([...h.values.values()][0]);
  h.request.mockImplementationOnce(async () => ({ schemaVersion: 1, type: 'project.create', ...original, projectId, project: { id: projectId, branchId } }));
  await expect(createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps)).resolves.toBe(project);
  expect(h.create).toHaveBeenCalledTimes(1); expect(h.request).toHaveBeenCalledWith('GET', `/project-creation-requests/${original.operationId}`); expect(h.load).toHaveBeenCalledWith(projectId); expect(h.values.size).toBe(0);
});
it.each(['not-found', 'timeout', 'wrong-actor', 'wrong-request', 'wrong-project'])('preserves pending identity on %s without a second POST', async fault => {
  const h = harness();
  await expect(createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps)).rejects.toThrow();
  const before = [...h.values.values()][0], original = JSON.parse(before);
  h.request.mockImplementationOnce(async () => {
    if (fault === 'not-found' || fault === 'timeout') throw new Error(fault);
    return { schemaVersion: 1, type: 'project.create', ...original, actorId: fault === 'wrong-actor' ? 'B' : session.user.id, request: fault === 'wrong-request' ? { ...original.request, description: 'changed' } : original.request, projectId, project: { id: fault === 'wrong-project' ? branchId : projectId, branchId } };
  });
  await expect(createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps)).rejects.toThrow();
  expect(h.create).toHaveBeenCalledTimes(1); expect([...h.values.values()][0]).toBe(before); expect(h.load).not.toHaveBeenCalled();
});
it('rejects a changed Skill, original text or request while the original is pending', async () => {
  const h = harness();
  await expect(createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps)).rejects.toThrow();
  for (const [id, idea, draft] of [[skill.id, 'changed', input], ['another-skill', '原输入🎬', input], [skill.id, '原输入🎬', { ...input, ratio: '9:16' }]] as const) await expect(createManualSkillProject(session, id, idea, draft, h.deps)).rejects.toThrow('另一份');
  expect(h.create).toHaveBeenCalledTimes(1); expect(h.request).not.toHaveBeenCalled();
});
it('failed journal storage sends nothing', async () => {
  const h = harness(); h.slots.compareAndSet=async()=>{throw new BrowserOperationSlotUnavailable();};
  await expect(createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps)).rejects.toThrow('没有发送'); expect(h.create).not.toHaveBeenCalled(); expect(h.request).not.toHaveBeenCalled();
});
it('late success across account or page scope cannot clear the old journal or load another project', async () => {
  const h = harness();
  let finish!: (project: Project) => void;
  h.create.mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
  const pending = createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps);
  await vi.waitFor(()=>expect(finish).toBeTypeOf('function'));
  const before = [...h.values.values()][0];
  activateSessionScope({ ...session, user: { ...session.user, id: 'actor-b' }, csrfToken: 'b' });
  finish(project); await expect(pending).rejects.toThrow('账户或页面');
  expect([...h.values.values()][0]).toBe(before); expect(h.request).not.toHaveBeenCalled(); expect(h.load).not.toHaveBeenCalled();
});
it.each([{ authorityId: 'cf417fb5-0d37-482d-851f-991adbf98511' }, { dataEpoch: '2' }, { accessEpoch: '2' }])('does not expose a pending idea in another verified realm %j', async patch => {
  const h = harness(); vi.stubGlobal('localStorage', h.storage);
  await expect(createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps)).rejects.toThrow();
  const before = [...h.values.values()][0]; h.setScope({ ...verified, ...patch });
  expect((await manualSkillCreationState(session,skill.id,h.deps.cacheScope,h.storage,h.slots)).idea).toBeUndefined();
  await expect(createManualSkillProject(session, skill.id, '当前服务新要求', manualSkillInput(skill, '当前服务新要求'), h.deps)).rejects.toThrow();
  expect(h.create).toHaveBeenCalledTimes('accessEpoch' in patch ? 1 : 2); expect(h.request).not.toHaveBeenCalled(); expect([...h.values.values()][0]).toBe(before);
  expect(h.values.size).toBe('accessEpoch' in patch ? 1 : 2);
  if (!('accessEpoch' in patch)) expect(h.create.mock.calls[1][0]).not.toBe(h.create.mock.calls[0][0]);
});
it('an unverified bootstrap cannot create or read a pending original', async () => {
  const h = harness(); h.setScope(null);
  await expect(createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps)).rejects.toThrow();
  expect(h.create).not.toHaveBeenCalled(); expect(h.values.size).toBe(0);
});
it('unverified scope never reads the existing pending plaintext', async () => {
  const h = harness(); vi.stubGlobal('localStorage', h.storage);
  await expect(createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps)).rejects.toThrow();
  const reads = vi.spyOn(h.storage, 'getItem'); reads.mockClear();
  expect((await manualSkillCreationState(session,skill.id,null,h.storage,h.slots)).idea).toBeUndefined(); expect(reads).not.toHaveBeenCalled();
});
it('legacy unscoped original remains untouched and explicitly blocks creation without restoring text', async () => {
  const h = harness(); vi.stubGlobal('localStorage', h.storage);
  const legacyKey = `orafo:skill-manual-project:v1:${session.workspace.id}:${session.user.id}`, raw = JSON.stringify({ version: 1, idea: 'LEGACY_PRIVATE_CANARY', operationId: projectId });
  h.legacyValues.set(legacyKey, raw);
  expect(await manualSkillCreationState(session,skill.id,verified,h.storage,h.slots)).toMatchObject({ state: 'blocked', message: expect.stringContaining('人工核对') });
  expect((await manualSkillCreationState(session,skill.id,verified,h.storage,h.slots)).idea).toBeUndefined();
  await expect(createManualSkillProject(session, skill.id, '当前要求', input, h.deps)).rejects.toThrow('人工核对');
  expect(h.create).not.toHaveBeenCalled(); expect(h.request).not.toHaveBeenCalled(); expect([...h.legacyValues]).toEqual([[legacyKey, raw]]);
});
it('a late bootstrap namespace change preserves the old pending record and rejects its response', async () => {
  const h = harness(); let finish!: (value: Project) => void;
  h.create.mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
  const waiting = createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps);
  await vi.waitFor(()=>expect(finish).toBeTypeOf('function'));const before = [...h.values.values()][0];
  h.setScope({ ...verified, dataEpoch: '2' }); finish(project);
  await expect(waiting).rejects.toThrow('服务');
  expect([...h.values.values()][0]).toBe(before); expect(h.request).not.toHaveBeenCalled(); expect(h.load).not.toHaveBeenCalled();
});
it('a namespace switch while the original GET waits cannot load or clear its old operation', async () => {
  const h = harness();
  await expect(createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps)).rejects.toThrow();
  const before = [...h.values.values()][0], original = JSON.parse(before);
  let finish!: (value: Awaited<ReturnType<typeof h.request>>) => void;
  h.request.mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
  const waiting = createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps);
  await vi.waitFor(()=>expect(finish).toBeTypeOf('function'));
  h.setScope({ ...verified, dataEpoch: '2' }); finish({ schemaVersion: 1, type: 'project.create', ...original, projectId, project: { id: projectId, branchId } });
  await expect(waiting).rejects.toThrow('服务'); expect([...h.values.values()][0]).toBe(before); expect(h.load).not.toHaveBeenCalled(); expect(h.create).toHaveBeenCalledTimes(1);
});
it.each(['title', 'prompt', 'idea'].flatMap(field => ['\u0000', '\ud800', '\udfff'].map(character => ({ field, character }))))('rejects invalid original $field before journal or POST ($character)', async ({ field, character }) => {
  const h = harness(), invalid = '保留原输入' + character + '尾';
  await expect(createManualSkillProject(session, skill.id, field === 'idea' ? invalid : '原输入🎬', { ...input, ...(field === 'idea' ? {} : { [field]: invalid }) }, h.deps)).rejects.toThrow('字符');
  expect(h.values.size).toBe(0); expect(h.create).not.toHaveBeenCalled(); expect(h.request).not.toHaveBeenCalled();
});
it('rejects an oversized direct caller before persisting an unknown operation', async () => {
  const h = harness(); await expect(createManualSkillProject(session, skill.id, '🎬'.repeat(601), input, h.deps)).rejects.toThrow('600'); expect(h.values.size).toBe(0); expect(h.create).not.toHaveBeenCalled();
});
it('retains normal CRLF and emoji exactly through a confirmed original receipt', async () => {
  const h = harness(), text = '第一行\r\n🎬下一行', prepared = manualSkillInput(skill, text);
  let operationId = '';
  h.create.mockImplementationOnce(async id => { operationId = id; const stored = JSON.parse([...h.values.values()][0]); expect(stored.idea).toBe(text); expect(stored.request.description).toBe(prepared.prompt); return project; });
  h.request.mockImplementationOnce(async () => ({ schemaVersion: 1, type: 'project.create', operationId, actorId: session.user.id, workspaceId: session.workspace.id, projectId, project: { id: projectId, branchId }, request: { name: prepared.title, kind: 'narrative', description: prepared.prompt } }));
  await expect(createManualSkillProject(session, skill.id, text, prepared, h.deps)).resolves.toBe(project); expect(h.values.size).toBe(0);
});

for(const unsafe of ['missing','insecure','request-rejected']) it(`manual Skill ${unsafe} gate permits original GET while no new create can be sent`,async()=>{
  const h=harness();await expect(createManualSkillProject(session,skill.id,'原输入🎬',input,h.deps)).rejects.toThrow();const raw=[...h.values.values()][0],record=JSON.parse(raw);
  if(unsafe==='missing')vi.stubGlobal('navigator',{});if(unsafe==='insecure')vi.stubGlobal('isSecureContext',false);if(unsafe==='request-rejected')vi.stubGlobal('navigator',{locks:{request:()=>Promise.reject(new DOMException('canceled','AbortError'))}});
  const fresh=harness();await expect(createManualSkillProject(session,skill.id,'原输入🎬',input,fresh.deps)).rejects.toThrow('没有发送请求');expect(fresh.create).not.toHaveBeenCalled();expect(fresh.values.size).toBe(0);
  const onRetained=vi.fn();await expect(createManualSkillProject(session,skill.id,'原输入🎬',input,{...h.deps,onRetained})).resolves.toBe(project);
  expect(h.request).toHaveBeenLastCalledWith('GET',`/project-creation-requests/${record.operationId}`);expect(h.create).toHaveBeenCalledTimes(1);expect([...h.values.values()][0]).toBe(raw);expect(onRetained).toHaveBeenCalledOnce();
});
function queuedLock(){let grant!:()=>void;const request=vi.fn((name:string,options:LockOptions,action:(lock:Lock)=>unknown)=>new Promise((resolve,reject)=>{grant=()=>{try{resolve(action({name,mode:options.mode??'exclusive'} as Lock));}catch(cause){reject(cause);}};}));vi.stubGlobal('navigator',{locks:{request}});return{request,grant:()=>grant()};}
for(const changed of ['authority','data','access','page','session-generation']) it(`manual prepare rejects captured binding after queued ${changed} change`,async()=>{
  const h=harness(),gate=queuedLock(),work=createManualSkillProject(session,skill.id,'原输入🎬',input,h.deps);await vi.waitFor(()=>expect(gate.request).toHaveBeenCalledTimes(1));
  if(changed==='authority')h.setScope({...verified,authorityId:projectId});if(changed==='data')h.setScope({...verified,dataEpoch:'2'});if(changed==='access')h.setScope({...verified,accessEpoch:'2'});if(changed==='page')h.deps.isCurrent=()=>false;if(changed==='session-generation')activateSessionScope({...session,csrfToken:'renewed'});
  gate.grant();await expect(work).rejects.toThrow();expect(h.create).not.toHaveBeenCalled();expect(h.request).not.toHaveBeenCalled();expect(h.values.size).toBe(0);
});
it('manual clear queued behind another context cannot remove a later pointer',async()=>{
  const h=harness();await expect(createManualSkillProject(session,skill.id,'原输入🎬',input,h.deps)).rejects.toThrow();
  let calls=0,grant!:()=>void;vi.stubGlobal('navigator',{locks:{request:(name:string,options:LockOptions,action:(lock:Lock)=>unknown)=>{calls++;if(calls===1)return Promise.resolve(action({name,mode:'exclusive'} as Lock));return new Promise((resolve,reject)=>{grant=()=>{try{resolve(action({name,mode:'exclusive'} as Lock));}catch(cause){reject(cause);}};});}}});
  const work=createManualSkillProject(session,skill.id,'原输入🎬',input,h.deps);await vi.waitFor(()=>expect(grant).toBeTypeOf('function'));const key=[...h.values.keys()][0],newRaw=JSON.stringify({...JSON.parse(h.values.get(key)!),operationId:projectId});h.values.set(key,newRaw);grant();
  await expect(work).rejects.toThrow('原创建尚未核对');expect(h.values.get(key)).toBe(newRaw);expect(h.create).toHaveBeenCalledTimes(1);
});
it('manual Skill releases its short lock before create, receipt GET and project load',async()=>{
  let held=0;vi.stubGlobal('navigator',{locks:{request:async(name:string,options:LockOptions,action:(lock:Lock)=>unknown)=>{held++;try{return await action({name,mode:'exclusive'} as Lock);}finally{held--;}}}});
  const h=harness();let operation='';h.create.mockImplementationOnce(async id=>{expect(held).toBe(0);operation=id;throw new Error('lost');});await expect(createManualSkillProject(session,skill.id,'原输入🎬',input,h.deps)).rejects.toThrow();
  h.request.mockImplementationOnce(async()=>{expect(held).toBe(0);return{schemaVersion:1,type:'project.create',operationId:operation,actorId:session.user.id,workspaceId:session.workspace.id,projectId,project:{id:projectId,branchId},request:{name:input.title,kind:'narrative',description:input.prompt}};});h.load.mockImplementationOnce(async()=>{expect(held).toBe(0);return project;});
  await createManualSkillProject(session,skill.id,'原输入🎬',input,h.deps);expect(held).toBe(0);expect(h.values.size).toBe(0);
});

it('verified v2 legacy imports once, keeps original bytes, and an initialized tombstone ignores stale LS',async()=>{
  const h=harness();await expect(createManualSkillProject(session,skill.id,'原输入🎬',input,h.deps)).rejects.toThrow();
  const [slot,raw]=[...h.values][0];h.values.delete(slot);h.initialized.clear();h.legacyValues.set(slot,raw);
  await createManualSkillProject(session,skill.id,'原输入🎬',input,h.deps);expect(h.legacyValues.get(slot)).toBe(raw);
  expect(await manualSkillCreationState(session,skill.id,verified,h.storage,h.slots)).toMatchObject({state:'ready'});
  const newInput=manualSkillInput(skill,'新一份明确要求');await expect(createManualSkillProject(session,skill.id,'新一份明确要求',newInput,h.deps)).rejects.toThrow();
  expect(h.create).toHaveBeenCalledTimes(2);expect(h.legacyValues.get(slot)).toBe(raw);expect(JSON.parse(h.values.get(slot)!).idea).toBe('新一份明确要求');
});
it('IDB unavailable rejects a fresh create, but original projection allows GET and retains pointer',async()=>{
  const h=harness();await expect(createManualSkillProject(session,skill.id,'原输入🎬',input,h.deps)).rejects.toThrow();const raw=[...h.values.values()][0];
  h.slots.read=async()=>{throw new BrowserOperationSlotUnavailable();};const retained=vi.fn();
  await createManualSkillProject(session,skill.id,'原输入🎬',input,{...h.deps,onRetained:retained});expect(h.create).toHaveBeenCalledTimes(1);expect(h.request).toHaveBeenCalledTimes(1);expect(retained).toHaveBeenCalledOnce();expect([...h.values.values()][0]).toBe(raw);
  const fresh=harness();fresh.slots.read=async()=>{throw new BrowserOperationSlotUnavailable();};await expect(createManualSkillProject(session,skill.id,'原输入🎬',input,fresh.deps)).rejects.toThrow('没有发送');expect(fresh.create).not.toHaveBeenCalled();
});
it('projection quota cannot replace a committed IDB journal and does not authorize a second create',async()=>{
  const h=harness();h.storage.setItem=()=>{throw new Error('projection quota');};await expect(createManualSkillProject(session,skill.id,'原输入🎬',input,h.deps)).rejects.toThrow();
  await createManualSkillProject(session,skill.id,'原输入🎬',input,h.deps);expect(h.create).toHaveBeenCalledTimes(1);expect(h.values.size).toBe(0);
});
it('mismatched legacy permissions cannot be imported or restored into the new access epoch',async()=>{
  const h=harness();await expect(createManualSkillProject(session,skill.id,'原输入🎬',input,h.deps)).rejects.toThrow();const [slot,raw]=[...h.values][0];h.values.clear();h.initialized.clear();h.legacyValues.set(slot,raw);h.setScope({...verified,accessEpoch:'2'});
  await expect(createManualSkillProject(session,skill.id,'原输入🎬',input,h.deps)).rejects.toThrow('权限代次');expect(h.values.size).toBe(0);expect(h.legacyValues.get(slot)).toBe(raw);expect(h.create).toHaveBeenCalledTimes(1);
});
it('an observed empty-string legacy record is malformed, never an empty slot',async()=>{
  const h=harness(),slot=`orafo:skill-manual-project:v2:${verified.authorityId}:${verified.dataEpoch}:${verified.workspaceId}:${verified.actorId}`;
  h.legacyValues.set(slot,'');await expect(createManualSkillProject(session,skill.id,'原输入🎬',input,h.deps)).rejects.toThrow('无法核验');expect(h.create).not.toHaveBeenCalled();expect(h.legacyValues.get(slot)).toBe('');expect(h.values.size).toBe(0);
});
it('unavailable IDB retains contradictory legacy and projection and performs neither GET nor POST',async()=>{
  const h=harness();await expect(createManualSkillProject(session,skill.id,'原输入🎬',input,h.deps)).rejects.toThrow();const [slot,raw]=[...h.values][0];h.legacyValues.set(slot,JSON.stringify({...JSON.parse(raw),operationId:projectId}));const before=[...h.legacyValues];h.slots.read=async()=>{throw new BrowserOperationSlotUnavailable();};
  await expect(createManualSkillProject(session,skill.id,'原输入🎬',input,h.deps)).rejects.toThrow('不一致');expect(h.request).not.toHaveBeenCalled();expect(h.create).toHaveBeenCalledTimes(1);expect([...h.legacyValues]).toEqual(before);
});
it('a browser storage getter rejection becomes a blocked state, and unverified scope never accesses it',async()=>{
  const descriptor=Object.getOwnPropertyDescriptor(globalThis,'localStorage'),get=vi.fn(()=>{throw new DOMException('fixture storage denied','SecurityError');});Object.defineProperty(globalThis,'localStorage',{configurable:true,get});
  try{expect(await manualSkillCreationState(session,skill.id,null)).toMatchObject({state:'blocked'});expect(get).not.toHaveBeenCalled();expect(await manualSkillCreationState(session,skill.id,verified)).toMatchObject({state:'blocked',message:'fixture storage denied'});}finally{if(descriptor)Object.defineProperty(globalThis,'localStorage',descriptor);else Reflect.deleteProperty(globalThis,'localStorage');}
});
