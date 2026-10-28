import { useEffect, useState, type SetStateAction } from 'react';
import { LEGACY_SKILL_FAVORITES, parseSkillFavorites, skillFavoritesKey } from './skill-favorites';
import { toast } from 'sonner';
const EMPTY: string[] = [];
export function useSkillFavorites(workspaceId: string, userId: string, known: readonly string[]) {
 const key=skillFavoritesKey(workspaceId,userId);
 const [state,setState]=useState({key:'',items:EMPTY,legacy:EMPTY,readable:false});
 const [retry,setRetry]=useState(0);
 const [error,setError]=useState('');
 useEffect(()=>{
  try { const items=parseSkillFavorites(localStorage.getItem(key),known);let legacy:string[]=[];try{legacy=parseSkillFavorites(localStorage.getItem(LEGACY_SKILL_FAVORITES),known)}catch{/* The old record remains untouched. */}setState({key,items,legacy,readable:true});setError(''); }
  catch {setState({key,items:[],legacy:[],readable:false});setError('收藏暂时无法读取，原记录已保留。可重试读取。');}
 },[key,retry]);
 const setItems=(update:SetStateAction<string[]>)=>{
  if(state.key!==key||!state.readable){toast.error('请先重新读取收藏，原记录不会被覆盖');return;}
  const items=typeof update==='function'?update(state.items):update;
  try {localStorage.setItem(key,JSON.stringify(items));setState({...state,items});setError('');}
  catch {setError('收藏保存失败，原记录已保留。请释放浏览器存储空间后重试。');}
 };
 const importLegacy=()=>{if(state.key!==key||!state.readable)return;setItems([...new Set([...state.items,...state.legacy])]);};
 return {items:state.key===key?state.items:EMPTY,setItems,legacy:state.key===key?state.legacy.filter(id=>!state.items.includes(id)):EMPTY,importLegacy,error,retry:()=>setRetry(x=>x+1)};
}
