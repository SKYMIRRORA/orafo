"use client";

import { useEffect, useRef, useState } from 'react';
import { RefreshCw, X } from 'lucide-react';
import './frontend-update-notice.css';

export function FrontendUpdateNotice() {
 const seen = useRef<string | null>(null);
 const [available, setAvailable] = useState(false);
 useEffect(() => {
  let stopped = false;
  let pending = false;
  const controller = new AbortController();
  const check = async () => {
   if (pending || document.visibilityState === 'hidden') return;
   pending = true;
   try {
    let response = await fetch('/__orafo/frontend-delivery', { cache: 'no-store', signal: controller.signal });
    if (!response.ok || !response.headers.get('content-type')?.includes('application/json')) response = await fetch('/frontend-delivery.json', { cache: 'no-store', signal: controller.signal });
    if (!response.ok || !response.headers.get('content-type')?.includes('application/json')) return;
    const current: unknown = await response.json();
    const release = current && typeof current === 'object' && 'release' in current ? current.release : null;
    if (stopped || typeof release !== 'string' || !/^[a-f0-9]{64}$/.test(release)) return;
    if (seen.current === null) seen.current = release;
    else if (seen.current !== release) { seen.current = release; setAvailable(true); }
   } catch { /* A normal dev server has no delivery endpoint. */ }
   finally { pending = false; }
  };
  void check();
  const timer = window.setInterval(() => void check(), 45_000);
  const onVisible = () => { void check(); };
  window.addEventListener('focus', onVisible);
  document.addEventListener('visibilitychange', onVisible);
  return () => { stopped = true; controller.abort(); window.clearInterval(timer); window.removeEventListener('focus', onVisible); document.removeEventListener('visibilitychange', onVisible); };
 }, []);
 if (!available) return null;
 return <aside className="frontend-update-notice" role="status" aria-label="界面更新">
  <RefreshCw size={18}/><div><strong>界面有更新</strong><span>先保存正在编辑的内容，再刷新查看。</span></div>
  <button type="button" onClick={() => window.location.reload()}>刷新界面</button>
  <button type="button" className="frontend-update-dismiss" aria-label="稍后刷新" onClick={() => setAvailable(false)}><X size={16}/></button>
 </aside>;
}
