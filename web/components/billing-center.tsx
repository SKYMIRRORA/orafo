import { useEffect, useLayoutEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { ArrowRight, Check, ChevronDown, Copy, Database, FolderOpen, KeyRound, Layers3, RefreshCw, Users, Zap } from 'lucide-react';
import { toast } from 'sonner';
import { FunctionHelp } from './function-help';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { buyBilling, cancelBilling, checkoutFor, formatCredits as count, formatMoney as money, formatStorage, topupPrice, type BillingAccount, type BillingPlan, type MembershipCapacity } from '@/lib/orafo/billing';

import { BillingPlanIntentClient, EMPTY_PLAN_INTENT_STATE } from '@/lib/orafo/billing-plan-intent';
import { useAccountControls } from '@/lib/orafo/use-account-controls';
import { useEditorDraft } from '@/lib/orafo/use-editor-draft';
import { membershipPlanChoice, resolvePlanIntentChoice } from '@/lib/orafo/billing-plan-choice';
import { billingManageHonestyNote } from '@/lib/orafo/billing-ledger-honesty';
import { FilmMark, LedgerMark, PictureMark, PouchMark, PriceMark, RealmsMark, PlanMark, TierMark, TopupMark } from './billing-marks';
import {readBillingEstimates,type BillingEstimates} from '@/lib/orafo/billing-estimates';
import {listBillingOrders,type BillingOrder} from '@/lib/orafo/billing';

import './billing-center.css';
import './billing-membership.css';
import PersonalCenter, { type PersonalCenterActions } from './personal-center';
import { BRAND_NAME } from '@/lib/brand';

type Tab = 'membership'|'topup'|'manage';
export type BillingNavigationRequest = { id: string; target: 'membership'|'topup'|'orders'|'team' };
type Selection = {kind:'subscription'|'topup';tier?:string;cycle?:string;credits:number;amount:number;name:string};
const topupPacks = [[100000,'灵感补给','drop'],[200000,'日常创作','pages'],[300000,'持续创作','loop'],[600000,'项目启动','start'],[1200000,'重度创作','dense'],[2400000,'无忧创作','open']] as const;
const permissionRows: {label: string; cell: (cap: MembershipCapacity) => string}[] = [
 {label: '同时生成', cell: cap => `${cap.generationConcurrent} 项`},
 {label: '10 分钟生成', cell: cap => `${cap.generationPer10Min} 次`},
 {label: '同时听写或转写', cell: cap => `${cap.dictationConcurrent} 项`},
 {label: '10 分钟听写', cell: cap => `${cap.dictationPer10Min} 次`},
 {label: '10 分钟转写', cell: cap => `${cap.transcriptionPer10Min} 次`},
 {label: '工作室空间', cell: cap => formatStorage(cap.storageBytesEffective)},
 {label: '成员，含所有者', cell: cap => `${cap.members} 人`},
 {label: '编辑', cell: cap => cap.editors === 0 ? '不能邀请' : `${cap.editors} 名`},
 {label: '密钥', cell: cap => cap.tokens === 0 ? '不能签发' : cap.tokenWrite ? `可写，最多 ${cap.tokens} 把` : `只读 ${cap.tokens} 把`},
 {label: '素材检查', cell: cap => cap.inspectConcurrent === 0 ? '不能新建' : `${cap.inspectConcurrent} 项`},
];

const planCopy: Record<string, { title: string; description: string }> = {
 chenghuai: { title: '让灵感开始', description: '为初次探索准备，把脑海中的想法变成第一份作品。' },
 yishi: { title: '留一点时间创作', description: '为日常创作者准备，让文字与画面的练习持续发生。' },
 yufeng: { title: '让创作更进一步', description: '为持续创作准备，兼顾个人项目与小团队的协作。' },
 lingxu: { title: '从想法到系列', description: '为密集制作准备，给多项目和系列内容留足空间。' },
 yuhua: { title: '放开创作的尺度', description: '为高频创作准备，支持更多任务与更完整的团队。' },
};

function MembershipPlan({plan,cycle,subscribed,capacity,selected,busy,owner,paymentReady,onChoose,onNotice,estimates}:{plan:BillingPlan;cycle:'month'|'year';subscribed:BillingAccount['subscription'];capacity?:MembershipCapacity;selected:boolean;busy:boolean;owner:boolean;paymentReady:boolean;estimates:BillingEstimates|null;onChoose:(plan:BillingPlan)=>void;onNotice:(message:string)=>void}) {
 const amount=cycle==='month'?plan.monthFen:plan.yearFen,active=subscribed?.tier===plan.id,recommended=plan.id==='yufeng';
 const copy=planCopy[plan.id]??{title:'为创作留出空间',description:'按需要选择适合自己的创作方案。'};
 const choice=membershipPlanChoice({owner,active,subscribed:!!subscribed,endsAt:subscribed?new Date(subscribed.endsAt).toLocaleDateString('zh-CN'):undefined,busy});
 const choosePlan=()=>{if(choice.disabled)return;if(choice.notice){onNotice(choice.notice);return;}onChoose(plan)};
 return <article className={`membership-plan tier-${plan.id}${active?' is-current':''}`} aria-labelledby={`plan-${plan.id}`} data-tier={plan.id} data-cycle={cycle} data-recommended={recommended} data-selected={selected}>
  <div className="plan-heading"><PlanMark id={plan.id} size={24}/><h3 id={`plan-${plan.id}`}>{plan.name}</h3>{active?<span className="plan-badge plan-status">当前方案</span>:recommended&&<span className="plan-badge">推荐</span>}</div>
  <div className="plan-intro"><p className="plan-purpose">{copy.title}</p><p className="plan-description">{copy.description}</p></div>
  <div className="plan-pricing"><div className="billing-price"><span>¥</span>{money(amount)}<small>{cycle==='month'?'/31 天':'/年付'}</small></div><small className="tier-equiv">{cycle==='year'?`折合 ¥${money(plan.yearFen/12)} / 31 天`:'单次购买，到期手动续费'}</small></div>
  <button className="billing-buy plan-cta" disabled={choice.disabled} aria-pressed={selected} onClick={choosePlan}>{choice.kind==='current'?'当前方案':choice.kind==='owner'?'由所有者购买':choice.kind==='hold'?'查看换档说明':!paymentReady?<>{selected&&<Check size={15}/>}登记意向（支付未开通）</>:<>{selected&&<Check size={15}/>}选择{plan.name}</>}</button>
  <div className="plan-allowance">
   <div className="plan-credit" role="group" aria-label={`每期 ${count(plan.credits)} 积分，每 31 天发放`}><Layers3 size={17}/><div><strong>{plan.credits/10000}<small> 万积分</small></strong><span>每 31 天发放</span></div></div>
   <div className="plan-includes">{estimates?<><div className="plan-image" role="group" aria-label={`${estimates.image.model} 图片约 ${count(Math.floor(plan.credits/estimates.image.perCall))} 张`}><PictureMark/><span>约 {count(Math.floor(plan.credits/estimates.image.perCall))} 张图片</span></div><div className="plan-video" role="group" aria-label={`480P 五秒视频约 ${count(Math.floor(plan.credits/estimates.video480.perCall))} 段`}><FilmMark/><span>或 {count(Math.floor(plan.credits/estimates.video480.perCall))} 段视频</span></div></>:<p>当前生成价目未读取，暂不估算数量。</p>}</div>
   {capacity&&<ul className="plan-benefits"><li><Zap/><span>同时生成 <strong>{capacity.generationConcurrent}</strong> 项</span></li><li><Database/><span><strong>{formatStorage(capacity.storageBytesEffective)}</strong> 工作室空间</span></li><li><Users/><span>{capacity.members===1?'个人工作室':`${capacity.members} 人工作室，含所有者`}</span></li><li data-available={capacity.editors>0}><FolderOpen/><span>{capacity.editors===0?'不能邀请编辑':`最多 ${capacity.editors} 名编辑`}</span></li><li data-available={capacity.tokens>0}><KeyRound/><span>{capacity.tokens===0?'不能签发密钥':`${capacity.tokenWrite?'可写':'只读'}密钥 ${capacity.tokens} 把`}</span></li></ul>}
  </div>
  <p className="plan-footer"><Check size={13}/>已标价且已接入的模型均可用</p>
 </article>;
}
function SchedulePlan({ account, owner, busy, client, namespace, captureCurrent, onChanged }: { account: BillingAccount; owner: boolean; busy: boolean; client: BillingPlanIntentClient | null; namespace: string; captureCurrent: () => () => void; onChanged: (current: () => void) => Promise<void> }) {
 const sub = account.subscription;
 const draft=useEditorDraft([namespace,'membership-plan-intent-choice'],value=>typeof value==='string'&&/^[a-z][a-z0-9-]{0,63}$/.test(value)?value:null);
 const cycleDraft=useEditorDraft([namespace,'membership-plan-intent-cycle'],value=>value==='month'||value==='year'?value:null);
 const {tier,cycle:intentCycle,same}=resolvePlanIntentChoice({plans:account.plans,subscription:sub,intent:account.planIntent??null,draftTier:draft.snapshot.value,draftCycle:cycleDraft.snapshot.value});
 const state=useSyncExternalStore(client?.subscribe??(()=>()=>{}),client?.snapshot??(()=>EMPTY_PLAN_INTENT_STATE),()=>EMPTY_PLAN_INTENT_STATE);
 if (!sub) return null;
 const name = account.plans.find(plan => plan.id === account.planIntent?.tier)?.name || account.planIntent?.tier;
 if (!owner) return account.planIntent ? <p className="membership-estimate" role="status">当前预约为到期后购买 {name}。到期前不会换档，也不会扣费。</p> : null;
 const blocked=busy||!client||state.revision===null||state.phase==='saving'||!!state.pending;
 const run=async(action:'save'|'cancel'|'retry')=>{if(!client)return;const current=captureCurrent();try{current();const accepted=action==='save'?await client.save(tier,intentCycle,current):action==='cancel'?await client.cancel(current):await client.retry(current);current();if(accepted)await onChanged(current);}catch{/* Retired original window; the persistent record remains. */}};
 return <div className="membership-estimate">
  <p>{account.planIntent ? `当前预约为到期后购买 ${name}（${account.planIntent.cycle === 'year' ? '年付' : '月付'}）。到期前不会扣费，也不会替换当前会员。` : '可以预约到期后的方案。预约不扣费，到期后仍要你确认购买。'}</p>
  <label>到期后的方案 <select aria-label="到期后的方案" value={tier} onChange={event => draft.client.setValue(event.target.value)}>{account.plans.map(plan => <option key={plan.id} value={plan.id} disabled={plan.id===sub.tier&&intentCycle===sub.cycle}>{plan.name}</option>)}</select></label>
  <div className="billing-cycle" role="group" aria-label="预约周期"><button type="button" aria-pressed={intentCycle==='month'} onClick={()=>cycleDraft.client.setValue('month')}>月付</button><button type="button" aria-pressed={intentCycle==='year'} onClick={()=>cycleDraft.client.setValue('year')}>年付</button></div>
  <button type="button" disabled={blocked || !tier || same} onClick={() => void run('save')}>预约到期后的方案</button>
  {account.planIntent && <button type="button" disabled={blocked} onClick={() => void run('cancel')}>取消预约</button>}
  {state.message&&<p role={state.phase==='error'||state.phase==='conflict'?'alert':'status'}>{state.message}</p>}
  {state.pending&&<p>待核对的原选择：{state.pending.choice?`${account.plans.find(plan=>plan.id===state.pending?.choice?.tier)?.name??state.pending.choice.tier} · ${state.pending.choice.cycle==='year'?'年付':'月付'}`:'取消预约'}。本机新的选择另行保留。</p>}
  {client&&state.phase!=='saving'&&(state.pending||state.phase==='error'||state.phase==='conflict')&&<button type="button" onClick={()=>void onChanged(captureCurrent())}>读取当前预约状态</button>}
  {client&&state.pending&&state.phase!=='saving'&&<button type="button" onClick={()=>void run('retry')}>明确使用原选择重试</button>}
 </div>;
}
export default function BillingCenter({owner,profile,navigationRequest}:{owner:boolean;profile?:PersonalCenterActions;navigationRequest?:BillingNavigationRequest}) {
 const {client:controls,scopeKey}=useAccountControls();
 const intentClient=useMemo(()=>controls?new BillingPlanIntentClient(controls):null,[controls]);
 const [storedAccount,setAccount]=useState<{key:string;value:BillingAccount}|null>(null),[error,setError]=useState(false),[tab,setTab]=useState<Tab>('membership'),[open,setOpen]=useState(false),[cycle,setCycle]=useState<'month'|'year'>('month'),[custom,setCustom]=useState(100000),[busy,setBusy]=useState(false),[selection,setSelection]=useState<Selection|null>(null),[faqOpen,setFaqOpen]=useState(false),[planNotice,setPlanNotice]=useState('');
 const account=storedAccount?.key===scopeKey?storedAccount.value:null;
 const lifetime=useRef({key:scopeKey,epoch:0,alive:true});if(lifetime.current.key!==scopeKey)lifetime.current={key:scopeKey,epoch:lifetime.current.epoch+1,alive:true};
 const dialogEpoch=useRef(0),visible=useRef({open,owner});visible.current={open,owner};
 const readEpoch=useRef(0);
 useLayoutEffect(()=>{lifetime.current.alive=true;return()=>{lifetime.current.alive=false;lifetime.current.epoch++;};},[]);
 const captureCurrent=()=>{const epoch=lifetime.current.epoch,original=intentClient;return()=>{if(!original||!lifetime.current.alive||lifetime.current.key!==scopeKey||lifetime.current.epoch!==epoch)throw new Error('原会员页面已离开。');original.current();};};
 const captureDialog=()=>{const epoch=dialogEpoch.current,current=captureCurrent();return()=>{current();if(!visible.current.open||!visible.current.owner||epoch!==dialogEpoch.current)throw new Error('原预约窗口已关闭或权限已改变。');};};
 const lock=useRef(false),requestKey=useRef(''),confirmRef=useRef<HTMLDivElement>(null);
 const [estimates,setEstimates]=useState<BillingEstimates|null>(null),[estimateError,setEstimateError]=useState('');
 const [orderRows,setOrderRows]=useState<BillingOrder[]|null>(null),[orderQuery,setOrderQuery]=useState(''),[orderStatus,setOrderStatus]=useState(''),[orderCursor,setOrderCursor]=useState(''),[ordersBusy,setOrdersBusy]=useState(false),[ordersError,setOrdersError]=useState('');
 const [orderFrom,setOrderFrom]=useState(''),[orderTo,setOrderTo]=useState('');
 const orderEpoch=useRef(0);
 async function loadOrders(more=false){const current=captureCurrent(),windowEpoch=dialogEpoch.current;const valid=()=>{try{current();return visible.current.open&&dialogEpoch.current===windowEpoch}catch{return false}};if(!valid())return;const epoch=++orderEpoch.current;setOrdersBusy(true);setOrdersError('');try{const result=await listBillingOrders({before:more?orderCursor:undefined,q:orderQuery.trim(),status:orderStatus,from:orderFrom,to:orderTo});if(epoch!==orderEpoch.current||!valid())return;setOrderRows(old=>more?[...(old||[]),...result.items.filter(item=>!old?.some(row=>row.id===item.id))]:result.items);setOrderCursor(result.nextCursor)}catch{if(epoch===orderEpoch.current&&valid())setOrdersError('订单历史读取失败，保留已读取订单。请重新查询。')}finally{if(epoch===orderEpoch.current&&valid())setOrdersBusy(false)}}
 useEffect(()=>{if(!open)return;let current=true;setEstimates(null);setEstimateError('');readBillingEstimates().then(value=>{if(current)setEstimates(value)}).catch(()=>{if(current)setEstimateError('生成价目暂不可读，数量未估算。')});return()=>{current=false}},[open,scopeKey]);
 useEffect(()=>{if(open&&tab==='manage')void loadOrders();return()=>{orderEpoch.current++}},[open,tab,orderStatus,scopeKey]);
 useEffect(()=>{orderEpoch.current++;setOrderRows(null);setOrderCursor('');setOrdersBusy(false);setOrdersError('');setOrderQuery('');setOrderStatus('');setOrderFrom('');setOrderTo('')},[scopeKey]);
 const shownOrders=orderRows??account?.orders??[];
 const lastHandledId=useRef('');
 const cyclePrefill=useRef({key:scopeKey,applied:false,edited:false});if(cyclePrefill.current.key!==scopeKey)cyclePrefill.current={key:scopeKey,applied:false,edited:false};
 const refresh=async(current=captureCurrent())=>{if(!intentClient)return;const epoch=++readEpoch.current;try{const value=await intentClient.read(current);current();if(epoch!==readEpoch.current)return;setAccount({key:scopeKey,value});setError(false);window.dispatchEvent(new Event('orafo:billing-updated'))}catch{try{current();if(epoch===readEpoch.current)setError(true);}catch{/* Retired original page. */}}};
 useEffect(()=>{void refresh();const focus=()=>void refresh();const openMembership=()=>{setTab('membership');setOpen(true);void refresh()};window.addEventListener('focus',focus);window.addEventListener('orafo:open-membership',openMembership);return()=>{window.removeEventListener('focus',focus);window.removeEventListener('orafo:open-membership',openMembership)}},[intentClient]);
 useEffect(()=>{if(selection)confirmRef.current?.focus()},[selection]);
 useEffect(()=>{const original=cyclePrefill.current;if(original.applied||original.edited||!account||account.subscription||!account.planIntent)return;original.applied=true;setCycle(account.planIntent.cycle);},[account]);
 useEffect(()=>{
  if(!navigationRequest?.id||navigationRequest.target==='team'||lastHandledId.current===navigationRequest.id)return;
  lastHandledId.current=navigationRequest.id;
  setTab(navigationRequest.target==='orders'?'manage':navigationRequest.target);setOpen(true);void refresh();
 },[navigationRequest?.id,navigationRequest?.target]);
 const show=(next:Tab)=>{setTab(next);setOpen(true);void refresh()};
 const choose=(value:Selection)=>{setPlanNotice('');requestKey.current=crypto.randomUUID();setSelection(value)};
 const purchase=async()=>{
  if(!selection||lock.current)return;lock.current=true;setBusy(true);
  try{const order=await buyBilling({kind:selection.kind,tier:selection.tier,cycle:selection.cycle,credits:selection.credits,requestKey:requestKey.current});setSelection(null);await refresh();if(order.checkoutUrl)window.location.assign(order.checkoutUrl);else{setTab('manage');toast.message('订单已保存，支付通道尚未配置，积分尚未到账')}}catch(e){toast.error(e instanceof Error?e.message:'订单未完成，请重试')}finally{setBusy(false);lock.current=false}
 };
 const cancel=async(id:string)=>{if(lock.current)return;lock.current=true;setBusy(true);try{await cancelBilling(id);setOrderRows(old=>old?.map(row=>row.id===id?{...row,status:'cancelled'}:row)??null);await refresh();toast.success('订单已取消')}catch(e){toast.error(e instanceof Error?e.message:'取消失败')}finally{lock.current=false;setBusy(false)}};
 // R-1029-02 W11：复制完整订单编号，便于按原 ID 查询；不新建替代订单。
 const copyOrderId=async(id:string)=>{try{await navigator.clipboard.writeText(id);toast.success('订单编号已复制')}catch{toast.error('无法访问剪贴板，可长按选中复制')}};
 const sub=account?.subscription, tier=account?.plans.find(p=>p.id===sub?.tier),priceCycle=sub?.cycle;
 return <><div className="billing-entry"><button className="entry-topup" aria-label={account?.paymentReady?"积分加油包":"积分加油包，支付未开通"} onClick={()=>show('topup')}><PouchMark size={15}/><span>{account?.paymentReady?"积分加油包":"积分（未开通支付）"}</span></button><button className={`entry-membership${sub?.tier?` is-${sub.tier}`:''}`} aria-label="会员中心" onClick={()=>show('membership')}>{sub?.tier?<TierMark id={sub.tier} size={15}/>:<RealmsMark size={15}/>}<span>会员中心</span></button><Popover><PopoverTrigger asChild><button className="entry-balance" aria-label="查看积分余额"><LedgerMark size={15}/><span className="entry-balance-value">{account?count(account.balance):'—'}</span></button></PopoverTrigger><PopoverContent className="billing-wallet" align="end"><div className={`wallet-membership${sub?.tier?` is-${sub.tier}`:''}`}>{sub?.tier?<TierMark id={sub.tier} size={22}/>:<RealmsMark size={22}/>}<strong>{tier?`${tier.name}会员`:'尚未开通会员'}</strong><button onClick={()=>show('membership')}>{tier?'查看':'开通'}</button>{sub&&<small>{new Date(sub.endsAt).toLocaleDateString()} 到期 · 到期后手动续费</small>}</div><h3>积分余额 <b>{account?count(account.balance):'—'}</b></h3><p>会员积分 <span>{count(account?.subscriptionCredits??0)}</span></p><p>加油包积分 <span>{count(account?.topupCredits??0)}</span></p><button className="wallet-link" onClick={()=>show('manage')}>订阅与订单管理<ArrowRight size={16}/></button><button className="wallet-link" onClick={()=>show('topup')}>{account?.paymentReady?'购买积分加油包':'积分加油包（支付未开通）'}<ArrowRight size={16}/></button><small>生成时先冻结积分，确认失败按这一项原数退回。</small></PopoverContent></Popover>{profile&&<PersonalCenter {...profile} account={account} error={error} onRefresh={()=>void refresh()} onMembership={()=>show('membership')} onTopup={()=>show('topup')} onManage={()=>show('manage')} navigationRequest={navigationRequest?.target==='team'?{id:navigationRequest.id,target:'team'}:undefined}/>}</div>
  <Dialog open={open} onOpenChange={v=>{if(!v)dialogEpoch.current++;setOpen(v);if(!v){setSelection(null);setFaqOpen(false);setPlanNotice('')}}}>
  <DialogContent className="billing-dialog" data-billing-tab={tab} data-billing-step={selection?"confirm":"plans"}>
   <DialogHeader><DialogTitle className="sr-only">会员与积分中心</DialogTitle><DialogDescription className="sr-only">选择订阅方案、购买加油包或管理订单</DialogDescription></DialogHeader>
   <div className="billing-topbar">
    <FunctionHelp topic={tab==='membership'?'membership':tab==='topup'?'topup':'orders'} />
    <div className="billing-brand" aria-hidden="true"><svg width="27" height="27" viewBox="0 0 28 28" fill="none"><path d="m14 2 11 12-11 12L3 14 14 2Z" stroke="currentColor" strokeWidth="1.4"/><path d="m14 7 6 7-6 7-6-7 6-7Z" stroke="currentColor" strokeWidth="1.4"/></svg><strong>{BRAND_NAME}</strong><span>会员与积分</span></div>
    <nav className="billing-tabs" aria-label="会员中心导航">
     {([['membership','会员订阅'],['topup','积分加油包'],['manage','订阅与订单']] as const).map(([id,label])=><button key={id} aria-pressed={tab===id} onClick={()=>{setTab(id);setSelection(null);setFaqOpen(false)}}>{id==='membership'?<RealmsMark size={16}/>:id==='topup'?<PouchMark size={16}/>:<LedgerMark size={16}/>}<span>{label}</span></button>)}
    </nav>
   </div>
   <div className="billing-scroll">
    {error&&<div className="billing-status" role="status">会员信息暂时无法读取。<button onClick={()=>void refresh()}>重新加载</button></div>}
    {account&&!account.paymentReady&&<div className="billing-status billing-payment-unavailable" role="status">在线支付尚未开通。可查看方案与余额、保存待支付订单意向；不会扣款，也不会发放积分。</div>}
    {!account&&!error?<div className="billing-loading-state" role="status" aria-live="polite"><p className="billing-loading">正在读取会员与积分…</p><div className="billing-loading-cards" aria-hidden="true">{[0,1,2,3,4].map(item=><div className="billing-loading-card" key={item}><span/><span/><span/><span/></div>)}</div></div>:account&&<>
     {tab==='membership'&&<>
      <div className="billing-page-heading membership-heading"><div><h2>选择你的创作套餐</h2><p>{account.paymentReady?'从第一点灵感，到持续创作。找到适合你的节奏。':'可浏览方案并登记意向；在线支付尚未开通，确认后不会扣款或开通会员。'}</p></div><div className="billing-cycle" role="group" aria-label="付费周期"><button aria-pressed={cycle==='month'} onClick={()=>{cyclePrefill.current.edited=true;setCycle('month');setSelection(null)}}>月付</button><button aria-pressed={cycle==='year'} onClick={()=>{cyclePrefill.current.edited=true;setCycle('year');setSelection(null)}}>年付 <em>省约 4.5%</em></button></div></div>
      <div className="membership-plans" role="group" aria-label="选择会员方案">{account.plans.map(plan=><MembershipPlan estimates={estimates} key={plan.id} plan={plan} cycle={cycle} subscribed={sub??null} capacity={account.capacities?.find(cap=>cap.tier===plan.id)} selected={selection?.kind==='subscription'&&selection.tier===plan.id} busy={busy} owner={owner} paymentReady={!!account.paymentReady} onNotice={setPlanNotice} onChoose={chosen=>choose({kind:'subscription',tier:chosen.id,cycle,credits:chosen.credits,amount:cycle==='month'?chosen.monthFen:chosen.yearFen,name:`${chosen.name} · ${cycle==='month'?'月付':'年付'}`})}/>)}</div>
      <div className="billing-policy"><span>每 31 天发放，按期清零</span><span>会员加购 <b>¥{money(topupPrice(100000,cycle))}</b> / 10 万积分</span><span>单次购买，无自动续费</span></div>
      <p className="membership-estimate">{estimates?`按当前价目 ${estimates.version}：图片 ${estimates.image.model}，视频 ${estimates.video480.model} · 480P · 5秒分别估算，数量不可相加。`:estimateError||'正在核对当前生成价目…'}{sub?'会员有效期内不会立即换档；预约本身不扣费。':''}</p>{!sub&&account.planIntent&&<p className="membership-estimate" role="status">已预约到期后购买 {account.plans.find(plan=>plan.id===account.planIntent?.tier)?.name||account.planIntent.tier}（{account.planIntent.cycle==='year'?'年付':'月付'}）。当前没有有效会员，选择该方案并确认后才会建单。预约本身不扣费。</p>}{planNotice&&<p className="membership-estimate" role="status">{planNotice}</p>}
      <SchedulePlan key={scopeKey} account={account} owner={owner} busy={busy} client={intentClient} namespace={controls?.namespace??'unverified'} captureCurrent={captureDialog} onChanged={refresh} />
      <details className="billing-comparison"><summary>查看完整用量对比<ChevronDown size={14}/></summary><div className="billing-table-scroll" tabIndex={0} role="region" aria-label="各档生成数量对比"><table><thead><tr><th scope="col">模型与参数</th>{account.plans.map(plan=><th scope="col" key={plan.id} className={plan.id==='yufeng'?'comparison-featured':''}>{plan.name}</th>)}</tr></thead><tbody>{(estimates?[[`${estimates.video720.model} · 720P · 5 秒`,estimates.video720.perCall],[`${estimates.video1080.model} · 1080P · 5 秒`,estimates.video1080.perCall]]:[]).map(([label,cost])=><tr key={label}><th scope="row">{label}</th>{account.plans.map(plan=><td key={plan.id}>{count(Math.floor(plan.credits/Number(cost)))} <small>段</small></td>)}</tr>)}{account.capacities&&permissionRows.map(row=><tr key={row.label}><th scope="row">{row.label}</th>{account.plans.map(plan=>{const cap=account.capacities?.find(item=>item.tier===plan.id);return <td key={plan.id}>{cap?row.cell(cap):'—'}</td>})}</tr>)}</tbody></table></div><p>视频按 16:9、无视频输入估算；图片和视频数量不可同时拿满。价目版本 {estimates?.version??'未读取，暂无数量估算'}，实际生成仍须核对本次报价。</p>{account.unsubscribedCapacity&&<p>没有有效会员时，同时生成 {account.unsubscribedCapacity.generationConcurrent} 项，空间 {formatStorage(account.unsubscribedCapacity.storageBytesEffective)}，不能邀请成员，不能签发密钥，不能新建素材检查。加购按零售价。</p>}{account.capacities?.some(cap=>cap.storageBytesEffective<cap.storageBytes)&&<p>本机存储上限低于部分档位，表内空间是当前生效值。</p>}</details>
      <div className="billing-secondary-links">
       <button type="button" className="billing-faq-link" aria-expanded={faqOpen} onClick={()=>setFaqOpen(v=>!v)}>常见问题</button>
       <button type="button" className="billing-faq-link" onClick={()=>{setTab('manage');setSelection(null);setFaqOpen(false)}}>查看订阅与订单</button>
      </div>
      {faqOpen&&<div className="billing-faq billing-faq-secondary"><div className="billing-section-heading"><h3>常见问题</h3></div>{[['各档能用的模型一样吗？','已标价且已接入的模型，各档都能用。高清晰度多扣积分，不另设模型门。档位限制的是同时进行的数量、空间、成员和密钥。'],['会员积分多久有效？','从付款日起每 31 天发放一次，当期积分到期清零。年付分 12 次到账，覆盖 372 天。'],['会自动续费吗？','当前是单次购买，到期后手动续费，不会自动扣款。'],['加油包能保留多久？','加油包积分到账后 24 个月有效。有效会员按月付或年付单价加购。'],['生成数量怎么算？','图片和视频分别估算，不能同时拿满。实际数量随模型、清晰度、时长和价目调整。']].map(([q,a])=><details key={q}><summary>{q}<ChevronDown size={16}/></summary><p>{a}</p></details>)}</div>}
     </>}
     {tab==='topup'&&<>
      <div className="billing-page-heading"><div><h2>积分加油包</h2><p>{account.paymentReady?'按需补充创作积分，到账后 24 个月有效。':'当前未开通在线支付。可登记意向订单，不会扣款或到账。'}</p></div><div className="billing-rate"><PriceMark/>{sub?`${tier?.name??''}${priceCycle==='year'?'年付':'月付'}会员价`:'通用零售价'}<b>¥{money(topupPrice(100000,priceCycle))}<small> / 10 万积分</small></b></div></div>
      <div className="topup-grid">{topupPacks.map(([credits,name,stamp])=><article className={`topup-card pack-${stamp}`} key={credits}><div className="topup-head"><span className="topup-icon"><TopupMark kind={stamp} size={27}/></span><h3>{name}</h3></div><div className="topup-number">{count(credits)}<small>积分</small></div><p><PictureMark/>{estimates?<>约 {count(Math.floor(credits/estimates.image.perCall))} 张 {estimates.image.model}<br/><FilmMark/>或 {count(Math.floor(credits/estimates.video480.perCall))} 段 480P 五秒视频</>:<>生成价目未读取，暂不估算</>}</p><div className="topup-ticket-bottom"><div className="billing-price"><span>¥</span>{money(topupPrice(credits,priceCycle))}</div><button className="billing-buy" disabled={!owner} onClick={()=>choose({kind:'topup',credits,amount:topupPrice(credits,priceCycle),name:'通用积分加油包'})}>{account.paymentReady?'购买加油包':'登记意向（支付未开通）'}<ArrowRight size={15}/></button></div></article>)}
       <article className="topup-card custom"><div className="custom-intro"><TopupMark kind="custom" size={42}/><div><h3>自定义积分</h3><p>按实际用量补充，1 万积分起购。</p></div></div><div className="custom-control"><label>积分数量<input aria-label="自定义积分数量" type="number" min="10000" max="5000000" step="1000" value={custom} onChange={e=>setCustom(Number(e.target.value))}/></label><input aria-label="调整积分数量" type="range" min="10000" max="5000000" step="1000" value={custom} onChange={e=>setCustom(Number(e.target.value))}/><small>1 万至 500 万 · 按 1,000 积分递增</small></div><div className="custom-purchase"><span>{count(custom)} 积分</span><button className="billing-buy" disabled={!owner||custom<10000||custom>5000000||custom%1000!==0} onClick={()=>choose({kind:'topup',credits:custom,amount:topupPrice(custom,priceCycle),name:'自定义积分加油包'})}>¥{money(topupPrice(custom,priceCycle))} {account.paymentReady?'购买':'登记意向'}<ArrowRight size={15}/></button></div></article>
      </div><p className="membership-estimate">图片和视频分别按全部积分估算，不能相加。加油包积分到账后 24 个月有效。</p>
     </>}
     {tab==='manage'&&<>
      <div className="billing-heading manage-heading"><h2>订阅与订单</h2><p>{tier?`${tier.name} · ${sub?.cycle==='year'?'年付':'月付'} · ${new Date(sub!.endsAt).toLocaleDateString()} 到期`:'尚未开通会员'}</p><button className="billing-refresh" onClick={()=>{void refresh();void loadOrders()}}><RefreshCw size={15}/>刷新到账状态</button></div>
      <div className="billing-balances"><div className="bal-total"><LedgerMark size={24}/><span>总积分<small>{account.allowanceCredits?`当前可用，含今日与体验 ${count(account.allowanceCredits)}`:'当前可用余额'}</small></span><b>{count(account.balance)}</b></div><div className={`bal-member${sub?.tier?` is-${sub.tier}`:''}`}>{sub?.tier?<TierMark id={sub.tier} size={26}/>:<RealmsMark size={26}/>}<span>会员积分<small>{tier?`${tier.name} · 每 31 天发放`:'开通会员后按期发放'}</small></span><b>{count(account.subscriptionCredits)}</b></div><div className="bal-topup"><PouchMark size={24}/><span>加油包积分<small>到账后 24 个月有效</small></span><b>{count(account.topupCredits)}</b></div></div>
      <form className="billing-order-search" onSubmit={event=>{event.preventDefault();void loadOrders()}}><label>查询订单<input type="search" maxLength={120} value={orderQuery} onChange={event=>setOrderQuery(event.target.value)} placeholder="订单编号或方案"/></label><label>状态<select value={orderStatus} onChange={event=>setOrderStatus(event.target.value)}><option value="">全部状态</option><option value="pending">待支付</option><option value="paid">已到账</option><option value="cancelled">已取消</option></select></label><label>开始日期（UTC）<input type="date" value={orderFrom} onChange={event=>setOrderFrom(event.target.value)}/></label><label>结束日期（UTC）<input type="date" min={orderFrom||undefined} value={orderTo} onChange={event=>setOrderTo(event.target.value)}/></label><button type="submit" disabled={ordersBusy}>查询全部订单</button></form>{ordersError&&<p role="status">{ordersError}</p>}<section className="billing-ledger" aria-label="最近订单"><div className="billing-section-heading"><h3>最近订单</h3><span>{shownOrders.length} 笔已读取</span></div><div className="billing-orders">{shownOrders.length===0?<div className="billing-orders-empty"><span className="order-seal"><LedgerMark size={22}/></span><div><h4>暂无订单</h4><p>还没有订单。选一个方案后，记录会出现在这里。</p></div><button type="button" onClick={()=>setTab('membership')}>看看订阅方案<ArrowRight size={15}/></button></div>:shownOrders.map(o=><article key={o.id}><span className={`order-seal${o.kind==='subscription'?` tier-${o.tier}`:' order-topup'}`}>{o.kind==='subscription'?<TierMark id={o.tier} size={24}/>:<PouchMark size={24}/>}</span><div><strong>{o.kind==='subscription'?`${account.plans.find(p=>p.id===o.tier)?.name??o.tier} · ${o.cycle==='year'?'年付':'月付'}`:'积分加油包'}</strong><small>{new Date(o.createdAt).toLocaleString("zh-CN",{timeZone:"UTC"})} UTC · <button type="button" title={o.id} onClick={()=>navigator.clipboard.writeText(o.id).then(()=>toast.success('订单编号已复制')).catch(()=>toast.error('复制失败，请手动选择订单编号'))}>{o.id}</button></small></div><span>{count(o.credits)} 积分{o.kind==='subscription'?' / 周期':''}</span><b>¥{money(o.amountFen)}</b><em className={`order-${o.status}`}>{({pending:'待支付',paid:'已到账',cancelled:'已取消'})[o.status]}</em>{owner&&o.status==='pending'&&checkoutFor(account.checkoutBase,o.id)&&<a href={checkoutFor(account.checkoutBase,o.id)} target="_blank" rel="noopener noreferrer">前往支付</a>}{owner&&o.status==='pending'&&<button disabled={busy} onClick={()=>void cancel(o.id)}>取消订单</button>}</article>)}</div>{orderCursor&&<button type="button" className="billing-refresh" disabled={ordersBusy} onClick={()=>void loadOrders(true)}>{ordersBusy?'正在读取…':'加载更早订单'}</button>}</section>
     </>}
 {tab==='manage'&&<p className="billing-account-note" role="note">{billingManageHonestyNote()}</p>}{tab!=='manage'&&<p className="billing-account-note">{sub?.source==='developer'?'开发者套餐 · 羽化年付 · 每 31 天 2,400,000 积分。 ':''}{!owner?'购买由工作区所有者操作。 ':''}生成时先冻结积分，确认失败按这一项原数退回。发票与收据暂不支持线上开具。</p>}
 </>}
 </div>{selection&&<div className="billing-confirm" role="region" aria-label="确认订单" ref={confirmRef} tabIndex={-1}><div><strong>{selection.name}</strong><p>{count(selection.credits)} 积分{selection.kind==='subscription'?' / 周期':''} · 应付 ¥{money(selection.amount)}</p>{!account?.paymentReady&&<small>暂不支持在线支付，仅保存待支付订单，不会扣款或发放积分。</small>}</div><button disabled={busy} onClick={()=>setSelection(null)}>返回选择</button><button className="billing-buy" disabled={busy} onClick={()=>void purchase()}>{busy?'正在保存…':account?.paymentReady?'创建订单并前往支付':'保存意向订单（不会支付）'}</button></div>}</DialogContent></Dialog></>;
}



