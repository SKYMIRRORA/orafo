from pathlib import Path
w=Path(__file__).resolve().parents[2]/'.local/frontend-work-story-method-execution-20261005-v1/studio/src'
p=w/'StoryMethodModel.ts';s=p.read_text('utf8').replace("&&a.resultId===i.request.resultId&&a.original",'&&a.original');p.write_text(s,encoding='utf8')
p=w/'StoryMethodStudio.tsx';s=p.read_text('utf8').replace("import {StoryMethodControls} from './StoryMethodControls';","import {StoryMethodControls} from './StoryMethodControls';\nimport {invocationReasonLabel} from './MethodInvocationViews';")
s=s.replace("const alive=useRef(true)","const heading=useRef<HTMLHeadingElement>(null),contentBox=useRef<HTMLElement>(null);const alive=useRef(true)")
needle=" async function work(fn:()=>Promise<void>)"
insert=" useEffect(()=>{const id=requestAnimationFrame(()=>{heading.current?.focus({preventScroll:true});if(contentBox.current)contentBox.current.scrollTop=0});return()=>cancelAnimationFrame(id)},[group?.id,editing,review?.intent.id]);\n"
assert needle in s;s=s.replace(needle,insert+needle)
s=s.replace('<h1 tabIndex={-1} data-autofocus>故事短片</h1>','<h1 ref={heading} tabIndex={-1} data-autofocus>故事短片</h1>')
s=s.replace('<section className="sm-content">','<section ref={contentBox} className="sm-content">')
s=s.replace("onPackageSelection={packageSelection}","onPackageSelection={v=>work(()=>packageSelection(v))}")
s=s.replace("item.reason?' · '+item.reason:''","item.reason?' · '+invocationReasonLabel(item.reason):''")
s=s.replace("<summary>{a.error?.message||'查看原任务输出'}</summary>","<summary>查看原任务输出与诊断</summary>{a.error?.message&&<p>{a.error.message}</p>}")
s=s.replace("<p>{runtime.unknown?", "<p>{runtime.unknown?")
p.write_text(s,encoding='utf8')
