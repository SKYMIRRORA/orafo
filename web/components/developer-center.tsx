import { useEffect, useRef, useState } from 'react';
import { ChevronDown } from 'lucide-react';
import ModelManagement from './model-management';
import { useSession } from './auth-gate';
import Council from './council';
import PlatformConsole from './platform-console';
import TransferCenter from './transfer-center';
import CreativeTeamCenter from './creative-team-center';
import DeveloperAgentDirectory from './developer-agent-directory';
import { DEVELOPER_ACCESS_DENIED_COPY, DEVELOPER_TOOLS, isDeveloper, type DeveloperTool } from '@/lib/orafo/developer-navigation';
import { FunctionHelp } from './function-help';
import { LoginMethodSettingsPanel } from './login-security';
import './developer-center.css';

type Props = {
  tool: DeveloperTool | null;
  onSelect: (tool: DeveloperTool | null) => void;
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
  if (!developer) {
    return <section className="developer-home" aria-label="开发者中心" data-developer-access="denied">
      <div className="developer-overview-empty" role="status">
        <h2>参数台暂不可用</h2>
        <p>{DEVELOPER_ACCESS_DENIED_COPY}</p>
        <p>当前会话没有开发者权限，因此不显示参数台分区。这不是加载失败，也不会静默留白。</p>
      </div>
    </section>;
  }
  if (props.tool === null) return <DeveloperOverview onSelect={props.onSelect}/>;
  return <section className="developer-home" aria-label="开发者中心">
    <header className="developer-home-start"><DeveloperToolSelector tool={props.tool} onChange={props.onSelect}/></header>
    <div className="developer-home-meta"><FunctionHelp topic={props.tool === 'agents' ? 'developer-agents' : 'developer'}/></div>
    {props.tool === 'console' && <LoginMethodSettingsPanel accessReady={check?.key === key && check.ready}/>}
    {check?.key === key && check.ready ? <DeveloperTools {...props}/> : <div className={"developer-access-status" + (check?.key === key && check.failed ? " is-failed" : "")} role={check?.key === key && check.failed ? "alert" : "status"}>{check?.key === key && check.failed ? <><h2>开发者权限暂时无法核对</h2><p>可以重试；核对通过前不会打开工具内容。</p><button type="button" className="secondary-button" onClick={() => setAttempt(value => value + 1)}>重新核对</button></> : <p>正在核对开发者权限…</p>}</div>}
  </section>;
}

export function DeveloperToolSelector({ tool, onChange }: { tool: DeveloperTool; onChange: (tool: DeveloperTool) => void }) {
  return <label className="developer-tool-select"><select aria-label="开发者工具" value={tool} onChange={event => onChange(event.target.value as DeveloperTool)}>{DEVELOPER_TOOLS.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select><ChevronDown size={13} aria-hidden="true" /></label>;
}

export function DeveloperTypeNav({ tool, onChange }: { tool: DeveloperTool | null; onChange: (tool: DeveloperTool | null) => void }) {
  const navigation = useRef<HTMLElement>(null);
  useEffect(() => {
    const reveal = () => {
      const element = navigation.current, selected = element?.querySelector<HTMLElement>('[aria-current="page"]');
      if (!element || !selected) return;
      if (element.scrollWidth <= element.clientWidth) { element.scrollLeft = 0; return; }
      const nav = element.getBoundingClientRect(), item = selected.getBoundingClientRect();
      element.scrollLeft += item.left - nav.left - (element.clientWidth - item.width) / 2;
    };
    reveal();
    window.addEventListener('resize', reveal);
    return () => window.removeEventListener('resize', reveal);
  }, [tool]);
  return <nav ref={navigation} className="developer-type-nav" aria-label="开发者工具"><button type="button" aria-current={tool === null ? 'page' : undefined} onClick={() => onChange(null)}>总览</button>{DEVELOPER_TOOLS.map(item => <button key={item.id} type="button" aria-current={tool === item.id ? 'page' : undefined} onClick={() => onChange(item.id)}>{item.name}</button>)}</nav>;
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

// Lightweight landing for the developer center: what each tool does and the
// real entry, without fabricated runtime statistics. Old bookmarks pointing at
// removed sub-paths land here as well, so the six real entries are visible.
export const DEVELOPER_TOOL_PURPOSE: Record<DeveloperTool, string> = {
  transfers: '上传与下载记录、本浏览器交接与恢复。核对原件送达与取回，不改创作内容。',
  council: '项目例会日报、行动与人工处理历史。只读原报告，人工决定不自动执行。',
  agents: '系统智能体岗位目录与配置。按职责找成员，进入工作台配置、对话与专业运行。',
  'creative-team': '创作团队成员、配方与真实运行。管理定义版本、启用与试装配。',
  models: '模型资料、启停与说明维护。按原编号检索与核对编辑，不虚构价目。',
  console: '运行、用量、能力与健康观察。按原任务核对参数与费用来源。',
};

export function DeveloperOverview({ onSelect }: { onSelect: (tool: DeveloperTool | null) => void }) {
  return <section className="developer-home" aria-label="开发者中心">
    <div className="developer-overview">
      <header className="developer-overview-head"><h1>开发者中心</h1><p>维护入口集中在此。选择一项工具继续；指向已不存在入口的旧书签也会回到这里，六项工具都可直接进入。</p></header>
      {!DEVELOPER_TOOLS.length
        ? <div className="developer-overview-empty" role="status"><h2>当前没有可进入的工具</h2><p>开发者中心工具列表为空。这不是加载失败，本页不使用占位入口。</p></div>
        : <div className="developer-overview-grid">
            {DEVELOPER_TOOLS.map(item => <button key={item.id} type="button" className="developer-overview-card" onClick={() => onSelect(item.id)}><strong>{item.name}</strong><span>{DEVELOPER_TOOL_PURPOSE[item.id]}</span></button>)}
          </div>}
    </div>
  </section>;
}
