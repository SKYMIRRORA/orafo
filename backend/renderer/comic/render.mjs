import fs from 'node:fs';import path from 'node:path';import {createRequire} from 'node:module';
import {readProfile as readBase} from '../render.mjs';import {restrictedContext} from '../browser-context.mjs';
import {sha,validateRequest} from './request.mjs';
const require=createRequire(import.meta.url),{chromium}=require('playwright-core');
export function readProfile(dir){const base=readBase(path.dirname(dir)),raw=fs.readFileSync(path.join(dir,'renderer-profile.json')),p=JSON.parse(raw);if(p.baseProfileDigest!==base.digest||p.rendererVersion!=='orafo-comic-canvas-v1'||p.nodeVersion!==base.nodeVersion||p.browserVersion!==base.browserVersion||JSON.stringify(p.fonts)!==JSON.stringify(base.fonts))throw Error('COMIC_RUNTIME_CHANGED');for(const f of p.files){const file=path.resolve(dir,f.path);if(!file.startsWith(path.resolve(dir)+path.sep)||sha(fs.readFileSync(file))!==f.sha256)throw Error('COMIC_RUNTIME_CHANGED');}if(sha(fs.readFileSync(path.join(dir,'comic.bundle.js')))!==p.moduleSHA256)throw Error('COMIC_RUNTIME_CHANGED');return {...p,digest:sha(raw),browserExecutable:base.browserExecutable};}
export async function render(dir,input,raw,signal){const profile=readProfile(dir);validateRequest(input,profile);if(signal?.aborted)throw Error('COMIC_CANCELLED');
 const browser=await chromium.launch({headless:true,executablePath:profile.browserExecutable,args:['--disable-gpu','--force-color-profile=srgb','--disable-background-networking','--disable-component-update','--disable-sync','--disable-extensions'],timeout:15000});
 const abort=()=>{void browser.close();};signal?.addEventListener('abort',abort,{once:true});if(signal?.aborted)abort();let context;
 try{const restricted=await restrictedContext(browser);context=restricted.context;const {page,blocked}=restricted;if(await browser.version()!==profile.browserVersion)throw Error('COMIC_RUNTIME_CHANGED');
  await page.addScriptTag({content:fs.readFileSync(path.join(dir,'comic.bundle.js'),'utf8')});
  const fonts=input.fonts.map(f=>{const actual=profile.fonts.find(v=>v.id===f.fontId);return {...actual,base64:fs.readFileSync(path.join(path.dirname(dir),actual.path)).toString('base64')};});
  const outputs=await page.evaluate(async({input,fonts})=>{const decode=s=>Uint8Array.from(atob(s),c=>c.charCodeAt(0)),images=new Map(),urls=[];
   try{for(const f of fonts){const face=new FontFace('ORAFO_'+f.sha256,decode(f.base64),{weight:'100 900'});document.fonts.add(await face.load());}await document.fonts.ready;
    for(const a of input.images){const url=URL.createObjectURL(new Blob([decode(a.base64)],{type:a.mimeType}));urls.push(url);const image=await new Promise((resolve,reject)=>{const i=new Image();i.onload=()=>resolve(i);i.onerror=()=>reject(Error('COMIC_IMAGE_DECODE_FAILED'));i.src=url;});const w=a.orientation>=5?a.height:a.width,h=a.orientation>=5?a.width:a.height;if(image.naturalWidth!==w||image.naturalHeight!==h)throw Error('COMIC_IMAGE_DIMENSIONS_CHANGED');images.set(a.assetId,image);}
    const family=name=>{const id=name==='sans-serif'||name==='Noto Sans CJK SC'?'noto-sans-sc-v1':name==='serif'||name==='Noto Serif CJK SC'?'noto-serif-sc-v1':null;const font=fonts.find(f=>f.id===id);if(!font)throw Error('COMIC_FONT_UNAVAILABLE');return 'ORAFO_'+font.sha256;};
    const outputs=[];for(const mode of input.modes){const canvas=await OrafoComic.renderComic(input.page,input.panels,mode,{loadImage:async id=>{const image=images.get(id);if(!image)throw Error('COMIC_IMAGE_MISSING');return image;},fontFamily:family,requireTextFit:true});outputs.push({mode,pngBase64:canvas.toDataURL('image/png').slice(22)});canvas.width=0;canvas.height=0;}return outputs;
   }finally{for(const url of urls)URL.revokeObjectURL(url);}
  },{input,fonts});
  if(blocked.length)throw Error('COMIC_NETWORK_ATTEMPT');if(signal?.aborted)throw Error('COMIC_CANCELLED');let total=0;
  const result=outputs.map(o=>{const b=Buffer.from(o.pngBase64,'base64');total+=b.length;if(total>100*1024*1024)throw Error('COMIC_OUTPUT_TOO_LARGE');return{...o,mimeType:'image/png',width:input.page.properties.width,height:input.page.properties.height,sha256:sha(b),bytes:b.length,transparentCanvas:o.mode==='lettering'};});
  return {schemaVersion:1,kind:'comic-render-result',renderId:input.renderId,sourceDigest:input.sourceDigest,profileDigest:profile.digest,inputDigest:sha(raw),outputs:result,blockedNetworkAttempts:0};
 }finally{signal?.removeEventListener('abort',abort);if(context)await context.close();await browser.close();}
}
