import { describe, expect, it, vi } from 'vitest';
import { DeveloperAgentRunClient, professionalTextLimits, type AgentRunScope } from './developer-agent-runner';
import { OrafoApiError } from './http';
import { teamRecipeSelectionSchema, type TeamRecipeSelection } from './team-recipe-selection';
import type { Snapshot } from './types';
import { DramaProjectMemoryClient, projectMemoryDigest } from './drama-project-memory';
import { DramaProjectKnowledgeClient, projectKnowledgeDigest } from './drama-project-knowledge';

const id=(n:number)=>`00000000-0000-4000-8000-${n.toString().padStart(12,'0')}`;
const scope:AgentRunScope={userId:id(1),workspaceId:id(2),projectId:id(3),branchId:id(4),targetId:id(5),personaId:'head_writer'};
const {personaId:_persona,...contextScope}=scope;
const definition={kind:'definition' as const,id:'head_writer',revision:1,digest:'a'.repeat(64)};
const selection:TeamRecipeSelection={recipeRef:{kind:'recipe',id:'novel',revision:3,digest:'b'.repeat(64)},slotId:'head_writer_second'};
const policy=(selected:TeamRecipeSelection|undefined=selection)=>({projectId:scope.projectId,branchId:scope.branchId,targetObjectId:scope.targetId,taskType:'professional.head_writer',roleId:'head_writer',roleRevision:1,available:true,policyDigest:'c'.repeat(64),definitionSource:'creative_team',definitionRef:definition,...(selected?{recipeRef:selected.recipeRef,slotId:selected.slotId,memberName:'Writer'}:{}),limits:{...professionalTextLimits},model:'loopback-only'});
const basis=()=>({project:{id:scope.projectId,branchId:scope.branchId},entities:[{id:scope.targetId,revision:7,title:'Source',type:'script',content:'PRIVATE_SOURCE_BODY'}]}) as Snapshot;
function prepared(request:Record<string,unknown>){return {commandId:request.commandId,request,roleId:scope.personaId,inputDigest:'d'.repeat(64),configurationId:'original-text',preparationPolicy:policy(),frozen:{objectId:scope.targetId,objectRevision:7,title:'Source',type:'script',content:'PRIVATE_SOURCE_BODY',properties:{}},resources:[{inputRefId:'professional-source',id:scope.targetId,kind:'entity',revision:7,digest:'e'.repeat(64),data:{content:'PRIVATE_SOURCE_BODY'}}]};}
function local(){const values=new Map<string,string>();return {values,storage:{getItem:(key:string)=>values.get(key)??null,setItem:(key:string,value:string)=>{values.set(key,value);}}};}

describe('explicit professional recipe slot runtime',()=>{
  it('freezes only the explicitly selected fixed slot and journals no source bodies',async()=>{
    const {storage,values}=local();
    const request=vi.fn(async(method:string,path:string,body?:unknown)=>{
      if(method==='GET'){expect(JSON.parse(new URL('http://local'+path).searchParams.get('teamRecipeSelection')!)).toEqual(selection);return policy();}
      return prepared(body as Record<string,unknown>);
    });
    const client=new DeveloperAgentRunClient(scope,{current:()=>scope,authorize:async()=>true,http:{request:request as never},storage});
    const ready=await client.prepare(basis(),'One text task',definition,{teamRecipeSelection:selection});
    expect(ready.request.teamRecipeSelection).toEqual(selection);
    expect(ready.preparationPolicy.slotId).toBe(selection.slotId);
    expect(request.mock.calls.filter(row=>row[0]==='POST')).toHaveLength(1);
    expect([...values.values()].join('')).not.toContain('PRIVATE_SOURCE_BODY');
  });
  it.each(['different-slot','different-revision','omitted-recipe'])('refuses a replaced policy before POST: %s',async variant=>{
    const {storage}=local();const changed=policy();
    if(variant==='different-slot')changed.slotId='another_slot';
    if(variant==='different-revision')changed.recipeRef={...selection.recipeRef,revision:4};
    if(variant==='omitted-recipe'){delete changed.recipeRef;delete changed.slotId;}
    const request=vi.fn(async()=>changed),client=new DeveloperAgentRunClient(scope,{current:()=>scope,authorize:async()=>true,http:{request:request as never},storage});
    await expect(client.prepare(basis(),'One text task',definition,{teamRecipeSelection:selection})).rejects.toThrow();
    expect(request).toHaveBeenCalledTimes(1);expect(client.operations()).toEqual([]);
  });
  it('recovers a lost prepare only by its original GET with its original recipe selection',async()=>{
    const {storage}=local();let original:Record<string,unknown>={};
    const request=vi.fn(async(method:string,path:string,body?:unknown)=>{
      if(path.includes('/prepare-policy'))return policy();
      if(method==='POST'){original=body as Record<string,unknown>;throw new OrafoApiError(0,{code:'network',message:'lost'});}
      return prepared(original);
    });
    const deps={current:()=>scope,authorize:async()=>true,http:{request:request as never},storage};
    const client=new DeveloperAgentRunClient(scope,deps);
    await expect(client.prepare(basis(),'One text task',definition,{teamRecipeSelection:selection})).rejects.toThrow();
    const operation=client.operations()[0],reloaded=new DeveloperAgentRunClient(scope,deps);
    expect(operation.request.teamRecipeSelection).toEqual(selection);
    const result=await reloaded.recover(operation);expect(result.prepared?.request.teamRecipeSelection).toEqual(selection);
    expect(request.mock.calls.at(-1)?.[1]).toContain(`/prepares/${operation.id}?`);
    expect(request.mock.calls.filter(row=>row[0]==='POST')).toHaveLength(1);
  });
  it('rejects unknown selection fields, nonrecipe refs, unsafe revisions and invalid slot IDs',()=>{
    for(const bad of [{...selection,automatic:true},{...selection,recipeRef:{...selection.recipeRef,kind:'definition'}},{...selection,recipeRef:{...selection.recipeRef,revision:Number.MAX_SAFE_INTEGER+1}},{...selection,slotId:'new-slot'}])expect(teamRecipeSelectionSchema.safeParse(bad).success).toBe(false);
  });
  it('keeps the selected recipe with an original lost memory preview without replacing its role-agnostic batch',async()=>{
    const {storage}=local();let original:Record<string,any>={};
    const request=vi.fn(async(method:string,path:string,body?:unknown)=>{
      if(method==='POST'){original=body as Record<string,any>;throw new OrafoApiError(0,{code:'network',message:'lost'});}
      expect(JSON.parse(new URL('http://local'+path).searchParams.get('teamRecipeSelection')!)).toEqual(selection);
      return {projectId:scope.projectId,branchId:scope.branchId,targetObjectId:scope.targetId,taskType:original.taskType,queryDigest:await projectMemoryDigest(original.goal),usable:false,retrieval:{id:original.id,schemaVersion:1,kind:'memory_retrieval',scope:{workspaceId:scope.workspaceId,projectId:scope.projectId,branchId:scope.branchId,actorId:scope.userId,entityIds:[scope.targetId]},request:{query:original.goal},digest:'a'.repeat(64),state:'ready',selected:[],decisions:[],blockingCodes:[],filteredCounts:{},payloadDeleted:false},blockingCodes:['MEMORY_POLICY_DISABLED']};
    });
    const deps={storage,http:{request:request as never}};
    const client=new DramaProjectMemoryClient(contextScope,deps);
    await expect(client.preview('professional.head_writer','Original full goal',selection)).rejects.toThrow();
    const op=client.operations()[0];expect(op.teamRecipeSelection).toEqual(selection);
    const restored=await new DramaProjectMemoryClient(contextScope,deps).recover(op);
    expect(restored.preview?.retrieval.id).toBe(op.id);expect(request.mock.calls.filter(row=>row[0]==='POST')).toHaveLength(1);
  });
  it('queries the original knowledge recipe after the current panel switches to a different revision',async()=>{
    const {storage}=local();let original:Record<string,any>={};
    const entry={knowledgeId:id(30),revision:1,documentDigest:'1'.repeat(64),permissionRevision:1,permissionDigest:'2'.repeat(64)};
    const request=vi.fn(async(method:string,path:string,body?:unknown)=>{
      if(method==='POST'){original=body as Record<string,any>;throw new OrafoApiError(0,{code:'network',message:'lost'});}
      expect(JSON.parse(new URL('http://local'+path).searchParams.get('teamRecipeSelection')!)).toEqual(selection);
      return {projectId:scope.projectId,branchId:scope.branchId,targetObjectId:scope.targetId,taskType:original.taskType,queryDigest:await projectKnowledgeDigest(original.goal),selection:{schemaVersion:1,pin:{id:original.id,digest:'a'.repeat(64)},entries:[entry],inherited:false},sources:[],usable:false,caps:{maxEntries:1,maxCharacters:12000},blockingCodes:['TEAM_RECIPE_UNAVAILABLE'],createdAt:'2026-10-29T00:00:00Z'};
    });
    const deps={storage,http:{request:request as never},teamRecipeSelection:selection};
    const client=new DramaProjectKnowledgeClient(contextScope,deps);
    await expect(client.preview('professional.head_writer','Original full goal',[entry])).rejects.toThrow();
    const op=client.operations()[0];expect(op.teamRecipeSelection).toEqual(selection);
    const later={...selection,recipeRef:{...selection.recipeRef,revision:4}};
    const restored=await new DramaProjectKnowledgeClient(contextScope,{...deps,teamRecipeSelection:later}).recover(op);
    expect(restored.selection.pin.id).toBe(op.id);expect(restored.usable).toBe(false);expect(request.mock.calls.filter(row=>row[0]==='POST')).toHaveLength(1);
  });
});
