import {artboardTextLayout} from '../../shared/artboardTextLayout';

export type Point={x:number;y:number};
export type Crop=Point&{width:number;height:number};
export type Layer=Crop&{id:string;type:'image'|'rect'|'text'|'balloon'|'panel';opacity:number;rotation:number;hidden?:boolean;assetId?:string;text?:string;fontFamily?:string;fontSize?:number;fontWeight?:number;letterSpacing?:number;lineHeight?:number;color?:string;
  balloon?:{shape:'ellipse'|'rounded-rect'|'polygon';points?:Point[];radius:number;fill:string;stroke:string;strokeWidth:number;textLayerIds:string[];tail?:{kind:'line'|'quadratic'|'cubic';points:Point[];anchorId?:string}};
  placement?:{sourceEntityId?:string;sourceCrop?:Crop;empty:boolean;clipToFrame:boolean;fit:'contain'|'crop';borderColor:string;borderWidth:number}};
export type Board={width:number;height:number;background:string;elements:Layer[]};
export type Document={entityId:string;revision:number;properties:Board};
export type Mode='composite'|'artwork'|'lettering';
export type Options={loadImage:(assetId:string)=>Promise<CanvasImageSource>;fontFamily:(name:string)=>string;requireTextFit?:boolean};

// Coordinates use the selected rectangle before uniform scaling. Reading order
// never changes the painter's layer order or the stable placement identity.
export function placementTransform(frame:Crop,source:{width:number;height:number},fit:'contain'|'crop',crop?:Crop){
  const r=fit==='crop'?crop:{x:0,y:0,width:source.width,height:source.height};
  if(!r||r.x<0||r.y<0||r.width<=0||r.height<=0||r.x+r.width>source.width||r.y+r.height>source.height)throw Error('COMIC_CROP_INVALID');
  const scale=fit==='crop'?Math.max(frame.width/r.width,frame.height/r.height):Math.min(frame.width/r.width,frame.height/r.height);
  return {source:r,scale,x:frame.x+(frame.width-r.width*scale)/2,y:frame.y+(frame.height-r.height*scale)/2,width:r.width*scale,height:r.height*scale};
}

function canvasFor(b:Board){
  const canvas=document.createElement('canvas');canvas.width=b.width;canvas.height=b.height;
  const ctx=canvas.getContext('2d',{colorSpace:'srgb'});if(!ctx)throw Error('COMIC_CANVAS_UNAVAILABLE');
  return {canvas,ctx};
}
function balloon(c:CanvasRenderingContext2D,l:Layer){
  const b=l.balloon!;c.fillStyle=b.fill;c.strokeStyle=b.stroke;c.lineWidth=b.strokeWidth;
  // Tail is a saved bounded curve, not a guessed character position.
  if(b.tail){const p=b.tail.points;c.beginPath();c.moveTo(p[0].x,p[0].y);
    if(b.tail.kind==='line')c.lineTo(p[1].x,p[1].y);
    if(b.tail.kind==='quadratic')c.quadraticCurveTo(p[1].x,p[1].y,p[2].x,p[2].y);
    if(b.tail.kind==='cubic')c.bezierCurveTo(p[1].x,p[1].y,p[2].x,p[2].y,p[3].x,p[3].y);
    if(b.strokeWidth>0)c.stroke();
  }
  c.beginPath();
  if(b.shape==='ellipse')c.ellipse(l.width/2,l.height/2,l.width/2,l.height/2,0,0,Math.PI*2);
  else if(b.shape==='rounded-rect')c.roundRect(0,0,l.width,l.height,Math.min(b.radius,l.width/2,l.height/2));
  else {const p=b.points!;c.moveTo(p[0].x,p[0].y);for(const q of p.slice(1))c.lineTo(q.x,q.y);c.closePath();}
  c.fill();if(b.strokeWidth>0)c.stroke();
}

export async function renderComic(page:Document,panels:readonly Document[],mode:Mode,options:Options):Promise<HTMLCanvasElement>{
  await document.fonts.ready;
  const byID=new Map(panels.map(p=>[p.entityId,p])),cache=new Map<string,HTMLCanvasElement>();
  const draw=async(board:Board,isPage:boolean)=>{
    const {canvas,ctx:c}=canvasFor(board);
    if(mode!=='lettering'&&board.background!=='transparent'){c.fillStyle=board.background;c.fillRect(0,0,board.width,board.height);}
    for(const l of board.elements??[]){
      if(l.hidden||l.opacity===0)continue;
      if(mode==='artwork'&&(l.type==='text'||l.type==='balloon'))continue;
      if(mode==='lettering'&&(l.type==='image'||l.type==='rect'))continue;
      c.save();c.globalAlpha=l.opacity;
      c.translate(l.x+l.width/2,l.y+l.height/2);c.rotate(l.rotation*Math.PI/180);c.translate(-l.width/2,-l.height/2);
      if(l.type==='panel'){
        if(!isPage)throw Error('COMIC_RECURSIVE_PANEL');
        const p=l.placement!;
        if(!p.empty){
          const source=byID.get(p.sourceEntityId!);if(!source)throw Error('COMIC_PANEL_MISSING');
          let rendered=cache.get(source.entityId);if(!rendered){rendered=await draw(source.properties,false);cache.set(source.entityId,rendered);}
          const t=placementTransform({x:0,y:0,width:l.width,height:l.height},source.properties,p.fit,p.sourceCrop);
          c.save();if(p.clipToFrame||p.fit==='crop'){c.beginPath();c.rect(0,0,l.width,l.height);c.clip();}
          c.drawImage(rendered,t.source.x,t.source.y,t.source.width,t.source.height,t.x,t.y,t.width,t.height);c.restore();
        }
        if(mode!=='lettering'&&p.borderWidth>0){c.strokeStyle=p.borderColor;c.lineWidth=p.borderWidth;const inset=p.borderWidth/2;c.strokeRect(inset,inset,Math.max(0,l.width-p.borderWidth),Math.max(0,l.height-p.borderWidth));}
      }else if(l.type==='image')c.drawImage(await options.loadImage(l.assetId!),0,0,l.width,l.height);
      else if(l.type==='rect'){c.fillStyle=l.color!;c.fillRect(0,0,l.width,l.height);}
      else if(l.type==='balloon')balloon(c,l);
      else if(l.type==='text'){
        c.beginPath();c.rect(0,0,l.width,l.height);c.clip();
        const text={...l,fontFamily:options.fontFamily(l.fontFamily!)};
        const layout=artboardTextLayout(c,text);if(options.requireTextFit!==false&&!layout.fits)throw Error('COMIC_TEXT_OVERFLOW');
        c.fillStyle=l.color!;layout.lines.forEach((line,index)=>c.fillText(line,layout.originX,layout.originY+index*layout.advance));
      }else throw Error('COMIC_LAYER_INVALID');
      c.restore();
    }
    return canvas;
  };
  const result=await draw(page.properties,true);
  // Drop intermediate stores before the next explicit output mode.
  for(const c of cache.values()){c.width=0;c.height=0;}
  return result;
}
