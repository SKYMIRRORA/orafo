import fs from 'node:fs';import path from 'node:path';import crypto from 'node:crypto';import {fileURLToPath} from 'node:url';
const dir=path.dirname(fileURLToPath(import.meta.url));const output=path.join(dir,'design-manifest-v1.json');if(fs.existsSync(output))throw new Error('manifest already fixed');
const sha=b=>crypto.createHash('sha256').update(b).digest('hex');
const read=file=>{const b=fs.readFileSync(path.join(dir,file));return {file,bytes:b.length,sha256:sha(b)}};
const provenance=JSON.parse(fs.readFileSync(path.join(dir,'generation-provenance-v1.json'),'utf8'));
const images=provenance.images.map(p=>{const b=fs.readFileSync(path.join(dir,p.file));const original=fs.readFileSync(p.generatedPath);if(!b.equals(original))throw new Error('copy mismatch '+p.file);return {...read(p.file),width:b.readUInt32BE(16),height:b.readUInt32BE(20),prompt:read(p.prompt)};});
const supporting=['scope-v1.md','controls-and-states-v1.md','self-review-v1.json','generation-provenance-v1.json'].map(read);
const data={schemaVersion:1,status:'AWAITING_ROOT_IMAGE_REVIEW',parentFrontend:{files:1288,manifestSHA256:'f2bda7a490b485f180302a37baea7335550c06edaaaee272129a44035e38d096'},backend:{files:713,manifestSHA256:'b121f839d21376519bff0cbd6a0143dd28903f9f9d51689a886a92ce59a19823',mergedContractNote:'G01+G05 combined DTS provided by B; G01 wire unchanged'},images,supporting,productCodeChanged:false,providerCalls:0,servicesChanged:false};
fs.writeFileSync(output,JSON.stringify(data,null,2)+'\n');console.log(JSON.stringify({manifest:output,sha256:sha(fs.readFileSync(output)),images},null,2));

