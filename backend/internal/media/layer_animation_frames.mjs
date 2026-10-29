// Embedded in the local Go renderer. It reads a separately verified original
// Canvas package and writes only this operation's private temporary PNG frames.
import fs from 'node:fs';
import path from 'node:path';
import {pathToFileURL} from 'node:url';
import {createRequire} from 'node:module';
import crypto from 'node:crypto';

const sha=raw=>crypto.createHash('sha256').update(raw).digest('hex');
const runtime=path.resolve(process.argv[2]),work=path.resolve(process.argv[3]);
const raw=fs.readFileSync(0);if(raw.length>96*1024*1024)throw Error('ANIMATION_INPUT_LIMIT');
const input=JSON.parse(raw),{readProfile}=await import(pathToFileURL(path.join(runtime,'render.mjs')).href);
const {validateRequest}=await import(pathToFileURL(path.join(runtime,'request.mjs')).href);
const {restrictedContext}=await import(pathToFileURL(path.join(runtime,'browser-context.mjs')).href);
const profile=readProfile(runtime);
if(profile.digest!==input.base.profileDigest||!Array.isArray(input.frames)||input.frames.length<1||input.frames.length>120)throw Error('ANIMATION_RUNTIME_CHANGED');
validateRequest(input.base,profile);
const require=createRequire(pathToFileURL(path.join(runtime,'render.mjs'))),{chromium}=require('playwright-core');
const browser=await chromium.launch({headless:true,executablePath:profile.browserExecutable,args:['--disable-gpu','--force-color-profile=srgb','--disable-background-networking','--disable-component-update','--disable-sync','--disable-extensions'],timeout:15000});
try{
 const {context,page,blocked}=await restrictedContext(browser);
 try{
  if(await browser.version()!==profile.browserVersion)throw Error('ANIMATION_RUNTIME_CHANGED');
  await page.addScriptTag({content:fs.readFileSync(path.join(runtime,'artboard.bundle.js'),'utf8')});
  const fonts=input.base.fonts.map(f=>{const actual=profile.fonts.find(p=>p.id===f.fontId);if(!actual||actual.sha256!==f.sha256)throw Error('ANIMATION_FONT_CHANGED');return{...actual,base64:fs.readFileSync(path.join(runtime,actual.path)).toString('base64')};});
  await page.evaluate(async({base,fonts})=>{
   const decode=s=>Uint8Array.from(atob(s),c=>c.charCodeAt(0)),images=new Map();
   for(const f of fonts){const font=new FontFace('ORAFO_'+f.sha256,decode(f.base64),{weight:'100 900'});document.fonts.add(await font.load());}
   await document.fonts.ready;
   for(const a of base.images){const url=URL.createObjectURL(new Blob([decode(a.base64)],{type:a.mimeType}));const image=await new Promise((resolve,reject)=>{const img=new Image();img.onload=()=>resolve(img);img.onerror=()=>reject(Error('ANIMATION_IMAGE_DECODE'));img.src=url;});if(image.naturalWidth!==a.width||image.naturalHeight!==a.height)throw Error('ANIMATION_IMAGE_CHANGED');images.set(a.assetId,image);}
   window.layerAnimationInput={base,fonts,images};
  },{base:input.base,fonts});
  const hashes=[];let bytes=0;
  for(let i=0;i<input.frames.length;i++){
   const transforms=input.frames[i];if(!Array.isArray(transforms)||transforms.length>16)throw Error('ANIMATION_FRAME_LIMIT');
   if(input.base.protectedImages.length){const byID=new Map(transforms.map(t=>[t.layerId,t]));validateRequest({...input.base,board:{...input.base.board,elements:input.base.board.elements.map(layer=>{const t=byID.get(layer.id);return t?{...layer,x:t.x,y:t.y,rotation:t.rotation,opacity:t.opacity}:layer;})}},profile);}
   const png=await page.evaluate(async transforms=>{
    const{base,fonts,images}=window.layerAnimationInput,byID=new Map(transforms.map(t=>[t.layerId,t]));
    const board={...base.board,elements:base.board.elements.map(layer=>{const t=byID.get(layer.id);if(t&&['x','y','rotation','opacity'].some(k=>!Number.isFinite(t[k])))throw Error('ANIMATION_TRANSFORM_INVALID');const next={...layer,...(t?{x:t.x,y:t.y,rotation:t.rotation,opacity:t.opacity}:{})};if(layer.type==='text')next.fontFamily='ORAFO_'+fonts.find(f=>f.id===layer.fontId).sha256;return next;})};
    const canvas=await OrafoArtboard.renderArtboard(board,{requireTextFit:true,loadImage:async layer=>images.get(layer.assetId)});
    return canvas.toDataURL('image/png').slice('data:image/png;base64,'.length);
   },transforms);
   if(blocked.length)throw Error('ANIMATION_NETWORK_ATTEMPT');
   const buffer=Buffer.from(png,'base64');bytes+=buffer.length;if(bytes>256*1024*1024)throw Error('ANIMATION_FRAME_BYTES_LIMIT');
   fs.writeFileSync(path.join(work,`frame-${String(i).padStart(4,'0')}.png`),buffer,{flag:'wx',mode:0o600});hashes.push(sha(buffer));
  }
  process.stdout.write(JSON.stringify({inputDigest:sha(raw),frames:hashes,blockedNetworkAttempts:blocked.length}));
 }finally{await context.close();}
}finally{await browser.close();}
