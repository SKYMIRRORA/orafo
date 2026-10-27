import { useEffect, useState } from 'react';
import { Activity, ArrowDownUp, BrainCircuit, Bot, Users, Layers3 } from 'lucide-react';
import ModelManagement from './model-management';
import { useSession } from './auth-gate';
import Council from './council';
import PlatformConsole from './platform-console';
import TransferCenter from './transfer-center';
import CreativeTeamCenter from './creative-team-center';
import DeveloperAgentDirectory from './developer-agent-directory';
import { DEVELOPER_TOOLS, isDeveloper, type DeveloperTool } from '@/lib/orafo/developer-navigation';
import './developer-center.css';
import { FunctionHelp } from './function-help';
import { LoginMethodSettingsPanel } from './login-security';

const icons = { transfers: ArrowDownUp, council: BrainCircuit, agents: Bot, 'creative-team': Users, models: Layers3, console: Activity };

type Props = {
  tool: DeveloperTool;
  onSelect: (tool: DeveloperTool) => void;
  onOpenProject: (id: string) => void;
  onOpenAssets: () => void;
};

export default function DeveloperCenter(props: Props) {
  const { session, refreshDeveloperAccess } = useSession();
  const [check, setCheck] = useState<{ key: string; ready: boolean; failed: boolean } | null>(null);
  const [attempt, setAttempt] = useState(0);
  const key = `${session.workspace.id}:${session.user.id}:${props.tool}:${attempt}`;
  const developer = isDeveloper(session);
  useEffect(() => {
    if (!developer) return;
    let current = true;
    let turn = 0;
    const verify = () => {
      const request = ++turn;
      setCheck(null);
      refreshDeveloperAccess().then(ready => { if (current && request === turn) setCheck({ key, ready, failed: !ready }); }, () => { if (current && request === turn) setCheck({ key, ready: false, failed: true }); });
    };
    const visible = () => { if (document.visibilityState === 'visible') verify(); };
    verify();
    window.addEventListener('focus', verify);
    document.addEventListener('visibilitychange', visible);
    return () => { current = false; window.removeEventListener('focus', verify); document.removeEventListener('visibilitychange', visible); };
  // A fresh session can have the same actor/workspace IDs after concurrent
  // initial auth recovery. Its epoch invalidates the previous check, so verify
  // again instead of leaving the center on that stale request's false result.
  }, [key, developer, refreshDeveloperAccess, session]);
  if (!developer) return null;
  return <section className="developer-center" aria-label="开发者中心">
    <ToolNavigation tool={props.tool} onSelect={props.onSelect}/>
    {props.tool === 'console' && <LoginMethodSettingsPanel accessReady={check?.key === key && check.ready}/>}
    {check?.key === key && check.ready ? <DeveloperTools {...props}/> : <div className="developer-access-status" role="status">{check?.key === key && check.failed ? <><p>开发者权限暂时无法核对，可以重试。</p><button type="button" className="secondary-button" onClick={() => setAttempt(value => value + 1)}>重新核对</button></> : '正在核对开发者权限…'}</div>}
  </section>;
}

function ToolNavigation({ tool, onSelect }: Pick<Props, 'tool' | 'onSelect'>) {
  return <nav className="developer-tools" aria-label="开发者工具">
      <FunctionHelp topic={String(tool) === 'agents' ? 'developer-agents' : 'developer'}/>
      {DEVELOPER_TOOLS.map(item => {
        const Icon = icons[item.id];
        return <button key={item.id} type="button" aria-current={tool === item.id ? 'page' : undefined} onClick={() => onSelect(item.id)}><Icon size={16}/>{item.name}</button>;
      })}
  </nav>;
}

export function DeveloperTools({ tool, onOpenProject, onOpenAssets }: Props) {
  const { session } = useSession();
  if (!isDeveloper(session)) return null;
  return <div className="developer-tool-content">
    {tool === 'transfers' && <TransferCenter onOpenProject={onOpenProject} onOpenAssets={onOpenAssets}/>}
    {tool === 'council' && <Council key={`${session.workspace.id}:${session.user.id}`} owner={session.role === 'owner'} namespace={`${session.workspace.id}:${session.user.id}`}/>}
    {tool === 'agents' && <DeveloperAgentDirectory key={`${session.workspace.id}:${session.user.id}`} onOpenProject={onOpenProject}/>}
    {tool === 'creative-team' && <CreativeTeamCenter onOpenProject={onOpenProject}/>}
    {tool === 'models' && <ModelManagement key={`${session.workspace.id}:${session.user.id}`}/>}
    {tool === 'console' && <PlatformConsole key={`${session.workspace.id}:${session.user.id}`} onOpenProject={onOpenProject}/>}
  </div>;
}
