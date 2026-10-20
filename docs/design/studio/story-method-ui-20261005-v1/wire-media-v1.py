from pathlib import Path
w=Path(__file__).resolve().parents[2]/'.local/frontend-work-story-method-execution-20261005-v1/studio/src'
p=w/'StoryMethodStudio.tsx'
s=p.read_text('utf8')
anchor='   {item?.runId&&<section className="sm-run">'
insert='''   {client&&group&&['direction','sample','coverage'].includes(group.key)&&<StoryMethodMediaPanel key={group.id+':'+(item?.id??'')} doc={doc} scope={scope} projection={projection} group={group} item={item} client={client} idle={idle} busy={busy} visual={draft.visual} runtime={runtime} prompts={draft.prompts} onPrompt={(key,value)=>update({prompts:{...draft.prompts,[key]:value}})} work={work} live={live} onReview={setReview} onStep={step} onGroup={()=>acceptGroup(false)} onInspect={inspectRun}/>}
'''
assert anchor in s
p.write_text(s.replace(anchor,insert+anchor),encoding='utf8')
p=w/'story-method.css'
p.write_text(p.read_text('utf8')+'''\n.sm-media-panel .mi-media{height:380px;min-height:220px;background:#081219}.sm-media-panel .mi-image-box{min-height:0;flex:1}.sm-actual-media{background:#081219;padding:12px;border-radius:8px}.sm-actual-media video{width:100%;max-height:390px;object-fit:contain}.sm-actual-media audio{width:100%}.sm-make-form{display:flex;flex-direction:column;gap:14px;border-top:1px solid #31454f;padding-top:18px}.sm-result,.sm-candidate-check{padding:14px;background:#142a2b;border:1px solid #365956;border-radius:8px;margin:14px 0}.sm-actions{display:flex;flex-wrap:wrap;gap:6px}.sm-source-description{white-space:pre-wrap;overflow-wrap:anywhere}.sm-media-panel .mi-media-large{height:auto;position:fixed;inset:12px;z-index:1500}.sm-media-panel .mi-media:fullscreen{height:100vh}.sm-media-panel .mi-media button{font-size:13px;min-height:44px}@media(max-width:760px){.sm-media-panel .mi-media{height:310px}.sm-media-panel .mi-media-large{height:auto;inset:6px}.sm-actual-media video{max-height:310px}}\n''',encoding='utf8')
