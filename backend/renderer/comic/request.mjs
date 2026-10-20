import {sha,object,RenderError} from '../request.mjs';
export {sha};
const fail=code=>{throw new RenderError(code);};
const id=v=>typeof v==='string'&&/^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(v);
const hash=v=>typeof v==='string'&&/^[0-9a-f]{64}$/.test(v);
const num=(v,a,b)=>typeof v==='number'&&Number.isFinite(v)&&v>=a&&v<=b;
const color=v=>typeof v==='string'&&/^#[0-9a-f]{6}$/i.test(v);
const point=p=>{object(p,['x','y']);if(!num(p.x,-32768,32768)||!num(p.y,-32768,32768))fail('COMIC_GEOMETRY_INVALID');};
export function fontID(name){if(name==='sans-serif'||name==='Noto Sans CJK SC')return 'noto-sans-sc-v1';if(name==='serif'||name==='Noto Serif CJK SC')return 'noto-serif-sc-v1';fail('COMIC_FONT_UNAVAILABLE');}
export function validateRequest(v,profile){
 object(v,['schemaVersion','renderId','profileDigest','sourceDigest','page','panels','images','fonts','modes']);
 if(v.schemaVersion!==1||!id(v.renderId)||v.profileDigest!==profile.digest||!hash(v.sourceDigest))fail('COMIC_IDENTITY_INVALID');
 if(!Array.isArray(v.modes)||!v.modes.length||v.modes.length>3||new Set(v.modes).size!==v.modes.length||v.modes.some(x=>!['composite','artwork','lettering'].includes(x)))fail('COMIC_MODE_INVALID');
 if(!Array.isArray(v.panels)||v.panels.length>256||!Array.isArray(v.images)||v.images.length>256||!Array.isArray(v.fonts)||v.fonts.length>2)fail('COMIC_RESOURCE_INVALID');
 const panels=new Map(),images=new Map(),fonts=new Map(),usedImages=new Set(),usedFonts=new Set();let bytes=0,pixels=0,layers=0;
 for(const a of v.images){object(a,['assetId','sha256','mimeType','width','height','orientation','base64']);if(!id(a.assetId)||images.has(a.assetId)||!hash(a.sha256)||!['image/png','image/jpeg'].includes(a.mimeType)||!Number.isSafeInteger(a.width)||!Number.isSafeInteger(a.height)||a.width<1||a.height<1||a.width*a.height>32000000||!Number.isInteger(a.orientation)||a.orientation<1||a.orientation>8||typeof a.base64!=='string'||a.base64.length>140000000)fail('COMIC_IMAGE_INVALID');const b=Buffer.from(a.base64,'base64');bytes+=b.length;if(!b.length||bytes>100*1024*1024||b.toString('base64')!==a.base64||sha(b)!==a.sha256)fail('COMIC_IMAGE_CHANGED');images.set(a.assetId,a);}
 for(const f of v.fonts){object(f,['fontId','sha256']);const actual=profile.fonts.find(p=>p.id===f.fontId);if(fonts.has(f.fontId)||!actual||actual.sha256!==f.sha256)fail('COMIC_FONT_CHANGED');fonts.set(f.fontId,actual);}
 function board(d,role){
  object(d,['entityId','revision','properties']);if(!id(d.entityId)||!Number.isSafeInteger(d.revision)||d.revision<1)fail('COMIC_DOCUMENT_INVALID');
  const b=d.properties;object(b,['width','height','background','comic'],['elements']);if(!Number.isSafeInteger(b.width)||!Number.isSafeInteger(b.height)||b.width<1||b.height<1||b.width>8192||b.height>8192||b.width*b.height>33554432||b.background!=='transparent'&&!color(b.background))fail('COMIC_DOCUMENT_INVALID');
  object(b.comic,['schemaVersion','role','partRevisions',role]);if(b.comic.schemaVersion!==1||b.comic.role!==role||!b.comic.partRevisions||typeof b.comic.partRevisions!=='object'||Array.isArray(b.comic.partRevisions))fail('COMIC_DOCUMENT_INVALID');
  if(role==='page'){object(b.comic.page,['bookEntityId','readingOrder']);if(!id(b.comic.page.bookEntityId)||!Array.isArray(b.comic.page.readingOrder)||new Set(b.comic.page.readingOrder).size!==b.comic.page.readingOrder.length||b.comic.page.readingOrder.some(x=>!id(x)))fail('COMIC_DOCUMENT_INVALID');}
  else{object(b.comic.panel,['visualAction','anchors'],['shotEntityId']);if(typeof b.comic.panel.visualAction!=='string'||!Array.isArray(b.comic.panel.anchors))fail('COMIC_DOCUMENT_INVALID');for(const a of b.comic.panel.anchors){object(a,['id','speakerEntityId','speakerRevision','imageLayerId','source','sourcePixel']);point(a.sourcePixel);pin(a.source);}}
  const elements=b.elements??[];if(!Array.isArray(elements)||elements.length>256)fail('COMIC_LAYER_INVALID');pixels+=b.width*b.height;layers+=elements.length;
  const layerIDs=new Set(),placements=new Set();
  for(const l of elements){
   const common=['id','type','x','y','width','height','opacity','rotation'],opt=['hidden'];let extra;
   if(l?.type==='image')extra=['assetId','imageSource'];else if(l?.type==='rect')extra=['color'];else if(l?.type==='text')extra=['text','fontFamily','fontSize','fontWeight','letterSpacing','lineHeight','color','comicRole'];else if(l?.type==='balloon')extra=['balloon'];else if(l?.type==='panel'&&role==='page')extra=['placement'];else fail('COMIC_LAYER_INVALID');
   object(l,common,[...opt,...extra]);if(!id(l.id)||layerIDs.has(l.id)||!num(l.x,-32768,32768)||!num(l.y,-32768,32768)||!num(l.width,1,32768)||!num(l.height,1,32768)||!num(l.opacity,0,1)||!num(l.rotation,-360,360)||l.hidden!==undefined&&typeof l.hidden!=='boolean')fail('COMIC_LAYER_INVALID');layerIDs.add(l.id);
   if(l.type==='image'){if(!images.has(l.assetId))fail('COMIC_IMAGE_MISSING');usedImages.add(l.assetId);if(l.imageSource){pin(l.imageSource);const a=images.get(l.assetId);if(l.imageSource.assetId!==l.assetId||l.imageSource.sha256!==a.sha256||l.imageSource.width!==a.width||l.imageSource.height!==a.height)fail('COMIC_IMAGE_CHANGED');}}
   if(l.type==='rect'&&!color(l.color))fail('COMIC_LAYER_INVALID');
   if(l.type==='text'){const f=fontID(l.fontFamily),p=fonts.get(f);if(!p||typeof(l.text??'')!=='string'||[...(l.text??'')].length>4000||!num(l.fontSize,1,300)||!Number.isInteger(l.fontWeight)||l.fontWeight<100||l.fontWeight>900||!num(l.letterSpacing??0,-20,200)||!num(l.lineHeight,.5,4)||!color(l.color)||!['dialogue','narration','sound-effect'].includes(l.comicRole))fail('COMIC_TEXT_INVALID');for(const c of l.text??''){if(/\s/u.test(c))continue;const n=c.codePointAt(0);if(!p.ranges.some(([a,b])=>n>=a&&n<=b))fail('COMIC_GLYPH_UNAVAILABLE');}usedFonts.add(f);}
   if(l.type==='balloon'){const p=l.balloon;object(p,['shape','radius','fill','stroke','strokeWidth','textLayerIds'],['points','tail']);if(!['ellipse','rounded-rect','polygon'].includes(p.shape)||!color(p.fill)||!color(p.stroke)||!num(p.radius,0,1000)||!num(p.strokeWidth,0,100)||!Array.isArray(p.textLayerIds)||!p.textLayerIds.length||p.textLayerIds.length>8||new Set(p.textLayerIds).size!==p.textLayerIds.length)fail('COMIC_BALLOON_INVALID');if(p.shape==='polygon'){if(!Array.isArray(p.points)||p.points.length<3||p.points.length>16)fail('COMIC_BALLOON_INVALID');for(const q of p.points){point(q);if(q.x<0||q.y<0||q.x>l.width||q.y>l.height)fail('COMIC_BALLOON_INVALID');}}else if(p.points?.length)fail('COMIC_BALLOON_INVALID');if(p.tail){object(p.tail,['kind','points'],['anchorId']);if(!['line','quadratic','cubic'].includes(p.tail.kind)||!Array.isArray(p.tail.points)||p.tail.points.length!==({line:2,quadratic:3,cubic:4}[p.tail.kind]))fail('COMIC_TAIL_INVALID');p.tail.points.forEach(point);}}
   if(l.type==='panel'){const p=l.placement;object(p,['empty','clipToFrame','fit','borderColor','borderWidth'],['sourceEntityId','sourceCrop']);placements.add(l.id);if(typeof p.empty!=='boolean'||typeof p.clipToFrame!=='boolean'||l.rotation!==0||!['contain','crop'].includes(p.fit)||!color(p.borderColor)||!num(p.borderWidth,0,100))fail('COMIC_PLACEMENT_INVALID');if(p.empty){if(p.sourceEntityId||p.sourceCrop)fail('COMIC_PLACEMENT_INVALID');}else{if(!id(p.sourceEntityId)||p.fit==='crop'&&!p.sourceCrop||p.fit==='contain'&&p.sourceCrop)fail('COMIC_PLACEMENT_INVALID');if(p.sourceCrop){object(p.sourceCrop,['x','y','width','height']);if(!num(p.sourceCrop.x,0,8192)||!num(p.sourceCrop.y,0,8192)||!num(p.sourceCrop.width,1,8192)||!num(p.sourceCrop.height,1,8192))fail('COMIC_CROP_INVALID');}}}
  }
  for(const l of elements)if(l.balloon&&l.balloon.textLayerIds.some(id=>!elements.some(x=>x.id===id&&x.type==='text')))fail('COMIC_BALLOON_INVALID');
  if(role==='page'&&(placements.size!==b.comic.page.readingOrder.length||b.comic.page.readingOrder.some(x=>!placements.has(x))))fail('COMIC_READING_ORDER_INVALID');
 }
 function pin(v){object(v,['takeId','assetId','sha256','width','height']);if(!id(v.takeId)||!id(v.assetId)||!hash(v.sha256)||!Number.isSafeInteger(v.width)||!Number.isSafeInteger(v.height)||v.width<1||v.height<1||v.width*v.height>32000000)fail('COMIC_IMAGE_PIN_INVALID');}
 board(v.page,'page');for(const p of v.panels){if(panels.has(p.entityId))fail('COMIC_PANEL_DUPLICATE');board(p,'panel');panels.set(p.entityId,p);}
 const usedPanels=new Set();for(const l of v.page.properties.elements??[]){const p=l.placement;if(!p||p.empty)continue;const source=panels.get(p.sourceEntityId);if(!source)fail('COMIC_PANEL_MISSING');usedPanels.add(p.sourceEntityId);if(p.sourceCrop&&(p.sourceCrop.x+p.sourceCrop.width>source.properties.width||p.sourceCrop.y+p.sourceCrop.height>source.properties.height))fail('COMIC_CROP_INVALID');}
 if(usedPanels.size!==panels.size||usedImages.size!==images.size||usedFonts.size!==fonts.size)fail('COMIC_UNUSED_RESOURCE');
 if(pixels*3>128000000||layers>2048)fail('COMIC_BUDGET_EXCEEDED');
 return {images,fonts,panels};
}
