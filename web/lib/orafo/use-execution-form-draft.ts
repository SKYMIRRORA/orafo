import { useEffect, useRef, useState } from 'react';
import { useEditorDraft } from './use-editor-draft';
import { useDraftPosition } from './use-draft-position';
import { executionFormDraftScope } from './execution-form-draft';
import type { InspectionScope } from './sandbox-inspection';

/** Form content is separate from the immutable submitted-operation journal. */
export function useExecutionFormDraft<T extends object>(namespace: string | null, scope: InspectionScope | undefined, task: readonly string[] | undefined, kind: string, parse: (value: unknown) => T | null, initial: () => T) {
 const verified=executionFormDraftScope(namespace,scope,task,kind),key=JSON.stringify(verified),local=useEditorDraft(verified ?? ['execution-form-inactive',kind],parse);
 const [state,setState]=useState(()=>({key,value:verified && local.snapshot.value || initial()}));
 const value=state.key===key ? state.value : verified && local.snapshot.value || initial();
 const current=useRef({key,value});current.current={key,value};
 const live=useRef(true);useEffect(()=>{live.current=true;return()=>{live.current=false;};},[]);
 const root=useRef<HTMLElement>(null),positionError=useDraftPosition(verified??['execution-form-inactive',kind],root,!!verified);
 const set=<K extends keyof T>(field:K,next:T[K]|((previous:T[K])=>T[K]))=>{
  // A late completion from account/task A cannot touch B's form or storage.
  if(!live.current||current.current.key!==key)return;
  const previous=current.current.value,result={...previous,[field]:typeof next==='function'?(next as (v:T[K])=>T[K])(previous[field]):next};
  current.current={key,value:result};setState({key,value:result});if(verified)local.client.setValue(result);
 };
 const restore=(id:string)=>{if(!live.current||!verified||current.current.key!==key)return;local.client.restore(id);const result=local.client.getSnapshot().value;if(result){current.current={key,value:result};setState({key,value:result});}};
 return {value,set,root,positionError,snapshot:local.snapshot,restore,enabled:!!verified};
}
