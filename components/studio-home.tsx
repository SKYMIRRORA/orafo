"use client";

import { useRef, useState } from 'react';
import { ArrowRight, ArrowUp, ArrowUpRight, AudioLines, Clapperboard, Film, FolderOpen, Image as ImageIcon, LayoutGrid, Plus, Sparkles, WandSparkles, X } from 'lucide-react';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu';
import { type Asset, type Idea, type Mode, type Project, relativeTime } from '@/lib/studio';

interface StudioHomeProps {
 mode: Mode; setMode: (m:Mode)=>void; prompt:string; setPrompt:(v:string)=>void;
 reference:Asset|null; onRemoveReference:()=>void; onUpload:()=>void;
 onCreate:(style:string,ratio:string)=>void; onBlank:()=>void;
 projects:Project[]; onProject:(p:Project)=>void; onProjects:()=>void;
 ideas:Idea[]; onIdea:(i:Idea)=>void; onExplore:()=>void;
}
const starters=[
 {name:'自由画布',icon:LayoutGrid,prompt:''},
 {name:'故事短片',icon:Clapperboard,prompt:'一个独居在海边的老人，每天都会收到一封来自未来的信。'},
 {name:'角色设计',icon:ImageIcon,prompt:'设计一个好奇心旺盛的小机器人，圆润的外形，旧旧的红色背包，有一双会发光的眼睛。'},
 {name:'场景设计',icon:Film,prompt:'清晨，雨刚停，空无一人的小巷里有一家亮着暖灯的面包店。'},
 {name:'产品广告',icon:WandSparkles,prompt:'一支香水的十五秒广告，用光线、水滴和植物的影子表现清新的气味。'},
];
export default function StudioHome(props:StudioHomeProps){
 const [category,setCategory]=useState('自由创作');
 const [style,setStyle]=useState('电影写实');const [ratio,setRatio]=useState('16:9');
 const input=useRef<HTMLTextAreaElement>(null);
 return <div className="new-studio-home">
 <Tabs className="industry-tabs" value={category} onValueChange={v=>{setCategory(v);if(v==='动画')setStyle('手绘动画');else if(v==='品牌广告')setStyle('商业广告');else setStyle('电影写实');props.setMode(v==='音乐影像'?'video':'agent')}}><TabsList>{['自由创作','故事短片','动画','品牌广告','音乐影像'].map(v=><TabsTrigger value={v} key={v}>{v}</TabsTrigger>)}</TabsList></Tabs>
 <section className="studio-start">
 <div className="studio-greeting"><span className="agent-mark"><Sparkles size={23}/></span><span>从一个想法，开始创作</span></div>
 <p className="studio-subtitle">写下你的故事，剩下的一起完成。</p>
 <div className="prompt-surface" onDoubleClick={e=>{if(e.target===e.currentTarget)props.onBlank()}}>
 {props.reference&&<div className="prompt-reference"><img src={props.reference.image} alt="参考图片"/><button aria-label="移除参考图片" onClick={props.onRemoveReference}><X size={13}/></button></div>}
 <textarea ref={input} value={props.prompt} onChange={e=>props.setPrompt(e.target.value)} onKeyDown={e=>{if(e.key==='Enter'&&(e.ctrlKey||e.metaKey)&&!e.nativeEvent.isComposing){e.preventDefault();if(props.prompt.trim())props.onCreate(style,ratio)}}} maxLength={4000} aria-label="你的创作想法" placeholder={category==='动画'?'描述你的角色、故事，或者一个想变成动画的瞬间…':category==='品牌广告'?'告诉我产品、受众，以及你想传达的感觉…':'描述一个画面、一个角色，或者一段你想讲的故事…'}/>
 <div className="prompt-controls"><div className="prompt-options"><button className="attach-control" title="上传参考图片" aria-label="上传参考图片" onClick={props.onUpload}><Plus size={20}/></button><span className="control-divider"/>
 <DropdownMenu><DropdownMenuTrigger className="plain-picker"><Sparkles size={15}/>{props.mode==='agent'?'Agent':props.mode==='image'?'图片':props.mode==='video'?'视频':'声音'}<span>⌄</span></DropdownMenuTrigger><DropdownMenuContent>{[{id:'agent',name:'Agent · 故事创作'},{id:'image',name:'图片创作'},{id:'video',name:'视频创作'},{id:'audio',name:'声音设计'}].map(m=><DropdownMenuItem key={m.id} onSelect={()=>props.setMode(m.id as Mode)}>{m.name}</DropdownMenuItem>)}</DropdownMenuContent></DropdownMenu>
 <DropdownMenu><DropdownMenuTrigger className="plain-picker"><WandSparkles size={15}/><span className="picker-label">{style}</span></DropdownMenuTrigger><DropdownMenuContent>{['电影写实','手绘动画','3D 动画','超现实','商业广告'].map(s=><DropdownMenuItem key={s} onSelect={()=>setStyle(s)}>{s}</DropdownMenuItem>)}</DropdownMenuContent></DropdownMenu>
 <DropdownMenu><DropdownMenuTrigger className="plain-picker ratio-picker">{ratio}</DropdownMenuTrigger><DropdownMenuContent>{['16:9','9:16','1:1','2.35:1'].map(r=><DropdownMenuItem key={r} onSelect={()=>setRatio(r)}>{r}</DropdownMenuItem>)}</DropdownMenuContent></DropdownMenu>
 </div><button className="prompt-submit" disabled={!props.prompt.trim()} onClick={()=>props.onCreate(style,ratio)} aria-label="开始创作"><ArrowUp size={21}/></button></div>
 </div>
 <div className="starter-chips">{starters.map(s=><button key={s.name} onClick={()=>{if(!s.prompt){props.onBlank();return}props.setPrompt(s.prompt);input.current?.focus()}}><s.icon size={15}/>{s.name}{s.name==='自由画布'&&<ArrowUpRight size={12}/>}</button>)}</div>
 <p className="composer-hint">支持参考图 · ⌘ / Ctrl + Enter 开始</p>
 </section>
 {props.projects.length>0&&<section className="resume-strip"><button className="resume-label" onClick={props.onProjects}><FolderOpen size={15}/><span>最近项目</span></button><div className="resume-items">{props.projects.slice(0,3).map(p=><button key={p.id} onClick={()=>props.onProject(p)}>{p.cover?<img src={p.cover} alt=""/>:<span className="resume-placeholder"><LayoutGrid size={15}/></span>}<span>{p.title}<small>{relativeTime(p.updatedAt)}</small></span><ArrowUpRight size={13}/></button>)}</div><button className="resume-all" onClick={props.onProjects} aria-label="查看全部项目"><ArrowRight size={17}/></button></section>}
 <section className="studio-discover"><div className="discover-heading"><div><h2>看看灵感能走多远</h2><span>精选创作示例</span></div><button onClick={props.onExplore}>探索更多<ArrowUpRight size={15}/></button></div><div className="editorial-gallery">{props.ideas.slice(0,5).map((idea,i)=><button className={`editorial-item editorial-item-${i}`} key={idea.id} onClick={()=>props.onIdea(idea)}><div className="editorial-image"><img src={idea.image} alt={idea.title} loading="lazy"/><span className="editorial-duration">{idea.duration}</span><span className="editorial-open"><ArrowUpRight size={22}/></span></div><div className="editorial-caption"><h3>{idea.title}</h3><p>{idea.label}</p></div></button>)}</div></section>
 </div>;
}

