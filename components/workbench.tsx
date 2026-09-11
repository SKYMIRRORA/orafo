"use client";

import { useEffect, useRef, useState, type PointerEvent as ReactPointerEvent, type ReactNode } from 'react';
import { ArrowDown, ArrowLeft, ArrowRight, ArrowUp, AudioLines, Check, ChevronDown, Clapperboard, Copy, Download, FolderOpen, GripVertical, Hand, ImagePlus, Layers, Maximize2, Minus, MoreHorizontal, MousePointer2, Pause, Play, Plus, Settings2, Sparkles, Trash2, X } from 'lucide-react';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Slider } from '@/components/ui/slider';
import { Progress } from '@/components/ui/progress';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { toast } from 'sonner';
import { assetList, formatDuration, layoutShot, nextShotPosition, shotFrameHeight, reorderShots, type Asset, type Project, type Shot } from '@/lib/studio';

type Point={x:number;y:number};
type DragState={kind:'pan'|'node';id?:string;start:Point;origin:Point;current:Point;scale:number};


export function Choice({value,onChange,options,label}:{value:string;onChange:(v:string)=>void;options:string[];label:string}){
 return <Select value={value} onValueChange={onChange}><SelectTrigger aria-label={label} className="studio-select"><SelectValue/></SelectTrigger><SelectContent>{options.map(v=><SelectItem key={v} value={v}>{v}</SelectItem>)}</SelectContent></Select>;
}
function CanvasTool({label,children,onClick,active=false}:{label:string;children:ReactNode;onClick:()=>void;active?:boolean}){
 return <Tooltip><TooltipTrigger asChild><button aria-label={label} aria-pressed={active} className={active?'selected-tool':''} onClick={onClick}>{children}</button></TooltipTrigger><TooltipContent side="right">{label}</TooltipContent></Tooltip>;
}

export default function Workbench({project,onUpdate,onBack,assets}:{project:Project;onUpdate:(p:Project)=>void;onBack:()=>void;assets:Asset[]}){
 const [selected,setSelected]=useState(project.shots[0].id);
 const [zoom,setZoom]=useState(80);const [pan,setPan]=useState<Point>({x:140,y:170});
 const [tool,setTool]=useState<'select'|'hand'>('select');const [space,setSpace]=useState(false);
 const [positions,setPositions]=useState<Record<string,Point>>(()=>Object.fromEntries(project.shots.map((s,i)=>[s.id,layoutShot(s,i,project.ratio)])));
 const [composeTab,setComposeTab]=useState('prompt');const [assistant,setAssistant]=useState('');
 const [messages,setMessages]=useState<string[]>([]);const [progress,setProgress]=useState(0);const [generating,setGenerating]=useState(false);
 const [preview,setPreview]=useState(false);const [playing,setPlaying]=useState(false);const [playIndex,setPlayIndex]=useState(0);const [elapsed,setElapsed]=useState(0);
 const [chooseAsset,setChooseAsset]=useState(false);const [settings,setSettings]=useState(false);const [showComposer,setShowComposer]=useState(true);
 const stage=useRef<HTMLDivElement>(null);const drag=useRef<DragState|null>(null);
 const timer=useRef<ReturnType<typeof setInterval>|null>(null);const projectRef=useRef(project);projectRef.current=project;
 const camera=useRef({zoom,pan});camera.current={zoom,pan};
 const shot=project.shots.find(s=>s.id===selected)||project.shots[0];
 const selectedIndex=project.shots.findIndex(s=>s.id===shot.id);
 const total=project.shots.reduce((sum,s)=>sum+s.duration,0);
 const getPosition=(s:Shot,i:number)=>positions[s.id]??layoutShot(s,i,project.ratio);

 function fitCanvas(){
  if(!stage.current)return;const points=projectRef.current.shots.map((s,i)=>positions[s.id]??layoutShot(s,i,project.ratio));
  const minX=Math.min(...points.map(p=>p.x));const maxX=Math.max(...points.map(p=>p.x))+310;
  const minY=Math.min(...points.map(p=>p.y));const maxY=Math.max(...points.map(p=>p.y))+shotFrameHeight(project.ratio)+66;
  const width=stage.current.clientWidth;const height=stage.current.clientHeight;
  const scale=Math.max(.25,Math.min(1,(width-150)/(maxX-minX),(height-330)/(maxY-minY)));
  setZoom(Math.round(scale*100));setPan({x:(width-(maxX-minX)*scale)/2-minX*scale,y:105-minY*scale});
 }
 useEffect(()=>{if(project.shots.some(s=>!s.position))onUpdate({...project,shots:project.shots.map((s,i)=>({...s,position:layoutShot(s,i,project.ratio)}))});fitCanvas();return()=>{if(timer.current)clearInterval(timer.current)}},[]);
 useEffect(()=>{
  const down=(e:KeyboardEvent)=>{const target=e.target as HTMLElement;const tag=target?.tagName;if(['INPUT','TEXTAREA','SELECT','BUTTON'].includes(tag)||target?.isContentEditable||target?.closest('[role=dialog],[role=menu],[role=slider],[role=tab]'))return;if(e.code==='Space'){e.preventDefault();setSpace(true)}};
  const up=(e:KeyboardEvent)=>{if(e.code==='Space')setSpace(false)};
  const blur=()=>{setSpace(false);const d=drag.current;if(d?.kind==='node'){const p=projectRef.current;onUpdate({...p,shots:p.shots.map(s=>s.id===d.id?{...s,position:d.current}:s),updatedAt:Date.now()})}drag.current=null};
  window.addEventListener('keydown',down);window.addEventListener('keyup',up);window.addEventListener('blur',blur);
  return()=>{window.removeEventListener('keydown',down);window.removeEventListener('keyup',up);window.removeEventListener('blur',blur)};
 },[]);
 useEffect(()=>{
  const surface=stage.current;if(!surface)return;
  const wheel=(e:WheelEvent)=>{e.preventDefault();const c=camera.current;if(e.ctrlKey||e.metaKey){const z=Math.max(25,Math.min(150,c.zoom-e.deltaY*.08));const bounds=surface.getBoundingClientRect();const focus={x:e.clientX-bounds.left,y:e.clientY-bounds.top};const ratio=z/c.zoom;setPan({x:focus.x-(focus.x-c.pan.x)*ratio,y:focus.y-(focus.y-c.pan.y)*ratio});setZoom(Math.round(z))}else setPan(p=>({x:p.x-e.deltaX,y:p.y-e.deltaY}))};
  surface.addEventListener('wheel',wheel,{passive:false});return()=>surface.removeEventListener('wheel',wheel);
 },[]);
 useEffect(()=>{if(!playing||!preview)return;const clock=setInterval(()=>setElapsed(t=>t+1),1000);return()=>clearInterval(clock)},[playing,preview]);
 useEffect(()=>{let passed=0;const i=project.shots.findIndex(s=>{passed+=s.duration;return elapsed<passed});if(i<0){setPlaying(false);setPlayIndex(0);setElapsed(0)}else setPlayIndex(i)},[elapsed,project.shots]);

 function updateShot(change:Partial<Shot>){const p=projectRef.current;onUpdate({...p,shots:p.shots.map(s=>s.id===shot.id?{...s,...change}:s),updatedAt:Date.now()})}
 function beginPan(e:ReactPointerEvent<HTMLDivElement>){
  if((e.target as HTMLElement).closest('.free-node')&&tool!=='hand'&&!space)return;
  if(e.button!==0&&e.button!==1)return;e.preventDefault();
  drag.current={kind:'pan',start:{x:e.clientX,y:e.clientY},origin:pan,current:pan,scale:1};e.currentTarget.setPointerCapture(e.pointerId);
 }
 function beginNode(e:ReactPointerEvent<HTMLElement>,s:Shot,i:number){
  if(e.button!==0||tool==='hand'||space)return;e.preventDefault();e.stopPropagation();setSelected(s.id);
  const origin=getPosition(s,i);drag.current={kind:'node',id:s.id,start:{x:e.clientX,y:e.clientY},origin,current:origin,scale:zoom/100};e.currentTarget.setPointerCapture(e.pointerId);
 }
 function movePointer(e:ReactPointerEvent<HTMLElement>){
  const d=drag.current;if(!d)return;const current={x:d.origin.x+(e.clientX-d.start.x)/d.scale,y:d.origin.y+(e.clientY-d.start.y)/d.scale};d.current=current;
  if(d.kind==='pan')setPan(current);else setPositions(p=>({...p,[d.id!]:current}));
 }
 function endPointer(e:ReactPointerEvent<HTMLElement>){
  const d=drag.current;if(!d)return;if(e.currentTarget.hasPointerCapture(e.pointerId))e.currentTarget.releasePointerCapture(e.pointerId);
  if(d.kind==='node'){const p=projectRef.current;onUpdate({...p,shots:p.shots.map(s=>s.id===d.id?{...s,position:d.current}:s),updatedAt:Date.now()})}drag.current=null;
 }
 function changeZoom(delta:number){const z=Math.max(25,Math.min(150,zoom+delta));const centre={x:(stage.current?.clientWidth||1000)/2,y:(stage.current?.clientHeight||700)/2};setPan({x:centre.x-(centre.x-pan.x)*z/zoom,y:centre.y-(centre.y-pan.y)*z/zoom});setZoom(z)}
 function focusShot(s:Shot,i:number){setSelected(s.id);const p=getPosition(s,i);const width=stage.current?.clientWidth||1000;setPan({x:width/2-(p.x+155)*zoom/100,y:150-p.y*zoom/100});setShowComposer(true)}
 function addShot(){const p=projectRef.current;const id=crypto.randomUUID();const base=getPosition(shot,selectedIndex);const position=nextShotPosition(base,p.shots.map(getPosition),p.ratio);const next:Shot={id,title:`镜头 ${p.shots.length+1}`,prompt:'',duration:5,movement:'固定镜头',image:'',position};onUpdate({...p,shots:[...p.shots,next],updatedAt:Date.now()});setSelected(id);setShowComposer(true);setPan({x:(stage.current?.clientWidth||1000)/2-(position.x+155)*zoom/100,y:150-position.y*zoom/100});toast.success('已添加镜头')}
 function removeShot(id:string){if(project.shots.length===1){toast.info('至少保留一个镜头');return}const shots=project.shots.filter(s=>s.id!==id);onUpdate({...project,shots,updatedAt:Date.now()});if(selected===id)setSelected(shots[0].id)}
 function duplicateShot(){const id=crypto.randomUUID();const base=getPosition(shot,selectedIndex);const next={...shot,id,title:`${shot.title} 副本`,position:{x:base.x+55,y:base.y+55}};onUpdate({...project,shots:[...project.shots,next],updatedAt:Date.now()});setSelected(id);toast.success('已复制镜头')}
 function moveOrder(id:string,offset:number){const i=project.shots.findIndex(s=>s.id===id);if(!project.shots[i+offset])return;onUpdate({...project,shots:reorderShots(project.shots,id,project.shots[i+offset].id),updatedAt:Date.now()})}
 function arrange(){const shots=project.shots.map((s,i)=>({...s,position:layoutShot({...s,position:undefined},i,project.ratio)}));setPositions(Object.fromEntries(shots.map(s=>[s.id,s.position])));onUpdate({...project,shots,updatedAt:Date.now()});toast.success('已按分镜顺序整理画布')}
 function generate(){
  if(generating)return;if(project.kind==='audio'){toast.info('声音需求已保存，音频模型尚未接入');return}setGenerating(true);setProgress(0);let amount=0;
  timer.current=setInterval(()=>{amount+=20;setProgress(amount);if(amount>=100){if(timer.current)clearInterval(timer.current);const p=projectRef.current;const image=p.cover||assetList[p.style==='手绘动画'?2:p.style==='超现实'?4:1].image;onUpdate({...p,cover:p.cover||image,shots:p.shots.map(s=>({...s,image:s.image||image})),updatedAt:Date.now()});setGenerating(false);toast.success('示例画面已添加',{description:'使用参考素材演示，未调用生成模型。'})}},300);
 }
 function exportProject(){const blob=new Blob([JSON.stringify(project,null,2)],{type:'application/json'});const url=URL.createObjectURL(blob);const a=document.createElement('a');a.href=url;a.download=`${project.title.replace(/[<>:"/\\|?*]/g,'_')||'未命名项目'}.json`;a.click();setTimeout(()=>URL.revokeObjectURL(url),1000);toast.success('项目文件已导出')}
 function send(){if(!assistant.trim())return;setMessages(m=>[...m,assistant.trim()]);updateShot({prompt:shot.prompt?`${shot.prompt}\n补充要求：${assistant.trim()}`:assistant.trim()});setAssistant('');toast.success('已加入当前镜头的创作要求')}

 return <main className="free-workspace">
  <div ref={stage} className={`free-stage ${tool==='hand'||space?'pan-mode':''}`} onPointerDown={beginPan} onPointerMove={movePointer} onPointerUp={endPointer} onPointerCancel={endPointer}>
   <div className="canvas-dot-field" style={{backgroundPosition:`${pan.x}px ${pan.y}px`,backgroundSize:`${20*zoom/100}px ${20*zoom/100}px`}}/>
   <div className="canvas-world" style={{transform:`translate(${pan.x}px, ${pan.y}px) scale(${zoom/100})`}}>
    {project.shots.map((s,i)=>{const position=getPosition(s,i);return <article key={s.id} className={`free-node ${s.id===shot.id?'free-node-selected':''}`} style={{left:position.x,top:position.y}}>
     <div className="free-node-title" onPointerDown={e=>beginNode(e,s,i)} onPointerMove={movePointer} onPointerUp={endPointer} onPointerCancel={endPointer}><GripVertical size={13}/><span>{String(i+1).padStart(2,'0')}</span><strong>{s.title||'未命名镜头'}</strong><small>{s.duration}s</small></div>
     {s.id===shot.id&&<div className="context-tools" onPointerDown={e=>e.stopPropagation()}><button onClick={()=>setChooseAsset(true)}><ImagePlus size={14}/>参考画面</button><span/><button onClick={duplicateShot} aria-label="复制选中镜头"><Copy size={14}/></button><button aria-label="删除选中镜头" disabled={project.shots.length===1} onClick={()=>removeShot(s.id)}><Trash2 size={14}/></button></div>}
     <button className="free-frame" style={{aspectRatio:project.ratio.replace(':','/')}} onClick={()=>{if(tool==='hand'||space)return;setSelected(s.id);setShowComposer(true)}} onPointerDown={e=>{if(tool!=='hand'&&!space)e.stopPropagation()}} aria-label={`选择镜头 ${i+1} ${s.title}`}>
      {s.image?<img draggable={false} src={s.image} alt={s.title}/>:<span className="empty-frame"><ImagePlus size={25}/><span>添加你的第一个画面</span><small>选择素材，或描述你想看到的内容</small></span>}
     </button><div className="free-node-meta"><span>{s.image?'参考画面':'空白画面'}</span><span>{s.movement}</span></div>
    </article>})}
   </div>
  </div>
  <header className="canvas-project-bar"><button className="canvas-home-button" aria-label="返回项目列表" onClick={onBack}><ArrowLeft size={16}/><span>orafo<span>°</span></span></button><span className="bar-divider"/><input aria-label="项目名称" value={project.title} maxLength={60} onChange={e=>onUpdate({...project,title:e.target.value,updatedAt:Date.now()})} onBlur={()=>{if(!project.title.trim())onUpdate({...project,title:'未命名项目',updatedAt:Date.now()})}}/><DropdownMenu><DropdownMenuTrigger className="canvas-more" aria-label="项目更多操作"><MoreHorizontal size={19}/></DropdownMenuTrigger><DropdownMenuContent align="start"><DropdownMenuItem onSelect={()=>setSettings(true)}><Settings2/>故事与画面设置</DropdownMenuItem><DropdownMenuItem onSelect={arrange}><Layers/>整理画布</DropdownMenuItem><DropdownMenuSeparator/><DropdownMenuItem onSelect={exportProject}><Download/>导出项目</DropdownMenuItem></DropdownMenuContent></DropdownMenu></header>
  <div className="canvas-top-actions"><span className="canvas-save-label"><Check size={12}/>本机草稿</span><button onClick={()=>{setPreview(true);setPlaying(false);setElapsed(0)}}><Play size={13}/>序列预览</button><button className="canvas-export" onClick={exportProject}><Download size={14}/><span>导出</span></button></div>
  <div className="canvas-tool-dock"><CanvasTool label="选择工具" active={tool==='select'} onClick={()=>setTool('select')}><MousePointer2 size={18}/></CanvasTool><CanvasTool label="拖动画布 · 按住空格" active={tool==='hand'} onClick={()=>setTool('hand')}><Hand size={18}/></CanvasTool><span/><CanvasTool label="添加镜头" onClick={addShot}><Plus size={21}/></CanvasTool><CanvasTool label="选择素材" onClick={()=>setChooseAsset(true)}><ImagePlus size={18}/></CanvasTool><CanvasTool label="故事与画面设置" onClick={()=>setSettings(true)}><Settings2 size={17}/></CanvasTool></div>
  <div className="canvas-sequence-button"><Popover><PopoverTrigger><Layers size={15}/>分镜 <span>{project.shots.length}</span><ChevronDown size={12}/></PopoverTrigger><PopoverContent align="start" side="top" className="sequence-popover"><div className="sequence-heading"><span>播放顺序</span><small>{formatDuration(total)}</small><button aria-label="添加分镜" onClick={addShot}><Plus size={15}/></button></div><div className="sequence-list">{project.shots.map((s,i)=><div className={s.id===shot.id?'active':''} key={s.id} draggable onDragStart={e=>e.dataTransfer.setData('text/plain',s.id)} onDragOver={e=>e.preventDefault()} onDrop={e=>{e.preventDefault();onUpdate({...project,shots:reorderShots(project.shots,e.dataTransfer.getData('text/plain'),s.id),updatedAt:Date.now()})}}><button onClick={()=>focusShot(s,i)}><span>{String(i+1).padStart(2,'0')}</span>{s.image?<img draggable={false} src={s.image} alt=""/>:<ImagePlus size={22}/>}<strong>{s.title}</strong><small>{s.duration}s</small></button><button disabled={i===0} aria-label={`上移镜头 ${i+1}`} onClick={()=>moveOrder(s.id,-1)}><ArrowUp size={12}/></button><button disabled={i===project.shots.length-1} aria-label={`下移镜头 ${i+1}`} onClick={()=>moveOrder(s.id,1)}><ArrowDown size={12}/></button></div>)}</div></PopoverContent></Popover></div>
  <div className="canvas-zoom"><button aria-label="缩小画布" onClick={()=>changeZoom(-10)}><Minus size={15}/></button><button className="zoom-value" onClick={fitCanvas} title="适应全部画面">{zoom}%</button><button aria-label="放大画布" onClick={()=>changeZoom(10)}><Plus size={15}/></button><span/><button aria-label="适应全部画面" onClick={fitCanvas}><Maximize2 size={14}/></button></div>
  {showComposer?<section className="floating-composer" onPointerDown={e=>e.stopPropagation()}>
   <div className="floating-composer-heading"><Tabs value={composeTab} onValueChange={setComposeTab}><TabsList><TabsTrigger value="prompt">画面描述</TabsTrigger><TabsTrigger value="agent"><Sparkles size={13}/>创作助手</TabsTrigger></TabsList></Tabs><span>镜头 {String(selectedIndex+1).padStart(2,'0')}</span><button onClick={()=>setShowComposer(false)} aria-label="收起编辑面板"><ChevronDown size={15}/></button></div>
   {composeTab==='prompt'?<textarea className="canvas-prompt" aria-label="当前镜头画面描述" value={shot.prompt} onChange={e=>updateShot({prompt:e.target.value})} maxLength={4000} placeholder="描述这个画面。谁在这里，发生了什么，光从哪里来…"/>:<div className="canvas-agent-input">{messages.length>0&&<p className="last-direction">已加入要求：{messages[messages.length-1]}</p>}<textarea className="canvas-prompt" aria-label="给助手的补充要求" value={assistant} onChange={e=>setAssistant(e.target.value)} onKeyDown={e=>{if(e.key==='Enter'&&!e.shiftKey&&!e.nativeEvent.isComposing){e.preventDefault();send()}}} maxLength={2000} placeholder="比如，让这个镜头的光线更温暖一些…"/></div>}
   {generating&&<Progress className="canvas-generation-progress" value={progress} aria-label="示例生成进度"/>}
   <div className="floating-composer-controls"><div className="canvas-pickers"><button onClick={()=>setChooseAsset(true)} aria-label="为当前镜头选择参考画面"><Plus size={18}/></button><DropdownMenu><DropdownMenuTrigger><Clapperboard size={14}/><span>{shot.movement}</span></DropdownMenuTrigger><DropdownMenuContent>{['固定镜头','缓慢推进','缓慢拉远','横向移动','环绕镜头','俯拍下降'].map(v=><DropdownMenuItem key={v} onSelect={()=>updateShot({movement:v})}>{v}</DropdownMenuItem>)}</DropdownMenuContent></DropdownMenu><Popover><PopoverTrigger className="duration-picker">{shot.duration}s <ChevronDown size={11}/></PopoverTrigger><PopoverContent className="duration-popover"><label>镜头时长 <span>{shot.duration} 秒</span></label><Slider aria-label="镜头时长" value={[shot.duration]} onValueChange={([duration])=>updateShot({duration})} min={2} max={15} step={1}/></PopoverContent></Popover><button className="canvas-ratio" onClick={()=>setSettings(true)}>{project.ratio}</button></div><div className="generate-control"><span>{generating?`准备中 ${progress}%`:'示例模式'}</span><button className="prompt-submit" aria-label={composeTab==='agent'?'保存补充要求':'生成分镜示例'} disabled={composeTab==='agent'?!assistant.trim():generating} onClick={composeTab==='agent'?send:generate}><ArrowUp size={19}/></button></div></div>
  </section>:<button className="reopen-composer" onClick={()=>setShowComposer(true)}><Sparkles size={15}/>编辑当前镜头<ArrowUp size={14}/></button>}
  <Dialog open={settings} onOpenChange={setSettings}><DialogContent className="canvas-settings-dialog"><DialogHeader><DialogTitle>故事与画面设置</DialogTitle><DialogDescription>这些设定会跟随整个项目保存。</DialogDescription></DialogHeader><label>当前镜头名称<input value={shot.title} maxLength={50} onChange={e=>updateShot({title:e.target.value})}/></label><label>故事梗概<textarea value={project.prompt} maxLength={4000} onChange={e=>onUpdate({...project,prompt:e.target.value,updatedAt:Date.now()})} placeholder="写下你的故事、人物与世界观…"/></label><div className="form-columns"><label>视觉风格<Choice value={project.style} onChange={style=>onUpdate({...project,style,updatedAt:Date.now()})} options={['电影写实','手绘动画','3D 动画','超现实','商业广告']} label="项目视觉风格"/></label><label>画面比例<Choice value={project.ratio} onChange={ratio=>onUpdate({...project,ratio,updatedAt:Date.now()})} options={['16:9','9:16','1:1','2.35:1']} label="项目画面比例"/></label></div><p className="form-note">模型尚未接入。示例生成使用素材库中的参考画面。</p><button className="primary-button" onClick={()=>setSettings(false)}>完成</button></DialogContent></Dialog>
  <Dialog open={chooseAsset} onOpenChange={setChooseAsset}><DialogContent className="asset-picker-dialog"><DialogHeader><DialogTitle>选择参考画面</DialogTitle><DialogDescription>添加到「{shot.title}」。</DialogDescription></DialogHeader><div className="asset-picker-grid">{assets.map(a=><button key={a.id} onClick={()=>{updateShot({image:a.image});setChooseAsset(false)}}><img src={a.image} alt={a.name}/><span>{a.name}</span></button>)}</div></DialogContent></Dialog>
  <Dialog open={preview} onOpenChange={v=>{setPreview(v);if(!v)setPlaying(false)}}><DialogContent className="preview-dialog"><DialogHeader><DialogTitle>{project.title}</DialogTitle><DialogDescription>按分镜顺序播放参考静帧</DialogDescription></DialogHeader><div className="preview-stage" style={{aspectRatio:project.ratio.replace(':','/')}}>{project.shots[playIndex]?.image?<img src={project.shots[playIndex].image} alt={project.shots[playIndex].title}/>:<div className="empty-preview"><Clapperboard size={40}/><p>为这个镜头添加参考画面</p></div>}<span>{project.shots[playIndex]?.title}</span></div><div className="preview-controls"><button aria-label={playing?'暂停序列':'播放序列'} onClick={()=>setPlaying(!playing)}>{playing?<Pause size={20}/>:<Play size={20}/>}</button><span>{formatDuration(elapsed)} / {formatDuration(total)}</span><Slider aria-label="分镜预览进度" value={[elapsed]} min={0} max={Math.max(1,total-1)} step={1} onValueChange={([v])=>setElapsed(v)}/><small>{playIndex+1} / {project.shots.length}</small></div></DialogContent></Dialog>
 </main>;
}
