from pathlib import Path
w=Path(__file__).resolve().parents[2]/'.local/frontend-work-story-method-execution-20261005-v1/studio/src'
p=w/'StoryMethodStructure.tsx';s=p.read_text('utf8').replace("const{s:unused,...rest}={} as {s?:string};",'');p.write_text(s,encoding='utf8')
p=w/'StoryMethodEditing.tsx';s=p.read_text('utf8').replace('maxOutputTokens:0,maxDurationSeconds:600','maxOutputTokens:256,maxDurationSeconds:600');p.write_text(s,encoding='utf8')
p=w/'StoryMethodStudio.tsx';s=p.read_text('utf8').replace("import {StoryMethodDelivery} from './StoryMethodDelivery';","import {StoryMethodDelivery} from './StoryMethodDelivery';\nimport {StoryMethodStructure} from './StoryMethodStructure';\nimport {StoryMethodControls} from './StoryMethodControls';")
s=s.replace("(c.blockers??[]).join('；')||'结构尚有缺项。'","(c.blockers??[]).map(b=>b.message).join('；')||'结构尚有缺项。'")
start=s.index('<><h3>{projection.source.scriptEntity.title}</h3>')
end=s.index("{group.state!=='accepted'",start)
s=s[:start]+'''<><StoryMethodStructure source={projection.source} idle={idle&&group.state!=='accepted'} prompts={draft.prompts} onPrompt={(key,value)=>update({prompts:{...draft.prompts,[key]:value}})} work={work} onStep={step}/>'''+s[end:]
anchor='  </section><aside className="sm-inspector">'
assert anchor in s
s=s.replace(anchor,'''   {group&&item?.runId&&group.state!=='accepted'&&<StoryMethodControls scope={scope} projection={projection} group={group} item={item} runtime={runtime} disabled={!idle} onReview={setReview}/>}
'''+anchor)
p.write_text(s,encoding='utf8')
