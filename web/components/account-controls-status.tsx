import { useAccountControls } from '@/lib/orafo/use-account-controls';
export function AccountControlsStatus({ captureCurrent = () => () => {} }: { captureCurrent?: () => () => void }) {
 const {client,state}=useAccountControls();
 return <div className="account-controls-status" aria-live="polite">
  {state.message&&<p role={state.phase==='error'||state.phase==='conflict'?'alert':'status'}>{state.message}</p>}
  <p>本机草稿仅在本浏览器、当前账号和工作室保留。</p>
  {client&&(!!state.pending||['unknown','error','conflict'].includes(state.phase))&&<button type="button" onClick={()=>{try{const current=captureCurrent();current();void client.load(current).catch(()=>undefined);}catch{/* Retired view. */}}}>读取服务器核对当前设置</button>}
  {client&&state.pending&&state.phase!=='saving'&&<button type="button" onClick={()=>{void client.retry(captureCurrent());}}>明确使用原内容重试保存</button>}
  {client&&state.hasConflict&&!state.pending&&<button type="button" onClick={()=>{void client.useServerBaseline(captureCurrent()).catch(()=>undefined);}}>保留原稿，使用服务器偏好作为新编辑起点</button>}
 </div>;
}
