"use client";

import { useEffect, useState, type ReactNode } from 'react';
import { ModelStatus } from './model-status';
import { getCapabilities, getUsage, type Capability, type Usage } from '@/lib/orafo/runtime';
import { ArrowUpRight, FolderOpen, Layers, Settings2, ShieldCheck } from 'lucide-react';
import './workspace-settings.css';
import './account-card-theme.css';

export function WorkspaceOverview({ userName, workspaceName, owner, projectCount, hooksLabel, onAssets, onHooks, onAccount, children }: {
 userName: string;
 workspaceName: string;
 owner: boolean;
 projectCount: number;
 hooksLabel: string;
 onAssets: () => void;
 onHooks: () => void;
 onAccount?: () => void;
 children: ReactNode;
}) {
 return <section className="workspace-overview account-card-surface" aria-label="工作室概况">
  <div className="workspace-overview-identity workspace-team-banner">
   <div className="workspace-overview-identity-main"><span className="workspace-overview-avatar" aria-hidden="true">{userName.slice(0, 1)}</span><div><span className="workspace-overview-kicker">当前工作室身份</span><strong>{userName}</strong><span>{workspaceName}</span></div></div>
   <small><ShieldCheck size={14}/>{owner ? '所有者' : '工作室成员'}</small>
  </div>
  <div className="workspace-overview-resources account-surface-card" aria-label="工作室资源">
   <div className="workspace-resource-metric"><FolderOpen size={18}/><span>当前项目</span><strong>{projectCount}<small>个</small></strong></div>
   <button type="button" className="workspace-resource-action" onClick={onAssets}><Layers size={18}/><span>创作素材</span><strong>按项目查看<ArrowUpRight size={16}/></strong></button>
   {onAccount && <button type="button" className="workspace-resource-action" onClick={onAccount}><Settings2 size={18}/><span>个人中心</span><strong>账户与账单<ArrowUpRight size={16}/></strong></button>}
  </div>
  <section className="workspace-overview-preferences account-surface-card" aria-label="工作室偏好">
   <h2>工作室偏好</h2>
   <button type="button" onClick={onHooks}><span className="workspace-overview-option-icon"><Settings2 size={18}/></span><span><strong>创作流程 Hooks</strong><small>{hooksLabel}</small></span><ArrowUpRight size={16}/></button>
   <div className="workspace-overview-appearance"><span>界面外观</span><span><i/>炭黑与薄荷绿</span></div>
  </section>
  <details className="workspace-overview-usage account-surface-card"><summary>用量与模型状态</summary><div>{children}</div></details>
  <p className="workspace-overview-note">此处是工作室设置：资源概览、Hooks 与用量。账户资料、会员与账单在个人中心（#account），两边字段不共用同一表单。</p>
 </section>;
}


type UsageState = { capabilities: Capability[]; usage: Usage } | 'error' | null;

// Keep retry state inside the settings view so a UI refresh does not change
// the creator page's hook signature or reset its existing editing state.
export function WorkspaceUsage({ initial }: { initial: UsageState }) {
 const [state, setState] = useState<UsageState>(initial);
 const [version, setVersion] = useState(0);
 useEffect(() => {
  if (version === 0) { setState(initial); return; }
  let active = true;
  setState(null);
  Promise.all([getCapabilities(), getUsage()]).then(([capabilities, usage]) => { if (active) setState({ capabilities, usage }); }, () => { if (active) setState('error'); });
  return () => { active = false; };
 }, [initial, version]);
 if (state === 'error') return <div className="workspace-overview-load" role="alert"><span>用量与模型状态暂时无法读取</span><button type="button" onClick={() => setVersion(value => value + 1)}>重新读取</button></div>;
 if (state) return <ModelStatus capabilities={state.capabilities} usage={state.usage}/>;
 return <div className="workspace-overview-skeleton" role="status"><span className="sr-only">正在读取用量与模型状态</span><i/><i/><i/></div>;
}
