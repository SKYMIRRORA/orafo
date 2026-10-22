import { ChevronDown, FolderOpen, Layers, SlidersHorizontal, UserRound } from 'lucide-react';
import { ModelStatus } from './model-status';
import { hookEnablementLabel } from '../lib/orafo/agent-hooks';
import type { Capability, Usage } from '../lib/orafo/runtime';
import './workspace-settings.css';

export function WorkspaceOverview({ userName, role, workspaceName, projects, assets, model, onHooks }: {
  userName: string;
  role: string;
  workspaceName: string;
  projects: number;
  assets: number;
  model: { capabilities: Capability[]; usage: Usage } | 'error' | null;
  onHooks: () => void;
}) {
  const roleLabel = role === 'owner' ? '所有者' : role === 'editor' ? '编辑者' : role === 'viewer' ? '查看者' : role === 'reviewer' ? '审阅者' : role;
  return <div className="workspace-overview" id="workspace-settings-studio" role="tabpanel" aria-labelledby="workspace-settings-tab-studio">
    <section className="workspace-account" aria-label="当前账户">
      <span className="workspace-account-mark" aria-hidden="true">{userName.slice(0, 1) || <UserRound size={20} />}</span>
      <div><h2>{userName}</h2><p>{roleLabel}<span aria-hidden="true"> · </span>{workspaceName}</p></div>
    </section>
    <section className="workspace-settings-section" aria-labelledby="workspace-overview-heading">
      <header><h2 id="workspace-overview-heading">工作室概览</h2><p>当前工作室中已读取的项目与素材。</p></header>
      <dl className="workspace-overview-counts"><div><dt><FolderOpen size={17} />项目</dt><dd>{projects}<span>个</span></dd></div><div><dt><Layers size={17} />素材</dt><dd>{assets}<span>项</span></dd></div></dl>
      <div className="workspace-settings-row"><div><h3>Hooks</h3><p>查看创作过程中启用的自动动作。</p></div><button type="button" onClick={onHooks}><SlidersHorizontal size={16} />{hookEnablementLabel()}</button></div>
      <div className="workspace-settings-row"><div><h3>界面外观</h3><p>当前使用炭黑底色与薄荷绿操作。</p></div><span className="workspace-appearance" aria-label="炭黑与薄荷绿"><i /><i /></span></div>
    </section>
    <section className="workspace-settings-section" aria-labelledby="workspace-capabilities-heading">
      <header><h2 id="workspace-capabilities-heading">模型与用量</h2><p>能力状态与已记录用量以当前服务返回为准。</p></header>
      {model === 'error' ? <p className="workspace-settings-status" role="status">用量暂时取不到，请关闭设置后重新打开。</p> : model ? <details className="workspace-capabilities"><summary><span>查看能力与用量明细</span><ChevronDown size={17} /></summary><ModelStatus capabilities={model.capabilities} usage={model.usage} /></details> : <p className="workspace-settings-status" role="status">正在读取模型能力与用量…</p>}
    </section>
    <p className="workspace-settings-note">项目和文稿保存在这台机器的工作室中。画布里改过的内容会保留，未改过的内容跟随原文更新。</p>
  </div>;
}
