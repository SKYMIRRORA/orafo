import { useState } from 'react';
import { createRoot } from 'react-dom/client';
import { StudioShell, StudioSidebar } from '@/components/studio-sidebar';
import { StudioSecondaryNav } from '@/components/studio-secondary-nav';
import { StudioShellModeSwitch } from '@/components/studio-shell-mode-switch';
import { SidebarTrigger } from '@/components/ui/sidebar';
import { CanvasAddMenu } from '@/components/canvas/canvas-chrome';
import type { StudioShellMode } from '@/lib/orafo/studio-shell-mode';
import '@/app/globals.css';
import '@/components/canvas/workspace-shell.css';

// Component navigation only. This fixture neither authenticates nor calls an API.
function Fixture() {
  const params = new URLSearchParams(location.search);
  const [view, setView] = useState('home');
  const [mode, setMode] = useState<StudioShellMode>(params.get('mode') === 'bot' ? 'bot' : 'agent');
  const [action, setAction] = useState('none');
  const [canvasMenu, setCanvasMenu] = useState(false);
  const developer = params.get('developer') === 'true';
  const navigate = (next: string) => { setView(next); setAction('navigate:' + next); };
  return <StudioShell className="app-shell is-library">
    <StudioSidebar view={view as 'home'} developer={developer} owner={true} workspaceName="隔离导航验收" unreadMessages={3}
      onNavigate={navigate} onNew={() => setAction('new')} onCanvas={() => setAction('blank')} onAssets={() => navigate('assets')}
      onHelp={() => setAction('help')} onAccount={() => setAction('settings')} />
    <div className="app-main">
      <header className="topbar"><SidebarTrigger aria-label="打开侧栏" /><strong>四入口隔离验收</strong></header>
      <StudioSecondaryNav view={view} onNavigate={navigate} onCommunity={() => setAction('community')}
        onNew={() => setAction('new')} onBlank={() => setAction('blank')} />
      <main className="dashboard" style={{padding: 24}}>
        <StudioShellModeSwitch mode={mode} onChange={setMode} />
        <h1>{view}</h1>
        <p>此页只渲染实际导航组件与回调，未接共享服务。</p>
        {view === 'projects' && <button type="button" className="secondary-button" onClick={() => navigate('editor')}>进入隔离项目工作台</button>}
        {view === 'editor' && <div style={{position: 'relative', minHeight: 600}}>
          <button type="button" className="secondary-button" aria-label="项目工作台添加" onClick={() => setCanvasMenu(true)}>添加</button>
          {canvasMenu && <div className="canvas-place" style={{position: 'relative', left: 0, top: 0}}><CanvasAddMenu onPick={next => { setAction('canvas:' + next); setCanvasMenu(false); }} onClose={() => setCanvasMenu(false)} /></div>}
        </div>}
        <output data-testid="view">{view}</output><output data-testid="mode">{mode}</output><output data-testid="action">{action}</output>
      </main>
    </div>
  </StudioShell>;
}

createRoot(document.getElementById('root')!).render(<Fixture />);
