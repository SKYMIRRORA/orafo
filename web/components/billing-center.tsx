import { useEffect, useId, useRef, useState } from 'react';
import { ArrowRight, Check, ChevronDown, Database, FolderOpen, KeyRound, Layers3, RefreshCw, Users, Zap } from 'lucide-react';
import { toast } from 'sonner';
import { FunctionHelp } from './function-help';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { buyBilling, cancelBilling, checkoutFor, formatCredits as count, formatMoney as money, formatStorage, getBilling, topupPrice, type BillingAccount, type BillingPlan, type MembershipCapacity } from '@/lib/orafo/billing';
import { FilmMark, LedgerMark, PictureMark, PouchMark, PriceMark, RealmsMark, PlanMark, TierMark, TopupMark } from './billing-marks';
import './billing-center.css';
import './billing-membership.css';
import PersonalCenter, { type PersonalCenterActions } from './personal-center';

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

function MembershipFrame({tier}:{tier:string}) {
 const id=useId().replaceAll(':',''),metal=`${id}-metal`,bevel=`${id}-bevel`,inset=`${id}-inset`;
 const shapes:Record<string,{corner:string;bevel:string;recess:string;inset?:string;crest:string;crestBevel:string;core:string;detail:string}>={
  chenghuai:{corner:'M2 28V11l9-9h17l-5 5H13l-6 6v10Z',bevel:'M3 12l9-9h13l-3 2h-9l-8 8v9l-2 3Z',recess:'M7 13l6-6h10l-3 2h-6l-5 5v6l-2 3Z',crest:'M24 24c7-10 45-10 52 0-7 10-45 10-52 0Z',crestBevel:'M27 24c10-7 36-7 46 0-14-4-32-4-46 0Z',core:'M35 24c7-4 23-4 30 0-7 4-23 4-30 0Z',detail:'M38 25h24'},
  yishi:{corner:'M2 34V14L14 2h22l-8 7H16l-7 7v12Z',bevel:'M3 15 15 3h18l-6 3H15L6 15v12l-3 5Z',recess:'M9 17 17 9h11l-6 5h-5l-3 3v5l-5 6Z',inset:'m12 14 5-5 5 5-5 5Z',crest:'m18 24 15-14h34l15 14-15 13H33Z',crestBevel:'m21 24 13-12h32l12 12-16-7H38Z',core:'m50 8 12 16-12 16-12-16Z',detail:'m50 13 7 11-7 10M29 25l9 6m24 0 9-6'},
  yufeng:{corner:'M2 40V13L13 2h28l-10 9H18l-7 7v13Z',bevel:'M3 14 14 3h24l-8 4H17L7 17v13l-4 7Z',recess:'M11 18 18 11h13l-8 6h-4l-2 2v4l-6 8Z',inset:'m10 17 7-7 7 7-7 8Z',crest:'m7 25 17-14 13 7L50 6l13 12 13-7 17 14-20 12H27Z',crestBevel:'m11 24 14-10 13 7 12-11 12 11 13-7 14 10-18-4-9 7H38l-9-7Z',core:'m50 11 10 13-10 13-10-13Z',detail:'m16 25 13 7h10m22 0h10l13-7M50 16v16'},
  lingxu:{corner:'M2 44V16L16 2h28l-8 7H20L9 20v16Z',bevel:'M3 17 17 3h23l-5 3H19L6 19v16l-3 6Z',recess:'M9 28V19L19 9h17l-9 7h-7l-4 4v7l-7 9Z',inset:'m11 18 7-7 7 7-7 10Z',crest:'m12 29 11-19h16l11 10 11-10h16l11 19-18 10H30Z',crestBevel:'m16 28 9-15h12l13 12 13-12h12l9 15-17-9-17 13-17-13Z',core:'m50 7 14 17-14 17-14-17Z',detail:'m50 12 9 12-9 11-9-11ZM25 17v9l10 6m30 0 10-6v-9'},
  yuhua:{corner:'M2 46V17L17 2h29l-9 8H22L10 22v15Z',bevel:'M3 18 18 3h25l-7 4H20L7 20v16l-4 7Z',recess:'M10 32V21L21 10h16l-10 8h-5l-4 4v5l-8 10Z',inset:'M3 17V3h14L10 10ZM10 17l7-7 6 6-7 8Z',crest:'m3 28 14-16 13 10L40 4l10 14L60 4l10 18 13-10 14 16-22 13H25Z',crestBevel:'m8 27 10-11 14 11 9-17 9 15 9-15 9 17 14-11 11 11-20-3-10 10H37l-10-10Z',core:'m50 17 10 11-10 12-10-12Z',detail:'m13 28 14 8h10m26 0h10l14-8M41 28l9-7 9 7-9 8Z'},
 };
 const shape=shapes[tier]??shapes.chenghuai;
 return <div className="plan-frame" aria-hidden="true">
  <svg className="plan-frame-paints" width="0" height="0" focusable="false"><defs>
   <linearGradient id={metal} x1="0%" y1="0%" x2="90%" y2="100%"><stop stopColor="var(--frame-light)"/><stop offset=".24" stopColor="var(--frame-face)"/><stop offset=".48" stopColor="var(--frame-shadow)"/><stop offset=".65" stopColor="var(--frame-light)"/><stop offset="1" stopColor="var(--frame-face)"/></linearGradient>
   <linearGradient id={bevel} x1="0%" y1="0%" x2="100%" y2="100%"><stop stopColor="#fff"/><stop offset=".38" stopColor="var(--frame-light)"/><stop offset="1" stopColor="var(--frame-face)"/></linearGradient>
   <linearGradient id={inset} x1="0%" y1="0%" x2="70%" y2="100%"><stop stopColor="var(--frame-inset-light)"/><stop offset=".4" stopColor="var(--frame-inset)"/><stop offset="1" stopColor="var(--frame-inset-dark)"/></linearGradient>
  </defs></svg>
  {(['nw','ne','se','sw'] as const).map(corner=><svg key={corner} className={`plan-frame-corner is-${corner}`} viewBox="0 0 48 48" fill="none" focusable="false">
   <path className="frame-cast" d={shape.corner} fill={`url(#${metal})`}/>
   <path d={shape.bevel} fill={`url(#${bevel})`}/>
   <path className="frame-recess" d={shape.recess}/>
   {shape.inset&&<path className="frame-inset" d={shape.inset} fill={`url(#${inset})`}/>}
  </svg>)}
  <svg className="plan-frame-crest" viewBox="0 0 100 48" fill="none" focusable="false">
   <path className="frame-cast" d={shape.crest} fill={`url(#${metal})`}/>
   <path d={shape.crestBevel} fill={`url(#${bevel})`}/>
   <path className="frame-inset" d={shape.core} fill={`url(#${inset})`}/>
   <path className="frame-engraving" d={shape.detail}/>
  </svg>
 </div>;
}

function MembershipPlan({plan,cycle,subscribed,capacity,selected,busy,owner,onChoose}:{plan:BillingPlan;cycle:'month'|'year';subscribed:BillingAccount['subscription'];capacity?:MembershipCapacity;selected:boolean;busy:boolean;owner:boolean;onChoose:(plan:BillingPlan)=>void}) {
 const amount=cycle==='month'?plan.monthFen:plan.yearFen,active=subscribed?.tier===plan.id,recommended=plan.id==='yufeng';
 const copy=planCopy[plan.id]??{title:'为创作留出空间',description:'按需要选择适合自己的创作方案。'};
 const unavailable=busy||!owner||!!subscribed;
 return <article className={`membership-plan tier-${plan.id}${active?' is-current':''}`} aria-labelledby={`plan-${plan.id}`} data-tier={plan.id} data-cycle={cycle} data-recommended={recommended} data-selected={selected}>
  <MembershipFrame tier={plan.id}/>
  <div className="plan-heading"><PlanMark id={plan.id} size={24}/><h3 id={`plan-${plan.id}`}>{plan.name}</h3>{active?<span className="plan-badge plan-status">当前方案</span>:recommended&&<span className="plan-badge">推荐</span>}</div>
  <div className="plan-intro"><p className="plan-purpose">{copy.title}</p><p className="plan-description">{copy.description}</p></div>
  <div className="plan-pricing"><div className="billing-price"><span>¥</span>{money(amount)}<small>{cycle==='month'?'/31 天':'/年付'}</small></div><small className="tier-equiv">{cycle==='year'?`折合 ¥${money(plan.yearFen/12)} / 31 天`:'单次购买，到期手动续费'}</small></div>
  <button className="billing-buy plan-cta" disabled={unavailable} aria-pressed={selected} onClick={()=>onChoose(plan)}>{subscribed?(active?'当前方案':'暂不可换档'):!owner?'由所有者购买':<>{selected&&<Check size={15}/>}选择{plan.name}</>}</button>
  <div className="plan-allowance">
   <div className="plan-credit" role="group" aria-label={`每期 ${count(plan.credits)} 积分，每 31 天发放`}><Layers3 size={17}/><div><strong>{plan.credits/10000}<small> 万积分</small></strong><span>每 31 天发放</span></div></div>
   <div className="plan-includes"><div className="plan-image" role="group" aria-label={`image-01 图片约 ${count(plan.credits/25)} 张`}><PictureMark/><span>约 {count(plan.credits/25)} 张图片</span></div><div className="plan-video" role="group" aria-label={`480P 五秒视频约 ${count(Math.floor(plan.credits/2310))} 段`}><FilmMark/><span>或 {count(Math.floor(plan.credits/2310))} 段视频</span></div></div>
   {capacity&&<ul className="plan-benefits"><li><Zap/><span>同时生成 <strong>{capacity.generationConcurrent}</strong> 项</span></li><li><Database/><span><strong>{formatStorage(capacity.storageBytesEffective)}</strong> 工作室空间</span></li><li><Users/><span>{capacity.members===1?'个人工作室':`${capacity.members} 人工作室，含所有者`}</span></li><li data-available={capacity.editors>0}><FolderOpen/><span>{capacity.editors===0?'不能邀请编辑':`最多 ${capacity.editors} 名编辑`}</span></li><li data-available={capacity.tokens>0}><KeyRound/><span>{capacity.tokens===0?'不能签发密钥':`${capacity.tokenWrite?'可写':'只读'}密钥 ${capacity.tokens} 把`}</span></li></ul>}
  </div>
  <p className="plan-footer"><Check size={13}/>已标价且已接入的模型均可用</p>
 </article>;
}
export default function BillingCenter({owner,profile,navigationRequest}:{owner:boolean;profile?:PersonalCenterActions;navigationRequest?:BillingNavigationRequest}) {
 const [account,setAccount]=useState<BillingAccount|null>(null),[error,setError]=useState(false),[tab,setTab]=useState<Tab>('membership'),[open,setOpen]=useState(false),[cycle,setCycle]=useState<'month'|'year'>('month'),[custom,setCustom]=useState(100000),[busy,setBusy]=useState(false),[selection,setSelection]=useState<Selection|null>(null);
 const lock=useRef(false),requestKey=useRef(''),confirmRef=useRef<HTMLDivElement>(null);
 const lastHandledId=useRef('');
 const refresh=async()=>{try{setAccount(await getBilling());setError(false)}catch{setError(true)}};
 useEffect(()=>{void refresh();const focus=()=>void refresh();const openMembership=()=>{setTab('membership');setOpen(true);void refresh()};window.addEventListener('focus',focus);window.addEventListener('orafo:open-membership',openMembership);return()=>{window.removeEventListener('focus',focus);window.removeEventListener('orafo:open-membership',openMembership)}},[]);
 useEffect(()=>{if(selection)confirmRef.current?.focus()},[selection]);
 useEffect(()=>{
  if(!navigationRequest?.id||navigationRequest.target==='team'||lastHandledId.current===navigationRequest.id)return;
  lastHandledId.current=navigationRequest.id;
  setTab(navigationRequest.target==='orders'?'manage':navigationRequest.target);setOpen(true);void refresh();
 },[navigationRequest?.id,navigationRequest?.target]);
 const show=(next:Tab)=>{setTab(next);setOpen(true);void refresh()};
 const choose=(value:Selection)=>{requestKey.current=crypto.randomUUID();setSelection(value)};
 const purchase=async()=>{
  if(!selection||lock.current)return;lock.current=true;setBusy(true);
  try{const order=await buyBilling({kind:selection.kind,tier:selection.tier,cycle:selection.cycle,credits:selection.credits,requestKey:requestKey.current});setSelection(null);await refresh();if(order.checkoutUrl)window.location.assign(order.checkoutUrl);else{setTab('manage');toast.message('订单已保存，支付通道尚未配置，积分尚未到账')}}catch(e){toast.error(e instanceof Error?e.message:'订单未完成，请重试')}finally{setBusy(false);lock.current=false}
 };
 const cancel=async(id:string)=>{if(lock.current)return;lock.current=true;setBusy(true);try{await cancelBilling(id);await refresh();toast.success('订单已取消')}catch(e){toast.error(e instanceof Error?e.message:'取消失败')}finally{lock.current=false;setBusy(false)}};
 const sub=account?.subscription, tier=account?.plans.find(p=>p.id===sub?.tier),priceCycle=sub?.cycle;
 return <><div className="billing-entry"><button className="entry-topup" aria-label="积分加油包" onClick={()=>show('topup')}><PouchMark size={15}/><span>积分加油包</span></button><button className={`entry-membership${sub?.tier?` is-${sub.tier}`:''}`} aria-label="会员中心" onClick={()=>show('membership')}>{sub?.tier?<TierMark id={sub.tier} size={15}/>:<RealmsMark size={15}/>}<span>会员中心</span></button><Popover><PopoverTrigger asChild><button className="entry-balance" aria-label="查看积分余额"><LedgerMark size={15}/><span className="entry-balance-value">{account?count(account.balance):'—'}</span></button></PopoverTrigger><PopoverContent className="billing-wallet" align="end"><div className={`wallet-membership${sub?.tier?` is-${sub.tier}`:''}`}>{sub?.tier?<TierMark id={sub.tier} size={22}/>:<RealmsMark size={22}/>}<strong>{tier?`${tier.name}会员`:'尚未开通会员'}</strong><button onClick={()=>show('membership')}>{tier?'查看':'开通'}</button>{sub&&<small>{new Date(sub.endsAt).toLocaleDateString()} 到期 · 到期后手动续费</small>}</div><h3>积分余额 <b>{account?count(account.balance):'—'}</b></h3><p>会员积分 <span>{count(account?.subscriptionCredits??0)}</span></p><p>加油包积分 <span>{count(account?.topupCredits??0)}</span></p><button className="wallet-link" onClick={()=>show('manage')}>订阅与订单管理<ArrowRight size={16}/></button><button className="wallet-link" onClick={()=>show('topup')}>购买积分加油包<ArrowRight size={16}/></button><small>生成时先冻结积分，确认失败按这一项原数退回。</small></PopoverContent></Popover>{profile&&<PersonalCenter {...profile} account={account} error={error} onRefresh={()=>void refresh()} onMembership={()=>show('membership')} onTopup={()=>show('topup')} onManage={()=>show('manage')} navigationRequest={navigationRequest?.target==='team'?{id:navigationRequest.id,target:'team'}:undefined}/>}</div>
 <Dialog open={open} onOpenChange={v=>{setOpen(v);if(!v)setSelection(null)}}>
  <DialogContent className="billing-dialog" data-billing-tab={tab}>
   <DialogHeader><DialogTitle className="sr-only">会员与积分中心</DialogTitle><DialogDescription className="sr-only">选择订阅方案、购买加油包或管理订单</DialogDescription></DialogHeader>
   <div className="billing-topbar">
    <FunctionHelp topic={tab==='membership'?'membership':tab==='topup'?'topup':'orders'} />
    <div className="billing-brand" aria-hidden="true"><svg width="27" height="27" viewBox="0 0 28 28" fill="none"><path d="m14 2 11 12-11 12L3 14 14 2Z" stroke="currentColor" strokeWidth="1.4"/><path d="m14 7 6 7-6 7-6-7 6-7Z" stroke="currentColor" strokeWidth="1.4"/></svg><strong>ORAFO</strong><span>会员与积分</span></div>
    <nav className="billing-tabs" aria-label="会员中心导航">
     {([['membership','会员订阅'],['topup','积分加油包'],['manage','订阅与订单']] as const).map(([id,label])=><button key={id} aria-pressed={tab===id} onClick={()=>{setTab(id);setSelection(null)}}>{id==='membership'?<RealmsMark size={16}/>:id==='topup'?<PouchMark size={16}/>:<LedgerMark size={16}/>}<span>{label}</span></button>)}
    </nav>
   </div>
   <div className="billing-scroll">
    {error&&<div className="billing-status" role="status">会员信息暂时无法读取。<button onClick={()=>void refresh()}>重新加载</button></div>}
    {!account&&!error?<p className="billing-loading">正在读取会员与积分…</p>:account&&<>
     {tab==='membership'&&<>
      <div className="billing-page-heading membership-heading"><div><h2>选择你的创作套餐</h2><p>从第一点灵感，到持续创作。找到适合你的节奏。</p></div><div className="billing-cycle" aria-label="付费周期"><button aria-pressed={cycle==='month'} onClick={()=>{setCycle('month');setSelection(null)}}>月付</button><button aria-pressed={cycle==='year'} onClick={()=>{setCycle('year');setSelection(null)}}>年付 <em>省约 4.5%</em></button></div></div>
      <div className="membership-plans" role="group" aria-label="选择会员方案">{account.plans.map(plan=><MembershipPlan key={plan.id} plan={plan} cycle={cycle} subscribed={sub??null} capacity={account.capacities?.find(cap=>cap.tier===plan.id)} selected={selection?.kind==='subscription'&&selection.tier===plan.id} busy={busy} owner={owner} onChoose={chosen=>choose({kind:'subscription',tier:chosen.id,cycle,credits:chosen.credits,amount:cycle==='month'?chosen.monthFen:chosen.yearFen,name:`${chosen.name} · ${cycle==='month'?'月付':'年付'}`})}/>)}</div>
      <div className="billing-policy"><span>每 31 天发放，按期清零</span><span>会员加购 <b>¥{money(topupPrice(100000,cycle))}</b> / 10 万积分</span><span>单次购买，无自动续费</span></div>
      <p className="membership-estimate">图片按 image-01、视频按 Seedance 2.0 · 480P · 5 秒分别估算，数量不可相加。{sub?'会员有效期内暂不支持换档。':''}</p>
      <details className="billing-comparison"><summary>查看完整用量对比<ChevronDown size={14}/></summary><div className="billing-table-scroll" tabIndex={0} role="region" aria-label="各档生成数量对比"><table><thead><tr><th scope="col">模型与参数</th>{account.plans.map(plan=><th scope="col" key={plan.id} className={plan.id==='yufeng'?'comparison-featured':''}>{plan.name}</th>)}</tr></thead><tbody>{[['Seedance 2.0 · 720P · 5 秒',4970],['Seedance 2.0 · 1080P · 5 秒',12390]].map(([label,cost])=><tr key={label}><th scope="row">{label}</th>{account.plans.map(plan=><td key={plan.id}>{count(Math.floor(plan.credits/Number(cost)))} <small>段</small></td>)}</tr>)}{account.capacities&&permissionRows.map(row=><tr key={row.label}><th scope="row">{row.label}</th>{account.plans.map(plan=>{const cap=account.capacities?.find(item=>item.tier===plan.id);return <td key={plan.id}>{cap?row.cell(cap):'—'}</td>})}</tr>)}</tbody></table></div><p>视频按 16:9、无视频输入估算；图片和视频数量不可同时拿满。参考价目 2026-10-16。</p>{account.unsubscribedCapacity&&<p>没有有效会员时，同时生成 {account.unsubscribedCapacity.generationConcurrent} 项，空间 {formatStorage(account.unsubscribedCapacity.storageBytesEffective)}，不能邀请成员，不能签发密钥，不能新建素材检查。加购按零售价。</p>}{account.capacities?.some(cap=>cap.storageBytesEffective<cap.storageBytes)&&<p>本机存储上限低于部分档位，表内空间是当前生效值。</p>}</details>
      <div className="billing-faq"><div className="billing-section-heading"><h3>常见问题</h3></div>{[['各档能用的模型一样吗？','已标价且已接入的模型，各档都能用。高清晰度多扣积分，不另设模型门。档位限制的是同时进行的数量、空间、成员和密钥。'],['会员积分多久有效？','从付款日起每 31 天发放一次，当期积分到期清零。年付分 12 次到账，覆盖 372 天。'],['会自动续费吗？','当前是单次购买，到期后手动续费，不会自动扣款。'],['加油包能保留多久？','加油包积分到账后 24 个月有效。有效会员按月付或年付单价加购。'],['生成数量怎么算？','图片和视频分别估算，不能同时拿满。实际数量随模型、清晰度、时长和价目调整。']].map(([q,a])=><details key={q}><summary>{q}<ChevronDown size={16}/></summary><p>{a}</p></details>)}</div>
     </>}
     {tab==='topup'&&<>
      <div className="billing-page-heading"><div><h2>积分加油包</h2><p>按需补充创作积分，到账后 24 个月有效。</p></div><div className="billing-rate"><PriceMark/>{sub?`${tier?.name??''}${priceCycle==='year'?'年付':'月付'}会员价`:'通用零售价'}<b>¥{money(topupPrice(100000,priceCycle))}<small> / 10 万积分</small></b></div></div>
      <div className="topup-grid">{topupPacks.map(([credits,name,stamp])=><article className={`topup-card pack-${stamp}`} key={credits}><div className="topup-head"><span className="topup-icon"><TopupMark kind={stamp} size={27}/></span><h3>{name}</h3></div><div className="topup-number">{count(credits)}<small>积分</small></div><p><PictureMark/>约 {count(credits/25)} 张 image-01<br/><FilmMark/>或 {count(Math.floor(credits/2310))} 段 480P 五秒视频</p><div className="topup-ticket-bottom"><div className="billing-price"><span>¥</span>{money(topupPrice(credits,priceCycle))}</div><button className="billing-buy" disabled={!owner} onClick={()=>choose({kind:'topup',credits,amount:topupPrice(credits,priceCycle),name:'通用积分加油包'})}>购买加油包<ArrowRight size={15}/></button></div></article>)}
       <article className="topup-card custom"><div className="custom-intro"><TopupMark kind="custom" size={42}/><div><h3>自定义积分</h3><p>按实际用量补充，1 万积分起购。</p></div></div><div className="custom-control"><label>积分数量<input aria-label="自定义积分数量" type="number" min="10000" max="5000000" step="1000" value={custom} onChange={e=>setCustom(Number(e.target.value))}/></label><input aria-label="调整积分数量" type="range" min="10000" max="5000000" step="1000" value={custom} onChange={e=>setCustom(Number(e.target.value))}/><small>1 万至 500 万 · 按 1,000 积分递增</small></div><div className="custom-purchase"><span>{count(custom)} 积分</span><button className="billing-buy" disabled={!owner||custom<10000||custom>5000000||custom%1000!==0} onClick={()=>choose({kind:'topup',credits:custom,amount:topupPrice(custom,priceCycle),name:'自定义积分加油包'})}>¥{money(topupPrice(custom,priceCycle))} 购买<ArrowRight size={15}/></button></div></article>
      </div><p className="membership-estimate">图片和视频分别按全部积分估算，不能相加。加油包积分到账后 24 个月有效。</p>
     </>}
     {tab==='manage'&&<>
      <div className="billing-heading manage-heading"><h2>订阅与订单</h2><p>{tier?`${tier.name} · ${sub?.cycle==='year'?'年付':'月付'} · ${new Date(sub!.endsAt).toLocaleDateString()} 到期`:'尚未开通会员'}</p><button className="billing-refresh" onClick={()=>void refresh()}><RefreshCw size={15}/>刷新到账状态</button></div>
      <div className="billing-balances"><div className="bal-total"><LedgerMark size={24}/><span>总积分<small>{account.allowanceCredits?`当前可用，含今日与体验 ${count(account.allowanceCredits)}`:'当前可用余额'}</small></span><b>{count(account.balance)}</b></div><div className={`bal-member${sub?.tier?` is-${sub.tier}`:''}`}>{sub?.tier?<TierMark id={sub.tier} size={26}/>:<RealmsMark size={26}/>}<span>会员积分<small>{tier?`${tier.name} · 每 31 天发放`:'开通会员后按期发放'}</small></span><b>{count(account.subscriptionCredits)}</b></div><div className="bal-topup"><PouchMark size={24}/><span>加油包积分<small>到账后 24 个月有效</small></span><b>{count(account.topupCredits)}</b></div></div>
      <div className="billing-section-heading"><h3>最近订单</h3><span>{account.orders.length} 笔记录</span></div><div className="billing-orders">{account.orders.length===0?<div className="billing-orders-empty"><LedgerMark size={36}/><h4>暂无订单</h4><p>还没有订单，选择适合你的方案开始。</p><button onClick={()=>setTab('membership')}>看看订阅方案<ArrowRight size={15}/></button></div>:account.orders.map(o=><article key={o.id}><span className={`order-seal${o.kind==='subscription'?` tier-${o.tier}`:' order-topup'}`}>{o.kind==='subscription'?<TierMark id={o.tier} size={24}/>:<PouchMark size={24}/>}</span><div><strong>{o.kind==='subscription'?`${account.plans.find(p=>p.id===o.tier)?.name??o.tier} · ${o.cycle==='year'?'年付':'月付'}`:'积分加油包'}</strong><small>{new Date(o.createdAt).toLocaleString()} · {o.id.slice(0,8)}</small></div><span>{count(o.credits)} 积分{o.kind==='subscription'?' / 周期':''}</span><b>¥{money(o.amountFen)}</b><em className={`order-${o.status}`}>{({pending:'待支付',paid:'已到账',cancelled:'已取消'})[o.status]}</em>{owner&&o.status==='pending'&&checkoutFor(account.checkoutBase,o.id)&&<a href={checkoutFor(account.checkoutBase,o.id)} target="_blank" rel="noopener noreferrer">前往支付</a>}{owner&&o.status==='pending'&&<button disabled={busy} onClick={()=>void cancel(o.id)}>取消订单</button>}</article>)}</div><p className="billing-footnote">当前订阅为单次购买，无自动续费。未付款订单不发积分。生成时先冻结积分。确认失败退回这一项；供应商结果未知时先不退。</p>
     </>}
 <p className="billing-account-note">{sub?.source==='developer'?'开发者套餐 · 羽化年付 · 每 31 天 2,400,000 积分。 ':''}{!owner?'购买由工作区所有者操作。 ':''}生成时先冻结积分，确认失败按这一项原数退回。</p>
 </>}
 </div>{selection&&<div className="billing-confirm" role="region" aria-label="确认订单" ref={confirmRef} tabIndex={-1}><div><strong>{selection.name}</strong><p>{count(selection.credits)} 积分{selection.kind==='subscription'?' / 周期':''} · 应付 ¥{money(selection.amount)}</p>{!account?.paymentReady&&<small>暂不支持在线支付，仅保存待支付订单，不会扣款或发放积分。</small>}</div><button disabled={busy} onClick={()=>setSelection(null)}>返回选择</button><button className="billing-buy" disabled={busy} onClick={()=>void purchase()}>{busy?'正在保存…':account?.paymentReady?'创建订单并前往支付':'保存待支付订单'}</button></div>}</DialogContent></Dialog></>;
}



