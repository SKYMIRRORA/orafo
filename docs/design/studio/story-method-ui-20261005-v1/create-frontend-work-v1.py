from pathlib import Path
import json,hashlib
r=Path(__file__).resolve().parents[2]
p=r/'.local/frontend-build-narrative-film-candidate-v29'
w=r/'.local/frontend-work-story-method-execution-20261005-v1'
assert not w.exists()
m=p/'source-manifest.json'
assert hashlib.sha256(m.read_bytes()).hexdigest()=='3e7776c73a087830111b505ce8a2166492969cdc93e5a21adf386de4d9474f86'
for f in json.loads(m.read_text(encoding='utf-8'))['files']:
 b=(p/f['path']).read_bytes();assert hashlib.sha256(b).hexdigest()==f['sha256'],f['path']
 t=w/f['path'];t.parent.mkdir(parents=True,exist_ok=True);t.write_bytes(b)
b=(r/'.local/backend-build-story-method-execution-candidate-v1/generated/api.d.ts').read_bytes()
(w/'studio/src/story-method-api.d.ts').write_bytes(b)
print(w)
