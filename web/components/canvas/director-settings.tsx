"use client";

import { useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { Info, Pencil, SlidersHorizontal, X } from 'lucide-react';
import { toast } from 'sonner';
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogTitle, DialogTrigger } from '@/components/ui/dialog';
import { budgetNotice } from '@/lib/orafo/account-controls';
import { useAccountControls } from '@/lib/orafo/use-account-controls';
import { AccountControlsStatus } from '../account-controls-status';
import { getBilling } from '@/lib/orafo/billing';
import { getDirectorNotificationPermission, prepareDirectorSound, readDirectorSettings, requestDirectorNotifications, saveDirectorSettings, subscribeDirectorSettings, type DirectorSettings as Settings } from '@/lib/orafo/director-settings';
import { softPreviewSaveLabel } from '@/lib/orafo/soft-preview-save-honesty';
import { useDirectorNotifications } from '@/lib/orafo/use-director-notifications';
import './director-settings.css';
import {ProjectBudgetSettings,ProjectBudgetMonitor} from './project-budget-settings';

const DEFAULTS: Settings = { browserNotifications: false, notificationSound: false };

function Toggle({ label, description, checked, disabled, onToggle }: { label: string; description: string; checked: boolean; disabled?: boolean; onToggle?: () => void }) {
 return <button type="button" className="director-settings-switch" role="switch" aria-label={label} aria-describedby={description} aria-checked={checked} disabled={disabled} onClick={onToggle}><span className="director-settings-track" aria-hidden="true"><span /></span></button>;
}

export function DirectorSettings({ projectId, branchId, projectTitle, onOpenAutomation }: { projectId: string; branchId?: string; projectTitle: string; onOpenAutomation?:()=>void }) {
 const [open, setOpen] = useState(false);
 const settings = useSyncExternalStore(subscribeDirectorSettings, readDirectorSettings, () => DEFAULTS);
 const {controls,client:controlsClient,state:controlsState,scopeKey,captureCurrent,retire}=useAccountControls();
 const [balance, setBalance] = useState<number | null>(null);
 const [balanceError, setBalanceError] = useState(false);
 const [thresholdForm,setThresholdForm]=useState({scope:'',editing:false,text:''});
 const editingThreshold=thresholdForm.scope===scopeKey&&thresholdForm.editing,thresholdDraft=thresholdForm.scope===scopeKey?thresholdForm.text:'';
 const setEditingThreshold=(editing:boolean)=>setThresholdForm(value=>({scope:scopeKey,editing,text:value.scope===scopeKey?value.text:''}));
 const setThresholdDraft=(text:string)=>setThresholdForm(value=>({scope:scopeKey,editing:value.scope===scopeKey&&value.editing,text}));
 const [permission, setPermission] = useState(getDirectorNotificationPermission);
 const [pending, setPending] = useState(false);
 const [message, setMessage] = useState('');
 const pendingRef = useRef(false);
 const close = useRef<HTMLButtonElement>(null);
 const notificationsOn = settings.browserNotifications && permission === 'granted';
 const soundSupported = typeof window !== 'undefined' && ('AudioContext' in window || 'webkitAudioContext' in window);
 useDirectorNotifications({ projectId, branchId: branchId ?? '', projectTitle, enabled: notificationsOn });

 useEffect(() => {
  const refresh = () => setPermission(getDirectorNotificationPermission());
  window.addEventListener('focus', refresh);
  document.addEventListener('visibilitychange', refresh);
  return () => { window.removeEventListener('focus', refresh); document.removeEventListener('visibilitychange', refresh); };
 }, []);
 useEffect(() => {
  if (!open) return;
  setPermission(getDirectorNotificationPermission());
  setMessage('');
  const frame = requestAnimationFrame(() => close.current?.focus({ preventScroll: true }));
  return () => cancelAnimationFrame(frame);
 }, [open]);
 useEffect(() => {
  if (!controls.budget.enabled) return;
  const assertCurrent=captureCurrent();
  let current = true;
  setBalanceError(false);
  void getBilling().then(account => {
    try{assertCurrent();}catch{return;}if (!current) return;
    if (typeof account.settledCredits !== 'number') { setBalance(null); return; }
    setBalance(account.settledCredits);
    const studioOver = account.settledCredits >= controls.budget.threshold;
    if (!studioOver) return;
    const key = `orafo:workspace-budget-notice:${controlsClient?.namespace}:${controls.budget.threshold}:${account.settledCredits}`;
    try { if (sessionStorage.getItem(key)) return; sessionStorage.setItem(key, '1'); } catch { /* The toast still appears in this view. */ }
    if (!document.querySelector('.director-settings-dialog')) toast.message(budgetNotice(account.settledCredits, controls.budget.threshold, true));
  }).catch(() => { try{assertCurrent();}catch{return;}if (current) { setBalance(null); setBalanceError(true); } });
  return () => { current = false; };
 }, [controls.budget.enabled, controls.budget.threshold, scopeKey]);
 // A saved sound preference still needs a gesture in a fresh browser page.
 useEffect(() => {
  if (!notificationsOn || !settings.notificationSound) return;
  const unlock = () => { void prepareDirectorSound(false); };
  window.addEventListener('pointerdown', unlock, { once: true });
  window.addEventListener('keydown', unlock, { once: true });
  return () => { window.removeEventListener('pointerdown', unlock); window.removeEventListener('keydown', unlock); };
 }, [notificationsOn, settings.notificationSound]);

 const save = (next: Settings) => {
  if (pendingRef.current) { setMessage(softPreviewSaveLabel('director', 'notReady')); return; }
  if (typeof next?.browserNotifications !== 'boolean' || typeof next.notificationSound !== 'boolean') { setMessage(softPreviewSaveLabel('director', 'empty')); return; }
  const wrote = saveDirectorSettings(next);
  const label = softPreviewSaveLabel('director', wrote ? 'success' : 'failure');
  setMessage(label);
  if (!wrote) toast.message(label);
 };
 const toggleNotifications = async () => {
  if (pendingRef.current) return;
  if (notificationsOn) { save({ browserNotifications: false, notificationSound: false }); return; }
  pendingRef.current = true;
  setPending(true);
  try {
   const result = await requestDirectorNotifications();
   setPermission(result);
   if (result === 'granted') {
    const wrote = saveDirectorSettings(readDirectorSettings());
    const label = softPreviewSaveLabel('director', wrote ? 'success' : 'failure');
    setMessage(label);
    if (!wrote) toast.message(label);
   } else setMessage(result === 'denied' ? '浏览器已阻止通知，请在网站权限中允许后再开启。' : result === 'unsupported' ? '当前浏览器不支持系统通知。' : result === 'default' ? '通知未开启，可以再次点击申请权限。' : softPreviewSaveLabel('director', 'failure'));
  } catch { setMessage('通知没有开启，可以再试一次。'); }
  finally { pendingRef.current = false; setPending(false); }
 };
 const saveControls = (next: typeof controls) => {
  if(!controlsClient)return;const current=captureCurrent();try{current();void controlsClient.save(next,current).catch(()=>undefined);}catch{/* Retired view. */}
 };
 const commitThreshold = () => {
  const value = Number(thresholdDraft);
  if (!Number.isInteger(value) || value < 1 || value > 10_000_000) { toast.message('阈值须为 1 到 10000000 的整数'); return; }
  saveControls({ ...controls, budget: { ...controls.budget, threshold: value } });
  setEditingThreshold(false);
 };
 const toggleSound = async () => {
  if (settings.notificationSound) { save({ ...settings, notificationSound: false }); return; }
  if (!await prepareDirectorSound()) { setMessage('浏览器暂时无法播放提示音，可以再试一次。'); return; }
  const current = readDirectorSettings();
  if (current.browserNotifications && getDirectorNotificationPermission() === 'granted') save({ ...current, notificationSound: true });
 };

 return <><ProjectBudgetMonitor projectId={projectId}/><Dialog open={open} onOpenChange={value=>{if(!value)retire();setOpen(value);}}>
  <DialogTrigger asChild><button type="button" className="workspace-director-trigger" aria-label="创作助手全局设置" title="创作助手全局设置"><SlidersHorizontal size={16} /></button></DialogTrigger>
  <DialogContent className="canvas-surface director-settings-dialog" showCloseButton={false} onOpenAutoFocus={event => { event.preventDefault(); close.current?.focus(); }} onKeyDown={event => event.stopPropagation()}>
   <header className="director-settings-heading"><DialogTitle>创作助手全局设置</DialogTitle><DialogClose asChild><button ref={close} type="button" aria-label="关闭全局设置"><X size={21} /></button></DialogClose></header>
   <DialogDescription className="sr-only">创作协作、积分预算及此浏览器的任务通知设置。通知在本工作台页面打开时生效。</DialogDescription>
   <div className="director-settings-body">
   <div className="director-settings-notice"><Info size={20} aria-hidden="true" /><p>{balanceError && controls.budget.enabled ? '工作室周期提醒已打开，这次没有读到已结算积分。可以关闭后再打开重试。本次生成仍要单独确认报价。' : budgetNotice(balance, controls.budget.threshold, controls.budget.enabled)}</p></div>
   <section className="director-settings-section" aria-labelledby="director-collaboration-heading">
    <h3 id="director-collaboration-heading">协作模式</h3>
    <div className="director-settings-row"><div><strong>自动准备偏好</strong><p id="director-auto-description">只保存准备偏好，不会自动派发。实际发送仍先确认报价，没有连续运行。</p></div><Toggle label="自动准备偏好" description="director-auto-description" checked={controls.generation === 'automatic'} disabled={!controlsClient||controlsState.revision===null||controlsState.phase==='saving'||!!controlsState.pending} onToggle={() => saveControls({ ...controls, generation: controls.generation === 'automatic' ? 'manual' : 'automatic' })} /></div>
    <div className="director-settings-row"><div><strong>工作室周期积分提醒</strong><p id="director-budget-description">按当前工作室本周期全部已结算积分提醒。与下方单个项目的已结算加仍冻结提醒分开保存；都不代替确认报价。</p></div><Toggle label="工作室周期积分提醒" description="director-budget-description" checked={controls.budget.enabled} disabled={!controlsClient||controlsState.revision===null||controlsState.phase==='saving'||!!controlsState.pending} onToggle={() => { saveControls({ ...controls, budget: { ...controls.budget, enabled: !controls.budget.enabled } }); setEditingThreshold(false); }} /></div>
    <div className="director-settings-threshold"><strong>工作室周期提醒阈值</strong><div aria-label="工作室周期提醒阈值">{editingThreshold ? <input autoFocus aria-label="工作室周期提醒阈值" inputMode="numeric" value={thresholdDraft} onChange={event => setThresholdDraft(event.target.value)} onKeyDown={event => { if (event.key === 'Enter') { event.preventDefault(); commitThreshold(); } }} /> : <span>{controls.budget.threshold}</span>}<button type="button" aria-label={editingThreshold?'保存工作室周期提醒阈值':'编辑工作室周期提醒阈值'} title={controls.budget.enabled ? '修改工作室本周期已结算积分提醒阈值' : '先打开工作室周期积分提醒'} disabled={!controls.budget.enabled||controlsState.phase==='saving'||!!controlsState.pending} onClick={() => { if(editingThreshold){commitThreshold();return;}setThresholdDraft(String(controls.budget.threshold)); setEditingThreshold(true); }}><Pencil size={16} /></button></div></div>
    <AccountControlsStatus captureCurrent={captureCurrent}/>
    <div className="director-settings-row is-automation"><div><strong>有界自动出图计划</strong><p id="director-bounded-description">普通分镜或图像卡每批2至4张，核对完整总报价后明确批准。未知暂停，不自动采用；剧本、视频和音频沿原制作入口。</p></div><button className="director-settings-action" type="button" disabled={!onOpenAutomation} onClick={()=>{retire();setOpen(false);onOpenAutomation?.();}}>准备自动出图计划</button></div>
   </section>
   <ProjectBudgetSettings key={projectId} projectId={projectId}/>
   <section className="director-settings-section director-settings-notifications" aria-labelledby="director-notification-heading">
    <h3 id="director-notification-heading">通知设置</h3>
    <div className="director-settings-row"><div><strong>浏览器通知</strong><p id="director-browser-description">{permission === 'unsupported' ? '当前浏览器不支持系统通知。' : permission === 'denied' ? '通知已被浏览器阻止，可在网站权限中重新允许。' : '开启后申请浏览器通知权限，任务完成或失败时提醒。'}</p></div><Toggle label="浏览器通知" description="director-browser-description" checked={notificationsOn} disabled={pending || permission === 'unsupported'} onToggle={() => { void toggleNotifications(); }} /></div>
    <div className={`director-settings-row${!notificationsOn || !soundSupported ? ' is-unavailable' : ''}`}><div><strong>通知声音</strong><p id="director-sound-description">{soundSupported ? '开启后，收到通知时播放提示音。' : '当前浏览器不支持提示音。'}</p></div><Toggle label="通知声音" description="director-sound-description" checked={notificationsOn && settings.notificationSound} disabled={!notificationsOn || !soundSupported || pending} onToggle={() => { void toggleSound(); }} /></div>
    {message && <p className="director-settings-feedback" role={message === softPreviewSaveLabel('director', 'failure') ? 'alert' : 'status'}>{message}</p>}
   </section>
   </div>
   <footer className="director-settings-footer"><span>通知仅在本工作台页面打开时生效</span><DialogClose asChild><button type="button">完成</button></DialogClose></footer>
  </DialogContent>
 </Dialog></>;
}
