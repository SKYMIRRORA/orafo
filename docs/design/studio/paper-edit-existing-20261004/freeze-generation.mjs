import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import {fileURLToPath} from 'node:url';
const dir=path.dirname(fileURLToPath(import.meta.url));
const sha=bytes=>crypto.createHash('sha256').update(bytes).digest('hex');
const originals={
 'desktop-v1.png':'exec-39ad148e-a00e-49ba-a170-bd1f0f539117.png',
 'states-v1.png':'exec-efbbdcf2-0678-49b3-b876-0c0715dd335c.png',
 'mobile-v1.png':'exec-5e465cb9-66c0-4cf3-804d-730e093bdfa7.png',
 'desktop-v2.png':'exec-96a7322d-0144-44ca-8e56-9969d40b5828.png',
 'states-v2.png':'exec-5b4d0b52-788a-44f3-97e8-cd11754851c0.png',
 'mobile-v2.png':'exec-9ce2e522-2279-41ef-8de0-832874d18f04.png'
};
const items=[];
for(const[name,original]of Object.entries(originals)){
 const bytes=fs.readFileSync(path.join(dir,name));
 const source=path.join('C:/Users/qianye/.codex/generated_images/01a0e103-711a-7542-b023-b4afa9fa3dc1',original);
 if(sha(fs.readFileSync(source))!==sha(bytes))throw Error('copy_mismatch');
 items.push({path:name,bytes:bytes.length,sha256:sha(bytes),width:bytes.readUInt32BE(16),height:bytes.readUInt32BE(20),original:source.replaceAll('\\','/'),prompt:'prompt-'+name.replace('.png','.txt'),generation:name.includes('v1')?'generate':'edit',reference:name.includes('v2')?name.replace('v2','v1'):null});
}
const other=fs.readdirSync(dir).filter(name=>name.endsWith('.txt')||name==='self-review-v2.md').sort().map(name=>{const b=fs.readFileSync(path.join(dir,name));return{path:name,bytes:b.length,sha256:sha(b)}});
const data={schemaVersion:1,tool:'image_gen.imagegen',mode:'built-in',kind:'ui-mockup',images:items,documents:other,sourceContract:'evidence/paper-edit-existing-20261004/contract-v1/contract.md',sourceContractSHA256:'bd124b7977d896e03ab2f3fc7d9156ce1cd538d463bc5969e8bb72d9e6ea6dbd',status:'GENERATOR_REVIEW_WITH_MANDATORY_CORRECTIONS_PENDING_ROOT',rootApproved:false,actualBrowserQA:false,productCodeWritten:false,formalAccessed:false};
fs.writeFileSync(path.join(dir,'generation-manifest.json'),JSON.stringify(data,null,2)+'\n',{flag:'wx'});
process.stdout.write(JSON.stringify({images:items.map(({path,sha256,width,height})=>({path,sha256,width,height})),manifestSHA256:sha(fs.readFileSync(path.join(dir,'generation-manifest.json'))),reviewSHA256:other.find(x=>x.path==='self-review-v2.md').sha256})+'\n');
