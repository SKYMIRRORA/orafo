import { useRef, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { WorkspaceAssistant } from '@/components/canvas/workspace-assistant';
import { useDraftPosition } from '@/lib/orafo/use-draft-position';
import type { NodeConversationMessage } from '@/components/canvas/conversation-history';

const initial:NodeConversationMessage[]=Array.from({length:35},(_,i)=>({id:`message-${i}`,role:'agent',text:`原消息 ${i}：${'保留真实正文与顺序。'.repeat(12)}`,source:'model',status:'running'}));
function App(){
 const [tick,setTick]=useState(0),[messages,setMessages]=useState(initial),[instruction,setInstruction]=useState('原未发送要求\n'.repeat(30)),[documentVersion,setDocumentVersion]=useState('原剧本正文'),[documentTitle,setDocumentTitle]=useState('原剧本'),[target,setTarget]=useState('node-a'),[thread,setThread]=useState('thread-a'),[project,setProject]=useState('project-a'),[branch,setBranch]=useState('branch-a'),[opened,setOpened]=useState(-1),[busy,setBusy]=useState(false),[empty,setEmpty]=useState(false),[mounted,setMounted]=useState(true);
 const host=useRef<HTMLDivElement>(null);useDraftPosition(['assistant-scroll-fixture',project,branch,target,thread],host,mounted);
 const none=()=>{};
 return <main className="assistant-scroll-fixture"><style>{'.assistant-scroll-fixture{font:14px sans-serif;background:#181818;color:white;min-height:100vh}.fixture-controls{display:flex;flex-wrap:wrap;gap:6px;max-width:1000px}.assistant-scroll-host{height:650px;width:560px;position:relative}.assistant-scroll-host .workspace-assistant{inset:0!important;width:100%!important}.assistant-scroll-host .workspace-chat{min-height:0;overflow:auto}.workspace-message-copy{white-space:pre-wrap}.assistant-scroll-host textarea{box-sizing:border-box;width:100%}'}</style>
  <div className="fixture-controls">
   <button onClick={()=>setTick(n=>n+1)}>无关重绘 {tick}</button>
   <button onClick={()=>setMessages(rows=>[...rows,{id:`new-${rows.length}`,role:'agent',text:'新消息完整正文。'.repeat(40),source:'model'}])}>追加消息</button>
   <button onClick={()=>setMessages(rows=>rows.map((row,i)=>i===rows.length-1?{...row,text:row.text+'同 ID 流式正文。'.repeat(40)}:row))}>同ID改文字</button>
   <button onClick={()=>setMessages(rows=>rows.map((row,i)=>i===rows.length-1?{...row,status:row.status==='failed'?'running':'failed'}:row))}>同ID改状态</button>
   <button onClick={()=>setDocumentVersion(value=>value+'新正文')}>改文档内容</button>
   <button onClick={()=>setDocumentTitle(value=>value+'新标题')}>改文档标题</button>
   <button onClick={()=>setTarget(value=>value==='node-a'?'node-b':'node-a')}>切节点</button>
   <button onClick={()=>setThread(value=>value==='thread-a'?'thread-b':'thread-a')}>切原线程</button>
   <button onClick={()=>setProject(value=>value==='project-a'?'project-b':'project-a')}>切工程</button>
   <button onClick={()=>setBranch(value=>value==='branch-a'?'branch-b':'branch-a')}>切分支</button>
   <button onClick={()=>setBusy(value=>!value)}>改变状态</button>
   <button onClick={()=>setEmpty(value=>!value)}>空态</button>
   <button onClick={()=>setMounted(value=>!value)}>卸载重开</button>
   <output aria-label="文档回调版本">{opened}</output>
  </div>
  <div ref={host} className="assistant-scroll-host"><div className="fixture-world" style={{transform:`translateX(${tick%2}px)`}} />{mounted&&<WorkspaceAssistant targetId={target} documentsVersion={documentVersion} projectId={project} branchId={branch} title="原节点" kind="shot" prompt="原描述" image="" mode="general" onMode={none} instruction={instruction} onInstruction={setInstruction} messages={empty?[]:messages} documents={[{id:'script',title:documentTitle,onOpen:()=>setOpened(tick)}]} activeConversationId={thread} scriptId="script" conversations={[]} blockedConversationCards={[]} onConversation={()=>false} busy={busy} issues={[]} onSend={none} onCancel={none} onApply={none} onDiscard={none} onOpenScript={none} onEdit={none} onReset={none} onFocus={none} onGenerate={none} summary={{running:0,failed:0,waiting:0,items:[]}} onProgress={none} onFocusTask={none} history={{hasOlder:true,onLoadOlder:async()=>{setMessages(rows=>[{id:`older-${rows.length}`,role:'agent',text:'更早的完整原文。'.repeat(40),source:'model'},...rows]);}}}/>}</div>
 </main>;
}
createRoot(document.getElementById('root')!).render(<App/>);
