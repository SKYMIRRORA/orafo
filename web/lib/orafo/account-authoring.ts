import { api } from './http';
import { BRAND_NAME } from '../brand';
import {getSessionScope,matchesVerifiedSession} from './session-scope';
import type {Session} from './types';
export type WatermarkPreference={enabled:boolean;text:string;position:'bottom-right'|'bottom-left';opacity:number};
export type PrivateSkill={id:string;name:string;instruction:string};
export type DeclarativePlugin={id:string;name:string;version:string;toolId:string;instructions:string};
export type AuthoringDocument={revision:number;preferences:{theme:'dark'|'light';watermark:WatermarkPreference;projectBudgets?:Record<string,{enabled:boolean;threshold:number}>};skills:PrivateSkill[];plugins:DeclarativePlugin[]};
export const defaultAuthoring=():AuthoringDocument=>({revision:0,preferences:{theme:'dark',watermark:{enabled:false,text:'AI 辅助创作',position:'bottom-right',opacity:0.65}},skills:[],plugins:[]});
export const readAuthoring=()=>api.request<AuthoringDocument>('GET','/auth/authoring');
export const saveAuthoring=async(value:AuthoringDocument)=>{const out=await api.request<AuthoringDocument>('PUT','/auth/authoring',{expectedRevision:value.revision,preferences:value.preferences,skills:value.skills,plugins:value.plugins});window.dispatchEvent(new Event('orafo:authoring-saved'));return out};
export function parseAuthoringPackage(raw:string):{skills:PrivateSkill[];plugins:DeclarativePlugin[]} {
 if(new TextEncoder().encode(raw).length>512*1024)throw new Error('文件上限为 512 KiB');
 const value:unknown=JSON.parse(raw);if(!value||typeof value!=='object'||Array.isArray(value))throw new Error(`请选择 ${BRAND_NAME} 资源 JSON 文件`);
 const v=value as Record<string,unknown>;
 if(v.schemaVersion!==1)throw new Error('资源文件版本不支持');
 const skills=v.skills??[],plugins=v.plugins??[];
 if(!Array.isArray(skills)||!Array.isArray(plugins)||skills.length>20||plugins.length>20)throw new Error('每类最多导入 20 项');
 const str=(value:unknown,min:number,max:number)=>typeof value==='string'&&value.trim().length>=min&&value.length<=max;
 const ids=new Set<string>();
 const bytes=(value:string)=>new TextEncoder().encode(value).length;
 for(const s of skills){if(!s||typeof s!=='object'||!str(s.name,1,80)||bytes(s.name)>120||!str(s.instruction,1,65536)||bytes(s.instruction)>65536)throw new Error('技能名称最多120字节，完整指令最多64 KiB');}
 for(const p of plugins){if(!p||typeof p!=='object'||!str(p.name,1,80)||bytes(p.name)>120||!str(p.version,1,40)||bytes(p.version)>64||!str(p.toolId,1,80)||!str(p.instructions,1,16384)||bytes(p.instructions)>16384)throw new Error('插件需要名称、版本、已注册工具与最多16 KiB的完整指令');if('code'in p||'script'in p||'url'in p||'permissions'in p)throw new Error('仅支持声明式工作流包，不运行脚本或安装远程权限');}
 // Installed copies own new IDs; importing never overwrites a same-ID resource.
 const id=()=>{let next=crypto.randomUUID();while(ids.has(next))next=crypto.randomUUID();ids.add(next);return next};
 return {skills:skills.map(s=>({id:id(),name:s.name,instruction:s.instruction})),plugins:plugins.map(p=>({id:id(),name:p.name,version:p.version,toolId:p.toolId,instructions:p.instructions}))};
}
export function downloadAuthoringFile(name:string,text:string,type='application/json') {const url=URL.createObjectURL(new Blob([text],{type}));const link=document.createElement('a');link.href=url;link.download=name;link.click();setTimeout(()=>URL.revokeObjectURL(url),60_000);}
export async function readWatermarkSource(response:Response,guard:()=>void):Promise<Blob>{
 const mime=(response.headers.get('content-type')??'').split(';')[0].trim().toLowerCase(),limit=32*1024*1024;
 if(!/^image\/(png|jpeg|webp|avif)$/.test(mime)||Number(response.headers.get('content-length')??0)>limit){await response.body?.cancel();throw new Error('水印副本支持32 MiB内的PNG、JPEG、WebP、AVIF')}
 const reader=response.body?.getReader();if(!reader)throw new Error('原件没有可读内容');const chunks:Uint8Array<ArrayBuffer>[]=[];let size=0;
 try{while(true){const next=await reader.read();guard();if(next.done)break;size+=next.value.byteLength;if(size>limit)throw new Error('原件超出32 MiB水印导出范围');chunks.push(new Uint8Array(next.value))}return new Blob(chunks,{type:mime})}catch(error){await reader.cancel().catch(()=>{});throw error}finally{reader.releaseLock()}
}
export async function downloadWatermarkedCopy(source:string,filename:string,preferences:WatermarkPreference,isCurrent:()=>boolean=()=>true){
 const authority=getSessionScope();const current=()=>{const next=getSessionScope();return authority.phase==='active'&&next.phase==='active'&&next.identity===authority.identity&&next.generation===authority.generation&&isCurrent()};
 const guard=()=>{if(!current())throw new Error('当前账号或页面已改变，没有导出副本')};guard();
 if(!preferences.enabled||!preferences.text.trim())throw new Error('请先启用并填写水印');
 const url=new URL(source,location.href);if(url.origin!==location.origin)throw new Error('请从当前站点的原件预览导出水印副本');
 const [workspaceId,actorId]=authority.identity!.split(':');
 const response=await fetch(url,{credentials:'same-origin',headers:{'X-ORAFO-Actor-ID':actorId,'X-ORAFO-Workspace-ID':workspaceId}});guard();if(!response.ok)throw new Error('原件未读到，请重新核对');
 const blob=await readWatermarkSource(response,guard);guard();
 const bitmap=await createImageBitmap(blob);try{
  guard();if(bitmap.width*bitmap.height>24_000_000)throw new Error('图片尺寸超出本机水印导出范围');
  const canvas=document.createElement('canvas');canvas.width=bitmap.width;canvas.height=bitmap.height;const ctx=canvas.getContext('2d');if(!ctx)throw new Error('当前浏览器无法创建水印副本');ctx.drawImage(bitmap,0,0);
  const font=Math.max(14,Math.round(Math.min(bitmap.width,bitmap.height)*0.03));const inset=font;ctx.font=`500 ${font}px sans-serif`;ctx.globalAlpha=Math.max(0.1,Math.min(1,preferences.opacity));ctx.textAlign=preferences.position==='bottom-left'?'left':'right';ctx.textBaseline='bottom';ctx.fillStyle='#ffffff';ctx.shadowColor='#000000';ctx.shadowBlur=font/4;ctx.fillText(preferences.text,preferences.position==='bottom-left'?inset:bitmap.width-inset,bitmap.height-inset,Math.max(1,bitmap.width-2*inset));
  const result=await new Promise<Blob>((resolve,reject)=>canvas.toBlob(blob=>blob?resolve(blob):reject(new Error('副本导出失败')),'image/png'));guard();const verified=await api.request<Session>('GET','/auth/session',undefined,{'X-ORAFO-Actor-ID':actorId,'X-ORAFO-Workspace-ID':workspaceId});guard();if(!verified?.workspace?.id||!verified?.user?.id||!matchesVerifiedSession(verified))throw new Error('当前登录会话已变化，没有导出原账号的副本');const out=URL.createObjectURL(result);const link=document.createElement('a');link.href=out;link.download=filename.replace(/\.[^.]+$/,'')+'-水印副本.png';link.click();setTimeout(()=>URL.revokeObjectURL(out),60_000);
 }finally{bitmap.close();}
}
