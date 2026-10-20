from pathlib import Path
import json,hashlib
r=Path(__file__).resolve().parents[2]
a=json.loads((r/'.local/backend-build-story-method-execution-candidate-v1/openapi.json').read_text(encoding='utf-8'))
todo=[n for n in a['components']['schemas'] if n.startswith(('StoryMethod','CreateStoryMethod','AcceptStoryMethod'))]
defs={}
def walk(v):
 if isinstance(v,dict):
  if '$ref' in v:
   n=v['$ref'].rsplit('/',1)[-1]
   if n not in defs:todo.append(n)
  for x in v.values():walk(x)
 elif isinstance(v,list):
  for x in v:walk(x)
while todo:
 n=todo.pop()
 if n in defs:continue
 defs[n]=a['components']['schemas'][n];walk(defs[n])
w=r/'.local/frontend-work-story-method-execution-20261005-v1/studio/src'
s='// Generated from fixed G02 OpenAPI; exact schema subset, not handwritten wire.\nexport const storyMethodSchemas: Record<string, unknown> = '+json.dumps(defs,ensure_ascii=False,separators=(',',':'))+';\n'
(w/'StoryMethodSchemas.ts').write_text(s,encoding='utf-8')
print({'schemas':len(defs),'bytes':len(s.encode('utf-8')),'sha256':hashlib.sha256(s.encode('utf-8')).hexdigest()})
