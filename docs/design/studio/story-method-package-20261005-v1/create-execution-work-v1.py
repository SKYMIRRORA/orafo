from pathlib import Path
import hashlib,json

root=Path(__file__).resolve().parents[2]
work=root/'.local/backend-work-story-method-execution-20261005-v1'
evidence=root/'evidence/story-method-execution-20261005-v1'
assert not work.exists() and not evidence.exists()
evidence.mkdir(parents=True)
base=root/'.local/backend-work-creative-decisions-20261005-v3'
source=root/'.local/backend-build-story-method-source-candidate-v2'
bmanifest=root/'evidence/creative-decisions-20261005-v1/source-manifest-v1.json'
assert hashlib.sha256(bmanifest.read_bytes()).hexdigest()=='8ac2d5e68fa174cc89fae3864a8123eba9a2d7c653341ba24a1005e4d8eea1f3'
files={};lineage=[]
for item in json.loads(bmanifest.read_text(encoding='utf-8'))['files']:
    b=(base/item['path']).read_bytes()
    assert hashlib.sha256(b).hexdigest()==item['sha256'] and len(b)==item['bytes'],item['path']
    files[item['path']]=b
    lineage.append({'path':item['path'],'from':'PF17-fixed-755','sha256':item['sha256']})
sourceManifest=source/'source-manifest.json'
assert hashlib.sha256(sourceManifest.read_bytes()).hexdigest()=='f3db16804b1e4ddafdcfdf3c5cfeb167211e652afd4aed6505b6fad73452a3fa'
owned=json.loads((root/'evidence/story-method-source-20261005-v1/owned-manifest.json').read_text(encoding='utf-8'))['files']
for item in owned:
    rel=item['path']
    if rel in ['internal/httpapi/server.go','internal/httpapi/openapi.go','openapi.json']:continue
    assert rel not in files,rel
    b=(source/rel).read_bytes();files[rel]=b
    lineage.append({'path':rel,'from':'G02-source-fixed-v2','sha256':hashlib.sha256(b).hexdigest()})
for rel,anchor,addition in [
    ('internal/httpapi/server.go','s.registerFilm(r)','s.registerStoryMethodSource(r)'),
    ('internal/httpapi/openapi.go','registerFilmOpenAPI(paths, schemas)','registerStoryMethodSourceOpenAPI(paths, schemas)')]:
    before=files[rel].decode('utf-8');assert before.count(anchor)==1 and addition not in before
    lines=before.splitlines(True)
    for i,line in enumerate(lines):
        if anchor in line:
            prefix=line[:len(line)-len(line.lstrip())];ending='\r\n' if line.endswith('\r\n') else '\n'
            lines.insert(i+1,prefix+addition+ending);break
    files[rel]=''.join(lines).encode('utf-8')
    lineage.append({'path':rel,'from':'one-line-G02-registry-on-PF17','sha256':hashlib.sha256(files[rel]).hexdigest()})
manifest=[]
for rel,b in sorted(files.items()):
    dst=work/rel;dst.parent.mkdir(parents=True,exist_ok=True);dst.write_bytes(b)
    manifest.append({'path':rel,'sha256':hashlib.sha256(b).hexdigest(),'bytes':len(b)})
(evidence/'initial-union-manifest.json').write_text(json.dumps({'schemaVersion':1,'status':'private-work-baseline-not-final-candidate','openapiAndDTS':'inherited PF17 bytes; regenerate after new G02 contracts','files':manifest,'lineage':lineage},ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
print({'work':str(work),'files':len(files),'migrations':len([x for x in files if x.startswith('migrations/') and x.endswith('.sql')])})
