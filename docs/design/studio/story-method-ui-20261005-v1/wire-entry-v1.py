from pathlib import Path
r=Path(__file__).resolve().parents[2]/'.local/frontend-work-story-method-execution-20261005-v1/studio/src'
p=r/'MethodsStudio.tsx';s=p.read_text(encoding='utf-8')
for a,b in [
('import { MethodInvocationEntry }', 'import {StoryMethodEntry,isStoryMethod} from "./StoryMethodEntry";\nimport { MethodInvocationEntry }'),
('const [invocationSkill,setInvocationSkill]', 'const [storyMethodSkill,setStoryMethodSkill] = useState<SkillDefinition|null>(null);\n  const [invocationSkill,setInvocationSkill]'),
('if(invocationMethod(s)){setDraft(structuredClone(s));setManage(true);return}', 'if(invocationMethod(s)||isStoryMethod(s)){setDraft(structuredClone(s));setManage(true);return}'),
('  if (invocationSkill) return', '  if (storyMethodSkill) return <StoryMethodEntry project={project} skill={storyMethodSkill} onClose={()=>setStoryMethodSkill(null)}/>;\n  if (invocationSkill) return'),
('onUse={s=>{if(invocationMethod(s))', 'onUse={s=>{if(isStoryMethod(s)){setStoryMethodSkill(s)}else if(invocationMethod(s))'),
('disabled={readOnly||invocationMethod(s)}','disabled={readOnly||invocationMethod(s)||isStoryMethod(s)}'),
]:
 assert a in s,a;s=s.replace(a,b)
p.write_text(s,encoding='utf-8')
p=r/'MethodInstalls.tsx';s=p.read_text(encoding='utf-8');s="import {isStoryMethod} from './StoryMethodEntry';\n"+s
a="invocationMethod(skill)?";b="isStoryMethod(skill)?'故事与分镜 → 视觉方向 → 样片 → 逐镜制作 → 声音与字幕 → 完整交付':invocationMethod(skill)?"
if a in s:s=s.replace(a,b)
p.write_text(s,encoding='utf-8')
