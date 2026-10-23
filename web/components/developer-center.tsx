import { useEffect, useState } from 'react';
import { Activity, ArrowDownUp, BrainCircuit } from 'lucide-react';
import { useSession } from './auth-gate';
import Council from './council';
import PlatformConsole from './platform-console';
import TransferCenter from './transfer-center';
import { DEVELOPER_TOOLS, isDeveloper, type DeveloperTool } from '@/lib/orafo/developer-navigation';
import './developer-center.css';

const icons = { transfers: ArrowDownUp, council: BrainCircuit, console: Activity };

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
  }, [key, developer, refreshDeveloperAccess]);
  if (!developer) return null;
  return <section className="developer-center" aria-label="开发者中心">
    <ToolNavigation tool={props.tool} onSelect={props.onSelect}/>
    {check?.key === key && check.ready ? <DeveloperTools {...props}/> : <div className="developer-access-status" role="status">{check?.key === key && check.failed ? <><p>开发者权限暂时无法核对，可以重试。</p><button type="button" className="secondary-button" onClick={() => setAttempt(value => value + 1)}>重新核对</button></> : '正在核对开发者权限…'}</div>}
  </section>;
}

function ToolNavigation({ tool, onSelect }: Pick<Props, 'tool' | 'onSelect'>) {
  return <nav className="developer-tools" aria-label="开发者工具">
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
    {tool === 'console' && <PlatformConsole onOpenProject={onOpenProject}/>}
  </div>;
}
