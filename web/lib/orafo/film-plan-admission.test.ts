import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createProject, type Project } from '@/lib/studio';
import { ids } from './fixtures';
import { OrafoApiError } from './http';
import { compactFilmRepairDiagnostics, FILM_GOAL_MAX_BYTES, filmGoalBytes } from './film-plan-admission';
import { fillFilmPlan, recoverFilmPlan, repairInvalidFilmPlan } from './film-run';
import { filmPlanJobs, isActiveFilmPlanJob, prepareFilmPlanJob, updateFilmPlanJob, type FilmPlanJob } from './film-plan-journal';
import type { RunRow } from './runtime';

const session={user:{id:ids.char1,name:'fixture',role:'owner'},workspace:{id:ids.char2,name:'fixture',role:'owner'}};
const capabilities=[{id:'text.generate',available:true}];
let project:Project,storage:Map<string,string>;
const context=()=>({session,projectId:project.id,branchId:ids.branch});
const storageKey=()=>`orafo:film-plan-jobs:v1:${ids.char2}:${ids.char1}:${project.id}:${ids.branch}`;
const badText='{"status":"input_missing"}';
function original(job:FilmPlanJob,text=badText):RunRow{return {id:job.runId,state:'succeeded',modality:'text',goal:job.goal,planRevision:1,scope:{projectId:project.id,branchId:ids.branch,workspaceId:ids.char2,actorId:ids.char1} as RunRow['scope'],result:{text,providerRequestId:'fixture-provider'},createdAt:'2026-10-20T00:00:00Z',updatedAt:'2026-10-20T00:00:00Z'};}
const notFound=()=>new OrafoApiError(404,{code:'not_found',message:'fixture missing'});
beforeEach(()=>{storage=new Map();vi.stubGlobal('localStorage',{getItem:(key:string)=>storage.get(key)??null,setItem:(key:string,value:string)=>storage.set(key,value)});project={...createProject({title:'fixture',prompt:'原创30秒短剧',kind:'agent',style:'二维平涂',ratio:'16:9',duration:30}),id:ids.project};});
afterEach(()=>vi.unstubAllGlobals());

async function legacyRejectedRepair(goal='界'.repeat(11000)){
 const first=await fillFilmPlan({project,branchId:ids.branch,journal:{session},capabilities,createRun:async({id,goal})=>original({runId:id,goal} as FilmPlanJob)});
 const parent=structuredClone(first.job!);const child:FilmPlanJob={...parent,runId:crypto.randomUUID(),goal,state:'unknown',invalidReview:parent.invalidResult,replacesRunId:parent.runId};delete child.invalidResult;parent.replacedByRunId=child.runId;
 storage.set(storageKey(),JSON.stringify([child,parent]));return {parent,child};
}

describe('Film UTF-8 admission and proven unsent legacy repairs',()=>{
 it('rejects multibyte overflow before saving any request identity',async()=>{
  const goal='界'.repeat(10667);expect(goal.length).toBeLessThan(FILM_GOAL_MAX_BYTES);expect(filmGoalBytes(goal)).toBe(32001);
  await expect(prepareFilmPlanJob(context(),project,goal)).rejects.toThrow('UTF-8');expect(filmPlanJobs(context())).toEqual([]);
 });
 it('groups repeated indexed errors while retaining issue counts and distinct fault kinds',()=>{
  const issues=Array.from({length:85},(_,index)=>`shots[${index}].startState.fixtures[0].fixtureId必须是小写slug`);issues.push('action.phase必须是受支持枚举');
  const compact=compactFilmRepairDiagnostics(issues);expect(compact).toMatchObject({totalIssues:86,totalGroups:2,omittedGroups:0});expect(compact.examples).toHaveLength(2);expect(compact.examples[0]).toContain('85处');expect(issues).toHaveLength(86);
 });
 it('does not truncate a complete original when even compact repair cannot fit',async()=>{
  const text=JSON.stringify({status:'invalid',detail:'界'.repeat(11000)});
  const first=await fillFilmPlan({project,branchId:ids.branch,journal:{session},capabilities,createRun:async({id,goal})=>original({runId:id,goal} as FilmPlanJob,text)});
  const createRun=vi.fn();const next=await repairInvalidFilmPlan({session,project,branchId:ids.branch,originalRunId:first.runId!,confirmNewPlan:true,capabilities,getRun:async()=>original(first.job!,text),createRun});
  expect(next.notice).toContain('UTF-8');expect(createRun).not.toHaveBeenCalled();expect(filmPlanJobs(context())).toHaveLength(1);expect(first.job?.invalidResult).toBeDefined();
 });
 it('releases only a hard-overflow repair after two missing-ID reads and exact successful-parent proof',async()=>{
  const {parent,child}=await legacyRejectedRepair();const createRun=vi.fn();const getRun=vi.fn(async(id:string)=>{if(id===parent.runId)return original(parent);throw notFound();});
  const recovered=await recoverFilmPlan({session,project,branchId:ids.branch,job:child,getRun,createRun});
  expect(recovered.runId).toBe(parent.runId);expect(recovered.notice).toContain('未受理');expect(createRun).not.toHaveBeenCalled();expect(getRun.mock.calls.map(call=>call[0])).toEqual([child.runId,parent.runId,child.runId]);
  const jobs=filmPlanJobs(context()),retained=jobs.find(job=>job.runId===child.runId)!;
  expect(retained).toMatchObject({goal:child.goal,state:'rejected',admissionRejection:{code:'GOAL_UTF8_TOO_LARGE',goalBytes:33000,notFoundStatus:404}});expect(retained.source).toEqual(child.source);expect(jobs.filter(isActiveFilmPlanJob).map(job=>job.runId)).toEqual([parent.runId]);
  updateFilmPlanJob(context(),child.runId,'unknown');expect(filmPlanJobs(context()).find(job=>job.runId===child.runId)?.state).toBe('rejected');
  const send=vi.fn(async()=>{throw new Error('fixture POST outcome unknown');});
  const next=await repairInvalidFilmPlan({session,project,branchId:ids.branch,originalRunId:parent.runId,confirmNewPlan:true,capabilities,getRun,createRun:send});
  expect(send).toHaveBeenCalledOnce();expect(next.runId).not.toBe(child.runId);expect(filmPlanJobs(context())).toHaveLength(3);expect(filmGoalBytes(next.job!.goal)).toBeLessThanOrEqual(FILM_GOAL_MAX_BYTES);
  await repairInvalidFilmPlan({session,project,branchId:ids.branch,originalRunId:parent.runId,confirmNewPlan:true,capabilities,getRun,createRun:send});expect(send).toHaveBeenCalledOnce();
 });
 for(const variant of ['within-budget','missing-unproven','parent-scope','parent-hash','parent-receipt','child-now-exists'] as const){
  it(`keeps uncertainty fenced for ${variant}`,async()=>{
   const {parent,child}=await legacyRejectedRepair(variant==='within-budget'?'ordinary short request':'界'.repeat(11000));let childReads=0;const createRun=vi.fn();
   const getRun=async(id:string)=>{if(id===parent.runId){const value=original(parent);if(variant==='parent-scope')value.goal+='changed';if(variant==='parent-hash')value.result={...value.result,text:'changed'};if(variant==='parent-receipt')value.result={...value.result,providerRequestId:'changed'};return value;}childReads++;if(variant==='missing-unproven')throw new OrafoApiError(503,{code:'unavailable',message:'fixture'});if(variant==='child-now-exists'&&childReads===2)return {...original(child),state:'queued'} as RunRow;throw notFound();};
   const result=await recoverFilmPlan({session,project,branchId:ids.branch,job:child,getRun,createRun});expect(result.job?.state).toBe('unknown');expect(createRun).not.toHaveBeenCalled();expect(filmPlanJobs(context()).find(job=>job.runId===child.runId)?.admissionRejection).toBeUndefined();expect(filmPlanJobs(context()).find(job=>job.runId===parent.runId)?.replacedByRunId).toBe(child.runId);
  });
 }
 it('concurrent read-only recovery cannot revive a retired impossible request',async()=>{
  const {parent,child}=await legacyRejectedRepair();const getRun=async(id:string)=>{if(id===parent.runId)return original(parent);throw notFound();};
  await Promise.all([recoverFilmPlan({session,project,branchId:ids.branch,job:child,getRun}),recoverFilmPlan({session,project,branchId:ids.branch,job:child,getRun})]);
  expect(filmPlanJobs(context()).filter(isActiveFilmPlanJob).map(job=>job.runId)).toEqual([parent.runId]);expect(filmPlanJobs(context()).find(job=>job.runId===child.runId)?.admissionRejection).toBeDefined();
 });
});
