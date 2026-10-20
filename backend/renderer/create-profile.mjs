import fs from 'node:fs';import path from 'node:path';import {fileURLToPath} from 'node:url';import {sha} from './request.mjs';
const dir=path.dirname(fileURLToPath(import.meta.url)),raw=fs.readFileSync(path.join(dir,'runtime-dependency-manifest.json')),runtime=JSON.parse(raw);
function walk(root,prefix=''){return fs.readdirSync(root,{withFileTypes:true}).flatMap(f=>{const p=prefix+f.name;if(f.isSymbolicLink())throw Error('renderer bundle symlink');return f.isDirectory()?walk(path.join(root,f.name),p+'/'):[{path:p,sha256:sha(fs.readFileSync(path.join(root,f.name))),bytes:fs.statSync(path.join(root,f.name)).size}];});}
const names=['cli.mjs','render.mjs','request.mjs','browser-context.mjs','artboard.bundle.js'];
const files=names.map(p=>({path:p,sha256:sha(fs.readFileSync(path.join(dir,p))),bytes:fs.statSync(path.join(dir,p)).size}));
for(const folder of ['fonts','node_modules/playwright-core'])for(const f of walk(path.join(dir,folder)))files.push({...f,path:folder+'/'+f.path});
const fonts=JSON.parse(fs.readFileSync(path.join(dir,'fonts/manifest.json'))).map(f=>({id:f.id,sha256:f.sha256,path:'fonts/'+f.file,ranges:f.ranges}));
for(const f of fonts)if(sha(fs.readFileSync(path.join(dir,f.path)))!==f.sha256)throw Error('font pin');
const profile={schemaVersion:1,rendererVersion:'orafo-artboard-canvas-v1',runtimeManifestSHA256:sha(raw),nodeVersion:runtime.node.version,nodeSHA256:runtime.node.sha256,browserVersion:'153.0.8010.12',browserExecutable:runtime.browser.executable,browserSHA256:runtime.browser.sha256,moduleSHA256:sha(fs.readFileSync(path.join(dir,'artboard.bundle.js'))),fonts,files};
fs.writeFileSync(path.join(dir,'renderer-profile.json'),JSON.stringify(profile,null,2)+'\n',{flag:'wx'});console.log(JSON.stringify({profileDigest:sha(fs.readFileSync(path.join(dir,'renderer-profile.json'))),files:files.length,fonts:fonts.length}));
