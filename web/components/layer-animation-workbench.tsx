import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { useSession } from './auth-gate';
import { api } from '@/lib/orafo/http';
import { listProjectRows } from '@/lib/orafo/projects';
import type { ProjectRow } from '@/lib/orafo/types';
import { AnimationNotSubmittedError, animationError, buildAnimationRequest, executeLayerAnimation, parseAnimationIntent, prepareLayerAnimation, readLayerAnimation, retainAnimationReceipt, sampleAnimationFrame, type AnimationCapability, type AnimationDesign, type AnimationIntent, type AnimationTrack, type LayerAnimationRun } from '@/lib/orafo/layer-animation';
import { animationAdoptBlockedReason, animationIntentNeedsAbandon, animationLimitsForUi, animationPrepareBlockedReason, capabilityAuthoringGate, designsListEmptyNotice, projectsListEmptyNotice, readAnimationAuthoringPrefs, shouldArchiveUnreadDraftHistory, writeAnimationAuthoringPrefs, type CapabilityLoadState, type DesignsLoadState, type ProjectsLoadState } from '@/lib/orafo/layer-animation-ui';
import './layer-animation-workbench.css';
import { getSessionScope, onSessionScope } from '@/lib/orafo/session-scope';

const subscribeAnimationSession = (listener: () => void) => onSessionScope(() => listener());

function FramePreview({ design }: { design: NonNullable<AnimationDesign['document']> }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const imageCache = useRef(new Map<string, Promise<HTMLImageElement>>());
  const [error, setError] = useState('');
  const [readVersion, setReadVersion] = useState(0);
  useEffect(() => {
    let active = true; setError('');
    const node = canvas.current; if (!node) return;
    // Clear the previous source before any asynchronous protected image load.
    const initialContext = node.getContext('2d');
    initialContext?.clearRect(0, 0, node.width, node.height);
    void (async () => {
      const images = new Map<string, HTMLImageElement>();
      for (const layer of design.elements) if (layer.type === 'image' && !layer.hidden) {
        if (!layer.assetId || layer.url !== `/api/v1/assets/${layer.assetId}/file`) throw new Error('画板原图地址与当前素材不一致。');
        let promise = imageCache.current.get(layer.url);
        if (!promise) { const img = new Image(); img.src = layer.url; promise = img.decode().then(() => img); imageCache.current.set(layer.url, promise); }
        images.set(layer.id, await promise);
      }
      if (!active || canvas.current !== node) return;
      const ctx = node.getContext('2d'); if (!ctx) throw new Error('当前浏览器无法预览画板。');
      ctx.clearRect(0, 0, design.width, design.height); ctx.fillStyle = design.background; ctx.fillRect(0, 0, design.width, design.height);
      for (const layer of design.elements) {
        if (layer.hidden) continue;
        ctx.save(); ctx.globalAlpha = layer.opacity; ctx.translate(layer.x + layer.width / 2, layer.y + layer.height / 2); ctx.rotate(layer.rotation * Math.PI / 180); ctx.translate(-layer.width / 2, -layer.height / 2);
        if (layer.type === 'rect') { ctx.fillStyle = layer.color ?? '#000000'; ctx.fillRect(0, 0, layer.width, layer.height); }
        if (layer.type === 'image') { const image = images.get(layer.id); if (image) ctx.drawImage(image, 0, 0, layer.width, layer.height); }
        if (layer.type === 'text') {
          ctx.fillStyle = layer.color ?? '#000000'; ctx.font = `${layer.fontWeight ?? 400} ${layer.fontSize ?? 16}px ${layer.fontFamily ?? 'sans-serif'}`; ctx.textBaseline = 'top';
          ctx.beginPath(); ctx.rect(0, 0, layer.width, layer.height); ctx.clip();
          let y = 0;
          for (const paragraph of (layer.text ?? '').split('\n')) {
            let line = '';
            for (const char of paragraph) { if (line && ctx.measureText(line + char).width > layer.width) { ctx.fillText(line, 0, y); y += (layer.fontSize ?? 16) * (layer.lineHeight ?? 1.2); line = ''; } line += char; }
            ctx.fillText(line, 0, y); y += (layer.fontSize ?? 16) * (layer.lineHeight ?? 1.2);
          }
        }
        ctx.restore();
      }
    })().catch(cause => { if (active) setError(animationError(cause)); });
    return () => { active = false; };
  }, [design, readVersion]);
  return <div className="layer-animation-preview"><canvas ref={canvas} width={design.width} height={design.height} aria-label="当前帧构图预览" />{error && <div><p role="alert">{error}</p><button type="button" onClick={() => { imageCache.current.clear(); setReadVersion(value => value + 1); }}>重新读取原图</button></div>}</div>;
}

export default function LayerAnimationWorkbench() {
  const { session } = useSession();
  const sessionScope = useSyncExternalStore(subscribeAnimationSession, getSessionScope, getSessionScope);
  const writable = session.role === 'owner' || session.role === 'editor';
  const identity = `${session.workspace.id}:${session.user.id}`, key = `orafo:layer-animation:v1:${identity}`;
  const viewKey = `${key}:${sessionScope.generation}`;
  const [capability, setCapability] = useState<AnimationCapability>();
  const [projects, setProjects] = useState<ProjectRow[]>([]), [projectId, setProjectId] = useState('');
  const [designs, setDesigns] = useState<AnimationDesign[]>([]), [designId, setDesignId] = useState('');
  const [designsLoadState, setDesignsLoadState] = useState<DesignsLoadState>('idle');
  const [designsEpoch, setDesignsEpoch] = useState(0);
  const [projectsLoadState, setProjectsLoadState] = useState<ProjectsLoadState>('idle');
  const [capabilityLoadState, setCapabilityLoadState] = useState<CapabilityLoadState>('idle');
  const [duration, setDuration] = useState(3000), [fps, setFPS] = useState<12 | 24>(12);
  const [tracks, setTracks] = useState<AnimationTrack[]>([]), [frame, setFrame] = useState(0), [playing, setPlaying] = useState(false);
  const [intent, setIntent] = useState<AnimationIntent>(), [run, setRun] = useState<LayerAnimationRun>();
  const [error, setError] = useState(''), [busy, setBusy] = useState(false), [cancelling, setCancelling] = useState(false), [storageFailed, setStorageFailed] = useState(false);
  const [sourceConflict, setSourceConflict] = useState(false);
  const sourcePin = useRef<{ entityId: string; revision: number; digest?: string } | undefined>(undefined);
  const lock = useRef<string | null>(null), cancelLock = useRef<string | null>(null), epoch = useRef(0), currentKey = useRef(viewKey); currentKey.current = viewKey;
  const project = projects.find(row => row.id === projectId), source = designs.find(row => row.entityId === designId);
  const document = run?.spec.design ?? (sourceConflict ? undefined : source?.document);
  const request = run?.spec.request ?? { durationTick: duration, fps, tracks };
  const frameCount = Math.floor(request.durationTick * request.fps / 1000);
  const preview = useMemo(() => document ? sampleAnimationFrame(document, request, Math.min(frame, Math.max(0, frameCount - 1))) : undefined, [document, request, frame, frameCount]);
  const journal = { read: () => localStorage.getItem(key), write: (value: string) => localStorage.setItem(key, value) };
  function receive(original: AnimationIntent, value: LayerAnimationRun) {
    const next = retainAnimationReceipt(original, value, journal); setIntent(next); setRun(previous => previous?.id === value.id && ((previous.output && !value.output) || ['cancelled', 'failed'].includes(previous.state) && ['prepared', 'running', 'unknown'].includes(value.state)) ? previous : value); setProjectId(next.projectId); setDesignId(next.request.designEntityId); setFrame(0);
  }
  useEffect(() => {
    const token = ++epoch.current; setError(''); setBusy(false); setCancelling(false); setIntent(undefined); setRun(undefined); setCapability(undefined); setStorageFailed(false); setSourceConflict(false); sourcePin.current = undefined; setProjects([]); setProjectId(''); setProjectsLoadState('idle'); setCapabilityLoadState('idle'); setDesigns([]); setDesignsLoadState('idle'); setTracks([]); setPlaying(false);
    try {
      const raw = localStorage.getItem(key);
      if (raw) {
        const original = parseAnimationIntent(raw);
        if (original.identity !== identity) throw new Error('原动画请求属于另一账号。');
        setIntent(original); setProjectId(original.projectId); setDesignId(original.request.designEntityId);
        void readLayerAnimation(original).then(value => { if (epoch.current === token) receive(original, value); }).catch(cause => { if (epoch.current === token) setError(animationError(cause)); });
      } else {
        const rawDraft = localStorage.getItem(`${key}:draft`);
        if (rawDraft) {
          const draft = JSON.parse(rawDraft) as { projectId: string; designId: string; duration: number; fps: 12 | 24; tracks: AnimationTrack[]; source?: { entityId: string; revision: number; digest?: string } };
          if (typeof draft.projectId !== 'string' || typeof draft.designId !== 'string' || ![1000, 2000, 3000, 4000, 5000].includes(draft.duration) || ![12, 24].includes(draft.fps) || !Array.isArray(draft.tracks) || draft.tracks.length > 16 || draft.tracks.some(track => !track || typeof track.layerId !== 'string' || !Array.isArray(track.keyframes) || track.keyframes.length !== 2 || track.keyframes[0]?.tick !== 0 || track.keyframes[1]?.tick !== draft.duration || track.keyframes.some(k => !k || ![k.x, k.y, k.opacity, k.rotation].every(Number.isFinite)))) throw new Error('动画草稿无法完整读取，请保留原记录。');
          setProjectId(draft.projectId); setDesignId(draft.designId); setDuration(draft.duration); setFPS(draft.fps); setTracks(draft.tracks);
          sourcePin.current = draft.source;
        } else {
          const prefs = readAnimationAuthoringPrefs(typeof localStorage === 'undefined' ? null : localStorage, key);
          if (prefs) { setDuration(prefs.duration); setFPS(prefs.fps); }
        }
      }
    } catch (cause) { setStorageFailed(true); setError(animationError(cause)); }
    setProjectsLoadState('loading');
    void listProjectRows('active').then(value => { if (epoch.current === token) { setProjects(value); setProjectsLoadState('ready'); } }).catch(cause => { if (epoch.current === token) { setProjects([]); setProjectsLoadState('error'); setError(animationError(cause)); } });
    setCapabilityLoadState('loading');
    void api.request<AnimationCapability>('GET', '/layer-animations/capabilities').then(value => { if (epoch.current === token) { setCapability(value); setCapabilityLoadState('ready'); } }).catch(cause => { if (epoch.current === token) { setCapability(undefined); setCapabilityLoadState('error'); setError(animationError(cause)); } });
    return () => { epoch.current++; };
  }, [key, identity, sessionScope.generation]);
  useEffect(() => {
    if (!project || intent) return;
    let active = true;
    setDesignsLoadState('loading');
    void api.request<{ designs: AnimationDesign[] }>('GET', `/projects/${project.id}/layer-animation-designs?branchId=${project.branchId}`).then(value => {
      if (!Array.isArray(value.designs)) throw new Error('动画来源回执不完整，请重新读取。');
      if (active) {
        setDesigns(value.designs);
        setDesignsLoadState('ready');
        const pin = sourcePin.current, latest = pin && value.designs.find(row => row.entityId === pin.entityId);
        if (pin && (!latest || latest.revision !== pin.revision || latest.digest !== pin.digest)) { setSourceConflict(true); setError('原动画草稿的设计已换版，旧关键帧保留；请明确重新设置当前设计，未自动换来源。'); }
      }
    }).catch(cause => { if (active) { setDesigns([]); setDesignsLoadState('error'); setError(animationError(cause)); } });
    return () => { active = false; };
  }, [project, intent, designsEpoch]);
  useEffect(() => {
    if (!playing || frameCount < 1) return;
    const id = window.setInterval(() => setFrame(value => (value + 1) % frameCount), 1000 / request.fps);
    return () => clearInterval(id);
  }, [playing, frameCount, request.fps]);
  function draft(patch: Partial<{ projectId: string; designId: string; duration: number; fps: 12 | 24; tracks: AnimationTrack[] }>) {
    try { writeAnimationAuthoringPrefs(typeof localStorage === 'undefined' ? null : localStorage, key, { duration: patch.duration ?? duration, fps: patch.fps ?? fps }); } catch { /* prefs are best-effort beside the draft */ }
    const selected = designs.find(row => row.entityId === (patch.designId ?? designId));
    const pin = sourceConflict && sourcePin.current ? sourcePin.current : selected ? { entityId: selected.entityId, revision: selected.revision, digest: selected.digest } : undefined;
    sourcePin.current = pin;
    try { localStorage.setItem(`${key}:draft`, JSON.stringify({ projectId, designId, duration, fps, tracks, source: pin, ...patch })); } catch { setStorageFailed(true); setError('无法保存动画草稿，本次不能提交；请保留当前关键帧。'); }
  }
  function changeDesign(nextId: string) {
    if (shouldArchiveUnreadDraftHistory()) { try { const old = localStorage.getItem(`${key}:draft`); if (old && tracks.length) localStorage.setItem(`${key}:draft-history:${crypto.randomUUID()}`, old); } catch { setStorageFailed(true); setError('无法保留旧关键帧，请先保留原稿。'); return; } }
    sourcePin.current = undefined; setSourceConflict(false); setError(''); setDesignId(nextId); setTracks([]); setFrame(0); draft({ designId: nextId, tracks: [] });
  }
  function changeProject(nextId: string) {
    if (shouldArchiveUnreadDraftHistory()) { try { const old = localStorage.getItem(`${key}:draft`); if (old && tracks.length) localStorage.setItem(`${key}:draft-history:${crypto.randomUUID()}`, old); } catch { setStorageFailed(true); setError('无法保留旧工程的关键帧，请先保留原稿。'); return; } }
    setProjectId(nextId); setDesignId(''); setDesigns([]); setTracks([]); sourcePin.current = undefined; setSourceConflict(false); draft({ projectId: nextId, designId: '', tracks: [] });
  }
  async function action(work: () => Promise<void>) {
    if (lock.current === viewKey) return; const ownKey = viewKey; lock.current = ownKey; setBusy(true); setError('');
    try { await work(); } catch (cause) { if (currentKey.current === ownKey) { try { const raw = journal.read(); if (raw) setIntent(parseAnimationIntent(raw)); else if (cause instanceof AnimationNotSubmittedError) setIntent(undefined); } catch { setStorageFailed(true); } setError(animationError(cause)); } }
    finally { if (lock.current === ownKey) lock.current = null; if (currentKey.current === ownKey) setBusy(false); }
  }
  async function cancelOriginal() {
    if (!writable || !intent || cancelLock.current === viewKey) return;
    const ownKey = viewKey, original = intent; cancelLock.current = ownKey; setCancelling(true); setError('');
    try { const value = await executeLayerAnimation(original, journal, true); if (currentKey.current === ownKey) receive(original, value); }
    catch (cause) { if (currentKey.current === ownKey) { try { const raw = journal.read(); if (raw) setIntent(parseAnimationIntent(raw)); } catch { setStorageFailed(true); } setError(animationError(cause)); } }
    finally { if (cancelLock.current === ownKey) cancelLock.current = null; if (currentKey.current === ownKey) setCancelling(false); }
  }
  function add(layerId: string) {
    const layer = source?.document?.elements.find(row => row.id === layerId); if (!layer || layer.brandRef || tracks.length >= limits.maxTracks) return;
    const keyframe = { tick: 0, x: layer.x, y: layer.y, rotation: layer.rotation, opacity: layer.opacity };
    const next = [...tracks, { layerId, keyframes: [keyframe, { ...keyframe, tick: duration }] }]; setTracks(next); draft({ tracks: next });
  }
  function update(index: number, field: 'x' | 'y' | 'rotation' | 'opacity', value: number) {
    const next = tracks.map((track, i) => i !== index ? track : { ...track, keyframes: [track.keyframes[0], { ...track.keyframes.at(-1)!, [field]: value }] }); setTracks(next); draft({ tracks: next });
  }
  function prepare() {
    void action(async () => {
      if (!writable || sourceConflict || !project || !source || !capability?.available || intent || storageFailed) return;
      const original: AnimationIntent = { version: 1, identity, projectId, stage: 'preparing', request: buildAnimationRequest(source, project.branchId, duration, fps, tracks) };
      setIntent(original); const value = await prepareLayerAnimation(original, journal); if (currentKey.current === viewKey) receive(original, value);
    });
  }
  const terminal = run && ['succeeded', 'failed', 'cancelled'].includes(run.state);
  const limits = animationLimitsForUi(capability);
  const authoringGate = capabilityAuthoringGate(capabilityLoadState, capability);
  const designsEmpty = designsListEmptyNotice(designsLoadState, designs.length);
  const projectsEmpty = projectsListEmptyNotice(projectsLoadState, projects.length);
  const adoptBlocked = animationAdoptBlockedReason();
  const needsAbandon = animationIntentNeedsAbandon(intent, run, !!terminal);
  const prepareBlocked = animationPrepareBlockedReason({
    busy,
    sourceConflict,
    writable,
    storageFailed,
    capabilityAvailable: capability?.available,
    hasSource: !!source,
    trackCount: tracks.length,
  });
  function retryProjects() {
    const token = epoch.current;
    setError('');
    setProjectsLoadState('loading');
    void listProjectRows('active').then(value => { if (epoch.current === token) { setProjects(value); setProjectsLoadState('ready'); } }).catch(cause => { if (epoch.current === token) { setProjects([]); setProjectsLoadState('error'); setError(animationError(cause)); } });
  }
  function retryCapability() {
    const token = epoch.current;
    setError('');
    setCapabilityLoadState('loading');
    void api.request<AnimationCapability>('GET', '/layer-animations/capabilities').then(value => { if (epoch.current === token) { setCapability(value); setCapabilityLoadState('ready'); } }).catch(cause => { if (epoch.current === token) { setCapability(undefined); setCapabilityLoadState('error'); setError(animationError(cause)); } });
  }
  if (!intent && authoringGate === 'loading') {
    return <section className="layer-animation-workbench" aria-label="画板分层动画">
      <header><h2>让画板图层动起来</h2><p>正在确认本机图层动画能力…</p></header>
      <p role="status">能力未确认前不开放编辑壳，避免误以为可导出。</p>
      {error && <p role="alert">{error}</p>}
    </section>;
  }
  if (!intent && authoringGate === 'error') {
    return <section className="layer-animation-workbench" aria-label="画板分层动画">
      <header><h2>让画板图层动起来</h2><p>本机图层动画能力读取失败，可重试。</p></header>
      {error && <p role="alert">{error}</p>}
      <button type="button" disabled={busy} onClick={() => retryCapability()}>重新读取动画能力</button>
    </section>;
  }
  if (!intent && authoringGate === 'blocked') {
    return <section className="layer-animation-workbench" aria-label="画板分层动画">
      <header><h2>让画板图层动起来</h2><p>本机动画能力尚未就绪，编辑壳已收起，避免误以为可导出。</p></header>
      <p role="status">{capability?.reason || '当前服务未确认图层动画引擎可用。'}</p>
      <p role="note">图层动画依赖 migration ≥145 与本机 Canvas/FFmpeg 能力回执。完成迁移并确认引擎后再进入。大渲染/成片/GPU 为阻塞，本页不假写入口。</p>
      {error && <p role="alert">{error}</p>}
    </section>;
  }
  return <section className="layer-animation-workbench" aria-label="画板分层动画">
      <header><h2>让画板图层动起来</h2><p>本机动画能力尚未就绪，编辑壳已收起，避免误以为可导出。</p></header>
      <p role="status">{capability?.reason || '当前服务未确认图层动画引擎可用。'}</p>
      <p role="note">图层动画依赖 migration ≥145 与本机 Canvas/FFmpeg 能力回执。完成迁移并确认引擎后再进入。</p>
      {error && <p role="alert">{error}</p>}
    </section>;
  }
  return <section className="layer-animation-workbench" aria-label="画板分层动画">
    <header><h2>让画板图层动起来</h2><p>为已有设计逐层设置位置、旋转和透明度。先预览与冻结原设计，再明确导出视频候选。</p></header>
    <p>{capability?.reason ?? '正在核对本机动画引擎…'}</p><p>最多{limits.maxDurationTick / 1000}秒、{limits.maxTracks}条线性动画轨道（以服务端 limits 为准）。品牌引用层保持静止。角色骨骼和口型另有工具。</p>
    {error && <p role="alert">{error}</p>}
    {!intent && <div className="layer-animation-source"><label>所属工程<select aria-label="所属工程" disabled={busy} value={projectId} onChange={e => changeProject(e.target.value)}><option value="">选择已有工程</option>{projects.map(row => <option value={row.id} key={row.id}>{row.name}</option>)}</select></label><label>原设计<select aria-label="原设计" disabled={busy || !project} value={designId} onChange={e => changeDesign(e.target.value)}><option value="">选择已有画板</option>{designs.map(row => <option key={row.entityId} value={row.entityId} disabled={!row.available}>{row.title || row.entityId}{!row.available ? `（${row.reason}）` : ''}</option>)}</select></label></div>}
    {sourceConflict && !intent && <button type="button" disabled={busy || storageFailed} onClick={() => changeDesign(designId)}>保留旧关键帧，按当前设计重新设置</button>}
    {!intent && projectsLoadState === 'loading' && <p role="status">正在读取活跃工程列表…</p>}
    {!intent && projectsEmpty && <p>{projectsEmpty}</p>}
    {!intent && projectsLoadState === 'error' && <div className="layer-animation-projects-error"><p role="status">活跃工程列表读取失败，可重试。</p><button type="button" disabled={busy} onClick={() => retryProjects()}>重新读取工程列表</button></div>}
    {!intent && project && designsLoadState === 'loading' && <p role="status">正在读取设计列表…</p>}
    {!intent && project && designsEmpty && <p>{designsEmpty}</p>}
    {!intent && project && designsLoadState === 'error' && <div className="layer-animation-designs-error"><p role="status">设计列表读取失败，可重试；本地关键帧未改。</p><button type="button" disabled={busy} onClick={() => { setError(''); setDesignsLoadState('idle'); setDesignsEpoch(value => value + 1); }}>重新读取设计列表</button></div>}
    {!intent && <div className="layer-animation-settings"><label>时长<select aria-label="动画时长" value={duration} disabled={busy} onChange={e => { const nextDuration = Number(e.target.value); const next = tracks.map(track => ({ ...track, keyframes: [track.keyframes[0], { ...track.keyframes.at(-1)!, tick: nextDuration }] })); setDuration(nextDuration); setTracks(next); setFrame(0); draft({ duration: nextDuration, tracks: next }); }}>{limits.durationOptionsMs.map(ms => <option key={ms} value={ms}>{ms / 1000}秒</option>)}</select></label><label>帧率<select aria-label="动画帧率" value={fps} disabled={busy} onChange={e => { const next = Number(e.target.value) as 12 | 24; setFPS(next); setFrame(0); draft({ fps: next }); }}>{limits.fps.map(value => <option key={value} value={value}>{value} fps</option>)}</select></label></div>}
    {source?.document && !intent && <div className="layer-animation-layers"><h3>选择动画图层</h3>{source.document.elements.map(layer => <button key={layer.id} type="button" disabled={busy || !!layer.brandRef || tracks.some(track => track.layerId === layer.id) || tracks.length >= limits.maxTracks} onClick={() => add(layer.id)}>{layer.type === 'text' ? layer.text?.slice(0, 28) || layer.id : layer.id}{layer.brandRef ? '（品牌层保持静止）' : '，添加关键帧'}</button>)}</div>}
    {!intent && tracks.map((track, index) => <fieldset key={track.layerId}><legend>{track.layerId} 的结束关键帧</legend><p>起点沿原设计；两点之间线性插值。</p><div className="layer-animation-keyframe">{(['x', 'y', 'rotation', 'opacity'] as const).map(field => <label key={field}>{({ x: '横向位置', y: '纵向位置', rotation: '旋转角度', opacity: '透明度' })[field]}<input aria-label={`${track.layerId} ${field}`} type="number" step={field === 'opacity' ? 0.05 : 1} min={field === 'opacity' ? 0 : field === 'rotation' ? -3600 : -12800} max={field === 'opacity' ? 1 : field === 'rotation' ? 3600 : 12800} disabled={busy} value={track.keyframes.at(-1)![field]} onChange={e => update(index, field, Number(e.target.value))} /></label>)}</div><button type="button" disabled={busy} onClick={() => { const next = tracks.filter((_, i) => i !== index); setTracks(next); draft({ tracks: next }); }}>移除此轨道</button></fieldset>)}
    {preview && <div className="layer-animation-frame"><FramePreview key={viewKey} design={preview} /><p>第 {Math.min(frame, frameCount - 1) + 1} / {frameCount} 帧，{(Math.min(frame, frameCount - 1) * 1000 / request.fps).toFixed(2)} ms。按导出帧时码线性采样；最终文字与图像以固定引擎生成的视频为准。</p><label>预览帧<input aria-label="预览帧" type="range" min={0} max={Math.max(0, frameCount - 1)} step={1} value={Math.min(frame, frameCount - 1)} onChange={e => { setPlaying(false); setFrame(Number(e.target.value)); }} /></label><button type="button" onClick={() => setPlaying(value => !value)}>{playing ? '暂停预览' : '播放逐帧预览'}</button></div>}
    {!writable && <p>当前身份只读；动画制作与取消需要工程编辑权限。</p>}
    {!intent && <button type="button" disabled={!!prepareBlocked} aria-describedby={prepareBlocked ? 'layer-animation-prepare-reason' : undefined} onClick={prepare}>冻结这份设计和关键帧</button>}
    {!intent && prepareBlocked && <p id="layer-animation-prepare-reason" role="note">{prepareBlocked}</p>}
    {intent?.prepareRejected && !run && <div><p>准备请求已明确被拒绝（{intent.prepareRejected}），原请求保留。连接失响不会出现此操作。</p><button type="button" disabled={busy} onClick={() => { try { localStorage.setItem(`${key}:${intent.request.operationId}:rejected`, JSON.stringify(intent)); localStorage.removeItem(key); setIntent(undefined); setRun(undefined); } catch { setError('无法保留原拒绝回执，暂不重新设置。'); } }}>保留拒绝回执，重新设置材料</button></div>}
    {intent && <div className="layer-animation-receipt"><p>原动画任务 <code>{intent.request.operationId}</code></p><p>状态 {run?.state ?? '尚未核对'}，原设计 v{intent.request.designRevision}，{intent.request.durationTick / 1000}秒，{intent.request.fps} fps。</p>{run?.error && <p>{run.error}</p>}<button type="button" disabled={busy} onClick={() => void action(async () => { const value = await readLayerAnimation(intent); if (currentKey.current === viewKey) receive(intent, value); })}>读取原动画任务</button>{run?.state === 'prepared' && intent.stage === 'prepared' && <button type="button" disabled={busy || !writable || !capability?.available} onClick={() => void action(async () => { const value = await executeLayerAnimation(intent, journal); if (currentKey.current === viewKey) receive(intent, value); })}>确认导出视频候选</button>}{run && !terminal && intent.digest && intent.stage !== 'cancelling' && <button type="button" disabled={cancelling || !writable} onClick={() => void cancelOriginal()}>取消原动画任务</button>}{terminal && <button type="button" disabled={busy} onClick={() => { try { localStorage.setItem(`${key}:${intent.request.operationId}`, JSON.stringify(intent)); localStorage.removeItem(key); setIntent(undefined); setRun(undefined); setTracks([]); } catch { setError('无法保留原任务记录，暂不新建。'); } }}>保留原记录，准备下一段</button>}{needsAbandon && <button type="button" disabled={busy} onClick={() => { try { localStorage.setItem(`${key}:${intent.request.operationId}:abandoned`, JSON.stringify(intent)); localStorage.removeItem(key); setIntent(undefined); setRun(undefined); } catch { setError('无法保留废弃回执，暂不清空当前请求。'); } }}>放弃当前请求，回到编辑</button>}</div>}
    {run?.output && <div className="layer-animation-output"><h3>原设计的视频候选</h3><video controls preload="metadata" src={run.output.url} /><p>{run.output.width}×{run.output.height}，{run.output.frames}帧，Take <code>{run.output.takeId}</code>。候选已存入原设计，尚未采用到画板节点。</p><button type="button" disabled aria-describedby="layer-animation-adopt-reason">采用到画板节点</button><p id="layer-animation-adopt-reason" role="note">{adoptBlocked}</p></div>}
  </section>;
}
