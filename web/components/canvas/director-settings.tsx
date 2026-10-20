"use client";

import { useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { Info, Pencil, SlidersHorizontal, X } from 'lucide-react';
import { toast } from 'sonner';
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogTitle, DialogTrigger } from '@/components/ui/dialog';
import { getDirectorNotificationPermission, prepareDirectorSound, readDirectorSettings, requestDirectorNotifications, saveDirectorSettings, subscribeDirectorSettings, type DirectorSettings as Settings } from '@/lib/orafo/director-settings';
import { useDirectorNotifications } from '@/lib/orafo/use-director-notifications';
import './director-settings.css';

const DEFAULTS: Settings = { browserNotifications: false, notificationSound: false };

function Toggle({ label, description, checked, disabled, onToggle }: { label: string; description: string; checked: boolean; disabled?: boolean; onToggle?: () => void }) {
 return <button type="button" className="director-settings-switch" role="switch" aria-label={label} aria-describedby={description} aria-checked={checked} disabled={disabled} onClick={onToggle}><span className="director-settings-track" aria-hidden="true"><span /></span></button>;
}

export function DirectorSettings({ projectId, branchId, projectTitle }: { projectId: string; branchId?: string; projectTitle: string }) {
 const [open, setOpen] = useState(false);
 const settings = useSyncExternalStore(subscribeDirectorSettings, readDirectorSettings, () => DEFAULTS);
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
 // A saved sound preference still needs a gesture in a fresh browser page.
 useEffect(() => {
  if (!notificationsOn || !settings.notificationSound) return;
  const unlock = () => { void prepareDirectorSound(false); };
  window.addEventListener('pointerdown', unlock, { once: true });
  window.addEventListener('keydown', unlock, { once: true });
  return () => { window.removeEventListener('pointerdown', unlock); window.removeEventListener('keydown', unlock); };
 }, [notificationsOn, settings.notificationSound]);

 const save = (next: Settings) => {
  if (!saveDirectorSettings(next)) toast.message('设置仅在当前页面生效，浏览器未能保存');
 };
 const toggleNotifications = async () => {
  if (pendingRef.current) return;
  if (notificationsOn) { save({ browserNotifications: false, notificationSound: false }); setMessage(''); return; }
  pendingRef.current = true;
  setPending(true);
  try {
   const result = await requestDirectorNotifications();
   setPermission(result);
   setMessage(result === 'denied' ? '浏览器已阻止通知，请在网站权限中允许后再开启。' : result === 'unsupported' ? '当前浏览器不支持系统通知。' : result === 'default' ? '通知未开启，可以再次点击申请权限。' : '');
  } catch { setMessage('通知没有开启，可以再试一次。'); }
  finally { pendingRef.current = false; setPending(false); }
 };
 const toggleSound = async () => {
  if (settings.notificationSound) { save({ ...settings, notificationSound: false }); return; }
  if (!await prepareDirectorSound()) { setMessage('浏览器暂时无法播放提示音，可以再试一次。'); return; }
  const current = readDirectorSettings();
  if (current.browserNotifications && getDirectorNotificationPermission() === 'granted') save({ ...current, notificationSound: true });
 };

 return <Dialog open={open} onOpenChange={setOpen}>
  <DialogTrigger asChild><button type="button" className="workspace-director-trigger" aria-label="创作助手全局设置" title="创作助手全局设置"><SlidersHorizontal size={16} /></button></DialogTrigger>
  <DialogContent className="canvas-surface director-settings-dialog" showCloseButton={false} onOpenAutoFocus={event => { event.preventDefault(); close.current?.focus(); }} onPointerDown={event => event.stopPropagation()} onKeyDown={event => event.stopPropagation()}>
   <header className="director-settings-heading"><DialogTitle>创作助手全局设置</DialogTitle><DialogClose asChild><button ref={close} type="button" aria-label="关闭全局设置"><X size={21} /></button></DialogClose></header>
   <DialogDescription className="sr-only">创作协作、积分预算及此浏览器的任务通知设置。通知在本工作台页面打开时生效。</DialogDescription>
   <div className="director-settings-body">
   <div className="director-settings-notice"><Info size={20} aria-hidden="true" /><p>生成已按价目冻结积分。项目积分预算提醒仍不可用。</p></div>
   <section className="director-settings-section" aria-labelledby="director-collaboration-heading">
    <h3 id="director-collaboration-heading">协作模式</h3>
    <div className="director-settings-row"><div><strong>自动生成图片/视频/音频/剧本</strong><p id="director-auto-description">当前生成由输入框与节点工具发起，暂不支持连续自动生成。</p><small>尚未接入</small></div><Toggle label="自动生成图片/视频/音频/剧本" description="director-auto-description" checked={false} disabled /></div>
    <div className="director-settings-row"><div><strong>积分预算管理</strong><p id="director-budget-description">积分消耗统计尚未接入，暂不能按项目累计消耗提醒。</p></div><Toggle label="积分预算管理" description="director-budget-description" checked={false} disabled /></div>
    <div className="director-settings-threshold"><strong>提醒阈值设置</strong><div aria-label="积分预算阈值"><span>1000</span><button type="button" aria-label="编辑积分预算阈值" title="积分消耗统计接入后开放" disabled><Pencil size={16} /></button></div></div>
   </section>
   <section className="director-settings-section director-settings-notifications" aria-labelledby="director-notification-heading">
    <h3 id="director-notification-heading">通知设置</h3>
    <div className="director-settings-row"><div><strong>浏览器通知</strong><p id="director-browser-description">{permission === 'unsupported' ? '当前浏览器不支持系统通知。' : permission === 'denied' ? '通知已被浏览器阻止，可在网站权限中重新允许。' : '开启后申请浏览器通知权限，任务完成或失败时提醒。'}</p></div><Toggle label="浏览器通知" description="director-browser-description" checked={notificationsOn} disabled={pending || permission === 'unsupported'} onToggle={() => { void toggleNotifications(); }} /></div>
    <div className={`director-settings-row${!notificationsOn || !soundSupported ? ' is-unavailable' : ''}`}><div><strong>通知声音</strong><p id="director-sound-description">{soundSupported ? '开启后，收到通知时播放提示音。' : '当前浏览器不支持提示音。'}</p></div><Toggle label="通知声音" description="director-sound-description" checked={notificationsOn && settings.notificationSound} disabled={!notificationsOn || !soundSupported || pending} onToggle={() => { void toggleSound(); }} /></div>
    {message && <p className="director-settings-feedback" role="status">{message}</p>}
   </section>
   </div>
   <footer className="director-settings-footer"><span>通知仅在本工作台页面打开时生效</span><DialogClose asChild><button type="button">完成</button></DialogClose></footer>
  </DialogContent>
 </Dialog>;
}
