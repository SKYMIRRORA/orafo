"use client";

import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import { useEditorDraft } from '@/lib/orafo/use-editor-draft';
import { useDraftPosition } from '@/lib/orafo/use-draft-position';
import { draftObject, draftString } from '@/lib/orafo/editor-draft';
import { parseDraftImageLink, type DraftImageLink } from '@/lib/orafo/home-creation-draft';
import { readDraftImage, saveDraftImage } from '@/lib/orafo/draft-images';
import { EditorDraftStatus } from './editor-draft-status';
import { FunctionHelp, useHelpPreservedOperation } from './function-help';
import { ArrowLeft, ArrowRight, Check, ImagePlus, LoaderCircle, X } from 'lucide-react';
import { CreativeToolDirectory, type ToolDirectoryNavigationRequest } from './creative-tool-directory';
import { LocalUtilityWorkbench } from './local-utility-workbench';
import { getLocalUtility, LOCAL_UTILITIES, type LocalUtility } from '@/lib/orafo/local-utility-catalog';
import { useSession } from './auth-gate';
import { connectionReceipts, getLocalTool, LOCAL_CONNECTION_TOOLS, LOCAL_TOOLS, localToolInput, localToolRatios, type LocalTool } from '@/lib/orafo/local-tool-catalog';
import { getCapabilities, type Capability } from '@/lib/orafo/runtime';
import { prepareReferenceImage } from '@/lib/orafo/images';
import { shownError } from '@/lib/orafo/shown-error';
import { api } from '@/lib/orafo/http';
import type { NewProjectInput } from '@/lib/orafo/store';
import type { Project } from '@/lib/studio';
import './local-tools.css';
import { getCreativeTool, getCreativeVideoCapabilities, type CreativeVideoCapabilities } from '@/lib/orafo/creative-tools';
import { animationError, type AnimationCapability } from '@/lib/orafo/layer-animation';

type LocalDirectoryEntry = LocalTool | LocalUtility;
const DIRECTORY_TOOLS: readonly LocalDirectoryEntry[] = [...LOCAL_TOOLS, ...LOCAL_UTILITIES];
function isDedicated(tool: LocalDirectoryEntry) { return !!getCreativeTool(tool.id) || tool.id === 'characters' || tool.id === 'ugc-lipsync' || tool.id === 'layer-animation'; }
function isUtility(tool: LocalDirectoryEntry): tool is LocalUtility { return 'mode' in tool && tool.mode === 'utility'; }
function readTool() { if (typeof window === 'undefined' || window.location.hash.slice(1).split('/')[0] !== 'tools') return undefined; const id = window.location.hash.slice(1).split('?')[0].split('/')[1] || ''; return getLocalTool(id) ?? getLocalUtility(id); }

export default function LocalTools({ onCreate, onProjects, navigationRequest, embedded = false, active = true, pane = 'tools', renderCreativeTool }: { onCreate: (input: NewProjectInput, isCurrent: () => boolean) => Promise<Project | undefined>; onProjects: () => void; navigationRequest?: ToolDirectoryNavigationRequest; embedded?: boolean; active?: boolean; pane?: 'tools' | 'connections'; renderCreativeTool?: (id:string)=>ReactNode }) {
  const { session } = useSession();
  const [selected, setSelected] = useState<LocalDirectoryEntry | undefined>(readTool);
  const [preparationTool, setPreparationTool] = useState<LocalTool | undefined>(() => { const tool = readTool(); return tool && !isUtility(tool) ? tool : undefined; });
  const [utilityTool, setUtilityTool] = useState<LocalUtility | undefined>(() => { const tool = readTool(); return tool && isUtility(tool) ? tool : undefined; });
  const lastHandledId = useRef('');
  const [capabilities, setCapabilities] = useState<Capability[]>();
  const [videoCapabilities, setVideoCapabilities] = useState<CreativeVideoCapabilities>();
  const [layerCapability, setLayerCapability] = useState<AnimationCapability | null>(null);
  const [error, setError] = useState('');
  const [refresh, setRefresh] = useState(0);
  const namespace = `${session.workspace.id}:${session.user.id}`;
  useEffect(() => {
    const read = () => {
      if (window.location.hash.slice(1).split('/')[0] !== 'tools') return;
      const tool = readTool(); setSelected(tool); if (tool) { if (isUtility(tool)) setUtilityTool(tool); else setPreparationTool(tool); }
    };
    read();
    window.addEventListener('hashchange', read); window.addEventListener('popstate', read);
    return () => { window.removeEventListener('hashchange', read); window.removeEventListener('popstate', read); };
  }, []);
  useEffect(() => {
    if (!navigationRequest?.id || lastHandledId.current === navigationRequest.id) return;
    lastHandledId.current = navigationRequest.id; setSelected(undefined);
  }, [navigationRequest?.id]);
  useEffect(() => {
    let active = true;
    setCapabilities(undefined); setVideoCapabilities(undefined); setLayerCapability(null); setError('');
    void getCreativeVideoCapabilities().then(value => { if (active) setVideoCapabilities(value); }).catch(cause => { if (active) setError(shownError(cause, '视频引擎状态暂时无法读取')); });
    void getCapabilities().then(value => { if (active) setCapabilities(value); }).catch(cause => { if (active) setError(shownError(cause, '本机服务能力暂时无法读取')); });
    void api.request<AnimationCapability>('GET', '/layer-animations/capabilities').then(value => { if (active) setLayerCapability(value); }).catch(cause => { if (active) setLayerCapability({ available: false, reason: animationError(cause), engine: '', execution: '', limits: { maxDurationTick: 0, maxPixels: 0, maxLayers: 0, maxTracks: 0, fps: [] } }); });
    return () => { active = false; };
  }, [namespace, refresh]);
  const choose = (tool?: LocalDirectoryEntry) => { if (tool?.disabledReason) return; history.pushState(null, '', tool ? `#tools/${tool.id}` : pane === 'connections' ? '#tools/connections' : '#tools'); window.dispatchEvent(new HashChangeEvent('hashchange')); setSelected(tool); if (tool) { if (isUtility(tool)) setUtilityTool(tool); else setPreparationTool(tool); } };
  return <div className={embedded ? 'local-tools crh-local-tools' : 'creative-tools-page ctd-host local-tools'}>
    <div hidden={!!selected}><CreativeToolDirectory tools={DIRECTORY_TOOLS.map(tool => tool.id === 'layer-animation' && layerCapability && !layerCapability.available ? { ...tool, disabledReason: layerCapability.reason || '图层动画引擎未就绪（需 migration ≥145）' } : tool)} active={!selected && active} embedded={embedded} activePane={embedded ? pane : undefined} connectionTools={LOCAL_CONNECTION_TOOLS} connectionCategory="服务与引擎" connectionIntro="查看本机模型配置与视频引擎的接入情况。" connectionNote="模型配置由本机服务返回。第三方插件 unsupported：不会从这里下载或安装，可在个人中心记下内置连接偏好。" engines={connectionReceipts(capabilities, videoCapabilities?.items)} engineError={error} capabilities={capabilities} onRefresh={() => setRefresh(value => value + 1)} onOpen={choose} navigationRequest={navigationRequest} /></div>
    {utilityTool && <div hidden={!selected || !isUtility(selected)}><button type="button" className="lt-back" onClick={() => choose()}><ArrowLeft size={15} />全部工具</button><div style={{display:'flex',justifyContent:'flex-end',marginBottom:12}}><FunctionHelp topic="local-utility" /></div><header className="lt-heading"><span>本机工具 · {utilityTool.englishName}</span><h1>{utilityTool.name}</h1><p>{utilityTool.summary}</p></header><LocalUtilityWorkbench key={`${namespace}:${utilityTool.id}`} tool={utilityTool} /></div>}
    {selected && isDedicated(selected) && renderCreativeTool?.(selected.id)}
    {preparationTool && !(selected && isDedicated(selected) && renderCreativeTool) && <div hidden={!selected || isUtility(selected)}><button type="button" className="lt-back" onClick={() => choose()}><ArrowLeft size={15} />全部工具</button><div style={{display:'flex',justifyContent:'flex-end',marginBottom:12}}><FunctionHelp topic="tool-preparation" /></div><header className="lt-heading"><span>{preparationTool.englishName}</span><h1>{preparationTool.name}</h1><p>{preparationTool.summary}</p></header><div className="lt-layout"><ToolPreparation key={`${namespace}:${preparationTool.id}`} tool={preparationTool} namespace={namespace} writable={session.role === 'owner' || session.role === 'editor'} onCreate={onCreate} onProjects={onProjects} /><aside className="lt-aside"><h2>接下来怎么做</h2><ol>{preparationTool.steps.map((step, index) => <li key={`${index}:${step}`}><span>{index + 1}</span>{step}</li>)}</ol><div className="lt-result"><Check size={16} /><div><strong>本次准备</strong><p>{preparationTool.result}</p></div></div><details className="lt-side-tip"><summary>后续步骤</summary><p className="lt-side-note">这里先保存材料并打开画布。生成、报价和采用在后续制作时逐项确认。</p></details></aside></div></div>}
  </div>;
}

function ToolPreparation({ tool, namespace, writable, onCreate, onProjects }: { tool: LocalTool; namespace: string; writable: boolean; onCreate: (input: NewProjectInput, isCurrent: () => boolean) => Promise<Project | undefined>; onProjects: () => void }) {
  type PreparationDraft = { title: string; prompt: string; ratio: string; style: string; cover: DraftImageLink | null; filename: string };
  const persistent = useEditorDraft<PreparationDraft>([namespace, 'tool-preparation', tool.id], value => {
    if (!draftObject(value) || !draftString(value.title, 60) || !draftString(value.prompt, 4000) || !localToolRatios(tool).includes(String(value.ratio)) || !draftString(value.style, 80) || !draftString(value.filename, 255)) return null;
    const cover = value.cover === null ? null : parseDraftImageLink(value.cover); if (value.cover !== null && !cover) return null;
    return { title: value.title, prompt: value.prompt, ratio: value.ratio as string, style: value.style, cover, filename: value.filename };
  });
  const initialPersistent = persistent.snapshot.value;
  const root = useRef<HTMLElement>(null);
  const positionError = useDraftPosition([namespace, 'tool-preparation', tool.id], root);
  const draftKey = `orafo:tool-preparation-draft:v1:${namespace}:${tool.id}`;
  const pendingKey = `orafo:tool-preparation-pending:v1:${namespace}:${tool.id}`;
  const [draft, setDraft] = useState(() => {
    if (initialPersistent) return { title: initialPersistent.title, prompt: initialPersistent.prompt, ratio: initialPersistent.ratio, style: initialPersistent.style };
    const initial = { title: '', prompt: '', ratio: tool.ratio, style: tool.style };
    try { const raw = localStorage.getItem(draftKey); if (raw && raw.length < 50000) { const value = JSON.parse(raw); if (typeof value.title === 'string' && value.title.length <= 60) initial.title = value.title; if (typeof value.prompt === 'string' && value.prompt.length <= 4000) initial.prompt = value.prompt; if (localToolRatios(tool).includes(value.ratio)) initial.ratio = value.ratio; if ([tool.style, '电影写实', '手绘动画', '3D 动画', '赛璐璐', '商业广告'].includes(value.style)) initial.style = value.style; } } catch { /* A damaged draft never authorizes a create request. */ }
    return initial;
  });
  const [cover, setCover] = useState(initialPersistent?.cover && 'path' in initialPersistent.cover ? initialPersistent.cover.path : '');
  const [coverLink, setCoverLink] = useState<DraftImageLink | null>(initialPersistent?.cover ?? null);
  const [filename, setFilename] = useState(initialPersistent?.filename ?? '');
  const [preparingImage, setPreparingImage] = useState(false);
  const [busy, setBusy] = useState(false);
  const [pending, setPending] = useState(() => { try { return !!localStorage.getItem(pendingKey); } catch { return true; } });
  const [error, setError] = useState('');
  const [draftWarning, setDraftWarning] = useState('');
  const locked = useRef(false);
  const imageVersion = useRef(0);
  const alive = useRef(true);
  const upload = useRef<HTMLInputElement>(null);
  useEffect(() => { alive.current = true; }, []);
  useHelpPreservedOperation(() => { alive.current = false; imageVersion.current += 1; });
  const firstSave = useRef(true);
  useLayoutEffect(() => { if (firstSave.current) { firstSave.current = false; if (initialPersistent || !draft.title && !draft.prompt) return; } if (writable) persistent.client.setValue({ ...draft, cover: coverLink, filename }); }, [draft, coverLink, filename, writable, persistent.client]);
  useEffect(() => { let active = true; const turn = imageVersion.current, current = () => active && turn === imageVersion.current; const link = initialPersistent?.cover; if (link && 'id' in link) void readDraftImage(namespace, link.id).then(image => { if (current()) { if (image) setCover(image); else setDraftWarning('参考图片未找到，请重新选择；文字草稿已保留。'); } }).catch(() => { if (current()) setDraftWarning('参考图片暂时无法读取，请重新选择原文件。'); }); else if (link && 'missing' in link) setDraftWarning('参考图片尚未保存，请重新选择原文件。'); return () => { active = false; }; }, []);
  const restoreDraft = async (id: string) => {
    persistent.client.restore(id); const value = persistent.client.getSnapshot().value; if (!value) return; const turn = ++imageVersion.current;
    setDraft({ title: value.title, prompt: value.prompt, ratio: value.ratio, style: value.style }); setCoverLink(value.cover); setFilename(value.filename); setCover('');
    if (value.cover && 'id' in value.cover) try { const image = await readDraftImage(namespace, value.cover.id); if (alive.current && turn === imageVersion.current) { setCover(image ?? ''); if (!image) setDraftWarning('参考图片未找到，请重新选择原文件。'); } } catch { if (alive.current && turn === imageVersion.current) setDraftWarning('参考图片暂时无法读取，请重新选择原文件。'); }
    else if (value.cover && 'path' in value.cover) setCover(value.cover.path);
  };
  const update = (key: keyof typeof draft, value: string) => setDraft(previous => ({ ...previous, [key]: value }));
  async function chooseImage(file?: File) {
    if (!file) return;
    const turn = ++imageVersion.current; setPreparingImage(true); setError('');
    try {
      const prepared = await prepareReferenceImage(file);
      const data = await new Promise<string>((resolve, reject) => { const reader = new FileReader(); reader.onload = () => typeof reader.result === 'string' ? resolve(reader.result) : reject(new Error('图片暂时无法读取')); reader.onerror = () => reject(new Error('图片暂时无法读取')); reader.readAsDataURL(prepared); });
      let id: string | undefined;
      try { id = await saveDraftImage(namespace, data); } catch { if (alive.current && turn === imageVersion.current) setDraftWarning('参考图片尚未保存到本机，请保留原文件。'); }
      if (alive.current && turn === imageVersion.current) { setCover(data); setCoverLink(id ? { id } : { missing: true }); setFilename(file.name); if (id) setDraftWarning(''); }
    } catch (cause) { if (alive.current && turn === imageVersion.current) setError(shownError(cause, '请选择支持的参考图片')); }
    finally { if (alive.current && turn === imageVersion.current) setPreparingImage(false); }
  }
  async function prepare() {
    if (locked.current || pending || !writable || preparingImage || tool.disabledReason) return;
    let marker = '';
    try {
      const input = localToolInput(tool, { ...draft, cover });
      if (localStorage.getItem(pendingKey)) { setPending(true); return; }
      marker = JSON.stringify({ startedAt: new Date().toISOString(), token: crypto.randomUUID() });
      localStorage.setItem(pendingKey, marker);
      locked.current = true; setBusy(true); setPending(true); setError('');
      const project = await onCreate(input, () => alive.current);
      if (!project) { if (alive.current) setError('创建结果尚未确认，先到项目列表核对。此页不会重复提交。'); return; }
      if (localStorage.getItem(pendingKey) === marker) localStorage.removeItem(pendingKey);
    } catch (cause) { if (alive.current) setError(shownError(cause, marker ? '创建结果尚未确认，请到项目列表核对。' : '请检查材料后继续')); }
    finally { if (alive.current) { setBusy(false); if (!marker) locked.current = false; } }
  }
  return <section ref={root} data-draft-scroll="preparation-panel" className="lt-preparation" aria-label={`${tool.name}创作材料`}>
    <EditorDraftStatus snapshot={persistent.snapshot} onRestore={id => { void restoreDraft(id); }} />
    {positionError && <p role="alert">{positionError}</p>}
    <form onSubmit={event => { event.preventDefault(); void prepare(); }}><fieldset disabled={busy || pending || !writable || !!tool.disabledReason}>
      <label>作品名称<input data-draft-field="preparation-title" autoFocus value={draft.title} onChange={event => update('title', event.target.value)} required maxLength={60} placeholder={`给${tool.name}作品取个名字`} /></label>
      <label>创作要求<textarea data-draft-field="preparation-prompt" value={draft.prompt} onChange={event => update('prompt', event.target.value)} required maxLength={4000} rows={7} placeholder={tool.promptHint} /><span className="lt-field-hint">{draft.prompt.length} / 4000</span></label>
      {tool.needsReference && <div className="lt-reference"><span>参考图片</span><input ref={upload} type="file" accept="image/png,image/jpeg,image/webp,image/avif" hidden onChange={event => { void chooseImage(event.target.files?.[0]); event.target.value = ''; }} />{cover ? <div className="lt-reference-preview"><img src={cover} alt="准备上传到工程的参考图" /><span>{filename}</span><button type="button" aria-label="移除参考图片" onClick={() => { imageVersion.current += 1; setCover('');setCoverLink(null); setFilename(''); setPreparingImage(false); }}><X size={15} /></button></div> : <button type="button" className="lt-upload" disabled={preparingImage} onClick={() => upload.current?.click()}>{preparingImage ? <LoaderCircle size={23} className="lt-spin" /> : <ImagePlus size={25} />}<strong>{preparingImage ? '正在读取图片' : '选择参考图片'}</strong><span>上传到工程后，可在画布核对参考图。</span></button>}</div>}
      <div className="lt-options"><label>画面比例<select value={draft.ratio} onChange={event => update('ratio', event.target.value)}>{localToolRatios(tool).map(ratio => <option key={ratio}>{ratio}</option>)}</select></label><label>视觉风格<select value={draft.style} onChange={event => update('style', event.target.value)}>{[...new Set([tool.style, '电影写实', '手绘动画', '3D 动画', '赛璐璐', '商业广告'])].map(style => <option key={style}>{style}</option>)}</select></label></div>
    </fieldset>
    {tool.disabledReason && <p className="lt-notice">{tool.disabledReason}</p>}{!writable && <p className="lt-notice">当前账号可以浏览工具，创建工程需要工作室编辑权限。</p>}
    {pending && !busy && <p className="lt-notice">上次创建结果尚未核对。<button type="button" onClick={onProjects}>到项目列表查看</button></p>}{draftWarning && <p className="lt-notice">{draftWarning}</p>}{error && <p className="lt-error" role="alert">{error}</p>}
    <footer className="lt-form-footer"><p>先创建工程，再进入画布制作。此步不调用模型。</p><button type="submit" disabled={!writable || busy || pending || preparingImage || !!tool.disabledReason || !draft.title.trim() || !draft.prompt.trim() || (tool.needsReference && !cover)}>{busy ? <LoaderCircle size={16} className="lt-spin" /> : null}{busy ? '正在准备工程' : '准备工程并打开画布'}{!busy && <ArrowRight size={16} />}</button></footer>
    </form>
  </section>;
}
