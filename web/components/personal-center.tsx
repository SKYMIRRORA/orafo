import { useEffect, useRef, useState } from 'react';
import { Bell, ChevronRight, Copy, Gift, HelpCircle, LogOut, Mail, Moon, Plug, ReceiptText, Stamp, Sun, UserRound } from 'lucide-react';
import { toast } from 'sonner';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import type { Session } from '@/lib/orafo/types';
import { formatCredits, formatStorage, type BillingAccount } from '@/lib/orafo/billing';
import { AccessKeyDialog, WorkspaceTeamDialog } from './account-access';
import { TierMark } from './billing-marks';
import './personal-center.css';

export type PersonalCenterActions = {
 session: Session;
 onSettings: () => void;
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

function Avatar() { return <span className="personal-avatar" aria-hidden="true"><i><b>··</b><em>⌣</em></i></span>; }

export default function PersonalCenter(props: Props) {
 const [open,setOpen]=useState(false),[leaving,setLeaving]=useState(false),[panel,setPanel]=useState<null|'keys'|'team'>(null);
 const panelRef=useRef<HTMLDivElement>(null);
 const [openVersion,setOpenVersion]=useState(0);
 const lastHandledId=useRef('');
 useEffect(()=>{
  const request=props.navigationRequest;
  if(!request?.id||lastHandledId.current===request.id)return;
  lastHandledId.current=request.id;setOpen(false);setPanel('team');
 },[props.navigationRequest?.id]);
 const {account,session}=props;
 const subscription=account?.subscription;
 const tier=account?.plans.find(p=>p.id===subscription?.tier);
 const go=(action:()=>void)=>{setOpen(false);action()};
 const value=(amount:number|undefined)=>amount===undefined?'—':formatCredits(amount);
 const copy=async()=>{try{await navigator.clipboard.writeText(session.user.id);toast.success('账户 UUID 已复制')}catch{toast.error('复制失败，请在个人中心查看账户 ID')}};
 const signOut=async()=>{if(leaving)return;setLeaving(true);try{await props.onSignOut();setOpen(false)}catch{toast.error('退出前保存失败，请重试')}finally{setLeaving(false)}};
 return <><Popover open={open} onOpenChange={next=>{setOpen(next);if(next){setOpenVersion(version=>version+1);props.onRefresh()}}}><PopoverTrigger asChild><button className="personal-trigger" aria-label="打开个人中心" aria-busy={leaving}><Avatar/></button></PopoverTrigger><PopoverContent key={openVersion} ref={panelRef} onOpenAutoFocus={event=>{event.preventDefault();panelRef.current?.scrollTo({top:0});panelRef.current?.querySelector<HTMLButtonElement>('button:not(:disabled)')?.focus({preventScroll:true})}} align="end" sideOffset={12} collisionPadding={12} className="personal-panel" aria-label="个人中心菜单">
  <div className="personal-identity"><Avatar/><div className="personal-identity-text"><strong>{session.user.name}</strong><div><button onClick={()=>void copy()} aria-label="复制账户 UUID" title={session.user.id}>UUID <Copy size={12}/></button><span>|</span><button onClick={()=>{setOpen(false);setPanel('keys')}}>Access key <ChevronRight size={13}/></button></div></div><button className="personal-team" onClick={()=>{setOpen(false);setPanel('team')}}>＋ 工作室成员</button></div>
  <section className={`personal-membership${tier?` is-${tier.id}`:''}`}><div>{tier&&<TierMark id={tier.id} size={22}/>}<strong>{tier?`${tier.name}会员`:'尚未开通会员'}</strong>{subscription&&<span>{new Date(subscription.endsAt).toLocaleDateString('zh-CN')} 到期</span>}<button onClick={()=>go(props.onMembership)}>{tier?'查看会员':'开通会员'}</button></div><progress aria-label="本周期会员积分" max={subscription?.monthlyCredits||1} value={account?.subscriptionCredits??0}/><footer><span>{subscription?.source==='developer'?'开发者套餐 · 每 31 天发放积分':subscription?'会员积分每 31 天发放':'为创作选择合适的积分方案'}</span><button onClick={()=>go(props.onMembership)}>查看方案</button></footer></section>
  <section className="personal-credits"><div><button className="personal-balance" onClick={()=>go(props.onManage)}>积分余额 <b>{value(account?.balance)}</b> 点 <ChevronRight size={13}/></button><button onClick={()=>go(props.onTopup)}>充值</button><span className="personal-divider">|</span><button disabled title="先扣即将到期的积分，顺序固定">设置消耗顺序</button></div><p>会员订阅积分 {value(account?.subscriptionCredits)} 点 <span>|</span> 通用充值积分 {value(account?.topupCredits)} 点</p><p className="personal-muted">今日与体验积分 {value(account?.allowanceCredits)} 点</p>{props.error?<button className="personal-retry" onClick={props.onRefresh}>积分信息暂不可用，点击重试</button>:<small>生成时按价目冻结积分，确认失败原数退回。</small>}</section>
  <section className="personal-storage"><div><span>存储空间</span><button onClick={()=>go(props.onAssets)}>管理资产</button></div>{account?.capacity?<><p><strong>{formatStorage(account.capacity.storageUsedBytes+account.capacity.storageReservedBytes)}</strong><span> / {formatStorage(account.capacity.storageBytesEffective)}</span></p><p className="personal-muted">同时生成 {account.capacity.generationConcurrent} 项 · 成员 {account.capacity.memberCount}/{account.capacity.members} · 密钥 {account.capacity.tokenCount}/{account.capacity.tokens}</p></>:<p><strong>未读取</strong><span> / 会员信息返回后显示配额</span></p>}</section>
  <nav className="personal-menu" aria-label="个人中心功能"><button onClick={()=>go(props.onSettings)}><UserRound/><span>个人中心</span><ChevronRight className="personal-chevron"/></button><button onClick={()=>go(props.onManage)}><ReceiptText/><span>订阅与订单</span><ChevronRight className="personal-chevron"/></button><button disabled><Gift/><span>权益兑换</span><small>暂未开放</small></button><div className="personal-mode" title="目前仅支持深色外观"><Moon/><span>模式切换</span><div aria-label="当前使用深色外观" className="personal-mode-switch"><Sun/><span><Moon/></span></div></div><button disabled><Stamp/><span>AI 水印设置</span><small>暂未接入</small></button><button disabled><Plug/><span>ORAFO Plugin</span><small>暂未接入</small></button><button onClick={()=>go(props.onNotifications)}><Bell/><span>通知</span><ChevronRight className="personal-chevron"/></button><button onClick={()=>go(props.onMessages)}><Mail/><span>消息</span>{(props.messageUnread??0)>0&&<em className="personal-message-count">{props.messageUnread!>99?'99+':props.messageUnread}</em>}<ChevronRight className="personal-chevron"/></button><button onClick={()=>go(props.onHelp)}><HelpCircle/><span>帮助与反馈</span><ChevronRight className="personal-chevron"/></button><button disabled={leaving} onClick={()=>void signOut()}><LogOut/><span>{leaving?'正在保存并退出…':'退出登录'}</span></button></nav>
 </PopoverContent></Popover><AccessKeyDialog open={panel==='keys'} owner={session.role==='owner'} onOpenChange={next=>{if(!next)setPanel(null)}} /><WorkspaceTeamDialog open={panel==='team'} owner={session.role==='owner'} onOpenChange={next=>{if(!next)setPanel(null)}} /></>;
}
