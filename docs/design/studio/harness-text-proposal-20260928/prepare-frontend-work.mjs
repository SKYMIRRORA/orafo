import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
const parent='.local/frontend-build-text-revision-candidate-v4';
const dest='.local/frontend-work-harness-text-proposal-20260928-v1';
const sha=b=>crypto.createHash('sha256').update(b).digest('hex');
const bytes=fs.readFileSync(parent+'/source-manifest.json');
assert.equal(sha(bytes),'6fedfecdedc31021b665b819d01aa00285501a4d0ced8090141ea97cc0433d5b');
assert.equal(fs.existsSync(dest),false);
const manifest=JSON.parse(bytes);assert.equal(manifest.files.length,900);
fs.mkdirSync(dest);
for(const f of manifest.files){assert.ok(!path.isAbsolute(f.path)&&f.path.split('/').every(p=>p&&p!=='.'&&p!=='..'));const b=fs.readFileSync(parent+'/'+f.path);assert.equal(sha(b),f.sha256);assert.equal(b.length,f.bytes);const target=dest+'/'+f.path;fs.mkdirSync(path.dirname(target),{recursive:true});fs.writeFileSync(target,b,{flag:'wx'});}
fs.writeFileSync(dest+'/parent-source-manifest.json',bytes,{flag:'wx'});
console.log(JSON.stringify({destination:dest,files:manifest.files.length,parentSHA256:sha(bytes)}));
