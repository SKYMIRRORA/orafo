import { useEffect, useRef, useState } from 'react';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { BUILTIN_PLUGINS, creditSpendOrder, pluginEnabled, type AccountPanel } from '@/lib/orafo/account-controls';
import { useAccountControls } from '@/lib/orafo/use-account-controls';
import { AccountRedemptionClient } from '@/lib/orafo/account-redemption';
import { useEditorDraft } from '@/lib/orafo/use-editor-draft';
import { AccountControlsStatus } from './account-controls-status';
import { BRAND_PLUGIN_LABEL } from '@/lib/brand';

export function PersonalControlDialog({ panel, onClose, redemptionConfigured, owner = false }: { panel: AccountPanel | null; onClose: () => void; redemptionConfigured?: boolean; owner?: boolean }) {
 const {client,state,controls,scopeKey,captureCurrent: captureAccount}=useAccountControls();
 const viewKey=scopeKey+':'+(panel??'closed'),lifetime=useRef({key:viewKey,epoch:0});
 if(lifetime.current.key!==viewKey)lifetime.current={key:viewKey,epoch:lifetime.current.epoch+1};
 const captureCurrent=()=>{const epoch=lifetime.current.epoch,account=captureAccount();return()=>{account();if(!panel||lifetime.current.key!==viewKey||lifetime.current.epoch!==epoch)throw new Error('原设置窗口已关闭。');};};
 useEffect(()=>()=>{lifetime.current.epoch++;},[]);
 const empty={key:viewKey,code:'',message:'',pending:'',busy:false};
 const [form,setForm]=useState(empty),ui=form.key===viewKey?form:empty,busy=useRef({key:'',value:false});
 const update=(next:Partial<typeof empty>)=>{if(lifetime.current.key===viewKey)setForm(value=>({...empty,...(value.key===viewKey?value:{}),...next}));};
 const watermark=useEditorDraft([client?.namespace??'unverified','account-watermark-input'],value=>typeof value==='string'&&value.length<=4096?value:null);
 const watermarkText=watermark.snapshot.value??controls.watermark.text;
 useEffect(()=>{if(panel!=='redeem'||!client||!owner)return;const current=captureCurrent(),redemption=new AccountRedemptionClient(client,owner,current);void redemption.read().then(value=>{current();update({pending:value?.digest??''});}).catch(()=>{try{current();update({message:'原兑换记录暂时无法读取，请核对后重试。'});}catch{/* Retired read. */}});},[client,viewKey,owner]);
 const blocked=!client||state.revision===null||state.phase==='saving'||!!state.pending;
 const save=(next:typeof controls)=>{if(client)void client.save(next,captureCurrent());};
 const redeem=async(recover=false,retry=false)=>{if(!client||!owner||busy.current.key===viewKey&&busy.current.value)return;const current=captureCurrent(),redemption=new AccountRedemptionClient(client,owner,current),ticket={key:viewKey,value:true};busy.current=ticket;update({busy:true,message:recover?'正在查询原兑换结果…':'正在核对原兑换码…'});
  try{const value=recover?await redemption.recover():await redemption.submit(ui.code,retry);current();update({busy:false,pending:'',code:'',message:value.alreadyRedeemed?`原兑换已入账${value.credits}点，没有再次发放。`:`已入账${value.credits}点，到期时间以账户为准。`});}
  catch{try{current();const value=await redemption.read();current();update({busy:false,pending:value?.digest??'',message:value?'兑换结果尚未确认；当前输入和原兑换编号仍保留，请查询原记录。':'服务器没有接受这次兑换，当前输入仍保留，可以核对后修改。'});}catch{try{current();update({busy:false,message:'兑换暂时无法核对，当前输入和原记录仍保留。'});}catch{/* Retired operation. */}}}
  finally{if(busy.current===ticket)busy.current.value=false;}
 };
 const close=()=>{lifetime.current.epoch++;busy.current={key:viewKey,value:false};update({busy:false});onClose();};
 const title=panel==='order'?'积分消耗顺序':panel==='redeem'?'权益兑换':panel==='watermark'?'AI 水印设置':BRAND_PLUGIN_LABEL;
 return <Dialog open={panel!==null} onOpenChange={open=>{if(!open)close();}}><DialogContent className="personal-control-dialog">
  <DialogTitle>{title}</DialogTitle><DialogDescription className="sr-only">{title}</DialogDescription>
  {panel==='order'&&<><ol className="personal-control-list">{creditSpendOrder.map((item,index)=><li key={item.id}><strong>{index+1}. {item.title}</strong><p>{item.detail}</p></li>)}</ol><p>这个顺序由账本执行：先冻结最先到期的积分。这里不能改成先扣充值。</p></>}
  {panel==='redeem'&&<>
   <p>工作室所有者可以兑换。同一工作室同一码只入账一次，未确认结果仅查询原记录。</p>
   {!owner&&<p role="status">只有工作室所有者可以提交或查询兑换。</p>}
   {redemptionConfigured===false&&<p role="status">兑换暂未开放。已有待确认记录仍可按原编号查询。</p>}
   <label>兑换码<input aria-label="兑换码" value={ui.code} maxLength={32} disabled={!owner||ui.busy} onChange={event=>update({code:event.target.value})}/></label>
   <button type="button" disabled={!owner||!client||ui.busy||!!ui.pending||redemptionConfigured===false} onClick={()=>void redeem()}>兑换</button>
   {ui.pending&&<><p>原兑换编号：<code>{ui.pending}</code></p><button type="button" disabled={!owner||ui.busy} onClick={()=>void redeem(true)}>查询原兑换结果</button><button type="button" disabled={!owner||ui.busy||!ui.code} onClick={()=>void redeem(false,true)}>明确使用同一兑换码重试</button></>}
   {ui.message&&<p role="status">{ui.message}</p>}
  </>}
  {panel==='watermark'&&<>
   <p>只改变本页预览文字，不修改供应商文件，也不代替去水印权益。</p>
   <label><input type="checkbox" checked={controls.watermark.show} disabled={blocked} onChange={event=>save({...controls,watermark:{...controls.watermark,show:event.target.checked}})}/>在预览上显示水印</label>
   <label>水印文字<input aria-label="水印文字" value={watermarkText} maxLength={8} disabled={!client} onChange={event=>watermark.client.setValue(event.target.value)}/></label>
   <button type="button" disabled={blocked||!watermarkText.trim()||Array.from(watermarkText.trim()).length>8} onClick={()=>save({...controls,watermark:{...controls.watermark,text:watermarkText.trim()}})}>保存水印文字</button>
   {watermarkText.trim()!==controls.watermark.text&&<p role="status">这份本机新文字尚未确认保存。</p>}
  </>}
  {panel==='plugin'&&<><p role="note">第三方插件 unsupported。这里只保存内置连接偏好，不会下载、安装或执行插件。能力仍以服务就绪状态为准。</p><ul className="personal-control-list">{BUILTIN_PLUGINS.map(plugin=><li key={plugin.id}><label><input type="checkbox" checked={pluginEnabled(controls,plugin.id)} disabled={blocked} onChange={event=>{const all=BUILTIN_PLUGINS.map(item=>item.id),base=controls.pluginsAllDisabled?[]:controls.pluginIds.length?controls.pluginIds:all;const next=event.target.checked?[...new Set([...base,plugin.id])]:base.filter(id=>id!==plugin.id);save({...controls,pluginsAllDisabled:next.length===0,pluginIds:next.length===all.length?[]:next});}}/><strong>{plugin.name}</strong></label><p>{plugin.note}</p></li>)}</ul></>}
  {(panel==='watermark'||panel==='plugin')&&<AccountControlsStatus captureCurrent={captureCurrent}/>}
  <button type="button" aria-label="关闭" onClick={close}>关闭</button>
 </DialogContent></Dialog>;
}
