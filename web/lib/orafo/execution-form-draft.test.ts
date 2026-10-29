import { describe,expect,it } from 'vitest';
import { LocalEditorDraftStore } from './editor-draft';
import { executionFormDraftScope,parseCollaborationFormDraft,parsePythonFormDraft,parseWebFormDraft,parseWorkspaceFormDraft } from './execution-form-draft';
import { COLLABORATION_LIMITS } from './execution-workbench';
const scope={projectId:'11111111-1111-4111-8111-111111111111',branchId:'22222222-2222-4222-8222-222222222222'};
const python={code:'print("exact")\n  # keep spaces  ',assetIds:['33333333-3333-4333-8333-333333333333'],outputs:[{slot:'result-json' as const,mediaType:'application/json' as const}]};
function storage(){const map=new Map<string,string>();return {get length(){return map.size;},key:(i:number)=>[...map.keys()][i]??null,getItem:(k:string)=>map.get(k)??null,setItem:(k:string,v:string)=>{map.set(k,v);}};}
describe('execution form content stays separate from operation authority',()=>{
 it('recovers exact code and deliberate clearing without reviving an older window',()=>{
  const local=storage(),key=executionFormDraftScope('authority:1:workspace:actor',scope,['thread-a'],'python')!;
  const a=new LocalEditorDraftStore(key,parsePythonFormDraft,local,'a');a.setValue({...python,open:true});
  const b=new LocalEditorDraftStore(key,parsePythonFormDraft,local,'b');expect(b.getSnapshot().value?.code).toBe(python.code);b.setValue({...python,open:true,code:''});
  const c=new LocalEditorDraftStore(key,parsePythonFormDraft,local,'c');expect(c.getSnapshot().value?.code).toBe('');
 });
 it('whitelists form fields and omits credentials, approvals and dispatch identity',()=>{
  const value={...python,open:true,token:'secret',cookie:'secret',approved:true,reviewed:true,commandId:'original',pending:{id:'unknown'}};
  expect(parsePythonFormDraft(value)).toEqual({...python,open:true});
  expect(parseWebFormDraft({urls:'https://example.com/\n',expanded:true,bearer:'secret',reviewed:true})).toEqual({urls:'https://example.com/\n',expanded:true});
  expect(parseWorkspaceFormDraft({...value,name:'',workspaceId:'',sourceRunId:'',expanded:true,codeOpen:true})).toEqual({...python,name:'',workspaceId:'',sourceRunId:'',expanded:true,codeOpen:true});
  const collaboration={...python,targetId:'',goal:'  original goal\n',urls:'',workspaceId:'',checkpointId:'',limits:COLLABORATION_LIMITS,expanded:true,preparationOpen:true};
  expect(parseCollaborationFormDraft({...collaboration,quote:{approved:true},key:'secret',prepared:{commandId:'x'}})).toEqual(collaboration);
 });
 it('separates accounts, service epochs, projects, branches, original conversations and form kinds',()=>{
  const base=executionFormDraftScope('authority:1:workspace:actor-a',scope,['thread-a','target-a'],'web');
  for(const other of [executionFormDraftScope('authority:1:workspace:actor-b',scope,['thread-a','target-a'],'web'),executionFormDraftScope('authority:2:workspace:actor-a',scope,['thread-a','target-a'],'web'),executionFormDraftScope('authority:1:workspace:actor-a',{...scope,branchId:'other'},['thread-a','target-a'],'web'),executionFormDraftScope('authority:1:workspace:actor-a',scope,['thread-b','target-a'],'web'),executionFormDraftScope('authority:1:workspace:actor-a',scope,['thread-a','target-b'],'web'),executionFormDraftScope('authority:1:workspace:actor-a',scope,['thread-a','target-a'],'python')])expect(other).not.toEqual(base);
  expect(executionFormDraftScope(null,scope,['thread-a'],'web')).toBeNull();expect(executionFormDraftScope('verified',undefined,['thread-a'],'web')).toBeNull();
 });
 it('rejects malformed output bindings and preserves invalid or oversized RAM input as unsaved',()=>{
  expect(parsePythonFormDraft({...python,open:true,outputs:[{slot:'result-json',mediaType:'text/html'}]})).toBeNull();
  const local=new LocalEditorDraftStore(['scope'],parsePythonFormDraft,storage(),'a');local.setValue({...python,open:true});local.setValue({...python,open:true,code:'x'.repeat(200001)});expect(local.getSnapshot().saved).toBe(false);expect(local.getSnapshot().value?.code.length).toBe(200001);expect(local.getSnapshot().error).toBeTruthy();
 });
});
