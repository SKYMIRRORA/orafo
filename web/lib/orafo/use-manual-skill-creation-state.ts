import { useEffect, useRef, useState } from 'react';
import { cacheScopeKey, type CacheScope } from './cache/scope';
import { manualSkillCreationState, MANUAL_SKILL_NOTICE, type ManualSkillCreationState } from './skill-manual-project';
import { getSessionScope } from './session-scope';
import type { Session } from './types';

export function useManualSkillCreationState(session:Session,skillId:string|null,scope:CacheScope|null) {
  const scopeKey=scope?cacheScopeKey(scope):null,key=JSON.stringify([skillId,scopeKey,getSessionScope().generation]);
  const current=useRef(key);current.current=key;
  const [result,setResult]=useState<{key:string;value:ManualSkillCreationState}|null>(null);
  useEffect(()=>{
    let alive=true,epoch=0;
    const refresh=()=>{const attempt=++epoch;if(!skillId)return;void manualSkillCreationState(session,skillId,scope).then(value=>{if(alive&&attempt===epoch&&current.current===key)setResult({key,value});});};
    refresh();window.addEventListener(MANUAL_SKILL_NOTICE,refresh);window.addEventListener('storage',refresh);
    return()=>{alive=false;++epoch;window.removeEventListener(MANUAL_SKILL_NOTICE,refresh);window.removeEventListener('storage',refresh);};
  },[key]);
  return result?.key===key?{...result.value,loading:false}:{state:'blocked' as const,loading:true,message:'正在核对当前服务的原创建标识…'};
}
