"use client";

import { useEffect, useRef, useState } from 'react';
import { ArrowLeft, ArrowUpRight, Check, Clapperboard, Image, LoaderCircle, Mic, RefreshCw, ScanLine, Users, Video } from 'lucide-react';
import { useSession } from './auth-gate';
import { FunctionHelp } from './function-help';
import { CREATIVE_TOOLS, CreativeToolNotSubmittedError, buildCreativeToolPlan, claimCreativeToolOperation, releaseCreativeToolOperation, createCreativeToolRequest, creativeToolCapabilityGaps, getCreativeTool, getCreativeVideoCapabilities, isProjectCreativeTool, prepareCreativeToolProject, readCreativeToolProject, type CreativeToolId, type CreativeToolInput, type CreativeToolPreparationRequest, type CreativeToolReceipt, type CreativeVideoCapabilities } from '@/lib/orafo/creative-tools';
import { getSnapshot } from '@/lib/orafo/projects';
import { shownError } from '@/lib/orafo/shown-error';
import type { Project } from '@/lib/studio';
import type { Snapshot } from '@/lib/orafo/types';
import type { Capability } from '@/lib/orafo/runtime';
import { CreativeVideoForm } from './creative-video-form';
import { CreativeToolImage } from './creative-tool-image';
import { CharacterIdentityPanel } from './character-identity-panel';
import { UgcLipsyncForm } from './ugc-lipsync-form';
import { getUgcLipsyncCapabilities, type UgcLipsyncCapabilities } from '@/lib/orafo/ugc-lipsync';
import { externalCapabilityUnavailableNote } from '@/lib/orafo/external-capability-gates';
import { CreativeMediaPreview } from './creative-media-review';
import './creative-tools.css';
import LayerAnimationWorkbench from './layer-animation-workbench';

const groups = [{ id: 'animation', name: '动画与人物', Icon: Image }, { id: 'marketing', name: '内容与营销', Icon: Clapperboard }, { id: 'video', name: '视频增强', Icon: ScanLine }] as const;
type CreativeToolPage = CreativeToolId | 'characters' | 'ugc-lipsync' | 'layer-animation';
const readToolLocation = (): { selected: CreativeToolPage | null; projectId?: string } => {
  const [path, query] = location.hash.slice(1).split('?');
  const value = path.split('/')[1];
  const selected = value === 'characters' || value === 'ugc-lipsync' || value === 'layer-animation' ? value : getCreativeTool(value ?? '')?.id ?? null;
  const projectId = new URLSearchParams(query).get('project') ?? '';
  return { selected, projectId: /^[a-f0-9-]{36}$/i.test(projectId) ? projectId : undefined };
};

export default function CreativeTools({ projects, capabilities, onOpenProject, onAssets }: { projects: Project[]; capabilities?: Capability[]; onOpenProject: (id: string) => void; onAssets: () => void }) {
  const { session } = useSession();
  const [toolLocation, setToolLocation] = useState(readToolLocation);
  const { selected, projectId: initialProjectId } = toolLocation;
  const [videoCapabilities, setVideoCapabilities] = useState<CreativeVideoCapabilities>();
  const [capabilityError, setCapabilityError] = useState('');
  const [refresh, setRefresh] = useState(0);
  const [lipsyncCapabilities, setLipsyncCapabilities] = useState<UgcLipsyncCapabilities>();
  const [lipsyncCapabilityError, setLipsyncCapabilityError] = useState('');
  const [lipsyncRefresh, setLipsyncRefresh] = useState(0);
  const namespace = `${session.workspace.id}:${session.user.id}`;
  const writable = session.role === 'owner' || session.role === 'editor';
  useEffect(() => { const read = () => setToolLocation(readToolLocation()); window.addEventListener('hashchange', read); window.addEventListener('popstate', read); return () => { window.removeEventListener('hashchange', read); window.removeEventListener('popstate', read); }; }, []);
  useEffect(() => {
    let live = true;
    setCapabilityError('');
    void getCreativeVideoCapabilities().then(value => { if (live) setVideoCapabilities(value); }).catch(error => { if (live) setCapabilityError(shownError(error, '视频处理服务暂时不可读取')); });
    return () => { live = false; };
  }, [namespace, refresh]);
  useEffect(() => {
    if (selected !== 'ugc-lipsync') return;
    let live = true;
    setLipsyncCapabilities(undefined); setLipsyncCapabilityError('');
    void getUgcLipsyncCapabilities().then(value => { if (live) setLipsyncCapabilities(value); }).catch(error => { if (live) setLipsyncCapabilityError(shownError(error, '口型服务暂时不可读取')); });
    return () => { live = false; };
  }, [namespace, selected, lipsyncRefresh]);
  const choose = (id: CreativeToolPage | null, projectId?: string) => {
    history.pushState(null, '', id ? `#tools/${id}${projectId ? `?project=${encodeURIComponent(projectId)}` : ''}` : '#tools');
    setToolLocation({ selected: id, projectId });
    window.dispatchEvent(new HashChangeEvent('hashchange'));
  };
  const support = selected === 'layer-animation' ? { name: '画板分层关键帧动画', summary: '为原画板的图层设置关键帧，预览后本地渲染视频候选。', steps: ['读取完整原画板与服务端版本摘要','逐层设置线性关键帧并预览','冻结原任务并明确开始本地渲染','查看视频候选，保留原稿并人工采用'] } : selected === 'characters' ? { name: '长期人物', summary: '把核对过的人物基准保存下来，为每个工程固定使用的版本。', steps: ['选择基准原图与人物识别点', '人工核对并保存人物版本', '为工程人物固定版本', '生成后逐张检查，确认后再采用'] } : selected === 'ugc-lipsync' ? { name: 'UGC 口型同步', summary: '选择同一工程的真实视频和声音，检查材料后处理人物口型。', steps: ['选择同工程原视频与音频', '检查双来源与处理范围', '明确开始并保留原任务', '预览新候选，核对口型后再采用'] } : undefined;
  const tool = selected && !support ? getCreativeTool(selected) : undefined;
  return <div className="creative-workflow-page">
    {!tool && !support ? <>
      <div className="ct-intro"><h1>把想法，做成作品。</h1><p>从人物和故事开始，或继续处理已有的视频。</p></div>
      <div className="ct-directory">{groups.map(({ id, name, Icon }) => <section key={id} aria-labelledby={`ct-group-${id}`}><h2 id={`ct-group-${id}`}><Icon size={18} />{name}</h2><div>{CREATIVE_TOOLS.filter(item => item.group === id).map(item => {
        const video = videoCapabilities?.items.find(capability => capability.id === item.id);
        const gaps = id === 'video' ? [] : creativeToolCapabilityGaps(item, capabilities);
        const gapNote = id === 'video' ? (video ? video.available ? '本地引擎已就绪' : video.reason : capabilityError ? '服务待连接' : '正在检查引擎') : (gaps.length ? `待配置：${gaps.slice(0, 2).join('、')}${gaps.length > 2 ? '等' : ''}` : '模型已具备');
        return <button type="button" key={item.id} className="ct-tool" onClick={() => choose(item.id)}><span><strong>{item.name}</strong><small>{item.englishName}</small><p>{item.summary}</p><em>{gapNote}</em></span><ArrowUpRight size={17} /></button>;
      })}</div></section>)}</div>
      <section className="ct-support-tools" aria-label="人物与动画"><button type="button" onClick={() => choose('characters')}><Users size={19} /><span><strong>长期人物</strong><small>保存基准版本，在不同作品中复用。</small></span><ArrowUpRight size={17} /></button><button type="button" onClick={() => choose('ugc-lipsync')}><Mic size={19} /><span><strong>UGC 口型同步</strong><small>用已有视频与声音制作对嘴候选；需 GPU 主机，本仓不假称已就绪。</small></span><ArrowUpRight size={17} /></button><button type="button" onClick={() => choose('layer-animation')}><Clapperboard size={19}/><span><strong>画板分层关键帧动画</strong><small>预览图层运动，本地导出视频候选。</small></span><ArrowUpRight size={17}/></button><p className="ct-note" role="note">{externalCapabilityUnavailableNote('musetalk-gpu')}</p></section>
    </> : <>
      <button type="button" className="ct-back" onClick={() => choose(null)}><ArrowLeft size={15} />全部工具</button>
      <div className="ct-tool-heading">{tool && <small>{tool.englishName}</small>}<h1>{support?.name ?? tool!.name}</h1><p>{support?.summary ?? tool!.summary}</p>{selected === 'ugc-lipsync' && <p className="ct-note" role="note">{lipsyncCapabilityError ? lipsyncCapabilityError : lipsyncCapabilities ? (lipsyncCapabilities.available ? '口型引擎回报已就绪；仍须核对原视频与声音后才能开始。' : externalCapabilityUnavailableNote('musetalk-gpu')) : '正在核对口型引擎…'}</p>}</div>
      <div className="ct-workspace"><section className="ct-form-region" aria-label={`${support?.name ?? tool!.name}制作材料`}>
        {tool && isProjectCreativeTool(tool.id) && <FunctionHelp topic="tool-preparation" />}
        {selected === 'layer-animation' ? <LayerAnimationWorkbench key={namespace}/> : selected === 'characters' ? <CharacterIdentityPanel key={`${namespace}:${initialProjectId ?? ''}`} namespace={namespace} projects={projects} writable={writable} initialProjectId={initialProjectId} onOpenProject={onOpenProject} onAssets={onAssets} /> : selected === 'ugc-lipsync' ? <UgcLipsyncForm key={`${namespace}:${initialProjectId ?? ''}`} namespace={namespace} projects={projects} writable={writable} initialProjectId={initialProjectId} capabilities={lipsyncCapabilities} capabilityError={lipsyncCapabilityError} onRefreshCapabilities={() => setLipsyncRefresh(value => value + 1)} onOpenProject={onOpenProject} onAssets={onAssets} /> : tool && (isProjectCreativeTool(tool.id) ? <CreativeProjectForm key={`${namespace}:${tool.id}`} id={tool.id} namespace={namespace} projects={projects} writable={writable} capabilities={capabilities} onSupport={choose} onOpenProject={onOpenProject} onAssets={onAssets} /> : <CreativeVideoForm key={`${namespace}:${tool.id}`} id={tool.id} namespace={namespace} projects={projects} writable={writable} capabilities={videoCapabilities} capabilityError={capabilityError} onRefreshCapabilities={() => setRefresh(value => value + 1)} onOpenProject={onOpenProject} onAssets={onAssets} />)}
      </section><aside className="ct-process"><h2>制作过程</h2><ol>{(support?.steps ?? tool!.steps).map(step => <li key={step}>{step}</li>)}</ol>{tool && <details><summary>制作说明</summary>{tool.boundaries.map(text => <p key={text}>{text}</p>)}</details>}</aside></div>
    </>}
  </div>;
}

export function CreativeSourcePicker({ projects, kind, projectId, assetId, disabled, onChange, onAssets }: { projects: Project[]; kind: 'image' | 'video'; projectId: string; assetId: string; disabled?: boolean; onChange: (value: { projectId: string; assetId: string; snapshot?: Snapshot; entityId?: string }) => void; onAssets: () => void }) {
  const [snapshot, setSnapshot] = useState<Snapshot>();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [version, setVersion] = useState(0);
  const change = useRef(onChange); change.current = onChange;
  useEffect(() => {
    let live = true;
    setSnapshot(undefined); setError('');
    if (!projectId) return;
    setLoading(true);
    void getSnapshot(projectId).then(value => {
      if (!live) return;
      setSnapshot(value);
      const take = value.takes.find(item => item.assetId === assetId);
      change.current({ projectId, assetId, snapshot: value, entityId: take?.entityId });
    }).catch(cause => { if (live) setError(shownError(cause, '无法读取工程素材')); }).finally(() => { if (live) setLoading(false); });
    return () => { live = false; };
  }, [projectId, version]);
  const selectedSource = snapshot?.assets.find(asset => asset.id === assetId);
  const assets = snapshot?.assets.filter(asset => (kind === 'image' ? ['image/png', 'image/jpeg'].includes(asset.mimeType ?? '') && (!(asset as { size?: number }).size || (asset as { size?: number }).size! <= 10000000) : asset.mimeType?.startsWith('video/')) && snapshot.takes.some(take => take.assetId === asset.id)) ?? [];
  const selectedAsset = assets.find(asset => asset.id === assetId);
  return <fieldset className="ct-source" disabled={disabled}><legend>选择{kind === 'image' ? '原图' : '视频'}</legend><label>所属工程<select required value={projectId} onChange={event => { setSnapshot(undefined); onChange({ projectId: event.target.value, assetId: '' }); }}><option value="">选择已有工程</option>{projects.map(project => <option key={project.id} value={project.id}>{project.title}</option>)}</select></label>
    <label>{kind === 'image' ? '图片原件' : '视频原件'}<select required value={assetId} disabled={!snapshot || loading || disabled} onChange={event => { const next = event.target.value; onChange({ projectId, assetId: next, snapshot, entityId: snapshot?.takes.find(take => take.assetId === next)?.entityId }); }}><option value="">{loading ? '正在读取素材…' : `选择${kind === 'image' ? '图片' : '视频'}原件`}</option>{assets.map(asset => <option key={asset.id} value={asset.id}>{asset.name || (kind === 'image' ? '图片原件' : '视频原件')} · {asset.id.slice(-8)}{asset.width && asset.height ? ` · ${asset.width} × ${asset.height}` : ''}</option>)}</select></label>
    {selectedAsset && <CreativeMediaPreview key={`${projectId}:${selectedAsset.id}`} asset={selectedAsset} kind={kind} label={kind === 'image' ? '选中原图预览' : '选中原视频预览'} />}
    {selectedSource && <section className="ct-selected-source" aria-label="选中的原件"><strong>{selectedSource.name || '未命名原件'}</strong><p>{selectedSource.mimeType || '格式未记录'} · {selectedSource.width && selectedSource.height ? selectedSource.width+' × '+selectedSource.height : '尺寸未记录'} · {selectedSource.durationMs ? (selectedSource.durationMs/1000).toFixed(2)+'秒' : kind==='video'?'时长未记录':''}</p><code>{selectedSource.id}</code>{kind==='image'?<img src={'/api/v1/assets/'+encodeURIComponent(selectedSource.id)+'/file'} alt="选中的参考原图" />:<video controls playsInline preload="metadata" src={'/api/v1/assets/'+encodeURIComponent(selectedSource.id)+'/file'} aria-label="选中的原视频" />}</section>}
    {error && <p role="alert" className="ct-error">{error}<button type="button" onClick={() => setVersion(value => value + 1)}>重新读取</button></p>}
    {kind === 'image' && <p>参考原图支持 10 MB 以内的 PNG 或 JPEG。</p>}
    {projectId && !loading && snapshot && !assets.length && <p>这个工程还没有符合处理条件的{kind === 'image' ? '图片' : '视频'}原件。<button type="button" onClick={onAssets}>去资产页上传</button></p>}
  </fieldset>;
}

function CreativeProjectForm({ id, namespace, projects, writable, capabilities, onSupport, onOpenProject, onAssets }: { id: CreativeToolId; namespace: string; projects: Project[]; writable: boolean; capabilities?: Capability[]; onSupport: (page: 'characters' | 'ugc-lipsync', projectId: string) => void; onOpenProject: (id: string) => void; onAssets: () => void }) {
  const tool = getCreativeTool(id)!;
  const draftKey = `orafo:creative-tools-draft:v1:${namespace}:${id}`;
  const [values, setValues] = useState<CreativeToolInput>(() => {
    const initial: CreativeToolInput = { profile: id, ratio: tool.defaultRatio as CreativeToolInput['ratio'], style: tool.defaultStyle as CreativeToolInput['style'], durationSeconds: tool.defaultDuration };
    try {
      const raw = localStorage.getItem(draftKey);
      if (!raw || raw.length > 100000) return initial;
      const saved = JSON.parse(raw) as Record<string, unknown>;
      if (saved.profile !== id) return initial;
      for (const key of ['title', 'prompt', 'script', 'subject', 'product', 'audience', 'sellingPoints', 'callToAction'] as const) if (typeof saved[key] === 'string') initial[key] = saved[key] as string;
      if (['16:9', '9:16', '1:1', '4:3', '3:4'].includes(String(saved.ratio))) initial.ratio = saved.ratio as CreativeToolInput['ratio'];
      if (['电影写实', '手绘动画', '3D 动画', '超现实', '商业广告', '吉卜力', '水墨国风', '赛璐璐', '粘土定格', '像素游戏'].includes(String(saved.style))) initial.style = saved.style as CreativeToolInput['style'];
      if ([30, 60, 90].includes(Number(saved.durationSeconds))) initial.durationSeconds = Number(saved.durationSeconds) as 30 | 60 | 90;
      return initial;
    } catch { return initial; }
  });
  const [pending, setPending] = useState<CreativeToolPreparationRequest>();
  const [receipt, setReceipt] = useState<CreativeToolReceipt>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [blocked, setBlocked] = useState(false);
  const capabilityGaps = creativeToolCapabilityGaps(tool, capabilities);
  const capabilityBlocked = capabilityGaps.length > 0;
  const lock = useRef(false);
  const mounted = useRef(true);
  const storageKey = `orafo:creative-tools:v1:${namespace}:${id}`;
  useEffect(() => {
    if (!writable || pending) return;
    try { localStorage.setItem(draftKey, JSON.stringify(values)); }
    catch { setError('本浏览器无法保存草稿；请保留原文，检查浏览器存储后再准备工程。'); }
  }, [values, draftKey, writable, pending]);
  useEffect(() => {
    mounted.current = true;
    try {
      const raw = localStorage.getItem(storageKey);
      if (raw) {
        const stored = JSON.parse(raw) as CreativeToolPreparationRequest;
        const { operationId, ...input } = stored;
        const checked = createCreativeToolRequest(input, operationId);
        if (checked.profile !== id) throw new Error('保存的工具与当前工具不一致，请保留记录并检查。');
        const { operationId: _operationId, ...restored } = checked;
        setPending(checked); setValues(restored); setBusy(true); lock.current = true;
        void readCreativeToolProject(checked).then(value => { if (mounted.current) setReceipt(value); }).catch(cause => { if (mounted.current) setError(shownError(cause, '原操作还没有确认，请读取原回执。')); }).finally(() => { if (mounted.current) { setBusy(false); lock.current = false; } });
      }
    } catch (cause) { setBlocked(true); setError(shownError(cause, '无法读取本浏览器的原请求，暂不能创建。')); }
    return () => { mounted.current = false; };
  }, [storageKey, id]);
  const update = (key: string, value: string) => setValues(previous => ({ ...previous, [key]: value }));
  async function prepare() {
    if (!writable || lock.current || pending || blocked || capabilityBlocked) return;
    lock.current = true; setBusy(true); setError('');
    try {
      const request = createCreativeToolRequest(buildCreativeToolPlan(values), crypto.randomUUID());
      await claimCreativeToolOperation(storageKey, request);
      if (!mounted.current) { await releaseCreativeToolOperation(storageKey, request.operationId); return; }
      setPending(request);
      const value = await prepareCreativeToolProject(request);
      if (mounted.current) setReceipt(value);
    } catch (cause) {
      if (cause instanceof CreativeToolNotSubmittedError && await releaseCreativeToolOperation(storageKey, cause.operationId)) setPending(undefined);
      if (mounted.current) setError(shownError(cause, '工程准备未完成，请核对原请求。'));
    }
    finally { if (mounted.current) { setBusy(false); lock.current = false; } }
  }
  async function recover() {
    if (!pending || lock.current) return;
    lock.current = true; setBusy(true); setError('');
    try { const value = await readCreativeToolProject(pending); if (mounted.current) setReceipt(value); }
    catch (cause) { if (mounted.current) setError(shownError(cause, '原操作还没有确认，请保留原请求。')); }
    finally { if (mounted.current) { setBusy(false); lock.current = false; } }
  }
  async function newWork() {
    if (!receipt || busy) return;
    try {
      if (!pending || !await releaseCreativeToolOperation(storageKey, pending.operationId)) throw new Error('另一个窗口已更新原操作，请刷新核对。');
      setPending(undefined); setReceipt(undefined); setError('');
    } catch (cause) { setError(shownError(cause, '原操作记录暂时无法清理')); }
  }
  return <>
    {receipt ? <div className="ct-receipt"><div className="ct-receipt-title"><Check size={20} /><h2>{receipt.state === 'prepared' ? '制作工程已准备' : '工程已建，材料准备未完成'}</h2></div><p>{receipt.state === 'prepared' ? '材料已保存。继续在原工程里审阅和制作。' : '原工程已保留，可以打开检查或继续准备原工程。'}</p><ul>{receipt.steps.map(step => <li key={step.id}><span>{step.label}</span><small>{step.reason || (step.status === 'ready' ? '已准备' : step.status === 'blocked' ? '待补材料' : '待制作')}</small></li>)}</ul>
      {receipt.state === 'prepared' && (id === 'chibi-maker' || id === 'image-to-anime') && <CreativeToolImage key={receipt.operationId} receipt={receipt} namespace={namespace} capabilities={capabilities} writable={writable} />}
      {receipt.state === 'prepared' && (id === 'ugc-video' || id === 'ai-influencer') && <div className="ct-next-production"><h3>继续制作人物</h3><p>固定工程使用的人物版本；视频和声音准备好后可进入口型处理。</p><div className="ct-actions"><button type="button" className="secondary-button" onClick={() => onSupport('characters', receipt.projectId)}>固定人物版本</button><button type="button" className="secondary-button" onClick={() => onSupport('ugc-lipsync', receipt.projectId)}>处理人物口型</button></div></div>}
      <div className="ct-actions"><button type="button" className="primary-button" onClick={() => onOpenProject(receipt.projectId)}>打开工程继续制作<ArrowUpRight size={15} /></button>{receipt.state === 'requires_input' ? <button type="button" className="secondary-button" disabled={busy || !writable} onClick={async () => { if (!pending || lock.current) return; lock.current = true; setBusy(true); setError(''); try { const value = await prepareCreativeToolProject(pending); if (mounted.current) setReceipt(value); } catch (cause) { if (mounted.current) setError(shownError(cause, '原工程准备尚未完成')); } finally { if (mounted.current) { lock.current = false; setBusy(false); } } }}>继续准备原工程</button> : <button type="button" className="ct-text-button" disabled={busy} onClick={() => { void newWork(); }}>再做一份</button>}</div></div> : <form onSubmit={event => { event.preventDefault(); void prepare(); }}>{(() => { const gaps = creativeToolCapabilityGaps(tool, capabilities); return gaps.length ? <p className="ct-capability-gap" role="status">本机还缺这些能力：{gaps.join('、')}。仍可只建空工程，生成时需先在个人中心配置对应模型。</p> : null; })()}
      <fieldset disabled={busy || !!pending || !writable || blocked || capabilityBlocked} className="ct-inputs"><label>作品名称<input value={values.title ?? ''} maxLength={60} placeholder={`${tool.name}作品`} onChange={event => update('title', event.target.value)} /></label>
        {tool.fields.map(field => field.kind === 'asset' ? <CreativeSourcePicker key={field.key} projects={projects} kind="image" projectId={values.sourceProjectId ?? ''} assetId={values.referenceAssetId ?? ''} onChange={value => setValues(previous => ({ ...previous, sourceProjectId: value.projectId || undefined, sourceBranchId: value.snapshot?.project.branchId, sourceEntityId: value.entityId, referenceAssetId: value.assetId || undefined }))} onAssets={onAssets} /> : <label key={field.key}>{field.label}{field.required && <span className="ct-required">必填</span>}<textarea rows={field.kind === 'script' ? 12 : field.key === 'prompt' ? 5 : 3} value={values[field.key] ?? ''} required={field.required} maxLength={field.maxLength} placeholder={field.placeholder} onChange={event => update(field.key, event.target.value)} />{field.kind === 'script' && <small>原文单独保存，制作要求不会写进剧本正文。</small>}</label>)}
        <div className="ct-columns"><label>画幅<select value={values.ratio} onChange={event => update('ratio', event.target.value)}>{['16:9', '9:16', '1:1', '4:3', '3:4'].map(ratio => <option key={ratio}>{ratio}</option>)}</select></label><label>风格<select value={values.style} onChange={event => update('style', event.target.value)}>{['电影写实', '手绘动画', '3D 动画', '超现实', '商业广告', '吉卜力', '水墨国风', '赛璐璐', '粘土定格', '像素游戏'].map(style => <option key={style}>{style}</option>)}</select></label>{id !== 'chibi-maker' && id !== 'image-to-anime' && <label>目标时长<select value={values.durationSeconds} onChange={event => setValues(previous => ({ ...previous, durationSeconds: Number(event.target.value) as 30 | 60 | 90 }))}>{[30, 60, 90].map(duration => <option key={duration} value={duration}>{duration} 秒</option>)}</select></label>}</div>
      </fieldset>
      {!pending && <><p className="ct-note">{capabilityBlocked ? `当前缺少可用能力：${capabilityGaps.join("、")}。请到模型管理配置后再准备工程。` : "先保存材料并准备工程；生成时再确认模型和费用。"}</p><button className="primary-button" disabled={busy || !writable || blocked || capabilityBlocked} type="submit">{busy ? <LoaderCircle className="ct-spin" size={16} /> : <Clapperboard size={16} />}准备制作工程</button></>}
    </form>}
    {pending && !receipt && <div className="ct-pending"><p>原请求已保留。读取回执可以找回工程。</p><button type="button" className="secondary-button" disabled={busy} onClick={() => { void recover(); }}><RefreshCw size={15} />{busy ? '读取中…' : '读取原回执'}</button><small>操作 {pending.operationId}</small></div>}
    {!writable && <p className="ct-note">当前账户只有查看权限，请让工作室所有者或编辑准备制作。</p>}
    {error && <p role="alert" className="ct-error">{error}</p>}
  </>;
}
