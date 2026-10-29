import { StrictMode, useEffect, useRef, useState } from 'react';
import { createRoot } from 'react-dom/client';
import DirectorConsole from '@/components/director/director-console';
import { CacheScopeProvider } from '@/lib/orafo/cache/use-input-draft';
import { activateSessionScope, suspendSessionScope } from '@/lib/orafo/session-scope';
import { directorStorageKey } from '@/lib/orafo/director-store';
import { cacheScopeNamespace, type CacheScope } from '@/lib/orafo/cache/scope';
import '@/app/globals.css';

const initial: CacheScope = { schemaVersion: 1, authorityId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', dataEpoch: '1', workspaceId: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb', actorId: 'cccccccc-cccc-4ccc-8ccc-cccccccccccc', accessEpoch: '1', serverTime: '2026-10-28T00:00:00Z' };
type Fault = 'none' | 'read' | 'write' | 'readback';
declare global {
 interface Window {
  directorFault?: Fault;
  directorWrites: { key: string; raw: string }[];
  directorFixture: { switchScope(change: Partial<CacheScope>): void; suspend(): void; resume(): void; open(host?: 'page' | 'overlay'): void; hold(): Promise<void>; release(): void; key(): string };
 }
}
const get = Storage.prototype.getItem, put = Storage.prototype.setItem;
let failReadback = false;
window.directorWrites = [];
Storage.prototype.getItem = function(key) {
 if (key.startsWith('orafo.director.boxes.v2:')) {
  if (window.directorFault === 'read' || failReadback) { failReadback = false; throw new DOMException('synthetic read denied', 'SecurityError'); }
 }
 return get.call(this, key);
};
Storage.prototype.setItem = function(key, raw) {
 if (key.startsWith('orafo.director.boxes.v2:')) {
  if (window.directorFault === 'write') throw new DOMException('synthetic quota', 'QuotaExceededError');
  put.call(this, key, raw); window.directorWrites.push({ key, raw });
  if (window.directorFault === 'readback') { failReadback = true; window.directorFault = 'none'; }
  return;
 }
 put.call(this, key, raw);
};

let credential = 0;
function activate(scope: CacheScope) {
 activateSessionScope({ csrfToken: `synthetic-director-${++credential}`, role: 'owner', developer: false, user: { id: scope.actorId, name: '隔离导演', role: 'owner' }, workspace: { id: scope.workspaceId, name: '隔离片场工作室', role: 'owner' } });
}
activate(initial);

function Fixture() {
 const [scope, setScope] = useState(initial), latest = useRef(scope); latest.current = scope;
 const [verified, setVerified] = useState(true), [open, setOpen] = useState(true), [host, setHost] = useState<'page' | 'overlay'>('page');
 const release = useRef<(() => void) | null>(null);
 useEffect(() => {
  window.directorFixture = {
   switchScope(change) { const next = { ...latest.current, ...change }; activate(next); setScope(next); setVerified(true); },
   suspend() { suspendSessionScope(); setVerified(false); },
   resume() { activate(latest.current); setVerified(true); },
   open(next = 'page') { setHost(next); setOpen(true); },
   key: () => directorStorageKey(latest.current),
   async hold() {
    let held!: () => void;
    const acquired = new Promise<void>(resolve => { held = resolve; });
    void navigator.locks.request('orafo:director-store:' + cacheScopeNamespace(latest.current), async () => { held(); await new Promise<void>(resolve => { release.current = resolve; }); });
    await acquired;
   },
   release() { release.current?.(); release.current = null; },
  };
 }, []);
 return <CacheScopeProvider value={verified ? scope : null}>{open ? <DirectorConsole key={host} overlay={host === 'overlay'} launch={host === 'overlay' ? 'latest' : 'shelf'} onClose={() => setOpen(false)} /> : <p>导演台已关闭</p>}</CacheScopeProvider>;
}
createRoot(document.getElementById('root')!).render(<StrictMode><Fixture /></StrictMode>);
