import { useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { Activity, ChevronRight, Copy, Gift, HelpCircle, LogOut, Mail, Moon, Plug, ReceiptText, Stamp, Sun, UserRound } from 'lucide-react';
import { toast } from 'sonner';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import type { Session } from '@/lib/orafo/types';
import { storageBytes } from '@/lib/orafo/storage-space';
import { useUserProfile } from '@/lib/orafo/user-profile';
import { ROLE_LABEL } from '@/lib/orafo/account-access';
import { formatCredits, type BillingAccount } from '@/lib/orafo/billing';
import './personal-center.css';
import { type AccountPanel } from '@/lib/orafo/account-controls';
import { useAccountControls } from '@/lib/orafo/use-account-controls';
import { AccountControlsStatus } from './account-controls-status';
import {PersonalToolsDialog,type PersonalToolsPane} from './personal-tools-dialog';
import { AccessKeyDialog, WorkspaceTeamDialog } from './account-access';
import { PersonalControlDialog } from './personal-controls';
import { TierMark } from './billing-marks';
import { BRAND_PLUGIN_LABEL } from '@/lib/brand';

export type PersonalCenterActions = {
 session: Session;
 onSettings: () => void;
 onAccount?: () => void;
 onStorage?: () => void;
 onAssets: () => void;
 onNotifications: () => void;
 onMessages: () => void;
 messageUnread?: number;
 onHelp: () => void;
 onSignOut: () => Promise<void>;
};
type Props = PersonalCenterActions & {
 account: BillingAccount | null;
 error: boolean;
 onRefresh: () => void;
 onMembership: () => void;
 onTopup: () => void;
 onManage: () => void;
 navigationRequest?: { id: string; target: 'team' };
};
export function AccountAvatar({ name, className = '' }: { name: string; className?: string }) {
 return <span className={`personal-avatar ${className}`} aria-hidden="true">{Array.from(name.trim())[0] || '我'}</span>;
}
function PersonalMenuAvatar() {
 return <span className="personal-legacy-avatar" aria-hidden="true"><i><b>··</b><em>⌣</em></i></span>;
}
export default function PersonalCenter(props: Props) {
 const [open,setOpen]=useState(false),[leaving,setLeaving]=useState(false);
 const [teamOpen,setTeamOpen]=useState(false);
 const [keysOpen,setKeysOpen]=useState(false);
 const [panel,setPanel]=useState<AccountPanel|null>(null);
 const {captureCurrent,retire}=useAccountControls();
 const openPanel=(next:AccountPanel)=>{retire();setOpen(false);setPanel(next)};
 const [tools,setTools]=useState<{open:boolean;pane:PersonalToolsPane}>({open:false,pane:'appearance'});
 const lastHandledId=useRef('');
 useEffect(()=>{const request=props.navigationRequest;if(!request?.id||lastHandledId.current===request.id)return;lastHandledId.current=request.id;setOpen(false);setKeysOpen(false);setTeamOpen(true)},[props.navigationRequest?.id]);

 const panelRef=useRef<HTMLDivElement>(null);
 const [openVersion,setOpenVersion]=useState(0);
 const {account,session}=props;
 const {profile:displayProfile}=useUserProfile(session.user.id);
 const shownName=displayProfile?.displayName??session.user.name;
 const subscription=account?.subscription;
 const tier=account?.plans.find(p=>p.id===subscription?.tier);
 const go=(action:()=>void)=>{retire();setOpen(false);action()};
 const openTools=(pane:PersonalToolsPane)=>go(()=>setTools({open:true,pane}));
 useEffect(()=>{const listener=(event:Event)=>{const pane=(event as CustomEvent<{pane?:string}>).detail?.pane;if(!['appearance','watermark','skills','plugins','redeem','credits'].includes(pane??''))return;setOpen(false);setTools({open:true,pane:pane as PersonalToolsPane})};window.addEventListener('orafo:open-personal-tools',listener);return()=>window.removeEventListener('orafo:open-personal-tools',listener)},[]);
 const value=(amount:number|undefined)=>amount===undefined||!Number.isFinite(amount)||amount<0?'—':formatCredits(amount);
 const copy=async()=>{try{await navigator.clipboard.writeText(session.user.id);toast.success('账户 UUID 已复制')}catch{toast.error('复制失败，请在个人中心查看账户 ID')}};
 const signOut=async()=>{if(leaving)return;setLeaving(true);try{await props.onSignOut();setOpen(false)}catch{toast.error('退出前保存失败，请重试')}finally{setLeaving(false)}};
 return <><Popover open={open} onOpenChange={next=>{if(!next)retire();setOpen(next);if(next){setOpenVersion(version=>version+1);props.onRefresh()}}}>
  <PopoverTrigger asChild><button className="personal-trigger" aria-label="打开个人中心" aria-busy={leaving}><PersonalMenuAvatar/></button></PopoverTrigger>
  <PopoverContent key={openVersion} ref={panelRef} onOpenAutoFocus={event=>{event.preventDefault();panelRef.current?.scrollTo({top:0});panelRef.current?.querySelector<HTMLButtonElement>('button:not(:disabled)')?.focus({preventScroll:true})}} align="end" sideOffset={12} collisionPadding={12} className="personal-panel" aria-label="个人中心菜单">
   <div className="personal-identity"><PersonalMenuAvatar/><div className="personal-identity-text"><button type="button" className="personal-name-link" onClick={()=>go(props.onAccount??props.onSettings)} title={`${session.workspace.name} · ${ROLE_LABEL[session.role]??session.role}`}><strong>{shownName}</strong></button><div><button type="button" onClick={()=>void copy()} aria-label="复制账户 UUID" title={session.user.id}>UUID <Copy size={12}/></button><span>|</span><button type="button" onClick={()=>{setOpen(false);setTeamOpen(false);setKeysOpen(true)}}>Access key <ChevronRight size={13}/></button></div></div><button type="button" className="personal-team" onClick={()=>{setOpen(false);setKeysOpen(false);setTeamOpen(true)}}>＋ 工作室成员</button></div>
   <section className={`personal-membership${tier?` is-${tier.id}`:''}`} aria-label="会员方案"><div>{tier&&<TierMark id={tier.id} size={22}/>}<strong>{account?(tier?`${tier.name}会员`:'尚未开通会员'):'会员信息未读取'}</strong>{subscription&&<span>{new Date(subscription.endsAt).toLocaleDateString('zh-CN')} 到期</span>}<button type="button" onClick={()=>go(props.onMembership)}>{tier?"查看会员":account?.paymentReady?"开通会员":"查看方案（支付未开通）"}</button></div><progress aria-label="本周期会员积分" max={subscription?.monthlyCredits||1} value={account?.subscriptionCredits??0}/><footer><span>{subscription?.source==='developer'?'开发者套餐 · 每 31 天发放积分':subscription?'会员积分每 31 天发放':'为创作选择合适的积分方案'}</span><button type="button" onClick={()=>go(props.onMembership)}>查看方案</button></footer></section>
   <section className="personal-credits" aria-label="积分余额"><div><button type="button" className="personal-balance" onClick={()=>go(props.onManage)}>积分余额 <b>{value(account?.balance)}</b> 点 <ChevronRight size={13}/></button><button type="button" onClick={()=>go(props.onTopup)} title={account?.paymentReady?undefined:"在线支付尚未开通"}>{account?.paymentReady?"充值":"积分（支付未开通）"}</button><span className="personal-divider">|</span><button type="button" onClick={()=>openPanel('order')}>设置消耗顺序</button></div><p>会员订阅积分 {value(account?.subscriptionCredits)} 点 <span>|</span> 通用充值积分 {value(account?.topupCredits)} 点</p><p className="personal-muted">今日与体验积分 {value(account?.allowanceCredits)} 点</p>{props.error?<button type="button" className="personal-retry" onClick={props.onRefresh}>账户信息暂不可用，点击重试</button>:<small>生成时按价目冻结积分，确认失败原数退回。</small>}</section>
   <section className="personal-storage" aria-label="工作室存储"><div><span>存储空间</span><span className="personal-storage-actions">{props.onStorage&&<button type="button" onClick={()=>go(props.onStorage!)}>管理空间</button>}<button type="button" onClick={()=>go(props.onAssets)}>管理资产</button></span></div>{account?.capacity?<><p><strong>{storageBytes(account.capacity.storageUsedBytes)}</strong><span>已占用 / 上限 {storageBytes(account.capacity.storageBytesEffective)}</span></p><p className="personal-muted">上传预留 {storageBytes(account.capacity.storageReservedBytes)} · 同时生成 {account.capacity.generationConcurrent} 项</p><p className="personal-muted">成员 {account.capacity.memberCount}/{account.capacity.members} · 密钥 {account.capacity.tokenCount}/{account.capacity.tokens}</p></>:<p><strong>未读取</strong><span> / 账户信息返回后显示配额</span></p>}</section>
   <nav className="personal-menu" aria-label="个人中心功能">
    <button type="button" aria-label="个人中心" onClick={()=>go(props.onAccount??props.onSettings)}><UserRound/><span>个人中心</span><ChevronRight className="personal-chevron"/></button>
    <button type="button" onClick={()=>go(props.onManage)}><ReceiptText/><span>订阅与订单</span><ChevronRight className="personal-chevron"/></button>
    <button type="button" className="personal-mode" onClick={()=>openTools('appearance')}><Moon/><span>外观设置</span><ChevronRight className="personal-chevron"/></button>
    {session.role==='owner'&&<button type="button" onClick={()=>openPanel('redeem')}><Gift/><span>权益兑换</span><ChevronRight className="personal-chevron"/></button>}
    <button type="button" onClick={()=>openPanel('watermark')}><Stamp/><span>AI 水印设置</span><ChevronRight className="personal-chevron"/></button>
    <button type="button" onClick={()=>openPanel('plugin')}><Plug/><span>{BRAND_PLUGIN_LABEL}</span><ChevronRight className="personal-chevron"/></button>
    <details className="personal-upcoming"><summary>私有创作与导出</summary><button type="button" onClick={()=>openTools('skills')}><Stamp/><span>私有技能</span><ChevronRight className="personal-chevron"/></button><button type="button" onClick={()=>openTools('plugins')}><Plug/><span>工作流扩展</span><ChevronRight className="personal-chevron"/></button><button type="button" onClick={()=>openTools('watermark')}><Stamp/><span>导出副本水印</span><ChevronRight className="personal-chevron"/></button>{session.role==='owner'&&<button type="button" onClick={()=>openTools('redeem')}><Gift/><span>签发码兑换</span><ChevronRight className="personal-chevron"/></button>}</details>
    <button type="button" aria-label="创作动态" onClick={()=>go(props.onNotifications)}><Activity/><span>创作动态</span><ChevronRight className="personal-chevron"/></button>
    <button type="button" aria-label={props.messageUnread?`消息，${props.messageUnread} 条未读`:'消息'} onClick={()=>go(props.onMessages)}><Mail/><span>消息</span>{(props.messageUnread??0)>0&&<em className="personal-message-count">{props.messageUnread!>99?'99+':props.messageUnread}</em>}<ChevronRight className="personal-chevron"/></button>
    <button type="button" aria-label="帮助与反馈" onClick={()=>go(props.onHelp)}><HelpCircle/><span>帮助与反馈</span><ChevronRight className="personal-chevron"/></button>
    <button type="button" disabled={leaving} onClick={()=>void signOut()}><LogOut/><span>{leaving?'正在保存并退出…':'退出登录'}</span></button>
   <AccountControlsStatus captureCurrent={captureCurrent}/>
   </nav>
  </PopoverContent>
 </Popover><PersonalControlDialog panel={panel} owner={session.role==='owner'} redemptionConfigured={account?.redemptionConfigured} onClose={()=>setPanel(null)}/><PersonalToolsDialog key={session.workspace.id+':'+session.user.id} open={tools.open} pane={tools.pane} onOpenChange={open=>setTools(previous=>({...previous,open}))} session={session} onRefresh={props.onRefresh}/><AccessKeyDialog open={keysOpen} owner={session.role==='owner'} onOpenChange={setKeysOpen}/><WorkspaceTeamDialog open={teamOpen} owner={session.role==='owner'} onOpenChange={setTeamOpen}/></>;
}
