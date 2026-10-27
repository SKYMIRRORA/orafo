import { useState } from 'react';
import { createRoot } from 'react-dom/client';
import { WorkspaceAssistant, type WorkspaceAssistantProps } from '@/components/canvas/workspace-assistant';
import { disabledInputDraftSnapshot } from '@/lib/orafo/cache/input-draft';
import '@/components/canvas/canvas-tokens.css';
import '@/components/canvas/canvas-surfaces.css';

const fixtureStyles = `
 body { margin: 0; background: #181818; color: #f0f0f0; font: 14px sans-serif; }
 *, *::before, *::after { box-sizing: border-box; }
 button { font: inherit; border: 0; cursor: pointer; background: none; }
 button:disabled { cursor: not-allowed; }
 button, textarea { color: inherit; }
 .fixture-controls { display: flex; flex-wrap: wrap; gap: 8px; padding: 8px; }
 .fixture-host { position: relative; height: 720px; width: 560px; max-width: 100vw; }
 .fixture-host .workspace-assistant { inset: 0; width: 100%; }
 .fixture-events { display: block; white-space: pre-wrap; }
`;

function App() {
 const [instruction, setInstruction] = useState('保留尚未发送的创作要求');
 const [mode, setMode] = useState<WorkspaceAssistantProps['mode']>('general');
 const [busy, setBusy] = useState(false);
 const [locked, setLocked] = useState(false);
 const [events, setEvents] = useState<string[]>([]);
 const record = (event: string) => setEvents(rows => [...rows, event]);
 const none = () => undefined;
 return <main className="workspace-v2">
  <style>{fixtureStyles}</style>
  <div className="fixture-controls">
   <button onClick={() => setBusy(value => !value)}>切换运行状态</button>
   <button onClick={() => setLocked(value => !value)}>切换草稿权限</button>
  </div>
  <output className="fixture-events" aria-label="实际回调">{events.join('\n')}</output>
  <div className="fixture-host">
   <WorkspaceAssistant
    projectId="compose-project"
    branchId="compose-branch"
    targetId="compose-node"
    title="当前镜头"
    kind="shot"
    prompt="原描述"
    image=""
    mode={mode}
    onMode={next => { setMode(next); record(`mode:${next}`); }}
    instruction={instruction}
    onInstruction={setInstruction}
    mentions={[{ id: 'reference-node', title: '雨夜车站', kind: 'scene' }]}
    messages={[]}
    activeConversationId="original-thread"
    scriptId="original-script"
    conversations={[]}
    blockedConversationCards={[]}
    onConversation={() => false}
    busy={busy}
    issues={[]}
    onSend={() => record('send')}
    onCancel={() => record('cancel')}
    onApply={() => record('adopt')}
    onDiscard={none}
    onOpenScript={() => record('script')}
    onPrepare={() => record('prepare')}
    onEdit={() => record('edit')}
    onReset={none}
    onFocus={() => record('focus')}
    onGenerate={() => record('generate')}
    generateBlocked="生成前仍须核价并确认"
    onProgress={() => record('progress')}
    onFocusTask={none}
    onMention={id => record(`mention:${id}`)}
    onCreationSkill={id => record(`skill:${id}`)}
    summary={{ running: 0, failed: 0, waiting: 0, items: [] }}
    history={{
     draft: {
      snapshot: { text: instruction, saved: true, error: null, alternatives: [] },
      onRestore: none,
      server: {
       ...disabledInputDraftSnapshot,
       status: 'saved',
       text: instruction,
       canSubmit: !locked,
       canEdit: !locked,
       refresh: async () => undefined,
       chooseLocal: none,
       chooseRemote: none,
      },
     },
    }}
   />
  </div>
 </main>;
}

createRoot(document.getElementById('root')!).render(<App />);
