import fs from 'node:fs';import path from 'node:path';import crypto from 'node:crypto';
const root='C:/Users/qianye/Documents/ChatGPT/orafo/rebuild';
const source=path.join(root,'.local/backend-build-narration-product-union-v2');
const target=path.join(root,'.local/backend-work-series-adaptation-20261005-v1');
const pin='c3f900ece63bad8d6868bed2f923b5f86c18a44298aabb94dc1b85f31bbc7785';
const sha=v=>crypto.createHash('sha256').update(v).digest('hex');
const raw=fs.readFileSync(path.join(source,'source-manifest.json'));if(sha(raw)!==pin)throw Error('parent manifest changed');
if(fs.existsSync(target))throw Error('work already exists; no overwrite');
const m=JSON.parse(raw);if(m.files.length!==1283)throw Error('count mismatch');
for(const f of m.files){if(path.isAbsolute(f.path)||f.path.split(/[\\/]/).includes('..'))throw Error('unsafe path');const b=fs.readFileSync(path.join(source,f.path));if(b.length!==f.bytes||sha(b)!==f.sha256)throw Error('parent byte mismatch '+f.path);}
fs.mkdirSync(target,{recursive:true});for(const f of m.files){const dest=path.join(target,f.path);fs.mkdirSync(path.dirname(dest),{recursive:true});fs.copyFileSync(path.join(source,f.path),dest);if(sha(fs.readFileSync(dest))!==f.sha256)throw Error('copy mismatch '+f.path);}
const result={schemaVersion:1,source,target,sourceManifestSHA256:pin,files:m.files.length,allBytesVerified:true,profile:'series-adaptation-v1',migration:'069',productImplemented:false,servicesChanged:false,providerCalls:0};
const dir=path.join(root,'evidence/series-adaptation-method-20261005-v1');fs.mkdirSync(dir,{recursive:true});fs.writeFileSync(path.join(dir,'work-baseline-v1.json'),JSON.stringify(result,null,2)+'\n');console.log(JSON.stringify(result));
