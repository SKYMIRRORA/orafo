import fs from 'node:fs';import path from 'node:path';import {fileURLToPath} from 'node:url';
import {readProfile as readBase} from '../render.mjs';import {sha} from './request.mjs';
import {validateStaticRegularFont} from './font-policy.mjs';
const dir=path.dirname(fileURLToPath(import.meta.url)),base=readBase(path.dirname(dir));
for(const f of base.fonts)validateStaticRegularFont(fs.readFileSync(path.join(dir,'..',f.path)));
const files=['cli.mjs','render.mjs','request.mjs','create-profile.mjs','font-policy.mjs'].map(p=>({path:p,sha256:sha(fs.readFileSync(path.join(dir,p)))}));
const profile={schemaVersion:1,rendererVersion:'orafo-graphic-canvas-v2',baseProfileDigest:base.digest,nodeVersion:base.nodeVersion,browserVersion:base.browserVersion,moduleSHA256:base.moduleSHA256,fonts:base.fonts,files};
fs.writeFileSync(path.join(dir,'renderer-profile.json'),JSON.stringify(profile,null,2)+'\n',{flag:'wx'});console.log(JSON.stringify({profileDigest:sha(fs.readFileSync(path.join(dir,'renderer-profile.json'))),baseProfileDigest:base.digest}));
