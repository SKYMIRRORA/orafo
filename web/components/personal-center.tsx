import { useEffect, useRef, useState } from 'react';
import { Activity, ChevronRight, HardDrive, HelpCircle, LogOut, Mail, UserRound } from 'lucide-react';
import { toast } from 'sonner';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import type { Session } from '@/lib/orafo/types';
import { storageBytes } from '@/lib/orafo/storage-space';
import { useUserProfile } from '@/lib/orafo/user-profile';
import { ROLE_LABEL } from '@/lib/orafo/account-access';
import { formatCredits, type BillingAccount } from '@/lib/orafo/billing';
import './personal-center.css';
import { WorkspaceTeamDialog } from './account-access';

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
export default function PersonalCenter(props: Props) {
 const [open,setOpen]=useState(false),[leaving,setLeaving]=useState(false);
 const [teamOpen,setTeamOpen]=useState(false);
 const lastHandledId=useRef('');
 useEffect(()=>{const request=props.navigationRequest;if(!request?.id||lastHandledId.current===request.id)return;lastHandledId.current=request.id;setOpen(false);setTeamOpen(true)},[props.navigationRequest?.id]);
 const panelRef=useRef<HTMLDivElement>(null);
 const [openVersion,setOpenVersion]=useState(0);
 const {account,session}=props;
 const {profile:displayProfile}=useUserProfile(session.user.id);
 const shownName=displayProfile?.displayName??session.user.name;
 const subscription=account?.subscription;
 const tier=account?.plans.find(p=>p.id===subscription?.tier);
 const go=(action:()=>void)=>{setOpen(false);action()};
 const signOut=async()=>{if(leaving)return;setLeaving(true);try{await props.onSignOut();setOpen(false)}catch{toast.error('退出前保存失败，请重试')}finally{setLeaving(false)}};
 return <><Popover open={open} onOpenChange={next=>{setOpen(next);if(next){setOpenVersion(version=>version+1);props.onRefresh()}}}>
  <PopoverTrigger asChild><button className="personal-trigger" aria-label="打开个人中心" aria-busy={leaving}><AccountAvatar name={shownName}/></button></PopoverTrigger>
  <PopoverContent key={openVersion} ref={panelRef} onOpenAutoFocus={event=>{event.preventDefault();panelRef.current?.scrollTo({top:0});panelRef.current?.querySelector<HTMLButtonElement>('button:not(:disabled)')?.focus({preventScroll:true})}} align="end" sideOffset={12} collisionPadding={12} className="personal-panel" aria-label="个人中心菜单">
   <button className="personal-identity" onClick={()=>go(props.onAccount??props.onSettings)}><AccountAvatar name={shownName}/><span><strong>{shownName}</strong><small>{session.workspace.name} · {ROLE_LABEL[session.role]??session.role}</small></span><ChevronRight size={16}/></button>
   <section className="personal-summary" aria-label="工作室账户概况">
    <div><span>会员</span><button onClick={()=>go(props.onMembership)}>{account?(tier?`${tier.name}会员`:'尚未开通'):'未读取'}<ChevronRight size={13}/></button></div>
    <div><span>积分余额</span><button onClick={()=>go(props.onManage)}>{account&&Number.isFinite(account.balance)&&account.balance>=0?formatCredits(account.balance):'—'}<ChevronRight size={13}/></button></div>
    <div className="personal-storage-summary"><button onClick={()=>go(props.onStorage??props.onAssets)}><HardDrive size={14}/>工作室存储<ChevronRight size={13}/></button><p>{account?.capacity?<><b>{storageBytes(account.capacity.storageUsedBytes)}</b> 已占用<span>预留 {storageBytes(account.capacity.storageReservedBytes)} / 上限 {storageBytes(account.capacity.storageBytesEffective)}</span></>:<span>空间信息未读取</span>}</p></div>
    {props.error&&<button className="personal-retry" onClick={props.onRefresh}>账户信息暂不可用，重试</button>}
   </section>
   <nav className="personal-menu" aria-label="个人中心功能">
    <button onClick={()=>go(props.onAccount??props.onSettings)}><UserRound size={17}/><span>个人中心</span><ChevronRight className="personal-chevron"/></button>
    <button onClick={()=>go(props.onMessages)}><Mail size={17}/><span>消息</span>{(props.messageUnread??0)>0&&<em className="personal-message-count">{props.messageUnread!>99?'99+':props.messageUnread}</em>}<ChevronRight className="personal-chevron"/></button>
    <button onClick={()=>go(props.onNotifications)}><Activity size={17}/><span>创作动态</span><ChevronRight className="personal-chevron"/></button>
    <button onClick={()=>go(props.onHelp)}><HelpCircle size={17}/><span>帮助与反馈</span><ChevronRight className="personal-chevron"/></button>
   </nav>
   <button className="personal-logout" disabled={leaving} onClick={()=>void signOut()}><LogOut size={16}/>{leaving?'正在保存并退出…':'退出登录'}</button>
  </PopoverContent>
 </Popover><WorkspaceTeamDialog open={teamOpen} owner={session.role==='owner'} onOpenChange={setTeamOpen}/></>;
}
