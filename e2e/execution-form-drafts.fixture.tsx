import { useState } from 'react';
import { createRoot } from 'react-dom/client';
import { ExecutionWorkbench } from '@/components/assistant/execution-workbench';
import { PythonExecution } from '@/components/assistant/python-execution';
import { snapshotFixture } from '@/lib/orafo/fixtures';
const snapshot=snapshotFixture();
(window as any).executionDraftFixture=snapshot;
function App(){
 const [shown,setShown]=useState(true),[actor,setActor]=useState('a'),[task,setTask]=useState('task-a');
 const namespace=`00000000-0000-4000-8000-000000000001:1:00000000-0000-4000-8000-000000000002:00000000-0000-4000-8000-00000000000${actor==='a'?'3':'4'}`;
 (window as any).executionDraftNamespace=namespace;
 const props={namespace,scope:{projectId:snapshot.project.id,branchId:snapshot.project.branchId},assets:snapshot.assets,draftScope:['personal-task',task]};
 return <main style={{maxWidth:760,margin:'0 auto',padding:16}}><nav><button onClick={()=>setShown(v=>!v)}>{shown?'收起任务':'重新打开任务'}</button><button onClick={()=>setActor(v=>v==='a'?'b':'a')}>切换账号 {actor}</button><button onClick={()=>setTask(v=>v==='task-a'?'task-b':'task-a')}>切换对话 {task}</button></nav>{shown&&<div key={`${namespace}:${task}`}>{!new URLSearchParams(location.search).has('workbench-only')&&<PythonExecution {...props}/>}<ExecutionWorkbench {...props}/></div>}</main>;
}
document.body.style.cssText='margin:0;background:#101512;color:#e4ebe6;font:16px/1.75 sans-serif';
createRoot(document.getElementById('root')!).render(<App/>);
