'use client';

import {importDirectorOBJ,importDirectorPanorama} from '@/lib/orafo/director-imports';
import {DIRECTOR_ENVIRONMENT_READY,prepareDirectorEnvironment} from '@/lib/orafo/director-environment';

import { useEffect, useId, useRef, useState } from 'react';
import { Box, Camera, Circle, Copy, Eye, EyeOff, Minus, Plus, Square, Trash2, Users, X } from 'lucide-react';
import { toast } from 'sonner';
import { FunctionHelp, useHelpPreservedOperation } from '../function-help';
import { drawStage } from '@/lib/orafo/director-draw';
import {
  activeCamera, addActor, appendPath, clearPath, createBox, directorPresets, fitFrame, frameSize,
  gizmoAxis, groundHit, groupActors, patchActor, pickActorId, poseNames, renameGroup,
 rotateActors, scaleActors, scaleFactor, selectionPivot, setGroupHidden,
 translateActors, viewCamera, yawFromDrag, type Actor, type ActorKind, type Pose, type Stage, type StageTool, type Vec3,
} from '@/lib/orafo/director-stage';
import { shownError } from '@/lib/orafo/shown-error';
import { cacheScopeKey, cacheScopeNamespace, useCacheScope, type CacheScope } from '@/lib/orafo/cache';
import { getSessionScope } from '@/lib/orafo/session-scope';
import { DirectorStore, DirectorStoreError } from '@/lib/orafo/director-store';
import { mergeDirectorDraft, readDirectorBackup } from '@/lib/orafo/director-draft';
import { deleteDirectorActors, deleteDirectorStage, restoreDirectorDeletion, type DirectorDeletion } from '@/lib/orafo/director-undo';
import { StageCover } from './stage-cover';
import './director-console.css';

type Drag =
 | { kind: 'orbit'; x: number; y: number; stage: Stage }
 | { kind: 'ground'; ids: string[]; hit: Vec3; stage: Stage }
 | { kind: 'axis'; axis: 'x' | 'y' | 'z'; ids: string[]; hit: Vec3; y: number; stage: Stage }
 | { kind: 'rotate'; ids: string[]; cx: number; cy: number; x: number; y: number; stage: Stage }
 | { kind: 'scale'; ids: string[]; cx: number; cy: number; x: number; y: number; stage: Stage };

function bootDirector(stored: Stage[], initialPreset: string | null | undefined, launch: 'shelf' | 'latest', readable: boolean) {
 if (initialPreset) {
  const box = createBox(initialPreset);
  return { boxes: [box, ...stored], activeId: box.id, editing: true };
 }
 if (launch === 'latest' && readable) {
  const box = stored[0] ?? createBox('blank');
  return { boxes: stored[0] ? stored : [box], activeId: box.id, editing: true };
 }
 return { boxes: stored, activeId: null as string | null, editing: false };
}

function StageThumb({ stage }: { stage: Stage }) {
 const ref = useRef<HTMLCanvasElement>(null);
 useEffect(() => {
  const canvas = ref.current;
  const ctx = canvas?.getContext('2d');
  const camera = viewCamera(stage, 'director', null);
  if (!canvas || !ctx || !camera) return;
  let alive=true;const draw=async()=>{try{if(stage.environment)await prepareDirectorEnvironment(stage.environment);if(alive)drawStage(ctx, stage, camera, canvas.width, canvas.height, { selectedIds: [], tool: 'move', mode: 'director', pathT: null });}catch{/* The library remains readable; export reports a failed embedded background. */}};void draw();return()=>{alive=false};
 }, [stage]);
 return <canvas ref={ref} width={640} height={360} aria-hidden="true" />;
}

type DirectorProps = {
 initialPreset?: string | null;
 onConsumePreset?: () => void;
 onClose?: () => void;
 overlay?: boolean;
 launch?: 'shelf' | 'latest';
 onAddReference?: (file: File) => Promise<void>;
};

function ScopePending({ overlay, onClose }: Pick<DirectorProps, 'overlay' | 'onClose'>) {
 return <div className={`director-shelf${overlay ? ' is-overlay' : ''}`}><header><div><p>3D 导演台</p><h1>正在核对片场范围</h1><span role="status">账号或存档服务尚未核对，片场暂不可读写。已打开的本页修改仍保留在原范围。</span></div>{onClose && <button type="button" aria-label="关闭导演台" onClick={onClose}><X size={18} /></button>}</header></div>;
}

// R-1029-05 I1-02：位置/朝向数字框改用字符串草稿态，允许「-」「2.」等中间输入，
// 失焦或回车时才解析提交；解析不出有限数就回到原值，不再吞掉小数点和负号。
function DirectorNumberInput({ value, step, ariaLabel, decimals, commit }: { value: number; step: number; ariaLabel: string; decimals: number; commit: (value: number) => void }) {
 const [draft, setDraft] = useState<string | null>(null);
 const shown = draft ?? (Number.isFinite(value) ? String(Number(value.toFixed(decimals))) : '');
 const finish = (text: string | null) => { if (text === null) return; const parsed = Number(text); setDraft(null); if (Number.isFinite(parsed)) commit(parsed); };
 return <input aria-label={ariaLabel} type="text" inputMode="decimal" step={step} value={shown} onChange={event => setDraft(event.target.value)} onBlur={() => finish(draft)} onKeyDown={event => { if (event.key === 'Enter') { event.preventDefault(); finish(draft); } if (event.key === 'Escape') setDraft(null); }} />;
}

export default function DirectorConsole(props: DirectorProps) {
 const scope = useCacheScope();
 const lastScope = useRef<CacheScope | null>(scope), currentScope = useRef(scope);
 currentScope.current = scope;
 if (scope) lastScope.current = scope;
 const bound = lastScope.current;
 if (!bound) return <ScopePending {...props} />;
 return <DirectorWorkspace {...props} key={cacheScopeNamespace(bound)} scope={bound} currentScope={() => currentScope.current} active={!!scope} />;
}

function DirectorWorkspace({ initialPreset, onConsumePreset, onClose, overlay, launch = 'shelf', onAddReference, scope, currentScope, active }: DirectorProps & { scope: CacheScope; currentScope: () => CacheScope | null; active: boolean }) {
 const namespace = cacheScopeNamespace(scope);
 const lifetime = useRef({ alive: true, epoch: 0 });
 useEffect(() => { lifetime.current.alive = true; }, []);
 useHelpPreservedOperation(() => { lifetime.current.alive = false; lifetime.current.epoch++; });
 function ticket() {
  const verified = currentScope(), session = getSessionScope();
  const key = verified ? cacheScopeKey(verified) : '', generation = session.generation, epoch = lifetime.current.epoch;
  const assert = () => {
   const now = currentScope(), sessionNow = getSessionScope();
   if (!lifetime.current.alive || lifetime.current.epoch !== epoch || !now || cacheScopeNamespace(now) !== namespace || cacheScopeKey(now) !== key || sessionNow.phase !== 'active' || sessionNow.identity !== `${scope.workspaceId}:${scope.actorId}` || sessionNow.generation !== generation) throw new DirectorStoreError('scope', '账号、片场窗口或存档范围已变化，已停止原范围保存。');
  };
  assert(); return assert;
 }
 const [store] = useState(() => new DirectorStore(scope));
 const [boot] = useState(() => {
  const read = store.read(ticket());
  return { ...bootDirector(read.boxes, initialPreset, launch, read.kind !== 'blocked'), read };
 });
 const [boxes, setBoxes] = useState<Stage[]>(boot.boxes);
 const boxesRef = useRef(boxes); boxesRef.current = boxes;
 const keyboardHelpId = useId();
 const undo = useRef<Stage[][]>([]), redo = useRef<Stage[][]>([]), dragRecorded = useRef(false);
 const [historyVersion, setHistoryVersion] = useState(0);
 const [storageNotice, setStorageNotice] = useState('');
 const [legacyConfirmed, setLegacyConfirmed] = useState(false);
 const [dirty, setDirty] = useState(false), [saveRequest, setSaveRequest] = useState(0);
 const saveSequence = useRef(0);
 const [deletion, setDeletion] = useState<DirectorDeletion | null>(null), [undoError, setUndoError] = useState('');
 const sessionGeneration = getSessionScope().generation;
 const [saveState, setSaveState] = useState<{ kind: 'idle' | 'saving' | 'saved' | 'error'; message: string }>({ kind: boot.read.kind === 'blocked' ? 'error' : 'idle', message: boot.read.kind === 'blocked' ? boot.read.message : boot.boxes.length && boot.read.kind === 'missing' ? '本页新片场尚未保存。编辑后会保存，也可以现在保存本页片场。' : '片场只保存在当前浏览器，按账号和工作室分开。' });
 const [editing, setEditing] = useState(boot.editing);
 const [activeId, setActiveId] = useState<string | null>(boot.activeId);
 const [selected, setSelected] = useState<string[]>([]);
 const [tool, setTool] = useState<StageTool>('move');
 const [mode, setMode] = useState<'director' | 'camera'>('director');
 const [pathOn, setPathOn] = useState(false);
 const [pathT, setPathT] = useState(0);
 const [pane, setPane] = useState<'stage' | 'list' | 'props'>('stage');
 const [rename, setRename] = useState<string | null>(null);
 const [shots, setShots] = useState<string[]>([]);
 const [referenceBusy, setReferenceBusy] = useState(false);
 const [importBusy,setImportBusy]=useState(false);
 const canvasRef = useRef<HTMLCanvasElement>(null);const rootRef=useRef<HTMLDivElement>(null);
 const drag = useRef<Drag | null>(null);
 const fileRef = useRef<File | null>(null);
 const stage = boxes.find(item => item.id === activeId) ?? null;
 const operationPage=useRef({alive:true,signature:'',epoch:0});const pageSignature=JSON.stringify([activeId,editing,mode]);if(operationPage.current.signature!==pageSignature){operationPage.current.signature=pageSignature;operationPage.current.epoch++}useEffect(()=>{operationPage.current.alive=true;return()=>{operationPage.current.alive=false;operationPage.current.epoch++}},[]);
 const beginStageOperation=(source:Stage)=>{const epoch=operationPage.current.epoch,assertCurrent=ticket();return()=>{try{assertCurrent();}catch{return false;}const root=canvasRef.current?.closest('.director-console');return operationPage.current.alive&&operationPage.current.epoch===epoch&&boxesRef.current.find(item=>item.id===source.id)===source&&!!root?.isConnected&&root.getClientRects().length>0}};
 const beginLibraryOperation=()=>{const epoch=operationPage.current.epoch,assertCurrent=ticket(),original=boxesRef.current;return()=>{try{assertCurrent();}catch{return false;}const root=rootRef.current;return operationPage.current.alive&&operationPage.current.epoch===epoch&&boxesRef.current===original&&!!root?.isConnected&&root.getClientRects().length>0}};
 const selectedActors = stage ? stage.actors.filter(item => selected.includes(item.id)) : [];
 const one = selectedActors.length === 1 ? selectedActors[0] : null;

 useEffect(() => { onConsumePreset?.(); }, [onConsumePreset]);

 useEffect(() => {
  if (!saveRequest) return;
  let assertCurrent: () => void;
  try { assertCurrent = ticket(); } catch { return; }
  const saving = boxesRef.current;
  const sequence = saveSequence.current;
  setSaveState({ kind: 'saving', message: '正在保存本页片场…' });
  let latest = true;
  void store.save(saving, assertCurrent).then(result => {
   assertCurrent();
   if (!latest || result !== 'saved' || saveSequence.current !== sequence || boxesRef.current !== saving) return;
   setDirty(false); setSaveState({ kind: 'saved', message: '本页片场已保存到当前浏览器。' });
  }).catch(error => {
   try { assertCurrent(); } catch { return; }
   if (latest && saveSequence.current === sequence) setSaveState({ kind: 'error', message: shownError(error, '片场保存失败。本页修改已保留，请重试或导出。') });
  });
  return () => { latest = false; };
 }, [saveRequest]);

 useEffect(() => {
  setSaveState(previous => previous.kind === 'saving' ? { kind: 'error', message: '账号或存档范围变化，原保存已停止。本页修改仍保留，核对后可重试或导出。' } : previous);
 }, [active, sessionGeneration, cacheScopeKey(scope)]);

 useEffect(() => {
  if (!dirty || !active) return;
  const warn = (event: BeforeUnloadEvent) => { event.preventDefault(); event.returnValue = ''; };
  window.addEventListener('beforeunload', warn);
  return () => window.removeEventListener('beforeunload', warn);
 }, [dirty, active]);

 function updateBoxes(next: Stage[] | ((previous: Stage[]) => Stage[]), remember = true) {
  try { ticket()(); } catch { setSaveState({ kind: 'error', message: '账号或存档范围已变化，编辑已暂停。本页修改仍保留，核对后可重试或导出。' }); return false; }
  const previous = boxesRef.current, value = typeof next === 'function' ? next(previous) : next;
  if (value.length > 200 && value.length > previous.length || value.some(stage => stage.actors.reduce((total, actor) => total + (actor.mesh?.faces.length ?? 0), 0) > 4000)) { setStorageNotice('最多200个新片场；每个片场合计最多4000个三角面。本次操作未改变原片场。'); return false; }
  if (remember && (!drag.current || !dragRecorded.current)) {
   undo.current = [...undo.current.slice(-29), structuredClone(previous)]; redo.current = [];
   if (drag.current) dragRecorded.current = true;
   setHistoryVersion(value => value + 1);
  }
  boxesRef.current = value; setBoxes(value); requestSave();
  return true;
 }

 function travelHistory(back: boolean) {
  try { ticket()(); } catch { return; }
  const from = back ? undo : redo, to = back ? redo : undo, next = from.current.at(-1);
  if (!next || !updateBoxes(() => next, false)) return;
  from.current.pop(); to.current = [...to.current.slice(-29), structuredClone(boxes)];
  setSelected([]); setHistoryVersion(value => value + 1);
 }

 async function importBackup(file: File) {
  const current = beginLibraryOperation(), assertCurrent = ticket();
  try {
   if (file.size > 1_400_000) throw new Error('片场备份不能超过1.4 MB。');
   const raw = await file.text(); assertCurrent();
   if (!current()) throw new Error('账号、页面或片场已变化，请重新选择备份；当前编辑保持。');
   const incoming = readDirectorBackup(raw);
   if (updateBoxes(previous => mergeDirectorDraft(previous, incoming))) setStorageNotice('已复制导入备份，同ID保留当前片场。原文件和原存档不变；修改可撤销。');
  } catch (error) { if (current()) setStorageNotice(shownError(error, '片场备份未导入，当前片场保持。')); }
 }

 function importLegacy() {
  if (!legacyConfirmed || store.legacyRaw === null) return;
  try { ticket()(); const incoming = readDirectorBackup(store.legacyRaw); if (updateBoxes(previous => mergeDirectorDraft(previous, incoming))) setStorageNotice('已明确复制旧版片场，同ID保留当前片场；未删除或改写旧存档。'); }
  catch (error) { setStorageNotice(shownError(error, '旧版片场未导入，原存档保持。')); }
 }

 function requestSave() {
  try { ticket()(); } catch { return; }
  saveSequence.current++; setDirty(true);
  setSaveState({ kind: 'saving', message: '正在保存本页片场…' });
  setSaveRequest(request => request + 1);
 }
 function closeDirector() { lifetime.current.alive = false; lifetime.current.epoch++; onClose?.(); }

 function deleteStage(stageId: string) {
  const result = deleteDirectorStage(boxesRef.current, stageId, namespace);
  if (result.deletion && updateBoxes(result.boxes)) { setDeletion(result.deletion); setUndoError(''); }
 }
 function deleteActors(stageId: string, ids: string[]) {
  const result = deleteDirectorActors(boxesRef.current, stageId, ids, namespace);
  if (result.deletion && updateBoxes(result.boxes)) { setDeletion(result.deletion); setUndoError(''); setSelected([]); }
 }
 function undoDeletion() {
  if (!deletion) return;
  try {
   ticket()();
   if (updateBoxes(restoreDirectorDeletion(boxesRef.current, deletion, namespace))) { setDeletion(null); setUndoError(''); }
  } catch (error) { setUndoError(shownError(error, '删除暂时无法撤销，当前片场未改动。')); }
 }

 function download(raw: string, name: string) {
  ticket()();
  const url = URL.createObjectURL(new Blob([raw], { type: 'application/json;charset=utf-8' }));
  const link = document.createElement('a'); link.href = url; link.download = name; link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
 }

 const storageStatus = <div className="director-storage" aria-label="片场存档状态" data-history-version={historyVersion}>
  <p role={saveState.kind === 'error' ? 'alert' : 'status'}>{saveState.message}{dirty && saveState.kind === 'error' ? ' 离开前请先导出本页修改。' : ''}</p>
  <div>
   <button type="button" disabled={!undo.current.length} onClick={() => travelHistory(true)}>撤销</button>
   <button type="button" disabled={!redo.current.length} onClick={() => travelHistory(false)}>重做</button>
   <button type="button" disabled={saveState.kind === 'saving' || boot.read.kind === 'blocked'} onClick={requestSave}>{saveState.kind === 'error' ? '重试保存' : '保存本页片场'}</button>
   <button type="button" onClick={() => download(store.exportCurrent(boxesRef.current), '本页片场备份.json')}>导出本页片场</button>
   {store.originalRaw !== null && <button type="button" onClick={() => download(store.originalRaw!, '片场原存档备份.json')}>备份原存档</button>}
   {store.legacyRaw !== null && <button type="button" onClick={() => download(store.legacyRaw!, '未归属的旧片场原件.json')}>备份旧版原件</button>}
  </div>
  <details><summary>复制导入片场备份</summary><p>支持本站完整的version 1或2 JSON备份，最多1.4 MB；只复制模型、全景与站位，同ID保留当前片场，不覆盖原文件。当前存档未完整读出时只能备份。</p><input aria-label="复制导入片场备份" type="file" accept=".json,application/json" disabled={boot.read.kind === 'blocked'} onChange={event => { const file=event.target.files?.[0];event.target.value='';if(file)void importBackup(file); }} /></details>
  {store.legacyRaw !== null && <details><summary>取回旧版片场</summary><p>此浏览器留有未标记账号的旧版片场。确认属于你后才复制到当前账号与工作室。原件未改动；可先备份。</p><label><input type="checkbox" checked={legacyConfirmed} onChange={event => setLegacyConfirmed(event.target.checked)} />这些旧版片场属于我，可以复制到当前工作室</label><button type="button" disabled={!legacyConfirmed || boot.read.kind === 'blocked'} onClick={importLegacy}>复制旧版片场</button></details>}
  {deletion && <div className="director-undo" aria-label="本页删除恢复"><p>已删除{deletion.label}。只可撤销本页最后一次删除，刷新或关闭后不能撤销。</p><button type="button" onClick={undoDeletion}>撤销上次删除</button>{undoError && <p role="alert">{undoError}</p>}</div>}
  {storageNotice && <p role="status">{storageNotice}</p>}
 </div>;


 const replace = (next: Stage) => updateBoxes(prev => prev.map(item => item.id === next.id ? next : item));

 useEffect(() => {
  const canvas = canvasRef.current;
  if (!canvas || !stage || !editing || !active) return;
  const draw = () => {
   const ctx = canvas.getContext('2d');
   const parent = canvas.parentElement;
   if (!ctx || !parent) return;
   const width = Math.max(1, parent.clientWidth);
   const height = Math.max(1, parent.clientHeight);
   const dpr = window.devicePixelRatio || 1;
   canvas.width = Math.floor(width * dpr);
   canvas.height = Math.floor(height * dpr);
   canvas.style.width = `${width}px`;
   canvas.style.height = `${height}px`;
   ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
   const camera = viewCamera(stage, mode, mode === 'camera' && pathOn ? pathT : null, mode === 'director' ? width / height : undefined);
   if (!camera) {
    ctx.fillStyle = '#171c1a';
    ctx.fillRect(0, 0, width, height);
    ctx.fillStyle = '#f1f4f3';
    ctx.font = '14px sans-serif';
    ctx.fillText('还没有机位。先在清单里加一台。', 24, 40);
    return;
   }
   drawStage(ctx, stage, camera, width, height, { selectedIds: selected, tool, mode, pathT: pathOn ? pathT : null });
  };
  draw();
  window.addEventListener(DIRECTOR_ENVIRONMENT_READY,draw);
  const observer = new ResizeObserver(draw);
  observer.observe(canvas.parentElement ?? canvas);
  const wheel = (event: WheelEvent) => {
   event.preventDefault();
   if (mode === 'camera') {
    const cam = activeCamera(stage);
    if (!cam) return;
    replace(patchActor(stage, cam.id, { fov: Math.min(80, Math.max(15, cam.fov + event.deltaY * 0.03)) }));
    return;
   }
   replace({ ...stage, orbit: { ...stage.orbit, distance: Math.min(28, Math.max(2, stage.orbit.distance * (event.deltaY > 0 ? 1.08 : 0.92))) } });
  };
  canvas.addEventListener('wheel', wheel, { passive: false });
  return () => { observer.disconnect();window.removeEventListener(DIRECTOR_ENVIRONMENT_READY,draw); canvas.removeEventListener('wheel', wheel); };
 }, [stage, editing, mode, pathOn, pathT, selected, tool, active]);

 useEffect(() => {
  const down = (event: KeyboardEvent) => {
   if (!active) return;
   const target = event.target as HTMLElement | null;
   if (target && (['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName) || target.isContentEditable)) return;
   if (!stage || !target?.closest('.director-console') || mode === 'camera') return;
   if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'z') { event.preventDefault(); travelHistory(!event.shiftKey); return; }
   if (event.key === 'v' || event.key === 'V') setTool('move');
   if (event.key === 'r' || event.key === 'R') setTool('rotate');
   if (event.key === 's' || event.key === 'S') setTool('scale');
   if (event.key === 'Escape') { setSelected([]); setTool(value => value === 'path' ? 'move' : value); }
   if ((event.key === 'Delete' || event.key === 'Backspace') && selected.length) {
    event.preventDefault();
    deleteActors(stage.id, selected);
   }
  };
  window.addEventListener('keydown', down);
  return () => window.removeEventListener('keydown', down);
 }, [stage, selected, active, mode]);

 function viewAspect() {
  const rect = canvasRef.current?.getBoundingClientRect();
  if (!rect || rect.height < 2) return undefined;
  return rect.width / rect.height;
 }
 function pointer(event: React.PointerEvent<HTMLCanvasElement>) {
  const canvas = canvasRef.current;
  const rect = canvas?.getBoundingClientRect();
  if (!rect) return { x: 0, y: 0 };
  return { x: event.clientX - rect.left, y: event.clientY - rect.top };
 }

 function frameOf(current: Stage) {
  const canvas = canvasRef.current;
  const rect = canvas?.getBoundingClientRect();
  return fitFrame(rect?.width ?? 1, rect?.height ?? 1, current.ratio);
 }

 function onPointerDown(event: React.PointerEvent<HTMLCanvasElement>) {
  if (!stage) return;
  const point = pointer(event);
  const camera = viewCamera(stage, mode, mode === 'camera' && pathOn ? pathT : null, mode === 'director' ? viewAspect() : undefined);
  if (!camera || mode === 'camera') return;
  const frame = frameOf(stage);
  event.currentTarget.setPointerCapture(event.pointerId);
  event.currentTarget.focus(); dragRecorded.current = false;
  const pivot = selectionPivot(stage.actors.filter(item => selected.includes(item.id)));
  const axis = selected.length && tool === 'move' ? gizmoAxis(pivot, camera, frame, point.x, point.y) : null;
  if (axis) {
   const hit = groundHit(camera, frame, point.x, point.y, pivot.y) ?? pivot;
   drag.current = { kind: 'axis', axis, ids: selected, hit, y: point.y, stage };
   return;
  }
  const hitId = pickActorId(stage, camera, frame, point.x, point.y);
  if (tool === 'path' && !hitId) {
   const hit = groundHit(camera, frame, point.x, point.y, 0);
   if (hit) replace(appendPath(stage, hit));
   return;
  }
  const nextSelected = hitId ? (event.shiftKey ? (selected.includes(hitId) ? selected.filter(id => id !== hitId) : [...selected, hitId]) : [hitId]) : [];
  if (!event.shiftKey || hitId) setSelected(hitId ? nextSelected : []);
  if (!hitId) {
   drag.current = { kind: 'orbit', x: point.x, y: point.y, stage };
   return;
  }
  const ids = event.shiftKey ? nextSelected : [hitId];
  if (tool === 'rotate') drag.current = { kind: 'rotate', ids, cx: point.x, cy: point.y, x: point.x, y: point.y, stage };
  else if (tool === 'scale') drag.current = { kind: 'scale', ids, cx: point.x, cy: point.y, x: point.x, y: point.y, stage };
  else {
   const hit = groundHit(camera, frame, point.x, point.y, 0);
   if (hit) drag.current = { kind: 'ground', ids, hit, stage };
  }
 }

 function onPointerMove(event: React.PointerEvent<HTMLCanvasElement>) {
  const current = drag.current;
  if (!current) return;
  const point = pointer(event);
  if (current.kind === 'orbit') {
   replace({ ...current.stage, orbit: { ...current.stage.orbit, yaw: current.stage.orbit.yaw - (point.x - current.x) * 0.008, pitch: Math.min(1.15, Math.max(0.12, current.stage.orbit.pitch + (point.y - current.y) * 0.005)) } });
   return;
  }
  const camera = viewCamera(current.stage, 'director', null, viewAspect());
  if (!camera) return;
  const frame = frameOf(current.stage);
  if (current.kind === 'ground') {
   const hit = groundHit(camera, frame, point.x, point.y, 0);
   if (!hit) return;
   replace(translateActors(current.stage, current.ids, { x: hit.x - current.hit.x, y: 0, z: hit.z - current.hit.z }));
  } else if (current.kind === 'axis') {
   if (current.axis === 'y') {
    const dy = current.y - point.y;
    replace(translateActors(current.stage, current.ids, { x: 0, y: dy * 0.01, z: 0 }));
    return;
   }
   const pivot = selectionPivot(current.stage.actors.filter(item => current.ids.includes(item.id)));
   const hit = groundHit(camera, frame, point.x, point.y, pivot.y);
   if (!hit) return;
   const delta = current.axis === 'x' ? { x: hit.x - current.hit.x, y: 0, z: 0 } : { x: 0, y: 0, z: hit.z - current.hit.z };
   replace(translateActors(current.stage, current.ids, delta));
  } else if (current.kind === 'rotate') {
   const before = current.stage.actors.find(item => item.id === current.ids[0]);
   const next = yawFromDrag({ x: current.cx, y: current.cy }, { x: current.x, y: current.y }, point, before?.rotationY ?? 0);
   replace(rotateActors(current.stage, current.ids, next - (before?.rotationY ?? 0)));
  } else {
   const factor = scaleFactor({ x: current.cx, y: current.cy }, { x: current.x, y: current.y }, point);
   replace(scaleActors(current.stage, current.ids, factor));
  }
 }

 async function capture() {
  const assertCurrent = ticket();
  if (!stage) return;
  const current=beginStageOperation(stage);if(!current())return;
  const camera = viewCamera(stage, mode, mode === 'camera' && pathOn ? pathT : null);
  if (!camera) { toast.message('先加一台机位，再截站位参考'); return; }
  const size = frameSize(stage.ratio);
  const board = document.createElement('canvas');
  board.width = size.width;
  board.height = size.height;
  const ctx = board.getContext('2d');
  if (!ctx) return;
  try{if(stage.environment)await prepareDirectorEnvironment(stage.environment)}catch(error){if(current())setStorageNotice(shownError(error,'全景背景未读出，没有导出缺失背景的参考'));return}if(!current())return;
  drawStage(ctx, stage, camera, size.width, size.height, { selectedIds: [], tool, mode, pathT: pathOn ? pathT : null });
  const blob = await new Promise<Blob | null>(resolve => board.toBlob(resolve, 'image/png'));
  try { assertCurrent(); } catch { return; }
  if (!blob || !current()) return;
  const file = new File([blob], '素模站位参考.png', { type: 'image/png' });
  fileRef.current = file;
  // Keep the six previews in component state; hiding a retained workspace must
  // not revoke the screenshot that the creator is about to use as a reference.
  const url = board.toDataURL('image/png');
  setShots(prev => [url, ...prev].slice(0, 6));
  const link = document.createElement('a');
  link.href = url;
  link.download = file.name;
  link.click();
  toast.success('站位参考已交给浏览器下载');
 }

 async function sendReference() {
  const assertCurrent = ticket();
  const file = fileRef.current;
  if (!file || !onAddReference) { toast.message('先截一张站位参考'); return; }
  setReferenceBusy(true);
  try {
   await onAddReference(file);
   assertCurrent();
   toast.success('站位参考已放进当前项目');
  } catch (error) {
   try { assertCurrent(); } catch { return; }
   toast.error(shownError(error, '没有放进项目，可以再试一次'));
  } finally {
   setReferenceBusy(false);
  }
 }

 function openBox(next: Stage) {
  updateBoxes(prev => [next, ...prev.filter(item => item.id !== next.id)]);
  setActiveId(next.id);
  setSelected([]);
  setMode('director');
  setEditing(true);
  setPane('stage');
 }

 function patchOne(patch: Partial<Actor>) {
  if (!stage || !one) return;
  replace(patchActor(stage, one.id, patch));
 }

 const tools: { id: StageTool; label: string }[] = [
  { id: 'move', label: '移动' },
  { id: 'rotate', label: '旋转' },
  { id: 'scale', label: '缩放' },
  { id: 'path', label: '轨迹' },
 ];
 const adds: { kind: ActorKind; label: string; icon: typeof Box }[] = [
  { kind: 'figure', label: '素模', icon: Box },
  { kind: 'box', label: '方块', icon: Square },
  { kind: 'cylinder', label: '圆柱', icon: Circle },
  { kind: 'crowd', label: '群众', icon: Users },
  { kind: 'camera', label: '机位', icon: Camera },
 ];

 if (!active) return <ScopePending overlay={overlay} onClose={onClose ? closeDirector : undefined} />;

 if (!editing || !stage) {
  return <div ref={rootRef} className={`director-shelf${overlay ? ' is-overlay' : ''}`}>
   <header>
    <div>
     <p>3D 导演台</p>
     <h1>先把片场摆清楚</h1>
     <span>素模、几何体和机位用来定站位。截图是参考，不会生成成片。</span>
    </div>
    <FunctionHelp topic="director" compact />
    {onClose && <button type="button" onClick={closeDirector} aria-label="关闭导演台"><X size={18} /></button>}
   </header>
   {storageStatus}
   <section>
    <h2>我的片场</h2>
    <div className="director-shelf-grid">
     <button type="button" className="director-new" onClick={() => openBox(createBox('blank'))}><Plus size={18} />新建空白片场</button>
     {boxes.map(item => <article key={item.id}>
      <button type="button" onClick={() => openBox(item)}><StageThumb stage={item} /><strong>{item.name}</strong><small>{item.actors.filter(actor => actor.kind !== 'camera').length} 个物体 · {item.actors.filter(actor => actor.kind === 'camera').length} 台机位</small></button>
      <span>
       <button type="button" aria-label={`复制${item.name}`} onClick={() => openBox({ ...structuredClone(item), id: createBox('blank').id, name: `${item.name} 副本`, updatedAt: Date.now() })}><Copy size={15} /></button>
       <button type="button" aria-label={`删除${item.name}`} onClick={() => deleteStage(item.id)}><Trash2 size={15} /></button>
      </span>
     </article>)}
    </div>
   </section>
   <section>
    <h2>热门站位</h2>
    <div className="director-shelf-grid">
     {directorPresets.filter(item => item.id !== 'blank').map(item => <button type="button" key={item.id} className="director-preset" onClick={() => openBox(createBox(item.id))}>
      <StageCover preset={item.id} />
      <strong>{item.name}</strong>
      <small>{item.summary}</small>
     </button>)}
    </div>
   </section>
  </div>;
 }

 const groups = stage.groups.map(group => ({ group, actors: stage.actors.filter(item => item.groupId === group.id) }));
 const loose = stage.actors.filter(item => !item.groupId);

 return <div ref={rootRef} className={`director-console${overlay ? ' is-overlay' : ''} is-${pane}`}>
  <header className="director-top">
   <FunctionHelp topic="director" compact />
   <button type="button" onClick={() => { setEditing(false); setSelected([]); }}>片场</button>
   <input aria-label="片场名称" value={stage.name} maxLength={32} onChange={event => replace({ ...stage, name: event.target.value, updatedAt: Date.now() })} />
   <div className="director-switch" role="group" aria-label="视角">
    <button type="button" aria-pressed={mode === 'director'} onClick={() => setMode('director')}>导演视角</button>
    <button type="button" aria-pressed={mode === 'camera'} onClick={() => setMode('camera')}>机位视角</button>
   </div>
   <div className="director-switch" role="group" aria-label="画面比例">
    {(['16:9', '9:16', '1:1', '2.35:1'] as const).map(ratio => <button type="button" key={ratio} aria-pressed={stage.ratio === ratio} onClick={() => replace({ ...stage, ratio, updatedAt: Date.now() })}>{ratio}</button>)}
   </div>
   <button type="button" onClick={() => { const eye = viewCamera(stage, 'director', null, viewAspect()); if (!eye) return; const next = addActor(stage, 'camera'); const created = next.actors[next.actors.length - 1]; replace({ ...patchActor(next, created.id, { position: eye.eye, aim: eye.target, fov: 35 }), activeCameraId: created.id }); setSelected([created.id]); }}>新建机位</button>
   <button type="button" className="director-shot" onClick={() => { void capture(); }}>截图</button>
   {onAddReference && <button type="button" disabled={referenceBusy} onClick={() => { void sendReference(); }}>放入项目参考</button>}
   {onClose && <button type="button" aria-label="关闭导演台" onClick={closeDirector}><X size={18} /></button>}
  </header>
  {storageStatus}
  <div className="director-panes" role="tablist" aria-label="导演台分区" onKeyDown={event => { const values = ['list', 'stage', 'props'] as const; const index = values.indexOf(pane); const next = event.key === 'Home' ? 0 : event.key === 'End' ? 2 : event.key === 'ArrowRight' ? (index + 1) % 3 : event.key === 'ArrowLeft' ? (index + 2) % 3 : -1; if (next < 0) return; event.preventDefault(); setPane(values[next]); event.currentTarget.querySelectorAll<HTMLButtonElement>('[role=tab]')[next]?.focus(); }}>
   {([['list', '清单'], ['stage', '画面'], ['props', '属性']] as const).map(([id, label]) => <button type="button" key={id} id={`director-tab-${id}`} role="tab" aria-controls={`director-panel-${id}`} aria-selected={pane === id} tabIndex={pane === id ? 0 : -1} onClick={() => setPane(id)}>{label}</button>)}
  </div>
  <div className="director-body">
   <aside className="director-list" id="director-panel-list" role="tabpanel" aria-labelledby="director-tab-list" aria-label="片场清单">
    <div className="director-adds">
     {adds.map(item => <button type="button" key={item.kind} onClick={() => { const next = addActor(stage, item.kind); replace(next); setSelected([next.actors[next.actors.length - 1].id]); }}><item.icon size={15} />{item.label}</button>)}
    </div>
    <details className="director-imports"><summary>导入模型与全景</summary><p>OBJ仅导入本机几何体，不读取外部材质；上限1 MiB、1500顶点/2000三角面，片场合计4000面，最长边规范为2个片场单位。全景支持2:1 JPEG/PNG/WebP，最大16 MiB，保存1024×512副本。原文件保持。</p><label>导入OBJ模型<input type="file" accept=".obj,text/plain" disabled={importBusy} onChange={async event=>{const file=event.target.files?.[0];event.target.value='';if(!file)return;const current=beginStageOperation(stage);setImportBusy(true);try{if(file.size>1024*1024)throw new Error('OBJ文件上限1 MiB');const bytes=await file.arrayBuffer();const mesh=importDirectorOBJ(new TextDecoder('utf-8',{fatal:true}).decode(bytes),file.name);mesh.sourceSha256=[...new Uint8Array(await crypto.subtle.digest('SHA-256',bytes))].map(n=>n.toString(16).padStart(2,'0')).join('');if(!current())throw new Error('账号、页面或原片场已变化，未导入模型');if(stage.actors.reduce((sum,item)=>sum+(item.mesh?.faces.length??0),0)+mesh.faces.length>4000)throw new Error('片场合计不能超过4000个三角面');const next=addActor(stage,'box'),model=next.actors[next.actors.length-1];const extent=(axis:'x'|'y'|'z')=>Math.max(0.02,Math.max(...mesh.vertices.map(v=>v[axis]))-Math.min(...mesh.vertices.map(v=>v[axis])));replace({...next,actors:next.actors.map(item=>item.id===model.id?{...item,name:file.name.replace(/\.obj$/i,'').slice(0,24),mesh,size:{x:extent('x'),y:extent('y'),z:extent('z')},position:{x:0,y:extent('y')/2,z:0}}:item)});setSelected([model.id]);setStorageNotice('已导入真实OBJ几何体，外部材质未读取。可移动、旋转、缩放并撤销。')}catch(error){setStorageNotice(shownError(error,'模型没有导入，原片场保持'))}finally{setImportBusy(false)}}}/></label><label>导入全景背景<input type="file" accept="image/jpeg,image/png,image/webp" disabled={importBusy} onChange={async event=>{const file=event.target.files?.[0];event.target.value='';if(!file)return;const current=beginStageOperation(stage);setImportBusy(true);try{const environment=await importDirectorPanorama(file);if(!current())throw new Error('账号、页面或原片场已变化，未导入背景');replace({...stage,environment,updatedAt:Date.now()});setStorageNotice('全景副本已加入片场，随当前机位视角投影；原文件保持。')}catch(error){setStorageNotice(shownError(error,'全景没有导入，原片场保持'))}finally{setImportBusy(false)}}}/></label>{stage.environment&&<><p>{stage.environment.name} · {stage.environment.width}×{stage.environment.height}</p><label>全景朝向<input type="range" min={-180} max={180} value={stage.environment.yaw} onChange={event=>replace({...stage,environment:{...stage.environment!,yaw:Number(event.target.value)},updatedAt:Date.now()})}/></label><button type="button" onClick={()=>replace({...stage,environment:undefined,updatedAt:Date.now()})}>移除背景（可撤销）</button></>}</details>
    <div className="director-rows">
     {groups.map(({ group, actors }) => <div key={group.id} className="director-group">
      <div className="director-row">
       <button type="button" onClick={() => setSelected(actors.map(item => item.id))}>{group.name}</button>
       <button type="button" aria-label={group.hidden ? `显示${group.name}` : `隐藏${group.name}`} onClick={() => replace(setGroupHidden(stage, group.id, !group.hidden))}>{group.hidden ? <EyeOff size={15} /> : <Eye size={15} />}</button>
      </div>
      {actors.map(item => <ActorRow key={item.id} item={item} selected={selected.includes(item.id)} renaming={rename === item.id} onSelect={shift => setSelected(shift ? (selected.includes(item.id) ? selected.filter(id => id !== item.id) : [...selected, item.id]) : [item.id])} onRename={value => { replace(patchActor(stage, item.id, { name: value })); setRename(null); }} onStartRename={() => setRename(item.id)} onHide={() => replace(patchActor(stage, item.id, { hidden: !item.hidden }))} />)}
     </div>)}
     {loose.map(item => <ActorRow key={item.id} item={item} selected={selected.includes(item.id)} renaming={rename === item.id} onSelect={shift => setSelected(shift ? (selected.includes(item.id) ? selected.filter(id => id !== item.id) : [...selected, item.id]) : [item.id])} onRename={value => { replace(patchActor(stage, item.id, { name: value })); setRename(null); }} onStartRename={() => setRename(item.id)} onHide={() => replace(patchActor(stage, item.id, { hidden: !item.hidden }))} />)}
     {!stage.actors.length && <p className="director-muted">片场还是空的。先加一个素模。</p>}
    </div>
    <div className="director-list-actions">
     <button type="button" disabled={selected.length < 2} onClick={() => { const next = groupActors(stage, selected); replace(next); }}>打组</button>
     <button type="button" disabled={!selected.length} onClick={() => deleteActors(stage.id, selected)}>删除</button>
    </div>
   </aside>
   <div className="director-view" id="director-panel-stage" role="tabpanel" aria-labelledby="director-tab-stage">
    <div className="director-tools" role="toolbar" aria-label="调度">
     {tools.map(item => <button type="button" key={item.id} aria-pressed={tool === item.id} disabled={mode === 'camera'} title={mode === 'camera' ? '机位视角是只读预览，请先切回导演视角再调度' : undefined} onClick={() => setTool(item.id)}>{item.label}</button>)}
    </div>
    {mode === 'camera' && <p className="director-camera-note" role="status">机位视角是只读预览：不能点选或移动物体，可用滚轮调整视野。切回导演视角后再调度。</p>}
    <p id={keyboardHelpId} className="sr-only">先在清单选择物体。方向键移动选中物体，Shift加大步长，Alt加方向键转动视角，加减号缩放。V、R、S切换工具，Ctrl加Z撤销，Ctrl加Shift加Z重做。</p>
    <canvas ref={canvasRef} tabIndex={0} aria-label="导演台画面" aria-describedby={keyboardHelpId} onKeyDown={event => {
     if (!stage || mode === 'camera' || !['ArrowLeft','ArrowRight','ArrowUp','ArrowDown','+','-'].includes(event.key)) return;
     event.preventDefault();
     if (event.key === '+' || event.key === '-') replace({ ...stage, orbit: { ...stage.orbit, distance: Math.min(28, Math.max(2, stage.orbit.distance * (event.key === '+' ? .9 : 1.1))) } });
     else if (selected.length && !event.altKey) { const amount = event.shiftKey ? .5 : .1; replace(translateActors(stage, selected, { x: event.key === 'ArrowLeft' ? -amount : event.key === 'ArrowRight' ? amount : 0, y: 0, z: event.key === 'ArrowUp' ? -amount : event.key === 'ArrowDown' ? amount : 0 })); }
     else replace({ ...stage, orbit: { ...stage.orbit, yaw: stage.orbit.yaw + (event.key === 'ArrowLeft' ? -.1 : event.key === 'ArrowRight' ? .1 : 0), pitch: Math.min(1.15, Math.max(.12, stage.orbit.pitch + (event.key === 'ArrowUp' ? -.08 : event.key === 'ArrowDown' ? .08 : 0))) } });
    }} onPointerDown={onPointerDown} onPointerMove={onPointerMove} onPointerUp={() => { drag.current = null; }} onPointerCancel={() => { drag.current = null; }} />
   </div>
   <aside className="director-props" id="director-panel-props" role="tabpanel" aria-labelledby="director-tab-props" aria-label="对象属性">
    {!one && <div className="director-prop-block"><h2>片场</h2><p>选中左边的物体后，可以改位置、朝向、姿势和机位。</p><p>当前 {stage.actors.filter(item => item.kind === 'figure' || item.kind === 'crowd').length} 个角色，{stage.actors.filter(item => item.kind === 'camera').length} 台机位。</p></div>}
    {one && <div className="director-prop-block">
     <h2>{one.name}</h2>
     <label>名称<input value={one.name} maxLength={24} onChange={event => patchOne({ name: event.target.value })} /></label>
     {(one.kind === 'figure' || one.kind === 'crowd') && <label>姿势<select aria-label="姿势" value={one.pose} onChange={event => patchOne({ pose: event.target.value as Pose })}>{Object.entries(poseNames).map(([id, label]) => <option key={id} value={id}>{label}</option>)}</select></label>}
     {one.kind === 'crowd' && <label>人数<input aria-label="人数" type="range" min={2} max={8} value={one.crowd} onChange={event => patchOne({ crowd: Number(event.target.value) })} /><b>{one.crowd}</b></label>}
     {one.kind === 'camera' && <label>视野<input aria-label="视野" type="range" min={15} max={80} value={one.fov} onChange={event => patchOne({ fov: Number(event.target.value) })} /><b>{Math.round(one.fov)}°</b></label>}
     {one.kind === 'camera' && <button type="button" onClick={() => replace({ ...stage, activeCameraId: one.id, updatedAt: Date.now() })}>用这台机位预览</button>}
     {(one.kind === 'box' || one.kind === 'cylinder' || one.kind === 'figure') && <label>颜色<input aria-label="颜色" type="color" value={one.color} onChange={event => patchOne({ color: event.target.value })} /></label>}
     <div className="director-xyz">
      {(['x', 'y', 'z'] as const).map(axis => <label key={axis}>{axis.toUpperCase()}<DirectorNumberInput ariaLabel={`${one.name} ${axis}`} step={0.1} decimals={2} value={one.position[axis]} commit={value => patchOne({ position: { ...one.position, [axis]: value }, aim: { ...one.aim, [axis]: one.aim[axis] + (value - one.position[axis]) } })} /></label>)}
     </div>
     {one.kind !== 'camera' && <label>朝向<DirectorNumberInput ariaLabel="朝向" step={1} decimals={0} value={one.rotationY} commit={value => patchOne({ rotationY: value })} /></label>}
     {one.groupId && <label>编组名<input aria-label="编组名称" value={stage.groups.find(group => group.id === one.groupId)?.name ?? ''} maxLength={24} onChange={event => replace(renameGroup(stage, one.groupId as string, event.target.value))} /></label>}
    </div>}
    <div className="director-prop-block">
     <h2>轨迹</h2>
     <p>{stage.path.length ? `${stage.path.length} 个点` : '还没有轨迹。切到轨迹，在地面上点。'}</p>
     <label>机位高度<input aria-label="轨迹高度" type="range" min={0.6} max={3} step={0.1} value={stage.pathHeight} onChange={event => replace({ ...stage, pathHeight: Number(event.target.value), updatedAt: Date.now() })} /><b>{stage.pathHeight.toFixed(1)}</b></label>
     <label className="director-check"><input type="checkbox" checked={pathOn} onChange={event => setPathOn(event.target.checked)} />沿轨迹预览</label>
     {pathOn && <input aria-label="轨迹进度" type="range" min={0} max={100} value={pathT * 100} onChange={event => { setMode('camera'); setPathT(Number(event.target.value) / 100); }} />}
     <button type="button" disabled={!stage.path.length} onClick={() => replace(clearPath(stage))}><Minus size={14} />清除轨迹</button>
    </div>
    {!!shots.length && <div className="director-prop-block"><h2>站位参考</h2><div className="director-shots">{shots.map(url => <img key={url} src={url} alt="素模站位参考" />)}</div><p>这些是素模截图，不是成片。</p></div>}
    <p className="director-note">素模只负责站位和朝向。截下来的图可以当参考，不会自动生成画面。</p>
   </aside>
  </div>
 </div>;
}

function ActorRow({ item, selected, renaming, onSelect, onRename, onStartRename, onHide }: {
 item: Actor;
 selected: boolean;
 renaming: boolean;
 onSelect: (shift: boolean) => void;
 onRename: (value: string) => void;
 onStartRename: () => void;
 onHide: () => void;
}) {
 const [draft, setDraft] = useState(item.name);
 useEffect(() => { if (renaming) setDraft(item.name); }, [renaming, item.name]);
 return <div className={`director-row${selected ? ' is-on' : ''}${item.groupId ? ' is-child' : ''}`}>
  {renaming ? <input aria-label={`重命名${item.name}`} value={draft} maxLength={24} autoFocus onChange={event => setDraft(event.target.value)} onBlur={() => onRename(draft)} onKeyDown={event => { if (event.key === 'Enter') onRename(draft); }} /> : <button type="button" onClick={event => onSelect(event.shiftKey)} onDoubleClick={onStartRename}>{item.name}</button>}
  <button type="button" aria-label={item.hidden ? `显示${item.name}` : `隐藏${item.name}`} onClick={onHide}>{item.hidden ? <EyeOff size={15} /> : <Eye size={15} />}</button>
 </div>;
}
