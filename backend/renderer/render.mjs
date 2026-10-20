import fs from 'node:fs';import path from 'node:path';import {createRequire} from 'node:module';
import {restrictedContext} from './browser-context.mjs';import {sha,validateRequest,RenderError} from './request.mjs';
const require=createRequire(import.meta.url),{chromium}=require('playwright-core');
export function readProfile(dir){
  const raw=fs.readFileSync(path.join(dir,'renderer-profile.json')),profile=JSON.parse(raw);
  for(const f of profile.files){const absolute=path.resolve(dir,f.path);if(!absolute.startsWith(path.resolve(dir)+path.sep)||sha(fs.readFileSync(absolute))!==f.sha256)throw new RenderError('ARTBOARD_RUNTIME_CHANGED');}
  if(process.version!==profile.nodeVersion||sha(fs.readFileSync(process.execPath))!==profile.nodeSHA256||sha(fs.readFileSync(profile.browserExecutable))!==profile.browserSHA256)throw new RenderError('ARTBOARD_RUNTIME_CHANGED');
  const rawDeps=fs.readFileSync(path.join(dir,'runtime-dependency-manifest.json'));if(sha(rawDeps)!==profile.runtimeManifestSHA256)throw new RenderError('ARTBOARD_RUNTIME_CHANGED');
  const deps=JSON.parse(rawDeps);for(const f of [...deps.browser.files,...deps.linkedFiles]){if(f.symlink!==undefined){if(fs.readlinkSync(f.path)!==f.symlink)throw new RenderError('ARTBOARD_RUNTIME_CHANGED');}else if(sha(fs.readFileSync(f.path))!==f.sha256)throw new RenderError('ARTBOARD_RUNTIME_CHANGED');}
  profile.digest=sha(raw);return profile;
}
export async function render(dir,input,canonicalBytes,signal){
  const profile=readProfile(dir);validateRequest(input,profile);
  if(signal?.aborted)throw new RenderError('ARTBOARD_CANCELLED');
  const browser=await chromium.launch({headless:true,executablePath:profile.browserExecutable,args:['--disable-gpu','--force-color-profile=srgb','--disable-background-networking','--disable-component-update','--disable-sync','--disable-extensions'],timeout:15000});
  const abort=()=>{void browser.close();};signal?.addEventListener('abort',abort,{once:true});if(signal?.aborted)abort();
  let context;
  try{
    const restricted=await restrictedContext(browser);context=restricted.context;const {page,blocked}=restricted;
    const actual=await browser.version();if(actual!==profile.browserVersion)throw new RenderError('ARTBOARD_RUNTIME_CHANGED');
    await page.addScriptTag({content:fs.readFileSync(path.join(dir,'artboard.bundle.js'),'utf8')});
    const fontData=input.fonts.map(f=>{const p=profile.fonts.find(x=>x.id===f.fontId);return {...p,base64:fs.readFileSync(path.join(dir,p.path)).toString('base64')};});
    const png=await page.evaluate(async({input,fontData})=>{
      const decode=text=>Uint8Array.from(atob(text),c=>c.charCodeAt(0)),images=new Map(),urls=[];
      try{
        for(const f of fontData){const bytes=decode(f.base64),face=new FontFace('ORAFO_'+f.sha256,bytes,{weight:'100 900'});document.fonts.add(await face.load());}
        await document.fonts.ready;
        for(const a of input.images){
          const url=URL.createObjectURL(new Blob([decode(a.base64)],{type:a.mimeType}));urls.push(url);
          const image=await new Promise((resolve,reject)=>{const i=new Image();i.onload=()=>resolve(i);i.onerror=()=>reject(new Error('ARTBOARD_IMAGE_DECODE_FAILED'));i.src=url;});
          const w=a.orientation>=5?a.height:a.width,h=a.orientation>=5?a.width:a.height;
          if(image.naturalWidth!==w||image.naturalHeight!==h)throw new Error('ARTBOARD_IMAGE_DIMENSIONS_CHANGED');
          if(input.protectedImages.some(p=>p.assetId===a.assetId&&p.mode==='verified-alpha')){const check=document.createElement('canvas');check.width=w;check.height=h;const c=check.getContext('2d',{willReadFrequently:true});c.drawImage(image,0,0);const data=c.getImageData(0,0,w,h).data;let alpha=false;for(let i=3;i<data.length;i+=4){if(data[i]!==255){alpha=true;break;}}if(!alpha)throw new Error('ARTBOARD_ALPHA_NOT_PRESENT');}
          images.set(a.assetId,image);
        }
        const board={...input.board,elements:input.board.elements.map(e=>e.type==='text'?{...e,fontFamily:'ORAFO_'+fontData.find(f=>f.id===e.fontId).sha256}:e)};
        const canvas=await OrafoArtboard.renderArtboard(board,{requireTextFit:true,loadImage:async layer=>images.get(layer.assetId)});
        return canvas.toDataURL('image/png').slice('data:image/png;base64,'.length);
      }finally{for(const url of urls)URL.revokeObjectURL(url);}
    },{input,fontData});
    if(blocked.length)throw new RenderError('ARTBOARD_NETWORK_ATTEMPT');
    if(signal?.aborted)throw new RenderError('ARTBOARD_CANCELLED');
    const bytes=Buffer.from(png,'base64');return {schemaVersion:1,renderId:input.renderId,profileDigest:profile.digest,inputDigest:sha(canonicalBytes??Buffer.from(JSON.stringify(input))),mimeType:'image/png',width:input.board.width,height:input.board.height,sha256:sha(bytes),bytes:bytes.length,pngBase64:png,blockedNetworkAttempts:blocked.length};
  }finally{signal?.removeEventListener('abort',abort);if(context)await context.close();await browser.close();}
}
