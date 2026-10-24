/** Offline fixture: real selectors, inert callbacks, no project or model execution. */
import { useState } from 'react';
import { createRoot } from 'react-dom/client';
import { ComposerPicks } from '../components/canvas/composer-picks';
import { CreationModeMenu } from '../components/canvas/creation-mode-menu';
import type { CreativeMode, ScriptTask } from '../lib/orafo/script-assistant';
import '../app/globals.css';
import '../components/canvas/canvas-tokens.css';

function Review() {
 const [skillOpen, setSkillOpen] = useState(false);
 const [mode, setMode] = useState<CreativeMode>('general');
 const [task, setTask] = useState<ScriptTask>();
 const [instruction, setInstruction] = useState('保留当前未发送的创作要求。');
 const [receipt, setReceipt] = useState('尚无回调');
 return <main className="workspace-v2" style={{ maxWidth: 680, minHeight: '100dvh', margin: '0 auto', padding: '24px 16px', color: '#ececec' }}>
  <h1 style={{ fontSize: 20, fontWeight: 500 }}>资源标签组件检查</h1>
  <p style={{ margin: '12px 0', color: '#aaa', fontSize: 13, lineHeight: 1.7 }}>仅界面预览。选择技能与模式只记录回调，不请求 API、不创建项目或生成。</p>
  <label style={{ display: 'grid', gap: 10, marginTop: 40, fontSize: 14 }}>未发送的创作要求<textarea aria-label="预览创作要求" value={instruction} onChange={event => setInstruction(event.target.value)} style={{ minHeight: 130, width: '100%', padding: 12, border: '1px solid #444', borderRadius: 10, background: '#212121', color: '#eee', resize: 'vertical' }} /></label>
  <div style={{ display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: 8, marginTop: 20, padding: 8, background: '#212121', borderRadius: 12 }}>
   <CreationModeMenu mode={mode} task={task} onChange={(nextMode, nextTask) => { setMode(nextMode); setTask(nextTask); setReceipt(`模式回调 ${nextMode} ${nextTask ?? ''}`); }} />
   <ComposerPicks models={[]} instruction={instruction} onInstruction={text => { setInstruction(text); setReceipt('技能回调：仅填入文字'); }} skillOpen={skillOpen} onSkillOpen={setSkillOpen} onLibrary={() => setReceipt('仅记录打开技能库')} onCreationSkill={id => setReceipt(`技能回调 ${id}，未发请求`)} />
   <button type="button" onClick={() => setSkillOpen(true)} style={{ padding: '8px 10px', minHeight: 40, color: '#ddd' }}>打开技能</button>
  </div>
  <output aria-label="组件回调记录" style={{ display: 'block', marginTop: 24, color: '#aaa', fontSize: 13, overflowWrap: 'anywhere' }}>{receipt}</output>
 </main>;
}

document.body.style.overflow = 'auto';
createRoot(document.getElementById('root')!).render(<Review />);
