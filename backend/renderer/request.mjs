import crypto from 'node:crypto';
export const sha=bytes=>crypto.createHash('sha256').update(bytes).digest('hex');
const id=v=>typeof v==='string'&&/^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(v);
const hash=v=>typeof v==='string'&&/^[0-9a-f]{64}$/.test(v);
const finite=(v,min,max)=>typeof v==='number'&&Number.isFinite(v)&&v>=min&&v<=max;
export class RenderError extends Error{constructor(code){super(code);this.code=code;}}
const bad=code=>{throw new RenderError(code);};
export function object(v,required,optional=[]){
  if(!v||typeof v!=='object'||Array.isArray(v)||required.some(k=>!Object.hasOwn(v,k))||Object.keys(v).some(k=>![...required,...optional].includes(k)||v[k]===null))bad('ARTBOARD_INPUT_INVALID');
}
const text=(v,max)=>typeof v==='string'&&[...v].length<=max&&!/[\u0000\uD800-\uDFFF]/u.test(v);
export function validateRequest(v,profile){
  object(v,['schemaVersion','renderId','profileDigest','board','images','fonts','protectedImages']);
  if(v.schemaVersion!==1||!id(v.renderId)||v.profileDigest!==profile.digest)bad('ARTBOARD_PROFILE_CHANGED');
  const b=v.board;object(b,['width','height','background','elements']);
  if(!Number.isSafeInteger(b.width)||!Number.isSafeInteger(b.height)||b.width<16||b.height<16||b.width>8192||b.height>8192||b.width*b.height>33554432||!/^#[0-9a-f]{6}$/i.test(b.background)||!Array.isArray(b.elements)||b.elements.length>64||!b.elements.length)bad('ARTBOARD_INPUT_INVALID');
  if(!Array.isArray(v.images)||v.images.length>16||!Array.isArray(v.fonts)||v.fonts.length>2||!Array.isArray(v.protectedImages)||v.protectedImages.length>16)bad('ARTBOARD_INPUT_INVALID');
  const images=new Map(),fonts=new Map(),layers=new Map();let total=0;
  for(const a of v.images){
    object(a,['assetId','sha256','mimeType','width','height','orientation','base64']);
    if(!id(a.assetId)||images.has(a.assetId)||!hash(a.sha256)||!['image/png','image/jpeg'].includes(a.mimeType)||!Number.isSafeInteger(a.width)||!Number.isSafeInteger(a.height)||a.width<1||a.height<1||a.width*a.height>32000000||!Number.isInteger(a.orientation)||a.orientation<1||a.orientation>8||typeof a.base64!=='string'||!a.base64.length||a.base64.length>140000000)bad('ARTBOARD_RESOURCE_INVALID');
    const bytes=Buffer.from(a.base64,'base64');total+=bytes.length;if(bytes.toString('base64')!==a.base64||total>100*1024*1024||sha(bytes)!==a.sha256)bad('ARTBOARD_RESOURCE_CHANGED');
    images.set(a.assetId,a);
  }
  for(const f of v.fonts){object(f,['fontId','sha256']);const actual=profile.fonts.find(x=>x.id===f.fontId);if(fonts.has(f.fontId)||!actual||f.sha256!==actual.sha256)bad('ARTBOARD_FONT_CHANGED');fonts.set(f.fontId,actual);}
  const usedImages=new Set(),usedFonts=new Set();
  for(const e of b.elements){
    const base=['id','type','x','y','width','height','opacity','rotation'],optional=['hidden'];
    if(e?.type==='image')object(e,[...base,'assetId'],optional);
    else if(e?.type==='rect')object(e,[...base,'color'],optional);
    else if(e?.type==='text')object(e,[...base,'text','fontId','fontSize','fontWeight','letterSpacing','lineHeight','color'],optional);
    else bad('ARTBOARD_LAYER_INVALID');
    if(!id(e.id)||layers.has(e.id)||!finite(e.x,-16384,16384)||!finite(e.y,-16384,16384)||!finite(e.width,1,32768)||!finite(e.height,1,32768)||!finite(e.opacity,0,1)||!finite(e.rotation,-360,360)||(e.hidden!==undefined&&typeof e.hidden!=='boolean'))bad('ARTBOARD_LAYER_INVALID');
    if(e.type==='image'){if(!images.has(e.assetId))bad('ARTBOARD_RESOURCE_MISSING');usedImages.add(e.assetId);}
    if(e.type==='rect'&&!/^#[0-9a-f]{6}$/i.test(e.color))bad('ARTBOARD_LAYER_INVALID');
    if(e.type==='text'){
      if(!text(e.text,2000)||!fonts.has(e.fontId)||!finite(e.fontSize,1,1024)||!Number.isInteger(e.fontWeight)||e.fontWeight<100||e.fontWeight>900||!finite(e.letterSpacing,-20,200)||!finite(e.lineHeight,.5,4)||!/^#[0-9a-f]{6}$/i.test(e.color))bad('ARTBOARD_TEXT_INVALID');
      for(const c of e.text){if(/\s/u.test(c))continue;const n=c.codePointAt(0);if(!fonts.get(e.fontId).ranges.some(([first,last])=>n>=first&&n<=last))bad('ARTBOARD_GLYPH_UNAVAILABLE');}
      usedFonts.add(e.fontId);
    }
    layers.set(e.id,e);
  }
  if(usedImages.size!==images.size||usedFonts.size!==fonts.size)bad('ARTBOARD_UNUSED_RESOURCE');
  const protectedLayers=new Set();
  for(const p of v.protectedImages){
    object(p,['layerId','assetId','sha256','mode','scale','sourceBoundaryConfirmed']);
    const e=layers.get(p.layerId),a=images.get(p.assetId);
    if(protectedLayers.has(p.layerId)||!e||e.type!=='image'||e.assetId!==p.assetId||!a||a.sha256!==p.sha256||!['intact-rectangle','verified-alpha'].includes(p.mode)||!['contain','one-to-one'].includes(p.scale)||typeof p.sourceBoundaryConfirmed!=='boolean'||e.hidden||e.opacity!==1||e.rotation!==0||e.x<0||e.y<0||e.x+e.width>b.width||e.y+e.height>b.height)bad('ARTBOARD_PROTECTION_INVALID');
    const w=a.orientation>=5?a.height:a.width,h=a.orientation>=5?a.width:a.height;
    if(Math.abs(e.width*h-e.height*w)>Math.max(w,h)*0.000001||(p.scale==='one-to-one'&&(e.width!==w||e.height!==h||!Number.isInteger(e.x)||!Number.isInteger(e.y)))||(p.mode==='verified-alpha'&&!p.sourceBoundaryConfirmed))bad('ARTBOARD_PROTECTION_INVALID');
    const index=b.elements.indexOf(e);
    for(const later of b.elements.slice(index+1)){if(later.hidden||later.opacity===0)continue;const angle=later.rotation*Math.PI/180,ow=Math.abs(Math.cos(angle))*later.width+Math.abs(Math.sin(angle))*later.height,oh=Math.abs(Math.sin(angle))*later.width+Math.abs(Math.cos(angle))*later.height,ox=later.x+(later.width-ow)/2,oy=later.y+(later.height-oh)/2;if(ox<e.x+e.width&&ox+ow>e.x&&oy<e.y+e.height&&oy+oh>e.y)bad('ARTBOARD_PROTECTED_LAYER_OVERLAP');}
    protectedLayers.add(p.layerId);
  }
  return {images,fonts,layers};
}
