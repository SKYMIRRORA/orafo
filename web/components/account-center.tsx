import { useEffect, useState } from 'react';
import { Activity, ArrowUpRight, Check, Coins, Copy, FolderOpen, Gem, HardDrive, HelpCircle, KeyRound, LogOut, Mail, RefreshCw, Settings2, Users } from 'lucide-react';
import { toast } from 'sonner';
import { ROLE_LABEL } from '@/lib/orafo/account-access';
import { formatCredits, getBilling, type BillingAccount } from '@/lib/orafo/billing';
import type { Session } from '@/lib/orafo/types';
import { storageBytes } from '@/lib/orafo/storage-space';
import { announceUserProfile, profileNameError, ProfileSaveError, saveUserProfile, useUserProfile, type UserProfile } from '@/lib/orafo/user-profile';
import { AccessKeyDialog, WorkspaceTeamDialog } from './account-access';
import { AccountAvatar } from './personal-center';
import { LoginContactsPanel } from './login-security';
import { AccountSecurityPanel } from './account-security-panel';
import './account-card-theme.css';
import './account-center.css';

export type AccountCenterProps = {
 session: Session;
 onSettings: () => void;
 onAssets: () => void;
 onStorage: () => void;
 onNotifications: () => void;
 onMessages: () => void;
 messageUnread?: number;
 onHelp: () => void;
 onSignOut: () => Promise<void>;
 onMembership: () => void;
 onTopup: () => void;
 onManage: () => void;
};

function known(value: number | undefined) { return value === undefined || !Number.isFinite(value) || value < 0 ? '—' : formatCredits(value); }
function expiry(value: string | undefined) {
 if (!value) return '';
 const date = new Date(value);
 return Number.isNaN(date.getTime()) ? '有效期未读取' : `${date.toLocaleDateString('zh-CN')} 到期`;
}

export default function AccountCenter(props: AccountCenterProps) {
 const { session } = props;
 const [account, setAccount] = useState<BillingAccount | null>(null);
 const [loading, setLoading] = useState(true);
 const [error, setError] = useState(false);
 const [version, setVersion] = useState(0);
 const [panel, setPanel] = useState<'keys' | 'team' | null>(null);
 const [leaving, setLeaving] = useState(false);
 const [copied, setCopied] = useState(false);
 const profileState = useUserProfile(session.user.id);
 const [editing, setEditing] = useState(false);
 const [editBase, setEditBase] = useState<UserProfile | null>(null);
 const [displayDraft, setDisplayDraft] = useState('');
 const [profileSaving, setProfileSaving] = useState(false);
 const [profileMessage, setProfileMessage] = useState('');
 const shownName=profileState.profile?.displayName??session.user.name;
 useEffect(() => {
  let cancelled = false;
  setLoading(true); setError(false); setAccount(null); setCopied(false);
  getBilling().then(value => { if (!cancelled) setAccount(value); }).catch(() => { if (!cancelled) setError(true); }).finally(() => { if (!cancelled) setLoading(false); });
  return () => { cancelled = true; };
 }, [session.workspace.id, session.user.id, version]);
 useEffect(() => {
  const refresh = () => setVersion(value => value + 1);
  window.addEventListener('focus', refresh);
  window.addEventListener('orafo:billing-updated', refresh);
  return () => { window.removeEventListener('focus', refresh); window.removeEventListener('orafo:billing-updated', refresh); };
 }, []);
 const subscription = account?.subscription;
 const tier = account?.plans.find(plan => plan.id === subscription?.tier);
 async function saveDisplayName() {
  if (!editBase || profileSaving) return;
  setProfileSaving(true); setProfileMessage('');
  try {
   const result=await saveUserProfile(editBase,displayDraft);
   announceUserProfile(result.profile); setEditBase(result.profile); setEditing(false);
   setProfileMessage(result.recovered?'已回读确认当前显示名称。':'显示名称已保存，登录名称保持不变。');
  } catch (error) {
   if (error instanceof ProfileSaveError) {
    setProfileMessage(error.message);
    if(error.latest){announceUserProfile(error.latest);setEditBase(error.latest);}
   } else setProfileMessage('个人资料未保存，输入已保留。');
  } finally { setProfileSaving(false); }
 }
 async function copyId() {
  try { await navigator.clipboard.writeText(session.user.id); setCopied(true); toast.success('账户 ID 已复制'); }
  catch { toast.error('复制失败，可以选择下方账户 ID 手动复制'); }
 }
 async function signOut() {
  if (leaving) return;
  setLeaving(true);
  try { await props.onSignOut(); }
  catch { toast.error('退出前保存失败，请重试'); }
  finally { setLeaving(false); }
 }
 return <main className="account-center account-card-surface" aria-label="个人中心">
  <header className="account-heading"><div><p>账号与工作室</p><h1>个人中心</h1><p className="account-heading-description">账户资料、会员与账单在此管理。工作室 Hooks 与用量请点「工作室设置」打开设置对话框，两边入口已交叉链接。</p></div><div className="account-heading-actions"><button className="account-text-button account-refresh" aria-label="刷新账户信息" disabled={loading} onClick={()=>setVersion(value=>value+1)}><RefreshCw size={16}/></button><button className="account-text-button" onClick={props.onSettings}><Settings2 size={16}/>工作室设置</button></div></header>
  <section className="account-identity-card account-surface-card" aria-label="账户资料">
  <section className="account-profile" aria-label="当前账号">
   <AccountAvatar name={shownName} className="account-avatar"/>
   <div><h2>{shownName}</h2><p>{session.workspace.name}<span>{ROLE_LABEL[session.role] ?? session.role}</span></p></div>
   <button className="account-text-button" disabled={leaving||profileSaving} onClick={()=>void signOut()}><LogOut size={15}/>{leaving?'正在保存并退出…':'退出登录'}</button>
  </section>
  <section className="account-display-profile" aria-label="个人显示名称">
   {editing?<form onSubmit={event=>{event.preventDefault();void saveDisplayName()}}>
    <label htmlFor="account-display-name">显示名称</label><div className="account-display-editor"><input id="account-display-name" autoFocus value={displayDraft} disabled={profileSaving} aria-describedby="account-display-note" onChange={event=>setDisplayDraft(event.target.value)}/><button className="account-text-button" type="submit" disabled={profileSaving||!!profileNameError(displayDraft)}>{profileSaving?'正在保存…':'保存名称'}</button><button className="account-text-button" type="button" disabled={profileSaving} onClick={()=>{setEditing(false);setProfileMessage('')}}>取消</button></div>
    <details><summary>显示名称说明</summary><p id="account-display-note">1至40个字符，仅用于个人中心和头像。登录仍使用「{session.user.name}」。</p></details>{editBase&&<p>当前资料名称：{editBase.displayName}。保存基于版本 {editBase.revision}，冲突时保留输入。</p>}
   </form>:<div className="account-display-view"><span>登录名称：{session.user.name}</span><button type="button" className="account-inline-button" disabled={!profileState.profile} onClick={()=>{setEditBase(profileState.profile);setDisplayDraft(profileState.profile?.displayName??'');setProfileMessage('');setEditing(true)}}>修改显示名称</button></div>}
   {profileState.error&&<p className="account-profile-message" role="status">{profileState.error}<button type="button" onClick={profileState.refresh}>重新读取</button></p>}
   {profileMessage&&<p className="account-profile-message" role="status">{profileMessage}</p>}
  </section>
  <div className="account-id"><span>账户 ID</span><code>{session.user.id}</code><button onClick={()=>void copyId()} aria-label="复制账户 ID">{copied?<Check size={15}/>:<Copy size={15}/>}</button></div>
  </section>
  {error&&<div className="account-read-error" role="status"><span>会员、积分和空间信息暂时无法读取。</span><button onClick={()=>setVersion(value=>value+1)}><RefreshCw size={14}/>重新读取</button></div>}
  <section className="account-resources" aria-label="工作室账户资源" aria-busy={loading}>
   <div className="account-resource account-resource-membership account-surface-hero"><div className="account-resource-title"><h2><Gem size={16}/>会员</h2><button onClick={props.onMembership}>查看方案<ArrowUpRight size={14}/></button></div><strong>{account?(tier?`${tier.name}会员`:'尚未开通会员'):loading?'读取中…':'未读取'}</strong><p>{subscription?`${subscription.source==='developer'?'开发者套餐 · ':''}${expiry(subscription.endsAt)}`:account?'查看各档创作权益与生效用量':'账户信息读取后显示真实权益'}</p><button className="account-inline-button" onClick={props.onManage}>订阅与订单<ArrowUpRight size={14}/></button></div>
   <div className="account-resource account-surface-card"><div className="account-resource-title"><h2><Coins size={16}/>积分余额</h2><button onClick={props.onTopup}>充值<ArrowUpRight size={14}/></button></div><strong>{known(account?.balance)}<small> 点</small></strong><dl className="account-credit-details"><div><dt>会员积分</dt><dd>{known(account?.subscriptionCredits)}</dd></div><div><dt>充值积分</dt><dd>{known(account?.topupCredits)}</dd></div><div><dt>今日与体验积分</dt><dd>{known(account?.allowanceCredits)}</dd></div></dl></div>
   <div className="account-resource account-surface-card"><div className="account-resource-title"><h2><HardDrive size={16}/>工作室存储</h2><button onClick={props.onStorage}>管理空间<ArrowUpRight size={14}/></button></div><strong>{account?.capacity?storageBytes(account.capacity.storageUsedBytes):'—'}<small> 已占用</small></strong><p>{account?.capacity?`上传预留 ${storageBytes(account.capacity.storageReservedBytes)} · 生效上限 ${storageBytes(account.capacity.storageBytesEffective)}`:'空间信息读取后显示实际占用与上传预留'}</p><button className="account-inline-button" onClick={props.onAssets}>浏览资产<ArrowUpRight size={14}/></button></div>
  </section>
  <section className="account-workspace" aria-labelledby="account-workspace-title"><div className="account-section-title"><h2 id="account-workspace-title">工作室</h2></div><div className="account-management-list"><button className="account-surface-card" onClick={()=>setPanel('team')}><Users size={20}/><span><strong>工作室成员</strong><small>{account?.capacity?`${account.capacity.memberCount} 位成员 · ${account.capacity.members} 个生效名额`:'查看成员与角色'}</small></span><ArrowUpRight size={16}/></button><button className="account-surface-card" onClick={()=>setPanel('keys')}><KeyRound size={20}/><span><strong>访问密钥</strong><small>{session.role==='owner'?'查看密钥与授权范围':'查看或停用本人的密钥'}</small></span><ArrowUpRight size={16}/></button></div></section>
  <section className="account-support account-surface-card" aria-labelledby="account-support-title"><div className="account-section-title"><h2 id="account-support-title">创作与支持</h2></div><div className="account-links" aria-label="创作与支持入口">
   <button onClick={props.onAssets}><FolderOpen size={18}/>资产<ArrowUpRight size={14}/></button>
   <button onClick={props.onStorage}><HardDrive size={18}/>存储空间<ArrowUpRight size={14}/></button>
   <button onClick={props.onMessages}><Mail size={18}/>消息{(props.messageUnread??0)>0&&<span className="account-unread">{props.messageUnread!>99?'99+':props.messageUnread}</span>}<ArrowUpRight size={14}/></button>
   <button onClick={props.onNotifications}><Activity size={18}/>创作动态<ArrowUpRight size={14}/></button>
   <button onClick={props.onHelp}><HelpCircle size={18}/>帮助与反馈<ArrowUpRight size={14}/></button>
  </div></section>
  <LoginContactsPanel session={session}/>
  <AccountSecurityPanel session={session}/>
  <details><summary>工作室资源说明</summary><p className="account-footnote">会员、积分与存储属于当前工作室。生成与采用仍需在对应项目中确认。</p></details>
  <AccessKeyDialog open={panel==='keys'} owner={session.role==='owner'} onOpenChange={open=>{if(!open){setPanel(null);setVersion(value=>value+1)}}}/>
  <WorkspaceTeamDialog open={panel==='team'} owner={session.role==='owner'} onOpenChange={open=>{if(!open){setPanel(null);setVersion(value=>value+1)}}}/>
 </main>;
}
