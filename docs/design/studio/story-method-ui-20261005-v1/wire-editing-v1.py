from pathlib import Path
w=Path(__file__).resolve().parents[2]/'.local/frontend-work-story-method-execution-20261005-v1/studio/src'
p=w/'StoryMethodStudio.tsx';s=p.read_text('utf8')
s=s.replace("import {StoryMethodMediaPanel} from './StoryMethodMedia';","import {StoryMethodMediaPanel} from './StoryMethodMedia';\nimport {StoryMethodEditing} from './StoryMethodEditing';")
anchor='   {item?.runId&&<section className="sm-run">'
assert anchor in s
s=s.replace(anchor,'''   {client&&group?.key==='sound-edit'&&item&&<StoryMethodEditing doc={doc} scope={scope} projection={projection} group={group} item={item} client={client} idle={idle} busy={busy} sound={draft.sound} runtime={runtime} prompts={draft.prompts} onPrompt={(key,value)=>update({prompts:{...draft.prompts,[key]:value}})} work={work} live={live} onReview={setReview} onStep={step} onGroup={()=>acceptGroup(false)} onInspect={inspectRun}/>}
'''+anchor)
p.write_text(s,encoding='utf8')
p=w/'story-method.css';p.write_text(p.read_text('utf8')+'''\n.sm-edit-panel,.sm-caption-panel{display:flex;flex-direction:column;gap:14px}.sm-voice-line,.sm-caption-line{padding:16px;border:1px solid #29414b;background:#13252c;border-radius:9px;display:flex;flex-direction:column;gap:12px}.sm-edit-panel [role=tab][aria-selected=true]{border-color:#75dcca;color:#9ff3df;background:#193730}\n''',encoding='utf8')
