"use client";
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { useEditorDraft } from '@/lib/orafo/use-editor-draft';
import { draftObject, draftString } from '@/lib/orafo/editor-draft';
import { EditorDraftStatus } from './editor-draft-status';
import { ChevronDown, Paperclip, Play, X } from 'lucide-react';
import { toast } from 'sonner';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu';
import { ComposerMic } from '@/components/canvas/composer-mic';
import { CreationModeMenu } from '@/components/canvas/creation-mode-menu';
import { resolveCreation, type CreationStart } from '@/lib/orafo/creation-brief';
import { takeCampaignEntry } from '@/lib/orafo/campaign';
import { insertDictationText } from '@/lib/orafo/dictation';
import type { CreativeMode, ScriptTask } from '@/lib/orafo/script-assistant';
import type { ResumeLabel } from '@/lib/orafo/resume-work';
import { displayTitle, modeNames, visualStyles, type Asset, type Idea, type Mode, type PosterCount, type Project, type Skill, relativeTime } from '@/lib/studio';
import { HotTemplates } from '@/components/director/hot-templates';
import { MessageAttention } from '@/components/platform-messages';
import type { HotFilter } from '@/lib/orafo/hot-templates';
import './studio-home-polish.css';
import './studio-home-ia.css';
import { ResilientImage } from './resilient-image';
import { recentProjectsWithoutResume } from '@/lib/orafo/creation-page-navigation';
import { projectListState, type ProjectListPhase } from '@/lib/orafo/project-list-state';
import { inspirationSurfaceState, type InspirationPhase } from '@/lib/orafo/home-inspiration-state';
import {
  homeProjectsBlankLoadingHero,
  homeProjectsRefreshStatus,
  homeProjectsShowsItems,
  type HomeProjectsReadPhase,
} from '@/lib/orafo/home-mode-list-isolation';
interface StudioHomeProps {
 draftScope?: readonly string[];
 mode: Mode; setMode: (m: Mode) => void; prompt: string; setPrompt: (v: string) => void;
 reference: Asset | null; onRemoveReference: () => void; onUpload: () => void;
 onStart: (brief: CreationStart) => void; canDictate: boolean; onBlank: () => void; onRemake: () => void;
 onUseSkill: (skill: Skill, idea: string) => void;
 projects: Project[]; resumeWork: { project: Project; label: ResumeLabel }[]; onProject: (p: Project) => void; onProjects: () => void;
 ideas: Idea[]; onIdea: (i: Idea) => void; onExplore: () => void;
 skills: Skill[]; onSkill: (s: Skill) => void; onSkills: () => void;
 onOpenDirector: (preset: string) => void;
 onOpenMessage?: (id: string) => void;
 listPhase: HomeProjectsReadPhase | ProjectListPhase; listDenied?: boolean; onRetryProjects: () => void;
 ideasPhase?: InspirationPhase; onRetryIdeas?: () => void;
}
export default function StudioHome(props: StudioHomeProps) {
 type HomeOptions = { style: string; ratio: string; count: PosterCount; duration: 30 | 60 | 90 | 600; creative: CreativeMode; scriptTask?: ScriptTask; skillId?: string };
 const optionsDraft = useEditorDraft<HomeOptions>([...(props.draftScope ?? ['isolated-preview']), 'home-options'], value => {
  if (!draftObject(value) || !draftString(value.style, 80) || !['16:9', '9:16', '1:1', '3:4', '2.35:1'].includes(String(value.ratio)) || ![1, 4, 6, 9].includes(Number(value.count)) || ![30, 60, 90, 600].includes(Number(value.duration)) || !['general', 'screenwriter', 'director'].includes(String(value.creative)) || value.scriptTask !== undefined && !['original', 'adaptation'].includes(String(value.scriptTask)) || value.skillId !== undefined && !draftString(value.skillId, 100)) return null;
  return { style: value.style, ratio: value.ratio as string, count: value.count as PosterCount, duration: value.duration as HomeOptions['duration'], creative: value.creative as CreativeMode, scriptTask: value.scriptTask as ScriptTask | undefined, skillId: value.skillId as string | undefined };
 });
 const initialOptions = useRef(props.draftScope ? optionsDraft.snapshot.value : null).current;
 const [style, setStyle] = useState(initialOptions?.style ?? '电影写实');
 const [ratio, setRatio] = useState(initialOptions?.ratio ?? '16:9');
 const [count, setCount] = useState<PosterCount>(initialOptions?.count ?? 1);
 const [duration, setDuration] = useState<30 | 60 | 90 | 600>(initialOptions?.duration ?? 30);
 useEffect(() => {
  const entry = takeCampaignEntry();
  if (!entry) return;
  props.setMode(entry.mode);
  if (entry.duration === 90) setDuration(90);
 }, [props.setMode]);
 const [creative, setCreative] = useState<CreativeMode>(initialOptions?.creative ?? 'general');
 const [scriptTask, setScriptTask] = useState<ScriptTask | undefined>(initialOptions?.scriptTask);
 const [skill, setSkill] = useState<Skill | null>(() => props.skills.find(item => item.id === initialOptions?.skillId) ?? null);
 const optionsFirst = useRef(true);
 useLayoutEffect(() => { if (optionsFirst.current) { optionsFirst.current = false; return; } if (props.draftScope) optionsDraft.client.setValue({ style, ratio, count, duration, creative, scriptTask, skillId: skill?.id }); }, [style, ratio, count, duration, creative, scriptTask, skill?.id, optionsDraft.client]);
 const restoreOptions = (id: string) => { optionsDraft.client.restore(id); const value = optionsDraft.client.getSnapshot().value; if (value) { setStyle(value.style); setRatio(value.ratio); setCount(value.count); setDuration(value.duration); setCreative(value.creative); setScriptTask(value.scriptTask); setSkill(props.skills.find(item => item.id === value.skillId) ?? null); } };
 const [filter, setFilter] = useState('all');
 const [modeExplicit, setModeExplicit] = useState(false);
 const [templateFilter, setTemplateFilter] = useState<HotFilter>('recommend');
 const [discoveryOpen, setDiscoveryOpen] = useState(false);
 const input = useRef<HTMLTextAreaElement>(null);
 const recent = recentProjectsWithoutResume(props.projects, props.resumeWork.map(item => item.project.id));
 const primaryResume = props.resumeWork[0] ?? null;
 const listPhase: HomeProjectsReadPhase = props.listDenied ? 'forbidden' : props.listPhase;
 const projectListPhase: ProjectListPhase = listPhase === 'refreshing' ? 'ready' : listPhase;
 const projectEmpty = projectListState({ phase: projectListPhase, count: props.projects.length, query: '' });
 const listReady = homeProjectsShowsItems(listPhase);
 const blankLoadingHero = homeProjectsBlankLoadingHero(listPhase);
 const refreshStatus = homeProjectsRefreshStatus(listPhase);
 const ideasPhase: InspirationPhase = props.ideasPhase ?? 'ready';
 const fit = (el: HTMLTextAreaElement) => { el.style.height = '0'; el.style.height = `${Math.min(200, Math.max(56, el.scrollHeight))}px`; };
 const choice = { mode: creative, task: scriptTask };
 const preview = props.prompt.trim() ? resolveCreation({ text: props.prompt, choice, style, ratio, count, duration, explicitKind: modeExplicit ? props.mode : undefined }) : null;
 const kindHint = preview && !preview.hold ? preview.kind : props.mode === 'video' || props.mode === 'agent' || props.mode === 'image' ? props.mode : 'agent';
 const chooseMode = (mode: Mode) => { setSkill(null); setModeExplicit(true); props.setMode(mode); if (mode !== 'image' && ratio === '3:4') setRatio('16:9'); input.current?.focus(); };
 const pickSkill = (id: string) => {
  const next = props.skills.find(item => item.id === id);
  if (!next) { props.onSkills(); return; }
  setSkill(next); props.setMode(next.kind); setStyle(next.style); setRatio(next.ratio); input.current?.focus();
 };
 const ratios = kindHint === 'image' ? ['16:9', '9:16', '1:1', '3:4', '2.35:1'] : ['16:9', '9:16', '1:1', '2.35:1'];
 const posterCounts: PosterCount[] = [1, 4, 6, 9];
 const start = (text = props.prompt) => {
  if (skill) { props.onUseSkill(skill, text.trim() || skill.example); return; }
  const brief = resolveCreation({ text, choice, style, ratio, count, duration, explicitKind: modeExplicit ? props.mode : undefined });
  if (!brief) return;
  if (brief.hold) { toast.message(brief.notice); return; }
  props.onStart({ ...brief, cover: props.reference?.image });
 };
 const spoken = (text: string) => {
  const next = insertDictationText(props.prompt, props.prompt.length, props.prompt.length, 4000, text);
  if (next.status === 'full') { toast.error('这里已经写满了，语音没有写进去'); return; }
  props.setPrompt(next.value);
  if (!props.prompt.trim()) start(next.value);
 };
 const placeholder = scriptTask === 'adaptation' ? '讲一下要改编的故事，或点麦克风说一句…' : creative === 'screenwriter' ? '用一句话讲你的原创故事，或点麦克风说一句…' : creative === 'director' ? '说你想导的场面，或一句话开始一部短片…' : '说一句话：短剧、广告、图片、视频或电影…';
 const visibleIdeas = props.ideas.filter(item => filter === 'all' || item.category === filter).slice(0, 5);
 const tools = [
  { name: '图片生成', art: 'prints' },
  { name: '视频生成', art: 'video' },
  { name: '品牌设计', art: 'brand' },
  { name: '分镜创作', art: 'storyboard' },
  { name: '拉片复刻', art: 'timeline' },
 ];
 return <div className="new-studio-home concept-home studio-home-polish home-ia-v2">
  {props.draftScope && <EditorDraftStatus snapshot={optionsDraft.snapshot} onRestore={restoreOptions} />}
  {blankLoadingHero ? <section className="home-primary-cta" aria-label={projectEmpty?.title ?? '正在读取项目'}><div className="home-primary-copy"><p className="home-primary-kicker">正在读取</p><h1>继续创作</h1><p>项目列表正在读取，稍候就会显示继续创作与最近项目。</p></div></section> : listPhase === 'error' ? <section className="home-primary-cta" aria-label="项目读取失败" role="alert"><div className="home-primary-copy"><p className="home-primary-kicker">{projectEmpty?.title ?? '项目暂时没有读出来，可以再试一次'}</p><h1>继续创作</h1><p>继续创作与最近项目暂时不可用，你的工程都还在。这不是空列表。</p></div><div className="home-primary-actions"><button type="button" className="secondary-button" onClick={props.onRetryProjects}>{projectEmpty?.action ?? '再试一次'}</button></div></section> : listPhase === 'forbidden' ? <section className="home-primary-cta" aria-label={projectEmpty?.title ?? '当前账号没有权限查看这些项目'} role="alert"><div className="home-primary-copy"><p className="home-primary-kicker">{projectEmpty?.title ?? '当前账号没有权限查看这些项目'}</p><h1>继续创作</h1><p>这不是空列表，也不是读取失败。请核对工作室成员权限；有权限的项目仍保留在原处。</p></div></section> : listPhase === 'unauthorized' ? <section className="home-primary-cta" aria-label={projectEmpty?.title ?? '登录已失效，无法读取项目（401）'} role="alert"><div className="home-primary-copy"><p className="home-primary-kicker">{projectEmpty?.title ?? '登录已失效，无法读取项目（401）。这不是空列表，也不是加载失败。'}</p><h1>继续创作</h1><p>这不是空列表，也不是读取失败。请重新登录后再读取项目；已有工程仍留在原账号下。</p></div></section> : primaryResume && <section className="home-primary-cta" aria-label="继续创作">
   <div className="home-primary-copy">
    <p className="home-primary-kicker">继续上次</p>
    <h1>{displayTitle(primaryResume.project.title)}</h1>
    <p>{primaryResume.label}</p>
   </div>
   <div className="home-primary-actions">
    <button type="button" className="primary-button home-hero-continue" onClick={() => props.onProject(primaryResume.project)}>继续创作</button>
    <button type="button" className="secondary-button" onClick={() => input.current?.focus()}>新开一句</button>
   </div>
  </section>}
  <section className={"studio-start" + (primaryResume ? " is-secondary-create" : "")}>
   {props.onOpenMessage && <MessageAttention onOpen={props.onOpenMessage} />}
   {!primaryResume && <h1 className="home-greeting"><span>写一句话，</span><span>做成图片、短片或短剧</span></h1>}
   {primaryResume && <h2 className="home-greeting home-greeting-quiet"><span>或者新开一句</span></h2>}
   <div className="studio-composer"><div className="prompt-surface">
    {(props.reference || skill) && <div className="prompt-attachments">
     {props.reference && <div className="prompt-reference"><ResilientImage src={props.reference.image} alt="参考图片" /><span>参考图片 · 工程创建时写入</span><button aria-label="移除参考图片" onClick={props.onRemoveReference}><X size={12} /></button></div>}
     {skill && <div className="prompt-skill-chip"><button type="button" onClick={() => props.onSkill(skill)}><span className="skill-capsule-art"><ResilientImage src={skill.image} alt="" /></span><span>{skill.name}</span></button><button type="button" aria-label="取消技能" onClick={() => setSkill(null)}><X size={11} /></button></div>}
    </div>}
    <textarea data-draft-field="home-prompt" className="home-idea" data-voice-ignore ref={el => { input.current = el; if (el) fit(el); }} value={props.prompt} onChange={event => { props.setPrompt(event.target.value); fit(event.target); }} onKeyDown={event => { if (event.key === 'Enter' && (event.ctrlKey || event.metaKey) && !event.nativeEvent.isComposing) { event.preventDefault(); start(); } }} maxLength={4000} aria-label="你的创作想法" placeholder={skill ? skill.example : placeholder} />
    <div className="prompt-dock">
     {preview && !preview.hold && <p className="home-brief">说完这句，将开始{preview.summary}</p>}
     <div className="prompt-controls">
      <div className="prompt-options prompt-side prompt-side-start">
       <CreationModeMenu mode={creative} task={scriptTask} onChange={(mode, task) => { setCreative(mode); setScriptTask(mode === 'screenwriter' ? task : undefined); input.current?.focus(); }} />
       <ComposerMic available={props.canDictate} onText={spoken} />
       <button className="reference-control" aria-label="上传参考图片" onClick={props.onUpload}><Paperclip size={16} /><span>添加参考</span></button>
      </div>
      <div className="prompt-options prompt-side prompt-side-end">
       <DropdownMenu><DropdownMenuTrigger className="picker-pill">{style}<ChevronDown size={12} /></DropdownMenuTrigger><DropdownMenuContent>{visualStyles.map(item => <DropdownMenuItem key={item} onSelect={() => setStyle(item)}>{item}</DropdownMenuItem>)}</DropdownMenuContent></DropdownMenu>
       <DropdownMenu><DropdownMenuTrigger className="picker-pill ratio-picker">{ratio}<ChevronDown size={12} /></DropdownMenuTrigger><DropdownMenuContent>{ratios.map(item => <DropdownMenuItem key={item} onSelect={() => setRatio(item)}>{item}</DropdownMenuItem>)}</DropdownMenuContent></DropdownMenu>
       {kindHint === 'image' && <DropdownMenu><DropdownMenuTrigger className="picker-pill" aria-label="张数">{`张数 ${count}`}<ChevronDown size={12} /></DropdownMenuTrigger><DropdownMenuContent>{posterCounts.map(item => <DropdownMenuItem key={item} onSelect={() => setCount(item)}>{item}</DropdownMenuItem>)}</DropdownMenuContent></DropdownMenu>}
       {kindHint === 'agent' && <DropdownMenu><DropdownMenuTrigger className="picker-pill" aria-label="时长">{duration === 600 ? '10分钟' : `时长 ${duration}秒`}<ChevronDown size={12} /></DropdownMenuTrigger><DropdownMenuContent>{([30, 60, 90, 600] as const).map(item => <DropdownMenuItem key={item} onSelect={() => setDuration(item)}>{item === 600 ? '10分钟 · 60镜' : `${item}秒`}</DropdownMenuItem>)}</DropdownMenuContent></DropdownMenu>}
       <button className="prompt-submit" disabled={!skill && !props.prompt.trim()} onClick={() => start()} aria-label="开始创作"><span>开始创作</span></button>
      </div>
     </div>
    </div>
   </div></div>
  </section>
  {refreshStatus && <p className="home-projects-refresh" role={refreshStatus.role} aria-live="polite"><strong>{refreshStatus.title}</strong> {refreshStatus.detail}</p>}
  {props.resumeWork.length > 1 && <section className="resume-strip resume-strip-quiet"><div className="section-row"><h2>其他未完成</h2></div><div className="resume-rail">{props.resumeWork.slice(1).map(item => <button className="resume-card" key={item.project.id} onClick={() => props.onProject(item.project)}>{item.project.cover ? <ResilientImage src={item.project.cover} alt="" /> : <span className="resume-placeholder" />}<span className="resume-meta"><strong>{displayTitle(item.project.title)}</strong><small>{item.label}</small></span></button>)}</div></section>}
  {listReady && !primaryResume && recent.length > 0 && <section className="resume-strip"><div className="section-row"><h2>继续创作</h2><button onClick={props.onProjects}>所有项目</button></div><div className="resume-rail">{recent.map(project => <button className="resume-card" key={project.id} onClick={() => props.onProject(project)}>{project.cover ? <ResilientImage src={project.cover} alt="" /> : <span className="resume-placeholder" />}<span className="resume-meta"><strong>{displayTitle(project.title)}</strong><small>{modeNames[project.kind]} · {relativeTime(project.updatedAt)}</small></span></button>)}</div></section>}
  {listReady && primaryResume && recent.length > 0 && <section className="resume-strip resume-strip-quiet"><div className="section-row"><h2>最近项目</h2><button onClick={props.onProjects}>所有项目</button></div><div className="resume-rail">{recent.map(project => <button className="resume-card" key={project.id} onClick={() => props.onProject(project)}>{project.cover ? <ResilientImage src={project.cover} alt="" /> : <span className="resume-placeholder" />}<span className="resume-meta"><strong>{displayTitle(project.title)}</strong><small>{modeNames[project.kind]} · {relativeTime(project.updatedAt)}</small></span></button>)}</div></section>}
   {listReady && !primaryResume && recent.length === 0 && <section className="resume-strip resume-strip-empty" aria-label="项目空态"><div className="section-row"><h2>项目</h2><button type="button" onClick={props.onProjects}>所有项目</button></div><p className="home-projects-empty" role="status">{projectEmpty?.title ?? "还没有项目"}。在上方写一句话创建，或展开下方示例与模板。</p><div className="home-projects-empty-actions"><button type="button" className="secondary-button" onClick={() => input.current?.focus()}>写一句话开始</button><button type="button" className="secondary-button" onClick={() => setDiscoveryOpen(true)}>查看示例与模板</button></div></section>}
  <section className={"home-discover-panel" + (discoveryOpen ? " is-open" : "")}>
   <button type="button" className="home-discover-toggle" aria-expanded={discoveryOpen} onClick={() => setDiscoveryOpen(v => !v)}>
    <span>示例与工具</span>
    <small>路径 · 工具 · 示例 · 模板</small>
    <ChevronDown size={16} className="home-discover-chevron" />
   </button>
   {discoveryOpen && <div className="home-discover-body">
    <section className="creation-paths" aria-label="创作起点">
     <button className="creation-path path-imagine" onClick={() => { chooseMode('image'); props.setPrompt('一只蓝眼睛的白色小猫，戴着星星吊坠，在发光的森林里寻找一封信。'); }}><ResilientImage src="/images/reference-v2/imagination-cat.webp" alt="" /><span><h2>图片</h2><p>把这句填进输入框</p></span></button>
     <button className="creation-path path-product" onClick={() => pickSkill('product-ad')}><ResilientImage src="/images/reference-v2/spring-perfume.webp" alt="" /><span><h2>商品图</h2><p>用一张参考延展画面</p></span></button>
     <button className="creation-path path-film" onClick={() => pickSkill('story-short')}><ResilientImage src="/images/reference-v2/rain-city.webp" alt="" /><span><h2>短片</h2><p>用一个故事做成分镜</p></span></button>
    </section>
    <section className="creative-tools" aria-label="创作工具">{tools.map(item => <button className={`creative-tool tool-${item.art}`} key={item.name} onClick={() => { if (item.art === 'prints') chooseMode('image'); else if (item.art === 'video') chooseMode('video'); else if (item.art === 'brand') pickSkill('product-ad'); else if (item.art === 'storyboard') pickSkill('grid'); else props.onRemake(); }}>
     <span className={`tool-visual visual-${item.art}`} aria-hidden="true">
      {item.art === 'prints' && <><ResilientImage src="/images/desert.jpg" alt="" /><ResilientImage src="/images/ocean.jpg" alt="" /><i>+</i></>}
      {item.art === 'video' && <><ResilientImage src="/images/reference-v2/rain-city.webp" alt="" /><Play size={18} /></>}
      {item.art === 'brand' && <><b>Aa</b><ResilientImage src="/images/reference-v2/spring-perfume.webp" alt="" /><i /><i /><i /></>}
      {item.art === 'storyboard' && ['rain-city', 'orbital-anime', 'spring-perfume'].map(name => <ResilientImage key={name} src={`/images/reference-v2/${name}.webp`} alt="" />)}
      {item.art === 'timeline' && <><span /><span /><span /><i /></>}
     </span><strong>{item.name}</strong>
    </button>)}</section>
    <section className="studio-discover"><div className="section-row"><div className="discovery-heading"><h2>创意示例</h2><div className="discovery-filters" aria-label="示例分类">{[{ id: 'all', name: '全部' }, { id: 'film', name: '影片' }, { id: 'ad', name: '设计' }, { id: 'fantasy', name: '图像' }].map(item => <button key={item.id} aria-pressed={filter === item.id} onClick={() => setFilter(item.id)}>{item.name}</button>)}</div></div><div className="discovery-actions"><button onClick={props.onExplore}>查看全部</button><button className="discovery-community" onClick={() => { history.pushState(null, '', '#community'); window.dispatchEvent(new HashChangeEvent('hashchange')); }}>去社区看真实作品</button></div></div>
     <p className="discovery-sample-note" role="note">以下为平台创意示例，不是社区真实作品；真实发布与点赞数据在创作者社区。</p>
     <div className="editorial-gallery">{inspirationSurface ? <div className="editorial-empty" role={inspirationSurface.kind === 'error' ? 'alert' : 'status'} aria-label={inspirationSurface.title}><p><strong>{inspirationSurface.title}</strong></p><p>{inspirationSurface.detail}</p>{inspirationSurface.kind === 'error' && props.onRetryIdeas ? <button type="button" className="secondary-button" onClick={props.onRetryIdeas}>{inspirationSurface.action}</button> : null}{inspirationSurface.kind === 'filter-empty' ? <button type="button" className="secondary-button" onClick={() => setFilter('all')}>{inspirationSurface.action}</button> : null}{inspirationSurface.kind === 'empty' ? <button type="button" className="secondary-button" onClick={props.onExplore}>{inspirationSurface.action}</button> : null}</div> : visibleIdeas.map(idea => <button className="editorial-item" key={idea.id} onClick={() => props.onIdea(idea)}><div className="editorial-image"><ResilientImage src={idea.image} alt={idea.title} loading="lazy" /><span className="idea-category">{idea.label}</span></div><div className="editorial-caption"><h3>{idea.title}</h3><small><span className="creator-initial">{idea.author.slice(0, 1)}</span>{idea.author}<em>· 示例</em></small></div></button>)}</div>
    </section>
    <HotTemplates filter={templateFilter} onFilter={setTemplateFilter} onSkill={id => { const next = props.skills.find(item => item.id === id); if (next) props.onUseSkill(next, ''); }} onDirector={props.onOpenDirector} />
   </div>}
  </section>
 </div>;
}
