import { StrictMode, useEffect, useRef, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { ScriptSetterWorkspace } from '@/components/canvas/script-setter-workspace';
import { previewScriptSetter } from '@/lib/orafo/script-setter-client';
import { api } from '@/lib/orafo/http';
import { activateSessionScope } from '@/lib/orafo/session-scope';
import type { CacheScope } from '@/lib/orafo/cache/scope';
import type { ScriptSetterPreview, ScriptSetterSelectionV2 } from '@/lib/orafo/script-setter-v2';
import { scriptSetterDraftScope } from '@/lib/orafo/script-setter-draft';
import '@/components/canvas/canvas-tokens.css';

const actorA = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1';
const actorB = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2';
const nodeA = '44444444-4444-4444-8444-444444444441';
const nodeB = '44444444-4444-4444-8444-444444444449';
const authorityA = 'dddddddd-dddd-4ddd-8ddd-ddddddddddd1';
const authorityB = 'dddddddd-dddd-4ddd-8ddd-ddddddddddd2';
const workspaceId = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1';
type Identity = { actorId: string; nodeId: string; authorityId: string };
const initialIdentity: Identity = { actorId: actorA, nodeId: nodeA, authorityId: authorityA };
const activate = (actorId: string) => {
  const csrfToken = `synthetic-script-setter-${actorId}`;
  activateSessionScope({ role: 'owner', developer: false, csrfToken,
    user: { id: actorId, name: actorId === actorA ? '隔离作者甲' : '隔离作者乙', role: 'owner' },
    workspace: { id: workspaceId, name: '隔离设定器工作室', role: 'owner' } });
  api.setCsrf(csrfToken);
};
activate(initialIdentity.actorId);

declare global {
  interface Window {
    scriptSetterFixture: {
      switchActor(): void;
      switchNode(): void;
      switchAuthority(): void;
      close(): void;
      open(): void;
      applyCast(key: string): void;
      setPending(runId: string, returnedId?: string): void;
      events: { kind: string; runId?: string; selection?: ScriptSetterSelectionV2; preview?: ScriptSetterPreview }[];
    };
  }
}

function Fixture() {
  const [identity, setIdentity] = useState(initialIdentity);
  const identityRef = useRef(identity); identityRef.current = identity;
  const [open, setOpen] = useState(true);
  const [events, setEvents] = useState<Window['scriptSetterFixture']['events']>([]);
  const [castIntent, setCastIntent] = useState<{ key: string; scopeKey: string }>();
  const [pendingRunId, setPendingRunId] = useState<string>(), [recoveredId, setRecoveredId] = useState<string>();
  const cacheScope: CacheScope = { schemaVersion: 1, authorityId: identity.authorityId, dataEpoch: '1', workspaceId, actorId: identity.actorId, accessEpoch: '1', serverTime: '2026-10-28T00:00:00Z' };
  const scope = { projectId: '11111111-1111-4111-8111-111111111111', branchId: '22222222-2222-4222-8222-222222222222', scriptEntityId: identity.nodeId };
  useEffect(() => {
    window.scriptSetterFixture = {
      switchActor: () => { const previous = identityRef.current, actorId = previous.actorId === actorA ? actorB : actorA; activate(actorId); setIdentity({ ...previous, actorId }); },
      switchNode: () => setIdentity(previous => ({ ...previous, nodeId: previous.nodeId === nodeA ? nodeB : nodeA })),
      switchAuthority: () => setIdentity(previous => ({ ...previous, authorityId: previous.authorityId === authorityA ? authorityB : authorityA })),
      close: () => setOpen(false), open: () => setOpen(true), events,
      applyCast: key => { const current = identityRef.current; setCastIntent({ key, scopeKey: JSON.stringify(scriptSetterDraftScope({ cacheScope: { ...cacheScope, actorId: current.actorId, authorityId: current.authorityId }, projectId: scope.projectId, branchId: scope.branchId, nodeId: current.nodeId })) }); },
      setPending: (runId, returnedId) => { setPendingRunId(runId); setRecoveredId(returnedId); },
    };
  }, [events]);
  return <main className="workspace-v2">
    <style>{`
      :root { --font-sans: "Microsoft YaHei", sans-serif; }
      body { margin: 0; background: #181818; color: #f0f0f0; font: 14px/1.5 var(--font-sans); }
      *, *::before, *::after { box-sizing: border-box; }
      button, input, select, textarea { font: inherit; color: inherit; }
      button { cursor: pointer; }
      .fixture-results { display: block; white-space: pre-wrap; }
    `}</style>
    <h1>真实剧本设定器隔离验收</h1>
    <output className="fixture-results" aria-label="当前验收主体">{JSON.stringify(identity)}</output>
    <output className="fixture-results" aria-label="实际设定回调">{JSON.stringify(events)}</output>
    {!open && <button onClick={() => setOpen(true)}>打开剧本设定器</button>}
    {open && <ScriptSetterWorkspace
      context={{ cacheScope, projectId: scope.projectId, branchId: scope.branchId, nodeId: identity.nodeId, characters: [
        { id: '44444444-4444-4444-8444-444444444442', title: '原角色林岚', revision: 7 },
        { id: '44444444-4444-4444-8444-444444444443', title: '原角色周衡', revision: 4 },
      ] }}
      onClose={() => setOpen(false)}
      onWrite={() => setEvents(previous => [...previous, { kind: 'write-manually' }])}
      onFromCast={() => setEvents(previous => [...previous, { kind: 'from-cast' }])}
      castIntent={castIntent}
      pendingRunId={pendingRunId}
      onRecover={async runId => { setEvents(previous => [...previous, { kind: 'recover', runId }]); return { accepted: true, runId: recoveredId ?? runId }; }}
      onPreview={async selection => {
        const preview = await previewScriptSetter(scope, selection);
        setEvents(previous => [...previous, { kind: 'preview', selection, preview }]);
        return preview;
      }}
      onSubmit={async (selection, preview) => {
        // This is an interface acceptance callback, not a Runtime fixture. The
        // App/Go tests verify its actual Run binding and server compilation.
        setEvents(previous => [...previous, { kind: 'submit', selection, preview }]);
        return { accepted: true, runId: 'cccccccc-cccc-4ccc-8ccc-ccccccccccc1' };
      }}
    />}
  </main>;
}

createRoot(document.getElementById('root')!).render(<StrictMode><Fixture /></StrictMode>);
