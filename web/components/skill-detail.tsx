"use client";
import { FunctionHelp } from './function-help';

import { useRef, useState, type ReactNode } from 'react';
import { ArrowLeft, ArrowUpRight, ChevronDown, Heart, Share2 } from 'lucide-react';
import { toast } from 'sonner';
import { isPromptTemplateSkill, skillFilters, skillTags, type Skill } from '@/lib/studio';
import { ResourceTags } from './resource-tags';
import { isCreationSkillId } from '@/lib/orafo/creation-skills';
import { compileSkillDocument, getSkillGuide, skillAuthoringRules, skillAuthoringTemplate, skillUseNotice, type SkillGuide } from '@/lib/orafo/skill-content';
import { retainExampleAttributes, staticSampleExampleDataProps, staticSampleExampleLabel } from '@/lib/orafo/static-sample-example-attrs-honesty';
import { Dialog, DialogContent, DialogDescription, DialogTitle, DialogTrigger } from './ui/dialog';
import { MarkdownContent } from './markdown-content';
import { MarkdownViewer } from './markdown-viewer';
import './skill-detail.css';

type SkillDetailProps = {
 skill: Skill;
 related: Skill[];
 starred: boolean;
 assistantTrigger?: ReactNode;
 onBack: () => void;
 onStar: () => void;
 onOpen: (skill: Skill) => void;
 onUse: (skill?: Skill, idea?: string) => void | Promise<unknown>;
 initialIdea?: string;
 pendingCreation?: () => boolean;
 creationUnavailable?: string;
};

function inline(text: string) {
 return text.split(/(\*\*[^*]+\*\*|`[^`]+`)/g).map((part, index) => part.startsWith('**') ? <strong key={index}>{part.slice(2, -2)}</strong> : part.startsWith('`') ? <code key={index}>{part.slice(1, -1)}</code> : part);
}

function SkillSample({ example }: { example: SkillGuide['example'] }) {
 const sample = retainExampleAttributes(example, { ...example });
 const sampleAttrs = staticSampleExampleDataProps();
 const [heading, ...lines] = sample.output.trim().split('\n');
 const body = lines.join('\n').trim();
 if (sample.presentation === 'proposal') {
  const blocks = body.split(/\n\s*\n/);
  return <article className="skill-sample-manuscript" data-presentation="proposal" {...sampleAttrs}>
   <h3>{heading}</h3>
   <div className="skill-concepts">{blocks.map((block, index) => {
    const [first, ...paragraphs] = block.split('\n');
    const match = first.match(/^(?:方向\s*)?([A-Z])[：:.、\s]+(.+)$/);
    if (!match) return <p key={index} className="skill-sample-coda">{inline(block)}</p>;
    const comma = match[2].indexOf('，');
    const title = comma > 0 ? match[2].slice(0, comma) : match[2];
    const detail = [comma > 0 ? match[2].slice(comma + 1) : '', ...paragraphs].filter(Boolean).join('');
    return <section key={index} className="skill-concept"><span className="skill-concept-marker">{match[1]}</span><h4>{inline(title)}</h4>{detail && <p>{inline(detail)}</p>}</section>;
   })}</div>
  </article>;
 }
 if (sample.presentation === 'grid') {
  const frames = (lines[0] ?? '').split('；').map(line => line.match(/^(\d{2})\s+(.+)$/));
  if (frames.length === 9 && frames.every(Boolean)) return <article className="skill-sample-manuscript" data-presentation="grid" {...sampleAttrs}><h3>{heading}</h3><ol className="skill-storyboard">{frames.map(frame => <li key={frame![1]}><span>{frame![1]}</span><p>{inline(frame![2])}</p></li>)}</ol>{lines.slice(1).map((line, index) => <p className="skill-sample-coda" key={index}>{inline(line)}</p>)}</article>;
 }
 return <article className="skill-sample-manuscript" data-presentation={sample.presentation} {...sampleAttrs}>
  <h3>{heading}</h3>
  <div className="skill-sample-passages">{lines.filter(Boolean).map((line, index) => {
   const colon = line.indexOf('：');
   return colon > 0 && sample.presentation !== 'prose' ? <section key={index}><h4>{inline(line.slice(0, colon))}</h4><p>{inline(line.slice(colon + 1))}</p></section> : <p key={index}>{inline(line)}</p>;
  })}</div>
 </article>;
}

/** Instructions remain inert text. No HTML or executable links. */
export function SkillMarkdown({ text }: { text: string }) {
 return <MarkdownContent text={text} linkMode="inert" />;
}

/** Keep the full detail unmounted until its original local draft is verified. */
export function SkillDetailLoading({ skill, onBack }: Pick<SkillDetailProps, 'skill' | 'onBack'>) {
 return <section className="skill-detail skill-redesign skill-detail-loading" aria-label={`${skill.name}详情加载`}>
  <div className="skill-detail-topline"><button type="button" className="skill-back" aria-label="全部技能" title="全部技能" onClick={onBack}><ArrowLeft size={16} /></button></div>
  <header className="skill-head"><div className="skill-head-copy"><h1>{skill.name}</h1><p className="skill-outcome" role="status">正在核对本机原创建记录…</p></div></header>
  <div className="skill-showcase skill-loading-body" role="region" aria-label="技能内容" aria-busy="true">
   <div className="skill-loading-lines" aria-hidden="true"><span /><span /><span /></div>
   <div className="skill-sample-manuscript skill-loading-sample" aria-hidden="true"><div className="skill-loading-lines"><span /><span /><span /><span /></div></div>
  </div>
 </section>;
}

export default function SkillDetail(props: SkillDetailProps) {
 const [view, setView] = useState<'guide' | 'document' | 'standard'>('guide');
 const [idea, setIdea] = useState(props.initialIdea ?? '');
 const [materials, setMaterials] = useState<Record<string, string>>({});
 const [using, setUsing] = useState(false);
 const [useOpen, setUseOpen] = useState(false);
 const ideaInput = useRef<HTMLTextAreaElement>(null);
 const category = skillFilters.find(item => item.id === props.skill.category)?.name;
 const integrated = isCreationSkillId(props.skill.id);
 const productMethod = props.skill.id === 'product-ad';
 const guide = getSkillGuide(props.skill);
 // R-1029-05 C-03：guide.inputs 的「必需」材料真正参与收集与校验。
 const materialText = guide.inputs.map(input => materials[input.name]?.trim() ? `${input.name}：${materials[input.name]!.trim()}` : '').filter(Boolean).join('\n');
 const fullIdea = [idea.trim(), materialText].filter(Boolean).join('\n');
 const missingRequired = guide.inputs.filter(input => input.required && !(materials[input.name] ?? '').trim()).map(input => input.name);
 const document = compileSkillDocument(props.skill);
 const recovering = props.pendingCreation?.() === true;
 const creationUnavailable = !integrated && !productMethod ? props.creationUnavailable : undefined;
 async function copy(text: string, notice: string) {
  try { await navigator.clipboard.writeText(text); toast.success(notice); }
  catch { toast.error('复制失败，可以切换到原文手动复制'); }
 }
 async function use() {
  if (using) return;
  if (creationUnavailable) { toast.error(creationUnavailable); return; }
  if (missingRequired.length) { toast.error(`还缺必需材料：${missingRequired.join('、')}。填写后会随创作要求一起带入工程。`); return; }
  if (Array.from(fullIdea).length > 600) { toast.error('创作要求与材料合计超过 600 字，请精简后再使用；原输入已保留'); return; }
  setUsing(true);
  try { const created = await props.onUse(props.skill, fullIdea); if (created !== false) setUseOpen(false); }
  finally { setUsing(false); }
 }
 function share() {
  const url = new URL(location.href);
  url.hash = `skill/${encodeURIComponent(props.skill.id)}`;
  void copy(url.toString(), '已复制技能链接');
 }
 return <Dialog open={useOpen} onOpenChange={next => { if (!using) setUseOpen(next); }}><div className="skill-detail skill-redesign">
  <div className="skill-detail-topline">
   <button type="button" className="skill-back" aria-label="全部技能" title="全部技能" onClick={props.onBack}><ArrowLeft size={16} /></button>
  </div>
  <div className="skill-detail-layout">
  <header className="skill-head">
   <div className="skill-head-copy">
    <h1>{props.skill.name}</h1>
    {isPromptTemplateSkill(props.skill) && <p className="skill-template-badge" role="note">提示词模板 · 使用后注入创作提示，不是独立工具后端</p>}
    <p className="skill-outcome">{guide.outcome}</p>
    <p className="skill-byline"><span>{category}</span><span>{props.skill.ratio}</span><span>{guide.source.label}</span></p>
    <ResourceTags tags={skillTags(props.skill)} />
   </div>
   <div className="skill-head-actions"><div className="skill-detail-utilities">
    <FunctionHelp topic="skill-detail" />
    <button type="button" className="skill-utility" aria-label="分享技能" title="分享技能" onClick={share}><Share2 size={16} /></button>
    <button type="button" className="skill-utility" aria-pressed={props.starred} aria-label={props.starred ? '取消收藏技能' : '收藏技能'} title={props.starred ? '取消收藏技能' : '收藏技能'} onClick={props.onStar}><Heart size={16} fill={props.starred ? 'currentColor' : 'none'} /></button>
    {props.assistantTrigger && <span className="xiaopai-inline-launcher">{props.assistantTrigger}</span>}
   </div><DialogTrigger asChild><button type="button" className="primary-button skill-use skill-open-use" disabled={!!creationUnavailable}>{isPromptTemplateSkill(props.skill) ? "使用此提示词模板" : "使用此 Skill"}</button></DialogTrigger></div>
  </header>
  {creationUnavailable && <p role="status" className="skill-action-note">{creationUnavailable}</p>}
  <section className="skill-showcase" aria-labelledby="skill-example-title" {...staticSampleExampleDataProps()}>
   <div className="skill-showcase-heading"><h2 id="skill-example-title">创作示例</h2><span>{staticSampleExampleLabel()}</span></div>
   <div className="skill-example-brief"><p>{guide.example.input}</p><button type="button" className="skill-text-action" disabled={!!creationUnavailable} onClick={() => { setIdea(guide.example.input.slice(0, 600)); setUseOpen(true); }}>用这个示例<ArrowUpRight size={14} /></button></div>
   <SkillSample example={guide.example} />
  </section>
  <div className="skill-detail-body">
  <nav className="skill-detail-tabs" aria-label="技能详情内容">
   {([['guide', '使用指南'], ['document', '完整指令'], ['standard', '创作规范']] as const).map(([id, title]) => <button type="button" key={id} aria-current={view === id ? 'page' : undefined} onClick={() => setView(id)}>{title}</button>)}
  </nav>
  {view === 'guide' && <div className="skill-guide-content">
   <section className="skill-section skill-fit" aria-labelledby="skill-fit-title"><h2 id="skill-fit-title">什么时候用</h2><p>{props.skill.scene}</p></section>
   <section className="skill-section" aria-labelledby="skill-deliverable-title"><h2 id="skill-deliverable-title">交付内容</h2><dl className="skill-outputs">{guide.outputs.map(output => <div key={output.title}><dt>{output.title}</dt><dd>{output.detail}</dd></div>)}</dl></section>
   <section className="skill-section" aria-labelledby="skill-process-title"><h2 id="skill-process-title">怎么推进</h2><ol className="skill-process">{props.skill.steps.map(step => <li key={step.title}><strong>{step.title}</strong><p>{step.text}</p></li>)}</ol></section>
   <section className="skill-section" aria-labelledby="skill-output-title"><h2 id="skill-output-title">怎样算完成</h2><ul className="skill-checks">{guide.checks.map(check => <li key={check}><span aria-hidden>✓</span><span>{check}</span></li>)}</ul></section>
   <section className="skill-section skill-boundaries" aria-labelledby="skill-boundary-title"><h2 id="skill-boundary-title">使用边界</h2><ul>{guide.boundaries.map(boundary => <li key={boundary}>{boundary}</li>)}</ul><p className="skill-source-note">{guide.source.url ? <a href={guide.source.url} target="_blank" rel="noreferrer">{guide.source.label}<ArrowUpRight size={13} /></a> : <span>{guide.source.label}</span>}<span>{guide.source.note}</span></p></section>
  </div>}
  {view === 'document' && <section className="skill-section skill-document" aria-labelledby="skill-document-title"><div className="skill-section-heading"><div><h2 id="skill-document-title">完整创作指令</h2><p>{integrated ? '这份方法与当前工程的剧本和设定一起进入本次任务。' : '创建项目时带入这一份文字，再加上你的要求。'}</p></div></div><MarkdownViewer className="markdown-embedded" text={document} title="创作指令" linkMode="inert" copyLabel="复制指令" /></section>}
  {view === 'standard' && <section className="skill-section skill-standard" aria-labelledby="skill-standard-title"><div className="skill-section-heading"><div><h2 id="skill-standard-title">写一份能反复使用的 Skill</h2><p>把任务、方法和判断标准写清楚，留出每次创作要填的内容。</p></div></div><dl className="skill-standard-rules">{skillAuthoringRules.map(rule => <div key={rule.title}><dt>{rule.title}</dt><dd>{rule.text}</dd></div>)}</dl><div className="skill-standard-template"><MarkdownViewer className="markdown-embedded" text={skillAuthoringTemplate} title="创作模板" linkMode="inert" copyLabel="复制模板" /></div><p className="skill-source-note">模板可复制后自行编写，也可保存到当前账号和工作室的私有技能。导入或打开不会开始生成。</p><button type="button" className="skill-use" onClick={() => window.dispatchEvent(new CustomEvent('orafo:open-personal-tools', { detail: { pane: 'skills' } }))}>打开私有技能</button></section>}
  {props.related.length > 0 && <section className="skill-section skill-next" aria-labelledby="skill-next-title"><h2 id="skill-next-title">也可以看看</h2><div className="skill-next-list">{props.related.map(item => <button type="button" key={item.id} onClick={() => props.onOpen(item)}><span><strong>{item.name}</strong><small>{item.summary}</small></span><ArrowUpRight size={17} /></button>)}</div></section>}
  </div>
  </div>
 </div>
  <DialogContent className="skill-use-dialog skill-redesign" onOpenAutoFocus={event => { event.preventDefault(); ideaInput.current?.focus(); }}>
   <div style={{display:'flex',alignItems:'center',justifyContent:'space-between',gap:8,paddingRight:32}}><DialogTitle className="skill-use-title">用于你的创作</DialogTitle><FunctionHelp topic="skill-detail" /></div>
   <DialogDescription className="skill-use-description">{props.skill.name}</DialogDescription>
   <div className="skill-use-form">
   <div className="skill-idea-label"><label htmlFor="skill-idea">这次的创作要求<span>可选</span></label><span>{Array.from(fullIdea).length} / 600</span></div>
   <textarea ref={ideaInput} id="skill-idea" value={idea} aria-invalid={Array.from(idea).length > 600} rows={4} onChange={event => setIdea(event.target.value)} placeholder="你想做什么？写下题材、范围或需要保留的内容。" />
   {Array.from(fullIdea).length > 600 && <p role="alert">创作要求与材料合计超过 600 字，原输入已保留；请精简后再创建。</p>}
   <details className="skill-preparation"><summary>需要准备哪些材料<ChevronDown size={15} /></summary><dl className="skill-inputs">{guide.inputs.map(input => <div key={input.name}><dt>{input.name}<small>{input.required ? '必需' : '可选'}</small></dt><dd>{input.help}</dd><dd><textarea rows={2} maxLength={600} aria-label={`材料：${input.name}`} value={materials[input.name] ?? ''} placeholder={input.required ? '必需材料，填写后会随创作要求一起带入工程' : '可不填'} onChange={event => setMaterials(previous => ({ ...previous, [input.name]: event.target.value }))} /></dd></div>)}</dl></details>
   <button type="button" className="primary-button skill-use" disabled={using||!!creationUnavailable||missingRequired.length>0} onClick={() => { void use(); }}>{using ? '正在打开…' : integrated || productMethod ? '选择工程并使用' : recovering ? '查询原创建并打开' : '创建项目并使用'}</button>
   {recovering && <p className="skill-action-note">已保留原创建。再次操作会核对并打开原工程，不会重复创建。</p>}
    {missingRequired.length > 0 && <p role="status" className="skill-action-note">还缺必需材料：{missingRequired.join('、')}。填写后与创作要求一并带入工程。</p>}
   <p className="skill-action-note">{productMethod ? '选择已有工程，打开商品视觉包。核对原方法版本、商品原图与已确认资料；安装、背景生成、人工检查和打包分别明确操作。' : integrated ? '先选择工程，再明确生成待审文字方案。审阅后采用并保存；图片和视频仍通过原制作入口生成。' : skillUseNotice}</p>
   </div>
  </DialogContent>
 </Dialog>;
}
