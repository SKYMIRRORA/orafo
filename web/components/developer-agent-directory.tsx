"use client";

import { useEffect, useRef, useState, type RefObject } from 'react';
import { ArrowLeft, BookOpen, ChevronRight, Play, Search, Settings2, X } from 'lucide-react';
import { navigateHash } from '@/lib/orafo/community-routing';
import { useSession } from './auth-gate';
import CreativeTeamCenter, { type TeamConfigurationNavigation } from './creative-team-center';
import DeveloperAgentRunner from './developer-agent-runner';
import type { AgentRunNavigation } from '@/lib/orafo/developer-agent-runner';
import { ResourceTagFilter, ResourceTags } from './resource-tags';
import { resourceTagOptions } from '@/lib/orafo/resource-tags';
import { filterSystemAgents, SYSTEM_AGENT_CATALOG, SYSTEM_AGENT_CATALOG_REVISION, systemAgentTags, type SystemAgentDefinition } from '@/lib/orafo/developer-agent-catalog';
import './developer-agent-directory.css';

const agentTones = [['#35433f', '#b4e4d1'], ['#3d343e', '#d6b9dc'], ['#303c48', '#a4c7e9'], ['#353b35', '#d3dfb9']] as const;
function agentTone(id: string) {
 let n = 0;
 for (const ch of id) n = (n + ch.charCodeAt(0)) % agentTones.length;
 return agentTones[n];
}
function agentMark(title: string) { return title.replace(/\s/g, '').slice(0, 2); }
const agentCardLine: Record<string, string> = {
 producer: '把创作目标拆成能交付的任务。',
 topic_planner: '把题材收成能比较的故事方案。',
 source_analyst: '核对原著里能改编的事实。',
 head_writer: '写出全剧的人物和故事骨架。',
 episode_writer: '按大纲写这一集的对白和动作。',
 script_reviewer: '独立检查剧本里不成立的地方。',
 director: '把审过的剧本排成场面和镜头。',
 storyboard_artist: '把导演意图画成分镜。',
 performance_director: '定角色怎么演、怎么说。',
 art: '定人物和全片的视觉样子。',
 scene_designer: '设计这场戏发生的空间。',
 prop_designer: '设计戏里要用的道具。',
 image_prompt_compiler: '把画面要求写成出图提示。',
 video_prompt_compiler: '把镜头要求写成出视频提示。',
 continuity: '核对前后镜头有没有穿帮。',
 shot_execution: '按审过的镜头去制作并回执。',
 sound: '安排对白、效果和混音。',
 voice_director: '指导每句对白怎么配。',
 music_supervisor: '按情绪和授权挑选音乐。',
 edit_delivery: '把素材剪成能看的成片。',
 final_qc: '独立检查成片能不能交付。',
 release: '按选定渠道整理待发布的包。',
 research_rights: '核对事实和材料能不能用。',
 prose_editor: '在指定范围内改小说正文。',
 comic_layout: '把故事排成漫画分页。',
 commerce_director: '按商品事实定广告画面。',
 knowledge_editor: '核对知识条目和出处。',
 asset_coordinator: '对齐人物、场景和道具版本。',
 spatial_previs: '先把空间和机位预演出来。',
 graphic_designer: '排品牌画面和图层文字。',
 animation_designer: '设计动作和关键帧。',
 compositor: '把画面层合成到一起。',
 colorist: '统一全片的色彩。',
 localization_editor: '做成目标语言的版本。',
 accessibility_editor: '补上字幕和口述。',
 audience_researcher: '根据获准数据看观众反应。',
};
function agentPageId() {
 const match = location.hash.match(/^#developer\/agents\/([^/]+)$/);
 if (!match) return '';
 const id = decodeURIComponent(match[1]);
 return SYSTEM_AGENT_CATALOG.some(agent => agent.personaId === id) ? id : '';
}

/** The parent refreshes the developer grant; this view also rejects a stale non-developer session. */
type Props = { onOpenProject: (id: string) => void };

export default function DeveloperAgentDirectory({ onOpenProject }: Props) {
 const { session } = useSession();
 if (session.developer !== true) return null;
 return <SystemAgentDirectory key={`${session.workspace.id}:${session.user.id}`} onOpenProject={onOpenProject} />;
}

function SystemAgentDirectory({ onOpenProject }: Props) {
 const [query, setQuery] = useState('');
 const [tag, setTag] = useState('');
 const [personaId, setPersonaId] = useState(agentPageId);
 const [pane, setPane] = useState<'directory' | 'management' | 'run'>('directory');
 const [managementRequest, setManagementRequest] = useState<TeamConfigurationNavigation | null>(null);
 const [runRequest, setRunRequest] = useState<AgentRunNavigation | null>(null);
 const search = useRef<HTMLInputElement>(null);
 const listHeading = useRef<HTMLHeadingElement>(null);
 const detailHeading = useRef<HTMLHeadingElement>(null);
 const searched = filterSystemAgents(SYSTEM_AGENT_CATALOG, query);
 const visible = filterSystemAgents(searched, '', tag);
 const options = resourceTagOptions(searched.map(agent => ({ tags: systemAgentTags(agent.personaId) })));
 const pageAgent = SYSTEM_AGENT_CATALOG.find(agent => agent.personaId === personaId) ?? null;
 useEffect(() => {
  const sync = () => { const next = agentPageId(); setPersonaId(next); if (!next) setPane('directory'); };
  window.addEventListener('hashchange', sync);
  window.addEventListener('popstate', sync);
  return () => { window.removeEventListener('hashchange', sync); window.removeEventListener('popstate', sync); };
 }, []);
 useEffect(() => {
  if (!pageAgent || pane !== 'directory') return;
  detailHeading.current?.focus({ preventScroll: true });
 }, [pageAgent, pane]);

 function openAgentCard(agent: SystemAgentDefinition) {
  setPane('directory');
  navigateHash(`developer/agents/${agent.personaId}`);
 }
 function reset() { setQuery(''); setTag(''); search.current?.focus(); }
 function leavePage() { setPane('directory'); navigateHash('developer/agents'); }
 function manage(personaId: string) {
  setManagementRequest({ id: crypto.randomUUID(), personaId });
  setPane('management');
 }
 function run(personaId: string) { setRunRequest({ id: crypto.randomUUID(), personaId }); setPane('run'); }

 return <section className="system-agent-directory" aria-label="系统智能体目录">
  <div className="sad-content">
   {pageAgent && pane === 'directory' && <AgentDetail agent={pageAgent} heading={detailHeading} onBack={leavePage} onManage={() => manage(pageAgent.personaId)} onRun={() => run(pageAgent.personaId)} />}
   {pageAgent && pane === 'management' && <div className="agent-work"><button type="button" className="agent-back" onClick={() => setPane('directory')}><ArrowLeft size={16} aria-hidden="true" />返回{pageAgent.title}</button>{managementRequest && <CreativeTeamCenter onOpenProject={onOpenProject} selectionRequest={managementRequest} onRunPersona={run} embedded />}</div>}
   {pageAgent && pane === 'run' && <div className="agent-work"><button type="button" className="agent-back" onClick={() => setPane('directory')}><ArrowLeft size={16} aria-hidden="true" />返回{pageAgent.title}</button>{runRequest && <DeveloperAgentRunner selectionRequest={runRequest} active={pane === 'run'} onManagePersona={manage} onOpenProject={onOpenProject} />}</div>}
   {!pageAgent && <>
   <div className="sad-toolbar">
    <label className="sad-search"><Search size={14} aria-hidden="true" /><input ref={search} type="search" aria-label="搜索系统智能体" value={query} placeholder="搜索角色或岗位" onChange={event => setQuery(event.target.value)} />{query && <button type="button" aria-label="清空智能体搜索" onClick={() => { setQuery(''); search.current?.focus(); }}><X size={13} aria-hidden="true" /></button>}</label>
    <ResourceTagFilter options={options} selected={tag} onSelect={setTag} label="智能体用途" />
    <p className="sad-count" role="status">{visible.length} 个角色</p>
   </div>
   {!visible.length ? <div className="sad-empty" role="status"><h2 ref={listHeading} tabIndex={-1}>没有匹配的智能体</h2><p>换个职责关键词，或清除筛选后继续查看。</p><button type="button" onClick={reset}>清除筛选</button></div> : <div className="sad-grid" aria-label="系统岗位列表">
    <h2 className="sad-grid-label" ref={listHeading} tabIndex={-1}>全部岗位</h2>
    {visible.map(agent => {
     const [ground, ink] = agentTone(agent.personaId);
     return <article className="sad-card" key={agent.personaId}>
      <button type="button" className="sad-card-open" aria-label={`${agent.title}，${agent.name}`} onClick={() => openAgentCard(agent)}>
       <span className="sad-card-mark" style={{ background: ground, color: ink }} aria-hidden="true">{agentMark(agent.name)}</span>
       <span className="sad-card-copy">
        <span className="sad-card-title"><strong>{agent.title}</strong><ResourceTags tags={systemAgentTags(agent.personaId)} /><span className="sad-card-action">详情</span></span>
        <small>{agentCardLine[agent.personaId]}</small>
       </span>
      </button>
     </article>;
    })}
   </div>}
   </>}
  </div>
 </section>;
}

function AgentDetail({ agent, heading, onBack, onManage, onRun }: { agent: SystemAgentDefinition; heading: RefObject<HTMLHeadingElement | null>; onBack: () => void; onManage: () => void; onRun: () => void }) {
 return <article className="agent-page" aria-label={`${agent.title}详情`}>
  <button type="button" className="agent-back" onClick={onBack}><ArrowLeft size={16} aria-hidden="true" />全部智能体</button>
  <header className="agent-page-head">
   <div className="agent-page-copy">
    <p className="agent-kicker">{agent.name}</p>
    <h1 ref={heading} tabIndex={-1}>{agent.title}</h1>
    <p className="agent-outcome">{agent.purpose}</p>
    <ResourceTags tags={systemAgentTags(agent.personaId)} />
   </div>
   <div className="agent-page-actions"><button type="button" className="agent-secondary" onClick={onManage}><Settings2 size={15} aria-hidden="true" />配置此角色</button><button type="button" className="agent-primary" onClick={onRun}><Play size={15} aria-hidden="true" />运行此智能体</button></div>
  </header>
  <div className="agent-page-columns">
   <section className="agent-role" aria-labelledby="agent-role-title">
    <h2 id="agent-role-title">角色</h2>
    <dl>
     <div><dt>姓名</dt><dd>{agent.name}</dd></div>
     <div><dt>岗位</dt><dd>{agent.title}</dd></div>
     <div><dt>标识</dt><dd>{agent.personaId}</dd></div>
     <div><dt>目录</dt><dd>{SYSTEM_AGENT_CATALOG_REVISION}</dd></div>
    </dl>
    <p>{agent.purpose}</p>
   </section>
   <section className="agent-mind" aria-labelledby="agent-mind-title">
    <h2 id="agent-mind-title">智能体</h2>
    <p>{agent.professionalPrompt}</p>
    {agent.specialtyProfiles.length > 0 && <div className="agent-specialties">{agent.specialtyProfiles.map(profile => <details key={profile.id}><summary><BookOpen size={15} aria-hidden="true" /><span>{profile.title}</span><ChevronRight size={15} aria-hidden="true" /></summary><div><p>{profile.professionalPrompt}</p>{profile.qualityChecklist.length > 0 && <ul>{profile.qualityChecklist.map((item, index) => <li key={`${index}:${item}`}>{item}</li>)}</ul>}</div></details>)}</div>}
   </section>
  </div>
 </article>;
}
