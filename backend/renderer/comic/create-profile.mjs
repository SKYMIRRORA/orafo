import fs from 'node:fs';import path from 'node:path';import {fileURLToPath} from 'node:url';
import {readProfile as readBase} from '../render.mjs';import {sha} from './request.mjs';
const dir=path.dirname(fileURLToPath(import.meta.url)),base=readBase(path.dirname(dir));
const files=['cli.mjs','render.mjs','request.mjs','create-profile.mjs','comic.bundle.js','shared/comicRenderer.ts'].map(p=>({path:p,sha256:sha(fs.readFileSync(path.join(dir,p)))}));
const profile={schemaVersion:1,rendererVersion:'orafo-comic-canvas-v1',baseProfileDigest:base.digest,moduleSHA256:sha(fs.readFileSync(path.join(dir,'comic.bundle.js'))),nodeVersion:base.nodeVersion,browserVersion:base.browserVersion,fonts:base.fonts,files};
fs.writeFileSync(path.join(dir,'renderer-profile.json'),JSON.stringify(profile,null,2)+'\n',{flag:'wx'});console.log(JSON.stringify({profileDigest:sha(fs.readFileSync(path.join(dir,'renderer-profile.json'))),baseProfileDigest:base.digest}));
