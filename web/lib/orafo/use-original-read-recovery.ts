import {useEffect,useRef} from 'react';
export function startOriginalReadRecovery(read:()=>Promise<unknown>){
 let retired=false,timer:ReturnType<typeof setTimeout>|undefined;const delays=[1000,2000,4000];
 const next=(index:number)=>{if(retired||index>=delays.length)return;timer=setTimeout(async()=>{if(retired)return;try{await read()}catch{/* Preserve the original recovery marker. */}if(!retired)next(index+1)},delays[index])};next(0);
 return()=>{retired=true;if(timer)clearTimeout(timer)};
}
/** Callers supply only an exact original-ID GET. Never use for confirmation or replay. */
export function useOriginalReadRecovery(key:string|null,read:()=>Promise<unknown>){
 const action=useRef(read);action.current=read;
 useEffect(()=>{if(key)return startOriginalReadRecovery(()=>action.current())},[key]);
}
